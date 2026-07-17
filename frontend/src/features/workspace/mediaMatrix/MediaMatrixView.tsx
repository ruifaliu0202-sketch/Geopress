import type { ReactNode } from 'react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Chip,
  CircularProgress,
  FormControl,
  Grid,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Tab,
  Tabs,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material';
import AddIcon from '@mui/icons-material/Add';
import AutorenewIcon from '@mui/icons-material/Autorenew';
import LoginOutlinedIcon from '@mui/icons-material/LoginOutlined';
import VisibilityOutlinedIcon from '@mui/icons-material/VisibilityOutlined';
import {
  fetchContentMetricPage,
  fetchMediaAccountMatrix,
  fetchMediaAccountMetricSnapshotPage,
  requestMediaAccountSync,
} from '../../../api';
import { InfoRow, MetricCard, Section } from '../../../components/common';
import type { ContentMetric, MediaAccountMatrixItem, MediaAccountMetricSnapshot, MetricHistoryPageInfo, WorkspaceData } from '../../../types';
import {
  accountName,
  connectMethodLabel,
  contentName,
  formatDate,
  mediaAccountStatusLabel,
  platformName,
} from '../../../utils/formatters';
import {
  buildMatrixPlatformConfigs,
  matrixOverviewKey,
  platformConfigByKey,
  platformKeyForId,
  type MatrixPlatformConfig,
  type MatrixPlatformKey,
} from './model';
import { AccountTrendPanel } from './AccountTrendPanel';
import { AccountAssetsPanel } from './accountAssets';
import { ContentMetricsPanel } from './ContentMetricsPanel';
import { MatrixMetricFilters } from './MatrixMetricFilters';
import { MatrixAlertsPanel } from './MatrixAlertsPanel';
import { MatrixAnalyticsPanel } from './MatrixAnalyticsPanel';
import { MatrixIntelligencePanel } from './MatrixIntelligencePanel';
import { PublishWorkloadPanel } from './PublishWorkloadPanel';
import { MatrixCommercialPanel } from './commercial';
import { EngagementInboxPanel } from './engagement';
import { LeadsPanel } from './leads';
import { historyFromDate, selectContentSyncTarget } from './viewModel';

export type MediaMatrixViewProps = {
  token: string;
  workspaceId: string;
  data: WorkspaceData;
  onChanged: () => void;
  onCreateMediaAccount: () => void;
  onLoginMediaAccount: (accountId: string) => void;
  onPreparePublish: (contentId: string, accountId?: string) => void;
};

type AsyncState<T> = {
  items: T;
  loading: boolean;
  error: string | null;
};

const emptyState = { loading: false, error: null };

function errorMessage(err: unknown, fallback: string) {
  return err instanceof Error ? err.message : fallback;
}

function LoadingRow({ label }: { label: string }) {
  return (
    <Stack direction="row" spacing={1.25} alignItems="center" sx={{ minHeight: 72, py: 1 }}>
      <CircularProgress size={20} />
      <Typography color="text.secondary">{label}</Typography>
    </Stack>
  );
}

function EmptyText({ children }: { children: string }) {
  return (
    <Box
      sx={{
        minHeight: 72,
        display: 'flex',
        alignItems: 'center',
        border: '1px dashed',
        borderColor: 'divider',
        borderRadius: 1,
        bgcolor: 'action.hover',
        px: 2,
        py: 1.5,
        width: '100%',
        boxSizing: 'border-box',
      }}
    >
      <Typography color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
        {children}
      </Typography>
    </Box>
  );
}

function ProductTable({ children, minWidth = 760 }: { children: ReactNode; minWidth?: number }) {
  return (
    <TableContainer sx={{ width: '100%', overflowX: 'auto', WebkitOverflowScrolling: 'touch' }}>
      <Table
        sx={{
          minWidth,
          '& .MuiTableCell-root': {
            verticalAlign: 'top',
            overflowWrap: 'anywhere',
          },
          '& .MuiTableCell-head': {
            whiteSpace: 'nowrap',
          },
        }}
      >
        {children}
      </Table>
    </TableContainer>
  );
}

const wrappingTextSx = {
  minWidth: 0,
  overflowWrap: 'anywhere',
};

const secondaryTextSx = {
  ...wrappingTextSx,
  display: '-webkit-box',
  WebkitBoxOrient: 'vertical',
  WebkitLineClamp: 2,
  overflow: 'hidden',
} as const;

type ChipColor = 'default' | 'primary' | 'info' | 'success' | 'warning' | 'error';
type SignalSeverity = 'success' | 'info' | 'warning' | 'error';

type ProductSignal = {
  title: string;
  detail: string;
  severity?: SignalSeverity;
};

type SummaryChip = {
  label: string;
  color?: ChipColor;
};

function SummaryTile({
  label,
  value,
  helper,
  chips = [],
}: {
  label: string;
  value: ReactNode;
  helper: string;
  chips?: SummaryChip[];
}) {
  return (
    <Box
      sx={{
        height: '100%',
        minHeight: 128,
        border: '1px solid',
        borderColor: 'divider',
        borderRadius: 1,
        bgcolor: 'background.paper',
        p: 1.5,
      }}
    >
      <Stack spacing={1} sx={{ minWidth: 0 }}>
        <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
          {label}
        </Typography>
        <Typography variant="h3" sx={wrappingTextSx}>
          {value}
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
          {helper}
        </Typography>
        {chips.length > 0 && (
          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
            {chips.map((chip) => (
              <Chip key={chip.label} size="small" label={chip.label} color={chip.color ?? 'default'} variant="outlined" />
            ))}
          </Stack>
        )}
      </Stack>
    </Box>
  );
}

function SignalPanel({ signals, emptyText }: { signals: ProductSignal[]; emptyText: string }) {
  if (signals.length === 0) {
    return <Alert severity="success">{emptyText}</Alert>;
  }
  return (
    <Stack spacing={1}>
      {signals.map((signal) => (
        <Alert key={`${signal.title}:${signal.detail}`} severity={signal.severity ?? 'info'} sx={{ alignItems: 'flex-start' }}>
          <Typography fontWeight={700} sx={wrappingTextSx}>
            {signal.title}
          </Typography>
          <Typography variant="body2" sx={wrappingTextSx}>
            {signal.detail}
          </Typography>
        </Alert>
      ))}
    </Stack>
  );
}

function countItems<T>(items: T[], predicate: (item: T) => boolean) {
  return items.filter(predicate).length;
}

type MatrixAccountView = {
  id: string;
  platformId: string;
  platformKey: MatrixPlatformKey;
  platformName: string;
  name: string;
  externalId: string;
  group: string;
  status: string;
  healthStatus: string;
  dataFreshness: string;
  connectMethodId: string;
  loginMethod: string;
  followerCount: number;
  contentCount: number;
  readCount: number;
  engagementRate: number;
  metricCount: number;
  lastProfileSyncedAt: string;
  lastMetricsSyncedAt: string;
  lastSyncStatus: string;
  lastSyncMessage: string;
  warnings: string[];
};

type MatrixPublishBackflowView = {
  id: string;
  platformId: string;
  platformKey: MatrixPlatformKey;
  platformName: string;
  accountId: string;
  accountName: string;
  contentTitle: string;
  status: string;
  capturedAt: string;
  readCount: number;
  likeCount: number;
  commentCount: number;
  externalUrl: string;
  sourceLabel: string;
};

