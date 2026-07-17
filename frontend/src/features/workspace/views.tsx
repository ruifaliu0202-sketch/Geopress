import { type ReactElement, type ReactNode, useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Checkbox,
  Chip,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  FormControl,
  Grid,
  IconButton,
  InputLabel,
  ListItemText,
  MenuItem,
  Paper,
  Select,
  Stack,
  Tab,
  Tabs,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import AddIcon from '@mui/icons-material/Add';
import AccountCircleOutlinedIcon from '@mui/icons-material/AccountCircleOutlined';
import AssignmentTurnedInOutlinedIcon from '@mui/icons-material/AssignmentTurnedInOutlined';
import AutoAwesomeOutlinedIcon from '@mui/icons-material/AutoAwesomeOutlined';
import CalendarMonthOutlinedIcon from '@mui/icons-material/CalendarMonthOutlined';
import ChevronLeftIcon from '@mui/icons-material/ChevronLeft';
import ChevronRightIcon from '@mui/icons-material/ChevronRight';
import CloudSyncOutlinedIcon from '@mui/icons-material/CloudSyncOutlined';
import LoginOutlinedIcon from '@mui/icons-material/LoginOutlined';
import EditNoteOutlinedIcon from '@mui/icons-material/EditNoteOutlined';
import FactCheckOutlinedIcon from '@mui/icons-material/FactCheckOutlined';
import Inventory2OutlinedIcon from '@mui/icons-material/Inventory2Outlined';
import LibraryBooksOutlinedIcon from '@mui/icons-material/LibraryBooksOutlined';
import LightbulbOutlinedIcon from '@mui/icons-material/LightbulbOutlined';
import PsychologyAltOutlinedIcon from '@mui/icons-material/PsychologyAltOutlined';
import PublishedWithChangesOutlinedIcon from '@mui/icons-material/PublishedWithChangesOutlined';
import RocketLaunchOutlinedIcon from '@mui/icons-material/RocketLaunchOutlined';
import ScheduleOutlinedIcon from '@mui/icons-material/ScheduleOutlined';
import SyncOutlinedIcon from '@mui/icons-material/SyncOutlined';
import TuneOutlinedIcon from '@mui/icons-material/TuneOutlined';
import ViewKanbanOutlinedIcon from '@mui/icons-material/ViewKanbanOutlined';
import DeleteOutlineIcon from '@mui/icons-material/DeleteOutline';
import DriveFileMoveOutlinedIcon from '@mui/icons-material/DriveFileMoveOutlined';
import type { DialogKey, ViewKey } from '../../appTypes';
import {
  completeOnboarding,
  deleteMediaAccount,
  enhanceKnowledgeAsset,
  fetchKnowledgeAssetChunks,
  fetchKnowledgeAssetTasks,
  fetchSubscriptionPlans,
  login,
  registerUser,
  retryKnowledgeAssetProcessing,
  trashKnowledgeAsset,
  trashKnowledgeBase,
  updateKnowledgeAssetBases,
} from '../../api';
import { InfoRow, Section, VIPFeatureButton } from '../../components/common';
import { selectedSurfaceSx } from '../../components/surfaceStyles';
import {
  ContentTable,
  JobsTable,
  KnowledgeAssetsTable,
  MediaAccountsTable,
  MediaPlatformTable,
  SchedulesTable,
} from '../../components/dataTables';
import {
  BrandComplianceView,
  CampaignsView,
  CreatorsView,
  SkillPackagesView,
} from './productPages';
import { MediaMatrixView } from './mediaMatrix';
import { ContentDetailDrawer } from './ContentDetailDrawer';
import type {
  Content,
  KnowledgeAsset,
  KnowledgeBase,
  KnowledgeChunk,
  KnowledgeProcessingTask,
  SubscriptionPlan,
  User,
  Workspace,
  WorkspaceData,
} from '../../types';
import {
  formatDate,
  formatMoney,
  formatSubscription,
  knowledgeBaseName,
  knowledgeBaseNames,
  mediaAccountStatusColor,
  mediaAccountStatusLabel,
} from '../../utils/formatters';

const onboardingIndustries = ['本地生活', 'B2B SaaS', '教育培训', '美业医美', '电商零售', '企业服务', '个人创作者', '其他'];
const onboardingTones = ['专业', '清晰', '克制', '亲和', '犀利', '种草感', '可信', '实用'];
const knowledgePackageWidth = 280;
const knowledgePackageGap = 12;
type StatusChipColor = 'default' | 'info' | 'warning' | 'success' | 'error';
type StatusChipOption = { label: string; color: StatusChipColor };
type KnowledgeAssetDetailTarget = 'detail' | 'tips' | 'chunks';

const knowledgeAssetStatusMap: Record<string, StatusChipOption> = {
  pending: { label: '待处理', color: 'warning' },
  processing: { label: '处理中', color: 'info' },
  ready: { label: '可用', color: 'success' },
  failed: { label: '失败', color: 'error' },
  archived: { label: '已归档', color: 'default' },
};

const aiEnhancementStatusMap: Record<string, StatusChipOption> = {
  disabled: { label: '未启用', color: 'default' },
  pending: { label: '待增强', color: 'warning' },
  processing: { label: '增强中', color: 'info' },
  succeeded: { label: '增强成功', color: 'success' },
  failed: { label: '增强失败', color: 'error' },
  skipped: { label: '已跳过', color: 'default' },
};

const knowledgeTaskTypeMap: Record<string, string> = {
  extract: '内容提取',
  extract_retry: '重新提取',
  ai_enhance: 'AI 增强',
  embedding_rebuild: '向量化',
};

const knowledgeTaskStatusMap: Record<string, StatusChipOption> = {
  pending: { label: '待处理', color: 'warning' },
  queued: { label: '排队中', color: 'warning' },
  running: { label: '处理中', color: 'info' },
  succeeded: { label: '成功', color: 'success' },
  failed: { label: '失败', color: 'error' },
  canceled: { label: '已取消', color: 'default' },
};

const embeddingStatusMap: Record<string, StatusChipOption> = {
  disabled: { label: '基础片段', color: 'default' },
  pending: { label: '待向量化', color: 'warning' },
  processing: { label: '向量化中', color: 'info' },
  ready: { label: '向量可用', color: 'success' },
  failed: { label: '向量失败', color: 'error' },
  skipped: { label: '已跳过', color: 'default' },
};

function statusChipOption(status: string | undefined, map: Record<string, StatusChipOption>, fallback = '未知') {
  const key = status?.trim() ?? '';
  return map[key] ?? { label: key || fallback, color: 'default' as const };
}

function taskTypeLabel(taskType: string | undefined) {
  const key = taskType?.trim() ?? '';
  return knowledgeTaskTypeMap[key] ?? (key || '处理任务');
}

function StatusChip({ option }: { option: StatusChipOption }) {
  return <Chip size="small" label={option.label} color={option.color} variant={option.color === 'default' ? 'outlined' : 'filled'} />;
}

function DetailInfoRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Stack
      direction={{ xs: 'column', sm: 'row' }}
      justifyContent="space-between"
      alignItems={{ xs: 'flex-start', sm: 'center' }}
      spacing={{ xs: 0.5, sm: 2 }}
      sx={{ py: 1.25, minWidth: 0 }}
    >
      <Typography color="text.secondary" sx={{ flexShrink: 0 }}>
        {label}
      </Typography>
      <Box sx={{ textAlign: { xs: 'left', sm: 'right' }, overflowWrap: 'anywhere', minWidth: 0 }}>{children}</Box>
    </Stack>
  );
}

type OperationalTone = 'default' | 'info' | 'warning' | 'success' | 'error';
type KnowledgeAssetFilter = 'all' | 'ready' | 'processing' | 'failed' | 'unassigned' | 'enhanceable' | 'aiFailed';
type ContentFilter = 'all' | Content['status'] | 'manual' | 'ai';
type ScheduleFilter = 'all' | 'enabled' | 'paused';
type JobFilter = 'all' | 'active' | 'manual_pending' | 'failed' | 'succeeded';
type CreateTab = 'ideas' | 'templates' | 'drafts' | 'agent';
type IdeaLaneKey = 'unassigned' | 'toWrite' | 'writing' | 'ready';
type PublishCenterMode = 'list' | 'calendar';
type PublishStatusFilter = 'all' | 'queue' | 'drafts' | 'manual' | 'failed' | 'sent';
type PublishContentTypeFilter = 'all' | 'manual' | 'ai';
type PublishDateFilter = 'all' | 'week' | 'future' | 'unscheduled';
type PublishItemKind = 'schedule' | 'job' | 'draft';
type PublishStatusGroup = Exclude<PublishStatusFilter, 'all'>;

type PublishCenterItem = {
  id: string;
  kind: PublishItemKind;
  statusGroup: PublishStatusGroup;
  title: string;
  contentId: string;
  contentTitle: string;
  contentType: PublishContentTypeFilter;
  accountId: string;
  accountName: string;
  platformId: string;
  platformName: string;
  statusLabel: string;
  statusTone: OperationalTone;
  scheduledAt?: string;
  message: string;
  diagnostic: string;
  externalUrl?: string;
};

type SummaryCardItem = {
  label: string;
  value: string | number;
  helper: string;
  tone?: OperationalTone;
  selected?: boolean;
  onClick?: () => void;
};

type CreateTemplateDefinition = {
  id: string;
  platform: string;
  format: string;
  scenario: string;
  inputs: string[];
  output: string;
  tone: OperationalTone;
};

const operationalToneColor: Record<OperationalTone, string> = {
  default: 'text.primary',
  info: 'info.main',
  warning: 'warning.main',
  success: 'success.main',
  error: 'error.main',
};

const contentStatusOptions: Record<Content['status'], StatusChipOption> = {
  draft: { label: '草稿', color: 'default' },
  review: { label: '待审核', color: 'warning' },
  approved: { label: '已通过', color: 'success' },
  scheduled: { label: '已排程', color: 'info' },
  published: { label: '已发布', color: 'success' },
  failed: { label: '失败', color: 'error' },
  archived: { label: '已归档', color: 'default' },
};

const publishJobStatusOptions: Record<string, StatusChipOption> = {
  queued: { label: '排队中', color: 'default' },
  running: { label: '发布中', color: 'info' },
  manual_pending: { label: '待人工发布', color: 'warning' },
  retrying: { label: '重试中', color: 'warning' },
  succeeded: { label: '成功', color: 'success' },
  failed: { label: '失败', color: 'error' },
};

const createTemplateDefinitions: CreateTemplateDefinition[] = [
  {
    id: 'xhs-product-note',
    platform: '小红书',
    format: '图文种草',
    scenario: '新品卖点拆解',
    inputs: ['产品事实', '目标人群', '使用场景'],
    output: '标题、正文结构、标签和发布检查项',
    tone: 'info',
  },
  {
    id: 'toutiao-explainer',
    platform: '头条号',
    format: '长文解析',
    scenario: '行业观点或案例复盘',
    inputs: ['核心观点', '证据材料', '反常识结论'],
    output: '导语、分段论证、结尾行动建议',
    tone: 'success',
  },
  {
    id: 'sohu-brand-update',
    platform: '搜狐号',
    format: '品牌动态',
    scenario: '企业新闻和活动预告',
    inputs: ['事件时间', '关键人物', '业务价值'],
    output: '新闻式标题、摘要、正文和合规提醒',
    tone: 'warning',
  },
  {
    id: 'campaign-agent',
    platform: '多平台',
    format: '活动内容包',
    scenario: '增长项目启动',
    inputs: ['活动目标', '账号范围', '发布周期'],
    output: '选题计划、内容任务、发布时间建议',
    tone: 'default',
  },
];

const generatedContentStatusLegendOptions: StatusChipOption[] = [
  contentStatusOptions.draft,
  contentStatusOptions.review,
  contentStatusOptions.approved,
  contentStatusOptions.scheduled,
  contentStatusOptions.published,
  contentStatusOptions.failed,
];

const allContentStatusLegendOptions: StatusChipOption[] = [...generatedContentStatusLegendOptions, contentStatusOptions.archived];

const knowledgeAssetFilterLabels: Record<KnowledgeAssetFilter, string> = {
  all: '全部资产',
  ready: '可用资产',
  processing: '处理中',
  failed: '失败诊断',
  unassigned: '未归类',
  enhanceable: '可 AI 增强',
  aiFailed: '增强失败',
};

const contentFilterLabels: Record<ContentFilter, string> = {
  all: '全部内容',
  draft: '草稿',
  review: '待审核',
  approved: '已通过',
  scheduled: '已排程',
  published: '已发布',
  failed: '失败',
  archived: '已归档',
  manual: '手动创建',
  ai: 'AI 创作',
};

const scheduleFilterLabels: Record<ScheduleFilter, string> = {
  all: '全部计划',
  enabled: '启用中',
  paused: '已暂停',
};

const jobFilterLabels: Record<JobFilter, string> = {
  all: '全部任务',
  active: '进行中',
  manual_pending: '待人工发布',
  failed: '失败',
  succeeded: '成功',
};

const publishStatusFilterLabels: Record<PublishStatusFilter, string> = {
  all: '全部',
  queue: '队列',
  drafts: '草稿',
  manual: '人工',
  failed: '失败',
  sent: '已发送',
};

const publishContentTypeFilterLabels: Record<PublishContentTypeFilter, string> = {
  all: '全部类型',
  manual: '手动内容',
  ai: 'AI 内容',
};

const publishDateFilterLabels: Record<PublishDateFilter, string> = {
  all: '全部时间',
  week: '本周',
  future: '未来',
  unscheduled: '未排程',
};

function countBy<T>(items: T[], predicate: (item: T) => boolean) {
  return items.reduce((total, item) => total + (predicate(item) ? 1 : 0), 0);
}

function percentageLabel(value: number, total: number) {
  if (total <= 0) {
    return '0%';
  }
  return `${Math.round((value / total) * 100)}%`;
}

function relativeDateLabel(value: string) {
  if (!value) {
    return '-';
  }
  const time = new Date(value).getTime();
  if (Number.isNaN(time)) {
    return value;
  }
  const diffMs = time - Date.now();
  const absMs = Math.abs(diffMs);
  const hourMs = 60 * 60 * 1000;
  const dayMs = 24 * hourMs;
  if (absMs < hourMs) {
    return diffMs >= 0 ? '1 小时内' : '刚刚';
  }
  if (absMs < dayMs) {
    const hours = Math.max(1, Math.round(absMs / hourMs));
    return diffMs >= 0 ? `${hours} 小时后` : `${hours} 小时前`;
  }
  const days = Math.max(1, Math.round(absMs / dayMs));
  return diffMs >= 0 ? `${days} 天后` : `${days} 天前`;
}

function isKnowledgeAssetProcessing(asset: KnowledgeAsset) {
  return asset.status === 'pending' || asset.status === 'processing';
}

function isKnowledgeAssetEnhanceable(asset: KnowledgeAsset) {
  const aiStatus = asset.aiEnhancementStatus || (asset.aiEnhancementEnabled ? 'pending' : 'disabled');
  const aiEnhancementRunning = asset.aiEnhancementEnabled && (aiStatus === 'pending' || aiStatus === 'processing');
  return (
    asset.status === 'ready' &&
    !aiEnhancementRunning &&
    (!asset.aiEnhancementEnabled || aiStatus === 'disabled' || aiStatus === 'failed' || aiStatus === 'skipped')
  );
}

function matchesKnowledgeAssetFilter(asset: KnowledgeAsset, filter: KnowledgeAssetFilter) {
  if (filter === 'all') {
    return true;
  }
  if (filter === 'ready') {
    return asset.status === 'ready';
  }
  if (filter === 'processing') {
    return isKnowledgeAssetProcessing(asset);
  }
  if (filter === 'failed') {
    return asset.status === 'failed';
  }
  if (filter === 'unassigned') {
    return asset.knowledgeBaseIds.length === 0;
  }
  if (filter === 'enhanceable') {
    return isKnowledgeAssetEnhanceable(asset);
  }
  return asset.aiEnhancementEnabled && asset.aiEnhancementStatus === 'failed';
}

function matchesContentFilter(content: Content, filter: ContentFilter) {
  if (filter === 'all') {
    return true;
  }
  if (filter === 'manual') {
    return content.source === 'manual';
  }
  if (filter === 'ai') {
    return content.source !== 'manual';
  }
  return content.status === filter;
}

function matchesScheduleFilter(schedule: WorkspaceData['publishSchedules'][number], filter: ScheduleFilter) {
  if (filter === 'enabled') {
    return schedule.enabled;
  }
  if (filter === 'paused') {
    return !schedule.enabled;
  }
  return true;
}

function matchesJobFilter(job: WorkspaceData['publishJobs'][number], filter: JobFilter) {
  if (filter === 'active') {
    return job.status === 'queued' || job.status === 'running' || job.status === 'retrying';
  }
  if (filter === 'manual_pending') {
    return job.status === 'manual_pending';
  }
  if (filter === 'failed') {
    return job.status === 'failed';
  }
  if (filter === 'succeeded') {
    return job.status === 'succeeded';
  }
  return true;
}

function contentTitle(data: WorkspaceData, contentId: string) {
  return data.contents.find((content) => content.id === contentId)?.title || '未命名内容';
}

function accountForPublishItem(data: WorkspaceData, accountId: string) {
  return data.mediaAccounts.find((account) => account.id === accountId);
}

function platformNameForAccount(data: WorkspaceData, accountId: string) {
  const account = accountForPublishItem(data, accountId);
  if (!account) {
    return '未选择平台';
  }
  return data.mediaPlatforms.find((platform) => platform.id === account.platformId)?.name || account.platformId || '未知平台';
}

function publishContentType(data: WorkspaceData, contentId: string): PublishContentTypeFilter {
  const content = data.contents.find((item) => item.id === contentId);
  return content?.source === 'manual' ? 'manual' : 'ai';
}

function accountDiagnostic(account: WorkspaceData['mediaAccounts'][number] | undefined) {
  if (!account) {
    return '缺少媒体账号';
  }
  if (account.status !== 'connected') {
    return `账号${mediaAccountStatusLabel(account.status)}`;
  }
  if (accountHasHealthWarning(account)) {
    return account.healthNotes || account.lastSyncMessage || '账号有健康提示';
  }
  return '账号状态正常';
}

function publishItemDateValue(item: PublishCenterItem) {
  if (!item.scheduledAt) {
    return Number.POSITIVE_INFINITY;
  }
  const value = new Date(item.scheduledAt).getTime();
  return Number.isNaN(value) ? Number.POSITIVE_INFINITY : value;
}

function publishStatusTone(statusGroup: PublishStatusGroup): OperationalTone {
  if (statusGroup === 'failed') {
    return 'error';
  }
  if (statusGroup === 'manual') {
    return 'warning';
  }
  if (statusGroup === 'sent') {
    return 'success';
  }
  if (statusGroup === 'queue') {
    return 'info';
  }
  return 'default';
}

