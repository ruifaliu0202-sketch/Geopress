export const DATACENTER_DIRECT_EGRESS = 'datacenter_direct';

const SAFE_DESCRIPTOR_KEYS = new Set([
  'adapter',
  'mode',
  'region',
  'carrierClass',
  'routeGeneration',
  'affinity',
  'proxyConfigured',
]);

export class NetworkEgressError extends Error {
  constructor(message, code, details = {}) {
    super(message);
    this.name = 'NetworkEgressError';
    this.code = code;
    this.details = details;
  }
}

export function createDatacenterDirectEgressAdapter() {
  return Object.freeze({
    id: DATACENTER_DIRECT_EGRESS,
    async openSession() {
      return {
        contextOptions: {},
        descriptor: {
          adapter: DATACENTER_DIRECT_EGRESS,
          mode: 'direct',
          proxyConfigured: false,
        },
        async assertHealthy() {},
        async close() {},
      };
    },
  });
}

export async function openNetworkEgressSession({
  adapterID = DATACENTER_DIRECT_EGRESS,
  identity,
  purpose,
  adapters = [createDatacenterDirectEgressAdapter()],
} = {}) {
  const adapter = adapters.find((candidate) => candidate?.id === adapterID);
  if (!adapter || typeof adapter.openSession !== 'function') {
    throw new NetworkEgressError(`Unsupported network egress adapter: ${adapterID}`, 'unsupported_network_egress');
  }
  const opened = await adapter.openSession({ identity, purpose });
  if (!opened || typeof opened !== 'object') {
    throw new NetworkEgressError('Network egress adapter returned an invalid session', 'invalid_network_egress_session');
  }
  const contextOptions = validateContextOptions(opened.contextOptions || {});
  const descriptor = sanitizeDescriptor({ adapter: adapter.id, ...(opened.descriptor || {}) }, contextOptions);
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
  result.adapter ||= DATACENTER_DIRECT_EGRESS;
  result.proxyConfigured = Boolean(contextOptions.proxy);
  return result;
}
