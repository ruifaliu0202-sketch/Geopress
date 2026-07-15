import {
  browserActionPolicyOptions,
  createBrowserActionPolicy,
} from './geopress-browser-action-policy.mjs';
import {
  createSeededRandom,
  resolveDesktopMotorProfile,
  sampleRange,
} from './geopress-browser-motor-profile.mjs';
import { createPlaywrightPointerDriver } from './geopress-pointer-driver.mjs';

export const SemanticActionKind = Object.freeze({
  NAVIGATION: 'navigation',
  FIELD_FOCUS: 'field_focus',
  OPTION_SELECTION: 'option_selection',
  CONFIRMATION: 'confirmation',
  FINAL_SUBMISSION: 'final_submission',
});

const semanticTimingCatalog = Object.freeze({
  [SemanticActionKind.NAVIGATION]: Object.freeze({ think: [280, 680], dwell: [75, 145], hold: [55, 95], settleMs: 650 }),
  [SemanticActionKind.FIELD_FOCUS]: Object.freeze({ think: [120, 320], dwell: [55, 115], hold: [48, 88], settleMs: 180 }),
  [SemanticActionKind.OPTION_SELECTION]: Object.freeze({ think: [190, 480], dwell: [65, 130], hold: [52, 94], settleMs: 280 }),
  [SemanticActionKind.CONFIRMATION]: Object.freeze({ think: [360, 780], dwell: [85, 165], hold: [58, 105], settleMs: 500 }),
  [SemanticActionKind.FINAL_SUBMISSION]: Object.freeze({ think: [720, 1450], dwell: [105, 210], hold: [65, 118], settleMs: 900 }),
});

export class BrowserInteractionEngine {
  constructor(page, {
    actionPolicy,
    motorProfile,
    pointerDriver,
    random = Math.random,
    sleep = (ms) => page.waitForTimeout(ms),
  } = {}) {
    if (!page || !actionPolicy || !motorProfile || !pointerDriver) {
      throw new TypeError('BrowserInteractionEngine requires page, actionPolicy, motorProfile, and pointerDriver');
    }
    this.page = page;
    this.actionPolicy = actionPolicy;
    this.motorProfile = motorProfile;
    this.pointerDriver = pointerDriver;
    this.random = random;
    this.sleep = sleep;
    this.semanticCounts = {};
    this.semanticFailures = {};
    this.compatibilityFallbacks = {};
    this.postconditions = { checked: 0, failed: 0 };
    this.timingSamples = [];
  }

  async click(actionName, locator, options = {}) {
    const kind = semanticKind(options.kind);
    const timing = this.sampleTiming(kind);
    const box = await this.prepareTarget(actionName, locator, options);
    try {
      const result = await this.actionPolicy.run(actionName, async () => {
        if (timing.thinkMs > 0) await this.sleep(timing.thinkMs);
        const clickResult = await this.pointerDriver.clickBox(box, {
          button: options.button,
          dwellMs: timing.dwellMs,
          holdMs: timing.holdMs,
        });
        await this.checkPostcondition(options.postcondition);
        return clickResult;
      }, settleOptions(options, timing));
      increment(this.semanticCounts, kind);
      return result;
    } catch (error) {
      increment(this.semanticFailures, kind);
      if (!options.allowLocatorFallback || error?.safeToFallback !== true) throw error;
      increment(this.compatibilityFallbacks, kind);
      return this.actionPolicy.run(`${actionName}.compatibility_fallback`, async () => {
        const result = await locator.click(options.clickOptions);
        await this.checkPostcondition(options.postcondition);
        return result;
      }, settleOptions(options, timing));
    }
  }

  async focus(actionName, locator, options = {}) {
    return this.click(actionName, locator, { ...options, kind: SemanticActionKind.FIELD_FOCUS });
  }

