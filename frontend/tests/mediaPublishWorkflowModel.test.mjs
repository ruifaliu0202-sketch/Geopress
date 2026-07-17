import assert from 'node:assert/strict';
import test from 'node:test';

import {
  canConfirmPublishJob,
  canRetryPublishJob,
  isActivePublishRun,
  isInvalidPublishPackageError,
  isTerminalPublishRun,
  publishJobStatusLabel,
} from '../src/features/workspace/mediaMatrix/publishWorkflowModel.ts';

test('publish actions are constrained by canonical job state', () => {
  assert.equal(canConfirmPublishJob('manual_pending'), true);
  assert.equal(canConfirmPublishJob('queued'), false);
  assert.equal(canRetryPublishJob('failed'), true);
  assert.equal(canRetryPublishJob('retrying'), true);
  assert.equal(canRetryPublishJob('running'), false);
});

test('publish run states distinguish active streams from terminal refreshes', () => {
  assert.equal(isActivePublishRun('queued'), true);
  assert.equal(isActivePublishRun('running'), true);
  assert.equal(isTerminalPublishRun('succeeded'), true);
  assert.equal(isTerminalPublishRun('failed'), true);
  assert.equal(isTerminalPublishRun(undefined), false);
});

test('package fallback errors route users back to publish preparation', () => {
  assert.equal(isInvalidPublishPackageError(new Error('publish job is missing a valid confirmed package; recreate it before publishing')), true);
  assert.equal(isInvalidPublishPackageError(new Error('network failed')), false);
  assert.equal(publishJobStatusLabel('manual_pending'), '待人工确认');
});