type MatrixPlatformSummary = {
  accountCount: number;
  connectedCount: number;
  authIssueCount: number;
  staleCount: number;
  followerCount: number;
  readCount: number;
  publishMetricCount: number;
  issueCount: number;
};

function compactNumber(value: number) {
  return new Intl.NumberFormat('zh-CN', {
    notation: value >= 10000 ? 'compact' : 'standard',
    maximumFractionDigits: 1,
  }).format(value);
}

function percentValue(value: number) {
  return `${(value * 100).toFixed(2)}%`;
}

function matrixStatusLabel(value: string) {
  const labels: Record<string, string> = {
    connected: '已连接',
    pending_login: '待登录',
    qr_waiting: '等待扫码',
    login_waiting: '登录中',
    expired: '已过期',
    needs_auth: '待授权',
    draft: '草稿',
    healthy: '健康',
    unknown: '未知',
    watching: '观察中',
    needs_authorization: '需授权',
    fresh: '最新',
    stale: '待刷新',
    missing: '无快照',
    published: '已发布',
    succeeded: '成功',
    queued: '排队中',
    running: '执行中',
    retrying: '重试中',
    failed: '失败',
    manual_pending: '待确认',
    done: '完成',
    active: '进行中',
    pending: '待接入',
    blocked: '受阻',
    high: '高',
    medium: '中',
    low: '低',
  };
  return labels[value] ?? value;
}

function matrixStatusColor(value: string): 'default' | 'primary' | 'info' | 'success' | 'warning' | 'error' {
  if (['connected', 'healthy', 'fresh', 'published', 'succeeded', 'done'].includes(value)) {
    return 'success';
  }
  if (['pending_login', 'qr_waiting', 'login_waiting', 'needs_auth', 'needs_authorization', 'stale', 'manual_pending', 'active', 'watching', 'queued', 'running', 'retrying'].includes(value)) {
    return 'warning';
  }
  if (['missing', 'blocked', 'failed', 'expired'].includes(value)) {
    return 'error';
  }
  if (['pending', 'draft'].includes(value)) {
    return 'info';
  }
  return 'default';
}

function matrixDate(value?: string) {
  if (!value) {
    return '-';
  }
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) {
    return value;
  }
  return formatDate(value);
}

function matrixSummary(accounts: MatrixAccountView[], contentRows: MatrixPublishBackflowView[]): MatrixPlatformSummary {
  return {
    accountCount: accounts.length,
    connectedCount: accounts.filter((account) => account.status === 'connected').length,
    authIssueCount: accounts.filter((account) => account.status !== 'connected').length,
    staleCount: accounts.filter((account) => account.dataFreshness !== 'fresh').length,
    followerCount: accounts.reduce((sum, account) => sum + account.followerCount, 0),
    readCount: contentRows.reduce((sum, item) => sum + item.readCount, 0),
    publishMetricCount: contentRows.filter((item) => item.sourceLabel !== '发布任务').length,
    issueCount: accounts.filter((account) => account.warnings.length > 0 || account.status !== 'connected' || account.dataFreshness !== 'fresh').length,
  };
}

function matrixAccountViews(items: MediaAccountMatrixItem[], data: WorkspaceData, platformConfigs: MatrixPlatformConfig[]): MatrixAccountView[] {
  return items.map((item) => {
    const platform =
      data.mediaPlatforms.find((candidate) => candidate.id === item.account.platformId) ??
      (item.platform.id === item.account.platformId ? item.platform : undefined);
    const platformKey = platformKeyForId(item.account.platformId);
    const platformConfig = platformConfigByKey(platformConfigs, platformKey);
    const latestSnapshot = item.latestSnapshot;
    const accountMetrics = data.publishJobs.filter((job) => job.mediaAccountId === item.account.id);
    return {
      id: item.account.id,
      platformId: item.account.platformId,
      platformKey,
      platformName: platform?.name || platformConfig?.label || item.account.platformId,
      name: item.account.name,
      externalId: item.account.externalId,
      group: item.account.accountGroup || '未分组',
      status: item.account.status,
      healthStatus: item.account.healthStatus || 'unknown',
      dataFreshness: item.dataFreshness || latestSnapshot?.freshnessStatus || 'missing',
      connectMethodId: item.account.connectMethodId,
      loginMethod: item.account.loginMethod,
      followerCount: latestSnapshot?.followerCount ?? 0,
      contentCount: latestSnapshot?.contentCount ?? accountMetrics.length,
      readCount: 0,
      engagementRate: latestSnapshot?.engagementRate ?? 0,
      metricCount: item.contentMetricCount,
      lastProfileSyncedAt: matrixDate(item.account.lastProfileSyncedAt),
      lastMetricsSyncedAt: matrixDate(item.account.lastMetricsSyncedAt ?? latestSnapshot?.capturedAt),
      lastSyncStatus: item.latestSyncJob?.status || item.account.lastSyncStatus || '',
      lastSyncMessage: item.latestSyncJob?.errorMessage || item.account.lastSyncMessage || '',
      warnings: item.warnings ?? [],
    };
  });
}

function matrixPublishBackflowViews(
  metrics: ContentMetric[],
  accounts: MatrixAccountView[],
  data: WorkspaceData,
  platformConfigs: MatrixPlatformConfig[],
): MatrixPublishBackflowView[] {
  // 历史行可能是 lifetime cumulative，同一发布对象只取最新快照用于概览，不能跨日期求和。
  const seen = new Set<string>();
  const latestMetrics = metrics.filter((item) => {
    const key = item.publishJobId || `${item.mediaAccountId}:${item.externalContentId || item.contentId}`;
    if (seen.has(key)) return false;
    seen.add(key);
    return true;
  });
  return latestMetrics.map((item) => {
    const account = accounts.find((candidate) => candidate.id === item.mediaAccountId);
    const platform = data.mediaPlatforms.find((candidate) => candidate.id === item.platformId);
    const platformKey = account?.platformKey || platformKeyForId(item.platformId);
    const platformConfig = platformConfigByKey(platformConfigs, platformKey);
    const publishJob = data.publishJobs.find((job) => job.id === item.publishJobId);
    const readCount = item.viewCount;
    return {
      id: item.id,
      platformId: item.platformId,
      platformKey,
      platformName: account?.platformName || platform?.name || platformConfig?.label || item.platformId || '未知平台',
      accountId: item.mediaAccountId,
      accountName: account?.name || accountName(data.mediaAccounts, item.mediaAccountId),
      contentTitle: contentName(data.contents, item.contentId),
      status: publishJob?.status || 'published',
      capturedAt: matrixDate(item.capturedAt || item.metricDate),
      readCount,
      likeCount: item.likeCount,
      commentCount: item.commentCount,
      externalUrl: item.externalUrl || publishJob?.externalUrl || '',
      sourceLabel: item.publishJobId ? '发布任务回流' : '手动指标',
    };
  });
}