  async hover(actionName, locator, options = {}) {
    const kind = semanticKind(options.kind || SemanticActionKind.OPTION_SELECTION);
    const timing = this.sampleTiming(kind);
    const box = await this.prepareTarget(actionName, locator, options);
    try {
      const result = await this.actionPolicy.run(actionName, async () => {
        if (timing.thinkMs > 0) await this.sleep(timing.thinkMs);
        return this.pointerDriver.moveToBox(box);
      }, settleOptions(options, timing));
      increment(this.semanticCounts, kind);
      return result;
    } catch (error) {
      increment(this.semanticFailures, kind);
      throw error;
    }
  }

  async fill(actionName, locator, value, options = {}) {
    await this.focus(`${actionName}.focus`, locator, {
      ...options,
      postcondition: undefined,
      waitForDOM: false,
      settleMs: options.focusSettleMs ?? 80,
    });
    return this.actionPolicy.run(actionName, async () => {
      const result = await locator.fill(value);
      await this.checkPostcondition(options.postcondition);
      return result;
    }, options);
  }

  async press(actionName, key, options = {}) {
    const kind = semanticKind(options.kind || SemanticActionKind.CONFIRMATION);
    const timing = this.sampleTiming(kind);
    try {
      const result = await this.actionPolicy.run(actionName, async () => {
        if (timing.thinkMs > 0) await this.sleep(timing.thinkMs);
        const pressed = await this.page.keyboard.press(key);
        await this.checkPostcondition(options.postcondition);
        return pressed;
      }, settleOptions(options, timing));
      increment(this.semanticCounts, kind);
      return result;
    } catch (error) {
      increment(this.semanticFailures, kind);
      throw error;
    }
  }

  async scroll(actionName, deltaY, options = {}) {
    return this.actionPolicy.run(actionName, () => this.pointerDriver.scroll(deltaY, options), options);
  }

  async scrollTarget(actionName, locator, deltaY, options = {}) {
    const box = await this.prepareTarget(actionName, locator, options);
    return this.actionPolicy.run(actionName, async () => {
      await this.pointerDriver.moveToBox(box);
      return this.pointerDriver.scroll(deltaY, options);
    }, options);
  }

  async run(actionName, operation, options = {}) {
    return this.actionPolicy.run(actionName, operation, options);
  }

  async settle(options = {}) {
    return this.actionPolicy.settle(options);
  }

  diagnostics() {
    const timings = timingSummary(this.timingSamples);
    return {
      interactionVersion: 'desktop_semantic_interaction_v1',
      mode: 'pointer_kinematics',
      motorProfile: { ...this.motorProfile.descriptor },
      semanticCounts: { ...this.semanticCounts },
      semanticFailures: { ...this.semanticFailures },
      compatibilityFallbacks: { ...this.compatibilityFallbacks },
      postconditions: { ...this.postconditions },
      timing: timings,
      pointer: this.pointerDriver.diagnostics(),
      coordinator: this.actionPolicy.diagnostics(),
    };
  }

  sampleTiming(kind) {
    const config = semanticTimingCatalog[kind];
    const factor = this.motorProfile.dwellFactor;
    const sample = Object.freeze({
      kind,
      thinkMs: Math.round(sampleRange(this.random, config.think[0], config.think[1]) * factor),
      dwellMs: Math.round(sampleRange(this.random, config.dwell[0], config.dwell[1]) * factor),
      holdMs: Math.round(sampleRange(this.random, config.hold[0], config.hold[1]) * factor),
      settleMs: config.settleMs,
    });
    this.timingSamples.push(sample);
    return sample;
  }

  async checkPostcondition(postcondition) {
    if (typeof postcondition !== 'function') return;
    this.postconditions.checked += 1;
    try {
      await postcondition();
    } catch (error) {
      this.postconditions.failed += 1;
      throw error;
    }
  }

