const defaultIntervalBuckets = Object.freeze([250, 500, 1000, 2000]);
const cadenceThresholds = Object.freeze({
  minimumSamples: 6,
  uniformBelow: 0.25,
  highVariabilityAbove: 0.85,
});

export class BrowserActionPolicy {
  constructor(page, options = {}) {
    this.page = page;
    this.clock = options.clock || (() => Date.now());
    this.sleep = options.sleep || ((ms) => page.waitForTimeout(ms));
    this.minActionIntervalMs = nonNegative(options.minActionIntervalMs, 350);
    this.actionWindowMs = positive(options.actionWindowMs, 5000);
    this.maxActionsPerWindow = positiveInteger(options.maxActionsPerWindow, 8);
    this.postActionSettleMs = nonNegative(options.postActionSettleMs, 150);
    this.domStableMs = nonNegative(options.domStableMs, 350);
    this.domStableTimeoutMs = positive(options.domStableTimeoutMs, 3000);
    this.intervalBuckets = options.intervalBuckets || defaultIntervalBuckets;
    this.recentStarts = [];
    this.intervals = [];
    this.actionCounts = {};
    this.failureCounts = {};
    this.transitions = {};
    this.lastActionAt = null;
    this.lastActionName = '';
    this.totalRateLimitDelayMs = 0;
    this.burstLimitActivations = 0;
    this.domSettleResults = { settled: 0, timedOut: 0, failed: 0 };
    this.clickPreflightResults = { attempted: 0, ready: 0, failed: 0, disabled: 0, noBoundingBox: 0 };
  }

  async run(actionName, operation, options = {}) {
    const name = normalizeActionName(actionName);
    await this.waitForActionSlot();
    const startedAt = this.clock();
    this.recordActionStart(name, startedAt);

    try {
      const result = await operation();
      increment(this.actionCounts, name);
      await this.settle(options);
      return result;
    } catch (error) {
      increment(this.failureCounts, name);
      throw error;
    }
  }

  async settle(options = {}) {
    const settleMs = options.settleMs === undefined
      ? this.postActionSettleMs
      : nonNegative(options.settleMs, 0);
    if (settleMs > 0) await this.sleep(settleMs);
    if (!options.waitForDOM) return;

    try {
      const result = await waitForDOMSettled(this.page, {
        stableMs: options.domStableMs ?? this.domStableMs,
        timeoutMs: options.domStableTimeoutMs ?? this.domStableTimeoutMs,
      });
      increment(this.domSettleResults, result.settled ? 'settled' : 'timedOut');
    } catch {
      increment(this.domSettleResults, 'failed');
    }
  }

  async click(actionName, locator, options = {}) {
    await this.prepareClick(locator, options);
    return this.run(actionName, () => locator.click(options.clickOptions), options);
  }

  async prepareClick(locator, options = {}) {
    increment(this.clickPreflightResults, 'attempted');
    try {
      await locator.waitFor({
        state: 'visible',
        timeout: positive(options.preflightTimeoutMs, 5000),
      });
      if (options.scrollIntoView !== false) await locator.scrollIntoViewIfNeeded();
      if (await locator.isDisabled().catch(() => false)) {
        increment(this.clickPreflightResults, 'disabled');
        throw new Error('click target is disabled');
      }
      const box = await locator.boundingBox();
      if (!box || box.width <= 0 || box.height <= 0) {
        increment(this.clickPreflightResults, 'noBoundingBox');
        throw new Error('click target has no visible bounding box');
      }
      if (options.waitForDOMBeforeClick !== false) {
        await this.settle({
          settleMs: 0,
          waitForDOM: true,
          domStableMs: options.domStableMs,
          domStableTimeoutMs: options.domStableTimeoutMs,
        });
      }
      increment(this.clickPreflightResults, 'ready');
      return box;
    } catch (error) {
      increment(this.clickPreflightResults, 'failed');
      throw error;
    }
  }

