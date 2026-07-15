import { sampleRange } from './geopress-browser-motor-profile.mjs';
import { planPointerTrajectory } from './geopress-pointer-trajectory.mjs';

export class PointerDriverError extends Error {
  constructor(message, cause, { phase, safeToFallback }) {
    super(message, { cause });
    this.name = 'PointerDriverError';
    this.phase = phase;
    this.safeToFallback = safeToFallback;
  }
}

export class PlaywrightPointerDriver {
  constructor(page, {
    motorProfile,
    random = Math.random,
    planner = planPointerTrajectory,
    sleep = (ms) => page.waitForTimeout(ms),
    initialPosition = { x: 0, y: 0 },
  } = {}) {
    if (!page?.mouse?.move || !page?.mouse?.down || !page?.mouse?.up || !page?.mouse?.wheel) {
      throw new TypeError('PlaywrightPointerDriver requires page.mouse move/down/up/wheel');
    }
    this.page = page;
    this.motorProfile = motorProfile;
    this.random = random;
    this.planner = planner;
    this.sleep = sleep;
    this.lastPosition = validPoint(initialPosition);
    this.metrics = {
      moves: 0,
      clicks: 0,
      scrolls: 0,
      corrections: 0,
      totalDistancePx: 0,
      totalMoveDurationMs: 0,
      failures: {},
    };
  }

  async moveToBox(targetBox) {
    let plan;
    try {
      plan = this.planner({
        start: this.lastPosition,
        targetBox,
        motorProfile: this.motorProfile,
        random: this.random,
      });
      let previousElapsed = 0;
      for (const point of plan.points.slice(1)) {
        const delay = Math.max(0, Math.round(point.elapsedMs - previousElapsed));
        if (delay > 0) await this.sleep(delay);
        await this.page.mouse.move(point.x, point.y);
        this.lastPosition = { x: point.x, y: point.y };
        previousElapsed = point.elapsedMs;
      }
    } catch (error) {
      increment(this.metrics.failures, 'move');
      throw new PointerDriverError('pointer movement failed', error, { phase: 'move', safeToFallback: true });
    }

    this.metrics.moves += 1;
    this.metrics.totalDistancePx += plan.distance;
    this.metrics.totalMoveDurationMs += plan.durationMs;
    if (plan.correctionApplied) this.metrics.corrections += 1;
    return plan;
  }

  async clickBox(targetBox, { button = 'left', dwellMs, holdMs } = {}) {
    const plan = await this.moveToBox(targetBox);
    const dwell = nonNegative(dwellMs, this.motorProfile.baseDwellMs * this.motorProfile.dwellFactor);
    const hold = nonNegative(holdMs, this.motorProfile.baseHoldMs * this.motorProfile.dwellFactor);
    if (dwell > 0) await this.sleep(Math.round(dwell));
    try {
      await this.page.mouse.down({ button });
    } catch (error) {
      increment(this.metrics.failures, 'down');
      throw new PointerDriverError('pointer down failed', error, { phase: 'down', safeToFallback: true });
    }
    try {
      if (hold > 0) await this.sleep(Math.round(hold));
      await this.page.mouse.up({ button });
    } catch (error) {
      increment(this.metrics.failures, 'up');
      throw new PointerDriverError('pointer release failed', error, { phase: 'up', safeToFallback: false });
    }
    this.metrics.clicks += 1;
    return plan;
  }

  async scroll(deltaY, { deltaX = 0, minimumChunks = 2, maximumChunks = 5 } = {}) {
    const requestedY = Number(deltaY);
    const requestedX = Number(deltaX);
    if (!Number.isFinite(requestedY) || !Number.isFinite(requestedX)) {
      throw new TypeError('scroll delta must be finite');
    }
    const magnitude = Math.max(Math.abs(requestedY), Math.abs(requestedX));
    const chunks = Math.max(
      minimumChunks,
      Math.min(maximumChunks, Math.ceil(magnitude / 280)),
    );
    try {
      let emittedX = 0;
      let emittedY = 0;
      for (let index = 0; index < chunks; index += 1) {
        const remaining = chunks - index;
        const nextX = index === chunks - 1 ? requestedX - emittedX : requestedX / remaining;
        const nextY = index === chunks - 1 ? requestedY - emittedY : requestedY / remaining;
        await this.page.mouse.wheel(nextX, nextY);
        emittedX += nextX;
        emittedY += nextY;
        if (index < chunks - 1) await this.sleep(Math.round(sampleRange(this.random, 45, 105)));
      }
    } catch (error) {
      increment(this.metrics.failures, 'scroll');
      throw new PointerDriverError('pointer scroll failed', error, { phase: 'scroll', safeToFallback: true });
    }
    this.metrics.scrolls += 1;
  }

  diagnostics() {
    const averageDistancePx = this.metrics.moves > 0 ? this.metrics.totalDistancePx / this.metrics.moves : 0;
    const averageMoveDurationMs = this.metrics.moves > 0 ? this.metrics.totalMoveDurationMs / this.metrics.moves : 0;
    return {
      driver: 'playwright_pointer_v1',
      moves: this.metrics.moves,
      clicks: this.metrics.clicks,
      scrolls: this.metrics.scrolls,
      corrections: this.metrics.corrections,
      averageDistancePx: Math.round(averageDistancePx),
      averageMoveDurationMs: Math.round(averageMoveDurationMs),
      failures: { ...this.metrics.failures },
    };
  }
}

export function createPlaywrightPointerDriver(page, options) {
  return new PlaywrightPointerDriver(page, options);
}

function validPoint(value) {
  if (!value || !Number.isFinite(value.x) || !Number.isFinite(value.y)) {
    throw new TypeError('initialPosition requires finite x and y');
  }
  return { x: Number(value.x), y: Number(value.y) };
}

function nonNegative(value, fallback) {
  const number = Number(value);
  return Number.isFinite(number) && number >= 0 ? number : fallback;
}

function increment(target, key) {
  target[key] = (target[key] || 0) + 1;
}
