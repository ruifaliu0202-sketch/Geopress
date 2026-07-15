import assert from 'node:assert/strict';
import test from 'node:test';

import {
  createSeededRandom,
  resolveDesktopMotorProfile,
  sampleRange,
} from './geopress-browser-motor-profile.mjs';

test('keeps account motor tendencies stable while session seeds vary', () => {
  const commandLine = {
    'workspace-id': 'wks_1',
    'account-id': 'acc_1',
    'browser-identity-revision': 'v2',
  };
  const first = resolveDesktopMotorProfile({ commandLine, environment: {}, sessionEntropy: 'session-a' });
  const replay = resolveDesktopMotorProfile({ commandLine, environment: {}, sessionEntropy: 'session-a' });
  const nextSession = resolveDesktopMotorProfile({ commandLine, environment: {}, sessionEntropy: 'session-b' });

  assert.deepEqual(first.descriptor, replay.descriptor);
  assert.equal(first.sessionSeed, replay.sessionSeed);
  assert.deepEqual(first.descriptor, nextSession.descriptor);
  assert.notEqual(first.sessionSeed, nextSession.sessionSeed);
  assert.equal(JSON.stringify(first.descriptor).includes('wks_1'), false);
  assert.equal(JSON.stringify(first.descriptor).includes('acc_1'), false);
});

test('changes stable motor tendencies with account or identity revision', () => {
  const base = resolveDesktopMotorProfile({
    commandLine: { 'workspace-id': 'wks_1', 'account-id': 'acc_1' },
    environment: {},
    sessionEntropy: 'fixed',
  });
  const otherAccount = resolveDesktopMotorProfile({
    commandLine: { 'workspace-id': 'wks_1', 'account-id': 'acc_2' },
    environment: {},
    sessionEntropy: 'fixed',
  });
  const nextRevision = resolveDesktopMotorProfile({
    commandLine: { 'workspace-id': 'wks_1', 'account-id': 'acc_1', 'browser-identity-revision': 'v2' },
    environment: {},
    sessionEntropy: 'fixed',
  });

  assert.notDeepEqual(base.descriptor, otherAccount.descriptor);
  assert.notDeepEqual(base.descriptor, nextRevision.descriptor);
});

test('seeded random and bounded sampling are deterministic', () => {
  const first = createSeededRandom(1234);
  const second = createSeededRandom(1234);
  const values = [first(), first(), first()];
  assert.deepEqual(values, [second(), second(), second()]);
  assert.equal(values.every((value) => value >= 0 && value < 1), true);
  assert.equal(sampleRange(() => 0.5, 10, 20), 15);
});

test('rejects unknown motor profiles', () => {
  assert.throws(
    () => resolveDesktopMotorProfile({ commandLine: { 'motor-profile': 'missing' }, environment: {} }),
    (error) => error?.code === 'unsupported_motor_profile',
  );
});
