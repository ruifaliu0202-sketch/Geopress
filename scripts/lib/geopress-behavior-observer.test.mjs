import assert from 'node:assert/strict';
import test from 'node:test';

import {
  BEHAVIOR_PROBES,
  containsAnyProbe,
  sanitizeObservedUrl,
  shapeOf,
  summarizePayload,
} from './geopress-behavior-observer.mjs';

test('detects probes without retaining payload values', () => {
  const payload = JSON.stringify({ title: BEHAVIOR_PROBES.typed, body: 'private draft value' });
  const summary = summarizePayload(payload, 'application/json');
  const serialized = JSON.stringify(summary);

  assert.equal(summary.probeMatches.typed, true);
  assert.equal(summary.probeMatches.pasted, false);
  assert.equal(containsAnyProbe(summary.probeMatches), true);
  assert.equal(serialized.includes(BEHAVIOR_PROBES.typed), false);
  assert.equal(serialized.includes('private draft value'), false);
  assert.deepEqual(summary.shape, { title: `string(${BEHAVIOR_PROBES.typed.length})`, body: 'string(19)' });
});

test('records form field names but not values', () => {
  const summary = summarizePayload('title=private-value&body=another-value&token=secret', 'application/x-www-form-urlencoded');

  assert.deepEqual(summary.fieldNames, ['title', 'body']);
  assert.equal(JSON.stringify(summary).includes('private-value'), false);
  assert.equal(JSON.stringify(summary).includes('another-value'), false);
  assert.equal(JSON.stringify(summary).includes('secret'), false);
});

test('redacts query values and long path identifiers', () => {
  assert.equal(
    sanitizeObservedUrl('https://example.com/note/1234567890123456?cursor=secret&tab=posted#fragment'),
    'https://example.com/note/:id?cursor=%5Bredacted%5D&tab=%5Bredacted%5D',
  );
  assert.equal(sanitizeObservedUrl('data:text/html,<p>private</p>'), 'data:[redacted]');
});

test('redacts sensitive object fields and records string lengths', () => {
  assert.deepEqual(shapeOf({ title: 'hello', xsec_token: 'secret' }), {
    title: 'string(5)',
    '[sensitive-key]': '[redacted]',
  });
});
