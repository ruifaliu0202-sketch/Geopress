import assert from 'node:assert/strict';
import test from 'node:test';
import { matrixIntelligenceInsightStatus, matrixIntelligenceReasonLabel, matrixIntelligenceWatchTypeLabel } from '../src/features/workspace/mediaMatrix/matrixIntelligenceModel.ts';

test('intelligence model keeps comparison failures explicit', () => {
  assert.equal(matrixIntelligenceReasonLabel('engagement_rate_basis_mismatch'), '互动率分母不同');
  assert.equal(matrixIntelligenceWatchTypeLabel('industry_benchmark'), '行业基准');
  assert.deepEqual(matrixIntelligenceInsightStatus({ comparisonEligible: false, comparisonReasons: ['unit_mismatch'] }), { label: '证据不可比', tone: 'warning' });
});

test('intelligence score direction is only shown for eligible evidence', () => {
  assert.equal(matrixIntelligenceInsightStatus({ comparisonEligible: true, comparisonScore: 0.25 }).label, '高于对照');
  assert.equal(matrixIntelligenceInsightStatus({ comparisonEligible: true, comparisonScore: -0.1 }).label, '低于对照');
});
