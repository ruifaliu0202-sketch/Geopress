import assert from 'node:assert/strict';
import test from 'node:test';

import { historyFromDate, selectContentSyncTarget } from '../src/features/workspace/mediaMatrix/viewModel.ts';

const account = { id: 'account-1', platformId: 'platform-1' };

test('historyFromDate includes today in the requested calendar-day window', () => {
  for (const [days, offset] of [[7, 6], [30, 29], [90, 89]]) {
    const expected = new Date();
    expected.setUTCDate(expected.getUTCDate() - offset);
    assert.equal(historyFromDate(days), expected.toISOString().slice(0, 10));
  }
});

test('selectContentSyncTarget prefers a succeeded job with external identity', () => {
  const target = selectContentSyncTarget({
    accounts: [account],
    metrics: [],
    platformId: 'platform-1',
    jobs: [
      { id: 'queued', status: 'queued', mediaAccountId: 'account-1', contentId: 'content-1', scheduledAt: '2026-07-17T12:00:00Z', attributionMetadata: { externalContentId: 'queued-id' }, externalUrl: '' },
      { id: 'succeeded', status: 'succeeded', mediaAccountId: 'account-1', contentId: 'content-1', scheduledAt: '2026-07-17T11:00:00Z', attributionMetadata: { externalContentId: 'published-id' }, externalUrl: 'https://example.test/published-id' },
    ],
  });
  assert.equal(target?.publishJobId, 'succeeded');
  assert.equal(target?.externalContentId, 'published-id');
});

test('selectContentSyncTarget excludes queued and manual-only jobs', () => {
  const target = selectContentSyncTarget({
    accounts: [account],
    metrics: [],
    jobs: [
      { id: 'queued', status: 'queued', mediaAccountId: 'account-1', contentId: 'content-1', scheduledAt: '2026-07-17T12:00:00Z', attributionMetadata: { externalContentId: 'queued-id' }, externalUrl: '' },
      { id: 'manual', status: 'manual_pending', mediaAccountId: 'account-1', contentId: 'content-1', scheduledAt: '2026-07-17T11:00:00Z', attributionMetadata: { externalContentId: 'manual-id' }, externalUrl: '' },
    ],
  });
  assert.equal(target, undefined);
});

test('selectContentSyncTarget can use metric identity for a succeeded job', () => {
  const target = selectContentSyncTarget({
    accounts: [account],
    jobs: [{ id: 'succeeded', status: 'succeeded', mediaAccountId: 'account-1', contentId: 'content-1', scheduledAt: '2026-07-17T11:00:00Z', attributionMetadata: {}, externalUrl: '' }],
    metrics: [{ publishJobId: 'succeeded', mediaAccountId: 'account-1', contentId: 'content-1', externalContentId: 'metric-id', externalUrl: 'https://example.test/metric-id' }],
  });
  assert.equal(target?.externalContentId, 'metric-id');
});
