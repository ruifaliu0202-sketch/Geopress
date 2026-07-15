import { randomUUID } from 'node:crypto';
import { readFileSync, rmSync } from 'node:fs';
import { mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';

import {
  FINGERPRINT_DESKTOP_CHROMIUM_ENGINE,
  STOCK_CHROMIUM_ENGINE,
  resolveBrowserEngine,
} from './geopress-browser-engine.mjs';
import { resolveBrowserIdentity } from './geopress-browser-identity.mjs';
import {
  DATACENTER_DIRECT_EGRESS,
  openNetworkEgressSession,
} from './geopress-network-egress.mjs';

export const DEFAULT_BROWSER_PERSONA = 'cn_managed_desktop';
export const LINUX_HOME_BROWSER_PERSONA = 'cn_home_linux_desktop';
export const WINDOWS_HOME_BROWSER_PERSONA = 'cn_home_windows_desktop';

const browserPersonas = Object.freeze({
  [DEFAULT_BROWSER_PERSONA]: Object.freeze({
    id: DEFAULT_BROWSER_PERSONA,
    requiredHostPlatforms: [],
    requiredHostArchitectures: [],
    forceHeaded: false,
    locale: 'zh-CN',
    timezoneId: 'Asia/Shanghai',
    viewport: Object.freeze({ width: 1440, height: 960 }),
    screen: Object.freeze({ width: 1440, height: 960 }),
    deviceScaleFactor: 1,
  }),
  [LINUX_HOME_BROWSER_PERSONA]: Object.freeze({
    id: LINUX_HOME_BROWSER_PERSONA,
    requiredHostPlatforms: ['linux'],
    requiredHostArchitectures: ['x64'],
    forceHeaded: true,
    locale: 'zh-CN',
    timezoneId: 'Asia/Shanghai',
    viewport: Object.freeze({ width: 1536, height: 864 }),
    screen: Object.freeze({ width: 1536, height: 864 }),
    deviceScaleFactor: 1.25,
  }),
  [WINDOWS_HOME_BROWSER_PERSONA]: Object.freeze({
    id: WINDOWS_HOME_BROWSER_PERSONA,
    requiredHostPlatforms: ['win32'],
    requiredHostArchitectures: ['x64'],
    forceHeaded: true,
    locale: 'zh-CN',
    timezoneId: 'Asia/Shanghai',
    viewport: Object.freeze({ width: 1536, height: 864 }),
    screen: Object.freeze({ width: 1536, height: 864 }),
    deviceScaleFactor: 1.25,
  }),
});

const MAX_CUSTOM_CHROMIUM_ARGS = 64;
const MAX_CUSTOM_CHROMIUM_ARG_LENGTH = 2048;
const RUNTIME_OWNED_CHROMIUM_ARGS = new Set([
  '--disable-blink-features',
  '--disable-setuid-sandbox',
  '--force-device-scale-factor',
  '--fingerprint',
  '--fingerprint-brand',
  '--fingerprint-brand-version',
  '--fingerprint-platform',
  '--fingerprint-platform-version',
  '--headless',
  '--lang',
  '--no-sandbox',
  '--no-startup-window',
  '--profile-directory',
  '--remote-debugging-pipe',
  '--remote-debugging-port',
  '--user-data-dir',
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
    if (RUNTIME_OWNED_CHROMIUM_ARGS.has(name)) {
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
  const engineID = firstNonEmpty(commandLine['browser-engine'], environment.GEOPRESS_BROWSER_ENGINE, STOCK_CHROMIUM_ENGINE);
  const egressID = firstNonEmpty(commandLine['browser-egress'], environment.GEOPRESS_BROWSER_EGRESS, DATACENTER_DIRECT_EGRESS);
  const persona = browserPersonas[personaID];
  if (!persona) {
    throw new BrowserRuntimePolicyError(
      `Unsupported browser persona: ${personaID}`,
      'unsupported_browser_persona',
      { persona: personaID },
    );
  }

  validatePersonaHost(persona, hostPlatform, hostArchitecture);

  const executablePath = firstNonEmpty(commandLine['chrome-path'], environment.GEOPRESS_CHROME_PATH);
  const channel = executablePath ? '' : firstNonEmpty(commandLine['browser-channel'], environment.GEOPRESS_BROWSER_CHANNEL);
  const userAgent = resolveBrowserUserAgent({
    commandLineUserAgent: commandLine['user-agent'],
    platformUserAgent,
    environment,
    // Runtime contexts use the browser-native UA unless an explicit compatible override is configured.
    fallbackUserAgent: '',
  });
  const headless = persona.forceHeaded ? false : resolveHeadless(commandLine, environment);
  const customChromiumArgs = resolveCustomChromiumArgs({ commandLine, environment });
  // Keep the page-visible WebDriver signal consistent across every managed Chromium context.
  const chromiumArgs = ['--disable-blink-features=AutomationControlled'];
  if (truthy(environment.GEOPRESS_CHROMIUM_NO_SANDBOX)) {
    chromiumArgs.push('--no-sandbox', '--disable-setuid-sandbox');
  }
  chromiumArgs.push(...customChromiumArgs.args);

  const launchOptions = {
    headless,
    viewport: { ...persona.viewport },
    screen: { ...persona.screen },
    deviceScaleFactor: persona.deviceScaleFactor,
    locale: persona.locale,
    timezoneId: persona.timezoneId,
    colorScheme: 'light',
    hasTouch: false,
    permissions: [],
    serviceWorkers: 'allow',
  };
  if (executablePath) launchOptions.executablePath = executablePath;
  if (channel) launchOptions.channel = channel;
  if (userAgent) launchOptions.userAgent = userAgent;
  if (chromiumArgs.length > 0) launchOptions.args = chromiumArgs;

  return Object.freeze({
    persona: persona.id,
    engineID,
    egressID,
    hostPlatform,
    hostArchitecture,
    commandLine: Object.freeze({ ...commandLine }),
    environment,
    launchOptions: Object.freeze(launchOptions),
    descriptor: Object.freeze({
      persona: persona.id,
      engine: engineID,
      egress: egressID,
      hostPlatform,
      hostArchitecture,
      headless,
      locale: persona.locale,
      timezoneId: persona.timezoneId,
      viewport: { ...persona.viewport },
      screen: { ...persona.screen },
      deviceScaleFactor: persona.deviceScaleFactor,
      browserSource: executablePath ? 'executable_path' : channel ? `channel:${channel}` : 'playwright_default',
      userAgentSource: userAgent ? 'explicit_override' : 'browser_native',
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
  const fingerprintEngine = runtimePolicy.engineID === FINGERPRINT_DESKTOP_CHROMIUM_ENGINE;
  const identity = resolveBrowserIdentity({
    commandLine: runtimePolicy.commandLine,
    environment: runtimePolicy.environment,
    profileDir: resolvedProfileDir,
    requireFingerprintSeed: fingerprintEngine,
  });
  const engine = await resolveBrowserEngine({
    engineID: runtimePolicy.engineID,
    commandLine: runtimePolicy.commandLine,
    environment: runtimePolicy.environment,
    hostPlatform: runtimePolicy.hostPlatform,
    hostArchitecture: runtimePolicy.hostArchitecture,
    persona: runtimePolicy.persona,
    identity,
    baseLaunchOptions: runtimePolicy.launchOptions,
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
      identity: identity.descriptor,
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
  engine = STOCK_CHROMIUM_ENGINE,
  egress = DATACENTER_DIRECT_EGRESS,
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

function validatePersonaHost(persona, hostPlatform, hostArchitecture) {
  if (persona.requiredHostPlatforms.length > 0 && !persona.requiredHostPlatforms.includes(hostPlatform)) {
    throw new BrowserRuntimePolicyError(
      `Browser persona ${persona.id} requires ${persona.requiredHostPlatforms.join('/')} but the worker host is ${hostPlatform}`,
      'browser_persona_host_mismatch',
      { persona: persona.id, hostPlatform },
    );
  }
  if (persona.requiredHostArchitectures.length > 0 && !persona.requiredHostArchitectures.includes(hostArchitecture)) {
    throw new BrowserRuntimePolicyError(
      `Browser persona ${persona.id} requires ${persona.requiredHostArchitectures.join('/')} but the worker architecture is ${hostArchitecture}`,
      'browser_persona_architecture_mismatch',
      { persona: persona.id, hostArchitecture },
    );
  }
}

function resolveHeadless(commandLine, environment) {
  if (truthy(commandLine.headed)) return false;
  if (commandLine.headless !== undefined) return truthy(commandLine.headless);
  return !['0', 'false', 'no'].includes(String(environment.GEOPRESS_BROWSER_HEADLESS || 'true').toLowerCase());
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
