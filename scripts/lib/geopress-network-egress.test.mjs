import assert from 'node:assert/strict';
import test from 'node:test';

import {
  LOCAL_DIRECT_EGRESS,
  DATACENTER_DIRECT_EGRESS,
  openNetworkEgressSession,
} from './geopress-network-egress.mjs';

test('opens local direct egress without proxy configuration', async () => {
  const session = await openNetworkEgressSession({ purpose: 'publish' });
  assert.equal(session.adapterID, LOCAL_DIRECT_EGRESS);
  assert.deepEqual(session.contextOptions, {});
  assert.equal(session.descriptor.adapter, LOCAL_DIRECT_EGRESS);
  assert.equal(session.descriptor.networkClass, 'local');
  assert.equal(session.descriptor.networkProfileScope, 'identity_group');
  assert.equal(typeof session.descriptor.routeSession, 'string');
  assert.deepEqual({
    mode: session.descriptor.mode,
    routeGeneration: session.descriptor.routeGeneration,
    affinity: session.descriptor.affinity,
    proxyConfigured: session.descriptor.proxyConfigured,
  }, { mode: 'direct', routeGeneration: 1, affinity: 'worker_local', proxyConfigured: false });
  await session.assertHealthy();
  await session.close();
  await session.close();
});

test('keeps a configured long-lived network profile in the sanitized descriptor', async () => {
  const session = await openNetworkEgressSession({
    purpose: 'login',
    identity: {
      networkCommandLine: {
        'browser-network-profile-json': JSON.stringify({
          revision: 'cn-mobile-v2',
          scope: 'identity_group',
          source: 'account_config',
          networkClass: 'mobile',
          country: 'CN',
          region: 'zhejiang',
          carrierClass: 'cmcc',
          asn: 'AS9808',
          timezone: 'Asia/Shanghai',
        }),
      },
      networkEnvironment: {},
    },
  });
  assert.equal(session.descriptor.networkProfileRevision, 'cn-mobile-v2');
  assert.equal(session.descriptor.networkClass, 'mobile');
  assert.equal(session.descriptor.networkCarrierClass, 'cmcc');
  assert.equal(session.descriptor.networkASN, 'AS9808');
  await session.close();
});

test('keeps the legacy datacenter adapter id readable while using direct local semantics', async () => {
  const session = await openNetworkEgressSession({ adapterID: DATACENTER_DIRECT_EGRESS, purpose: 'publish' });
  assert.equal(session.adapterID, DATACENTER_DIRECT_EGRESS);
  assert.equal(session.descriptor.adapter, DATACENTER_DIRECT_EGRESS);
  assert.equal(session.descriptor.mode, 'direct');
  await session.close();
});

test('keeps future authenticated proxy material out of descriptors', async () => {
  const password = 'proxy-password-fixture';
  let closeCount = 0;
  const session = await openNetworkEgressSession({
    adapterID: 'mobile_gateway',
    purpose: 'publish',
    adapters: [{
      id: 'mobile_gateway',
      async openSession() {
        return {
          contextOptions: {
            proxy: { server: 'http://proxy.example', username: 'user', password },
          },
          descriptor: {
            mode: 'mobile',
            region: 'cn-east',
            routeGeneration: 4,
            server: 'http://proxy.example',
            password,
          },
          async close() { closeCount += 1; },
        };
      },
    }],
  });
  assert.equal(session.contextOptions.proxy.password, password);
  assert.deepEqual(session.descriptor, {
    adapter: 'mobile_gateway',
    networkProfileRevision: 'v1',
    networkProfileScope: 'identity_group',
    networkProfileSource: 'runtime_default',
    networkClass: 'local',
    networkCountry: '',
    networkRegion: '',
    networkCarrierClass: '',
    networkASN: '',
    networkTimezone: '',
    mode: 'mobile',
    region: 'cn-east',
    routeGeneration: 4,
    proxyConfigured: true,
  });
  assert.equal(JSON.stringify(session.descriptor).includes(password), false);
  await session.close();
  await session.close();
  assert.equal(closeCount, 1);
});

test('rejects unknown adapters and unsupported context contributions', async () => {
  await assert.rejects(
    openNetworkEgressSession({ adapterID: 'missing', adapters: [] }),
    (error) => error?.code === 'unsupported_network_egress',
  );
  await assert.rejects(
    openNetworkEgressSession({
      adapterID: 'bad',
      adapters: [{ id: 'bad', async openSession() { return { contextOptions: { locale: 'secret' } }; } }],
    }),
    (error) => error?.code === 'invalid_network_egress_options',
  );
});
