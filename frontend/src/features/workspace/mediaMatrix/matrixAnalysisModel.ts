import type { MatrixAnalysisAggregate, MatrixAnalysisDimension, MatrixAnalysisQuery, MatrixAnalysisResult } from '../../../types';

export const matrixAnalysisDimensions: Array<{ value: MatrixAnalysisDimension; label: string }> = [
  { value: 'platform', label: '平台' },
  { value: 'account', label: '账号' },
  { value: 'group', label: '账号组' },
  { value: 'role', label: '运营角色' },
  { value: 'region', label: '区域' },
  { value: 'owner', label: '负责人' },
];

export function matrixAnalysisItems(result: MatrixAnalysisResult | null, dimension: MatrixAnalysisDimension): MatrixAnalysisAggregate[] {
  if (!result) return [];
  const values: Record<MatrixAnalysisDimension, MatrixAnalysisAggregate[]> = {
    summary: [result.summary], platform: result.byPlatform, account: result.byAccount, group: result.byGroup,
    role: result.byRole, region: result.byRegion, owner: result.byOwner,
  };
  return values[dimension];
}

export function matrixAnalysisWindow(days: number, now = new Date()): Pick<MatrixAnalysisQuery, 'from' | 'to'> {
  const to = new Date(now);
  const from = new Date(now);
  from.setUTCDate(from.getUTCDate() - days);
  return { from: from.toISOString(), to: to.toISOString() };
}

export function matrixCoverageLabel(item: MatrixAnalysisAggregate) {
  const measured = item.coverage.fresh + item.coverage.stale;
  return `${measured}/${item.coverage.sampleCount} 有效`;
}

export function canOperateMatrixReports(role?: string) {
  return role === 'owner' || role === 'admin';
}

export function compactMatrixMetric(value?: number) {
  if (value === undefined) return '-';
  return new Intl.NumberFormat('zh-CN', { notation: Math.abs(value) >= 10000 ? 'compact' : 'standard', maximumFractionDigits: 1 }).format(value);
}
