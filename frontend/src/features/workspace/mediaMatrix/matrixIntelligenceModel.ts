import type { MatrixIntelligenceFreshness, MatrixIntelligenceInsight, MatrixIntelligenceWatchType } from '../../../types';

export const matrixIntelligenceWatchTypes: Array<{ value: MatrixIntelligenceWatchType; label: string }> = [
  { value: 'hotspot', label: '热点' },
  { value: 'competitor_account', label: '竞品账号' },
  { value: 'competitor_content', label: '竞品内容' },
  { value: 'industry_benchmark', label: '行业基准' },
];

export function matrixIntelligenceWatchTypeLabel(value: MatrixIntelligenceWatchType) {
  return matrixIntelligenceWatchTypes.find((item) => item.value === value)?.label ?? value;
}

const reasonLabels: Record<string, string> = {
  platform_mismatch: '平台不同',
  metric_mismatch: '指标不同',
  unit_mismatch: '单位不同',
  time_window_mismatch: '时间窗口不同',
  aggregation_semantics_mismatch: '累计/区间口径不同',
  engagement_rate_basis_mismatch: '互动率分母不同',
  engagement_rate_basis_missing: '缺少互动率分母',
  evidence_not_fresh: '证据已过期',
  confidence_too_low: '可信度不足',
  watchlist_context_mismatch: '观察清单不同',
  watch_type_mismatch: '观察类型不同',
  zero_comparison_baseline: '对照值为零',
  same_observation: '不能使用同一条观察自我对比',
};

export function matrixIntelligenceReasonLabel(value: string) {
  return reasonLabels[value] ?? value;
}

export function matrixIntelligenceFreshnessLabel(value: MatrixIntelligenceFreshness) {
  return value === 'fresh' ? '新鲜' : value === 'stale' ? '陈旧' : '过期';
}

export function matrixIntelligenceInsightStatus(insight: MatrixIntelligenceInsight) {
  if (!insight.comparisonEligible || insight.comparisonScore === undefined) {
    return { label: '证据不可比', tone: 'warning' as const };
  }
  return { label: insight.comparisonScore >= 0 ? '高于对照' : '低于对照', tone: insight.comparisonScore >= 0 ? 'success' as const : 'info' as const };
}