function buildPublishCenterItems(data: WorkspaceData): PublishCenterItem[] {
  const items: PublishCenterItem[] = [];
  const scheduledContentIds = new Set<string>();

  data.publishSchedules.forEach((schedule) => {
    scheduledContentIds.add(schedule.contentId);
    const account = accountForPublishItem(data, schedule.mediaAccountId);
    const platformName = platformNameForAccount(data, schedule.mediaAccountId);
    const statusGroup: PublishStatusGroup = schedule.enabled ? 'queue' : 'drafts';
    items.push({
      id: `schedule-${schedule.id}`,
      kind: 'schedule',
      statusGroup,
      title: schedule.name || contentTitle(data, schedule.contentId),
      contentId: schedule.contentId,
      contentTitle: contentTitle(data, schedule.contentId),
      contentType: publishContentType(data, schedule.contentId),
      accountId: schedule.mediaAccountId,
      accountName: account?.name || '未选择账号',
      platformId: account?.platformId || '',
      platformName,
      statusLabel: schedule.enabled ? '队列中' : '计划暂停',
      statusTone: publishStatusTone(statusGroup),
      scheduledAt: schedule.nextRunAt,
      message: schedule.enabled ? '等待下次自动触发' : '计划已暂停，不会自动生成任务',
      diagnostic: accountDiagnostic(account),
    });
  });

  data.publishJobs.forEach((job) => {
    scheduledContentIds.add(job.contentId);
    const account = accountForPublishItem(data, job.mediaAccountId);
    const platformName = platformNameForAccount(data, job.mediaAccountId);
    const statusGroup: PublishStatusGroup =
      job.status === 'succeeded'
        ? 'sent'
        : job.status === 'failed'
          ? 'failed'
          : job.status === 'manual_pending'
            ? 'manual'
            : 'queue';
    const statusOption = statusChipOption(job.status, publishJobStatusOptions);
    items.push({
      id: `job-${job.id}`,
      kind: 'job',
      statusGroup,
      title: contentTitle(data, job.contentId),
      contentId: job.contentId,
      contentTitle: contentTitle(data, job.contentId),
      contentType: publishContentType(data, job.contentId),
      accountId: job.mediaAccountId,
      accountName: account?.name || '未选择账号',
      platformId: account?.platformId || '',
      platformName,
      statusLabel: statusOption.label,
      statusTone: publishStatusTone(statusGroup),
      scheduledAt: job.scheduledAt,
      message: job.lastMessage || (job.externalUrl ? '已记录外部发布结果' : '暂无任务消息'),
      diagnostic: accountDiagnostic(account),
      externalUrl: job.externalUrl || undefined,
    });
  });

  data.contents
    .filter((content) => (content.status === 'draft' || content.status === 'approved') && !scheduledContentIds.has(content.id))
    .forEach((content) => {
      const account = content.attributedMediaAccountId ? accountForPublishItem(data, content.attributedMediaAccountId) : undefined;
      const platformName = content.attributedMediaAccountId ? platformNameForAccount(data, content.attributedMediaAccountId) : '未选择平台';
      items.push({
        id: `draft-${content.id}`,
        kind: 'draft',
        statusGroup: 'drafts',
        title: content.title || '未命名内容',
        contentId: content.id,
        contentTitle: content.title || '未命名内容',
        contentType: content.source === 'manual' ? 'manual' : 'ai',
        accountId: content.attributedMediaAccountId || '',
        accountName: account?.name || '未选择账号',
        platformId: account?.platformId || '',
        platformName,
        statusLabel: content.status === 'approved' ? '可排程' : '草稿',
        statusTone: 'default',
        message: content.status === 'approved' ? '内容已通过，可进入发布准备' : '草稿可继续编辑或准备发布',
        diagnostic: content.attributedMediaAccountId ? accountDiagnostic(account) : '尚未绑定发布账号',
      });
    });

  return items.sort((first, second) => publishItemDateValue(first) - publishItemDateValue(second));
}

function dateRangeMatches(item: PublishCenterItem, filter: PublishDateFilter) {
  if (filter === 'all') {
    return true;
  }
  if (filter === 'unscheduled') {
    return !item.scheduledAt;
  }
  if (!item.scheduledAt) {
    return false;
  }
  const itemDate = new Date(item.scheduledAt);
  if (Number.isNaN(itemDate.getTime())) {
    return false;
  }
  const now = new Date();
  if (filter === 'future') {
    return itemDate.getTime() >= now.getTime();
  }
  const weekStart = startOfWeek(now);
  const weekEnd = new Date(weekStart);
  weekEnd.setDate(weekStart.getDate() + 7);
  return itemDate.getTime() >= weekStart.getTime() && itemDate.getTime() < weekEnd.getTime();
}

function matchesPublishCenterFilters(
  item: PublishCenterItem,
  statusFilter: PublishStatusFilter,
  platformFilter: string,
  accountFilter: string,
  contentTypeFilter: PublishContentTypeFilter,
  dateFilter: PublishDateFilter,
) {
  if (statusFilter !== 'all' && item.statusGroup !== statusFilter) {
    return false;
  }
  if (platformFilter !== 'all' && item.platformId !== platformFilter) {
    return false;
  }
  if (accountFilter !== 'all' && item.accountId !== accountFilter) {
    return false;
  }
  if (contentTypeFilter !== 'all' && item.contentType !== contentTypeFilter) {
    return false;
  }
  return dateRangeMatches(item, dateFilter);
}

function startOfWeek(date: Date) {
  const start = new Date(date);
  const day = start.getDay();
  const offset = day === 0 ? -6 : 1 - day;
  start.setHours(0, 0, 0, 0);
  start.setDate(start.getDate() + offset);
  return start;
}

function sameCalendarDate(first: Date, second: Date) {
  return first.getFullYear() === second.getFullYear() && first.getMonth() === second.getMonth() && first.getDate() === second.getDate();
}

function accountRequiresAuthorization(account: WorkspaceData['mediaAccounts'][number]) {
  return account.status !== 'connected';
}

function accountHasHealthWarning(account: WorkspaceData['mediaAccounts'][number]) {
  return Boolean(
    account.healthStatus === 'warning' ||
      account.healthStatus === 'error' ||
      account.healthStatus === 'blocked' ||
      account.lastSyncStatus === 'failed' ||
      account.lastSyncStatus === 'error' ||
      account.healthNotes ||
      account.lastSyncMessage,
  );
}

function matrixMetadataCount(account: WorkspaceData['mediaAccounts'][number]) {
  return Object.keys(account.matrixMetadata ?? {}).filter((key) => account.matrixMetadata?.[key] !== undefined && account.matrixMetadata?.[key] !== '').length;
}

function SummaryCard({ item }: { item: SummaryCardItem }) {
  const tone = item.tone ?? 'default';
  return (
    <Paper
      elevation={0}
      role={item.onClick ? 'button' : undefined}
      tabIndex={item.onClick ? 0 : undefined}
      onClick={item.onClick}
      onKeyDown={(event) => {
        if (!item.onClick) {
          return;
        }
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault();
          item.onClick();
        }
      }}
      sx={{
        height: '100%',
        minHeight: 112,
        p: 1.5,
        border: '1px solid',
        borderColor: item.selected ? `${tone === 'default' ? 'primary' : tone}.main` : 'divider',
        bgcolor: item.selected ? 'action.selected' : 'background.paper',
        cursor: item.onClick ? 'pointer' : 'default',
        outline: 'none',
        '&:focus-visible': {
          borderColor: `${tone === 'default' ? 'primary' : tone}.main`,
          boxShadow: (theme) => `0 0 0 3px ${theme.palette.action.focus}`,
        },
      }}
    >
      <Stack spacing={0.75} sx={{ minWidth: 0 }}>
        <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
          {item.label}
        </Typography>
        <Typography variant="h2" color={operationalToneColor[tone]} sx={{ overflowWrap: 'anywhere' }}>
          {item.value}
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
          {item.helper}
        </Typography>
      </Stack>
    </Paper>
  );
}

function SummaryGrid({ items }: { items: SummaryCardItem[] }) {
  return (
    <Grid container spacing={1.5}>
      {items.map((item) => (
        <Grid key={item.label} size={{ xs: 12, sm: 6, lg: 3 }}>
          <SummaryCard item={item} />
        </Grid>
      ))}
    </Grid>
  );
}

function OperationActionCard({
  icon,
  title,
  description,
  status,
  tone = 'default',
  actionLabel,
  onAction,
  disabled,
}: {
  icon: ReactNode;
  title: string;
  description: string;
  status: string;
  tone?: OperationalTone;
  actionLabel: string;
  onAction: () => void;
  disabled?: boolean;
}) {
  return (
    <Paper
      elevation={0}
      sx={{
        height: '100%',
        minHeight: 172,
        border: '1px solid',
        borderColor: tone === 'error' ? 'error.light' : tone === 'warning' ? 'warning.light' : 'divider',
        bgcolor: 'background.paper',
        p: 1.75,
      }}
    >
      <Stack spacing={1.25} sx={{ height: '100%', minWidth: 0 }}>
        <Stack direction="row" spacing={1} alignItems="flex-start" sx={{ minWidth: 0 }}>
          <Box sx={{ color: operationalToneColor[tone], flex: '0 0 auto', mt: 0.25 }}>{icon}</Box>
          <Box sx={{ minWidth: 0 }}>
            <Typography fontWeight={800} sx={{ overflowWrap: 'anywhere' }}>
              {title}
            </Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mt: 0.25, overflowWrap: 'anywhere' }}>
              {status}
            </Typography>
          </Box>
        </Stack>
        <Typography color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
          {description}
        </Typography>
        <Button variant={tone === 'error' ? 'contained' : 'outlined'} color={tone === 'error' ? 'error' : 'primary'} onClick={onAction} disabled={disabled} sx={{ mt: 'auto', alignSelf: 'flex-start' }}>
          {actionLabel}
        </Button>
      </Stack>
    </Paper>
  );
}

function FilterChipBar<T extends string>({
  value,
  options,
  labels,
  counts,
  onChange,
}: {
  value: T;
  options: T[];
  labels: Record<T, string>;
  counts: Record<T, number>;
  onChange: (value: T) => void;
}) {
  return (
    <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
      {options.map((option) => (
        <Chip
          key={option}
          clickable
          color={value === option ? 'primary' : 'default'}
          variant={value === option ? 'filled' : 'outlined'}
          label={`${labels[option]} ${counts[option] ?? 0}`}
          onClick={() => onChange(option)}
          sx={{ borderRadius: 1, maxWidth: '100%' }}
        />
      ))}
    </Stack>
  );
}

function StatusLegend({ icon, title, options }: { icon: ReactNode; title: string; options: StatusChipOption[] }) {
  return (
    <Paper variant="outlined" sx={{ p: 1.5 }}>
      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.25} alignItems={{ xs: 'flex-start', sm: 'center' }} sx={{ minWidth: 0 }}>
        <Stack direction="row" spacing={1} alignItems="center" sx={{ flexShrink: 0 }}>
          <Box sx={{ color: 'text.secondary', display: 'flex' }}>{icon}</Box>
          <Typography fontWeight={800}>{title}</Typography>
        </Stack>
        <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap sx={{ minWidth: 0 }}>
          {options.map((option) => (
            <StatusChip key={option.label} option={option} />
          ))}
        </Stack>
      </Stack>
    </Paper>
  );
}

function CompactItemList({
  items,
  emptyLabel,
}: {
  items: Array<{ id: string; title: string; helper: string; meta?: string; tone?: OperationalTone; action?: ReactNode }>;
  emptyLabel: string;
}) {
  if (items.length === 0) {
    return (
      <Paper variant="outlined" sx={{ p: 2, bgcolor: 'action.hover' }}>
        <Typography color="text.secondary">{emptyLabel}</Typography>
      </Paper>
    );
  }
  return (
    <Stack spacing={1}>
      {items.map((item) => {
        const tone = item.tone ?? 'default';
        return (
          <Paper key={item.id} variant="outlined" sx={{ p: 1.5 }}>
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.25} alignItems={{ xs: 'flex-start', sm: 'center' }} sx={{ minWidth: 0 }}>
              <Box
                sx={{
                  width: 8,
                  height: 36,
                  borderRadius: 1,
                  bgcolor: operationalToneColor[tone],
                  flex: '0 0 auto',
                  display: { xs: 'none', sm: 'block' },
                }}
              />
              <Box sx={{ minWidth: 0, flex: 1 }}>
                <Typography fontWeight={800} sx={{ overflowWrap: 'anywhere' }}>
                  {item.title}
                </Typography>
                <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
                  {item.helper}
                </Typography>
              </Box>
              {item.meta && (
                <Chip
                  size="small"
                  label={item.meta}
                  variant="outlined"
                  sx={{ maxWidth: '100%', '& .MuiChip-label': { overflowWrap: 'anywhere', whiteSpace: 'normal' } }}
                />
              )}
              {item.action}
            </Stack>
          </Paper>
        );
      })}
    </Stack>
  );
}

function CreateTemplateCard({ template, onUse }: { template: CreateTemplateDefinition; onUse: () => void }) {
  return (
    <Paper
      variant="outlined"
      sx={{
        height: '100%',
        minHeight: 224,
        p: 1.75,
        borderColor: template.tone === 'warning' ? 'warning.light' : template.tone === 'success' ? 'success.light' : 'divider',
      }}
    >
      <Stack spacing={1.25} sx={{ height: '100%', minWidth: 0 }}>
        <Stack direction="row" spacing={1} alignItems="flex-start" justifyContent="space-between" sx={{ minWidth: 0 }}>
          <Box sx={{ minWidth: 0 }}>
            <Typography fontWeight={900} sx={{ overflowWrap: 'anywhere' }}>
              {template.scenario}
            </Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mt: 0.25 }}>
              {template.platform} / {template.format}
            </Typography>
          </Box>
          <AutoAwesomeOutlinedIcon sx={{ color: operationalToneColor[template.tone], flex: '0 0 auto' }} />
        </Stack>
        <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
          {template.inputs.map((input) => (
            <Chip key={input} size="small" label={input} variant="outlined" sx={{ borderRadius: 1 }} />
          ))}
        </Stack>
        <Typography color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
          输出：{template.output}
        </Typography>
        <Button variant="outlined" onClick={onUse} sx={{ mt: 'auto', alignSelf: 'flex-start' }}>
          使用模板
        </Button>
      </Stack>
    </Paper>
  );
}

function IdeaLane({
  title,
  helper,
  count,
  children,
}: {
  title: string;
  helper: string;
  count: number;
  children: ReactNode;
}) {
  return (
    <Paper variant="outlined" sx={{ height: '100%', minHeight: 220, p: 1.5, bgcolor: 'action.hover' }}>
      <Stack spacing={1.25} sx={{ height: '100%', minWidth: 0 }}>
        <Stack direction="row" alignItems="center" justifyContent="space-between" spacing={1}>
          <Box sx={{ minWidth: 0 }}>
            <Typography fontWeight={900}>{title}</Typography>
            <Typography variant="body2" color="text.secondary">
              {helper}
            </Typography>
          </Box>
          <Chip size="small" label={count} />
        </Stack>
        <Stack spacing={1} sx={{ minWidth: 0 }}>
          {children}
        </Stack>
      </Stack>
    </Paper>
  );
}

export function LoginView({ onLogin }: { onLogin: (result: Awaited<ReturnType<typeof login>>) => void }) {
  const [mode, setMode] = useState<'login' | 'register'>('login');
  const [name, setName] = useState('');
  const [email, setEmail] = useState('demo@geopress.local');
  const [password, setPassword] = useState('demo');
  const [workspaceName, setWorkspaceName] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const isRegister = mode === 'register';

  const handleSubmit = async () => {
    setSubmitting(true);
    setError(null);
    try {
      const result = isRegister
        ? await registerUser({
            name,
            email,
            password,
            workspaceName: workspaceName || undefined,
          })
        : await login(email, password);
      onLogin(result);
    } catch (err) {
      setError(err instanceof Error ? err.message : isRegister ? '注册失败' : '登录失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Box sx={{ minHeight: '100vh', display: 'grid', placeItems: 'center', bgcolor: 'background.default', p: 2 }}>
      <Paper sx={{ width: '100%', maxWidth: 420, p: 3, border: '1px solid', borderColor: 'divider' }} elevation={0}>
        <Stack spacing={2.5}>
          <Box>
            <Typography variant="h1">Geopress</Typography>
            <Typography color="text.secondary" sx={{ mt: 1 }}>
              {isRegister ? '注册后会自动创建个人工作区。' : '登录后进入个人或公司工作区。'}
            </Typography>
          </Box>
          {error && <Alert severity="error">{error}</Alert>}
          {isRegister && <TextField label="姓名" value={name} onChange={(event) => setName(event.target.value)} fullWidth />}
          <TextField label="邮箱" value={email} onChange={(event) => setEmail(event.target.value)} fullWidth />
          <TextField
            label="密码"
            type="password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
            fullWidth
          />
          {isRegister && (
            <TextField
              label="工作区名称"
              value={workspaceName}
              onChange={(event) => setWorkspaceName(event.target.value)}
              placeholder="默认使用姓名创建个人工作区"
              fullWidth
            />
          )}
          <Button
            startIcon={isRegister ? <AddIcon /> : <LoginOutlinedIcon />}
            variant="contained"
            onClick={handleSubmit}
            disabled={submitting}
          >
            {isRegister ? '注册并进入' : '登录'}
          </Button>
          <Button
            variant="text"
            onClick={() => {
              setMode(isRegister ? 'login' : 'register');
              setError(null);
              if (!isRegister) {
                setEmail('');
                setPassword('');
              } else {
                setEmail('demo@geopress.local');
                setPassword('demo');
              }
            }}
          >
            {isRegister ? '已有账号，去登录' : '注册新账号'}
          </Button>
          <Typography variant="body2" color="text.secondary">
            Demo 账号：demo@geopress.local 或 growth@geopress.local，密码 demo。
          </Typography>
        </Stack>
      </Paper>
    </Box>
  );
}

export function OnboardingView({
  token,
  workspaceId,
  user,
  onComplete,
}: {
  token: string;
  workspaceId: string;
  user: User;
  onComplete: (result: Awaited<ReturnType<typeof completeOnboarding>>) => void;
}) {
  const [step, setStep] = useState(0);
  const [industry, setIndustry] = useState('');
  const [tones, setTones] = useState<string[]>([]);
  const [plans, setPlans] = useState<SubscriptionPlan[]>([]);
  const [selectedPlanId, setSelectedPlanId] = useState('vip');
  const [loadingPlans, setLoadingPlans] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let mounted = true;
    setLoadingPlans(true);
    fetchSubscriptionPlans(token, workspaceId)
      .then((items) => {
        if (!mounted) {
          return;
        }
        setPlans(items);
        const vip = items.find((item) => item.id === 'vip');
        setSelectedPlanId(vip?.id ?? items[0]?.id ?? 'free');
      })
      .catch((err: unknown) => {
        if (mounted) {
          setError(err instanceof Error ? err.message : '套餐加载失败');
        }
      })
      .finally(() => {
        if (mounted) {
          setLoadingPlans(false);
        }
      });
    return () => {
      mounted = false;
    };
  }, [token, workspaceId]);

  const toggleTone = (tone: string) => {
    setTones((current) => {
      if (current.includes(tone)) {
        return current.filter((item) => item !== tone);
      }
      return [...current, tone];
    });
  };

  const canContinue = step === 0 ? industry !== '' : step === 1 ? tones.length > 0 : true;
  const submit = async (skipSubscription = false) => {
    if (!industry || tones.length === 0) {
      setError('请选择行业和语气');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const result = await completeOnboarding(token, workspaceId, {
        workspaceId,
        industry,
        tones,
        subscriptionPlanId: selectedPlanId,
        skipSubscription,
      });
      onComplete(result);
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Box sx={{ minHeight: '100vh', bgcolor: 'background.default', p: { xs: 2, md: 4 } }}>
      <Box sx={{ maxWidth: 900, mx: 'auto' }}>
        <Paper sx={{ p: { xs: 2.5, md: 4 }, border: '1px solid', borderColor: 'divider' }} elevation={0}>
          <Stack spacing={3}>
            <Box>
              <Typography variant="h1">欢迎，{user.name}</Typography>
              <Typography color="text.secondary" sx={{ mt: 1 }}>
                {step + 1} / 3
              </Typography>
            </Box>
            {error && <Alert severity="error">{error}</Alert>}

            {step === 0 && (
              <Stack spacing={2}>
                <Typography variant="h2">选择行业</Typography>
                <Grid container spacing={1.25}>
                  {onboardingIndustries.map((item) => (
                    <Grid key={item} size={{ xs: 6, sm: 4 }}>
                      <Button
                        variant={industry === item ? 'contained' : 'outlined'}
                        onClick={() => setIndustry(item)}
                        fullWidth
                        sx={{ minHeight: 44 }}
                      >
                        {item}
                      </Button>
                    </Grid>
                  ))}
                </Grid>
              </Stack>
            )}

            {step === 1 && (
              <Stack spacing={2}>
                <Typography variant="h2">选择语气</Typography>
                <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                  {onboardingTones.map((tone) => (
                    <Chip
                      key={tone}
                      label={tone}
                      color={tones.includes(tone) ? 'primary' : 'default'}
                      variant={tones.includes(tone) ? 'filled' : 'outlined'}
                      onClick={() => toggleTone(tone)}
                      sx={{ minHeight: 36, borderRadius: 1 }}
                    />
                  ))}
                </Stack>
              </Stack>
            )}

            {step === 2 && (
              <Stack spacing={2}>
                <Typography variant="h2">选择订阅</Typography>
                {loadingPlans ? (
                  <Stack direction="row" spacing={1.5} alignItems="center">
                    <CircularProgress size={22} />
                    <Typography color="text.secondary">正在读取订阅计划</Typography>
                  </Stack>
                ) : (
                  <Grid container spacing={1.5}>
                    {plans.map((plan) => (
                      <Grid key={plan.id} size={{ xs: 12, sm: 6 }}>
                        <Paper
                          elevation={0}
                          onClick={() => setSelectedPlanId(plan.id)}
                          sx={{
                            p: 2,
                            cursor: 'pointer',
                            border: '1px solid',
                            borderColor: selectedPlanId === plan.id ? 'primary.main' : 'divider',
                            bgcolor: selectedPlanId === plan.id ? 'action.selected' : 'background.paper',
                          }}
                        >
                          <Stack spacing={1}>
                            <Stack direction="row" alignItems="center" justifyContent="space-between">
                              <Typography variant="h2">{plan.name}</Typography>
                              <Chip size="small" label={formatMoney(plan.priceCents, plan.currency)} color={plan.id === 'vip' ? 'primary' : 'default'} />
                            </Stack>
                            <Typography color="text.secondary">
                              {plan.monthlyTokenBudgetCents > 0
                                ? `${formatMoney(plan.monthlyTokenBudgetCents, plan.currency)} AI Token 额度`
                                : '基础试用额度'}
                            </Typography>
                          </Stack>
                        </Paper>
                      </Grid>
                    ))}
                  </Grid>
                )}
              </Stack>
            )}

            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} justifyContent="space-between">
              <Button disabled={step === 0 || submitting} onClick={() => setStep((value) => Math.max(0, value - 1))}>
                上一步
              </Button>
              <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
                {step === 2 && (
                  <Button variant="outlined" onClick={() => submit(true)} disabled={submitting}>
                    跳过
                  </Button>
                )}
                {step < 2 ? (
                  <Button variant="contained" onClick={() => setStep((value) => value + 1)} disabled={!canContinue || submitting}>
                    下一步
                  </Button>
                ) : (
                  <Button variant="contained" onClick={() => submit(false)} disabled={submitting || loadingPlans}>
                    完成
                  </Button>
                )}
              </Stack>
            </Stack>
          </Stack>
        </Paper>
      </Box>
    </Box>
  );
}

