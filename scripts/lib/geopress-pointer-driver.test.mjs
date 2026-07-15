import assert from 'node:assert/strict';
import test from 'node:test';

import { PlaywrightPointerDriver } from './geopress-pointer-driver.mjs';

const motorProfile = Object.freeze({
  baseDwellMs: 20,
  baseHoldMs: 10,
  dwellFactor: 1,
});

function fixturePlan() {
  return {
    points: [
      { x: 0, y: 0, elapsedMs: 0 },
      { x: 10, y: 5, elapsedMs: 15 },
      { x: 20, y: 10, elapsedMs: 30 },
    ],
    distance: 25,
    durationMs: 30,
    correctionApplied: true,
  };
}

test('emits timed move-down-up events and retains the last position', async () => {
  const events = [];
  const page = {
    mouse: {
      move: async (x, y) => events.push(['move', x, y]),
      down: async ({ button }) => events.push(['down', button]),
      up: async ({ button }) => events.push(['up', button]),
      wheel: async () => undefined,
    },
  };
  const driver = new PlaywrightPointerDriver(page, {
    motorProfile,
    planner: ({ start }) => {
      assert.deepEqual(start, { x: 0, y: 0 });
      return fixturePlan();
    },
    sleep: async (ms) => events.push(['sleep', ms]),
  });

  await driver.clickBox({ x: 10, y: 5, width: 20, height: 10 });
  assert.deepEqual(events, [
    ['sleep', 15], ['move', 10, 5],
    ['sleep', 15], ['move', 20, 10],
    ['sleep', 20], ['down', 'left'], ['sleep', 10], ['up', 'left'],
  ]);
  assert.deepEqual(driver.lastPosition, { x: 20, y: 10 });
  assert.deepEqual(driver.diagnostics(), {
    driver: 'playwright_pointer_v1',
    moves: 1,
    clicks: 1,
    scrolls: 0,
    corrections: 1,
    averageDistancePx: 25,
    averageMoveDurationMs: 30,
    failures: {},
  });
});

test('marks pre-click failures as safe for compatibility fallback', async () => {
  const page = {
    mouse: {
      move: async () => { throw new Error('move fixture'); },
      down: async () => undefined,
      up: async () => undefined,
      wheel: async () => undefined,
    },
  };
  const driver = new PlaywrightPointerDriver(page, {
    motorProfile,
    planner: fixturePlan,
    sleep: async () => undefined,
  });
  await assert.rejects(
    driver.clickBox({ x: 0, y: 0, width: 10, height: 10 }),
    (error) => error?.phase === 'move' && error?.safeToFallback === true,
  );
});

test('marks release failures as ambiguous and prevents repeat clicks', async () => {
  const page = {
    mouse: {
      move: async () => undefined,
      down: async () => undefined,
      up: async () => { throw new Error('up fixture'); },
      wheel: async () => undefined,
    },
  };
  const driver = new PlaywrightPointerDriver(page, {
    motorProfile,
    planner: fixturePlan,
    sleep: async () => undefined,
  });
  await assert.rejects(
    driver.clickBox({ x: 0, y: 0, width: 10, height: 10 }),
    (error) => error?.phase === 'up' && error?.safeToFallback === false,
  );
});

test('splits wheel movement into ordered chunks with exact total delta', async () => {
  const events = [];
  const page = {
    mouse: {
      move: async () => undefined,
      down: async () => undefined,
      up: async () => undefined,
      wheel: async (x, y) => events.push(['wheel', x, y]),
    },
  };
  const driver = new PlaywrightPointerDriver(page, {
    motorProfile,
    planner: fixturePlan,
    random: () => 0.5,
    sleep: async (ms) => events.push(['sleep', ms]),
  });
  await driver.scroll(600, { minimumChunks: 2, maximumChunks: 3 });
  const wheelEvents = events.filter(([type]) => type === 'wheel');
  assert.equal(wheelEvents.length, 3);
  assert.equal(wheelEvents.reduce((sum, event) => sum + event[2], 0), 600);
  assert.equal(driver.diagnostics().scrolls, 1);
});
