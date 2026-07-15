import { createHash } from 'node:crypto';
import { createReadStream } from 'node:fs';
import { readFile } from 'node:fs/promises';

const SHA256_PATTERN = /^[a-f0-9]{64}$/;
const COMMIT_PATTERN = /^[a-f0-9]{40}$/;
const VERSION_PATTERN = /^[0-9]+(?:\.[0-9A-Za-z-]+){1,5}$/;
const ARTIFACT_NAME_PATTERN = /^[a-zA-Z0-9._-]{1,180}$/;

export class BrowserArtifactError extends Error {
  constructor(message, code, details = {}) {
    super(message);
    this.name = 'BrowserArtifactError';
    this.code = code;
    this.details = details;
  }
}

export async function loadBrowserArtifactManifest(manifestPath) {
  let parsed;
  try {
    parsed = JSON.parse(await readFile(manifestPath, 'utf8'));
  } catch (error) {
    throw new BrowserArtifactError('Browser artifact manifest is not valid JSON', 'invalid_browser_artifact_manifest', {
      cause: error.message,
    });
  }
  return validateBrowserArtifactManifest(parsed);
}

export function validateBrowserArtifactManifest(value) {
  if (!value || typeof value !== 'object' || value.schemaVersion !== 1) {
    throw new BrowserArtifactError('Unsupported browser artifact manifest schema', 'unsupported_browser_artifact_manifest');
  }
  if (value.engine !== 'fingerprint_desktop_chromium' || value.platform !== 'linux' || value.architecture !== 'x64') {
    throw new BrowserArtifactError('Browser artifact does not describe the supported desktop engine', 'browser_artifact_target_mismatch');
  }
  if (!Number.isInteger(value.chromiumMajor) || value.chromiumMajor <= 0 || !VERSION_PATTERN.test(value.chromiumVersion || '')) {
    throw new BrowserArtifactError('Browser artifact Chromium version is invalid', 'invalid_browser_artifact_version');
  }
  if (!boundedURL(value.upstream?.repository) || !boundedString(value.upstream?.sourceTag, 96) || !COMMIT_PATTERN.test(value.upstream?.sourceCommit || '')) {
    throw new BrowserArtifactError('Browser artifact source provenance is incomplete', 'invalid_browser_artifact_source');
  }
  if (!boundedURL(value.artifact?.url) || !ARTIFACT_NAME_PATTERN.test(value.artifact?.name || '') || !SHA256_PATTERN.test(value.artifact?.sha256 || '')) {
    throw new BrowserArtifactError('Browser artifact release provenance is incomplete', 'invalid_browser_artifact_release');
  }
  if (!Number.isSafeInteger(value.artifact?.size) || value.artifact.size <= 0) {
    throw new BrowserArtifactError('Browser artifact size is invalid', 'invalid_browser_artifact_size');
  }
  const contract = value.launchContract;
  if (contract?.fingerprintFlag !== '--fingerprint' || contract?.platform !== 'linux' || !boundedString(contract?.brand, 32) || !boundedString(contract?.brandVersion, 64)) {
    throw new BrowserArtifactError('Browser artifact launch contract is invalid', 'invalid_browser_artifact_launch_contract');
  }
  return deepFreeze(structuredClone(value));
}

export async function sha256File(filePath) {
  const digest = createHash('sha256');
  for await (const chunk of createReadStream(filePath)) digest.update(chunk);
  return digest.digest('hex');
}

export async function verifyBrowserArtifactArchive(filePath, manifest) {
  const expected = validateBrowserArtifactManifest(manifest).artifact;
  const actual = await sha256File(filePath);
  if (actual !== expected.sha256) {
    throw new BrowserArtifactError('Browser artifact checksum does not match the pinned manifest', 'browser_artifact_checksum_mismatch', {
      expected: expected.sha256,
      actual,
    });
  }
  return Object.freeze({ name: expected.name, sha256: actual, verified: true });
}

function boundedString(value, maxLength) {
  return typeof value === 'string' && value.length > 0 && value.length <= maxLength && !/[\0\r\n]/.test(value);
}

function boundedURL(value) {
  if (!boundedString(value, 500)) return false;
  try {
    return new URL(value).protocol === 'https:';
  } catch {
    return false;
  }
}

function deepFreeze(value) {
  if (!value || typeof value !== 'object' || Object.isFrozen(value)) return value;
  Object.freeze(value);
  for (const nested of Object.values(value)) deepFreeze(nested);
  return value;
}
