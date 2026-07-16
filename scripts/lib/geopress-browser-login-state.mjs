const RETAINED_START_KEYS = [
  'sessionId',
  'loginUrl',
  'profileDir',
  'stateFile',
  'leaseFile',
  'platform',
  'startedAt',
  'alreadyLoggedIn',
  'qrScreenshotData',
  'qrSelector',
];

export function mergeBrowserLoginState(initial, update) {
  if (!initial || typeof initial !== 'object' || !update || typeof update !== 'object') {
    throw new TypeError('initial browser login state and update are required');
  }
  const retained = {};
  for (const key of RETAINED_START_KEYS) {
    if (initial[key] !== undefined) retained[key] = initial[key];
  }
  const result = { ...retained, ...update };
  if (result.loggedIn || result.timedOut) {
    result.qrScreenshotData = '';
    result.qrSelector = '';
  }
  return result;
}

export function resolveBrowserLoginLeaseDeadline(rawLease, sessionId, fallbackDeadline) {
  if (!rawLease || typeof rawLease !== 'object') return fallbackDeadline;
  if (rawLease.sessionId && rawLease.sessionId !== sessionId) return fallbackDeadline;
  const expiresAt = Date.parse(String(rawLease.expiresAt || ''));
  return Number.isFinite(expiresAt) ? expiresAt : fallbackDeadline;
}