  diagnostics() {
    const cadence = cadenceDiagnostics(this.intervals, this.intervalBuckets);
    return {
      policyVersion: 'browser_action_policy_v2',
      mode: 'diagnostic_only',
      timingRandomization: 'disabled',
      mouseTrajectoryGeneration: 'disabled',
      actionCount: Object.values(this.actionCounts).reduce((sum, value) => sum + value, 0),
      actionCounts: { ...this.actionCounts },
      failureCounts: { ...this.failureCounts },
      transitions: cloneMatrix(this.transitions),
      rateLimit: {
        minActionIntervalMs: this.minActionIntervalMs,
        actionWindowMs: this.actionWindowMs,
        maxActionsPerWindow: this.maxActionsPerWindow,
        totalDelayMs: this.totalRateLimitDelayMs,
        burstLimitActivations: this.burstLimitActivations,
      },
      cadence,
      domSettle: { ...this.domSettleResults },
      clickPreflight: { ...this.clickPreflightResults },
      policyDecision: cadence.classification === 'high_variability'
        ? 'review_runtime_instability'
        : cadence.classification === 'uniform_cadence'
          ? 'review_uniform_cadence'
          : 'continue',
    };
  }

  async waitForActionSlot() {
    const now = this.clock();
    this.recentStarts = this.recentStarts.filter((timestamp) => now - timestamp < this.actionWindowMs);
    const intervalDelay = this.lastActionAt == null
      ? 0
      : Math.max(0, this.minActionIntervalMs - (now - this.lastActionAt));
    const burstDelay = this.recentStarts.length >= this.maxActionsPerWindow
      ? Math.max(0, this.actionWindowMs - (now - this.recentStarts[0]))
      : 0;
    const delay = Math.max(intervalDelay, burstDelay);
    if (burstDelay > 0) this.burstLimitActivations += 1;
    if (delay <= 0) return;
    this.totalRateLimitDelayMs += delay;
    await this.sleep(delay);
  }

  recordActionStart(name, startedAt) {
    if (this.lastActionAt != null) this.intervals.push(Math.max(0, startedAt - this.lastActionAt));
    if (this.lastActionName) {
      this.transitions[this.lastActionName] ||= {};
      increment(this.transitions[this.lastActionName], name);
    }
    this.recentStarts = this.recentStarts.filter((timestamp) => startedAt - timestamp < this.actionWindowMs);
    this.recentStarts.push(startedAt);
    this.lastActionAt = startedAt;
    this.lastActionName = name;
  }
}

export function createBrowserActionPolicy(page, options = {}) {
  return new BrowserActionPolicy(page, options);
}

export function browserActionPolicyOptions({ args = {}, environment = process.env } = {}) {
  return {
    minActionIntervalMs: configuredNumber(
      args['min-action-interval-ms'],
      environment.GEOPRESS_BROWSER_MIN_ACTION_INTERVAL_MS,
      350,
    ),
    actionWindowMs: configuredNumber(
      args['action-window-ms'],
      environment.GEOPRESS_BROWSER_ACTION_WINDOW_MS,
      5000,
    ),
    maxActionsPerWindow: configuredNumber(
      args['max-actions-per-window'],
      environment.GEOPRESS_BROWSER_MAX_ACTIONS_PER_WINDOW,
      8,
    ),
  };
}