export function WorkspaceWorkbenchPanel({
  open,
  currentWorkspace,
  user,
  onToggle,
  onGenerate,
  onSchedule,
  onContent,
}: {
  open: boolean;
  currentWorkspace: Workspace | null;
  user: User | null;
  onToggle: () => void;
  onGenerate: () => void;
  onSchedule: () => void;
  onContent: () => void;
}) {
  return (
    <Paper
      elevation={0}
      sx={{
        width: { xs: '100%', md: open ? 300 : 64 },
        maxWidth: { xs: '100%', md: open ? 300 : 64 },
        flex: { xs: '0 0 auto', md: `0 0 ${open ? 300 : 64}px` },
        boxSizing: 'border-box',
        position: { md: 'sticky' },
        top: { md: 88 },
        p: open ? 2 : 1,
        border: '1px solid',
        borderColor: 'divider',
        borderRadius: 2,
        overflow: 'hidden',
        transition: (theme) =>
          theme.transitions.create(['width', 'flex-basis', 'padding'], {
            duration: theme.transitions.duration.shorter,
          }),
      }}
    >
      <Stack spacing={open ? 2 : 1} alignItems={open ? 'stretch' : 'center'}>
        <Stack direction="row" alignItems="center" justifyContent={open ? 'space-between' : 'center'} spacing={1}>
          {open && (
            <Box sx={{ minWidth: 0 }}>
              <Typography variant="h2">工作区工作台</Typography>
              <Typography color="text.secondary" sx={{ mt: 0.75 }}>
                {currentWorkspace ? currentWorkspace.name : '正在读取工作区信息'}
              </Typography>
            </Box>
          )}
          <Tooltip title={open ? '折叠工作台' : '展开工作台'}>
            <IconButton size="small" onClick={onToggle} aria-label={open ? '折叠工作台' : '展开工作台'}>
              {open ? <ChevronLeftIcon /> : <ChevronRightIcon />}
            </IconButton>
          </Tooltip>
        </Stack>

        {open ? (
          <>
            <Divider />
            <Stack spacing={1}>
              <InfoRow label="行业" value={currentWorkspace?.industry ?? '-'} />
              <InfoRow label="语气" value={currentWorkspace?.tone ?? '-'} />
              <InfoRow label="账号订阅" value={formatSubscription(user)} />
            </Stack>
            <Stack spacing={1}>
              <Button
                startIcon={<PsychologyAltOutlinedIcon />}
                variant="outlined"
                onClick={onGenerate}
                fullWidth
                data-tour-id="workbench-generate"
              >
                关键词生成
              </Button>
              <Button startIcon={<ScheduleOutlinedIcon />} variant="outlined" onClick={onSchedule} fullWidth data-tour-id="workbench-schedule">
                新建计划
              </Button>
              <Button startIcon={<AddIcon />} variant="contained" onClick={onContent} fullWidth data-tour-id="workbench-content">
                新建内容
              </Button>
            </Stack>
          </>
        ) : (
          <Stack spacing={1} alignItems="center">
            <Tooltip title="关键词生成">
              <IconButton size="small" onClick={onGenerate} aria-label="关键词生成" data-tour-id="workbench-generate">
                <PsychologyAltOutlinedIcon fontSize="small" />
              </IconButton>
            </Tooltip>
            <Tooltip title="新建计划">
              <IconButton size="small" onClick={onSchedule} aria-label="新建计划" data-tour-id="workbench-schedule">
                <ScheduleOutlinedIcon fontSize="small" />
              </IconButton>
            </Tooltip>
            <Tooltip title="新建内容">
              <IconButton size="small" color="primary" onClick={onContent} aria-label="新建内容" data-tour-id="workbench-content">
                <AddIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          </Stack>
        )}
      </Stack>
    </Paper>
  );
}

export function ActiveView({
  view,
  token,
  workspaceId,
  workspace,
  currentWorkspace,
  openDialog,
  onChanged,
  onCreateMediaAccount,
  onLoginMediaAccount,
  onPreparePublish,
}: {
  view: ViewKey;
  token: string;
  workspaceId: string;
  workspace: WorkspaceData;
  currentWorkspace: Workspace;
  openDialog: (dialog: DialogKey) => void;
  onChanged: () => void;
  onCreateMediaAccount: () => void;
  onLoginMediaAccount: (accountId: string) => void;
  onPreparePublish: (contentId: string, accountId?: string) => void;
}) {
  if (view === 'knowledge') {
    return <KnowledgeView token={token} workspaceId={workspaceId} data={workspace} openDialog={openDialog} onChanged={onChanged} />;
  }
  if (view === 'accounts') {
    return (
      <AccountsView
        token={token}
        workspaceId={workspaceId}
        data={workspace}
        openDialog={openDialog}
        onChanged={onChanged}
        onLoginMediaAccount={onLoginMediaAccount}
      />
    );
  }
  if (view === 'mediaMatrix') {
    return (
      <MediaMatrixView
        token={token}
        workspaceId={workspaceId}
        data={workspace}
        onChanged={onChanged}
        onCreateMediaAccount={onCreateMediaAccount}
        onLoginMediaAccount={onLoginMediaAccount}
        onPreparePublish={onPreparePublish}
      />
    );
  }
  if (view === 'campaigns') {
    return <CampaignsView token={token} workspaceId={workspaceId} data={workspace} onChanged={onChanged} />;
  }
  if (view === 'creators') {
    return <CreatorsView token={token} workspaceId={workspaceId} data={workspace} onChanged={onChanged} />;
  }
  if (view === 'skillPackages') {
    return <SkillPackagesView token={token} workspaceId={workspaceId} data={workspace} onChanged={onChanged} />;
  }
  if (view === 'brandCompliance') {
    return <BrandComplianceView token={token} workspaceId={workspaceId} data={workspace} onChanged={onChanged} />;
  }
  if (view === 'generate') {
    return <GenerateView token={token} workspaceId={workspaceId} data={workspace} openDialog={openDialog} onChanged={onChanged} onPreparePublish={onPreparePublish} />;
  }
  if (view === 'contents') {
    return <ContentsView token={token} workspaceId={workspaceId} data={workspace} openDialog={openDialog} onChanged={onChanged} onPreparePublish={onPreparePublish} />;
  }
  if (view === 'schedules') {
    return <SchedulesView data={workspace} openDialog={openDialog} onPreparePublish={onPreparePublish} />;
  }
  if (view === 'jobs') {
    return <JobsView data={workspace} openDialog={openDialog} onPreparePublish={onPreparePublish} />;
  }
  if (view === 'settings') {
    return <SettingsView workspace={currentWorkspace} user={workspace.user} />;
  }
  return <OverviewView data={workspace} openDialog={openDialog} onPreparePublish={onPreparePublish} />;
}

function OverviewView({
  data,
  openDialog,
  onPreparePublish,
}: {
  data: WorkspaceData;
  openDialog: (dialog: DialogKey) => void;
  onPreparePublish: (contentId: string) => void;
}) {
  const readyKnowledgeAssets = countBy(data.knowledgeAssets, (asset) => asset.status === 'ready');
  const failedKnowledgeAssets = countBy(data.knowledgeAssets, (asset) => asset.status === 'failed');
  const processingKnowledgeAssets = countBy(data.knowledgeAssets, isKnowledgeAssetProcessing);
  const connectedAccounts = countBy(data.mediaAccounts, (account) => account.status === 'connected');
  const accountsNeedAuth = countBy(data.mediaAccounts, accountRequiresAuthorization);
  const healthWarningAccounts = data.mediaAccounts.filter(accountHasHealthWarning);
  const draftContents = data.contents.filter((content) => content.status === 'draft');
  const publishableContents = data.contents.filter((content) => content.status === 'draft' || content.status === 'approved');
  const activeJobs = data.publishJobs.filter((job) => matchesJobFilter(job, 'active') || job.status === 'manual_pending');
  const failedJobs = data.publishJobs.filter((job) => job.status === 'failed');
  const manualPendingJobs = data.publishJobs.filter((job) => job.status === 'manual_pending');
  const queuedJobs = data.publishJobs.filter((job) => job.status === 'queued' || job.status === 'running' || job.status === 'retrying');
  const nextPublishContent = publishableContents[0];
  const nextSchedules = [...data.publishSchedules]
    .filter((schedule) => schedule.enabled)
    .sort((first, second) => new Date(first.nextRunAt).getTime() - new Date(second.nextRunAt).getTime())
    .slice(0, 3);
  const nextJobs = [...activeJobs]
    .sort((first, second) => new Date(first.scheduledAt).getTime() - new Date(second.scheduledAt).getTime())
    .slice(0, 3);
  const contentById = new Map(data.contents.map((content) => [content.id, content]));
  const accountById = new Map(data.mediaAccounts.map((account) => [account.id, account]));
  const platformById = new Map(data.mediaPlatforms.map((platform) => [platform.id, platform]));
  const todayLabel = new Intl.DateTimeFormat('zh-CN', {
    month: 'long',
    day: 'numeric',
    weekday: 'long',
  }).format(new Date());
  const knowledgeStatus =
    data.knowledgeBases.length === 0
      ? '还没有知识库包'
      : failedKnowledgeAssets > 0
        ? `${failedKnowledgeAssets} 个资产解析失败`
        : readyKnowledgeAssets > 0
          ? `${readyKnowledgeAssets} 个资产可用于创作`
          : processingKnowledgeAssets > 0
            ? `${processingKnowledgeAssets} 个资产处理中`
            : '需要上传可用资产';
  const accountStatus =
    data.mediaAccounts.length === 0
      ? '还没有绑定账号'
      : accountsNeedAuth > 0
        ? `${accountsNeedAuth} 个账号需要授权`
        : `${connectedAccounts} 个账号已连接`;
  const contentStatus =
    publishableContents.length > 0
      ? `${publishableContents.length} 篇内容可进入发布准备`
      : data.contents.length > 0
        ? '内容需要编辑、审核或等待发布'
        : '还没有可运营的内容';
  const jobStatus =
    failedJobs.length > 0
      ? `${failedJobs.length} 个发布任务失败`
      : activeJobs.length > 0
        ? `${activeJobs.length} 个任务正在队列中`
        : data.publishSchedules.length > 0
          ? `${data.publishSchedules.length} 个计划等待触发`
          : '还没有发布计划';
  const firstSteps = [
    {
      icon: <AccountCircleOutlinedIcon />,
      title: '连接发布账号',
      status: accountStatus,
      description: '先让至少一个媒体账号处于已连接状态，后续排程和发布任务才有承接账号。',
      tone: accountsNeedAuth > 0 ? ('warning' as const) : connectedAccounts > 0 ? ('success' as const) : ('default' as const),
      actionLabel: '绑定账号',
      onAction: () => openDialog('mediaAccount'),
    },
    {
      icon: <LibraryBooksOutlinedIcon />,
      title: '添加产品事实和素材',
      status: knowledgeStatus,
      description: '知识资产让 AI 创作引用真实资料，也能在活动 Agent 扫描时提供证据。',
      tone: failedKnowledgeAssets > 0 ? ('error' as const) : readyKnowledgeAssets > 0 ? ('success' as const) : ('warning' as const),
      actionLabel: data.knowledgeBases.length === 0 ? '新建知识库包' : '创建资产',
      onAction: () => openDialog(data.knowledgeBases.length === 0 ? 'knowledgeBase' : 'knowledgeAsset'),
    },
    {
      icon: <EditNoteOutlinedIcon />,
      title: '创建第一篇内容',
      status: contentStatus,
      description: '从关键词、模板或手动录入开始，生成后仍保留当前内容表的编辑和发布入口。',
      tone: publishableContents.length > 0 ? ('info' as const) : ('default' as const),
      actionLabel: '开始创作',
      onAction: () => openDialog('generate'),
    },
    {
      icon: <CalendarMonthOutlinedIcon />,
      title: '安排发布节奏',
      status: jobStatus,
      description: '失败和人工发布优先处理；准备好的内容可以排入计划形成稳定队列。',
      tone: failedJobs.length > 0 ? ('error' as const) : activeJobs.length > 0 ? ('warning' as const) : ('default' as const),
      actionLabel: '新建计划',
      onAction: () => openDialog('schedule'),
    },
  ];
  const diagnostics = [
    ...(accountsNeedAuth > 0
      ? [
          {
            id: 'account-auth',
            title: '账号授权不完整',
            helper: `${accountsNeedAuth} 个媒体账号需要登录或重新授权，会阻断自动发布。`,
            tone: 'warning' as const,
            meta: '设置',
          },
        ]
      : []),
    ...(healthWarningAccounts.length > 0
      ? [
          {
            id: 'account-health',
            title: '账号健康或同步存在备注',
            helper: `${healthWarningAccounts.length} 个账号有健康备注、同步失败或平台状态提醒。`,
            tone: 'warning' as const,
            meta: '矩阵',
          },
        ]
      : []),
    ...(readyKnowledgeAssets === 0
      ? [
          {
            id: 'knowledge-empty',
            title: '缺少可用知识资产',
            helper: data.knowledgeAssets.length === 0 ? '还没有素材或产品事实，AI 创作只能依赖关键词。' : '资产还未解析成功，生成事实密度会下降。',
            tone: 'warning' as const,
            meta: '资料',
          },
        ]
      : []),
    ...(failedKnowledgeAssets > 0
      ? [
          {
            id: 'knowledge-failed',
            title: '知识资产解析失败',
            helper: `${failedKnowledgeAssets} 个资产需要进入知识库页面重试或检查文件内容。`,
            tone: 'error' as const,
            meta: '重试',
          },
        ]
      : []),
    ...(failedJobs.length > 0
      ? [
          {
            id: 'job-failed',
            title: '发布任务失败',
            helper: `${failedJobs.length} 个任务需要查看失败消息，必要时重新准备发布。`,
            tone: 'error' as const,
            meta: '发布',
          },
        ]
      : []),
  ];

  return (
    <Stack spacing={3}>
      <Paper elevation={0} sx={{ p: { xs: 2, md: 2.5 }, border: '1px solid', borderColor: 'divider' }}>
        <Stack direction={{ xs: 'column', md: 'row' }} spacing={2} alignItems={{ xs: 'stretch', md: 'center' }} justifyContent="space-between">
          <Box sx={{ minWidth: 0 }}>
            <Typography variant="body2" color="text.secondary">
              {todayLabel}
            </Typography>
            <Typography variant="h1" sx={{ mt: 0.5, overflowWrap: 'anywhere' }}>
              Home
            </Typography>
            <Typography color="text.secondary" sx={{ mt: 0.75, overflowWrap: 'anywhere' }}>
              从账号、素材、内容和发布队列开始，处理今天最影响运营闭环的事项。
            </Typography>
          </Box>
          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} sx={{ flexShrink: 0 }}>
            <Button variant="outlined" startIcon={<AddIcon />} onClick={() => openDialog('content')}>
              新建内容
            </Button>
            <Button variant="contained" startIcon={<PsychologyAltOutlinedIcon />} onClick={() => openDialog('generate')}>
              New
            </Button>
          </Stack>
        </Stack>
      </Paper>
      <SummaryGrid
        items={[
          {
            label: '已连接账号',
            value: connectedAccounts,
            helper: `${data.mediaAccounts.length} 个账号中可发布`,
            tone: connectedAccounts > 0 ? 'success' : 'warning',
          },
          { label: '草稿', value: draftContents.length, helper: '等待编辑、审核或排程', tone: draftContents.length > 0 ? 'warning' : 'default' },
          { label: '队列任务', value: queuedJobs.length, helper: '排队、发布中或重试中', tone: queuedJobs.length > 0 ? 'info' : 'default' },
          {
            label: '人工交接',
            value: manualPendingJobs.length,
            helper: '需要进入平台手动确认',
            tone: manualPendingJobs.length > 0 ? 'warning' : 'default',
          },
          { label: '失败任务', value: failedJobs.length, helper: '需要诊断和重新处理', tone: failedJobs.length > 0 ? 'error' : 'default' },
        ]}
      />
      <Section
        title="第一步和下一步"
        action={<Button size="small" startIcon={<SyncOutlinedIcon />} onClick={() => openDialog('generate')}>生成内容</Button>}
      >
        <Grid container spacing={1.5}>
          {firstSteps.map((step) => (
            <Grid key={step.title} size={{ xs: 12, md: 6, xl: 3 }}>
              <OperationActionCard {...step} />
            </Grid>
          ))}
        </Grid>
      </Section>
      <Grid container spacing={2}>
        <Grid size={{ xs: 12, lg: 6 }}>
          <Section
            title="Up next"
            action={
              nextPublishContent ? (
                <Button size="small" startIcon={<PublishedWithChangesOutlinedIcon />} onClick={() => onPreparePublish(nextPublishContent.id)}>
                  准备发布
                </Button>
              ) : undefined
            }
          >
            <Stack spacing={1.5}>
              <CompactItemList
                emptyLabel="暂无排队任务或启用计划。创建内容后可以直接准备发布或新建计划。"
                items={[
                  ...nextJobs.map((job) => {
                    const content = contentById.get(job.contentId);
                    const account = accountById.get(job.mediaAccountId);
                    const platform = account ? platformById.get(account.platformId) : undefined;
                    return {
                      id: `job-${job.id}`,
                      title: content?.title || '发布任务',
                      helper: `${account?.name ?? '未指定账号'} / ${platform?.name ?? '未知平台'} / ${publishJobStatusOptions[job.status]?.label ?? job.status}`,
                      meta: formatDate(job.scheduledAt),
                      tone: job.status === 'manual_pending' ? ('warning' as const) : job.status === 'failed' ? ('error' as const) : ('info' as const),
                    };
                  }),
                  ...nextSchedules.map((schedule) => {
                    const content = contentById.get(schedule.contentId);
                    const account = accountById.get(schedule.mediaAccountId);
                    return {
                      id: `schedule-${schedule.id}`,
                      title: schedule.name || content?.title || '发布计划',
                      helper: `${content?.title ?? '未匹配内容'} / ${account?.name ?? '未指定账号'} / ${relativeDateLabel(schedule.nextRunAt)}`,
                      meta: formatDate(schedule.nextRunAt),
                      tone: 'success' as const,
                    };
                  }),
                ].slice(0, 5)}
              />
              {publishableContents.length > 0 && (
                <Alert severity="info">
                  {publishableContents.length} 篇内容可以进入发布准备，优先选择草稿或已通过内容完成平台检查。
                </Alert>
              )}
            </Stack>
          </Section>
        </Grid>
        <Grid size={{ xs: 12, lg: 6 }}>
          <Section title="诊断">
            <Stack spacing={1.5}>
              <CompactItemList
                emptyLabel="关键路径暂无阻塞。保持账号授权、知识资产和发布队列持续更新。"
                items={diagnostics.slice(0, 5)}
              />
              <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                <Chip size="small" label={`${readyKnowledgeAssets} 个可用素材`} color={readyKnowledgeAssets > 0 ? 'success' : 'default'} variant="outlined" />
                <Chip size="small" label={`${processingKnowledgeAssets} 个处理中`} color={processingKnowledgeAssets > 0 ? 'info' : 'default'} variant="outlined" />
                <Chip size="small" label={`${accountsNeedAuth} 个待授权账号`} color={accountsNeedAuth > 0 ? 'warning' : 'default'} variant="outlined" />
              </Stack>
            </Stack>
          </Section>
        </Grid>
      </Grid>
      <Section
        title="推荐创作模板"
        action={<Button size="small" startIcon={<AutoAwesomeOutlinedIcon />} onClick={() => openDialog('generate')}>从模板创作</Button>}
      >
        <Grid container spacing={1.5}>
          {createTemplateDefinitions.slice(0, 3).map((template) => (
            <Grid key={template.id} size={{ xs: 12, md: 4 }}>
              <CreateTemplateCard template={template} onUse={() => openDialog('generate')} />
            </Grid>
          ))}
        </Grid>
      </Section>
      <Grid container spacing={2}>
        <Grid size={{ xs: 12, lg: 6 }}>
          <Section
            title="知识资产待办"
            action={
              <Button
                size="small"
                startIcon={<AddIcon />}
                onClick={() => openDialog('knowledgeAsset')}
                data-tour-id="overview-create-knowledge-asset"
              >
                创建资产
              </Button>
            }
          >
            <Stack spacing={1.5}>
              <SummaryGrid
                items={[
                  { label: '可用资产', value: readyKnowledgeAssets, helper: '可参与检索和创作', tone: 'success' },
                  { label: '处理中', value: processingKnowledgeAssets, helper: '等待解析完成', tone: 'info' },
                  { label: '解析失败', value: failedKnowledgeAssets, helper: '进入知识页重试或诊断', tone: failedKnowledgeAssets > 0 ? 'error' : 'default' },
                  {
                    label: '未归类',
                    value: countBy(data.knowledgeAssets, (asset) => asset.knowledgeBaseIds.length === 0),
                    helper: '需要加入知识库包',
                    tone: 'warning',
                  },
                ]}
              />
              <KnowledgeAssetsTable assets={data.knowledgeAssets.slice(0, 5)} bases={data.knowledgeBases} />
            </Stack>
          </Section>
        </Grid>
        <Grid size={{ xs: 12, lg: 6 }}>
          <Section
            title="发布队列待办"
            action={<Button size="small" startIcon={<ScheduleOutlinedIcon />} onClick={() => openDialog('schedule')}>新建计划</Button>}
          >
            <Stack spacing={1.5}>
              {failedJobs.length > 0 && (
                <Alert severity="error">
                  有发布任务失败，请查看任务消息和外部结果；必要时重新准备发布或新建计划。
                </Alert>
              )}
              <JobsTable data={{ ...data, publishJobs: [...failedJobs, ...activeJobs].slice(0, 6) }} dense />
            </Stack>
          </Section>
        </Grid>
      </Grid>
    </Stack>
  );
}

