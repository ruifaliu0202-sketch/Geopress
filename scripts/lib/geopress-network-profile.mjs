const PROFILE_VALUE = /^[a-zA-Z0-9._:/+-]{1,96}$/;
const PROFILE_KEYS = [
  'revision',
  'scope',
  'source',
  'networkClass',
  'country',
  'region',
  'carrierClass',
  'asn',
  'timezone',
];

export const DEFAULT_NETWORK_PROFILE_REVISION = 'v1';
export const LOCAL_NETWORK_CLASS = 'local';

export class NetworkProfileError extends Error {
  constructor(message, code, details = {}) {
    super(message);
    this.name = 'NetworkProfileError';
    this.code = code;
    this.details = details;
  }
}

export function resolveNetworkProfile({ commandLine = {}, environment = process.env } = {}) {
  const raw = firstNonEmpty(
    commandLine['browser-network-profile-json'],
    environment.GEOPRESS_BROWSER_NETWORK_PROFILE_JSON,
  );
  let configured = {};
  if (raw) {
    if (raw.length > 4096 || /[\0\r\n]/.test(raw)) {
      throw new NetworkProfileError('Browser network profile is too large or contains a control character', 'invalid_network_profile');
    }
    try {
      configured = JSON.parse(raw);
    } catch (error) {
      throw new NetworkProfileError(
        'Browser network profile must be a valid JSON object',
        'invalid_network_profile_json',
        { cause: error.message },
      );
    }
    if (!configured || Array.isArray(configured) || typeof configured !== 'object') {
      throw new NetworkProfileError('Browser network profile must be a JSON object', 'invalid_network_profile');
    }
  }

  const profile = {
    revision: firstNonEmpty(configured.revision, commandLine['browser-network-profile-revision'], environment.GEOPRESS_BROWSER_NETWORK_PROFILE_REVISION, DEFAULT_NETWORK_PROFILE_REVISION),
    scope: firstNonEmpty(configured.scope, commandLine['browser-network-profile-scope'], environment.GEOPRESS_BROWSER_NETWORK_PROFILE_SCOPE, 'identity_group'),
    source: firstNonEmpty(configured.source, commandLine['browser-network-profile-source'], environment.GEOPRESS_BROWSER_NETWORK_PROFILE_SOURCE, 'runtime_default'),
    networkClass: firstNonEmpty(configured.networkClass, commandLine['browser-network-class'], environment.GEOPRESS_BROWSER_NETWORK_CLASS, LOCAL_NETWORK_CLASS),
    country: firstNonEmpty(configured.country, commandLine['browser-network-country'], environment.GEOPRESS_BROWSER_NETWORK_COUNTRY),
    region: firstNonEmpty(configured.region, commandLine['browser-network-region'], environment.GEOPRESS_BROWSER_NETWORK_REGION),
    carrierClass: firstNonEmpty(configured.carrierClass, commandLine['browser-network-carrier-class'], environment.GEOPRESS_BROWSER_NETWORK_CARRIER_CLASS),
    asn: firstNonEmpty(configured.asn, commandLine['browser-network-asn'], environment.GEOPRESS_BROWSER_NETWORK_ASN),
    timezone: firstNonEmpty(configured.timezone, commandLine['browser-network-timezone'], environment.GEOPRESS_BROWSER_NETWORK_TIMEZONE),
  };

  for (const key of PROFILE_KEYS) {
    if (!profile[key]) continue;
    if (!PROFILE_VALUE.test(profile[key])) {
      throw new NetworkProfileError(`Invalid browser network profile ${key}`, 'invalid_network_profile_value', { key });
    }
  }
  if (!['identity_group', 'account', 'worker'].includes(profile.scope)) {
    throw new NetworkProfileError('Browser network profile scope is unsupported', 'invalid_network_profile_scope');
  }
  if (!['local', 'residential', 'mobile', 'datacenter', 'unknown'].includes(profile.networkClass)) {
    throw new NetworkProfileError('Browser network class is unsupported', 'invalid_network_class');
  }

  return Object.freeze({
    ...profile,
    descriptor: Object.freeze({
      networkProfileRevision: profile.revision,
      networkProfileScope: profile.scope,
      networkProfileSource: profile.source,
      networkClass: profile.networkClass,
      networkCountry: profile.country,
      networkRegion: profile.region,
      networkCarrierClass: profile.carrierClass,
      networkASN: profile.asn,
      networkTimezone: profile.timezone,
    }),
  });
}

function firstNonEmpty(...values) {
  for (const value of values) {
    if (typeof value === 'string' && value.trim()) return value.trim();
  }
  return '';
}
