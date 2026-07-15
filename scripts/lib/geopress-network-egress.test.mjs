import assert from 'node:assert/strict';
import test from 'node:test';

import {
  DATACENTER_DIRECT_EGRESS,
  openNetworkEgressSession,
} from './geopress-network-egress.mjs';

test('opens direct datacenter egress without proxy configuration', async () => {
  const session = await openNetworkEgressSession({ purpose: 'publish' });
  assert.equal(session.adapterID, DATACENTER_DIRECT_EGRESS);
  assert.deepEqual(session.contextOptions, {});
  assert.deepEqual(session.descriptor, {
    adapter: DATACENTER_DIRECT_EGRESS,
    mode: 'direct',
    proxyConfigured: false,
  });
  await session.assertHealthy();
  await session.close();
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