function KnowledgeView({
  token,
  workspaceId,
  data,
  openDialog,
  onChanged,
}: {
  token: string;
  workspaceId: string;
  data: WorkspaceData;
  openDialog: (dialog: DialogKey) => void;
  onChanged: () => void;
}) {
  const packageViewportRef = useRef<HTMLDivElement | null>(null);
  const [selectedBaseId, setSelectedBaseId] = useState('');
  const [packagePage, setPackagePage] = useState(0);
  const [visiblePackageCount, setVisiblePackageCount] = useState(1);
  const [assetSearch, setAssetSearch] = useState('');
  const [assetFilter, setAssetFilter] = useState<KnowledgeAssetFilter>('all');
  const [selectedAsset, setSelectedAsset] = useState<KnowledgeAsset | null>(null);
  const [selectedAssetIds, setSelectedAssetIds] = useState<string[]>([]);
  const [assetChunks, setAssetChunks] = useState<KnowledgeChunk[]>([]);
  const [assetTasks, setAssetTasks] = useState<KnowledgeProcessingTask[]>([]);
  const [assetDetailLoading, setAssetDetailLoading] = useState(false);
  const [assetDetailError, setAssetDetailError] = useState<string | null>(null);
  const [assetDetailTarget, setAssetDetailTarget] = useState<KnowledgeAssetDetailTarget>('detail');
  const [draggingBase, setDraggingBase] = useState<KnowledgeBase | null>(null);
  const [confirmTrashBase, setConfirmTrashBase] = useState<KnowledgeBase | null>(null);
  const [trashSubmitting, setTrashSubmitting] = useState(false);
  const [trashError, setTrashError] = useState<string | null>(null);
  const [removeConfirm, setRemoveConfirm] = useState<{ assets: KnowledgeAsset[] } | null>(null);
  const [removeSubmitting, setRemoveSubmitting] = useState(false);
  const [removeError, setRemoveError] = useState<string | null>(null);
  const [bulkAssignBaseId, setBulkAssignBaseId] = useState('');
  const [bulkAssignSubmitting, setBulkAssignSubmitting] = useState(false);
  const [bulkAssignError, setBulkAssignError] = useState<string | null>(null);
  const [bulkTrashConfirm, setBulkTrashConfirm] = useState<{ assets: KnowledgeAsset[] } | null>(null);
  const [bulkTrashSubmitting, setBulkTrashSubmitting] = useState(false);
  const [bulkTrashError, setBulkTrashError] = useState<string | null>(null);
  const [trashAssetConfirm, setTrashAssetConfirm] = useState<KnowledgeAsset | null>(null);
  const [trashAssetSubmitting, setTrashAssetSubmitting] = useState(false);
  const [trashAssetError, setTrashAssetError] = useState<string | null>(null);
  const [retryAssetConfirm, setRetryAssetConfirm] = useState<KnowledgeAsset | null>(null);
  const [retryAssetSubmitting, setRetryAssetSubmitting] = useState(false);
  const [retryAssetError, setRetryAssetError] = useState<string | null>(null);
  const [enhanceAssetConfirm, setEnhanceAssetConfirm] = useState<KnowledgeAsset | null>(null);
  const [enhanceAssetSubmitting, setEnhanceAssetSubmitting] = useState(false);
  const [enhanceAssetError, setEnhanceAssetError] = useState<string | null>(null);
  const totalPackagePages = Math.max(1, Math.ceil(data.knowledgeBases.length / visiblePackageCount));
  const packageStart = Math.min(packagePage, totalPackagePages - 1) * visiblePackageCount;
  const visiblePackages = data.knowledgeBases.slice(packageStart, packageStart + visiblePackageCount);
  const filteredAssets = useMemo(() => {
    const keyword = assetSearch.trim().toLowerCase();
    return data.knowledgeAssets.filter((asset) => {
      if (!matchesKnowledgeAssetFilter(asset, assetFilter)) {
        return false;
      }
      if (selectedBaseId && !asset.knowledgeBaseIds.includes(selectedBaseId)) {
        return false;
      }
      if (!keyword) {
        return true;
      }
      return [
        asset.title,
        asset.assetType,
        asset.originalFilename,
        asset.mimeType,
        asset.status,
        asset.aiEnhancementStatus,
        asset.errorMessage,
        knowledgeBaseNames(data.knowledgeBases, asset.knowledgeBaseIds, '未分类'),
      ]
        .join(' ')
        .toLowerCase()
        .includes(keyword);
    });
  }, [assetFilter, assetSearch, data.knowledgeAssets, data.knowledgeBases, selectedBaseId]);
  const selectedAssets = useMemo(
    () => filteredAssets.filter((asset) => selectedAssetIds.includes(asset.id)),
    [filteredAssets, selectedAssetIds],
  );
  const bulkActionSubmitting = bulkAssignSubmitting || bulkTrashSubmitting;
  const knowledgeAssetCounts: Record<KnowledgeAssetFilter, number> = {
    all: data.knowledgeAssets.length,
    ready: countBy(data.knowledgeAssets, (asset) => asset.status === 'ready'),
    processing: countBy(data.knowledgeAssets, isKnowledgeAssetProcessing),
    failed: countBy(data.knowledgeAssets, (asset) => asset.status === 'failed'),
    unassigned: countBy(data.knowledgeAssets, (asset) => asset.knowledgeBaseIds.length === 0),
    enhanceable: countBy(data.knowledgeAssets, isKnowledgeAssetEnhanceable),
    aiFailed: countBy(data.knowledgeAssets, (asset) => asset.aiEnhancementEnabled && asset.aiEnhancementStatus === 'failed'),
  };
  const assignedAssetCount = data.knowledgeAssets.length - knowledgeAssetCounts.unassigned;
  const indexedAssetCount = knowledgeAssetCounts.ready;
  const failedAssetExamples = data.knowledgeAssets.filter((asset) => asset.status === 'failed' || asset.aiEnhancementStatus === 'failed').slice(0, 2);

  useEffect(() => {
    setSelectedAssetIds((current) => current.filter((id) => filteredAssets.some((asset) => asset.id === id)));
  }, [filteredAssets]);

  useEffect(() => {
    setSelectedAssetIds([]);
    setBulkAssignBaseId('');
    setBulkAssignError(null);
    setBulkTrashConfirm(null);
    setBulkTrashError(null);
  }, [selectedBaseId]);
  useEffect(() => {
    const viewport = packageViewportRef.current;
    if (!viewport) {
      return undefined;
    }

    const updateVisibleCount = () => {
      const width = viewport.getBoundingClientRect().width;
      setVisiblePackageCount(Math.max(1, Math.floor((width + knowledgePackageGap) / (knowledgePackageWidth + knowledgePackageGap))));
    };

    updateVisibleCount();
    const observer = new ResizeObserver(updateVisibleCount);
    observer.observe(viewport);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    setPackagePage((value) => Math.min(value, totalPackagePages - 1));
  }, [totalPackagePages]);

  const openAssetDetail = async (asset: KnowledgeAsset, target: KnowledgeAssetDetailTarget = 'detail') => {
    setSelectedAsset(asset);
    setAssetDetailTarget(target);
    setAssetChunks([]);
    setAssetTasks([]);
    setAssetDetailError(null);
    setAssetDetailLoading(true);
    try {
      const [chunks, tasks] = await Promise.all([
        fetchKnowledgeAssetChunks(token, workspaceId, asset.id),
        fetchKnowledgeAssetTasks(token, workspaceId, asset.id),
      ]);
      setAssetChunks(chunks);
      setAssetTasks(tasks);
    } catch (err) {
      setAssetDetailError(err instanceof Error ? err.message : '资产详情加载失败');
    } finally {
      setAssetDetailLoading(false);
    }
  };

  const handleAssetBasesUpdated = (asset: KnowledgeAsset) => {
    setSelectedAsset(asset);
    void openAssetDetail(asset, assetDetailTarget);
    onChanged();
  };

  const removeAssetsFromSelectedBase = async (assets: KnowledgeAsset[]) => {
    if (!selectedBaseId || assets.length === 0) {
      return;
    }
    setRemoveSubmitting(true);
    setRemoveError(null);
    try {
      await Promise.all(
        assets.map((asset) =>
          updateKnowledgeAssetBases(token, workspaceId, asset.id, {
            knowledgeBaseIds: asset.knowledgeBaseIds.filter((id) => id !== selectedBaseId),
          }),
        ),
      );
      setSelectedAssetIds([]);
      setRemoveConfirm(null);
      onChanged();
    } catch (err) {
      setRemoveError(err instanceof Error ? err.message : '移出知识库包失败');
    } finally {
      setRemoveSubmitting(false);
    }
  };

  const assignSelectedAssetsToBase = async () => {
    const targetBaseId = bulkAssignBaseId.trim();
    if (!targetBaseId || selectedAssets.length === 0) {
      return;
    }
    setBulkAssignSubmitting(true);
    setBulkAssignError(null);
    try {
      await Promise.all(
        selectedAssets.map((asset) => {
          const nextKnowledgeBaseIds = asset.knowledgeBaseIds.includes(targetBaseId)
            ? asset.knowledgeBaseIds
            : [...asset.knowledgeBaseIds, targetBaseId];
          return updateKnowledgeAssetBases(token, workspaceId, asset.id, {
            knowledgeBaseIds: nextKnowledgeBaseIds,
          });
        }),
      );
      setSelectedAssetIds([]);
      setBulkAssignBaseId('');
      onChanged();
    } catch (err) {
      setBulkAssignError(err instanceof Error ? err.message : '批量加入知识库包失败');
    } finally {
      setBulkAssignSubmitting(false);
    }
  };

  const moveAssetsToTrash = async (assets: KnowledgeAsset[]) => {
    if (assets.length === 0) {
      return;
    }
    setBulkTrashSubmitting(true);
    setBulkTrashError(null);
    try {
      await Promise.all(assets.map((asset) => trashKnowledgeAsset(token, workspaceId, asset.id)));
      setSelectedAssetIds([]);
      setBulkTrashConfirm(null);
      setBulkAssignBaseId('');
      onChanged();
    } catch (err) {
      setBulkTrashError(err instanceof Error ? err.message : '批量移入回收站失败');
    } finally {
      setBulkTrashSubmitting(false);
    }
  };

  const moveBaseToTrash = async () => {
    if (!confirmTrashBase) {
      return;
    }
    setTrashSubmitting(true);
    setTrashError(null);
    try {
      await trashKnowledgeBase(token, workspaceId, confirmTrashBase.id);
      if (selectedBaseId === confirmTrashBase.id) {
        setSelectedBaseId('');
      }
      setConfirmTrashBase(null);
      onChanged();
    } catch (err) {
      setTrashError(err instanceof Error ? err.message : '移入垃圾箱失败');
    } finally {
      setTrashSubmitting(false);
    }
  };

  const moveAssetToTrash = async () => {
    if (!trashAssetConfirm) {
      return;
    }
    setTrashAssetSubmitting(true);
    setTrashAssetError(null);
    try {
      await trashKnowledgeAsset(token, workspaceId, trashAssetConfirm.id);
      setTrashAssetConfirm(null);
      setSelectedAsset(null);
      onChanged();
    } catch (err) {
      setTrashAssetError(err instanceof Error ? err.message : '知识资产移入垃圾箱失败');
    } finally {
      setTrashAssetSubmitting(false);
    }
  };

  const retryAssetProcessing = async () => {
    if (!retryAssetConfirm) {
      return;
    }
    setRetryAssetSubmitting(true);
    setRetryAssetError(null);
    try {
      await retryKnowledgeAssetProcessing(token, workspaceId, retryAssetConfirm.id);
      setRetryAssetConfirm(null);
      setSelectedAsset(null);
      onChanged();
    } catch (err) {
      setRetryAssetError(err instanceof Error ? err.message : '知识资产重试失败');
    } finally {
      setRetryAssetSubmitting(false);
    }
  };

  const enhanceAsset = async () => {
    if (!enhanceAssetConfirm) {
      return;
    }
    setEnhanceAssetSubmitting(true);
    setEnhanceAssetError(null);
    try {
      await enhanceKnowledgeAsset(token, workspaceId, enhanceAssetConfirm.id);
      setEnhanceAssetConfirm(null);
      setSelectedAsset(null);
      onChanged();
    } catch (err) {
      setEnhanceAssetError(err instanceof Error ? err.message : 'AI 增强任务提交失败');
    } finally {
      setEnhanceAssetSubmitting(false);
    }
  };

  return (
    <>
      <Stack spacing={2.5}>
        <Section
          title="知识库包"
          action={
            <Stack direction="row" spacing={1}>
              <Button size="small" variant={selectedBaseId ? 'outlined' : 'contained'} onClick={() => setSelectedBaseId('')}>
                全部
              </Button>
              <Button size="small" startIcon={<AddIcon />} onClick={() => openDialog('knowledgeBase')} data-tour-id="knowledge-create-base">
                新建包
              </Button>
            </Stack>
          }
        >
          <Stack direction="row" alignItems="center" spacing={{ xs: 0.75, sm: 1.5 }} sx={{ minWidth: 0 }}>
            <IconButton
              aria-label="上一页知识库包"
              disabled={packagePage === 0 || data.knowledgeBases.length === 0}
              onClick={() => setPackagePage((value) => Math.max(0, value - 1))}
              sx={{ flexShrink: 0 }}
            >
              <ChevronLeftIcon />
            </IconButton>
            <Box ref={packageViewportRef} sx={{ flex: 1, minWidth: 0, overflow: 'hidden' }}>
              <Stack direction="row" spacing={1.5} sx={{ minHeight: 148 }}>
                {data.knowledgeBases.length === 0 && (
                  <Paper
                    elevation={0}
                    sx={{
                      width: '100%',
                      minHeight: 148,
                      display: 'flex',
                      alignItems: 'center',
                      border: '1px dashed',
                      borderColor: 'divider',
                      bgcolor: 'action.hover',
                      p: 2,
                    }}
                  >
                    <Typography color="text.secondary">暂无知识库包，请先新建包。</Typography>
                  </Paper>
                )}
                {visiblePackages.map((base) => (
                  <Card
                    key={base.id}
                    draggable
                    onDragStart={(event: React.DragEvent<HTMLDivElement>) => {
                      event.dataTransfer.effectAllowed = 'move';
                      event.dataTransfer.setData('text/plain', base.id);
                      setDraggingBase(base);
                    }}
                    onDragEnd={() => setDraggingBase(null)}
                    onClick={() => setSelectedBaseId((value) => (value === base.id ? '' : base.id))}
                    sx={[
                      {
                        width: knowledgePackageWidth,
                        flex: `0 0 ${knowledgePackageWidth}px`,
                        cursor: 'pointer',
                        border: '1px solid',
                      },
                      selectedSurfaceSx(selectedBaseId === base.id),
                    ]}
                  >
                    <CardContent sx={{ minHeight: 148 }}>
                      <Stack spacing={1.25} sx={{ height: '100%' }}>
                        <Stack direction="row" justifyContent="space-between" spacing={1} alignItems="flex-start">
                          <Typography variant="h3" sx={{ overflowWrap: 'anywhere' }}>{base.name}</Typography>
                          <Stack direction="row" spacing={0.5} alignItems="center" sx={{ flexShrink: 0 }}>
                            <Chip label={`${base.itemCount} 条`} size="small" color={selectedBaseId === base.id ? 'primary' : 'info'} />
                            <Tooltip title="移入垃圾箱">
                              <IconButton
                                size="small"
                                color="error"
                                aria-label={`移除 ${base.name}`}
                                onClick={(event) => {
                                  event.stopPropagation();
                                  setConfirmTrashBase(base);
                                  setTrashError(null);
                                }}
                              >
                                <DeleteOutlineIcon fontSize="small" />
                              </IconButton>
                            </Tooltip>
                          </Stack>
                        </Stack>
                        <Typography
                          color="text.secondary"
                          sx={{
                            minHeight: 44,
                            overflowWrap: 'anywhere',
                            display: '-webkit-box',
                            WebkitBoxOrient: 'vertical',
                            WebkitLineClamp: 2,
                            overflow: 'hidden',
                          }}
                        >
                          {base.description || '暂无说明'}
                        </Typography>
                        <Typography variant="body2" color="text.secondary" sx={{ mt: 'auto' }}>
                          更新于 {formatDate(base.updatedAt)}
                        </Typography>
                      </Stack>
                    </CardContent>
                  </Card>
                ))}
              </Stack>
            </Box>
            <IconButton
              aria-label="下一页知识库包"
              disabled={packagePage >= totalPackagePages - 1 || data.knowledgeBases.length === 0}
              onClick={() => setPackagePage((value) => Math.min(totalPackagePages - 1, value + 1))}
              sx={{ flexShrink: 0 }}
            >
              <ChevronRightIcon />
            </IconButton>
          </Stack>
        </Section>

        <Section
          title="知识资产"
          action={
            <Button startIcon={<AddIcon />} variant="contained" onClick={() => openDialog('knowledgeAsset')} data-tour-id="knowledge-create-asset">
              上传/创建资产
            </Button>
          }
        >
          <Stack spacing={2}>
            <SummaryGrid
              items={[
                {
                  label: '资产健康度',
                  value: percentageLabel(knowledgeAssetCounts.ready, data.knowledgeAssets.length),
                  helper: `${knowledgeAssetCounts.ready}/${data.knowledgeAssets.length} 个资产可用`,
                  tone: knowledgeAssetCounts.failed > 0 ? 'warning' : knowledgeAssetCounts.ready > 0 ? 'success' : 'default',
                  selected: assetFilter === 'ready',
                  onClick: () => setAssetFilter('ready'),
                },
                {
                  label: '索引覆盖',
                  value: percentageLabel(indexedAssetCount, data.knowledgeAssets.length),
                  helper: `${assignedAssetCount} 个资产已归类，${knowledgeAssetCounts.unassigned} 个未归类`,
                  tone: knowledgeAssetCounts.unassigned > 0 ? 'warning' : 'info',
                  selected: assetFilter === 'unassigned',
                  onClick: () => setAssetFilter(knowledgeAssetCounts.unassigned > 0 ? 'unassigned' : 'ready'),
                },
                {
                  label: '解析失败',
                  value: knowledgeAssetCounts.failed,
                  helper: knowledgeAssetCounts.failed > 0 ? '查看错误并重试解析' : '当前无失败解析',
                  tone: knowledgeAssetCounts.failed > 0 ? 'error' : 'success',
                  selected: assetFilter === 'failed',
                  onClick: () => setAssetFilter('failed'),
                },
                {
                  label: 'AI 增强入口',
                  value: knowledgeAssetCounts.enhanceable,
                  helper: knowledgeAssetCounts.aiFailed > 0 ? `${knowledgeAssetCounts.aiFailed} 个增强失败` : '可对 ready 资产做增强',
                  tone: knowledgeAssetCounts.aiFailed > 0 ? 'warning' : 'default',
                  selected: assetFilter === 'enhanceable',
                  onClick: () => setAssetFilter('enhanceable'),
                },
              ]}
            />
            <Alert severity={knowledgeAssetCounts.failed > 0 || knowledgeAssetCounts.aiFailed > 0 ? 'warning' : 'info'}>
              {knowledgeAssetCounts.failed > 0 || knowledgeAssetCounts.aiFailed > 0
                ? `发现 ${knowledgeAssetCounts.failed + knowledgeAssetCounts.aiFailed} 个需要诊断的资产。可用下方筛选定位失败项，再使用表格中的重试、AI 增强或查看片段动作。`
                : '支持 Word、文本、PDF、图片资产。图片和 PDF 使用 AI 视觉 OCR 解析，仅付费订阅可用；非付费订阅上传后会解析失败。'}
            </Alert>
            {failedAssetExamples.length > 0 && (
              <Stack spacing={1}>
                {failedAssetExamples.map((asset) => (
                  <Paper key={asset.id} variant="outlined" sx={{ p: 1.25 }}>
                    <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} justifyContent="space-between" sx={{ minWidth: 0 }}>
                      <Box sx={{ minWidth: 0 }}>
                        <Typography fontWeight={700} sx={{ overflowWrap: 'anywhere' }}>
                          {asset.title}
                        </Typography>
                        <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
                          {asset.errorMessage || 'AI 增强或解析任务失败，请打开详情查看处理任务。'}
                        </Typography>
                      </Box>
                      <Button size="small" onClick={() => void openAssetDetail(asset, 'tips')} sx={{ flexShrink: 0 }}>
                        查看诊断
                      </Button>
                    </Stack>
                  </Paper>
                ))}
              </Stack>
            )}
            <FilterChipBar<KnowledgeAssetFilter>
              value={assetFilter}
              options={['all', 'ready', 'processing', 'failed', 'unassigned', 'enhanceable', 'aiFailed']}
              labels={knowledgeAssetFilterLabels}
              counts={knowledgeAssetCounts}
              onChange={setAssetFilter}
            />
            <Stack direction={{ xs: 'column', md: 'row' }} spacing={1.5} alignItems={{ xs: 'stretch', md: 'center' }}>
              <TextField
                size="small"
                label="检索资产"
                value={assetSearch}
                onChange={(event) => setAssetSearch(event.target.value)}
                fullWidth
              />
              {assetFilter !== 'all' && (
                <Chip
                  label={`状态：${knowledgeAssetFilterLabels[assetFilter]}`}
                  onDelete={() => setAssetFilter('all')}
                  color="primary"
                  variant="outlined"
                />
              )}
              {selectedBaseId && (
                <Chip
                  label={`筛选：${knowledgeBaseName(data.knowledgeBases, selectedBaseId)}`}
                  onDelete={() => setSelectedBaseId('')}
                  color="primary"
                />
              )}
              <Typography color="text.secondary" sx={{ whiteSpace: 'nowrap' }}>
                {filteredAssets.length} 个
              </Typography>
              {selectedBaseId && (
                <Button
                  color="warning"
                  variant="outlined"
                  disabled={selectedAssetIds.length === 0}
                  onClick={() => {
                    const assets = filteredAssets.filter((asset) => selectedAssetIds.includes(asset.id));
                    setRemoveError(null);
                    setRemoveConfirm({ assets });
                  }}
                >
                  批量移出包
                </Button>
              )}
              <Button
                color="error"
                variant="outlined"
                disabled={selectedAssets.length === 0 || bulkActionSubmitting}
                onClick={() => {
                  if (selectedAssets.length === 0) {
                    return;
                  }
                  setBulkTrashError(null);
                  setBulkTrashConfirm({ assets: selectedAssets });
                }}
              >
                {selectedAssets.length > 1 ? '批量删除' : '删除选中'}
              </Button>
            </Stack>
            {selectedAssetIds.length > 0 && (
              <Box
                sx={{
                  border: '1px solid',
                  borderColor: bulkAssignError ? 'error.light' : 'divider',
                  bgcolor: bulkAssignError ? 'rgba(211, 47, 47, 0.08)' : 'action.hover',
                  borderRadius: 1,
                  px: 1.5,
                  py: 1.25,
                }}
              >
                <Stack direction={{ xs: 'column', md: 'row' }} spacing={1.25} alignItems={{ xs: 'stretch', md: 'center' }}>
                  <Typography fontWeight={700} sx={{ whiteSpace: 'nowrap' }}>
                    已选择 {selectedAssets.length} 个资产
                  </Typography>
                  <FormControl size="small" sx={{ minWidth: { xs: '100%', md: 240 } }} disabled={bulkActionSubmitting || data.knowledgeBases.length === 0}>
                    <InputLabel>目标知识库包</InputLabel>
                    <Select
                      label="目标知识库包"
                      value={bulkAssignBaseId}
                      onChange={(event) => {
                        setBulkAssignBaseId(String(event.target.value));
                        setBulkAssignError(null);
                      }}
                    >
                      {data.knowledgeBases.map((base) => (
                        <MenuItem key={base.id} value={base.id}>
                          {base.name}
                        </MenuItem>
                      ))}
                    </Select>
                  </FormControl>
                  <Button
                    variant="contained"
                    startIcon={bulkAssignSubmitting ? <CircularProgress color="inherit" size={16} /> : <DriveFileMoveOutlinedIcon />}
                    disabled={bulkActionSubmitting || !bulkAssignBaseId || data.knowledgeBases.length === 0}
                    onClick={() => void assignSelectedAssetsToBase()}
                    sx={{ whiteSpace: 'nowrap' }}
                  >
                    加入知识库包
                  </Button>
                  <Button
                    color="error"
                    variant="outlined"
                    startIcon={<DeleteOutlineIcon />}
                    disabled={bulkActionSubmitting || selectedAssets.length === 0}
                    onClick={() => {
                      setBulkTrashError(null);
                      setBulkTrashConfirm({ assets: selectedAssets });
                    }}
                    sx={{ whiteSpace: 'nowrap' }}
                  >
                    移入回收站
                  </Button>
                  <Button
                    variant="text"
                    disabled={bulkActionSubmitting}
                    onClick={() => {
                      setSelectedAssetIds([]);
                      setBulkAssignBaseId('');
                      setBulkAssignError(null);
                      setBulkTrashError(null);
                    }}
                    sx={{ whiteSpace: 'nowrap' }}
                  >
                    取消选择
                  </Button>
                  {bulkAssignError && (
                    <Typography color="error" variant="body2" sx={{ overflowWrap: 'anywhere' }}>
                      {bulkAssignError}
                    </Typography>
                  )}
                </Stack>
              </Box>
            )}
            <KnowledgeAssetsTable
              assets={filteredAssets}
              bases={data.knowledgeBases}
              onOpenAsset={openAssetDetail}
              selectedIds={selectedAssetIds}
              onSelectedIdsChange={setSelectedAssetIds}
              onRemoveFromBase={
                selectedBaseId
                  ? (asset) => {
                      setRemoveError(null);
                      setRemoveConfirm({ assets: [asset] });
                    }
                  : undefined
              }
              onRetryAsset={(asset) => {
                setRetryAssetError(null);
                setRetryAssetConfirm(asset);
              }}
              onEnhanceAsset={(asset) => {
                setEnhanceAssetError(null);
                setEnhanceAssetConfirm(asset);
              }}
              onTrashAsset={(asset) => {
                setTrashAssetError(null);
                setTrashAssetConfirm(asset);
              }}
            />
          </Stack>
        </Section>
      </Stack>
      {draggingBase && (
        <Box
          onDragOver={(event) => {
            event.preventDefault();
            event.dataTransfer.dropEffect = 'move';
          }}
          onDrop={(event) => {
            event.preventDefault();
            setConfirmTrashBase(draggingBase);
            setDraggingBase(null);
            setTrashError(null);
          }}
          sx={{
            position: 'fixed',
            inset: 0,
            zIndex: (theme) => theme.zIndex.modal - 1,
            bgcolor: 'rgba(16, 24, 20, 0.24)',
            display: 'flex',
            alignItems: 'flex-end',
            justifyContent: 'center',
            p: { xs: 2, md: 4 },
            pointerEvents: 'auto',
          }}
        >
          <Paper
            elevation={8}
            sx={{
              width: 'min(520px, 100%)',
              minHeight: 112,
              display: 'grid',
              placeItems: 'center',
              border: '2px dashed',
              borderColor: 'error.main',
              bgcolor: 'background.paper',
              color: 'error.main',
              p: 2,
            }}
          >
            <Stack spacing={0.75} alignItems="center">
              <DeleteOutlineIcon />
              <Typography fontWeight={800}>拖到这里移入垃圾箱</Typography>
              <Typography variant="body2" color="text.secondary">
                30 天内可在顶部垃圾箱恢复。
              </Typography>
            </Stack>
          </Paper>
        </Box>
      )}
      <Dialog open={Boolean(confirmTrashBase)} onClose={trashSubmitting ? undefined : () => setConfirmTrashBase(null)} maxWidth="xs" fullWidth>
        <DialogTitle>移入垃圾箱</DialogTitle>
        <DialogContent>
          <Stack spacing={1.5} sx={{ pt: 1 }}>
            {trashError && <Alert severity="error">{trashError}</Alert>}
            <Typography>
              确认将「{confirmTrashBase?.name}」移入垃圾箱？30 天内可以在顶部垃圾箱恢复。
            </Typography>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setConfirmTrashBase(null)} disabled={trashSubmitting}>
            取消
          </Button>
          <Button color="error" variant="contained" onClick={moveBaseToTrash} disabled={trashSubmitting}>
            {trashSubmitting ? '处理中' : '移入垃圾箱'}
          </Button>
        </DialogActions>
      </Dialog>
      <Dialog open={Boolean(removeConfirm)} onClose={removeSubmitting ? undefined : () => setRemoveConfirm(null)} maxWidth="xs" fullWidth>
        <DialogTitle>移出当前知识库包</DialogTitle>
        <DialogContent>
          <Stack spacing={1.5} sx={{ pt: 1 }}>
            {removeError && <Alert severity="error">{removeError}</Alert>}
            <Typography>
              确认将 {removeConfirm?.assets.length ?? 0} 个知识资产从「{knowledgeBaseName(data.knowledgeBases, selectedBaseId)}」移出？
            </Typography>
            <Typography variant="body2" color="text.secondary">
              资产本身不会删除，只是不再归属于当前知识库包。
            </Typography>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setRemoveConfirm(null)} disabled={removeSubmitting}>
            取消
          </Button>
          <Button
            color="warning"
            variant="contained"
            onClick={() => removeConfirm && void removeAssetsFromSelectedBase(removeConfirm.assets)}
            disabled={removeSubmitting}
          >
            {removeSubmitting ? '处理中' : '确认移出'}
          </Button>
        </DialogActions>
      </Dialog>
      <Dialog open={Boolean(trashAssetConfirm)} onClose={trashAssetSubmitting ? undefined : () => setTrashAssetConfirm(null)} maxWidth="xs" fullWidth>
        <DialogTitle>删除知识资产</DialogTitle>
        <DialogContent>
          <Stack spacing={1.5} sx={{ pt: 1 }}>
            {trashAssetError && <Alert severity="error">{trashAssetError}</Alert>}
            <Typography>
              确认将「{trashAssetConfirm?.title}」移入垃圾箱？30 天内可以在顶部垃圾箱恢复。
            </Typography>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setTrashAssetConfirm(null)} disabled={trashAssetSubmitting}>
            取消
          </Button>
          <Button color="error" variant="contained" onClick={moveAssetToTrash} disabled={trashAssetSubmitting}>
            {trashAssetSubmitting ? '处理中' : '移入垃圾箱'}
          </Button>
        </DialogActions>
      </Dialog>
      <Dialog open={Boolean(bulkTrashConfirm)} onClose={bulkTrashSubmitting ? undefined : () => setBulkTrashConfirm(null)} maxWidth="xs" fullWidth>
        <DialogTitle>批量删除知识资产</DialogTitle>
        <DialogContent>
          <Stack spacing={1.5} sx={{ pt: 1 }}>
            {bulkTrashError && <Alert severity="error">{bulkTrashError}</Alert>}
            <Typography>
              确认将 {bulkTrashConfirm?.assets.length ?? 0} 个知识资产移入回收站？30 天内可以在顶部垃圾箱恢复。
            </Typography>
            <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
              {(bulkTrashConfirm?.assets ?? []).slice(0, 3).map((asset) => `「${asset.title}」`).join('、')}
              {(bulkTrashConfirm?.assets.length ?? 0) > 3 ? ' 等资产' : ''}
            </Typography>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setBulkTrashConfirm(null)} disabled={bulkTrashSubmitting}>
            取消
          </Button>
          <Button
            color="error"
            variant="contained"
            onClick={() => bulkTrashConfirm && void moveAssetsToTrash(bulkTrashConfirm.assets)}
            disabled={bulkTrashSubmitting}
          >
            {bulkTrashSubmitting ? '处理中' : '移入回收站'}
          </Button>
        </DialogActions>
      </Dialog>
      <Dialog open={Boolean(retryAssetConfirm)} onClose={retryAssetSubmitting ? undefined : () => setRetryAssetConfirm(null)} maxWidth="xs" fullWidth>
        <DialogTitle>重试知识资产</DialogTitle>
        <DialogContent>
          <Stack spacing={1.5} sx={{ pt: 1 }}>
            {retryAssetError && <Alert severity="error">{retryAssetError}</Alert>}
            <Typography>
              确认重新解析并拆分「{retryAssetConfirm?.title}」？现有片段会被清空后重新生成。
            </Typography>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setRetryAssetConfirm(null)} disabled={retryAssetSubmitting}>
            取消
          </Button>
          <Button variant="contained" onClick={retryAssetProcessing} disabled={retryAssetSubmitting}>
            {retryAssetSubmitting ? '处理中' : '确认重试'}
          </Button>
        </DialogActions>
      </Dialog>
      <Dialog open={Boolean(enhanceAssetConfirm)} onClose={enhanceAssetSubmitting ? undefined : () => setEnhanceAssetConfirm(null)} maxWidth="xs" fullWidth>
        <DialogTitle>AI 增强知识资产</DialogTitle>
        <DialogContent>
          <Stack spacing={1.5} sx={{ pt: 1 }}>
            {enhanceAssetError && <Alert severity="error">{enhanceAssetError}</Alert>}
            <Typography>
              确认对「{enhanceAssetConfirm?.title}」应用 AI 增强？增强成功后会替换当前知识片段；失败时保留现有片段。
            </Typography>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEnhanceAssetConfirm(null)} disabled={enhanceAssetSubmitting}>
            取消
          </Button>
          <Button variant="contained" onClick={enhanceAsset} disabled={enhanceAssetSubmitting}>
            {enhanceAssetSubmitting ? '提交中' : '开始增强'}
          </Button>
        </DialogActions>
      </Dialog>
      <KnowledgeAssetDetailDialog
        token={token}
        workspaceId={workspaceId}
        asset={selectedAsset}
        bases={data.knowledgeBases}
        chunks={assetChunks}
        tasks={assetTasks}
        focusTarget={assetDetailTarget}
        loading={assetDetailLoading}
        error={assetDetailError}
        onBasesUpdated={handleAssetBasesUpdated}
        onRetryAsset={(asset) => {
          setRetryAssetError(null);
          setRetryAssetConfirm(asset);
        }}
        onEnhanceAsset={(asset) => {
          setEnhanceAssetError(null);
          setEnhanceAssetConfirm(asset);
        }}
        onTrashAsset={(asset) => {
          setTrashAssetError(null);
          setTrashAssetConfirm(asset);
        }}
        onClose={() => setSelectedAsset(null)}
      />
    </>
  );
}