  async prepareTarget(actionName, locator, options) {
    const viewport = this.page.viewportSize?.();
    if (!viewport?.width || !viewport?.height) {
      return this.actionPolicy.prepareClick(locator, options);
    }

    await locator.waitFor({ state: 'visible', timeout: positive(options.preflightTimeoutMs, 5000) });
    let box = await locator.boundingBox();
    for (let attempt = 0; attempt < 3 && box && outsideViewport(box, viewport); attempt += 1) {
      const deltaY = targetScrollDelta(box, viewport);
      if (deltaY === 0) break;
      await this.actionPolicy.run(`${actionName}.wheel_into_view`, () => this.pointerDriver.scroll(deltaY), {
        settleMs: 100,
      });
      box = await locator.boundingBox();
    }
    if (box && outsideViewport(box, viewport) && options.allowLocatorFallback) {
      increment(this.compatibilityFallbacks, 'scroll_into_view');
      await this.actionPolicy.run(`${actionName}.scroll_compatibility_fallback`, () => locator.scrollIntoViewIfNeeded(), {
        settleMs: 100,
      });
    }
    return this.actionPolicy.prepareClick(locator, { ...options, scrollIntoView: false });
  }
}

export function createBrowserInteraction(page, options = {}) {
  const args = options.args || {};
  const environment = options.environment || process.env;
  const motorProfile = options.motorProfile || resolveDesktopMotorProfile({
    commandLine: args,
    environment,
    sessionEntropy: options.sessionEntropy,
  });
  const random = options.random || createSeededRandom(motorProfile.sessionSeed);
  const sleep = options.sleep || ((ms) => page.waitForTimeout(ms));
  const actionPolicy = options.actionPolicy || createBrowserActionPolicy(page, {
    ...browserActionPolicyOptions({ args, environment }),
    ...options.actionPolicyOptions,
  });
  const pointerDriver = options.pointerDriver || createPlaywrightPointerDriver(page, {
    motorProfile,
    random,
    sleep,
    initialPosition: options.initialPosition,
  });
  return new BrowserInteractionEngine(page, {
    actionPolicy,
    motorProfile,
    pointerDriver,
    random,
    sleep,
  });
}

export function semanticActionTiming(kind) {
  const normalized = semanticKind(kind);
  const timing = semanticTimingCatalog[normalized];
  return { think: [...timing.think], dwell: [...timing.dwell], hold: [...timing.hold], settleMs: timing.settleMs };
}

function semanticKind(value) {
  const kind = String(value || SemanticActionKind.OPTION_SELECTION);
  if (!semanticTimingCatalog[kind]) throw new TypeError(`Unsupported semantic action kind: ${kind}`);
  return kind;
}

function settleOptions(options, timing) {
  return {
    ...options,
    settleMs: options.settleMs ?? timing.settleMs,
    waitForDOM: options.waitForDOM ?? typeof options.postcondition === 'function',
  };
}

function timingSummary(samples) {
  if (samples.length === 0) return { sampleCount: 0, byKind: {} };
  const byKind = {};
  for (const sample of samples) {
    byKind[sample.kind] ||= { count: 0, totalThinkMs: 0, minimumThinkMs: Number.POSITIVE_INFINITY, maximumThinkMs: 0 };
    const group = byKind[sample.kind];
    group.count += 1;
    group.totalThinkMs += sample.thinkMs;
    group.minimumThinkMs = Math.min(group.minimumThinkMs, sample.thinkMs);
    group.maximumThinkMs = Math.max(group.maximumThinkMs, sample.thinkMs);
  }
  for (const group of Object.values(byKind)) {
    group.averageThinkMs = Math.round(group.totalThinkMs / group.count);
    delete group.totalThinkMs;
  }
  return { sampleCount: samples.length, byKind };
}

function increment(target, key) {
  target[key] = (target[key] || 0) + 1;
}

function outsideViewport(box, viewport) {
  const margin = 12;
  return box.x < margin || box.y < margin
    || box.x + box.width > viewport.width - margin
    || box.y + box.height > viewport.height - margin;
}

function targetScrollDelta(box, viewport) {
  const margin = Math.min(80, viewport.height * 0.12);
  if (box.y < margin) return Math.round(box.y - margin);
  const bottomLimit = viewport.height - margin;
  if (box.y + box.height > bottomLimit) return Math.round(box.y + box.height - bottomLimit);
  return 0;
}

function positive(value, fallback) {
  const number = Number(value);
  return Number.isFinite(number) && number > 0 ? number : fallback;
}
