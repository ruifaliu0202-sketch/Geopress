import assert from 'node:assert/strict';
import test from 'node:test';

import { BrowserActionPolicy } from './geopress-browser-action-policy.mjs';
import {
  BrowserInteractionEngine,
  SemanticActionKind,
  createBrowserInteraction,
  semanticActionTiming,
} from './geopress-browser-interaction.mjs';

const motorProfile = Object.freeze({
  dwellFactor: 1,
  descriptor: Object.freeze({ motorProfile: 'fixture', motorProfileRevision: 'v1' }),
});

function fixtureLocator(events) {
  return {
    waitFor: async () => events.push('visible'),
    scrollIntoViewIfNeeded: async () => events.push('scroll-into-view'),
    isDisabled: async () => false,
    boundingBox: async () => ({ x: 10, y: 20, width: 100, height: 40 }),
    click: async () => events.push('locator-click'),
    fill: async (value) => events.push(`fill:${value}`),
  };
}

function fixturePolicy(page) {
  return new BrowserActionPolicy(page, {
    minActionIntervalMs: 0,
    postActionSettleMs: 0,
  });
}

test('executes semantic click through pointer movement and a checked postcondition', async () => {
  const events = [];
  const page = { waitForTimeout: async (ms) => events.push(`sleep:${ms}`) };
  const pointerDriver = {
    async clickBox(box, timing) { events.push(['pointer-click', box, timing]); },
    diagnostics: () => ({ driver: 'fixture' }),
  };
  const engine = new BrowserInteractionEngine(page, {
    actionPolicy: fixturePolicy(page),
    motorProfile,
    pointerDriver,
    random: () => 0.5,
    sleep: page.waitForTimeout,
  });
  const locator = fixtureLocator(events);

  await engine.click('submit', locator, {
    kind: SemanticActionKind.FINAL_SUBMISSION,
    waitForDOMBeforeClick: false,
    waitForDOM: false,
    settleMs: 0,
    postcondition: async () => events.push('postcondition'),
  });

  assert.deepEqual(events.slice(0, 2), ['visible', 'scroll-into-view']);
  assert.equal(events.includes('locator-click'), false);
  assert.equal(events.includes('sleep:1085'), true);
  assert.equal(events.includes('postcondition'), true);
  assert.equal(engine.diagnostics().semanticCounts.final_submission, 1);
  assert.equal(engine.diagnostics().postconditions.checked, 1);
});

test('uses locator fallback only for a pre-click pointer failure when explicitly enabled', async () => {
  const events = [];
  const page = { waitForTimeout: async () => undefined };
  const pointerError = Object.assign(new Error('move failed'), { safeToFallback: true });
  const engine = new BrowserInteractionEngine(page, {
    actionPolicy: fixturePolicy(page),
    motorProfile,
    pointerDriver: {
      async clickBox() { throw pointerError; },
      diagnostics: () => ({ driver: 'fixture' }),
    },
    random: () => 0,
    sleep: async () => undefined,
  });
  await engine.click('option', fixtureLocator(events), {
    kind: SemanticActionKind.OPTION_SELECTION,
    waitForDOMBeforeClick: false,
    waitForDOM: false,
    settleMs: 0,
    allowLocatorFallback: true,
  });
  assert.equal(events.includes('locator-click'), true);
  assert.equal(engine.diagnostics().compatibilityFallbacks.option_selection, 1);
});

test('routes hover and target scrolling through the stateful pointer driver', async () => {
  const events = [];
  const page = { waitForTimeout: async () => undefined };
  const pointerDriver = {
    async moveToBox(box) { events.push(['move', box]); },
    async scroll(delta) { events.push(['wheel', delta]); },
    diagnostics: () => ({ driver: 'fixture' }),
  };
  const engine = new BrowserInteractionEngine(page, {
    actionPolicy: fixturePolicy(page),
    motorProfile,
    pointerDriver,
    random: () => 0,
    sleep: async () => undefined,
  });
  const locator = fixtureLocator(events);
  await engine.hover('hover.option', locator, {
    waitForDOMBeforeClick: false,
    waitForDOM: false,
    settleMs: 0,
  });
  await engine.scrollTarget('scroll.panel', locator, 640, {
    waitForDOMBeforeClick: false,
    waitForDOM: false,
    settleMs: 0,
  });
  assert.equal(events.filter((event) => Array.isArray(event) && event[0] === 'move').length, 2);
  assert.equal(events.some((event) => Array.isArray(event) && event[0] === 'wheel' && event[1] === 640), true);
  assert.equal(engine.diagnostics().semanticCounts.option_selection, 1);
});

