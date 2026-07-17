import type { EngagementChannel, EngagementReplyCommand, EngagementStatus } from './types';

export const engagementStatusOptions: Array<{ value: EngagementStatus | ''; label: string }> = [
  { value: '', label: '全部状态' }, { value: 'open', label: '待处理' }, { value: 'pending', label: '跟进中' },
  { value: 'resolved', label: '已解决' }, { value: 'archived', label: '已归档' },
];

export function engagementStatusLabel(value: EngagementStatus) {
  return engagementStatusOptions.find((item) => item.value === value)?.label ?? value;
}

export function engagementChannelLabel(value: EngagementChannel) {
  return value === 'comment_thread' ? '评论' : '私信';
}

export function deliveryStatusLabel(value: string) {
  const labels: Record<string, string> = { received: '已接收', draft: '草稿', queued: '等待发送', sending: '发送中', sent: '人工确认已发', delivered: '平台已送达', failed: '发送失败', manual_required: '待人工回复' };
  return labels[value] ?? value;
}

export function canOperateEngagement(role?: string) {
  return role === 'owner' || role === 'admin';
}

export function pendingManualReply(items: EngagementReplyCommand[]) {
  return [...items].reverse().find((item) => item.status === 'manual_required');
}
