import assert from 'node:assert/strict';
import test from 'node:test';

import {
  mergeBrowserLoginState,
  resolveBrowserLoginLeaseDeadline,
} from './geopress-browser-login-state.mjs';

const initial = Object.freeze({
  sessionId: 'session_1',
  loginUrl: 'https://example.test/login',
  pageUrl: 'https://example.test/login',
  profileDir: '/tmp/profile',
  stateFile: '/tmp/profile/state.json',
  leaseFile: '/tmp/profile/lease.json',
  platform: 'fixture',
  startedAt: '2026-07-16T00:00:00.000Z',
  alreadyLoggedIn: false,
  qrScreenshotData: 'data:image/png;base64,fixture',
  qrSelector: 'canvas',
});

test('retains the QR start snapshot while a login watcher is active', () => {
  const next = mergeBrowserLoginState(initial, {
    pageUrl: 'https://example.test/login',
    loggedIn: false,
    lastCheckedAt: '2026-07-16T00:00:01.000Z',
    rawStatus: { reason: 'login_not_confirmed' },
  });
  assert.equal(next.qrScreenshotData, initial.qrScreenshotData);
  assert.equal(next.qrSelector, 'canvas');
  assert.equal(next.startedAt, initial.startedAt);
  assert.equal(next.lastCheckedAt, '2026-07-16T00:00:01.000Z');
});

test('drops an ephemeral QR after completion or timeout', () => {
  for (const terminal of [{ loggedIn: true }, { loggedIn: false, timedOut: true }]) {
    const next = mergeBrowserLoginState(initial, terminal);
    assert.equal(next.qrScreenshotData, '');
    assert.equal(next.qrSelector, '');
  }
});

test('extends a watcher only from its own valid lease', () => {
  const fallback = Date.parse('2026-07-16T00:05:00.000Z');
  const renewed = Date.parse('2026-07-16T00:10:00.000Z');
  assert.equal(resolveBrowserLoginLeaseDeadline({
    sessionId: 'session_1',
    expiresAt: '2026-07-16T00:10:00.000Z',
  }, 'session_1', fallback), renewed);
  assert.equal(resolveBrowserLoginLeaseDeadline({
    sessionId: 'session_2',
    expiresAt: '2026-07-16T00:10:00.000Z',
  }, 'session_1', fallback), fallback);
  assert.equal(resolveBrowserLoginLeaseDeadline({ expiresAt: 'invalid' }, 'session_1', fallback), fallback);
});
