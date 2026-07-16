import { access, readFile } from 'node:fs/promises';
import { constants as fsConstants } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { loadBrowserArtifactManifest } from './geopress-browser-artifact.mjs';

export const FINGERPRINT_DESKTOP_CHROMIUM_ENGINE = 'fingerprint_desktop_chromium';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const defaultManifestPath = path.resolve(scriptDir, '..', '..', 'deploy', 'browser', 'fingerprint-chromium-linux-x64.json');
const defaultInstallRoot = path.resolve(scriptDir, '..', '..', 'runtime', 'browser-engines');

export class BrowserEngineError extends Error {
  constructor(message, code, details = {}) {
    super(message);
    this.name = 'BrowserEngineError';
    this.code = code;
    this.details = details;
  }
}

export async function resolveBrowserEngine({
  engineID = FINGERPRINT_DESKTOP_CHROMIUM_ENGINE,
  commandLine = {},
  environment = process.env,
  hostPlatform = process.platform,
  hostArchitecture = process.arch,
  persona,
  identity,
  baseLaunchOptions = {},
} = {}) {
  if (engineID !== FINGERPRINT_DESKTOP_CHROMIUM_ENGINE) {
    throw new BrowserEngineError(
      `Managed browser workers require ${FINGERPRINT_DESKTOP_CHROMIUM_ENGINE}`,
      'fingerprint_browser_required',
      { requestedEngine: engineID },
    );
  }
  if (hostPlatform !== 'linux' || hostArchitecture !== 'x64' || persona !== 'cn_home_linux_desktop') {
    throw new BrowserEngineError(
      'Fingerprint desktop Chromium requires the visible Linux x64 home-desktop persona',
      'fingerprint_browser_host_mismatch',
      { hostPlatform, hostArchitecture, persona },
    );
  }
  if (!identity || !Number.isInteger(identity.fingerprintSeed)) {
    throw new BrowserEngineError('Fingerprint desktop Chromium requires an account identity seed', 'fingerprint_browser_identity_required');
  }
  if (baseLaunchOptions.userAgent) {
    throw new BrowserEngineError('Fingerprint desktop Chromium owns the browser user agent', 'fingerprint_browser_user_agent_conflict');
  }

  const manifestPath = firstNonEmpty(commandLine['fingerprint-manifest'], environment.GEOPRESS_FINGERPRINT_CHROMIUM_MANIFEST, defaultManifestPath);
  const manifest = await loadBrowserArtifactManifest(manifestPath);
  const executablePath = firstNonEmpty(
    commandLine['fingerprint-chrome-path'],
    environment.GEOPRESS_FINGERPRINT_CHROMIUM_PATH,
    await discoverInstalledExecutable({ environment, manifest }),
  );
  if (!executablePath) {
    throw new BrowserEngineError('Fingerprint Chromium executable is not configured', 'fingerprint_chromium_path_required');
  }
  try {
    await access(executablePath, fsConstants.X_OK);
  } catch {
    throw new BrowserEngineError('Fingerprint Chromium executable is not accessible', 'fingerprint_chromium_not_executable');
  }

  const baseArgs = Array.isArray(baseLaunchOptions.args)
    ? baseLaunchOptions.args.filter((value) => value !== '--disable-blink-features=AutomationControlled')
    : [];
  const launchOptions = {
    ...baseLaunchOptions,
    executablePath,
    headless: false,
    args: [
      ...baseArgs,
      `${manifest.launchContract.fingerprintFlag}=${identity.fingerprintSeed}`,
      `--fingerprint-platform=${manifest.launchContract.platform}`,
      `--fingerprint-brand=${manifest.launchContract.brand}`,
      `--fingerprint-brand-version=${manifest.launchContract.brandVersion}`,
    ],
  };
  delete launchOptions.channel;
  delete launchOptions.userAgent;

  return Object.freeze({
    id: engineID,
    launchOptions: freezeLaunchOptions(launchOptions),
    descriptor: Object.freeze({
      engine: engineID,
      browserBuild: manifest.chromiumVersion,
      sourceTag: manifest.upstream.sourceTag,
      sourceCommit: manifest.upstream.sourceCommit,
      artifactSha256: manifest.artifact.sha256,
      fingerprintConfigured: true,
    }),
  });
}

async function discoverInstalledExecutable({ environment, manifest }) {
  const installRoot = firstNonEmpty(environment.GEOPRESS_FINGERPRINT_CHROMIUM_INSTALL_ROOT, defaultInstallRoot);
  const recordPath = path.join(
    installRoot,
    `fingerprint-chromium-${manifest.chromiumVersion}-linux-x64`,
    'geopress-install.json',
  );
  let record;
  try {
    record = JSON.parse(await readFile(recordPath, 'utf8'));
  } catch {
    return '';
  }
  if (
    record?.engine !== manifest.engine
    || record?.chromiumVersion !== manifest.chromiumVersion
    || record?.sourceCommit !== manifest.upstream.sourceCommit
    || record?.artifactSha256 !== manifest.artifact.sha256
  ) {
    throw new BrowserEngineError(
      'Fingerprint Chromium install record does not match the pinned artifact manifest',
      'fingerprint_chromium_install_mismatch',
    );
  }
  return typeof record.executablePath === 'string' ? record.executablePath.trim() : '';
}

function freezeLaunchOptions(options) {
  const result = { ...options };
  if (Array.isArray(result.args)) result.args = Object.freeze([...result.args]);
  if (result.viewport) result.viewport = Object.freeze({ ...result.viewport });
  if (result.screen) result.screen = Object.freeze({ ...result.screen });
  if (result.proxy) result.proxy = Object.freeze({ ...result.proxy });
  return Object.freeze(result);
}

function firstNonEmpty(...values) {
  for (const value of values) {
    if (typeof value === 'string' && value.trim()) return value.trim();
  }
  return '';
}
