import assert from 'node:assert/strict';
import test from 'node:test';

import {
  canOperateMatrixAlerts,
  matrixAlertRuleLabel,
  matrixAlertSeverityColor,
  matrixAlertStatusLabel,
} from '../src/features/workspace/mediaMatrix/matrixAlertModel.ts';

test('matrix alert model maps operational states and roles', () => {
  assert.equal(matrixAlertRuleLabel('publish_failed'), '发布失败');
  assert.equal(matrixAlertStatusLabel('acknowledged'), '已确认');
  assert.equal(matrixAlertSeverityColor('critical'), 'error');
  assert.equal(canOperateMatrixAlerts('owner'), true);
  assert.equal(canOperateMatrixAlerts('admin'), true);
  assert.equal(canOperateMatrixAlerts('editor'), false);
});