test('uses wheel input before the scroll-into-view compatibility slot', async () => {
  const events = [];
  let box = { x: 30, y: 900, width: 100, height: 40 };
  const page = {
    viewportSize: () => ({ width: 1280, height: 720 }),
    waitForTimeout: async () => undefined,
  };
  const locator = {
    waitFor: async () => undefined,
    scrollIntoViewIfNeeded: async () => events.push('compatibility-scroll'),
    isDisabled: async () => false,
    boundingBox: async () => box,
    click: async () => undefined,
  };
  const pointerDriver = {
    async scroll(delta) {
      events.push(['wheel', delta]);
      box = { ...box, y: 500 };
    },
    async clickBox() { events.push('pointer-click'); },
    diagnostics: () => ({ driver: 'fixture' }),
  };
  const engine = new BrowserInteractionEngine(page, {
    actionPolicy: fixturePolicy(page),
    motorProfile,
    pointerDriver,
    random: () => 0,
    sleep: async () => undefined,
  });
  await engine.click('click.offscreen', locator, {
    waitForDOMBeforeClick: false,
    waitForDOM: false,
    settleMs: 0,
    allowLocatorFallback: true,
  });
  assert.equal(events.some((event) => Array.isArray(event) && event[0] === 'wheel'), true);
  assert.equal(events.includes('compatibility-scroll'), false);
  assert.equal(events.includes('pointer-click'), true);
});

test('does not repeat a click after an ambiguous pointer release failure', async () => {
  const events = [];
  const page = { waitForTimeout: async () => undefined };
  const pointerError = Object.assign(new Error('release failed'), { safeToFallback: false });
  const engine = new BrowserInteractionEngine(page, {
    actionPolicy: fixturePolicy(page),
    motorProfile,
    pointerDriver: {
      async clickBox() { throw pointerError; },
      diagnostics: () => ({ driver: 'fixture' }),
    },
    random: () => 0,
    sleep: async () => undefined,
  });
  await assert.rejects(engine.click('submit', fixtureLocator(events), {
    kind: SemanticActionKind.FINAL_SUBMISSION,
    waitForDOMBeforeClick: false,
    allowLocatorFallback: true,
  }), /release failed/);
  assert.equal(events.includes('locator-click'), false);
});

test('factory derives a shared account motor profile and exposes bounded diagnostics', () => {
  const page = {
    waitForTimeout: async () => undefined,
    mouse: { move() {}, down() {}, up() {}, wheel() {} },
  };
  const interaction = createBrowserInteraction(page, {
    args: { 'workspace-id': 'wks_1', 'account-id': 'acc_1' },
    environment: {},
    sessionEntropy: 'fixed',
  });
  const diagnostics = interaction.diagnostics();
  assert.equal(diagnostics.mode, 'pointer_kinematics');
  assert.equal(diagnostics.motorProfile.motorProfile, 'balanced_desktop_v1');
  assert.equal(JSON.stringify(diagnostics).includes('wks_1'), false);
  assert.equal(JSON.stringify(diagnostics).includes('acc_1'), false);
});

test('semantic timing keeps final submission more deliberate than field focus', () => {
  const focus = semanticActionTiming(SemanticActionKind.FIELD_FOCUS);
  const submit = semanticActionTiming(SemanticActionKind.FINAL_SUBMISSION);
  assert.ok(submit.think[0] > focus.think[1]);
  assert.ok(submit.settleMs > focus.settleMs);
});
