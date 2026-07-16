import { randomUUID } from 'node:crypto';
import { readFileSync, rmSync } from 'node:fs';
import { mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';

import {
  FINGERPRINT_DESKTOP_CHROMIUM_ENGINE,
  resolveBrowserEngine,
} from './geopress-browser-engine.mjs';
import { resolveBrowserIdentity } from './geopress-browser-identity.mjs';
import {
  DEFAULT_BROWSER_PERSONA,
  LINUX_HOME_BROWSER_PERSONA,
  materializeBrowserPersona,
  resolveBrowserPersonaPolicy,
} from './geopress-browser-persona.mjs';
import {
  LOCAL_DIRECT_EGRESS,
  openNetworkEgressSession,
} from './geopress-network-egress.mjs';
import { resolveNetworkProfile } from './geopress-network-profile.mjs';

export { DEFAULT_BROWSER_PERSONA, LINUX_HOME_BROWSER_PERSONA };

const MAX_CUSTOM_CHROMIUM_ARGS = 64;
const MAX_CUSTOM_CHROMIUM_ARG_LENGTH = 2048;
const RUNTIME_OWNED_CHROMIUM_ARGS = new Set([
  '--disable-blink-features',
  '--disable-spoofing',
  '--disable-setuid-sandbox',
  '--force-device-scale-factor',
  '--fingerprint',
  '--fingerprint-brand',
  '--fingerprint-brand-version',
  '--fingerprint-platform',
  '--fingerprint-platform-version',
  '--headless',
  '--accept-lang',
  '--lang',
  '--no-sandbox',
  '--no-startup-window',
  '--profile-directory',
  '--proxy-server',
  '--remote-debugging-pipe',
  '--remote-debugging-port',
  '--user-data-dir',
  '--timezone',
  '--window-size',
]);

const activeProfileLeases = new Map();
let exitCleanupInstalled = false;

export class BrowserRuntimePolicyError extends Error {
  constructor(message, code, details = {}) {
    super(message);
    this.name = 'BrowserRuntimePolicyError';
    this.code = code;
    this.details = details;
  }
}

export class BrowserProfileLeaseError extends Error {
  constructor(message, leasePath, owner = {}) {
    super(message);
    this.name = 'BrowserProfileLeaseError';
    this.code = 'browser_profile_in_use';
    this.status = 'profile_in_use';
    this.leasePath = leasePath;
    this.owner = owner;
  }
}

export function resolveBrowserUserAgent({
  commandLineUserAgent,
  platformUserAgent,
  environment = process.env,
  fallbackUserAgent = '',
} = {}) {
  const candidates = [
    commandLineUserAgent,
    platformUserAgent,
    environment.GEOPRESS_BROWSER_USER_AGENT,
    fallbackUserAgent,
  ];

  for (const candidate of candidates) {
    if (typeof candidate === 'string' && candidate.trim()) {
      return candidate.trim();
    }
  }

  return '';
}

export function resolveCustomChromiumArgs({ commandLine = {}, environment = process.env } = {}) {
  const commandLineValue = commandLine['chromium-args-json'];
  const environmentValue = environment.GEOPRESS_CHROMIUM_ARGS_JSON;
  const rawValue = firstNonEmpty(commandLineValue, environmentValue);
  if (!rawValue) {
    return Object.freeze({ args: Object.freeze([]), source: 'none' });
  }

  let parsed;
  try {
    parsed = JSON.parse(rawValue);
  } catch (error) {
    throw new BrowserRuntimePolicyError(
      'Custom Chromium arguments must be a valid JSON array of strings',
      'invalid_chromium_args_json',
      { source: commandLineValue ? 'command_line' : 'environment', cause: error.message },
    );
  }

  if (!Array.isArray(parsed) || parsed.length > MAX_CUSTOM_CHROMIUM_ARGS) {
    throw new BrowserRuntimePolicyError(
      `Custom Chromium arguments must be an array with at most ${MAX_CUSTOM_CHROMIUM_ARGS} entries`,
      'invalid_chromium_args',
      { source: commandLineValue ? 'command_line' : 'environment' },
    );
  }

  const args = [];
  for (const value of parsed) {
    if (typeof value !== 'string' || !value.startsWith('--') || value.length > MAX_CUSTOM_CHROMIUM_ARG_LENGTH || /[\0\r\n]/.test(value)) {
      throw new BrowserRuntimePolicyError(
        'Each custom Chromium argument must be a bounded single-line string in --flag or --flag=value form',
        'invalid_chromium_arg',
      );
    }
    const name = value.split('=', 1)[0];
    if (RUNTIME_OWNED_CHROMIUM_ARGS.has(name) || name.startsWith('--fingerprint')) {
      throw new BrowserRuntimePolicyError(
        `Custom Chromium argument ${name} conflicts with the managed browser runtime`,
        'chromium_arg_conflict',
        { argument: name },
      );
    }
    if (!args.includes(value)) args.push(value);
  }

  return Object.freeze({
    args: Object.freeze(args),
    source: commandLineValue ? 'command_line' : 'environment',
  });
}

export function resolveBrowserRuntimePolicy({
  commandLine = {},
  platformUserAgent,
  environment = process.env,
  hostPlatform = process.platform,
  hostArchitecture = process.arch,
} = {}) {
  const personaID = firstNonEmpty(commandLine['browser-persona'], environment.GEOPRESS_BROWSER_PERSONA, DEFAULT_BROWSER_PERSONA);
  const engineID = firstNonEmpty(commandLine['browser-engine'], environment.GEOPRESS_BROWSER_ENGINE, FINGERPRINT_DESKTOP_CHROMIUM_ENGINE);
  const egressID = firstNonEmpty(commandLine['browser-egress'], environment.GEOPRESS_BROWSER_EGRESS, LOCAL_DIRECT_EGRESS);
  const networkProfile = resolveNetworkProfile({ commandLine, environment });
  if (engineID !== FINGERPRINT_DESKTOP_CHROMIUM_ENGINE) {
    throw new BrowserRuntimePolicyError(
      `Managed browser workers require ${FINGERPRINT_DESKTOP_CHROMIUM_ENGINE}`,
      'fingerprint_browser_required',
      { requestedEngine: engineID },
    );
  }
  if (truthy(commandLine.headless) || truthy(environment.GEOPRESS_BROWSER_HEADLESS)) {
    throw new BrowserRuntimePolicyError(
      'Fingerprint Chromium workers require headed mode',
      'fingerprint_browser_headed_required',
    );
  }
  const personaPolicy = resolveBrowserPersonaPolicy({ personaID, hostPlatform, hostArchitecture });
  const userAgent = resolveBrowserUserAgent({
    commandLineUserAgent: commandLine['user-agent'],
    platformUserAgent,
    environment,
    fallbackUserAgent: '',
  });
  if (userAgent) {
    throw new BrowserRuntimePolicyError(
      'Fingerprint Chromium owns User-Agent and Client Hints',
      'fingerprint_browser_user_agent_conflict',
    );
  }
  const customChromiumArgs = resolveCustomChromiumArgs({ commandLine, environment });
  const chromiumArgs = [];
  if (truthy(environment.GEOPRESS_CHROMIUM_NO_SANDBOX)) {
    chromiumArgs.push('--no-sandbox', '--disable-setuid-sandbox');
  }
  chromiumArgs.push(...customChromiumArgs.args);

  const launchOptions = { headless: false };
  if (chromiumArgs.length > 0) launchOptions.args = chromiumArgs;

  return Object.freeze({
    persona: personaPolicy.id,
    personaPolicy,
    engineID,
    egressID,
    networkProfile,
    hostPlatform,
    hostArchitecture,
    commandLine: Object.freeze({ ...commandLine }),
    environment,
    launchOptions: Object.freeze(launchOptions),
    descriptor: Object.freeze({
      persona: personaPolicy.id,
      personaRole: 'host_policy',
      engine: engineID,
      egress: egressID,
      ...networkProfile.descriptor,
      hostPlatform,
      hostArchitecture,
      headless: false,
      locale: personaPolicy.locale,
      timezoneId: personaPolicy.timezoneId,
      browserSource: 'pinned_fingerprint_artifact',
      userAgentSource: 'fingerprint_engine',
      customChromiumArgsSource: customChromiumArgs.source,
      customChromiumArgCount: customChromiumArgs.args.length,
    }),
  });
}

export async function launchPersistentBrowserContext({
  playwright,
  profileDir,
  purpose,
  runtimePolicy = resolveBrowserRuntimePolicy(),
  egressAdapters,
} = {}) {
  if (!playwright?.chromium?.launchPersistentContext) {
    throw new TypeError('playwright.chromium.launchPersistentContext is required');
  }
  const resolvedProfileDir = path.resolve(requiredString(profileDir, 'profileDir'));
  const resolvedPurpose = requiredString(purpose, 'purpose');
  const identity = resolveBrowserIdentity({
    commandLine: runtimePolicy.commandLine,
    environment: runtimePolicy.environment,
    profileDir: resolvedProfileDir,
    requireFingerprintSeed: true,
  });
  const networkIdentity = Object.freeze({
    ...identity.descriptor,
    networkCommandLine: runtimePolicy.commandLine,
    networkEnvironment: runtimePolicy.environment,
  });
  const persona = materializeBrowserPersona({
    policy: runtimePolicy.personaPolicy,
    fingerprintSeed: identity.fingerprintSeed,
  });
  const baseLaunchOptions = Object.freeze({
    ...runtimePolicy.launchOptions,
    ...persona.launchOptions,
    args: Object.freeze([...(runtimePolicy.launchOptions.args || []), ...persona.browserArgs]),
  });
  const engine = await resolveBrowserEngine({
    engineID: runtimePolicy.engineID,
    commandLine: runtimePolicy.commandLine,
    environment: runtimePolicy.environment,
    hostPlatform: runtimePolicy.hostPlatform,
    hostArchitecture: runtimePolicy.hostArchitecture,
    persona: persona.id,
    identity,
    baseLaunchOptions,
  });
  const lease = await acquireBrowserProfileLease({
    profileDir: resolvedProfileDir,
    purpose: resolvedPurpose,
    persona: runtimePolicy.persona,
    engine: engine.id,
    egress: runtimePolicy.egressID,
    identityRevision: identity.revision,
  });

  let egress;
  let context;
  try {
    egress = await openNetworkEgressSession({
      adapterID: runtimePolicy.egressID,
      identity: networkIdentity,
      purpose: resolvedPurpose,
      adapters: egressAdapters,
    });
    await egress.assertHealthy();
    if (engine.launchOptions.proxy && egress.contextOptions.proxy) {
      throw new BrowserRuntimePolicyError('Browser engine and network egress both own proxy configuration', 'browser_proxy_conflict');
    }
    const effectiveLaunchOptions = Object.freeze({ ...engine.launchOptions, ...egress.contextOptions });
    context = await playwright.chromium.launchPersistentContext(resolvedProfileDir, effectiveLaunchOptions);
  } catch (error) {
    await egress?.close().catch(() => undefined);
    await lease.release();
    throw error;
  }

  const effectiveDescriptor = Object.freeze({
    ...runtimePolicy.descriptor,
    ...identity.descriptor,
    ...persona.descriptor,
    ...engine.descriptor,
    ...egress.descriptor,
    purpose: resolvedPurpose,
  });
  let closePromise;
  return Object.freeze({
    context,
    descriptor: effectiveDescriptor,
    leasePath: lease.leasePath,
    assertEgressHealthy: () => egress.assertHealthy(),
    close() {
      if (!closePromise) {
        closePromise = closeManagedBrowserResources(context, egress, lease);
      }
      return closePromise;
    },
  });
}

export async function acquireBrowserProfileLease({
  profileDir,
  purpose,
  persona = DEFAULT_BROWSER_PERSONA,
  engine = FINGERPRINT_DESKTOP_CHROMIUM_ENGINE,
  egress = LOCAL_DIRECT_EGRESS,
  identityRevision = 'v1',
} = {}) {
  const resolvedProfileDir = path.resolve(requiredString(profileDir, 'profileDir'));
  const resolvedPurpose = requiredString(purpose, 'purpose');
  const leasePath = `${resolvedProfileDir}.geopress-browser-lease`;
  const token = randomUUID();
  const owner = {
    token,
    pid: process.pid,
    hostname: os.hostname(),
    purpose: resolvedPurpose,
    persona,
    engine,
    egress,
    identityRevision,
    startedAt: new Date().toISOString(),
  };

  await mkdir(resolvedProfileDir, { recursive: true });
  try {
    await mkdir(leasePath, { mode: 0o700 });
  } catch (error) {
    if (error?.code !== 'EEXIST') throw error;
    const currentOwner = await readBrowserProfileLease(leasePath);
    const ownerLabel = [currentOwner.purpose, currentOwner.hostname, currentOwner.pid].filter(Boolean).join('/');
    throw new BrowserProfileLeaseError(
      `browser profile is already in use${ownerLabel ? ` by ${ownerLabel}` : ''}`,
      leasePath,
      currentOwner,
    );
  }

  const ownerFile = path.join(leasePath, 'owner.json');
  try {
    await writeFile(ownerFile, JSON.stringify(owner, null, 2), { encoding: 'utf8', mode: 0o600 });
  } catch (error) {
    await rm(leasePath, { recursive: true, force: true }).catch(() => undefined);
    throw error;
  }

  installExitCleanup();
  activeProfileLeases.set(leasePath, owner);
  let released = false;
  return Object.freeze({
    leasePath,
    owner: Object.freeze({ ...owner }),
    async release() {
      if (released) return;
      released = true;
      const currentOwner = await readBrowserProfileLease(leasePath);
      if (currentOwner.token === token) {
        await rm(leasePath, { recursive: true, force: true });
      }
      activeProfileLeases.delete(leasePath);
    },
  });
}

async function closeManagedBrowserResources(context, egress, lease) {
  let primaryError;
  for (const close of [
    () => context.close(),
    () => egress.close(),
    () => lease.release(),
  ]) {
    try {
      await close();
    } catch (error) {
      primaryError ||= error;
    }
  }
  if (primaryError) throw primaryError;
}

export async function readBrowserProfileLease(leasePath) {
  try {
    const raw = await readFile(path.join(leasePath, 'owner.json'), 'utf8');
    const owner = JSON.parse(raw);
    return owner && typeof owner === 'object' ? owner : {};
  } catch {
    return {};
  }
}

function installExitCleanup() {
  if (exitCleanupInstalled) return;
  exitCleanupInstalled = true;
  process.once('exit', () => {
    for (const [leasePath, owner] of activeProfileLeases) {
      try {
        const currentOwner = JSON.parse(readFileSync(path.join(leasePath, 'owner.json'), 'utf8'));
        if (currentOwner?.token === owner.token) {
          rmSync(leasePath, { recursive: true, force: true });
        }
      } catch {
        // A missing or replaced lease must never be removed by the previous owner.
      }
    }
  });
}

function truthy(value) {
  return ['1', 'true', 'yes'].includes(String(value).toLowerCase());
}

function firstNonEmpty(...values) {
  for (const value of values) {
    if (typeof value === 'string' && value.trim()) return value.trim();
  }
  return '';
}

function requiredString(value, name) {
  if (typeof value === 'string' && value.trim()) return value.trim();
  throw new TypeError(`${name} is required`);
}
