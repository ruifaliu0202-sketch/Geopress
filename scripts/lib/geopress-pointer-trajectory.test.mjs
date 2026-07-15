import assert from 'node:assert/strict';
import test from 'node:test';

import { createSeededRandom, resolveDesktopMotorProfile } from './geopress-browser-motor-profile.mjs';
import {
  effectiveWidth,
  minimumJerkProgress,
  planPointerTrajectory,
} from './geopress-pointer-trajectory.mjs';

function fixtureProfile() {
  return resolveDesktopMotorProfile({
    commandLine: { 'workspace-id': 'wks_1', 'account-id': 'acc_1' },
    environment: {},
    sessionEntropy: 'trajectory-test',
  });
}

test('plans deterministic bounded target-aware trajectories', () => {
  const profile = fixtureProfile();
  const input = {
    start: { x: 10, y: 20 },
    targetBox: { x: 500, y: 300, width: 120, height: 40 },
    motorProfile: profile,
  };
  const first = planPointerTrajectory({ ...input, random: createSeededRandom(42) });
  const replay = planPointerTrajectory({ ...input, random: createSeededRandom(42) });

  assert.deepEqual(first, replay);
  assert.ok(first.points.length > 10);
  assert.deepEqual(first.points[0], { x: 10, y: 20, elapsedMs: 0 });
  assert.deepEqual(first.points.at(-1), { ...first.target, elapsedMs: first.durationMs });
  assert.ok(first.target.x > 500 && first.target.x < 620);
  assert.ok(first.target.y > 300 && first.target.y < 340);
  assert.ok(first.durationMs >= profile.minimumMoveMs && first.durationMs <= profile.maximumMoveMs);
  assert.ok(first.effectiveTargetWidth >= 8);
});

test('uses minimum-jerk endpoints and monotonic progress', () => {
  const values = Array.from({ length: 21 }, (_, index) => minimumJerkProgress(index / 20));
  assert.equal(values[0], 0);
  assert.equal(values.at(-1), 1);
  assert.equal(values.every((value, index) => index === 0 || value >= values[index - 1]), true);
  assert.ok(Math.abs(minimumJerkProgress(0.5) - 0.5) < 1e-12);
});

test('accounts for target width along the movement axis', () => {
  const box = { x: 0, y: 0, width: 160, height: 32 };
  assert.ok(effectiveWidth(box, 100, 0) > effectiveWidth(box, 0, 100));
});

test('can add a bounded terminal correction and still ends inside the target', () => {
  const profile = { ...fixtureProfile(), correctionProbability: 1 };
  const plan = planPointerTrajectory({
    start: { x: 0, y: 0 },
    targetBox: { x: 300, y: 200, width: 80, height: 40 },
    motorProfile: profile,
    random: createSeededRandom(7),
  });
  assert.equal(plan.correctionApplied, true);
  assert.deepEqual(plan.points.at(-1), { ...plan.target, elapsedMs: plan.durationMs });
});

test('rejects invalid target geometry', () => {
  assert.throws(
    () => planPointerTrajectory({ start: { x: 0, y: 0 }, targetBox: { x: 0, y: 0, width: 0, height: 1 }, motorProfile: fixtureProfile() }),
    /targetBox/,
  );
});
