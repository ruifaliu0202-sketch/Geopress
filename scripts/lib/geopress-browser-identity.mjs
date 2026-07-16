import { createHmac } from 'node:crypto';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

export const BROWSER_IDENTITY_SEED_VERSION = 'hmac_sha256_v1';

const BOUNDED_IDENTITY_VALUE = /^[a-zA-Z0-9._:-]{1,96}$/;
const MINIMUM_SECRET_BYTES = 16;
const projectEnvFile = fileURLToPath(new URL('../../.env', import.meta.url));

export class BrowserIdentityError extends Error {
  constructor(message, code, details = {}) {
    super(message);
    this.name = 'BrowserIdentityError';
    this.code = code;
    this.details = details;
  }
}

export function resolveBrowserIdentity({
  commandLine = {},
  environment = process.env,
  profileDir,
  requireFingerprintSeed = false,
} = {}) {
  const workspaceID = boundedValue(commandLine['workspace-id'], 'workspace_id');
  const accountID = boundedValue(commandLine['account-id'], 'account_id');
  const configuredIdentityGroup = boundedValue(commandLine['browser-identity-group'], 'identity_group');
  const revision = boundedValue(
    commandLine['browser-identity-revision'] || environment.GEOPRESS_BROWSER_IDENTITY_REVISION || 'v1',
    'identity_revision',
  );
  const explicit = Boolean(workspaceID && accountID);
  if (Boolean(workspaceID) !== Boolean(accountID)) {
    throw new BrowserIdentityError(
      'Browser identity requires both workspace and account ids',
      'incomplete_browser_identity',
    );
  }
  if (configuredIdentityGroup && !workspaceID) {
    throw new BrowserIdentityError(
      'Browser identity group requires an explicit workspace and account identity',
      'orphan_browser_identity_group',
    );
  }

  const identityGroup = configuredIdentityGroup || accountID;
  const identityKey = explicit
    ? JSON.stringify(['workspace_identity_group', workspaceID, identityGroup])
    : JSON.stringify(['profile', path.resolve(requiredString(profileDir, 'profileDir'))]);
  let fingerprintSeed;
  if (requireFingerprintSeed) {
    if (!explicit) {
      throw new BrowserIdentityError(
        'Fingerprint browser identity requires an explicit workspace and account',
        'browser_account_identity_required',
      );
    }
    const secret = browserIdentitySecret(environment);
    if (Buffer.byteLength(secret, 'utf8') < MINIMUM_SECRET_BYTES) {
      throw new BrowserIdentityError(
        `Browser identity secret must contain at least ${MINIMUM_SECRET_BYTES} bytes`,
        'browser_identity_secret_required',
      );
    }
    fingerprintSeed = deriveFingerprintSeed({ secret, identityKey, revision });
  }

  return Object.freeze({
    revision,
    seedVersion: BROWSER_IDENTITY_SEED_VERSION,
    fingerprintSeed,
    descriptor: Object.freeze({
      identityScope: explicit && configuredIdentityGroup ? 'workspace_group' : explicit ? 'workspace_account' : 'profile',
      identityGrouping: explicit && configuredIdentityGroup ? 'configured_group' : explicit ? 'account_default' : 'profile_fallback',
      identityRevision: revision,
      seedDerivationVersion: BROWSER_IDENTITY_SEED_VERSION,
      seedConfigured: fingerprintSeed !== undefined,
    }),
  });
}

function browserIdentitySecret(environment) {
  const configured = String(environment.GEOPRESS_BROWSER_IDENTITY_SECRET || '').trim();
  if (configured || environment !== process.env) return configured;
  try {
    process.loadEnvFile(projectEnvFile);
  } catch (error) {
    if (error?.code !== 'ENOENT') {
      throw new BrowserIdentityError('Project .env could not be loaded', 'browser_identity_env_unreadable');
    }
  }
  return String(process.env.GEOPRESS_BROWSER_IDENTITY_SECRET || '').trim();
}

export function deriveFingerprintSeed({ secret, identityKey, revision } = {}) {
  const normalizedSecret = requiredString(secret, 'secret');
  const normalizedKey = requiredString(identityKey, 'identityKey');
  const normalizedRevision = requiredString(revision, 'revision');
  const digest = createHmac('sha256', normalizedSecret)
    .update(JSON.stringify(['geopress-browser-fingerprint', BROWSER_IDENTITY_SEED_VERSION, normalizedKey, normalizedRevision]))
    .digest();
  for (let offset = 0; offset <= digest.length - 4; offset += 4) {
    const value = digest.readUInt32BE(offset);
    if (value !== 0) return value;
  }
  return 1;
}

function boundedValue(value, field) {
  const normalized = String(value || '').trim();
  if (!normalized) return '';
  if (!BOUNDED_IDENTITY_VALUE.test(normalized)) {
    throw new BrowserIdentityError(`Invalid browser ${field}`, `invalid_browser_${field}`);
  }
  return normalized;
}

function requiredString(value, name) {
  const normalized = String(value || '').trim();
  if (normalized) return normalized;
  throw new TypeError(`${name} is required`);
}