function KnowledgeAssetDetailDialog({
  token,
  workspaceId,
  asset,
  bases,
  chunks,
  tasks,
  focusTarget,
  loading,
  error,
  onBasesUpdated,
  onRetryAsset,
  onEnhanceAsset,
  onTrashAsset,
  onClose,
}: {
  token: string;
  workspaceId: string;
  asset: KnowledgeAsset | null;
  bases: KnowledgeBase[];
  chunks: KnowledgeChunk[];
  tasks: KnowledgeProcessingTask[];
  focusTarget: KnowledgeAssetDetailTarget;
  loading: boolean;
  error: string | null;
  onBasesUpdated: (asset: KnowledgeAsset) => void;
  onRetryAsset: (asset: KnowledgeAsset) => void;
  onEnhanceAsset: (asset: KnowledgeAsset) => void;
  onTrashAsset: (asset: KnowledgeAsset) => void;
  onClose: () => void;
}) {
  const [knowledgeBaseIds, setKnowledgeBaseIds] = useState<string[]>([]);
  const [savingBases, setSavingBases] = useState(false);
  const [baseError, setBaseError] = useState<string | null>(null);
  const tipsRef = useRef<HTMLDivElement | null>(null);
  const chunksRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (asset) {
      setKnowledgeBaseIds(asset.knowledgeBaseIds ?? []);
      setBaseError(null);
    }
  }, [asset]);

  const saveBases = async () => {
    if (!asset) {
      return;
    }
    setSavingBases(true);
    setBaseError(null);
    try {
      const updatedAsset = await updateKnowledgeAssetBases(token, workspaceId, asset.id, { knowledgeBaseIds });
      onBasesUpdated(updatedAsset);
    } catch (err) {
      setBaseError(err instanceof Error ? err.message : '知识资产分类保存失败');
    } finally {
      setSavingBases(false);
    }
  };

  const basesChanged = Boolean(asset) && knowledgeBaseIds.join('|') !== (asset?.knowledgeBaseIds ?? []).join('|');
  const aiStatus = asset?.aiEnhancementStatus || (asset?.aiEnhancementEnabled ? 'pending' : 'disabled');
  const aiEnhancementRunning = Boolean(asset?.aiEnhancementEnabled && (aiStatus === 'pending' || aiStatus === 'processing'));
  const canEnhanceAsset = Boolean(
    asset &&
      asset.status === 'ready' &&
      !aiEnhancementRunning &&
      (!asset.aiEnhancementEnabled || aiStatus === 'disabled' || aiStatus === 'failed' || aiStatus === 'skipped'),
  );

  useEffect(() => {
    if (!asset || loading) {
      return;
    }
    const targetRef = focusTarget === 'chunks' ? chunksRef : focusTarget === 'tips' ? tipsRef : null;
    if (!targetRef?.current) {
      return;
    }
    window.setTimeout(() => {
      targetRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }, 80);
  }, [asset, focusTarget, loading]);

  return (
    <Dialog open={Boolean(asset)} onClose={loading || savingBases ? undefined : onClose} fullWidth maxWidth="md">
      <DialogTitle>{asset?.title ?? '知识资产详情'}</DialogTitle>
      <DialogContent>
        <Stack spacing={2} sx={{ pt: 1 }}>
          {error && <Alert severity="error">{error}</Alert>}
          {baseError && <Alert severity="error">{baseError}</Alert>}
          {asset && (
            <Grid container spacing={1.5}>
              <Grid size={{ xs: 12, sm: 6 }}>
                <DetailInfoRow label="状态">
                  <StatusChip option={statusChipOption(asset.status, knowledgeAssetStatusMap)} />
                </DetailInfoRow>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <InfoRow label="进度" value={`${asset.progress}%`} />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <DetailInfoRow label="AI 增强">
                  <StatusChip
                    option={
                      asset.aiEnhancementEnabled
                        ? statusChipOption(asset.aiEnhancementStatus, aiEnhancementStatusMap)
                        : aiEnhancementStatusMap.disabled
                    }
                  />
                </DetailInfoRow>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <InfoRow label="更新时间" value={formatDate(asset.updatedAt)} />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <InfoRow label="文件" value={asset.originalFilename || asset.mimeType || asset.assetType || '文本资产'} />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <FormControl fullWidth disabled={savingBases || bases.length === 0}>
                  <InputLabel shrink>知识库包分类</InputLabel>
                  <Select
                    multiple
                    displayEmpty
                    label="知识库包分类"
                    value={knowledgeBaseIds}
                    onChange={(event) => {
                      const value = event.target.value;
                      setKnowledgeBaseIds(typeof value === 'string' ? value.split(',') : value);
                    }}
                    renderValue={(selected) => knowledgeBaseNames(bases, selected, '未分类资产')}
                  >
                    {bases.map((base) => (
                      <MenuItem key={base.id} value={base.id}>
                        <Checkbox checked={knowledgeBaseIds.includes(base.id)} />
                        <ListItemText primary={base.name} />
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              {asset.errorMessage && (
                <Grid size={{ xs: 12 }}>
                  <Alert severity="error">{asset.errorMessage}</Alert>
                </Grid>
              )}
            </Grid>
          )}
          {loading ? (
            <Stack direction="row" spacing={1.5} alignItems="center">
              <CircularProgress size={18} />
              <Typography color="text.secondary">正在加载资产处理详情</Typography>
            </Stack>
          ) : (
            <>
              <Divider />
              <Box ref={tipsRef}>
                <Typography fontWeight={700} sx={{ mb: 1 }}>
                  处理任务
                </Typography>
                <Stack spacing={1}>
                  {tasks.length === 0 && <Typography color="text.secondary">暂无处理任务记录</Typography>}
                  {tasks.map((task) => (
                    <Paper key={task.id} variant="outlined" sx={{ p: 1.5 }}>
                      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} justifyContent="space-between">
                        <Typography fontWeight={700}>{taskTypeLabel(task.taskType)}</Typography>
                        <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
                          <StatusChip option={statusChipOption(task.status, knowledgeTaskStatusMap)} />
                          <Typography variant="body2" color="text.secondary">
                            {task.progress}%
                          </Typography>
                        </Stack>
                      </Stack>
                      {task.errorMessage && (
                        <Typography variant="body2" color="error" sx={{ mt: 1, overflowWrap: 'anywhere' }}>
                          {task.errorMessage}
                        </Typography>
                      )}
                    </Paper>
                  ))}
                </Stack>
              </Box>
              <Box ref={chunksRef}>
                <Typography fontWeight={700} sx={{ mb: 1 }}>
                  知识片段
                </Typography>
                <Stack spacing={1}>
                  {chunks.length === 0 && <Typography color="text.secondary">暂无可用片段</Typography>}
                  {chunks.slice(0, 8).map((chunk) => (
                    <Paper key={chunk.id} variant="outlined" sx={{ p: 1.5 }}>
                      <Stack spacing={0.75}>
                        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} justifyContent="space-between">
                          <Typography fontWeight={700} sx={{ overflowWrap: 'anywhere' }}>
                            {chunk.title || `片段 ${chunk.chunkIndex + 1}`}
                          </Typography>
                          <StatusChip option={statusChipOption(chunk.embeddingStatus, embeddingStatusMap)} />
                        </Stack>
                        <Typography
                          variant="body2"
                          color="text.secondary"
                          sx={{
                            overflowWrap: 'anywhere',
                            display: '-webkit-box',
                            WebkitBoxOrient: 'vertical',
                            WebkitLineClamp: 3,
                            overflow: 'hidden',
                          }}
                        >
                          {chunk.summary || chunk.content}
                        </Typography>
                      </Stack>
                    </Paper>
                  ))}
                </Stack>
              </Box>
            </>
          )}
        </Stack>
      </DialogContent>
      <DialogActions>
        {asset && (
          <Button color="error" onClick={() => onTrashAsset(asset)} disabled={loading || savingBases}>
            删除
          </Button>
        )}
        {asset && asset.status === 'failed' && (
          <Button onClick={() => onRetryAsset(asset)} disabled={loading || savingBases}>
            重试
          </Button>
        )}
        {asset && (
          <VIPFeatureButton
            onClick={() => onEnhanceAsset(asset)}
            disabled={loading || savingBases || !canEnhanceAsset}
            selected={canEnhanceAsset}
            animateHighlight={canEnhanceAsset}
          >
            AI 增强
          </VIPFeatureButton>
        )}
        <Button onClick={onClose} disabled={loading || savingBases}>
          关闭
        </Button>
        <Button onClick={saveBases} disabled={loading || savingBases || !basesChanged} variant="contained">
          {savingBases ? '保存中' : '保存分类'}
        </Button>
      </DialogActions>
    </Dialog>
  );
}

