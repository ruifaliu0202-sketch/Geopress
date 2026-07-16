export const LINUX_HOME_BROWSER_PERSONA = 'cn_home_linux_desktop';
export const DEFAULT_BROWSER_PERSONA = LINUX_HOME_BROWSER_PERSONA;

const linuxDesktopCohorts = Object.freeze([
  Object.freeze({
    id: 'linux_fhd_100',
    viewport: Object.freeze({ width: 1536, height: 864 }),
    screen: Object.freeze({ width: 1920, height: 1080 }),
    deviceScaleFactor: 1,
  }),
  Object.freeze({
    id: 'linux_fhd_125',
    viewport: Object.freeze({ width: 1365, height: 768 }),
    screen: Object.freeze({ width: 1536, height: 864 }),
    deviceScaleFactor: 1.25,
  }),
  Object.freeze({
    id: 'linux_qhd_125',
    viewport: Object.freeze({ width: 1600, height: 900 }),
    screen: Object.freeze({ width: 2048, height: 1152 }),
    deviceScaleFactor: 1.25,
  }),
  Object.freeze({
    id: 'linux_hd_100',
    viewport: Object.freeze({ width: 1280, height: 680 }),
    screen: Object.freeze({ width: 1366, height: 768 }),
    deviceScaleFactor: 1,
  }),
]);

const browserPersonas = Object.freeze({
  [LINUX_HOME_BROWSER_PERSONA]: Object.freeze({
    id: LINUX_HOME_BROWSER_PERSONA,
    requiredHostPlatform: 'linux',
    requiredHostArchitecture: 'x64',
    locale: 'zh-CN',
    acceptLanguage: 'zh-CN,zh',
    timezoneId: 'Asia/Shanghai',
    cohorts: linuxDesktopCohorts,
  }),
});

export class BrowserPersonaError extends Error {
  constructor(message, code, details = {}) {
    super(message);
    this.name = 'BrowserPersonaError';
    this.code = code;
    this.details = details;
  }
}

export function resolveBrowserPersonaPolicy({
  personaID = DEFAULT_BROWSER_PERSONA,
  hostPlatform = process.platform,
  hostArchitecture = process.arch,
} = {}) {
  const persona = browserPersonas[personaID];
  if (!persona) {
    throw new BrowserPersonaError(
      `Unsupported browser persona: ${personaID}`,
      'unsupported_browser_persona',
      { persona: personaID },
    );
  }
  if (hostPlatform !== persona.requiredHostPlatform) {
    throw new BrowserPersonaError(
      `Browser persona ${persona.id} requires ${persona.requiredHostPlatform} but the worker host is ${hostPlatform}`,
      'browser_persona_host_mismatch',
      { persona: persona.id, hostPlatform },
    );
  }
  if (hostArchitecture !== persona.requiredHostArchitecture) {
    throw new BrowserPersonaError(
      `Browser persona ${persona.id} requires ${persona.requiredHostArchitecture} but the worker architecture is ${hostArchitecture}`,
      'browser_persona_architecture_mismatch',
      { persona: persona.id, hostArchitecture },
    );
  }
  return persona;
}

export function materializeBrowserPersona({ policy, fingerprintSeed } = {}) {
  if (!policy?.cohorts?.length) {
    throw new TypeError('browser persona policy with cohorts is required');
  }
  if (!Number.isInteger(fingerprintSeed) || fingerprintSeed <= 0 || fingerprintSeed > 0xffffffff) {
    throw new BrowserPersonaError(
      'Browser persona cohort requires a non-zero 32-bit fingerprint seed',
      'browser_persona_identity_required',
    );
  }

  const cohort = policy.cohorts[fingerprintSeed % policy.cohorts.length];
  return Object.freeze({
    id: policy.id,
    cohort: cohort.id,
    browserArgs: Object.freeze([
      `--lang=${policy.locale}`,
      `--accept-lang=${policy.acceptLanguage}`,
      `--timezone=${policy.timezoneId}`,
    ]),
    launchOptions: Object.freeze({
      headless: false,
      viewport: Object.freeze({ ...cohort.viewport }),
      screen: Object.freeze({ ...cohort.screen }),
      deviceScaleFactor: cohort.deviceScaleFactor,
      colorScheme: 'light',
      hasTouch: false,
      permissions: Object.freeze([]),
      serviceWorkers: 'allow',
    }),
    descriptor: Object.freeze({
      persona: policy.id,
      personaRole: 'host_policy',
      surfaceCohort: cohort.id,
      surfaceCohortSource: 'browser_identity_group',
      locale: policy.locale,
      timezoneId: policy.timezoneId,
      viewport: Object.freeze({ ...cohort.viewport }),
      screen: Object.freeze({ ...cohort.screen }),
      deviceScaleFactor: cohort.deviceScaleFactor,
      headless: false,
    }),
  });
}
