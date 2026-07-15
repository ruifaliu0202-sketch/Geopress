import assert from 'node:assert/strict';
import test from 'node:test';

import {
  deriveFingerprintSeed,
  resolveBrowserIdentity,
} from './geopress-browser-identity.mjs';

test('derives stable non-zero 32-bit seeds from identity and revision', () => {
  const input = { secret: 'test-secret-with-enough-bytes', identityKey: 'account-1', revision: 'v1' };
  const first = deriveFingerprintSeed(input);
  const second = deriveFingerprintSeed(input);
  assert.equal(first, second);
  assert.ok(first > 0 && first <= 0xffffffff);
  assert.notEqual(first, deriveFingerprintSeed({ ...input, revision: 'v2' }));
  assert.notEqual(first, deriveFingerprintSeed({ ...input, identityKey: 'account-2' }));
});

test('resolves explicit account identity without exposing its key or seed', () => {
  const secret = 'test-secret-with-enough-bytes';
  const identity = resolveBrowserIdentity({
    commandLine: {
      'workspace-id': 'wks_1',
      'account-id': 'acc_1',
      'browser-identity-revision': 'v3',
    },
    environment: { GEOPRESS_BROWSER_IDENTITY_SECRET: secret },
    profileDir: '/tmp/profile',
    requireFingerprintSeed: true,
  });
  assert.equal(identity.descriptor.identityScope, 'workspace_account');
  assert.equal(identity.descriptor.identityRevision, 'v3');
  assert.equal(identity.descriptor.seedConfigured, true);
  assert.equal(Number.isInteger(identity.fingerprintSeed), true);
  const serialized = JSON.stringify(identity.descriptor);
  assert.equal(serialized.includes(secret), false);
  assert.equal(serialized.includes('wks_1'), false);
  assert.equal(serialized.includes('acc_1'), false);
  assert.equal(serialized.includes(String(identity.fingerprintSeed)), false);
});

test('uses the canonical profile as a manual-worker identity fallback', () => {
  const first = resolveBrowserIdentity({ profileDir: '/tmp/a/../profile' });
  const second = resolveBrowserIdentity({ profileDir: '/tmp/profile' });
  assert.deepEqual(first.descriptor, second.descriptor);
  assert.equal(first.descriptor.identityScope, 'profile');
});

test('requires complete account identity and a bounded secret for fingerprint mode', () => {
  assert.throws(
    () => resolveBrowserIdentity({ commandLine: { 'workspace-id': 'wks_1' }, profileDir: '/tmp/profile' }),
    (error) => error?.code === 'incomplete_browser_identity',
  );
  assert.throws(
    () => resolveBrowserIdentity({ profileDir: '/tmp/profile', environment: {}, requireFingerprintSeed: true }),
    (error) => error?.code === 'browser_identity_secret_required',
  );
});
