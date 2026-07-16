import { randomUUID } from 'node:crypto';

import { LOCAL_NETWORK_CLASS, resolveNetworkProfile } from './geopress-network-profile.mjs';

export const LOCAL_DIRECT_EGRESS = 'local_direct';
export const DATACENTER_DIRECT_EGRESS = 'datacenter_direct';

const SAFE_DESCRIPTOR_KEYS = new Set([
  'adapter',
  'mode',
  'region',
  'carrierClass',
  'routeGeneration',
  'routeSession',
  'affinity',
  'proxyConfigured',
  'networkProfileRevision',
  'networkProfileScope',
  'networkProfileSource',
  'networkClass',
  'networkCountry',
  'networkRegion',
  'networkCarrierClass',
  'networkASN',
  'networkTimezone',
]);

export class NetworkEgressError extends Error {
  constructor(message, code, details = {}) {
    super(message);
    this.name = 'NetworkEgressError';
    this.code = code;
    this.details = details;
  }
}

export function createLocalDirectEgressAdapter() {
  return Object.freeze({
    id: LOCAL_DIRECT_EGRESS,
    async openSession({ networkProfile } = {}) {
      const routeSession = randomUUID();
      return {
        contextOptions: {},
        descriptor: {
          adapter: LOCAL_DIRECT_EGRESS,
          mode: 'direct',
          networkClass: networkProfile?.networkClass || LOCAL_NETWORK_CLASS,
          routeGeneration: 1,
          routeSession,
          affinity: 'worker_local',
          proxyConfigured: false,
        },
        async assertHealthy() {},
        async close() {},
      };
    },
  });
}

// Kept for workers that explicitly request the legacy adapter id.
export function createDatacenterDirectEgressAdapter() {
  const adapter = createLocalDirectEgressAdapter();
  return Object.freeze({ ...adapter, id: DATACENTER_DIRECT_EGRESS });
}

export async function openNetworkEgressSession({
  adapterID = LOCAL_DIRECT_EGRESS,
  identity,
  purpose,
  adapters = [createLocalDirectEgressAdapter(), createDatacenterDirectEgressAdapter()],
} = {}) {
  const adapter = adapters.find((candidate) => candidate?.id === adapterID);
  if (!adapter || typeof adapter.openSession !== 'function') {
    throw new NetworkEgressError(`Unsupported network egress adapter: ${adapterID}`, 'unsupported_network_egress');
  }
  const networkProfile = resolveNetworkProfile({
    commandLine: identity?.networkCommandLine || {},
    environment: identity?.networkEnvironment || process.env,
  });
  const opened = await adapter.openSession({ identity, purpose, networkProfile });
  if (!opened || typeof opened !== 'object') {
    throw new NetworkEgressError('Network egress adapter returned an invalid session', 'invalid_network_egress_session');
  }
  const contextOptions = validateContextOptions(opened.contextOptions || {});
  const descriptor = sanitizeDescriptor({
    ...networkProfile.descriptor,
    ...(opened.descriptor || {}),
    adapter: adapter.id,
  }, contextOptions);
  let closed = false;
  return Object.freeze({
    adapterID: adapter.id,
    contextOptions: Object.freeze(contextOptions),
    descriptor: Object.freeze(descriptor),
    async assertHealthy() {
      if (closed) throw new NetworkEgressError('Network egress session is closed', 'network_egress_closed');
      if (typeof opened.assertHealthy === 'function') await opened.assertHealthy();
    },
    async close() {
      if (closed) return;
      closed = true;
      if (typeof opened.close === 'function') await opened.close();
    },
  });
}

function validateContextOptions(options) {
  const keys = Object.keys(options);
  if (keys.some((key) => key !== 'proxy')) {
    throw new NetworkEgressError('Network egress may only contribute Playwright proxy options', 'invalid_network_egress_options');
  }
  if (options.proxy !== undefined && (!options.proxy || typeof options.proxy !== 'object')) {
    throw new NetworkEgressError('Network egress proxy option must be an object', 'invalid_network_egress_proxy');
  }
  return options.proxy ? { proxy: Object.freeze({ ...options.proxy }) } : {};
}

function sanitizeDescriptor(input, contextOptions) {
  const result = {};
  for (const [key, value] of Object.entries(input)) {
    if (SAFE_DESCRIPTOR_KEYS.has(key) && ['string', 'number', 'boolean'].includes(typeof value)) {
      result[key] = value;
    }
  }
  result.adapter ||= LOCAL_DIRECT_EGRESS;
  result.proxyConfigured = Boolean(contextOptions.proxy);
  return result;
}