function AccountsView({
  token,
  workspaceId,
  data,
  openDialog,
  onChanged,
  onLoginMediaAccount,
}: {
  token: string;
  workspaceId: string;
  data: WorkspaceData;
  openDialog: (dialog: DialogKey) => void;
  onChanged: () => void;
  onLoginMediaAccount: (accountId: string) => void;
}) {
  const [deleteTarget, setDeleteTarget] = useState<WorkspaceData['mediaAccounts'][number] | null>(null);
  const [deleteError, setDeleteError] = useState('');
  const [deletingAccount, setDeletingAccount] = useState(false);
  const connectedAccounts = countBy(data.mediaAccounts, (account) => account.status === 'connected');
  const accountsNeedAuth = data.mediaAccounts.filter(accountRequiresAuthorization);
  const warningAccounts = data.mediaAccounts.filter(accountHasHealthWarning);
  const matrixReadyAccounts = countBy(
    data.mediaAccounts,
    (account) => Boolean(account.lastProfileSyncedAt || account.lastMetricsSyncedAt || account.lastSyncStatus === 'succeeded') || matrixMetadataCount(account) > 0,
  );
  const loginTarget = accountsNeedAuth[0] ?? warningAccounts.find((account) => account.status !== 'connected');

  const requestDeleteAccount = (account: WorkspaceData['mediaAccounts'][number]) => {
    setDeleteError('');
    setDeleteTarget(account);
  };

  const closeDeleteDialog = () => {
    if (deletingAccount) {
      return;
    }
    setDeleteTarget(null);
    setDeleteError('');
  };

  const confirmDeleteAccount = async () => {
    if (!deleteTarget) {
      return;
    }
    setDeletingAccount(true);
    setDeleteError('');
    try {
      await deleteMediaAccount(token, workspaceId, deleteTarget.id);
      setDeleteTarget(null);
      onChanged();
    } catch (error) {
      setDeleteError(error instanceof Error ? error.message : '媒体账号删除失败');
    } finally {
      setDeletingAccount(false);
    }
  };

  return (
    <>
      <Stack spacing={2.5}>
        <Section
          title="账号运营状态"
          action={
            <Button startIcon={<AddIcon />} variant="contained" onClick={() => openDialog('mediaAccount')} data-tour-id="media-bind-account">
              绑定账号
            </Button>
          }
        >
          <Stack spacing={2}>
            <SummaryGrid
              items={[
                {
                  label: '已连接账号',
                  value: connectedAccounts,
                  helper: `${data.mediaAccounts.length} 个账号资产`,
                  tone: connectedAccounts > 0 ? 'success' : 'default',
                },
                {
                  label: '待授权',
                  value: accountsNeedAuth.length,
                  helper: accountsNeedAuth.length > 0 ? '需要登录绑定或重新授权' : '授权状态正常',
                  tone: accountsNeedAuth.length > 0 ? 'warning' : 'success',
                },
                {
                  label: '健康告警',
                  value: warningAccounts.length,
                  helper: warningAccounts.length > 0 ? '查看健康备注和同步消息' : '暂无健康告警',
                  tone: warningAccounts.length > 0 ? 'error' : 'success',
                },
                {
                  label: '矩阵资料',
                  value: matrixReadyAccounts,
                  helper: '有身份或指标回流记录的账号',
                  tone: matrixReadyAccounts > 0 ? 'info' : 'default',
                },
              ]}
            />
            <Grid container spacing={1.5}>
              <Grid size={{ xs: 12, md: 4 }}>
                <OperationActionCard
                  icon={<LoginOutlinedIcon />}
                  title="绑定新账号"
                  status={data.mediaPlatforms.length > 0 ? `${data.mediaPlatforms.length} 个平台可配置` : '暂无可用平台'}
                  description="新增个人或工作区账号，后续发布计划会从这里选择媒体账号。"
                  actionLabel="绑定账号"
                  onAction={() => openDialog('mediaAccount')}
                  disabled={data.mediaPlatforms.length === 0}
                />
              </Grid>
              <Grid size={{ xs: 12, md: 4 }}>
                <OperationActionCard
                  icon={<AssignmentTurnedInOutlinedIcon />}
                  title="重新授权"
                  status={loginTarget ? `${loginTarget.name} 需要处理` : '当前无需重新授权'}
                  description="二维码或手机号登录状态异常时，重新进入平台授权流程。"
                  tone={loginTarget ? 'warning' : 'success'}
                  actionLabel="进入授权"
                  onAction={() => loginTarget && onLoginMediaAccount(loginTarget.id)}
                  disabled={!loginTarget}
                />
              </Grid>
              <Grid size={{ xs: 12, md: 4 }}>
                <OperationActionCard
                  icon={<CloudSyncOutlinedIcon />}
                  title="同步矩阵资料"
                  status={matrixReadyAccounts > 0 ? `${matrixReadyAccounts} 个账号已有回流` : '等待账号元数据回流'}
                  description="账号表展示最新同步状态；媒体矩阵页负责查看粉丝快照、内容指标和回流结果。"
                  tone={matrixReadyAccounts > 0 ? 'info' : 'default'}
                  actionLabel="查看账号表"
                  onAction={() => document.getElementById('media-accounts-table')?.scrollIntoView({ behavior: 'smooth', block: 'start' })}
                />
              </Grid>
            </Grid>
          </Stack>
        </Section>
        <Section
          title="媒体平台能力"
          action={
            <Chip size="small" label={`${data.mediaPlatforms.filter((platform) => platform.enabled).length} 个启用平台`} color="info" />
          }
        >
          <MediaPlatformTable platforms={data.mediaPlatforms} />
        </Section>
        <Section title="已绑定媒体账号">
          <Stack spacing={1.5} id="media-accounts-table">
            {warningAccounts.length > 0 && (
              <Alert severity="warning">
                有账号存在健康备注或同步异常。请优先查看表格中的登录状态、检查时间和账号备注，再按需重新授权。
              </Alert>
            )}
            <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
              {data.mediaAccounts.slice(0, 6).map((account) => (
                <Chip
                  key={account.id}
                  label={`${account.name} / ${mediaAccountStatusLabel(account.status)}`}
                  color={mediaAccountStatusColor(account.status)}
                  variant={account.status === 'connected' ? 'filled' : 'outlined'}
                />
              ))}
              {data.mediaAccounts.length === 0 && <Chip label="暂无账号" variant="outlined" />}
            </Stack>
            <MediaAccountsTable accounts={data.mediaAccounts} platforms={data.mediaPlatforms} onLogin={onLoginMediaAccount} onDelete={requestDeleteAccount} />
          </Stack>
        </Section>
      </Stack>
      <Dialog open={Boolean(deleteTarget)} onClose={closeDeleteDialog} fullWidth maxWidth="xs">
        <DialogTitle>删除媒体账号</DialogTitle>
        <DialogContent>
          <Stack spacing={1.5} sx={{ pt: 0.5 }}>
            <Typography variant="body2" color="text.secondary">
              删除后会移除账号绑定资料、登录会话和矩阵回流记录。已有发布计划或发布任务引用的账号不能删除。
            </Typography>
            {deleteTarget && (
              <Alert severity="warning">
                将删除账号：{deleteTarget.name}
              </Alert>
            )}
            {deleteError && <Alert severity="error">{deleteError}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={closeDeleteDialog} disabled={deletingAccount}>
            取消
          </Button>
          <Button color="error" variant="contained" onClick={confirmDeleteAccount} disabled={deletingAccount} startIcon={<DeleteOutlineIcon />}>
            {deletingAccount ? '删除中' : '确认删除'}
          </Button>
        </DialogActions>
      </Dialog>
    </>
  );
}

function GenerateView({
  token,
  workspaceId,
  data,
  openDialog,
  onChanged,
  onPreparePublish,
}: {
  token: string;
  workspaceId: string;
  data: WorkspaceData;
  openDialog: (dialog: DialogKey) => void;
  onChanged: () => void;
  onPreparePublish: (contentId: string) => void;
}) {
  const [activeTab, setActiveTab] = useState<CreateTab>('ideas');
  const [contentFilter, setContentFilter] = useState<ContentFilter>('all');
  const [selectedContent, setSelectedContent] = useState<Content | null>(null);
  const generatedContents = data.contents.filter((item) => item.source !== 'manual');
  const manualContents = data.contents.filter((item) => item.source === 'manual');
  const filteredContents = data.contents.filter((content) => matchesContentFilter(content, contentFilter));
  const contentCounts: Record<ContentFilter, number> = {
    all: data.contents.length,
    draft: countBy(data.contents, (content) => content.status === 'draft'),
    review: countBy(data.contents, (content) => content.status === 'review'),
    approved: countBy(data.contents, (content) => content.status === 'approved'),
    scheduled: countBy(data.contents, (content) => content.status === 'scheduled'),
    published: countBy(data.contents, (content) => content.status === 'published'),
    failed: countBy(data.contents, (content) => content.status === 'failed'),
    archived: countBy(data.contents, (content) => content.status === 'archived'),
    manual: manualContents.length,
    ai: generatedContents.length,
  };
  const readyKnowledgeAssets = countBy(data.knowledgeAssets, (asset) => asset.status === 'ready');
  const connectedAccounts = countBy(data.mediaAccounts, (account) => account.status === 'connected');
  const readyKnowledgeBases = data.knowledgeBases.filter((base) => countBy(data.knowledgeAssets, (asset) => asset.status === 'ready' && asset.knowledgeBaseIds.includes(base.id)) > 0);
  const draftContents = data.contents.filter((content) => content.status === 'draft');
  const reviewContents = data.contents.filter((content) => content.status === 'review');
  const readyContents = data.contents.filter((content) => content.status === 'approved' || content.status === 'scheduled');
  const ideaLanes: Record<IdeaLaneKey, Content[]> = {
    unassigned: manualContents.slice(0, 4),
    toWrite: data.contents.filter((content) => content.status === 'failed' || content.status === 'archived').slice(0, 4),
    writing: [...draftContents, ...reviewContents].slice(0, 4),
    ready: readyContents.slice(0, 4),
  };
  const nextPublishContent = data.contents.find((content) => content.status === 'draft' || content.status === 'approved');
  const tabs: Array<{ value: CreateTab; label: string; icon: ReactElement }> = [
    { value: 'ideas', label: 'Ideas', icon: <LightbulbOutlinedIcon fontSize="small" /> },
    { value: 'templates', label: 'Templates', icon: <AutoAwesomeOutlinedIcon fontSize="small" /> },
    { value: 'drafts', label: 'Drafts', icon: <EditNoteOutlinedIcon fontSize="small" /> },
    { value: 'agent', label: 'Agent', icon: <PsychologyAltOutlinedIcon fontSize="small" /> },
  ];

  return (
    <Stack spacing={3}>
      <Paper elevation={0} sx={{ p: { xs: 2, md: 2.5 }, border: '1px solid', borderColor: 'divider' }}>
        <Stack direction={{ xs: 'column', lg: 'row' }} spacing={2} justifyContent="space-between" alignItems={{ xs: 'stretch', lg: 'center' }}>
          <Box sx={{ minWidth: 0 }}>
            <Typography variant="h1">Create</Typography>
            <Typography color="text.secondary" sx={{ mt: 0.75, overflowWrap: 'anywhere' }}>
              把灵感、模板、草稿和活动 Agent 分开管理，继续复用当前生成、内容表和发布准备流程。
            </Typography>
          </Box>
          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} sx={{ flexShrink: 0 }}>
            <Button variant="outlined" startIcon={<AddIcon />} onClick={() => openDialog('content')}>
              手动新建
            </Button>
            <Button variant="contained" startIcon={<PsychologyAltOutlinedIcon />} onClick={() => openDialog('generate')} data-tour-id="generate-start">
              AI 创作
            </Button>
          </Stack>
        </Stack>
      </Paper>
      <SummaryGrid
        items={[
          {
            label: 'Ideas',
            value: manualContents.length + readyKnowledgeBases.length,
            helper: '来自人工内容和可用资料包',
            tone: manualContents.length + readyKnowledgeBases.length > 0 ? 'info' : 'default',
            selected: activeTab === 'ideas',
            onClick: () => setActiveTab('ideas'),
          },
          {
            label: 'Templates',
            value: createTemplateDefinitions.length,
            helper: '平台和营销场景模板',
            tone: 'success',
            selected: activeTab === 'templates',
            onClick: () => setActiveTab('templates'),
          },
          {
            label: 'Drafts',
            value: draftContents.length,
            helper: '等待编辑或准备发布',
            tone: draftContents.length > 0 ? 'warning' : 'default',
            selected: activeTab === 'drafts',
            onClick: () => setActiveTab('drafts'),
          },
          {
            label: 'Agent',
            value: data.publishSchedules.length + data.publishJobs.length,
            helper: '活动规划和发布闭环入口',
            tone: 'info',
            selected: activeTab === 'agent',
            onClick: () => setActiveTab('agent'),
          },
        ]}
      />
      <Section
        title="创作中心"
        action={
          <Button size="small" startIcon={<RocketLaunchOutlinedIcon />} onClick={() => openDialog('generate')}>
            生成内容
          </Button>
        }
      >
        <Stack spacing={2}>
          <Tabs
            value={activeTab}
            onChange={(_, value: CreateTab) => setActiveTab(value)}
            variant="scrollable"
            allowScrollButtonsMobile
            sx={{ minHeight: 40, '& .MuiTab-root': { minHeight: 40, textTransform: 'none', fontWeight: 800 } }}
          >
            {tabs.map((tab) => (
              <Tab key={tab.value} value={tab.value} label={tab.label} icon={tab.icon} iconPosition="start" />
            ))}
          </Tabs>
          {activeTab === 'ideas' && (
            <Grid container spacing={1.5}>
              <Grid size={{ xs: 12, md: 6, xl: 3 }}>
                <IdeaLane title="未归类" helper="可整理成选题" count={ideaLanes.unassigned.length}>
                  <CompactItemList
                    emptyLabel="暂无人工录入内容。"
                    items={ideaLanes.unassigned.map((content) => ({
                      id: content.id,
                      title: content.title,
                      helper: content.summary || content.keywords.join(', ') || '手动内容',
                      meta: formatDate(content.updatedAt),
                      tone: 'default',
                    }))}
                  />
                </IdeaLane>
              </Grid>
              <Grid size={{ xs: 12, md: 6, xl: 3 }}>
                <IdeaLane title="待撰写" helper="需要重新生成或补资料" count={ideaLanes.toWrite.length}>
                  <CompactItemList
                    emptyLabel="暂无待重写内容。"
                    items={ideaLanes.toWrite.map((content) => ({
                      id: content.id,
                      title: content.title,
                      helper: content.status === 'failed' ? '生成或发布失败，建议重写' : '归档内容，可复用为灵感',
                      meta: contentStatusOptions[content.status].label,
                      tone: content.status === 'failed' ? 'error' : 'default',
                    }))}
                  />
                </IdeaLane>
              </Grid>
              <Grid size={{ xs: 12, md: 6, xl: 3 }}>
                <IdeaLane title="撰写中" helper="草稿和待审核" count={ideaLanes.writing.length}>
                  <CompactItemList
                    emptyLabel="暂无撰写中内容。"
                    items={ideaLanes.writing.map((content) => ({
                      id: content.id,
                      title: content.title,
                      helper: content.summary || '等待编辑、检查或审核',
                      meta: contentStatusOptions[content.status].label,
                      tone: content.status === 'review' ? 'warning' : 'info',
                    }))}
                  />
                </IdeaLane>
              </Grid>
              <Grid size={{ xs: 12, md: 6, xl: 3 }}>
                <IdeaLane title="Ready" helper="可发布或已排程" count={ideaLanes.ready.length}>
                  <CompactItemList
                    emptyLabel="暂无可发布内容。"
                    items={ideaLanes.ready.map((content) => ({
                      id: content.id,
                      title: content.title,
                      helper: content.summary || '可进入发布准备',
                      meta: contentStatusOptions[content.status].label,
                      tone: 'success',
                      action:
                        content.status === 'approved' ? (
                          <Button size="small" onClick={() => onPreparePublish(content.id)} sx={{ whiteSpace: 'nowrap' }}>
                            发布
                          </Button>
                        ) : undefined,
                    }))}
                  />
                </IdeaLane>
              </Grid>
            </Grid>
          )}
          {activeTab === 'templates' && (
            <Grid container spacing={1.5}>
              {createTemplateDefinitions.map((template) => (
                <Grid key={template.id} size={{ xs: 12, md: 6, xl: 3 }}>
                  <CreateTemplateCard template={template} onUse={() => openDialog('generate')} />
                </Grid>
              ))}
            </Grid>
          )}
          {activeTab === 'drafts' && (
            <Stack spacing={2}>
              <StatusLegend
                icon={<TuneOutlinedIcon fontSize="small" />}
                title="草稿流转状态"
                options={allContentStatusLegendOptions}
              />
              <FilterChipBar<ContentFilter>
                value={contentFilter}
                options={['all', 'draft', 'review', 'approved', 'scheduled', 'published', 'failed', 'manual', 'ai']}
                labels={contentFilterLabels}
                counts={contentCounts}
                onChange={setContentFilter}
              />
              <ContentTable contents={filteredContents} onOpenContent={setSelectedContent} onPreparePublish={onPreparePublish} />
            </Stack>
          )}
          {activeTab === 'agent' && (
            <Grid container spacing={1.5}>
              <Grid size={{ xs: 12, md: 6 }}>
                <OperationActionCard
                  icon={<PsychologyAltOutlinedIcon />}
                  title="关键词生成"
                  status={readyKnowledgeAssets > 0 ? '会优先引用可用知识资产' : '缺少可用知识资产时仅能按关键词生成'}
                  description="输入主题、关键词和目标平台，生成后进入内容表继续编辑或准备发布。"
                  tone={readyKnowledgeAssets > 0 ? 'info' : 'warning'}
                  actionLabel="开始创作"
                  onAction={() => openDialog('generate')}
                />
              </Grid>
              <Grid size={{ xs: 12, md: 6 }}>
                <OperationActionCard
                  icon={<ViewKanbanOutlinedIcon />}
                  title="活动 Agent"
                  status={`${data.publishSchedules.length} 个计划，${data.publishJobs.length} 个任务可作为运营上下文`}
                  description="创建增长活动时，Agent 会读取知识、账号和内容资源，生成选题、内容任务和发布计划。"
                  actionLabel="查看活动入口"
                  onAction={() => setActiveTab('ideas')}
                />
              </Grid>
              <Grid size={{ xs: 12, md: 6 }}>
                <OperationActionCard
                  icon={<FactCheckOutlinedIcon />}
                  title="发布前检查"
                  status={nextPublishContent ? `${data.contents.filter((content) => content.status === 'draft' || content.status === 'approved').length} 篇可准备发布` : '没有可直接发布的内容'}
                  description="继续使用现有发布准备入口，生成平台文案、检查项和人工交接提示。"
                  tone={nextPublishContent ? 'success' : 'default'}
                  actionLabel="准备发布"
                  onAction={() => nextPublishContent && onPreparePublish(nextPublishContent.id)}
                  disabled={!nextPublishContent}
                />
              </Grid>
              <Grid size={{ xs: 12, md: 6 }}>
                <OperationActionCard
                  icon={<AccountCircleOutlinedIcon />}
                  title="创作资源状态"
                  status={`${readyKnowledgeAssets} 个可用知识资产，${connectedAccounts} 个可发布账号`}
                  description="资源越完整，生成内容越容易直接进入排程。缺账号或资料时先回到 Home 处理诊断。"
                  tone={readyKnowledgeAssets > 0 && connectedAccounts > 0 ? 'success' : 'warning'}
                  actionLabel="新建内容"
                  onAction={() => openDialog('content')}
                />
              </Grid>
            </Grid>
          )}
        </Stack>
      </Section>
      <Section
        title="内容资产"
        action={<Button size="small" startIcon={<AddIcon />} onClick={() => openDialog('content')}>新建内容</Button>}
      >
        <Stack spacing={2}>
          <FilterChipBar<ContentFilter>
            value={contentFilter}
            options={['all', 'draft', 'review', 'approved', 'scheduled', 'published', 'failed', 'manual', 'ai']}
            labels={contentFilterLabels}
            counts={contentCounts}
            onChange={setContentFilter}
          />
          <ContentTable contents={filteredContents} onOpenContent={setSelectedContent} onPreparePublish={onPreparePublish} />
        </Stack>
      </Section>
      <ContentDetailDrawer
        open={Boolean(selectedContent)}
        content={selectedContent}
        data={data}
        token={token}
        workspaceId={workspaceId}
        onClose={() => setSelectedContent(null)}
        onScheduled={onChanged}
        onPreparePublish={onPreparePublish}
      />
    </Stack>
  );
}

