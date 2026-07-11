import assert from 'node:assert/strict';
import test from 'node:test';

import {
  BrowserActionPolicy,
  browserActionPolicyOptions,
  cadenceDiagnostics,
  normalizedEntropy,
} from './geopress-browser-action-policy.mjs';

test('classifies cadence entropy as a diagnostic only', () => {
  const uniform = cadenceDiagnostics([400, 400, 400, 400, 400, 400]);
  const variable = cadenceDiagnostics([100, 300, 700, 1500, 3000, 100, 300, 700, 1500, 3000]);

  assert.equal(uniform.normalizedEntropy, 0);
  assert.equal(uniform.classification, 'uniform_cadence');
  assert.equal(variable.normalizedEntropy, 1);
  assert.equal(variable.classification, 'high_variability');
  assert.equal(normalizedEntropy([0, 0, 0]), 0);
});

test('enforces minimum interval and burst limits without random delays', async () => {
  let now = 0;
  const waits = [];
  const page = { waitForTimeout: async (ms) => { waits.push(ms); now += ms; } };
  const policy = new BrowserActionPolicy(page, {
    clock: () => now,
    minActionIntervalMs: 400,
    actionWindowMs: 2000,
    maxActionsPerWindow: 2,
    postActionSettleMs: 0,
  });

  await policy.run('click.first', async () => 'first');
  await policy.run('click.second', async () => 'second');
  await policy.run('fill.third', async () => 'third');

  assert.deepEqual(waits, [400, 1600]);
  assert.equal(policy.diagnostics().rateLimit.totalDelayMs, 2000);
  assert.equal(policy.diagnostics().rateLimit.burstLimitActivations, 1);
  assert.equal(policy.diagnostics().mode, 'diagnostic_only');
  assert.equal(policy.diagnostics().mouseTrajectoryGeneration, 'disabled');
  assert.deepEqual(policy.diagnostics().transitions, {
    'click.first': { 'click.second': 1 },
    'click.second': { 'fill.third': 1 },
  });
});

test('records failures without swallowing the original error', async () => {
  const page = { waitForTimeout: async () => undefined };
  const policy = new BrowserActionPolicy(page, { minActionIntervalMs: 0, postActionSettleMs: 0 });

  await assert.rejects(policy.run('request.note_list', async () => {
    throw new Error('request failed');
  }), /request failed/);
  assert.equal(policy.diagnostics().failureCounts['request.note_list'], 1);
});

test('preflights click targets without generating mouse movement', async () => {
  const calls = [];
  const page = { waitForTimeout: async () => undefined };
  const locator = {
    waitFor: async () => calls.push('wait-visible'),
    scrollIntoViewIfNeeded: async () => calls.push('scroll'),
    isDisabled: async () => false,
    boundingBox: async () => ({ x: 10, y: 20, width: 100, height: 40 }),
    click: async () => calls.push('click'),
  };
  const policy = new BrowserActionPolicy(page, { minActionIntervalMs: 0, postActionSettleMs: 0 });

  await policy.click('click.publish', locator, { waitForDOMBeforeClick: false, settleMs: 0 });

  assert.deepEqual(calls, ['wait-visible', 'scroll', 'click']);
  assert.deepEqual(policy.diagnostics().clickPreflight, {
    attempted: 1,
    ready: 1,
    failed: 0,
    disabled: 0,
    noBoundingBox: 0,
  });
  assert.equal(policy.diagnostics().mouseTrajectoryGeneration, 'disabled');
});

test('rejects disabled click targets before clicking', async () => {
  let clicked = false;
  const page = { waitForTimeout: async () => undefined };
  const locator = {
    waitFor: async () => undefined,
    scrollIntoViewIfNeeded: async () => undefined,
    isDisabled: async () => true,
    boundingBox: async () => ({ x: 0, y: 0, width: 1, height: 1 }),
    click: async () => { clicked = true; },
  };
  const policy = new BrowserActionPolicy(page, { minActionIntervalMs: 0, postActionSettleMs: 0 });

  await assert.rejects(policy.click('click.publish', locator, { waitForDOMBeforeClick: false }), /disabled/);

  assert.equal(clicked, false);
  assert.equal(policy.diagnostics().clickPreflight.disabled, 1);
  assert.equal(policy.diagnostics().clickPreflight.failed, 1);
});

test('resolves pacing configuration from CLI, environment, then defaults', () => {
  assert.deepEqual(browserActionPolicyOptions({
    args: { 'min-action-interval-ms': '500' },
    environment: {
      GEOPRESS_BROWSER_MIN_ACTION_INTERVAL_MS: '900',
      GEOPRESS_BROWSER_ACTION_WINDOW_MS: '6000',
      GEOPRESS_BROWSER_MAX_ACTIONS_PER_WINDOW: '5',
    },
  }), {
    minActionIntervalMs: 500,
    actionWindowMs: 6000,
    maxActionsPerWindow: 5,
  });
  assert.deepEqual(browserActionPolicyOptions({ environment: {} }), {
    minActionIntervalMs: 350,
    actionWindowMs: 5000,
    maxActionsPerWindow: 8,
  });
});
