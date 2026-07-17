import type {
  ContentMetric,
  MediaAccountMetricSnapshot,
  MediaAccount,
  NormalizedMetricValue as NormalizedMetricValueType,
  PublishJob,
} from '../../../types';

const unavailableMetric: NormalizedMetricValueType = {
  value: null,
  status: 'unavailable',
  reason: 'legacy_unknown',
  aggregationMode: 'unknown',
};

function legacyMetric(value: number, sourceKey: string): NormalizedMetricValueType {
  if (value <= 0) return { ...unavailableMetric, sourceKey };
  return {
    value,
    status: 'observed',
    reason: 'legacy_positive',
    sourceKey,
    aggregationMode: 'unknown',
  };
}

export function contentMetricValue(
  item: ContentMetric,
  key: keyof NonNullable<ContentMetric['normalizedMetrics']>,
): NormalizedMetricValueType {
  const normalized = item.normalizedMetrics?.[key];
  if (normalized && typeof normalized === 'object' && 'status' in normalized) return normalized;
  const flat: Partial<Record<typeof key, number>> = {
    impressionCount: item.impressionCount,
    viewCount: item.viewCount,
    likeCount: item.likeCount,
    commentCount: item.commentCount,
    shareCount: item.shareCount,
    favoriteCount: item.favoriteCount,
    clickCount: item.clickCount,
    engagementRate: item.engagementRate,
  };
  return legacyMetric(flat[key] ?? 0, String(key));
}

export function accountMetricValue(
  item: MediaAccountMetricSnapshot,
  key: keyof NonNullable<MediaAccountMetricSnapshot['normalizedMetrics']>,
): NormalizedMetricValueType {
  const normalized = item.normalizedMetrics?.[key];
  if (normalized) return normalized;
  const flat: Partial<Record<typeof key, number>> = {
    followerCount: item.followerCount,
    followingCount: item.followingCount,
    contentCount: item.contentCount,
    totalLikeCount: item.totalLikeCount,
    totalFavoriteCount: item.totalFavoriteCount,
    totalCommentCount: item.totalCommentCount,
    totalShareCount: item.totalShareCount,
    engagementRate: item.engagementRate,
  };
  return legacyMetric(flat[key] ?? 0, String(key));
}

export function historyFromDate(days: 7 | 30 | 90) {
  const date = new Date();
  date.setUTCDate(date.getUTCDate() - days + 1);
  return date.toISOString().slice(0, 10);
}

export function normalizedMetricLabel(metric?: NormalizedMetricValueType, rate = false) {
  if (!metric || metric.value === null) return '-';
  if (rate) return `${(metric.value * 100).toFixed(2)}%`;
  return new Intl.NumberFormat('zh-CN', { notation: Math.abs(metric.value) >= 10000 ? 'compact' : 'standard', maximumFractionDigits: 1 }).format(metric.value);
}

export function formatMetricCapturedAt(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value || '-';
  return date.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' });
}

export type ContentSyncTarget = {
  mediaAccountId: string;
  publishJobId: string;
  contentId: string;
  externalContentId: string;
  externalUrl: string;
};

export function selectContentSyncTarget(input: {
  jobs: PublishJob[];
  metrics: ContentMetric[];
  accounts: MediaAccount[];
  platformId?: string;
  accountId?: string;
  contentId?: string;
}): ContentSyncTarget | undefined {
  const matches = (accountId: string, contentId: string) => {
    const account = input.accounts.find((item) => item.id === accountId);
    return (!input.platformId || account?.platformId === input.platformId) &&
      (!input.accountId || accountId === input.accountId) &&
      (!input.contentId || contentId === input.contentId);
  };
  const succeededJobs = input.jobs
    .filter((job) => job.status === 'succeeded' && matches(job.mediaAccountId, job.contentId))
    .sort((left, right) => Date.parse(right.scheduledAt) - Date.parse(left.scheduledAt));
  for (const job of succeededJobs) {
    const externalContentId = stringMetadata(job.attributionMetadata.externalContentId) || stringMetadata(job.attributionMetadata.externalId);
    const externalUrl = job.externalUrl || stringMetadata(job.attributionMetadata.externalUrl);
    if (externalContentId) {
      return { mediaAccountId: job.mediaAccountId, publishJobId: job.id, contentId: job.contentId, externalContentId, externalUrl };
    }
  }
  for (const metric of input.metrics) {
    if (!metric.publishJobId || !metric.externalContentId || !matches(metric.mediaAccountId, metric.contentId)) continue;
    const job = succeededJobs.find((candidate) => candidate.id === metric.publishJobId);
    if (!job) continue;
    return {
      mediaAccountId: metric.mediaAccountId,
      publishJobId: metric.publishJobId,
      contentId: metric.contentId,
      externalContentId: metric.externalContentId,
      externalUrl: metric.externalUrl || job.externalUrl,
    };
  }
  return undefined;
}

function stringMetadata(value: unknown) {
  return typeof value === 'string' ? value.trim() : '';
}