function ContentsView({
  token,
  workspaceId,
  data,
  openDialog,
  onChanged,
  onPreparePublish,
}: {
  token: string;
  workspaceId: string;
  data: WorkspaceData;
  openDialog: (dialog: DialogKey) => void;
  onChanged: () => void;
  onPreparePublish: (contentId: string) => void;
}) {
  const [contentFilter, setContentFilter] = useState<ContentFilter>('all');
  const [selectedContent, setSelectedContent] = useState<Content | null>(null);
  const contents = data.contents;
  const filteredContents = contents.filter((content) => matchesContentFilter(content, contentFilter));
  const publishReadyContents = contents.filter((content) => content.status === 'draft' || content.status === 'approved');
  const contentCounts: Record<ContentFilter, number> = {
    all: contents.length,
    draft: countBy(contents, (content) => content.status === 'draft'),
    review: countBy(contents, (content) => content.status === 'review'),
    approved: countBy(contents, (content) => content.status === 'approved'),
    scheduled: countBy(contents, (content) => content.status === 'scheduled'),
    published: countBy(contents, (content) => content.status === 'published'),
    failed: countBy(contents, (content) => content.status === 'failed'),
    archived: countBy(contents, (content) => content.status === 'archived'),
    manual: countBy(contents, (content) => content.source === 'manual'),
    ai: countBy(contents, (content) => content.source !== 'manual'),
  };
  const nextPublishContent = publishReadyContents[0];

  return (
    <Section
      title="内容管理"
      action={<Button startIcon={<AddIcon />} variant="contained" onClick={() => openDialog('content')}>新建内容</Button>}
    >
      <Stack spacing={2} data-tour-id="contents-view">
        <SummaryGrid
          items={[
            { label: '内容总数', value: contents.length, helper: '工作区内容资产', tone: contents.length > 0 ? 'info' : 'default' },
            { label: '草稿', value: contentCounts.draft, helper: '等待编辑或准备发布', tone: contentCounts.draft > 0 ? 'warning' : 'default' },
            { label: '已排程', value: contentCounts.scheduled, helper: '已有发布计划承接', tone: contentCounts.scheduled > 0 ? 'success' : 'default' },
            { label: '失败内容', value: contentCounts.failed, helper: '需要重新生成或人工修正', tone: contentCounts.failed > 0 ? 'error' : 'default' },
          ]}
        />
        <Grid container spacing={1.5}>
          <Grid size={{ xs: 12, md: 6 }}>
            <OperationActionCard
              icon={<Inventory2OutlinedIcon />}
              title="新建人工内容"
              status={`${contentCounts.manual} 篇手动内容`}
              description="适合录入已经准备好的稿件，再进入发布准备或排程。"
              actionLabel="新建内容"
              onAction={() => openDialog('content')}
            />
          </Grid>
          <Grid size={{ xs: 12, md: 6 }}>
            <OperationActionCard
              icon={<PublishedWithChangesOutlinedIcon />}
              title="准备发布"
              status={nextPublishContent ? `${publishReadyContents.length} 篇可准备发布` : '没有可直接发布的内容'}
              description="从草稿或已通过内容进入平台发布准备，生成平台文案和检查项。"
              tone={nextPublishContent ? 'info' : 'default'}
              actionLabel="准备发布"
              onAction={() => nextPublishContent && onPreparePublish(nextPublishContent.id)}
              disabled={!nextPublishContent}
            />
          </Grid>
        </Grid>
        <StatusLegend
          icon={<TuneOutlinedIcon fontSize="small" />}
          title="内容状态说明"
          options={allContentStatusLegendOptions}
        />
        <FilterChipBar<ContentFilter>
          value={contentFilter}
          options={['all', 'draft', 'review', 'approved', 'scheduled', 'published', 'failed', 'manual', 'ai']}
          labels={contentFilterLabels}
          counts={contentCounts}
          onChange={setContentFilter}
        />
        <ContentTable contents={filteredContents} onOpenContent={setSelectedContent} onPreparePublish={onPreparePublish} />
      </Stack>
      <ContentDetailDrawer
        open={Boolean(selectedContent)}
        content={selectedContent}
        data={data}
        token={token}
        workspaceId={workspaceId}
        onClose={() => setSelectedContent(null)}
        onScheduled={onChanged}
        onPreparePublish={onPreparePublish}
      />
    </Section>
  );
}

function SchedulesView({
  data,
  openDialog,
  onPreparePublish,
}: {
  data: WorkspaceData;
  openDialog: (dialog: DialogKey) => void;
  onPreparePublish: (contentId: string) => void;
}) {
  return <PublishCenterView data={data} openDialog={openDialog} onPreparePublish={onPreparePublish} initialMode="calendar" />;
}

function JobsView({
  data,
  openDialog,
  onPreparePublish,
}: {
  data: WorkspaceData;
  openDialog: (dialog: DialogKey) => void;
  onPreparePublish: (contentId: string) => void;
}) {
  return <PublishCenterView data={data} openDialog={openDialog} onPreparePublish={onPreparePublish} initialMode="list" />;
}

