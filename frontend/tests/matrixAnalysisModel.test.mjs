import assert from 'node:assert/strict';
import test from 'node:test';

import { canOperateMatrixReports, matrixAnalysisItems, matrixAnalysisWindow, matrixCoverageLabel } from '../src/features/workspace/mediaMatrix/matrixAnalysisModel.ts';

const aggregate = { key: 'p1', label: '平台 A', coverage: { sampleCount: 4, fresh: 2, stale: 1, expired: 1, missing: 0 } };
const result = { summary: { ...aggregate, key: 'summary' }, byPlatform: [aggregate], byAccount: [], byGroup: [], byRole: [], byRegion: [], byOwner: [] };

test('matrix analysis model selects dynamic dimensions and reports coverage', () => {
  assert.deepEqual(matrixAnalysisItems(result, 'platform'), [aggregate]);
  assert.equal(matrixAnalysisItems(result, 'owner').length, 0);
  assert.equal(matrixCoverageLabel(aggregate), '3/4 有效');
});

test('matrix report operations and windows are deterministic', () => {
  assert.equal(canOperateMatrixReports('owner'), true);
  assert.equal(canOperateMatrixReports('editor'), false);
  const now = new Date('2026-07-17T12:00:00.000Z');
  assert.deepEqual(matrixAnalysisWindow(7, now), { from: '2026-07-10T12:00:00.000Z', to: '2026-07-17T12:00:00.000Z' });
});
