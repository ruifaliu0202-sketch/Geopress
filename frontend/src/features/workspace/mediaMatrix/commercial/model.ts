import type { CommercialEventKind, CommercialRecognition, CommercialROI } from './types';

export const commercialCategories: Array<{ value: string; label: string; kind: CommercialEventKind; recognition?: CommercialRecognition }> = [
  { value: 'commerce_revenue', label: '电商收入', kind: 'revenue' },
  { value: 'advertising_revenue', label: '广告收入', kind: 'revenue' },
  { value: 'campaign_spend', label: '活动支出', kind: 'cost' },
  { value: 'creator_cost', label: '达人费用', kind: 'cost' },
  { value: 'service_fee', label: '服务费用', kind: 'cost' },
  { value: 'lead_value', label: '线索价值', kind: 'proxy', recognition: 'proxy' },
  { value: 'operator_adjustment', label: '人工调整', kind: 'cost' },
];

export function parseMoneyMinor(value: string) {
  const normalized = value.trim();
  if (!/^\d+(\.\d{1,2})?$/.test(normalized)) return undefined;
  const [whole, fraction = ''] = normalized.split('.');
  const minor = BigInt(whole) * 100n + BigInt(fraction.padEnd(2, '0'));
  if (minor <= 0n || minor > BigInt(Number.MAX_SAFE_INTEGER)) return undefined;
  return Number(minor);
}

export function formatCommercialMoney(amountMinor: number, currency: string) {
  return new Intl.NumberFormat('zh-CN', { style: 'currency', currency, minimumFractionDigits: 2 }).format(amountMinor / 100);
}

export function recognitionLabel(value: CommercialRecognition) {
  return { planned: '计划', accrued: '应计', realized: '已实现', proxy: '价值代理' }[value];
}

export function roiStatusLabel(roi: CommercialROI) {
  const labels: Record<string, string> = {
    comparable: roi.roi === undefined ? '可比较' : `ROI ${(roi.roi * 100).toFixed(1)}%`,
    no_realized_facts: '暂无已实现事实',
    missing_realized_revenue: '缺少已实现收入',
    missing_positive_cost: '缺少已实现成本',
    insufficient_evidence: '证据不足',
    currency_not_comparable: '币种需分别核算',
  };
  return labels[roi.status] ?? roi.status;
}

export function roiReasonLabel(value: string) {
  const labels: Record<string, string> = {
    no_commercial_events: '当前范围没有商业事件',
    realized_revenue_and_cost_missing: '缺少已实现收入与成本',
    positive_realized_revenue_evidence_required: '需要可信的已实现收入证据',
    positive_realized_cost_required: '需要正的已实现成本',
    realized_fact_or_attribution_confidence_below_threshold: '事实或归因置信度不足',
    multiple_currencies_require_separate_reporting: '不同币种需分别核算',
  };
  return labels[value] ?? value;
}

export function commercialWindow(days: number, now = new Date()) {
  const to = new Date(now);
  const from = new Date(now);
  from.setUTCDate(from.getUTCDate() - (days - 1));
  from.setUTCHours(0, 0, 0, 0);
  return { from: from.toISOString(), to: to.toISOString() };
}

export function canMutateCommercial(role: string) {
  return role === 'owner' || role === 'admin';
}