function publishJobsWithoutMetrics(
  data: WorkspaceData,
  accounts: MatrixAccountView[],
  metrics: ContentMetric[],
  platformConfigs: MatrixPlatformConfig[],
): MatrixPublishBackflowView[] {
  const metricJobIds = new Set(metrics.map((item) => item.publishJobId).filter(Boolean));
  return data.publishJobs
    .filter((job) => !metricJobIds.has(job.id))
    .slice(0, 20)
    .map((job) => {
      const account = accounts.find((item) => item.id === job.mediaAccountId);
      const platformKey = account?.platformKey || '';
      const platformConfig = platformConfigByKey(platformConfigs, platformKey);
      return {
        id: `job-${job.id}`,
        platformId: account?.platformId || '',
        platformKey,
        platformName: account?.platformName || platformConfig?.label || '未知平台',
        accountId: job.mediaAccountId,
        accountName: account?.name || accountName(data.mediaAccounts, job.mediaAccountId),
        contentTitle: contentName(data.contents, job.contentId),
        status: job.status,
        capturedAt: matrixDate(job.scheduledAt),
        readCount: 0,
        likeCount: 0,
        commentCount: 0,
        externalUrl: job.externalUrl,
        sourceLabel: '发布任务',
      };
    });
}

function withAccountReadTotals(accounts: MatrixAccountView[], contentRows: MatrixPublishBackflowView[]) {
  return accounts.map((account) => ({
    ...account,
    readCount: contentRows
      .filter((item) => item.accountId === account.id)
      .reduce((sum, item) => sum + item.readCount, 0),
  }));
}

function matrixOperationalSignals({
  accounts,
  contentRows,
  data,
  realMetricCount,
}: {
  accounts: MatrixAccountView[];
  contentRows: MatrixPublishBackflowView[];
  data: WorkspaceData;
  realMetricCount: number;
}): ProductSignal[] {
  const connectedCount = countItems(accounts, (account) => account.status === 'connected');
  const staleCount = countItems(accounts, (account) => account.dataFreshness !== 'fresh');
  const warningCount = countItems(accounts, (account) => account.warnings.length > 0 || Boolean(account.lastSyncMessage));
  const taskOnlyCount = countItems(contentRows, (row) => row.sourceLabel === '发布任务');
  const signals: ProductSignal[] = [];

  if (accounts.length === 0) {
    signals.push({
      title: '还没有账号资产',
      detail: '先新增并授权媒体账号，矩阵页才会展示粉丝快照、账号健康状态和任务回流。',
      severity: 'warning',
    });
    return signals;
  }

  if (connectedCount === 0) {
    signals.push({
      title: '账号尚未完成授权',
      detail: '当前账号都不能稳定拉取主页或内容数据，请优先处理待登录、过期或需授权账号。',
      severity: 'error',
    });
  }

  if (staleCount > 0) {
    signals.push({
      title: `${staleCount} 个账号需要刷新快照`,
      detail: '这些账号缺少最新粉丝、内容数或主页指标，点击账号同步可创建数据同步任务。',
      severity: 'warning',
    });
  }

  if (data.publishJobs.length === 0) {
    signals.push({
      title: '还没有发布任务',
      detail: '发布任务是内容表现回流的锚点。先从内容生成或发布计划创建任务，再观察平台执行和指标采集。',
      severity: 'info',
    });
  } else if (realMetricCount === 0) {
    signals.push({
      title: '发布任务还没有形成单篇指标',
      detail: `已看到 ${taskOnlyCount} 条发布任务记录，但暂无平台回传的阅读、点赞或评论数据，请在任务发布成功后运行内容指标同步。`,
      severity: 'warning',
    });
  }

  if (warningCount > 0) {
    signals.push({
      title: `${warningCount} 个账号有采集提示`,
      detail: '列表中的告警来自同步任务或平台适配器，通常需要重新登录、等待平台开放数据或调整采集入口。',
      severity: 'warning',
    });
  }

  return signals.slice(0, 4);
}

function matrixPlatformSignals({
  platform,
  accounts,
  contentRows,
  realMetricCount,
}: {
  platform: MatrixPlatformConfig;
  accounts: MatrixAccountView[];
  contentRows: MatrixPublishBackflowView[];
  realMetricCount: number;
}): ProductSignal[] {
  const connectedCount = countItems(accounts, (account) => account.status === 'connected');
  const staleCount = countItems(accounts, (account) => account.dataFreshness !== 'fresh');
  const taskOnlyCount = countItems(contentRows, (row) => row.sourceLabel === '发布任务');
  const signals: ProductSignal[] = [];

  if (accounts.length === 0) {
    signals.push({
      title: `${platform.label}暂无账号`,
      detail: '当前平台没有可分析账号。新增账号并完成授权后，才会进入平台级粉丝、内容和任务回流统计。',
      severity: 'warning',
    });
    return signals;
  }

  if (connectedCount === 0) {
    signals.push({
      title: '账号授权未就绪',
      detail: `${platform.label}账号尚未处于已连接状态，优先处理登录或授权后再运行同步。`,
      severity: 'error',
    });
  }

  if (staleCount > 0) {
    signals.push({
      title: '账号快照待补齐',
      detail: `${staleCount} 个账号缺少最新主页或指标快照，平台粉丝、内容数和互动率可能不完整。`,
      severity: 'warning',
    });
  }

  if (contentRows.length === 0) {
    signals.push({
      title: '暂无发布或内容回流',
      detail: '为该平台创建发布任务并执行后，再采集单篇内容指标，列表才会出现阅读和互动数据。',
      severity: 'info',
    });
  } else if (realMetricCount === 0) {
    signals.push({
      title: '只有发布任务，还没有指标',
      detail: `${taskOnlyCount} 条任务已进入矩阵，但还没有平台回传阅读、点赞或评论。请在发布成功后同步内容指标。`,
      severity: 'warning',
    });
  }

  return signals.slice(0, 3);
}

function matrixReadinessLabel(accounts: MatrixAccountView[], contentRows: MatrixPublishBackflowView[]) {
  if (accounts.length === 0) {
    return '待绑定账号';
  }
  if (!accounts.some((account) => account.status === 'connected')) {
    return '待授权账号';
  }
  if (!contentRows.some((row) => row.sourceLabel !== '发布任务')) {
    return '待回流指标';
  }
  return '可分析';
}

function PlatformStatusCard({
  platform,
  active,
  summary,
  onSelect,
}: {
  platform: MatrixPlatformConfig;
  active: boolean;
  summary: MatrixPlatformSummary;
  onSelect: () => void;
}) {
  return (
    <Box
      component="button"
      type="button"
      onClick={onSelect}
      sx={{
        width: '100%',
        minHeight: 192,
        textAlign: 'left',
        border: '1px solid',
        borderColor: active ? 'primary.main' : 'divider',
        borderRadius: 1,
        bgcolor: active ? 'action.selected' : 'background.paper',
        p: 2,
        cursor: 'pointer',
        font: 'inherit',
        color: 'inherit',
        transition: 'border-color 120ms ease, background-color 120ms ease',
        '&:hover': {
          borderColor: 'primary.main',
          bgcolor: 'action.hover',
        },
      }}
    >
      <Stack spacing={1.5} sx={{ minWidth: 0 }}>
        <Stack direction="row" spacing={1.25} alignItems="center">
          <Box
            sx={{
              width: 42,
              height: 42,
              borderRadius: 1,
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              bgcolor: 'primary.main',
              color: 'primary.contrastText',
              fontWeight: 800,
              flexShrink: 0,
            }}
          >
            {platform.iconLabel}
          </Box>
          <Box sx={{ minWidth: 0 }}>
            <Typography fontWeight={800} sx={wrappingTextSx}>
              {platform.label}
            </Typography>
            <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
              {platform.description}
            </Typography>
          </Box>
        </Stack>
        <Grid container spacing={1}>
          <Grid size={6}>
            <InfoRow label="账号" value={String(summary.accountCount)} />
          </Grid>
          <Grid size={6}>
            <InfoRow label="已连接" value={String(summary.connectedCount)} />
          </Grid>
          <Grid size={6}>
            <InfoRow label="待授权" value={String(summary.authIssueCount)} />
          </Grid>
          <Grid size={6}>
            <InfoRow label="待处理" value={String(summary.issueCount)} />
          </Grid>
        </Grid>
        <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
          <Chip size="small" label={`粉丝 ${compactNumber(summary.followerCount)}`} variant="outlined" />
          <Chip size="small" label={`阅读 ${compactNumber(summary.readCount)}`} variant="outlined" />
        </Stack>
      </Stack>
    </Box>
  );
}

