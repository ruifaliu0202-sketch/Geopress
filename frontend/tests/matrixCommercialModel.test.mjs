import assert from 'node:assert/strict';
import test from 'node:test';

import { canMutateCommercial, commercialWindow, formatCommercialMoney, parseMoneyMinor, recognitionLabel, roiReasonLabel, roiStatusLabel } from '../src/features/workspace/mediaMatrix/commercial/model.ts';

test('commercial money parsing preserves exact minor units', () => {
  assert.equal(parseMoneyMinor('12.34'), 1234);
  assert.equal(parseMoneyMinor('12.3'), 1230);
  assert.equal(parseMoneyMinor('0.001'), undefined);
  assert.equal(formatCommercialMoney(1234, 'CNY').includes('12.34'), true);
});

test('commercial model exposes evidence and role states', () => {
  assert.equal(recognitionLabel('accrued'), '应计');
  assert.equal(roiStatusLabel({ status: 'missing_realized_revenue', reasons: [], evidenceIds: [] }), '缺少已实现收入');
  assert.equal(roiReasonLabel('positive_realized_cost_required'), '需要正的已实现成本');
  assert.equal(canMutateCommercial('admin'), true);
  assert.equal(canMutateCommercial('editor'), false);
});

test('commercial windows include the current calendar day', () => {
  const now = new Date('2026-07-17T12:30:00Z');
  const window = commercialWindow(7, now);
  assert.equal(window.from, '2026-07-11T00:00:00.000Z');
  assert.equal(window.to, now.toISOString());
});