export async function waitForDOMSettled(page, options = {}) {
  const stableMs = nonNegative(options.stableMs, 350);
  const timeoutMs = positive(options.timeoutMs, 3000);
  return page.evaluate(({ stableMs: quietMs, timeoutMs: maxWaitMs }) => new Promise((resolve) => {
    const startedAt = performance.now();
    let settledTimer;
    let timeoutTimer;
    let observer;
    let finished = false;

    const finish = (settled) => {
      if (finished) return;
      finished = true;
      clearTimeout(settledTimer);
      clearTimeout(timeoutTimer);
      observer?.disconnect();
      resolve({ settled, waitedMs: Math.round(performance.now() - startedAt) });
    };
    const scheduleQuietCheck = () => {
      clearTimeout(settledTimer);
      settledTimer = setTimeout(() => finish(true), quietMs);
    };

    observer = new MutationObserver(scheduleQuietCheck);
    observer.observe(document.documentElement, { childList: true, subtree: true, attributes: true, characterData: true });
    timeoutTimer = setTimeout(() => finish(false), maxWaitMs);
    scheduleQuietCheck();
  }), { stableMs, timeoutMs });
}

export function cadenceDiagnostics(intervals, buckets = defaultIntervalBuckets) {
  const values = intervals.filter((value) => Number.isFinite(value) && value >= 0);
  const histogram = intervalHistogram(values, buckets);
  const sampleCount = values.length;
  const entropy = normalizedEntropy(Object.values(histogram));
  const sorted = [...values].sort((left, right) => left - right);
  let classification = 'insufficient_samples';
  if (sampleCount >= cadenceThresholds.minimumSamples) {
    if (entropy < cadenceThresholds.uniformBelow) classification = 'uniform_cadence';
    else if (entropy > cadenceThresholds.highVariabilityAbove) classification = 'high_variability';
    else classification = 'balanced_variability';
  }
  return {
    sampleCount,
    normalizedEntropy: Number(entropy.toFixed(4)),
    classification,
    intervalHistogram: histogram,
    medianIntervalMs: percentile(sorted, 0.5),
    p95IntervalMs: percentile(sorted, 0.95),
    thresholds: { ...cadenceThresholds },
  };
}

export function normalizedEntropy(counts) {
  const total = counts.reduce((sum, value) => sum + value, 0);
  if (total <= 0 || counts.length <= 1) return 0;
  let entropy = 0;
  for (const count of counts) {
    if (count <= 0) continue;
    const probability = count / total;
    entropy -= probability * Math.log2(probability);
  }
  return entropy / Math.log2(counts.length);
}

function intervalHistogram(intervals, buckets) {
  const labels = [];
  let floor = 0;
  for (const ceiling of buckets) {
    labels.push(`${floor}-${ceiling - 1}`);
    floor = ceiling;
  }
  labels.push(`${floor}+`);
  const result = Object.fromEntries(labels.map((label) => [label, 0]));
  for (const interval of intervals) {
    const index = buckets.findIndex((ceiling) => interval < ceiling);
    increment(result, labels[index === -1 ? labels.length - 1 : index]);
  }
  return result;
}

function percentile(sorted, ratio) {
  if (sorted.length === 0) return 0;
  const index = Math.min(sorted.length - 1, Math.max(0, Math.ceil(sorted.length * ratio) - 1));
  return Math.round(sorted[index]);
}

function normalizeActionName(value) {
  const name = String(value || 'action').replace(/[^a-zA-Z0-9_.:-]/g, '_').slice(0, 80);
  return name || 'action';
}

function cloneMatrix(value) {
  return Object.fromEntries(Object.entries(value).map(([key, row]) => [key, { ...row }]));
}

function increment(target, key) {
  target[key] = (target[key] || 0) + 1;
}

function nonNegative(value, fallback) {
  const number = Number(value);
  return Number.isFinite(number) && number >= 0 ? number : fallback;
}

function positive(value, fallback) {
  const number = Number(value);
  return Number.isFinite(number) && number > 0 ? number : fallback;
}

function positiveInteger(value, fallback) {
  return Math.max(1, Math.floor(positive(value, fallback)));
}

function configuredNumber(commandLineValue, environmentValue, fallback) {
  if (commandLineValue !== undefined && commandLineValue !== '') return Number(commandLineValue);
  if (environmentValue !== undefined && environmentValue !== '') return Number(environmentValue);
  return fallback;
}
