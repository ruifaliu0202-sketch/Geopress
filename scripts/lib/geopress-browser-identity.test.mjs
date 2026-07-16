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
  assert.equal(identity.descriptor.identityGrouping, 'account_default');
  assert.equal(identity.descriptor.identityRevision, 'v3');
  assert.equal(identity.descriptor.seedConfigured, true);
  assert.equal(Number.isInteger(identity.fingerprintSeed), true);
  const serialized = JSON.stringify(identity.descriptor);
  assert.equal(serialized.includes(secret), false);
  assert.equal(serialized.includes('wks_1'), false);
  assert.equal(serialized.includes('acc_1'), false);
  assert.equal(serialized.includes(String(identity.fingerprintSeed)), false);
});

test('shares a stable seed only for accounts in the same configured identity group', () => {
  const environment = { GEOPRESS_BROWSER_IDENTITY_SECRET: 'test-secret-with-enough-bytes' };
  const first = resolveBrowserIdentity({
    commandLine: {
      'workspace-id': 'wks_1',
      'account-id': 'acc_1',
      'browser-identity-group': 'operator_1',
    },
    environment,
    profileDir: '/tmp/profile-1',
    requireFingerprintSeed: true,
  });
  const second = resolveBrowserIdentity({
    commandLine: {
      'workspace-id': 'wks_1',
      'account-id': 'acc_2',
      'browser-identity-group': 'operator_1',
    },
    environment,
    profileDir: '/tmp/profile-2',
    requireFingerprintSeed: true,
  });
  const separate = resolveBrowserIdentity({
    commandLine: {
      'workspace-id': 'wks_1',
      'account-id': 'acc_3',
      'browser-identity-group': 'operator_2',
    },
    environment,
    profileDir: '/tmp/profile-3',
    requireFingerprintSeed: true,
  });

  assert.equal(first.fingerprintSeed, second.fingerprintSeed);
  assert.notEqual(first.fingerprintSeed, separate.fingerprintSeed);
  assert.equal(first.descriptor.identityScope, 'workspace_group');
  assert.equal(first.descriptor.identityGrouping, 'configured_group');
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
    () => resolveBrowserIdentity({
      commandLine: { 'workspace-id': 'wks_1', 'account-id': 'acc_1' },
      profileDir: '/tmp/profile',
      environment: {},
      requireFingerprintSeed: true,
    }),
    (error) => error?.code === 'browser_identity_secret_required',
  );
  assert.throws(
    () => resolveBrowserIdentity({
      profileDir: '/tmp/profile',
      environment: { GEOPRESS_BROWSER_IDENTITY_SECRET: 'test-secret-with-enough-bytes' },
      requireFingerprintSeed: true,
    }),
    (error) => error?.code === 'browser_account_identity_required',
  );
  assert.throws(
    () => resolveBrowserIdentity({
      commandLine: { 'browser-identity-group': 'operator_1' },
      profileDir: '/tmp/profile',
    }),
    (error) => error?.code === 'orphan_browser_identity_group',
  );
});
