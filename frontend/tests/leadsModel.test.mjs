import assert from 'node:assert/strict';
import test from 'node:test';
import { leadNextStages, leadStageLabel } from '../src/features/workspace/mediaMatrix/leads/model.ts';

test('lead stage graph exposes only valid next stages', () => {
  assert.deepEqual(leadNextStages('new'), ['qualified', 'disqualified']);
  assert.deepEqual(leadNextStages('opportunity'), ['converted', 'closed_lost']);
  assert.deepEqual(leadNextStages('converted'), []);
});

test('lead stages have stable Chinese labels', () => {
  assert.equal(leadStageLabel('qualified'), '已确认');
  assert.equal(leadStageLabel('closed_lost'), '已关闭');
});