function fallbackMatrixItems(data: WorkspaceData): MediaAccountMatrixItem[] {
  return data.mediaAccounts.map((account) => {
    const platform = data.mediaPlatforms.find((item) => item.id === account.platformId) ?? {
      id: account.platformId,
      name: platformName(data.mediaPlatforms, account.platformId),
      type: '',
      enabled: true,
      supportsArticle: false,
      supportsImage: false,
      supportsScheduling: false,
      credentialFields: [],
    };
    const dataFreshness = account.lastMetricsSyncedAt ? 'stale' : 'missing';
    return {
      account,
      platform,
      contentMetricCount: 0,
      dataFreshness,
      warnings: account.status === 'connected' ? [] : ['media account authorization is not connected'],
    };
  });
}

function PlatformOverviewTab({
  activePlatform,
  accounts,
  contentRows,
  platformConfigs,
  summaries,
  data,
  realMetricCount,
  onSelectPlatform,
}: {
  activePlatform: MatrixPlatformKey;
  accounts: MatrixAccountView[];
  contentRows: MatrixPublishBackflowView[];
  platformConfigs: MatrixPlatformConfig[];
  summaries: Record<MatrixPlatformKey, MatrixPlatformSummary>;
  data: WorkspaceData;
  realMetricCount: number;
  onSelectPlatform: (value: MatrixPlatformKey) => void;
}) {
  const totalSummary = matrixSummary(accounts, contentRows);
  const issueAccounts = accounts.filter((account) => account.status !== 'connected' || account.dataFreshness !== 'fresh' || account.warnings.length > 0);
  const recentRows = contentRows.slice(0, 8);
  const taskOnlyRows = contentRows.filter((row) => row.sourceLabel === '发布任务');
  const connectedCount = accounts.filter((account) => account.status === 'connected').length;
  const diagnostics = matrixOperationalSignals({ accounts, contentRows, data, realMetricCount });

  return (
    <Stack spacing={3}>
      <Grid container spacing={2}>
        <MetricCard label="矩阵账号" value={totalSummary.accountCount} helper="个人/工作区纳管账号" />
        <MetricCard label="已连接" value={totalSummary.connectedCount} helper="账号状态为已连接" />
        <MetricCard label="平台总粉丝" value={totalSummary.followerCount} helper={`账号快照汇总，约 ${compactNumber(totalSummary.followerCount)}`} />
        <MetricCard label="单篇数据" value={totalSummary.publishMetricCount} helper="已回流的单篇内容指标" />
        <MetricCard label="待处理" value={totalSummary.issueCount} helper="授权、数据过期或告警" tone={totalSummary.issueCount > 0 ? 'error' : 'primary'} />
      </Grid>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, md: 6, xl: 3 }}>
          <SummaryTile
            label="账号覆盖"
            value={`${connectedCount}/${accounts.length}`}
            helper="已连接账号 / 纳管账号"
            chips={[
              { label: matrixReadinessLabel(accounts, contentRows), color: connectedCount > 0 ? 'success' : 'warning' },
              { label: `${issueAccounts.length} 个待处理`, color: issueAccounts.length > 0 ? 'warning' : 'success' },
            ]}
          />
        </Grid>
        <Grid size={{ xs: 12, md: 6, xl: 3 }}>
          <SummaryTile
            label="任务回流"
            value={`${data.publishJobs.length} 个任务`}
            helper={`${taskOnlyRows.length} 个任务还没有单篇指标，${realMetricCount} 条指标已回流。`}
            chips={[
              { label: `阅读 ${compactNumber(totalSummary.readCount)}`, color: totalSummary.readCount > 0 ? 'success' : 'default' },
            ]}
          />
        </Grid>
        <Grid size={{ xs: 12, md: 6, xl: 3 }}>
          <SummaryTile
            label="内容数据"
            value={`${realMetricCount} 条`}
            helper="来自平台采集或手动指标，按发布任务、账号和内容归因。"
            chips={[
              { label: `有链接 ${contentRows.filter((row) => row.externalUrl).length}`, color: 'info' },
              { label: `有互动 ${contentRows.filter((row) => row.likeCount + row.commentCount > 0).length}`, color: 'info' },
            ]}
          />
        </Grid>
        <Grid size={{ xs: 12, md: 6, xl: 3 }}>
          <SummaryTile
            label="下一步"
            value={diagnostics[0]?.title ?? '保持同步'}
            helper={diagnostics[0]?.detail ?? '矩阵已有账号和内容指标，可以继续观察平台表现并用于报告。'}
          />
        </Grid>
      </Grid>

      <Section title="数据缺口诊断">
        <SignalPanel signals={diagnostics} emptyText="账号、发布任务和内容指标链路已形成闭环。继续保持定期同步即可。" />
      </Section>

      <Section title="平台状态">
        <Grid container spacing={1.5}>
          {platformConfigs.map((platform) => (
            <Grid key={platform.key} size={{ xs: 12, md: 6, xl: 3 }}>
              <PlatformStatusCard platform={platform} active={activePlatform === platform.key} summary={summaries[platform.key]} onSelect={() => onSelectPlatform(platform.key)} />
            </Grid>
          ))}
        </Grid>
      </Section>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, lg: 5 }}>
          <Section title="待处理账号">
            {issueAccounts.length === 0 ? (
              <EmptyText>暂无待处理账号</EmptyText>
            ) : (
              <Stack spacing={1.25}>
                {issueAccounts.slice(0, 8).map((account) => (
                  <Box key={account.id} sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.5 }}>
                    <Stack spacing={1}>
                      <Stack direction="row" spacing={0.75} alignItems="center" flexWrap="wrap" useFlexGap>
                        <Chip size="small" label={account.platformName} />
                        <Chip size="small" label={mediaAccountStatusLabel(account.status)} color={matrixStatusColor(account.status)} />
                        <Chip size="small" label={matrixStatusLabel(account.dataFreshness)} color={matrixStatusColor(account.dataFreshness)} variant="outlined" />
                      </Stack>
                      <Typography fontWeight={700} sx={wrappingTextSx}>
                        {account.name}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                        {account.warnings[0] || account.lastSyncMessage || '等待补齐账号快照'}
                      </Typography>
                    </Stack>
                  </Box>
                ))}
              </Stack>
            )}
          </Section>
        </Grid>

        <Grid size={{ xs: 12, lg: 7 }}>
          <Section title="最近发布回流">
            {recentRows.length === 0 ? (
              <EmptyText>暂无发布任务回流数据</EmptyText>
            ) : (
              <ProductTable minWidth={820}>
                <TableHead>
                  <TableRow>
                    <TableCell>内容</TableCell>
                    <TableCell>平台</TableCell>
                    <TableCell>账号</TableCell>
                    <TableCell>状态</TableCell>
                    <TableCell>阅读</TableCell>
                    <TableCell>互动</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {recentRows.map((item) => (
                    <TableRow key={item.id} hover>
                      <TableCell sx={{ minWidth: 220 }}>
                        <Typography fontWeight={700} sx={secondaryTextSx}>
                          {item.contentTitle}
                        </Typography>
                        <Typography variant="body2" color="text.secondary">
                          {item.capturedAt} / {item.sourceLabel}
                        </Typography>
                      </TableCell>
                      <TableCell sx={{ minWidth: 110 }}>{item.platformName}</TableCell>
                      <TableCell sx={{ minWidth: 140 }}>{item.accountName}</TableCell>
                      <TableCell>
                        <Chip size="small" label={matrixStatusLabel(item.status)} color={matrixStatusColor(item.status)} />
                      </TableCell>
                      <TableCell>{compactNumber(item.readCount)}</TableCell>
                      <TableCell>{(item.likeCount + item.commentCount).toLocaleString()}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </ProductTable>
            )}
          </Section>
        </Grid>
      </Grid>
    </Stack>
  );
}

export function MediaMatrixView({
  token,
  workspaceId,
  data,
  onChanged,
  onCreateMediaAccount,
  onLoginMediaAccount,
  onPreparePublish,
}: MediaMatrixViewProps) {
  const [activeTab, setActiveTab] = useState<MatrixPlatformKey>(matrixOverviewKey);
  const [selectedAccountId, setSelectedAccountId] = useState('');
  const [publishWorkloadAccountId, setPublishWorkloadAccountId] = useState('');
  const [groupFilter, setGroupFilter] = useState('all');
  const [statusFilter, setStatusFilter] = useState('all');
  const [rangeDays, setRangeDays] = useState<7 | 30 | 90>(30);
  const [metricPlatformId, setMetricPlatformId] = useState('');
  const [metricAccountId, setMetricAccountId] = useState('');
  const [metricContentId, setMetricContentId] = useState('');
  const [matrixState, setMatrixState] = useState<AsyncState<MediaAccountMatrixItem[]>>({ ...emptyState, items: [] });
  const [contentMetricState, setContentMetricState] = useState<AsyncState<ContentMetric[]>>({ ...emptyState, items: [] });
  const [accountMetricState, setAccountMetricState] = useState<AsyncState<MediaAccountMetricSnapshot[]>>({ ...emptyState, items: [] });
  const [contentPageInfo, setContentPageInfo] = useState<MetricHistoryPageInfo>({ limit: 100, hasMore: false });
  const [accountFreshness, setAccountFreshness] = useState<'fresh' | 'stale' | 'expired' | 'missing'>('missing');
  const [contentFreshness, setContentFreshness] = useState<'fresh' | 'stale' | 'expired' | 'missing'>('missing');
  const [loadingMoreMetrics, setLoadingMoreMetrics] = useState(false);
  const contentRequestGeneration = useRef(0);
  const accountRequestGeneration = useRef(0);
  const [syncingId, setSyncingId] = useState('');
  const [syncError, setSyncError] = useState<string | null>(null);

  const loadMatrix = useCallback(async () => {
    setMatrixState((current) => ({ ...current, loading: true, error: null }));
    try {
      const matrixItems = await fetchMediaAccountMatrix(token, workspaceId);
      setMatrixState({ items: matrixItems, loading: false, error: null });
      setSelectedAccountId((current) => current || matrixItems[0]?.account.id || data.mediaAccounts[0]?.id || '');
    } catch (err) {
      const message = errorMessage(err, '媒体矩阵加载失败');
      setMatrixState((current) => ({ ...current, loading: false, error: message }));
    }
  }, [data.mediaAccounts, token, workspaceId]);

  useEffect(() => {
    void loadMatrix();
  }, [loadMatrix]);

  const loadContentHistory = useCallback(async (cursor = '', append = false) => {
    const generation = ++contentRequestGeneration.current;
    if (append) setLoadingMoreMetrics(true);
    else setContentMetricState((current) => ({ ...current, loading: true, error: null }));
    try {
      const response = await fetchContentMetricPage(token, workspaceId, {
        platformId: metricPlatformId || undefined,
        mediaAccountId: metricAccountId || undefined,
        contentId: metricContentId || undefined,
        from: historyFromDate(rangeDays),
        limit: 100,
        cursor: cursor || undefined,
      });
      if (generation !== contentRequestGeneration.current) return;
      setContentMetricState((current) => ({ items: append ? [...current.items, ...response.items] : response.items, loading: false, error: null }));
      setContentPageInfo(response.pageInfo);
      setContentFreshness(response.latestFreshnessStatus);
    } catch (err) {
      if (generation !== contentRequestGeneration.current) return;
      setContentMetricState((current) => ({ ...current, loading: false, error: errorMessage(err, '内容指标加载失败') }));
    } finally {
      if (generation === contentRequestGeneration.current) setLoadingMoreMetrics(false);
    }
  }, [metricAccountId, metricContentId, metricPlatformId, rangeDays, token, workspaceId]);

  useEffect(() => {
    void loadContentHistory();
  }, [loadContentHistory]);

  const loadAccountHistory = useCallback(async () => {
    const generation = ++accountRequestGeneration.current;
    if (!selectedAccountId) {
      setAccountMetricState({ ...emptyState, items: [] });
      setAccountFreshness('missing');
      return;
    }
    setAccountMetricState((current) => ({ ...current, loading: true, error: null }));
    try {
      const response = await fetchMediaAccountMetricSnapshotPage(token, workspaceId, selectedAccountId, {
        from: historyFromDate(rangeDays),
        limit: 90,
      });
      if (generation !== accountRequestGeneration.current) return;
      setAccountMetricState({ items: response.items, loading: false, error: null });
      setAccountFreshness(response.latestFreshnessStatus);
    } catch (err) {
      if (generation !== accountRequestGeneration.current) return;
      setAccountMetricState((current) => ({ ...current, loading: false, error: errorMessage(err, '账号趋势加载失败') }));
    }
  }, [rangeDays, selectedAccountId, token, workspaceId]);

  useEffect(() => {
    void loadAccountHistory();
  }, [loadAccountHistory]);

  const matrixItems = useMemo(
    () => (matrixState.items.length > 0 ? matrixState.items : fallbackMatrixItems(data)),
    [data, matrixState.items],
  );
  const platformConfigs = useMemo(() => buildMatrixPlatformConfigs(data, matrixItems), [data, matrixItems]);
  const baseAccounts = matrixAccountViews(matrixItems, data, platformConfigs);
  const metricBackflowRows = matrixPublishBackflowViews(contentMetricState.items, baseAccounts, data, platformConfigs);
  const allContentRows = [
    ...metricBackflowRows,
    ...publishJobsWithoutMetrics(data, baseAccounts, contentMetricState.items, platformConfigs),
  ];
  const accounts = withAccountReadTotals(baseAccounts, allContentRows);
  const realMetricCount = metricBackflowRows.length;
  const summaries = platformConfigs.reduce(
    (current, platform) => ({
      ...current,
      [platform.key]: matrixSummary(
        accounts.filter((account) => account.platformKey === platform.key),
        allContentRows.filter((item) => item.platformKey === platform.key),
      ),
    }),
    {} as Record<MatrixPlatformKey, MatrixPlatformSummary>,
  );

  useEffect(() => {
    if (activeTab !== matrixOverviewKey && !platformConfigByKey(platformConfigs, activeTab)) {
      setActiveTab(matrixOverviewKey);
    }
  }, [activeTab, platformConfigs]);

  const activePlatformKey = activeTab === matrixOverviewKey ? platformConfigs[0]?.key ?? '' : activeTab;
  const activePlatform = platformConfigByKey(platformConfigs, activePlatformKey) ?? {
    key: '',
    type: '',
    label: '媒体平台',
    iconLabel: '媒',
    description: '维护媒体账号资产、发布任务和指标回流。',
  };
  const platformAccounts = accounts.filter((account) => account.platformKey === activePlatform.key);
  const platformContentRows = allContentRows.filter((item) => item.platformKey === activePlatform.key);
  const platformRealMetricCount = platformContentRows.filter((item) => item.sourceLabel !== '发布任务').length;
  const platformTaskOnlyCount = platformContentRows.filter((item) => item.sourceLabel === '发布任务').length;
  const platformDiagnostics = matrixPlatformSignals({
    platform: activePlatform,
    accounts: platformAccounts,
    contentRows: platformContentRows,
    realMetricCount: platformRealMetricCount,
  });
  const activeSummary = matrixSummary(platformAccounts, platformContentRows);
  const accountGroups = Array.from(new Set(accounts.map((account) => account.group).filter(Boolean)));
  const filteredAccounts = platformAccounts.filter((account) => {
    const groupOK = groupFilter === 'all' || account.group === groupFilter;
    const statusOK = statusFilter === 'all' || account.status === statusFilter;
    return groupOK && statusOK;
  });
  const selectableAccounts = activeTab === matrixOverviewKey ? accounts : platformAccounts;
  const selectedAccount = selectableAccounts.find((account) => account.id === selectedAccountId) ?? selectableAccounts[0];

  useEffect(() => {
    if (activeTab === matrixOverviewKey) return;
    if (platformAccounts.some((account) => account.id === selectedAccountId)) return;
    const nextAccountId = platformAccounts[0]?.id ?? '';
    if (selectedAccountId !== nextAccountId) setSelectedAccountId(nextAccountId);
  }, [activeTab, platformAccounts, selectedAccountId]);

  const contentSyncTarget = selectContentSyncTarget({
    jobs: data.publishJobs,
    metrics: contentMetricState.items,
    accounts: data.mediaAccounts,
    platformId: metricPlatformId || undefined,
    accountId: metricAccountId || undefined,
    contentId: metricContentId || undefined,
  });

  const runSync = async (
    accountId: string,
    syncType: 'metrics' | 'content_metrics' | 'full' = 'full',
    requestPayload: Record<string, unknown> = {},
  ) => {
    setSyncingId(accountId);
    setSyncError(null);
    try {
      await requestMediaAccountSync(token, workspaceId, accountId, {
        syncType,
        idempotencyKey: `${syncType}:${accountId}:${String(requestPayload.publishJobId ?? '')}:${Date.now()}`,
        requestPayload: { requestedFrom: 'media_matrix_page', ...requestPayload },
      });
      await Promise.all([loadMatrix(), loadContentHistory(), loadAccountHistory()]);
      onChanged();
    } catch (err) {
      setSyncError(errorMessage(err, '同步任务创建失败'));
    } finally {
      setSyncingId('');
    }
  };

  const selectTab = (value: MatrixPlatformKey) => {
    setActiveTab(value);
    if (value !== matrixOverviewKey) {
      setMetricPlatformId(value);
      setMetricAccountId('');
      setMetricContentId('');
      const first = accounts.find((account) => account.platformKey === value);
      setSelectedAccountId(first?.id ?? '');
    } else {
      setMetricPlatformId('');
    }
  };

  const renderHistoryPanels = () => (
    <>
      <Section title="历史指标筛选">
        <MatrixMetricFilters
          rangeDays={rangeDays}
          platformId={metricPlatformId}
          accountId={metricAccountId}
          contentId={metricContentId}
          platforms={platformConfigs.map((platform) => ({ id: platform.key, label: platform.label }))}
          accounts={accounts.filter((account) => !metricPlatformId || account.platformId === metricPlatformId).map((account) => ({ id: account.id, label: account.name }))}
          contents={data.contents.map((content) => ({ id: content.id, label: content.title || content.id }))}
          onRangeChange={setRangeDays}
          onPlatformChange={(value) => {
            setMetricPlatformId(value);
            setMetricAccountId('');
            if (value) setActiveTab(value);
            else setActiveTab(matrixOverviewKey);
          }}
          onAccountChange={(value) => {
            setMetricAccountId(value);
            if (value) setSelectedAccountId(value);
          }}
          onContentChange={setMetricContentId}
        />
      </Section>
      <Section title={selectedAccount ? `${selectedAccount.name}账号趋势` : '账号趋势'}>
        <AccountTrendPanel
          accountName={selectedAccount?.name ?? ''}
          items={accountMetricState.items}
          loading={accountMetricState.loading}
          error={accountMetricState.error}
          freshnessStatus={accountFreshness}
          onSync={() => selectedAccount && void runSync(selectedAccount.id, 'full')}
          syncing={Boolean(selectedAccount && syncingId === selectedAccount.id)}
        />
      </Section>
      <Section title="内容指标历史">
        <ContentMetricsPanel
          items={contentMetricState.items}
          pageInfo={contentPageInfo}
          loading={contentMetricState.loading}
          loadingMore={loadingMoreMetrics}
          error={contentMetricState.error}
          freshnessStatus={contentFreshness}
          accountName={(id) => accountName(data.mediaAccounts, id)}
          platformName={(id) => platformName(data.mediaPlatforms, id)}
          contentName={(id) => contentName(data.contents, id)}
          onLoadMore={() => void loadContentHistory(contentPageInfo.nextCursor, true)}
          onSync={() => contentSyncTarget && void runSync(contentSyncTarget.mediaAccountId, 'content_metrics', {
            publishJobId: contentSyncTarget.publishJobId,
            contentId: contentSyncTarget.contentId,
            externalContentId: contentSyncTarget.externalContentId,
            externalUrl: contentSyncTarget.externalUrl,
          })}
          canSync={Boolean(contentSyncTarget)}
        />
      </Section>
    </>
  );

  const renderPlatformTab = () => (
    <Stack spacing={3}>
      <Section title="账号组织与批量动作">
        <AccountAssetsPanel
          token={token}
          workspaceId={workspaceId}
          currentUserId={data.user.id}
          accounts={data.mediaAccounts.filter((account) => account.platformId === activePlatform.key)}
          onAccountsChange={() => onChanged()}
        />
      </Section>
      <Grid container spacing={2}>
        <MetricCard label={`${activePlatform.label}账号`} value={activeSummary.accountCount} helper="平台账号资产" />
        <MetricCard label="已连接" value={activeSummary.connectedCount} helper="账号授权状态正常" />
        <MetricCard label="平台粉丝" value={activeSummary.followerCount} helper={`账号快照汇总，约 ${compactNumber(activeSummary.followerCount)}`} />
        <MetricCard label="单篇数据" value={activeSummary.publishMetricCount} helper="已回流的单篇内容指标" />
        <MetricCard label="待处理" value={activeSummary.issueCount} helper="授权、同步或快照问题" tone={activeSummary.issueCount > 0 ? 'error' : 'primary'} />
      </Grid>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, md: 4 }}>
          <SummaryTile
            label="账号状态摘要"
            value={matrixReadinessLabel(platformAccounts, platformContentRows)}
            helper={`${activeSummary.connectedCount} 个已连接，${activeSummary.authIssueCount} 个待授权，${activeSummary.staleCount} 个快照待刷新。`}
            chips={[
              { label: `粉丝 ${compactNumber(activeSummary.followerCount)}`, color: activeSummary.followerCount > 0 ? 'success' : 'default' },
              { label: `账号 ${activeSummary.accountCount}`, color: activeSummary.accountCount > 0 ? 'info' : 'warning' },
            ]}
          />
        </Grid>
        <Grid size={{ xs: 12, md: 4 }}>
          <SummaryTile
            label="内容回流摘要"
            value={`${platformRealMetricCount} 条指标`}
            helper={`${platformTaskOnlyCount} 条发布任务还没有指标，当前阅读汇总 ${compactNumber(activeSummary.readCount)}。`}
            chips={[
              { label: `互动 ${compactNumber(platformContentRows.reduce((sum, row) => sum + row.likeCount + row.commentCount, 0))}`, color: 'info' },
            ]}
          />
        </Grid>
        <Grid size={{ xs: 12, md: 4 }}>
          <SummaryTile
            label="同步建议"
            value={platformDiagnostics[0]?.title ?? '链路正常'}
            helper={platformDiagnostics[0]?.detail ?? '该平台已有账号与内容指标，可继续用于矩阵分析和报告。'}
          />
        </Grid>
      </Grid>

      <Section title={`${activePlatform.label}数据缺口`}>
        <SignalPanel signals={platformDiagnostics} emptyText="该平台账号、任务和单篇数据已就绪，可以继续观察内容表现。" />
      </Section>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, xl: activePlatform.type === 'xiaohongshu' ? 12 : 8 }}>
          <Section
            title={`${activePlatform.label}账号资产`}
            action={
              <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
                <FormControl size="small" sx={{ minWidth: 132 }}>
                  <InputLabel>分组</InputLabel>
                  <Select label="分组" value={groupFilter} onChange={(event) => setGroupFilter(String(event.target.value))}>
                    <MenuItem value="all">全部</MenuItem>
                    {accountGroups.map((group) => (
                      <MenuItem key={group} value={group}>
                        {group}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
                <FormControl size="small" sx={{ minWidth: 132 }}>
                  <InputLabel>状态</InputLabel>
                  <Select label="状态" value={statusFilter} onChange={(event) => setStatusFilter(String(event.target.value))}>
                    <MenuItem value="all">全部</MenuItem>
                    <MenuItem value="connected">已连接</MenuItem>
                    <MenuItem value="pending_login">待登录</MenuItem>
                    <MenuItem value="qr_waiting">等待扫码</MenuItem>
                    <MenuItem value="expired">已过期</MenuItem>
                  </Select>
                </FormControl>
              </Stack>
            }
          >
            {matrixState.loading ? (
              <LoadingRow label="正在加载媒体矩阵账号" />
            ) : filteredAccounts.length === 0 ? (
              <EmptyText>当前平台暂无账号资产</EmptyText>
            ) : (
              <ProductTable minWidth={1020}>
                <TableHead>
                  <TableRow>
                    <TableCell>账号</TableCell>
                    <TableCell>平台 / 分组</TableCell>
                    <TableCell>粉丝 / 内容</TableCell>
                    <TableCell>阅读 / 单篇数据</TableCell>
                    <TableCell>状态</TableCell>
                    <TableCell>最近同步</TableCell>
                    <TableCell align="right">操作</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {filteredAccounts.map((account) => (
                    <TableRow
                      key={account.id}
                      hover
                      selected={account.id === selectedAccountId}
                      onClick={() => {
                        setSelectedAccountId(account.id);
                        setMetricAccountId(account.id);
                      }}
                      sx={{ cursor: 'pointer' }}
                    >
                    <TableCell sx={{ minWidth: 190 }}>
                      <Stack direction="row" spacing={1} alignItems="flex-start">
                        <Box
                          sx={{
                            width: 32,
                            height: 32,
                            borderRadius: 1,
                            display: 'flex',
                            alignItems: 'center',
                            justifyContent: 'center',
                            bgcolor: 'primary.main',
                            color: 'primary.contrastText',
                            fontWeight: 800,
                            flexShrink: 0,
                          }}
                        >
                          {platformConfigByKey(platformConfigs, account.platformKey)?.iconLabel ?? Array.from(account.platformName)[0] ?? '媒'}
                        </Box>
                        <Box sx={{ minWidth: 0 }}>
                          <Typography fontWeight={800} sx={wrappingTextSx}>
                            {account.name}
                          </Typography>
                          <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                            {account.externalId || account.id}
                          </Typography>
                        </Box>
                      </Stack>
                    </TableCell>
                    <TableCell sx={{ minWidth: 150 }}>
                      <Typography variant="body2" fontWeight={700} sx={wrappingTextSx}>
                        {account.platformName}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                        {account.group}
                      </Typography>
                    </TableCell>
                    <TableCell sx={{ minWidth: 120 }}>
                      <Typography fontWeight={800}>{compactNumber(account.followerCount)}</Typography>
                      <Typography variant="body2" color="text.secondary">
                        {account.contentCount} 篇内容
                      </Typography>
                    </TableCell>
                    <TableCell sx={{ minWidth: 130 }}>
                      <Typography fontWeight={800}>{compactNumber(account.readCount)}</Typography>
                      <Typography variant="body2" color="text.secondary">
                        {account.metricCount} 条单篇数据
                      </Typography>
                    </TableCell>
                    <TableCell sx={{ minWidth: 128 }}>
                      <Stack spacing={0.75} alignItems="flex-start">
                        <Chip size="small" label={mediaAccountStatusLabel(account.status)} color={matrixStatusColor(account.status)} />
                        <Chip size="small" label={matrixStatusLabel(account.dataFreshness)} color={matrixStatusColor(account.dataFreshness)} variant="outlined" />
                      </Stack>
                    </TableCell>
                    <TableCell sx={{ minWidth: 160 }}>
                      <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                        指标：{account.lastMetricsSyncedAt}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                        主页：{account.lastProfileSyncedAt}
                      </Typography>
                    </TableCell>
                    <TableCell align="right" sx={{ minWidth: 190 }}>
                      <Stack direction="row" spacing={0.75} justifyContent="flex-end" flexWrap="wrap" useFlexGap>
                        {activePlatform.type !== 'xiaohongshu' && (
                          <Button size="small" startIcon={<VisibilityOutlinedIcon />} onClick={() => setSelectedAccountId(account.id)}>
                            详情
                          </Button>
                        )}
                        {account.status !== 'connected' && (
                          <Button
                            size="small"
                            startIcon={<LoginOutlinedIcon />}
                            onClick={(event) => {
                              event.stopPropagation();
                              onLoginMediaAccount(account.id);
                            }}
                          >
                            授权
                          </Button>
                        )}
                        <Button size="small" startIcon={<AutorenewIcon />} onClick={() => void runSync(account.id)} disabled={syncingId === account.id}>
                          同步
                        </Button>
                      </Stack>
                    </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </ProductTable>
            )}
          </Section>
        </Grid>

        {activePlatform.type !== 'xiaohongshu' && (
          <Grid size={{ xs: 12, xl: 4 }}>
            <Section title="账号详情">
              {selectedAccount ? (
                <Stack spacing={2}>
                  <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                    <Chip label={selectedAccount.platformName} color="primary" />
                    <Chip label={selectedAccount.group} color="primary" variant="outlined" />
                    <Chip label={matrixStatusLabel(selectedAccount.healthStatus)} color={matrixStatusColor(selectedAccount.healthStatus)} />
                    <Chip label={connectMethodLabel(data.mediaPlatforms.find((platform) => platform.id === selectedAccount.platformId), selectedAccount.connectMethodId, selectedAccount.loginMethod)} variant="outlined" />
                  </Stack>
                  <Stack spacing={1}>
                    <InfoRow label="账号" value={`${selectedAccount.name} / ${selectedAccount.externalId || selectedAccount.id}`} />
                    <InfoRow label="粉丝" value={compactNumber(selectedAccount.followerCount)} />
                    <InfoRow label="发布阅读" value={compactNumber(selectedAccount.readCount)} />
                    <InfoRow label="互动率" value={percentValue(selectedAccount.engagementRate)} />
                    <InfoRow label="最近主页同步" value={selectedAccount.lastProfileSyncedAt} />
                    <InfoRow label="最近指标同步" value={selectedAccount.lastMetricsSyncedAt} />
                    <InfoRow label="同步状态" value={selectedAccount.lastSyncStatus ? matrixStatusLabel(selectedAccount.lastSyncStatus) : '-'} />
                  </Stack>
                  {selectedAccount.warnings.length > 0 && (
                    <Alert severity="warning">
                      {selectedAccount.warnings.join('；')}
                    </Alert>
                  )}
                  <Button startIcon={<AutorenewIcon />} variant="contained" onClick={() => void runSync(selectedAccount.id)} disabled={syncingId === selectedAccount.id}>
                    创建数据同步任务
                  </Button>
                </Stack>
              ) : (
                <EmptyText>请选择一个媒体号账号</EmptyText>
              )}
            </Section>
          </Grid>
        )}
      </Grid>

    </Stack>
  );

  return (
    <Stack spacing={3}>
      {(matrixState.error || contentMetricState.error || syncError) && (
        <Alert severity="warning">
          {matrixState.error || contentMetricState.error || syncError}
        </Alert>
      )}

      <Stack direction={{ xs: 'column', lg: 'row' }} spacing={2} alignItems={{ xs: 'stretch', lg: 'center' }} justifyContent="space-between">
        <Stack spacing={0.75} sx={{ minWidth: 0 }}>
          <Typography variant="h5" fontWeight={800} sx={wrappingTextSx}>
            媒体矩阵
          </Typography>
          <Typography color="text.secondary" sx={wrappingTextSx}>
            最小闭环聚焦账号资源和账号状态、发布任务回流、平台粉丝数量和阅读量。
          </Typography>
        </Stack>
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} flexWrap="wrap" useFlexGap>
          <Button startIcon={<AddIcon />} variant="contained" onClick={onCreateMediaAccount}>
            新增账号
          </Button>
          <Button
            startIcon={<LoginOutlinedIcon />}
            variant="outlined"
            onClick={() => selectedAccount && onLoginMediaAccount(selectedAccount.id)}
            disabled={!selectedAccount || selectedAccount.status === 'connected'}
          >
            账号授权
          </Button>
          <Button startIcon={<AutorenewIcon />} variant="outlined" onClick={() => selectedAccount && void runSync(selectedAccount.id)} disabled={!selectedAccount || syncingId === selectedAccount.id}>
            刷新数据
          </Button>
        </Stack>
      </Stack>

      <Box sx={{ borderBottom: 1, borderColor: 'divider' }}>
        <Tabs
          value={activeTab}
          onChange={(_, value: MatrixPlatformKey) => selectTab(value)}
          variant="scrollable"
          scrollButtons="auto"
          allowScrollButtonsMobile
        >
          <Tab value={matrixOverviewKey} label="总览" />
          {platformConfigs.map((platform) => (
            <Tab key={platform.key} value={platform.key} label={platform.label} />
          ))}
        </Tabs>
      </Box>

      {activeTab === matrixOverviewKey ? (
        <PlatformOverviewTab
          activePlatform={activeTab}
          accounts={accounts}
          contentRows={allContentRows}
          platformConfigs={platformConfigs}
          summaries={summaries}
          data={data}
          realMetricCount={realMetricCount}
          onSelectPlatform={selectTab}
        />
      ) : (
        renderPlatformTab()
      )}
      <Section title="矩阵分析与报表">
        <MatrixAnalyticsPanel
          token={token}
          workspaceId={workspaceId}
          currentUserId={data.user.id}
          accounts={data.mediaAccounts}
          platforms={data.mediaPlatforms}
        />
      </Section>
      <Section title="商业表现与 ROI">
        <MatrixCommercialPanel token={token} workspaceId={workspaceId} currentUserId={data.user.id} accounts={data.mediaAccounts} />
      </Section>
      <Section title="热点、竞品与行业机会">
        <MatrixIntelligencePanel
          token={token}
          workspaceId={workspaceId}
          currentUserId={data.user.id}
          platforms={data.mediaPlatforms}
        />
      </Section>
      <Section title="账号健康告警">
        <MatrixAlertsPanel
          token={token}
          workspaceId={workspaceId}
          currentUserId={data.user.id}
          accounts={data.mediaAccounts}
          onOpenPublishRecovery={(accountId) => {
            setPublishWorkloadAccountId(accountId);
            requestAnimationFrame(() => document.getElementById('matrix-publish-workload')?.scrollIntoView({ behavior: 'smooth', block: 'start' }));
          }}
        />
      </Section>
      <Section title="互动收件箱">
        <EngagementInboxPanel
          token={token}
          workspaceId={workspaceId}
          currentUserId={data.user.id}
          accounts={data.mediaAccounts}
          platforms={data.mediaPlatforms}
        />
      </Section>
      <Section title="线索与跟进">
        <LeadsPanel token={token} workspaceId={workspaceId} currentUserId={data.user.id} />
      </Section>
      <Box id="matrix-publish-workload" sx={{ scrollMarginTop: 88 }}>
        <Section title="账号发布工作负载">
          <PublishWorkloadPanel
            token={token}
            workspaceId={workspaceId}
            accounts={data.mediaAccounts}
            initialAccountId={publishWorkloadAccountId || selectedAccount?.id}
            onChanged={onChanged}
            onPreparePublish={onPreparePublish}
          />
        </Section>
      </Box>
      {renderHistoryPanels()}
    </Stack>
  );
}