function PublishCenterView({
  data,
  openDialog,
  onPreparePublish,
  initialMode,
}: {
  data: WorkspaceData;
  openDialog: (dialog: DialogKey) => void;
  onPreparePublish: (contentId: string) => void;
  initialMode: PublishCenterMode;
}) {
  const [mode, setMode] = useState<PublishCenterMode>(initialMode);
  const [statusFilter, setStatusFilter] = useState<PublishStatusFilter>('all');
  const [platformFilter, setPlatformFilter] = useState('all');
  const [accountFilter, setAccountFilter] = useState('all');
  const [contentTypeFilter, setContentTypeFilter] = useState<PublishContentTypeFilter>('all');
  const [dateFilter, setDateFilter] = useState<PublishDateFilter>('all');
  const [scheduleFilter, setScheduleFilter] = useState<ScheduleFilter>('all');
  const [jobFilter, setJobFilter] = useState<JobFilter>('all');
  const publishItems = useMemo(() => buildPublishCenterItems(data), [data]);
  const filteredItems = publishItems.filter((item) =>
    matchesPublishCenterFilters(item, statusFilter, platformFilter, accountFilter, contentTypeFilter, dateFilter),
  );
  const enabledSchedules = countBy(data.publishSchedules, (schedule) => schedule.enabled);
  const activeJobs = countBy(data.publishJobs, (job) => matchesJobFilter(job, 'active'));
  const manualPendingJobs = countBy(data.publishJobs, (job) => job.status === 'manual_pending');
  const failedJobs = countBy(data.publishJobs, (job) => job.status === 'failed');
  const sentJobs = countBy(data.publishJobs, (job) => job.status === 'succeeded');
  const draftItems = countBy(publishItems, (item) => item.statusGroup === 'drafts');
  const connectedAccounts = countBy(data.mediaAccounts, (account) => account.status === 'connected');
  const accountWarnings = countBy(data.mediaAccounts, (account) => accountRequiresAuthorization(account) || accountHasHealthWarning(account));
  const publishCounts: Record<PublishStatusFilter, number> = {
    all: publishItems.length,
    queue: countBy(publishItems, (item) => item.statusGroup === 'queue'),
    drafts: draftItems,
    manual: countBy(publishItems, (item) => item.statusGroup === 'manual'),
    failed: countBy(publishItems, (item) => item.statusGroup === 'failed'),
    sent: countBy(publishItems, (item) => item.statusGroup === 'sent'),
  };
  const typeCounts: Record<PublishContentTypeFilter, number> = {
    all: publishItems.length,
    manual: countBy(publishItems, (item) => item.contentType === 'manual'),
    ai: countBy(publishItems, (item) => item.contentType === 'ai'),
  };
  const dateCounts: Record<PublishDateFilter, number> = {
    all: publishItems.length,
    week: countBy(publishItems, (item) => dateRangeMatches(item, 'week')),
    future: countBy(publishItems, (item) => dateRangeMatches(item, 'future')),
    unscheduled: countBy(publishItems, (item) => dateRangeMatches(item, 'unscheduled')),
  };
  const filteredSchedules = data.publishSchedules.filter((schedule) => matchesScheduleFilter(schedule, scheduleFilter));
  const scheduleCounts: Record<ScheduleFilter, number> = {
    all: data.publishSchedules.length,
    enabled: enabledSchedules,
    paused: data.publishSchedules.length - enabledSchedules,
  };
  const filteredJobs = data.publishJobs.filter((job) => matchesJobFilter(job, jobFilter));
  const jobCounts: Record<JobFilter, number> = {
    all: data.publishJobs.length,
    active: activeJobs,
    manual_pending: manualPendingJobs,
    failed: failedJobs,
    succeeded: sentJobs,
  };
  const visibleAccounts = platformFilter === 'all'
    ? data.mediaAccounts
    : data.mediaAccounts.filter((account) => account.platformId === platformFilter);

  return (
    <Section
      title="发布中心"
      action={<Button startIcon={<ScheduleOutlinedIcon />} variant="contained" onClick={() => openDialog('schedule')}>新建计划</Button>}
    >
      <Stack spacing={2} data-tour-id="jobs-list">
        <SummaryGrid
          items={[
            { label: '队列', value: publishCounts.queue, helper: `${enabledSchedules} 个计划启用`, tone: publishCounts.queue > 0 ? 'info' : 'default', selected: statusFilter === 'queue', onClick: () => setStatusFilter('queue') },
            { label: '草稿/可排程', value: publishCounts.drafts, helper: '等待准备或排入计划', tone: publishCounts.drafts > 0 ? 'warning' : 'default', selected: statusFilter === 'drafts', onClick: () => setStatusFilter('drafts') },
            { label: '人工/失败', value: manualPendingJobs + failedJobs, helper: `${manualPendingJobs} 人工 · ${failedJobs} 失败`, tone: failedJobs > 0 ? 'error' : manualPendingJobs > 0 ? 'warning' : 'default', selected: statusFilter === 'manual' || statusFilter === 'failed', onClick: () => setStatusFilter(failedJobs > 0 ? 'failed' : 'manual') },
            { label: '已发送', value: publishCounts.sent, helper: '成功发布任务', tone: publishCounts.sent > 0 ? 'success' : 'default', selected: statusFilter === 'sent', onClick: () => setStatusFilter('sent') },
          ]}
        />

        <PublishDiagnostics data={data} connectedAccounts={connectedAccounts} accountWarnings={accountWarnings} failedJobs={failedJobs} manualPendingJobs={manualPendingJobs} draftItems={draftItems} />

        <Paper variant="outlined" sx={{ p: 1.5 }}>
          <Stack spacing={1.5}>
            <Stack direction={{ xs: 'column', md: 'row' }} justifyContent="space-between" alignItems={{ xs: 'stretch', md: 'center' }} spacing={1.5}>
              <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                <Button variant={mode === 'list' ? 'contained' : 'outlined'} size="small" onClick={() => setMode('list')}>
                  列表
                </Button>
                <Button variant={mode === 'calendar' ? 'contained' : 'outlined'} size="small" onClick={() => setMode('calendar')}>
                  周历
                </Button>
              </Stack>
              <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} sx={{ minWidth: { xs: '100%', md: 0 } }}>
                <FormControl size="small" sx={{ minWidth: { xs: '100%', sm: 150 } }}>
                  <InputLabel id="publish-platform-filter-label">平台</InputLabel>
                  <Select
                    labelId="publish-platform-filter-label"
                    label="平台"
                    value={platformFilter}
                    onChange={(event) => {
                      setPlatformFilter(event.target.value);
                      setAccountFilter('all');
                    }}
                  >
                    <MenuItem value="all">全部平台</MenuItem>
                    {data.mediaPlatforms.map((platform) => (
                      <MenuItem key={platform.id} value={platform.id}>{platform.name}</MenuItem>
                    ))}
                  </Select>
                </FormControl>
                <FormControl size="small" sx={{ minWidth: { xs: '100%', sm: 170 } }}>
                  <InputLabel id="publish-account-filter-label">账号</InputLabel>
                  <Select labelId="publish-account-filter-label" label="账号" value={accountFilter} onChange={(event) => setAccountFilter(event.target.value)}>
                    <MenuItem value="all">全部账号</MenuItem>
                    {visibleAccounts.map((account) => (
                      <MenuItem key={account.id} value={account.id}>{account.name}</MenuItem>
                    ))}
                  </Select>
                </FormControl>
                <FormControl size="small" sx={{ minWidth: { xs: '100%', sm: 140 } }}>
                  <InputLabel id="publish-date-filter-label">时间</InputLabel>
                  <Select labelId="publish-date-filter-label" label="时间" value={dateFilter} onChange={(event) => setDateFilter(event.target.value as PublishDateFilter)}>
                    {(['all', 'week', 'future', 'unscheduled'] as PublishDateFilter[]).map((option) => (
                      <MenuItem key={option} value={option}>{publishDateFilterLabels[option]} · {dateCounts[option]}</MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Stack>
            </Stack>

            <FilterChipBar<PublishStatusFilter>
              value={statusFilter}
              options={['all', 'queue', 'drafts', 'manual', 'failed', 'sent']}
              labels={publishStatusFilterLabels}
              counts={publishCounts}
              onChange={setStatusFilter}
            />
            <FilterChipBar<PublishContentTypeFilter>
              value={contentTypeFilter}
              options={['all', 'manual', 'ai']}
              labels={publishContentTypeFilterLabels}
              counts={typeCounts}
              onChange={setContentTypeFilter}
            />
          </Stack>
        </Paper>

        {mode === 'list' ? (
          <PublishList items={filteredItems} onPreparePublish={onPreparePublish} />
        ) : (
          <PublishWeekCalendar items={filteredItems} onCreateSchedule={() => openDialog('schedule')} />
        )}

        <StatusLegend
          icon={<TuneOutlinedIcon fontSize="small" />}
          title="发布状态"
          options={[
            { label: '队列', color: 'info' },
            { label: '草稿/可排程', color: 'default' },
            { label: '人工交接', color: 'warning' },
            { label: '失败', color: 'error' },
            { label: '已发送', color: 'success' },
          ]}
        />

        <Paper variant="outlined" sx={{ p: 1.5 }}>
          <Stack spacing={1.5}>
            <Typography fontWeight={800}>原计划表</Typography>
            <FilterChipBar<ScheduleFilter>
              value={scheduleFilter}
              options={['all', 'enabled', 'paused']}
              labels={scheduleFilterLabels}
              counts={scheduleCounts}
              onChange={setScheduleFilter}
            />
            <SchedulesTable data={{ ...data, publishSchedules: filteredSchedules }} />
          </Stack>
        </Paper>

        <Paper variant="outlined" sx={{ p: 1.5 }}>
          <Stack spacing={1.5}>
            <Typography fontWeight={800}>原任务表</Typography>
            <FilterChipBar<JobFilter>
              value={jobFilter}
              options={['all', 'active', 'manual_pending', 'failed', 'succeeded']}
              labels={jobFilterLabels}
              counts={jobCounts}
              onChange={setJobFilter}
            />
            <JobsTable data={{ ...data, publishJobs: filteredJobs }} />
          </Stack>
        </Paper>
      </Stack>
    </Section>
  );
}

function PublishDiagnostics({
  data,
  connectedAccounts,
  accountWarnings,
  failedJobs,
  manualPendingJobs,
  draftItems,
}: {
  data: WorkspaceData;
  connectedAccounts: number;
  accountWarnings: number;
  failedJobs: number;
  manualPendingJobs: number;
  draftItems: number;
}) {
  const severity = failedJobs > 0 || accountWarnings > 0 ? 'warning' : 'info';
  const messages = [
    connectedAccounts > 0 ? `${connectedAccounts} 个账号可发布` : '没有已连接媒体账号',
    accountWarnings > 0 ? `${accountWarnings} 个账号需要检查授权或健康状态` : '账号状态未发现阻断',
    manualPendingJobs > 0 ? `${manualPendingJobs} 个任务等待人工交接` : '暂无人工交接任务',
    failedJobs > 0 ? `${failedJobs} 个任务失败` : '暂无失败任务',
    draftItems > 0 ? `${draftItems} 篇内容还未进入队列` : '草稿已清空或已排入计划',
  ];

  return (
    <Alert severity={severity}>
      <Stack spacing={0.75}>
        <Typography fontWeight={800}>发布诊断</Typography>
        <Typography sx={{ overflowWrap: 'anywhere' }}>{messages.join('；')}。</Typography>
        {data.mediaAccounts.length === 0 && <Typography>先绑定媒体账号，再创建发布计划。</Typography>}
      </Stack>
    </Alert>
  );
}

function PublishList({ items, onPreparePublish }: { items: PublishCenterItem[]; onPreparePublish: (contentId: string) => void }) {
  if (items.length === 0) {
    return (
      <Paper variant="outlined" sx={{ p: 2 }}>
        <Typography color="text.secondary">当前筛选下没有发布项。</Typography>
      </Paper>
    );
  }

  const grouped = items.reduce<Record<PublishStatusGroup, PublishCenterItem[]>>(
    (groups, item) => {
      groups[item.statusGroup].push(item);
      return groups;
    },
    { queue: [], drafts: [], manual: [], failed: [], sent: [] },
  );

  return (
    <Stack spacing={1.5}>
      {(['queue', 'drafts', 'manual', 'failed', 'sent'] as PublishStatusGroup[]).map((group) => {
        const groupItems = grouped[group];
        if (groupItems.length === 0) {
          return null;
        }
        return (
          <Paper key={group} variant="outlined" sx={{ p: 1.5 }}>
            <Stack spacing={1.25}>
              <Stack direction="row" justifyContent="space-between" alignItems="center" spacing={1}>
                <Typography fontWeight={800}>{publishStatusFilterLabels[group]}</Typography>
                <Chip size="small" label={`${groupItems.length} 项`} />
              </Stack>
              <Stack spacing={1}>
                {groupItems.map((item) => (
                  <PublishListRow key={item.id} item={item} onPreparePublish={onPreparePublish} />
                ))}
              </Stack>
            </Stack>
          </Paper>
        );
      })}
    </Stack>
  );
}

function PublishListRow({ item, onPreparePublish }: { item: PublishCenterItem; onPreparePublish: (contentId: string) => void }) {
  return (
    <Paper
      variant="outlined"
      sx={{
        p: 1.25,
        borderColor: item.statusTone === 'error' ? 'error.light' : item.statusTone === 'warning' ? 'warning.light' : 'divider',
        bgcolor: item.kind === 'draft' ? 'action.hover' : 'background.paper',
      }}
    >
      <Stack direction={{ xs: 'column', md: 'row' }} spacing={1.5} justifyContent="space-between" alignItems={{ xs: 'stretch', md: 'center' }}>
        <Stack spacing={0.75} sx={{ minWidth: 0 }}>
          <Stack direction="row" spacing={0.75} alignItems="center" flexWrap="wrap" useFlexGap>
            <StatusChip option={{ label: item.statusLabel, color: item.statusTone === 'error' ? 'error' : item.statusTone === 'warning' ? 'warning' : item.statusTone === 'success' ? 'success' : item.statusTone === 'info' ? 'info' : 'default' }} />
            <Chip size="small" variant="outlined" label={item.kind === 'schedule' ? '计划' : item.kind === 'job' ? '任务' : '草稿'} />
            <Typography fontWeight={800} sx={{ overflowWrap: 'anywhere' }}>{item.title}</Typography>
          </Stack>
          <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
            {item.platformName} · {item.accountName} · {item.scheduledAt ? formatDate(item.scheduledAt) : '未排程'}
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
            {item.message}；{item.diagnostic}
          </Typography>
        </Stack>
        <Stack direction="row" spacing={1} justifyContent={{ xs: 'flex-start', md: 'flex-end' }} flexWrap="wrap" useFlexGap>
          {item.externalUrl && (
            <Button size="small" variant="outlined" href={item.externalUrl} target="_blank" rel="noreferrer">
              查看结果
            </Button>
          )}
          {item.kind === 'draft' && (
            <Button size="small" variant="contained" onClick={() => onPreparePublish(item.contentId)}>
              准备发布
            </Button>
          )}
        </Stack>
      </Stack>
    </Paper>
  );
}

function PublishWeekCalendar({ items, onCreateSchedule }: { items: PublishCenterItem[]; onCreateSchedule: () => void }) {
  const weekStart = startOfWeek(new Date());
  const days = Array.from({ length: 7 }, (_, index) => {
    const day = new Date(weekStart);
    day.setDate(weekStart.getDate() + index);
    return day;
  });
  const scheduledItems = items.filter((item) => item.scheduledAt);
  const unscheduledItems = items.filter((item) => !item.scheduledAt);

  return (
    <Stack spacing={1.5}>
      <Grid container spacing={1}>
        {days.map((day) => {
          const dayItems = scheduledItems.filter((item) => sameCalendarDate(new Date(item.scheduledAt || ''), day));
          return (
            <Grid key={day.toISOString()} size={{ xs: 12, sm: 6, md: 12 / 7 }}>
              <Paper variant="outlined" sx={{ minHeight: 220, p: 1, bgcolor: 'background.paper' }}>
                <Stack spacing={1} sx={{ height: '100%' }}>
                  <Box>
                    <Typography fontWeight={800}>{day.toLocaleDateString('zh-CN', { weekday: 'short' })}</Typography>
                    <Typography variant="body2" color="text.secondary">{day.toLocaleDateString('zh-CN', { month: '2-digit', day: '2-digit' })}</Typography>
                  </Box>
                  <Stack spacing={0.75} sx={{ minHeight: 120 }}>
                    {dayItems.map((item) => (
                      <PublishCalendarItem key={item.id} item={item} />
                    ))}
                    {dayItems.length === 0 && (
                      <Button variant="outlined" size="small" onClick={onCreateSchedule} sx={{ justifyContent: 'flex-start', borderStyle: 'dashed' }}>
                        添加发布位
                      </Button>
                    )}
                  </Stack>
                </Stack>
              </Paper>
            </Grid>
          );
        })}
      </Grid>
      {unscheduledItems.length > 0 && (
        <Paper variant="outlined" sx={{ p: 1.5 }}>
          <Stack spacing={1}>
            <Typography fontWeight={800}>未排程</Typography>
            <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
              {unscheduledItems.map((item) => (
                <Chip key={item.id} label={`${item.statusLabel} · ${item.title}`} variant="outlined" sx={{ maxWidth: '100%' }} />
              ))}
            </Stack>
          </Stack>
        </Paper>
      )}
    </Stack>
  );
}

function PublishCalendarItem({ item }: { item: PublishCenterItem }) {
  return (
    <Paper
      elevation={0}
      sx={{
        p: 0.9,
        border: '1px solid',
        borderColor: item.statusTone === 'error' ? 'error.light' : item.statusTone === 'warning' ? 'warning.light' : 'divider',
        bgcolor: item.statusTone === 'success' ? 'success.light' : 'background.default',
      }}
    >
      <Stack spacing={0.4} sx={{ minWidth: 0 }}>
        <Stack direction="row" spacing={0.5} alignItems="center" justifyContent="space-between">
          <Typography variant="caption" color="text.secondary">{item.scheduledAt ? new Date(item.scheduledAt).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' }) : '未排程'}</Typography>
          <Chip size="small" label={item.statusLabel} color={item.statusTone === 'error' ? 'error' : item.statusTone === 'warning' ? 'warning' : item.statusTone === 'success' ? 'success' : item.statusTone === 'info' ? 'info' : 'default'} sx={{ maxWidth: 86 }} />
        </Stack>
        <Typography variant="body2" fontWeight={800} sx={{ overflowWrap: 'anywhere' }}>{item.title}</Typography>
        <Typography variant="caption" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
          {item.platformName} · {item.accountName}
        </Typography>
      </Stack>
    </Paper>
  );
}

function SettingsView({ workspace, user }: { workspace: Workspace; user: User }) {
  return (
    <Section title="工作区设置">
      <Stack spacing={2}>
        <SummaryGrid
          items={[
            { label: '工作区类型', value: workspace.type === 'company' ? '公司' : '个人', helper: workspace.status || '当前工作区状态', tone: 'info' },
            { label: '订阅状态', value: user.subscriptionTier === 'vip' ? 'VIP' : 'Free', helper: formatSubscription(user), tone: user.subscriptionTier === 'vip' ? 'success' : 'default' },
            { label: '行业配置', value: workspace.industry || '-', helper: '影响创作默认语境', tone: workspace.industry ? 'success' : 'warning' },
            { label: '默认语气', value: workspace.tone || '-', helper: '影响关键词生成默认风格', tone: workspace.tone ? 'info' : 'default' },
          ]}
        />
        <Alert severity="info">
          工作区设置决定创作默认语境、订阅额度和协作范围。发布账号、知识库和计划仍在对应运营页维护。
        </Alert>
        <Grid container spacing={2}>
          <Grid size={{ xs: 12, md: 6 }}>
            <Paper variant="outlined" sx={{ p: 1.5, height: '100%' }}>
              <Typography fontWeight={800} sx={{ mb: 1 }}>
                身份与空间
              </Typography>
              <InfoRow label="当前用户" value={`${user.name} / ${user.email}`} />
              <InfoRow label="工作区 ID" value={workspace.id} />
              <InfoRow label="名称" value={workspace.name} />
              <InfoRow label="类型" value={workspace.type === 'company' ? '公司' : '个人'} />
            </Paper>
          </Grid>
          <Grid size={{ xs: 12, md: 6 }}>
            <Paper variant="outlined" sx={{ p: 1.5, height: '100%' }}>
              <Typography fontWeight={800} sx={{ mb: 1 }}>
                运营默认值
              </Typography>
              <InfoRow label="账号订阅" value={formatSubscription(user)} />
              <InfoRow label="工作区方案" value={workspace.plan} />
              <InfoRow label="行业" value={workspace.industry} />
              <InfoRow label="语言" value={workspace.language} />
              <InfoRow label="默认语气" value={workspace.tone} />
            </Paper>
          </Grid>
        </Grid>
      </Stack>
    </Section>
  );
}
