import type { PublishJobStatus, PublishJobRunStatus } from '../../../types';

export const publishJobStatusOptions: Array<{ value: PublishJobStatus | 'all'; label: string }> = [
  { value: 'all', label: '全部状态' },
  { value: 'queued', label: '排队中' },
  { value: 'running', label: '执行中' },
  { value: 'manual_pending', label: '待人工确认' },
  { value: 'failed', label: '失败' },
  { value: 'retrying', label: '重试中' },
  { value: 'succeeded', label: '已成功' },
];

export function publishJobStatusLabel(status: PublishJobStatus) {
  return publishJobStatusOptions.find((option) => option.value === status)?.label ?? status;
}

export function publishJobStatusColor(status: PublishJobStatus): 'default' | 'info' | 'success' | 'warning' | 'error' {
  if (status === 'succeeded') return 'success';
  if (status === 'failed') return 'error';
  if (status === 'manual_pending' || status === 'retrying') return 'warning';
  if (status === 'queued' || status === 'running') return 'info';
  return 'default';
}

export function canRetryPublishJob(status: PublishJobStatus) {
  return status === 'failed' || status === 'retrying';
}

export function canConfirmPublishJob(status: PublishJobStatus) {
  return status === 'manual_pending';
}

export function isActivePublishRun(status?: PublishJobRunStatus) {
  return status === 'queued' || status === 'running';
}

export function isTerminalPublishRun(status?: PublishJobRunStatus) {
  return Boolean(status && !isActivePublishRun(status));
}

export function isInvalidPublishPackageError(error: unknown) {
  if (!(error instanceof Error)) return false;
  const message = error.message.toLowerCase();
  return message.includes('confirmed package') || message.includes('publish package') || message.includes('recreate it');
}
