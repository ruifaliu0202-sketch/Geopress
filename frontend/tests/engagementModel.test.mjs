import assert from 'node:assert/strict';
import test from 'node:test';
import { canOperateEngagement, deliveryStatusLabel, engagementChannelLabel, pendingManualReply } from '../src/features/workspace/mediaMatrix/engagement/model.ts';

test('engagement role gate only allows owner and admin mutations', () => {
  assert.equal(canOperateEngagement('owner'), true);
  assert.equal(canOperateEngagement('admin'), true);
  assert.equal(canOperateEngagement('editor'), false);
  assert.equal(canOperateEngagement('viewer'), false);
});

test('engagement labels preserve channel and handoff status', () => {
  assert.equal(engagementChannelLabel('comment_thread'), '评论');
  assert.equal(deliveryStatusLabel('manual_required'), '待人工回复');
  assert.equal(pendingManualReply([{ id: 'a', status: 'succeeded' }, { id: 'b', status: 'manual_required' }]).id, 'b');
});

test('manual handoff is absent after connector success', () => {
  assert.equal(pendingManualReply([{ id: 'a', status: 'queued' }, { id: 'b', status: 'succeeded' }]), undefined);
});
