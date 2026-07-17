import type { MatrixAlertRuleType, MatrixAlertSeverity, MatrixAlertStatus } from '../../../types';

export const matrixAlertRuleOptions: Array<{ value: MatrixAlertRuleType | ''; label: string }> = [
  { value: '', label: '全部规则' },
  { value: 'authorization_expired', label: '授权过期' },
  { value: 'health_changed', label: '健康变化' },
  { value: 'metrics_stale', label: '指标过期' },
  { value: 'sync_exhausted', label: '同步耗尽' },
  { value: 'follower_anomaly', label: '粉丝异常' },
  { value: 'publish_failed', label: '发布失败' },
];

export function matrixAlertRuleLabel(value: MatrixAlertRuleType) {
  return matrixAlertRuleOptions.find((option) => option.value === value)?.label ?? value;
}

export function matrixAlertStatusLabel(value: MatrixAlertStatus) {
  return { open: '待处理', acknowledged: '已确认', resolved: '已解决' }[value];
}

export function matrixAlertSeverityLabel(value: MatrixAlertSeverity) {
  return { info: '提示', warning: '警告', critical: '严重' }[value];
}

export function matrixAlertSeverityColor(value: MatrixAlertSeverity): 'info' | 'warning' | 'error' {
  return value === 'critical' ? 'error' : value;
}

export function canOperateMatrixAlerts(role?: string) {
  return role === 'owner' || role === 'admin';
}
