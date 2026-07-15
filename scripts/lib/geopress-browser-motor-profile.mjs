import { createHash, randomBytes } from 'node:crypto';

export const DEFAULT_DESKTOP_MOTOR_PROFILE = 'balanced_desktop_v1';

const profileCatalog = Object.freeze({
  balanced_desktop_v1: Object.freeze({
    id: 'balanced_desktop_v1',
    durationInterceptMs: 95,
    durationSlopeMs: 150,
    minimumMoveMs: 180,
    maximumMoveMs: 1250,
    frameIntervalMs: 16,
    baseAccuracy: 0.93,
    baseDwellMs: 105,
    baseHoldMs: 72,
    correctionProbability: 0.12,
    curveScale: 0.13,
  }),
  deliberate_desktop_v1: Object.freeze({
    id: 'deliberate_desktop_v1',
    durationInterceptMs: 125,
    durationSlopeMs: 175,
    minimumMoveMs: 220,
    maximumMoveMs: 1450,
    frameIntervalMs: 16,
    baseAccuracy: 0.96,
    baseDwellMs: 135,
    baseHoldMs: 82,
    correctionProbability: 0.08,
    curveScale: 0.1,
  }),
});

export class BrowserMotorProfileError extends Error {
  constructor(message, code) {
    super(message);
    this.name = 'BrowserMotorProfileError';
    this.code = code;
  }
}

export function resolveDesktopMotorProfile({
  commandLine = {},
  environment = process.env,
  sessionEntropy,
} = {}) {
  const profileID = firstNonEmpty(
    commandLine['motor-profile'],
    environment.GEOPRESS_BROWSER_MOTOR_PROFILE,
    DEFAULT_DESKTOP_MOTOR_PROFILE,
  );
  const base = profileCatalog[profileID];
  if (!base) {
    throw new BrowserMotorProfileError(`Unsupported desktop motor profile: ${profileID}`, 'unsupported_motor_profile');
  }

  const identityRevision = firstNonEmpty(
    commandLine['browser-identity-revision'],
    environment.GEOPRESS_BROWSER_IDENTITY_REVISION,
    'v1',
  );
  const identityKey = browserIdentityKey(commandLine);
  const stableDigest = digest(JSON.stringify(['geopress-motor-profile', profileID, identityRevision, identityKey]));
  const speedFactor = round(0.88 + unit(stableDigest, 0) * 0.24, 4);
  const accuracy = round(clamp(base.baseAccuracy + (unit(stableDigest, 1) - 0.5) * 0.08, 0.84, 0.985), 4);
  const dwellFactor = round(0.88 + unit(stableDigest, 2) * 0.28, 4);
  const curveFactor = round(0.82 + unit(stableDigest, 3) * 0.36, 4);
  const entropy = sessionEntropy === undefined ? randomBytes(16).toString('hex') : String(sessionEntropy);
  const sessionSeed = digest(JSON.stringify(['geopress-motor-session', stableDigest.toString('hex'), entropy])).readUInt32BE(0) || 1;

  return Object.freeze({
    id: base.id,
    identityRevision,
    durationInterceptMs: base.durationInterceptMs,
    durationSlopeMs: base.durationSlopeMs,
    minimumMoveMs: base.minimumMoveMs,
    maximumMoveMs: base.maximumMoveMs,
    frameIntervalMs: base.frameIntervalMs,
    accuracy,
    speedFactor,
    dwellFactor,
    curveFactor,
    baseDwellMs: base.baseDwellMs,
    baseHoldMs: base.baseHoldMs,
    correctionProbability: round(clamp(base.correctionProbability + (0.94 - accuracy) * 0.7, 0.04, 0.22), 4),
    curveScale: base.curveScale,
    sessionSeed,
    descriptor: Object.freeze({
      motorProfile: base.id,
      motorProfileRevision: identityRevision,
      speedFactor,
      accuracy,
      dwellFactor,
      curveFactor,
    }),
  });
}

export function createSeededRandom(seed) {
  let state = (Number(seed) >>> 0) || 0x9e3779b9;
  return () => {
    state ^= state << 13;
    state ^= state >>> 17;
    state ^= state << 5;
    return (state >>> 0) / 0x100000000;
  };
}

export function sampleRange(random, minimum, maximum) {
  const min = Number(minimum);
  const max = Number(maximum);
  if (!Number.isFinite(min) || !Number.isFinite(max) || max < min) {
    throw new TypeError('sample range requires finite ordered bounds');
  }
  return min + (max - min) * clamp(Number(random()), 0, 0.999999999);
}

function browserIdentityKey(commandLine) {
  const workspaceID = firstNonEmpty(commandLine['workspace-id']);
  const accountID = firstNonEmpty(commandLine['account-id']);
  if (workspaceID && accountID) return JSON.stringify(['workspace_account', workspaceID, accountID]);
  return JSON.stringify(['profile', firstNonEmpty(commandLine['profile-dir'], 'manual_worker')]);
}

function digest(value) {
  return createHash('sha256').update(value).digest();
}

function unit(buffer, index) {
  return buffer.readUInt32BE(index * 4) / 0xffffffff;
}

function firstNonEmpty(...values) {
  for (const value of values) {
    if (typeof value === 'string' && value.trim()) return value.trim();
  }
  return '';
}

function clamp(value, minimum, maximum) {
  return Math.min(maximum, Math.max(minimum, value));
}

function round(value, digits) {
  const scale = 10 ** digits;
  return Math.round(value * scale) / scale;
}
