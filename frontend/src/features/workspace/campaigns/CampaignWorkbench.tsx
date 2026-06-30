import type { ReactNode } from 'react';
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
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
  FormControlLabel,
  Grid,
  InputLabel,
  ListItemText,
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
  TextField,
  Typography,
  useMediaQuery,
} from '@mui/material';
import { useTheme } from '@mui/material/styles';
import type { SxProps, Theme } from '@mui/material/styles';
import AddIcon from '@mui/icons-material/Add';
import AutoAwesomeOutlinedIcon from '@mui/icons-material/AutoAwesomeOutlined';
import AutorenewIcon from '@mui/icons-material/Autorenew';
import ContentCopyOutlinedIcon from '@mui/icons-material/ContentCopyOutlined';
import FactCheckOutlinedIcon from '@mui/icons-material/FactCheckOutlined';
import PlaylistAddCheckOutlinedIcon from '@mui/icons-material/PlaylistAddCheckOutlined';
import PublishOutlinedIcon from '@mui/icons-material/PublishOutlined';
import VisibilityOutlinedIcon from '@mui/icons-material/VisibilityOutlined';
import {
  ApiRequestError,
  applyCampaignOptimizationSuggestion,
  copyCampaign,
  createCampaign,
  createCampaignCalendarItem,
  createCampaignCalendarItemPublishLink,
  createCampaignPlanConfirmation,
  createCampaignPlanDraft,
  createCampaignTopic,
  enrollCampaignContent,
  fetchCampaignCalendarItems,
  fetchCampaignOptimizationSuggestions,
  fetchCampaignReportSummary,
  fetchCampaigns,
  fetchCampaignTopics,
  fetchInstalledSkillPackages,
  generateCampaignCalendarItemContent,
} from '../../../api';
import { InfoRow, MetricCard, Section } from '../../../components/common';
import type {
  Campaign,
  CampaignCalendarItem,
  CampaignCopyResponse,
  CampaignOptimizationAction,
  CampaignOptimizationSuggestion,
  CampaignOptimizationSuggestionsResponse,
  CampaignPlanDraftCalendarItem,
  CampaignPlanDraftResponse,
  CampaignPlanDraftTopic,
  CampaignReportSummary,
  CampaignTopic,
  CampaignTopicStatus,
  InstalledSkillPackage,
  PublishScheduleFrequency,
  WorkspaceData,
} from '../../../types';
import {
  accountName,
  contentName,
  defaultScheduleInputValue,
  formatDate,
  formatMoney,
  knowledgeBaseNames,
  splitKeywords,
} from '../../../utils/formatters';

type CampaignWorkbenchProps = {
  token: string;
  workspaceId: string;
  data: WorkspaceData;
  onChanged: () => void;
};

type ListState<T> = {
  items: T[];
  loading: boolean;
  error: string | null;
};

type ItemState<T> = {
  item: T | null;
  loading: boolean;
  error: string | null;
};

type CampaignTab = 'overview' | 'plan' | 'topics' | 'content' | 'publish' | 'accounts' | 'review' | 'optimization';
type AccountScopeMode = 'all' | 'custom';

type CampaignFormState = {
  name: string;
  goal: string;
  products: string;
  targetAudiences: string;
  channels: string;
  budgetCents: string;
  contentQuota: string;
  accountScopeMode: AccountScopeMode;
  mediaAccountIds: string[];
};

type PlanFormState = {
  theme: string;
  constraints: string;
  targetAudiences: string;
  products: string;
  channels: string;
  contentTypes: string;
  successMetrics: string;
  accountScopeMode: AccountScopeMode;
  accountScopeMediaAccountIds: string[];
  accountScopeChannels: string;
  planningStartAt: string;
  planningEndAt: string;
  operatorNotes: string;
};

type CampaignCopyFormState = {
  name: string;
  description: string;
  goal: string;
  status: 'draft' | 'planned';
  copyTopics: boolean;
  copyCalendarItems: boolean;
  copyAccountScope: boolean;
  copyCampaignWindow: boolean;
  copyCalendarWindows: boolean;
  includeCanceledOrSkippedItems: boolean;
  approvalStrategy: 'reset_pending' | 'not_required';
  operatorNotes: string;
};

type OptimizationApplyFormState = {
  title: string;
  brief: string;
  contentType: string;
  channel: string;
  mediaAccountId: string;
  publishWindowStartAt: string;
  publishWindowEndAt: string;
  operatorNotes: string;
};

function emptyListState<T>(): ListState<T> {
  return { items: [], loading: false, error: null };
}

function emptyItemState<T>(): ItemState<T> {
  return { item: null, loading: false, error: null };
}

function errorMessage(err: unknown, fallback: string) {
  return err instanceof Error ? err.message : fallback;
}

function isConflictError(err: unknown) {
  return err instanceof ApiRequestError && err.status === 409;
}

function statusColor(value: string): 'default' | 'primary' | 'info' | 'success' | 'warning' | 'error' {
  if (['active', 'published', 'completed', 'approved', 'succeeded', 'generated', 'connected'].includes(value)) {
    return 'success';
  }
  if (['draft', 'planned', 'pending', 'queued', 'manual_pending', 'submitted', 'review', 'drafting'].includes(value)) {
    return 'warning';
  }
  if (['failed', 'rejected', 'canceled', 'archived', 'skipped'].includes(value)) {
    return value === 'failed' || value === 'rejected' ? 'error' : 'default';
  }
  return 'info';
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

function ProductTable({
  children,
  minWidth = 760,
  size = 'medium',
}: {
  children: ReactNode;
  minWidth?: number;
  size?: 'small' | 'medium';
}) {
  return (
    <TableContainer sx={{ width: '100%', overflowX: 'auto', WebkitOverflowScrolling: 'touch' }}>
      <Table
        size={size}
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

const campaignGenerationContentTypeOptions = [
  { value: 'xiaohongshu_long_article', label: '小红书长文' },
  { value: 'article', label: '通用长文章' },
  { value: 'brief', label: '短文' },
  { value: 'case_study', label: '案例稿' },
  { value: 'product_intro', label: '产品介绍' },
];

const campaignTabLabels: Record<CampaignTab, string> = {
  overview: '总览',
  plan: '计划',
  topics: '选题',
  content: '内容',
  publish: '发布',
  accounts: '账号',
  review: '审核/复盘',
  optimization: '优化',
};

function commaValue(value: string) {
  return splitKeywords(value);
}

function arrayText(value: string[]) {
  return value.filter(Boolean).join(', ') || '-';
}

function formatNumber(value: number) {
  return new Intl.NumberFormat('zh-CN').format(value);
}

function formatRate(value?: number) {
  const normalized = Number(value ?? 0);
  return `${(normalized * 100).toFixed(1)}%`;
}

function reportMetricTotal(report: CampaignReportSummary | null, key: string) {
  return Number(report?.metricTotals?.[key] ?? 0);
}

function reportTotals(report: CampaignReportSummary | null) {
  return report?.totals;
}

function metricDateRange(from?: string, to?: string) {
  if (from && to && from !== to) {
    return `${from} - ${to}`;
  }
  return from || to || '-';
}

function recommendationColor(value?: string): 'default' | 'primary' | 'info' | 'success' | 'warning' | 'error' {
  if (value === 'critical') {
    return 'error';
  }
  if (value === 'warning') {
    return 'warning';
  }
  if (value === 'info') {
    return 'info';
  }
  return 'default';
}

function RecommendationCards({ items, wrappingTextSx, secondaryTextSx }: { items: CampaignReportSummary['recommendations']; wrappingTextSx: SxProps<Theme>; secondaryTextSx: SxProps<Theme> }) {
  if (items.length === 0) {
    return <EmptyText>暂无建议</EmptyText>;
  }
  return (
    <Grid container spacing={1.5}>
      {items.map((item, index) => (
        <Grid key={`${item.ruleId || item.type}_${index}`} size={{ xs: 12, md: 6, xl: 4 }}>
          <Card variant="outlined" sx={{ height: '100%' }}>
            <CardContent>
              <Stack spacing={0.85}>
                <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                  <Chip size="small" label={item.severity || 'info'} color={recommendationColor(item.severity)} />
                  <Chip size="small" label={item.ruleId || item.type || 'recommendation'} color="info" />
                </Stack>
                <Typography fontWeight={700} sx={wrappingTextSx}>
                  {item.title}
                </Typography>
                <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                  {item.reason || '-'}
                </Typography>
                {item.evidence?.length ? (
                  <Stack spacing={0.25}>
                    {item.evidence.map((evidence) => (
                      <Typography key={evidence} variant="caption" color="text.secondary" sx={secondaryTextSx}>
                        {evidence}
                      </Typography>
                    ))}
                  </Stack>
                ) : null}
                {item.actionLabel ? (
                  <Typography variant="caption" color="primary" sx={secondaryTextSx}>
                    {item.actionLabel}
                  </Typography>
                ) : null}
              </Stack>
            </CardContent>
          </Card>
        </Grid>
      ))}
    </Grid>
  );
}

function datetimeLocalToISOString(value: string) {
  return value ? new Date(value).toISOString() : undefined;
}

function isoToDatetimeLocalInput(value?: string | null) {
  if (!value) {
    return '';
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return '';
  }
  const timezoneOffset = date.getTimezoneOffset() * 60000;
  return new Date(date.getTime() - timezoneOffset).toISOString().slice(0, 16);
}

function optimizationActionLabel(action: CampaignOptimizationAction) {
  switch (action) {
    case 'add_topic':
      return '新增选题';
    case 'reuse_topic':
      return '复用选题';
    case 'pause_topic':
      return '暂停规划';
    case 'reschedule_item':
      return '调整窗口';
    case 'diagnostic':
      return '诊断';
    default:
      return action;
  }
}

function optimizationSeverityColor(severity: string): 'default' | 'info' | 'warning' | 'error' {
  if (severity === 'critical') {
    return 'error';
  }
  if (severity === 'warning') {
    return 'warning';
  }
  if (severity === 'info') {
    return 'info';
  }
  return 'default';
}

function defaultOptimizationApplyForm(suggestion?: CampaignOptimizationSuggestion | null): OptimizationApplyFormState {
  return {
    title: suggestion?.proposedChange.title ?? '',
    brief: suggestion?.proposedChange.brief ?? '',
    contentType: suggestion?.proposedChange.contentType ?? '',
    channel: suggestion?.proposedChange.channel ?? '',
    mediaAccountId: suggestion?.proposedChange.mediaAccountId ?? '',
    publishWindowStartAt: isoToDatetimeLocalInput(suggestion?.proposedChange.publishWindowStartAt),
    publishWindowEndAt: isoToDatetimeLocalInput(suggestion?.proposedChange.publishWindowEndAt),
    operatorNotes: '',
  };
}

function optimizationTargetText(suggestion: CampaignOptimizationSuggestion) {
  const target = suggestion.target;
  return [
    target.topicId ? `topic:${target.topicId}` : '',
    target.calendarItemId ? `item:${target.calendarItemId}` : '',
    target.contentId ? `content:${target.contentId}` : '',
    target.publishJobId ? `job:${target.publishJobId}` : '',
    target.mediaAccountId ? `account:${target.mediaAccountId}` : '',
    target.windowKey ? `window:${target.windowKey}` : '',
  ].filter(Boolean).join(' / ') || '-';
}

function campaignGenerationDialogKeywords(campaign: Campaign | null, item: CampaignCalendarItem) {
  return splitKeywords(
    [
      item.title,
      item.brief,
      item.channel,
      item.contentType,
      campaign?.goal ?? '',
      ...(campaign?.products ?? []),
      ...(campaign?.targetAudiences ?? []),
    ].join(', '),
  ).join(', ');
}

function canGenerateCampaignCalendarItemContent(item: CampaignCalendarItem) {
  return !item.contentId && !item.publishScheduleId && !item.publishJobId && !['scheduled', 'published', 'skipped', 'canceled'].includes(item.status);
}

function canCreateCampaignCalendarItemPublishLink(item: CampaignCalendarItem) {
  return (
    Boolean(item.contentId) &&
    !item.publishScheduleId &&
    !item.publishJobId &&
    !['scheduled', 'published', 'skipped', 'canceled'].includes(item.status) &&
    (!item.approvalRequired || item.approvalStatus === 'approved')
  );
}

function campaignPublishLinkInputValue(item?: CampaignCalendarItem | null) {
  if (item?.publishWindowStartAt) {
    return isoToDatetimeLocalInput(item.publishWindowStartAt);
  }
  return defaultScheduleInputValue();
}

function campaignScopeLabel(campaign: Campaign | null) {
  if (!campaign) {
    return '-';
  }
  return campaign.mediaAccountIds.length > 0 ? `${campaign.mediaAccountIds.length} 个指定账号` : '全部工作区账号';
}

function metadataText(value: Record<string, unknown>) {
  const text = JSON.stringify(value ?? {}, null, 2);
  return text === '{}' ? '-' : text;
}

function normalizeDraftTopic(topic: CampaignPlanDraftTopic): CampaignPlanDraftTopic {
  return {
    ...topic,
    title: topic.title.trim(),
    brief: topic.brief.trim(),
    contentType: topic.contentType.trim() || 'article',
    targetAudience: topic.targetAudience.trim(),
    funnelStage: topic.funnelStage.trim(),
    keywords: topic.keywords.map((keyword) => keyword.trim()).filter(Boolean),
    status: topic.status === 'planned' ? 'planned' : 'idea',
    accountScope: {
      mediaAccountIds: topic.accountScope?.mediaAccountIds ?? [],
      channels: topic.accountScope?.channels ?? [],
    },
    metadata: topic.metadata ?? {},
  };
}

function normalizeDraftCalendarItem(item: CampaignPlanDraftCalendarItem): CampaignPlanDraftCalendarItem {
  return {
    ...item,
    title: item.title.trim(),
    brief: item.brief.trim(),
    contentType: item.contentType.trim() || 'article',
    channel: item.channel.trim(),
    mediaAccountId: item.mediaAccountId.trim(),
    status: 'planned',
    approvalStatus: item.approvalRequired ? item.approvalStatus || 'pending' : item.approvalStatus || '',
    metadata: item.metadata ?? {},
  };
}

function topicTitle(topics: CampaignTopic[], topicId: string) {
  return topics.find((topic) => topic.id === topicId)?.title ?? (topicId || '-');
}

function defaultPlanForm(campaign?: Campaign | null, accountIds: string[] = []): PlanFormState {
  return {
    theme: campaign?.goal || campaign?.name || '',
    constraints: '',
    targetAudiences: campaign?.targetAudiences.join(', ') ?? '',
    products: campaign?.products.join(', ') ?? '',
    channels: campaign?.channels.join(', ') ?? '',
    contentTypes: 'article, xiaohongshu_long_article',
    successMetrics: campaign?.successMetrics.join(', ') || 'impression, engagement, conversion',
    accountScopeMode: campaign && campaign.mediaAccountIds.length > 0 ? 'custom' : 'all',
    accountScopeMediaAccountIds: accountIds,
    accountScopeChannels: campaign?.channels.join(', ') ?? '',
    planningStartAt: '',
    planningEndAt: '',
    operatorNotes: '',
  };
}

function defaultCampaignCopyForm(campaign?: Campaign | null): CampaignCopyFormState {
  return {
    name: campaign?.name ? `${campaign.name} 复制` : '',
    description: '',
    goal: '',
    status: 'draft',
    copyTopics: true,
    copyCalendarItems: true,
    copyAccountScope: true,
    copyCampaignWindow: false,
    copyCalendarWindows: false,
    includeCanceledOrSkippedItems: false,
    approvalStrategy: 'reset_pending',
    operatorNotes: '',
  };
}

export function CampaignWorkbench({ token, workspaceId, data, onChanged }: CampaignWorkbenchProps) {
  const theme = useTheme();
  const fullScreenDialog = useMediaQuery(theme.breakpoints.down('sm'));
  const detailRequestRef = useRef(0);
  const [campaignState, setCampaignState] = useState<ListState<Campaign>>(() => emptyListState<Campaign>());
  const [topicsState, setTopicsState] = useState<ListState<CampaignTopic>>(() => emptyListState<CampaignTopic>());
  const [calendarState, setCalendarState] = useState<ListState<CampaignCalendarItem>>(() => emptyListState<CampaignCalendarItem>());
  const [reportState, setReportState] = useState<ItemState<CampaignReportSummary>>(() => emptyItemState<CampaignReportSummary>());
  const [optimizationState, setOptimizationState] = useState<ItemState<CampaignOptimizationSuggestionsResponse>>(() => emptyItemState<CampaignOptimizationSuggestionsResponse>());
  const [selectedCampaignId, setSelectedCampaignId] = useState('');
  const [loadedCampaignId, setLoadedCampaignId] = useState('');
  const [activeTab, setActiveTab] = useState<CampaignTab>('overview');
  const [installedSkillPackages, setInstalledSkillPackages] = useState<InstalledSkillPackage[]>([]);
  const [pageError, setPageError] = useState<string | null>(null);
  const [successNotice, setSuccessNotice] = useState<string | null>(null);
  const [copyWarnings, setCopyWarnings] = useState<string[]>([]);
  const [submitting, setSubmitting] = useState(false);

  const [campaignDialogOpen, setCampaignDialogOpen] = useState(false);
  const [campaignForm, setCampaignForm] = useState<CampaignFormState>({
    name: '',
    goal: '',
    products: '',
    targetAudiences: '',
    channels: '小红书',
    budgetCents: '0',
    contentQuota: '8',
    accountScopeMode: 'all',
    mediaAccountIds: [],
  });
  const [copyDialogOpen, setCopyDialogOpen] = useState(false);
  const [copyDialogError, setCopyDialogError] = useState<string | null>(null);
  const [copyForm, setCopyForm] = useState<CampaignCopyFormState>(() => defaultCampaignCopyForm());
  const [optimizationDialogSuggestion, setOptimizationDialogSuggestion] = useState<CampaignOptimizationSuggestion | null>(null);
  const [optimizationDialogError, setOptimizationDialogError] = useState<string | null>(null);
  const [optimizationWarnings, setOptimizationWarnings] = useState<string[]>([]);
  const [optimizationForm, setOptimizationForm] = useState<OptimizationApplyFormState>(() => defaultOptimizationApplyForm());
  const [topicForm, setTopicForm] = useState({
    title: '',
    brief: '',
    contentType: 'article',
    targetAudience: '',
    funnelStage: '',
    keywords: '',
  });
  const [calendarDialogOpen, setCalendarDialogOpen] = useState(false);
  const [calendarForm, setCalendarForm] = useState({
    title: '',
    brief: '',
    contentType: 'xiaohongshu_long_article',
    channel: 'xiaohongshu',
    mediaAccountId: '',
    topicId: '',
    publishWindowStartAt: '',
    publishWindowEndAt: '',
  });
  const [enrollDialogOpen, setEnrollDialogOpen] = useState(false);
  const [enrollmentForm, setEnrollmentForm] = useState({
    contentId: '',
    mediaAccountId: '',
    channel: '',
    publishWindowStartAt: '',
    publishWindowEndAt: '',
    title: '',
    brief: '',
  });

  const [planForm, setPlanForm] = useState<PlanFormState>(() => defaultPlanForm());
  const [planDraft, setPlanDraft] = useState<CampaignPlanDraftResponse | null>(null);
  const [planDraftCampaignId, setPlanDraftCampaignId] = useState('');
  const [draftTopics, setDraftTopics] = useState<CampaignPlanDraftTopic[]>([]);
  const [draftCalendarItems, setDraftCalendarItems] = useState<CampaignPlanDraftCalendarItem[]>([]);
  const [acceptedTopicClientIds, setAcceptedTopicClientIds] = useState<string[]>([]);
  const [acceptedCalendarClientIds, setAcceptedCalendarClientIds] = useState<string[]>([]);
  const [planError, setPlanError] = useState<string | null>(null);
  const [draftLoading, setDraftLoading] = useState(false);
  const [draftConfirming, setDraftConfirming] = useState(false);

  const [rowDetailItem, setRowDetailItem] = useState<CampaignCalendarItem | null>(null);
  const [calendarDialogError, setCalendarDialogError] = useState<string | null>(null);
  const [enrollmentDialogError, setEnrollmentDialogError] = useState<string | null>(null);
  const [generationDialogItem, setGenerationDialogItem] = useState<CampaignCalendarItem | null>(null);
  const [generationDialogError, setGenerationDialogError] = useState<string | null>(null);
  const [generationForm, setGenerationForm] = useState({
    keywords: '',
    contentType: 'article',
    knowledgeBaseIds: [] as string[],
    skillPackageVersionId: '',
    operatorNotes: '',
  });
  const [publishLinkDialogItem, setPublishLinkDialogItem] = useState<CampaignCalendarItem | null>(null);
  const [publishLinkForm, setPublishLinkForm] = useState({
    name: '',
    mediaAccountId: '',
    frequency: 'once' as PublishScheduleFrequency,
    nextRunAt: defaultScheduleInputValue(),
    operatorNotes: '',
  });
  const [publishLinkError, setPublishLinkError] = useState<string | null>(null);

  const selectedCampaign = campaignState.items.find((item) => item.id === selectedCampaignId) ?? null;
  const report = reportState.item;
  const optimization = optimizationState.item;
  const detailLoading =
    topicsState.loading ||
    calendarState.loading ||
    reportState.loading ||
    optimizationState.loading ||
    Boolean(selectedCampaignId && loadedCampaignId !== selectedCampaignId);
  const selectedCampaignBusy = campaignState.loading || detailLoading;
  const hasUsableSelectedCampaign = Boolean(selectedCampaignId) && !selectedCampaignBusy;
  const planDraftMismatched = Boolean(planDraft && planDraftCampaignId && planDraftCampaignId !== selectedCampaignId);
  const detailErrors = [topicsState.error, calendarState.error, reportState.error, optimizationState.error].filter(Boolean) as string[];
  const canCopySelectedCampaign = hasUsableSelectedCampaign && detailErrors.length === 0;
  const optimizationApplyUnavailable =
    !selectedCampaignId ||
    detailLoading ||
    detailErrors.length > 0 ||
    !optimization ||
    optimization.campaignId !== selectedCampaignId ||
    loadedCampaignId !== selectedCampaignId;
  const optimizationWindowInvalid = useMemo(() => {
    if (!optimizationDialogSuggestion) {
      return false;
    }
    const startRaw = optimizationForm.publishWindowStartAt;
    const endRaw = optimizationForm.publishWindowEndAt;
    if (optimizationDialogSuggestion.action === 'reschedule_item' && (!startRaw || !endRaw)) {
      return true;
    }
    if (!startRaw && !endRaw) {
      return false;
    }
    if (!startRaw || !endRaw) {
      return true;
    }
    const start = new Date(startRaw).getTime();
    const end = new Date(endRaw).getTime();
    return Number.isNaN(start) || Number.isNaN(end) || end <= start;
  }, [optimizationDialogSuggestion, optimizationForm.publishWindowEndAt, optimizationForm.publishWindowStartAt]);

  const campaignScopedAccounts = useMemo(
    () =>
      selectedCampaign && selectedCampaign.mediaAccountIds.length > 0
        ? data.mediaAccounts.filter((account) => selectedCampaign.mediaAccountIds.includes(account.id))
        : data.mediaAccounts,
    [data.mediaAccounts, selectedCampaign],
  );
  const campaignChannelOptions = useMemo(() => selectedCampaign?.channels.filter(Boolean) ?? [], [selectedCampaign]);
  const publishLinkAccountOptions = useMemo(() => {
    if (!publishLinkDialogItem) {
      return campaignScopedAccounts;
    }
    if (publishLinkDialogItem.mediaAccountId) {
      return data.mediaAccounts.filter((account) => account.id === publishLinkDialogItem.mediaAccountId);
    }
    return campaignScopedAccounts;
  }, [campaignScopedAccounts, data.mediaAccounts, publishLinkDialogItem]);

  const contentBackedItems = useMemo(() => calendarState.items.filter((item) => Boolean(item.contentId)), [calendarState.items]);
  const rowsWithoutContent = useMemo(() => calendarState.items.filter((item) => !item.contentId), [calendarState.items]);
  const canGenerateCalendarItem = useCallback(
    (item: CampaignCalendarItem) => {
      const requiresScopedAccount = (selectedCampaign?.mediaAccountIds.length ?? 0) > 0;
      return canGenerateCampaignCalendarItemContent(item) && (!requiresScopedAccount || Boolean(item.mediaAccountId));
    },
    [selectedCampaign],
  );
  const canPublishCalendarItem = useCallback(
    (item: CampaignCalendarItem) => {
      const effectivePublishAccount = item.mediaAccountId || campaignScopedAccounts[0]?.id || '';
      return canCreateCampaignCalendarItemPublishLink(item) && Boolean(effectivePublishAccount);
    },
    [campaignScopedAccounts],
  );
  const publishReadyItems = useMemo(() => calendarState.items.filter((item) => canPublishCalendarItem(item)), [calendarState.items, canPublishCalendarItem]);
  const approvalBlockers = useMemo(
    () => calendarState.items.filter((item) => item.approvalRequired && item.approvalStatus !== 'approved'),
    [calendarState.items],
  );
  const accountScopedIds = useMemo(() => new Set(campaignScopedAccounts.map((account) => account.id)), [campaignScopedAccounts]);
  const accountCoverage = useMemo(
    () =>
      campaignScopedAccounts.map((account) => ({
        account,
        plannedCount: calendarState.items.filter((item) => item.mediaAccountId === account.id).length,
        contentCount: calendarState.items.filter((item) => item.mediaAccountId === account.id && item.contentId).length,
        publishLinkedCount: calendarState.items.filter((item) => item.mediaAccountId === account.id && (item.publishScheduleId || item.publishJobId)).length,
      })),
    [calendarState.items, campaignScopedAccounts],
  );
  const channelCoverage = useMemo(
    () =>
      (selectedCampaign?.channels ?? []).map((channel) => ({
        channel,
        plannedCount: calendarState.items.filter((item) => item.channel === channel).length,
      })),
    [calendarState.items, selectedCampaign],
  );
  const copySourceCounts = useMemo(
    () => ({
      topics: topicsState.items.length,
      calendarItems: calendarState.items.length,
      contentLinked: calendarState.items.filter((item) => Boolean(item.contentId)).length,
      publishLinked: calendarState.items.filter((item) => Boolean(item.publishScheduleId || item.publishJobId)).length,
      terminalRows: calendarState.items.filter((item) => ['scheduled', 'published', 'skipped', 'canceled'].includes(item.status)).length,
    }),
    [calendarState.items, topicsState.items],
  );
  const nextActions = useMemo(() => {
    const actions: Array<{ id: string; title: string; detail: string; item?: CampaignCalendarItem; action?: 'generate' | 'publish' }> = [];
    rowsWithoutContent.filter((item) => canGenerateCalendarItem(item)).slice(0, 4).forEach((item) => {
      actions.push({ id: `generate_${item.id}`, title: item.title, detail: '缺少内容稿件', item, action: 'generate' });
    });
    publishReadyItems.slice(0, 4).forEach((item) => {
      actions.push({ id: `publish_${item.id}`, title: item.title, detail: '可创建发布计划', item, action: 'publish' });
    });
    approvalBlockers.slice(0, 4).forEach((item) => {
      actions.push({ id: `approval_${item.id}`, title: item.title, detail: `审核状态：${item.approvalStatus || 'pending'}`, item });
    });
    return actions.slice(0, 8);
  }, [approvalBlockers, canGenerateCalendarItem, publishReadyItems, rowsWithoutContent]);

  const clearDraftState = useCallback((resetForm = false) => {
    setPlanDraft(null);
    setPlanDraftCampaignId('');
    setDraftTopics([]);
    setDraftCalendarItems([]);
    setAcceptedTopicClientIds([]);
    setAcceptedCalendarClientIds([]);
    setPlanError(null);
    setDraftLoading(false);
    setDraftConfirming(false);
    if (resetForm) {
      setPlanForm(defaultPlanForm());
    }
  }, []);

  const clearWorkflowDialogs = useCallback(() => {
    setCampaignDialogOpen(false);
    setCopyDialogOpen(false);
    setCopyDialogError(null);
    setCalendarDialogOpen(false);
    setCalendarDialogError(null);
    setEnrollDialogOpen(false);
    setEnrollmentDialogError(null);
    setRowDetailItem(null);
    setGenerationDialogItem(null);
    setGenerationDialogError(null);
    setPublishLinkDialogItem(null);
    setPublishLinkError(null);
    setOptimizationDialogSuggestion(null);
    setOptimizationDialogError(null);
  }, []);

  useLayoutEffect(() => {
    detailRequestRef.current += 1;
    setCampaignState(emptyListState<Campaign>());
    setTopicsState(emptyListState<CampaignTopic>());
    setCalendarState(emptyListState<CampaignCalendarItem>());
    setReportState(emptyItemState<CampaignReportSummary>());
    setOptimizationState(emptyItemState<CampaignOptimizationSuggestionsResponse>());
    setSelectedCampaignId('');
    setLoadedCampaignId('');
    setActiveTab('overview');
    setInstalledSkillPackages([]);
    setPageError(null);
    setSuccessNotice(null);
    setCopyWarnings([]);
    setOptimizationWarnings([]);
    setSubmitting(false);
    setCopyForm(defaultCampaignCopyForm());
    clearDraftState(true);
    clearWorkflowDialogs();
  }, [token, workspaceId, clearDraftState, clearWorkflowDialogs]);

  const loadCampaigns = useCallback(
    async (preferredCampaignId?: string) => {
      setCampaignState((current) => ({ ...current, loading: true, error: null }));
      setPageError(null);
      try {
        const campaigns = await fetchCampaigns(token, workspaceId);
        setCampaignState({ items: campaigns, loading: false, error: null });
        setSelectedCampaignId((current) => {
          if (preferredCampaignId && campaigns.some((campaign) => campaign.id === preferredCampaignId)) {
            return preferredCampaignId;
          }
          if (campaigns.some((campaign) => campaign.id === current)) {
            return current;
          }
          return campaigns[0]?.id ?? '';
        });
      } catch (err) {
        const message = errorMessage(err, '战役加载失败');
        setCampaignState((current) => ({ ...current, loading: false, error: message }));
        setPageError(message);
      }
    },
    [token, workspaceId],
  );

  const refreshSelectedCampaignDetails = useCallback(
    async (showLoading = true) => {
      const campaignId = selectedCampaignId;
      const requestId = detailRequestRef.current + 1;
      detailRequestRef.current = requestId;
      if (!campaignId) {
        setTopicsState(emptyListState<CampaignTopic>());
        setCalendarState(emptyListState<CampaignCalendarItem>());
        setReportState(emptyItemState<CampaignReportSummary>());
        setOptimizationState(emptyItemState<CampaignOptimizationSuggestionsResponse>());
        setLoadedCampaignId('');
        return;
      }
      if (showLoading) {
        setTopicsState((current) => ({ ...current, loading: true, error: null }));
        setCalendarState((current) => ({ ...current, loading: true, error: null }));
        setReportState((current) => ({ ...current, loading: true, error: null }));
        setOptimizationState((current) => ({ ...current, loading: true, error: null }));
      } else {
        setTopicsState((current) => ({ ...current, error: null }));
        setCalendarState((current) => ({ ...current, error: null }));
        setReportState((current) => ({ ...current, error: null }));
        setOptimizationState((current) => ({ ...current, error: null }));
      }
      try {
        const [topics, calendarItems, summary, optimizationSuggestions] = await Promise.all([
          fetchCampaignTopics(token, workspaceId, campaignId),
          fetchCampaignCalendarItems(token, workspaceId, campaignId),
          fetchCampaignReportSummary(token, workspaceId, campaignId),
          fetchCampaignOptimizationSuggestions(token, workspaceId, campaignId),
        ]);
        if (detailRequestRef.current !== requestId) {
          return;
        }
        setTopicsState({ items: topics, loading: false, error: null });
        setCalendarState({ items: calendarItems, loading: false, error: null });
        setReportState({ item: summary, loading: false, error: null });
        setOptimizationState({ item: optimizationSuggestions, loading: false, error: null });
        setLoadedCampaignId(campaignId);
      } catch (err) {
        if (detailRequestRef.current !== requestId) {
          return;
        }
        const message = errorMessage(err, '战役明细加载失败');
        setTopicsState((current) => ({ ...current, loading: false, error: message }));
        setCalendarState((current) => ({ ...current, loading: false, error: message }));
        setReportState((current) => ({ ...current, loading: false, error: message }));
        setOptimizationState({ item: null, loading: false, error: message });
        setLoadedCampaignId('');
        setPageError(message);
      }
    },
    [selectedCampaignId, token, workspaceId],
  );

  useEffect(() => {
    void loadCampaigns();
  }, [loadCampaigns]);

  useEffect(() => {
    void refreshSelectedCampaignDetails();
  }, [refreshSelectedCampaignDetails]);

  useEffect(() => {
    let mounted = true;
    fetchInstalledSkillPackages(token, workspaceId)
      .then((items) => {
        if (mounted) {
          setInstalledSkillPackages(items);
        }
      })
      .catch((err) => {
        if (mounted) {
          setPageError(errorMessage(err, '技能包加载失败'));
        }
      });
    return () => {
      mounted = false;
    };
  }, [token, workspaceId]);

  useEffect(() => {
    setCalendarForm((current) => ({
      ...current,
      channel:
        campaignChannelOptions.length === 0 || campaignChannelOptions.includes(current.channel)
          ? current.channel
          : campaignChannelOptions[0] ?? '',
      mediaAccountId:
        !current.mediaAccountId || campaignScopedAccounts.some((account) => account.id === current.mediaAccountId)
          ? current.mediaAccountId
          : '',
    }));
    setEnrollmentForm((current) => ({
      ...current,
      channel:
        campaignChannelOptions.length === 0 || campaignChannelOptions.includes(current.channel)
          ? current.channel
          : campaignChannelOptions[0] ?? '',
      mediaAccountId:
        !current.mediaAccountId || campaignScopedAccounts.some((account) => account.id === current.mediaAccountId)
          ? current.mediaAccountId
          : '',
    }));
  }, [campaignChannelOptions, campaignScopedAccounts]);

  useEffect(() => {
    clearDraftState(false);
    clearWorkflowDialogs();
    setPlanForm(defaultPlanForm(selectedCampaign, campaignScopedAccounts.map((account) => account.id)));
  }, [selectedCampaignId, selectedCampaign, campaignScopedAccounts, clearDraftState, clearWorkflowDialogs]);

  const submitCampaign = async () => {
    if (!campaignForm.name.trim()) {
      setPageError('请填写战役名称');
      return;
    }
    if (campaignForm.accountScopeMode === 'custom' && campaignForm.mediaAccountIds.length === 0) {
      setPageError('请选择至少一个指定媒体账号，或切换为全部工作区账号');
      return;
    }
    setSubmitting(true);
    setPageError(null);
    try {
      const created = await createCampaign(token, workspaceId, {
        name: campaignForm.name.trim(),
        goal: campaignForm.goal.trim(),
        products: commaValue(campaignForm.products),
        targetAudiences: commaValue(campaignForm.targetAudiences),
        channels: commaValue(campaignForm.channels),
        budgetCents: Number(campaignForm.budgetCents || 0),
        contentQuota: Number(campaignForm.contentQuota || 0),
        status: 'planned',
        mediaAccountIds: campaignForm.accountScopeMode === 'custom' ? campaignForm.mediaAccountIds : [],
        successMetrics: ['impression', 'engagement', 'conversion'],
      });
      setCampaignForm({
        name: '',
        goal: '',
        products: '',
        targetAudiences: '',
        channels: '小红书',
        budgetCents: '0',
        contentQuota: '8',
        accountScopeMode: 'all',
        mediaAccountIds: [],
      });
      setCampaignDialogOpen(false);
      await loadCampaigns(created.id);
      setActiveTab('overview');
    } catch (err) {
      setPageError(errorMessage(err, '战役创建失败'));
    } finally {
      setSubmitting(false);
    }
  };

  const refreshWorkbench = async () => {
    await loadCampaigns(selectedCampaignId || undefined);
    await refreshSelectedCampaignDetails(false);
  };

  const refreshDetailsOnConflict = async (err: unknown) => {
    if (isConflictError(err)) {
      await refreshSelectedCampaignDetails(false);
    }
  };

  const applyCopiedCampaignDetails = (response: CampaignCopyResponse) => {
    detailRequestRef.current += 1;
    setTopicsState({ items: response.topics ?? [], loading: false, error: null });
    setCalendarState({ items: response.calendarItems ?? [], loading: false, error: null });
    setReportState(emptyItemState<CampaignReportSummary>());
    setOptimizationState(emptyItemState<CampaignOptimizationSuggestionsResponse>());
    setLoadedCampaignId(response.campaign.id);
  };

  const submitCampaignCopy = async () => {
    if (!selectedCampaign) {
      setCopyDialogError('请先选择战役');
      return;
    }
    if (!canCopySelectedCampaign) {
      setCopyDialogError('战役详情尚未完整加载，请刷新后再复制。');
      return;
    }
    if (!copyForm.name.trim()) {
      setCopyDialogError('请填写新战役名称');
      return;
    }
    setSubmitting(true);
    setCopyDialogError(null);
    setPageError(null);
    try {
      const response = await copyCampaign(token, workspaceId, selectedCampaign.id, {
        name: copyForm.name.trim(),
        description: copyForm.description.trim() || undefined,
        goal: copyForm.goal.trim() || undefined,
        status: copyForm.status,
        copyTopics: copyForm.copyTopics,
        copyCalendarItems: copyForm.copyCalendarItems,
        copyAccountScope: copyForm.copyAccountScope,
        copyCampaignWindow: copyForm.copyCampaignWindow,
        copyCalendarWindows: copyForm.copyCalendarWindows,
        includeCanceledOrSkippedItems: copyForm.includeCanceledOrSkippedItems,
        approvalStrategy: copyForm.approvalStrategy,
        metadata: {
          uiSource: 'campaigns_view',
        },
        attribution: {
          source: 'workspace_campaign_workbench',
          entryPoint: 'campaign_copy',
          operatorNotes: copyForm.operatorNotes.trim(),
        },
      });
      setCopyDialogOpen(false);
      setCopyForm(defaultCampaignCopyForm(response.campaign));
      setSuccessNotice(`已复制为安全草稿：${response.campaign.name}`);
      setCopyWarnings(response.warnings ?? []);
      await loadCampaigns(response.campaign.id);
      applyCopiedCampaignDetails(response);
      setActiveTab(response.calendarItems.length > 0 ? 'plan' : 'topics');
    } catch (err) {
      setCopyDialogError(errorMessage(err, '复制战役失败'));
    } finally {
      setSubmitting(false);
    }
  };

  const submitTopic = async () => {
    if (!selectedCampaignId || !topicForm.title.trim()) {
      setPageError('请选择战役并填写选题标题');
      return;
    }
    setSubmitting(true);
    setPageError(null);
    try {
      await createCampaignTopic(token, workspaceId, selectedCampaignId, {
        title: topicForm.title.trim(),
        brief: topicForm.brief.trim(),
        contentType: topicForm.contentType.trim() || 'article',
        targetAudience: topicForm.targetAudience.trim(),
        funnelStage: topicForm.funnelStage.trim(),
        keywords: commaValue(topicForm.keywords),
        status: 'idea',
        metadata: {
          source: 'workspace_campaign_workbench',
        },
      });
      setTopicForm({ title: '', brief: '', contentType: 'article', targetAudience: '', funnelStage: '', keywords: '' });
      await refreshSelectedCampaignDetails(false);
    } catch (err) {
      setPageError(errorMessage(err, '选题创建失败'));
    } finally {
      setSubmitting(false);
    }
  };

  const submitCalendarItem = async () => {
    if (!selectedCampaignId || !calendarForm.title.trim()) {
      setCalendarDialogError('请选择战役并填写排期标题');
      return;
    }
    setSubmitting(true);
    setCalendarDialogError(null);
    try {
      await createCampaignCalendarItem(token, workspaceId, selectedCampaignId, {
        topicId: calendarForm.topicId || undefined,
        title: calendarForm.title.trim(),
        brief: calendarForm.brief.trim(),
        channel: calendarForm.channel.trim(),
        mediaAccountId: calendarForm.mediaAccountId || undefined,
        contentType: calendarForm.contentType.trim() || 'article',
        publishWindowStartAt: datetimeLocalToISOString(calendarForm.publishWindowStartAt),
        publishWindowEndAt: datetimeLocalToISOString(calendarForm.publishWindowEndAt),
        status: 'planned',
        approvalRequired: true,
        approvalStatus: 'pending',
        metadata: {
          source: 'workspace_campaign_workbench',
        },
      });
      setCalendarForm({
        title: '',
        brief: '',
        contentType: 'xiaohongshu_long_article',
        channel: campaignChannelOptions[0] ?? 'xiaohongshu',
        mediaAccountId: '',
        topicId: '',
        publishWindowStartAt: '',
        publishWindowEndAt: '',
      });
      closeCalendarDialog();
      await refreshSelectedCampaignDetails(false);
    } catch (err) {
      setCalendarDialogError(errorMessage(err, '排期创建失败'));
    } finally {
      setSubmitting(false);
    }
  };

  const submitEnrollment = async () => {
    if (
      !selectedCampaignId ||
      !enrollmentForm.contentId ||
      !enrollmentForm.mediaAccountId ||
      !enrollmentForm.channel.trim() ||
      !enrollmentForm.publishWindowStartAt
    ) {
      setEnrollmentDialogError('请选择战役、内容、账号、渠道和发布时间窗开始时间');
      return;
    }
    setSubmitting(true);
    setEnrollmentDialogError(null);
    try {
      await enrollCampaignContent(token, workspaceId, selectedCampaignId, {
        contentId: enrollmentForm.contentId,
        mediaAccountId: enrollmentForm.mediaAccountId,
        channel: enrollmentForm.channel.trim(),
        publishWindowStartAt: datetimeLocalToISOString(enrollmentForm.publishWindowStartAt),
        publishWindowEndAt: datetimeLocalToISOString(enrollmentForm.publishWindowEndAt),
        title: enrollmentForm.title.trim() || undefined,
        brief: enrollmentForm.brief.trim() || undefined,
        attribution: {
          source: 'workspace_campaign_workbench',
          entryPoint: 'existing_content_enrollment',
          operatorNotes: enrollmentForm.brief.trim(),
        },
      });
      setEnrollmentForm({
        contentId: '',
        mediaAccountId: '',
        channel: '',
        publishWindowStartAt: '',
        publishWindowEndAt: '',
        title: '',
        brief: '',
      });
      closeEnrollmentDialog();
      await refreshSelectedCampaignDetails(false);
    } catch (err) {
      setEnrollmentDialogError(errorMessage(err, '加入已有内容失败'));
    } finally {
      setSubmitting(false);
    }
  };

  const submitPlanDraft = async () => {
    if (!selectedCampaign) {
      setPlanError('请先选择战役');
      setActiveTab('plan');
      return;
    }
    const theme = planForm.theme.trim() || selectedCampaign.goal || selectedCampaign.name;
    if (!theme.trim()) {
      setPlanError('请填写计划主题');
      return;
    }
    setDraftLoading(true);
    setPlanError(null);
    setPageError(null);
    try {
      const targetAudiences = commaValue(planForm.targetAudiences);
      const products = commaValue(planForm.products);
      const channels = commaValue(planForm.channels);
      const contentTypes = commaValue(planForm.contentTypes);
      const successMetrics = commaValue(planForm.successMetrics);
      const accountScopeMediaAccountIds =
        planForm.accountScopeMode === 'custom' ? planForm.accountScopeMediaAccountIds : campaignScopedAccounts.map((account) => account.id);
      const accountScopeChannels = commaValue(planForm.accountScopeChannels);
      const draft = await createCampaignPlanDraft(token, workspaceId, {
        campaignId: selectedCampaign.id,
        theme,
        constraints: commaValue(planForm.constraints),
        targetAudiences,
        products,
        channels,
        contentTypes: contentTypes.length > 0 ? contentTypes : ['article'],
        successMetrics,
        accountScope: {
          mediaAccountIds: accountScopeMediaAccountIds,
          channels: accountScopeChannels.length > 0 ? accountScopeChannels : channels,
        },
        planningWindow: {
          startAt: datetimeLocalToISOString(planForm.planningStartAt),
          endAt: datetimeLocalToISOString(planForm.planningEndAt),
        },
        metadata: {
          uiSource: 'campaigns_view',
        },
        attribution: {
          source: 'workspace_campaign_workbench',
          entryPoint: 'campaign_plan_draft',
          operatorNotes: planForm.operatorNotes.trim(),
        },
      });
      setPlanDraft(draft);
      setPlanDraftCampaignId(draft.campaignId || selectedCampaign.id);
      setDraftTopics(draft.draftTopics);
      setDraftCalendarItems(draft.draftCalendarItems);
      setAcceptedTopicClientIds(draft.draftTopics.map((topic) => topic.clientId));
      setAcceptedCalendarClientIds(draft.draftCalendarItems.map((item) => item.clientId));
      setActiveTab('plan');
    } catch (err) {
      setPlanError(errorMessage(err, 'AI 计划生成失败'));
    } finally {
      setDraftLoading(false);
    }
  };

  const submitPlanConfirmation = async () => {
    if (!selectedCampaignId || !planDraft) {
      setPlanError('请先生成计划草稿');
      return;
    }
    if (!planDraftCampaignId || planDraftCampaignId !== selectedCampaignId) {
      setPlanError('当前计划草稿不属于已选战役，请重新生成计划');
      return;
    }
    const acceptedCalendarSet = new Set(acceptedCalendarClientIds);
    const selectedCalendarDrafts = draftCalendarItems
      .filter((item) => acceptedCalendarSet.has(item.clientId))
      .map(normalizeDraftCalendarItem);
    if (selectedCalendarDrafts.length === 0) {
      setPlanError('请至少选择一个排期草稿');
      return;
    }
    const requiredTopicClientIds = new Set(selectedCalendarDrafts.map((item) => item.topicClientId));
    const acceptedTopicSet = new Set([...acceptedTopicClientIds, ...requiredTopicClientIds]);
    const selectedTopicDrafts = draftTopics
      .filter((topic) => acceptedTopicSet.has(topic.clientId))
      .map(normalizeDraftTopic);
    const topicClientIds = new Set(selectedTopicDrafts.map((topic) => topic.clientId));
    if (selectedCalendarDrafts.some((item) => !topicClientIds.has(item.topicClientId))) {
      setPlanError('排期草稿引用了不存在的选题草稿');
      return;
    }
    setDraftConfirming(true);
    setPlanError(null);
    setPageError(null);
    try {
      await createCampaignPlanConfirmation(token, workspaceId, planDraftCampaignId, {
        draftTopics: selectedTopicDrafts,
        draftCalendarItems: selectedCalendarDrafts,
        attribution: {
          source: 'workspace_campaign_workbench',
          entryPoint: 'campaign_plan_confirmation',
          requestId: planDraft.attribution?.requestId,
          operatorNotes: planForm.operatorNotes.trim(),
        },
        metadata: {
          uiSource: 'campaigns_view',
          acceptedTopicClientIds: selectedTopicDrafts.map((topic) => topic.clientId),
          acceptedCalendarClientIds: selectedCalendarDrafts.map((item) => item.clientId),
        },
        sourceDraft: {
          campaignId: planDraft.campaignId,
          theme: planDraft.theme,
          provenance: { ...planDraft.provenance },
        },
      });
      clearDraftState(false);
      await refreshSelectedCampaignDetails(false);
      setActiveTab('topics');
    } catch (err) {
      await refreshDetailsOnConflict(err);
      setPlanError(errorMessage(err, '计划确认失败'));
    } finally {
      setDraftConfirming(false);
    }
  };

  const openGenerationDialog = (item: CampaignCalendarItem) => {
    setGenerationDialogItem(item);
    setGenerationDialogError(null);
    setGenerationForm({
      keywords: campaignGenerationDialogKeywords(selectedCampaign, item),
      contentType: item.contentType || 'article',
      knowledgeBaseIds: data.knowledgeBases.map((base) => base.id),
      skillPackageVersionId: '',
      operatorNotes: '',
    });
  };

  const openCalendarDialog = () => {
    setCalendarDialogError(null);
    setCalendarDialogOpen(true);
  };

  const openCopyDialog = () => {
    if (!canCopySelectedCampaign) {
      setPageError('战役详情尚未完整加载，请刷新后再复制。');
      return;
    }
    setCopyDialogError(null);
    setCopyWarnings([]);
    setSuccessNotice(null);
    setCopyForm(defaultCampaignCopyForm(selectedCampaign));
    setCopyDialogOpen(true);
  };

  const closeCopyDialog = () => {
    setCopyDialogError(null);
    setCopyDialogOpen(false);
  };

  const openOptimizationDialog = (suggestion: CampaignOptimizationSuggestion) => {
    if (optimizationApplyUnavailable) {
      setPageError('战役优化数据尚未完整加载，请刷新后再应用。');
      return;
    }
    setOptimizationDialogSuggestion(suggestion);
    setOptimizationDialogError(null);
    setOptimizationForm(defaultOptimizationApplyForm(suggestion));
  };

  const closeOptimizationDialog = () => {
    setOptimizationDialogSuggestion(null);
    setOptimizationDialogError(null);
    setOptimizationForm(defaultOptimizationApplyForm());
  };

  const closeCalendarDialog = () => {
    setCalendarDialogError(null);
    setCalendarDialogOpen(false);
  };

  const openEnrollmentDialog = () => {
    setEnrollmentDialogError(null);
    setEnrollDialogOpen(true);
  };

  const closeEnrollmentDialog = () => {
    setEnrollmentDialogError(null);
    setEnrollDialogOpen(false);
  };

  const closeGenerationDialog = () => {
    setGenerationDialogError(null);
    setGenerationDialogItem(null);
  };

  const submitOptimizationApply = async () => {
    if (!selectedCampaignId || !optimizationDialogSuggestion) {
      setOptimizationDialogError('请选择可应用的优化建议');
      return;
    }
    if (optimizationApplyUnavailable) {
      setOptimizationDialogError('战役优化数据尚未完整加载，请刷新后再应用。');
      return;
    }
    if (optimizationWindowInvalid) {
      setOptimizationDialogError('发布时间窗口无效');
      return;
    }
    const suggestion = optimizationDialogSuggestion;
    const proposedChange: Partial<CampaignOptimizationSuggestion['proposedChange']> = {};
    if (suggestion.action === 'add_topic' || suggestion.action === 'reuse_topic') {
      proposedChange.title = optimizationForm.title.trim() || undefined;
      proposedChange.brief = optimizationForm.brief.trim() || undefined;
      proposedChange.contentType = optimizationForm.contentType.trim() || undefined;
      proposedChange.channel = optimizationForm.channel.trim() || undefined;
      proposedChange.mediaAccountId = optimizationForm.mediaAccountId.trim() || undefined;
      proposedChange.publishWindowStartAt = datetimeLocalToISOString(optimizationForm.publishWindowStartAt);
      proposedChange.publishWindowEndAt = datetimeLocalToISOString(optimizationForm.publishWindowEndAt);
    }
    if (suggestion.action === 'reschedule_item') {
      proposedChange.publishWindowStartAt = datetimeLocalToISOString(optimizationForm.publishWindowStartAt);
      proposedChange.publishWindowEndAt = datetimeLocalToISOString(optimizationForm.publishWindowEndAt);
      if (!proposedChange.publishWindowStartAt || !proposedChange.publishWindowEndAt) {
        setOptimizationDialogError('请填写新的发布时间窗口');
        return;
      }
    }
    if ((suggestion.action === 'pause_topic' || suggestion.action === 'reschedule_item') && !optimizationForm.operatorNotes.trim()) {
      setOptimizationDialogError('请填写操作备注');
      return;
    }
    setSubmitting(true);
    setOptimizationDialogError(null);
    setPageError(null);
    try {
      const response = await applyCampaignOptimizationSuggestion(token, workspaceId, selectedCampaignId, suggestion.id, {
        confirmation: true,
        action: suggestion.action,
        proposedChange,
        metadata: {
          uiSource: 'campaigns_view',
        },
        attribution: {
          source: 'workspace_campaign_workbench',
          entryPoint: suggestion.action,
          operatorNotes: optimizationForm.operatorNotes.trim(),
        },
      });
      setOptimizationWarnings(response.warnings ?? []);
      setSuccessNotice(`已应用优化建议：${suggestion.title}`);
      closeOptimizationDialog();
      await refreshSelectedCampaignDetails(false);
      onChanged();
    } catch (err) {
      await refreshDetailsOnConflict(err);
      setOptimizationDialogError(errorMessage(err, '应用优化建议失败'));
    } finally {
      setSubmitting(false);
    }
  };

  const openPublishLinkDialog = (item: CampaignCalendarItem) => {
    setPublishLinkDialogItem(item);
    setPublishLinkError(null);
    setPublishLinkForm({
      name: item.title ? `${item.title}发布计划` : '战役发布计划',
      mediaAccountId: item.mediaAccountId || campaignScopedAccounts[0]?.id || '',
      frequency: 'once' as PublishScheduleFrequency,
      nextRunAt: campaignPublishLinkInputValue(item),
      operatorNotes: '',
    });
  };

  const closePublishLinkDialog = () => {
    setPublishLinkDialogItem(null);
    setPublishLinkError(null);
    setPublishLinkForm({
      name: '',
      mediaAccountId: '',
      frequency: 'once' as PublishScheduleFrequency,
      nextRunAt: defaultScheduleInputValue(),
      operatorNotes: '',
    });
  };

  const submitGeneration = async () => {
    if (!selectedCampaignId || !generationDialogItem) {
      return;
    }
    const keywords = splitKeywords(generationForm.keywords);
    if (keywords.length === 0) {
      setGenerationDialogError('请至少填写一个关键词');
      return;
    }
    setSubmitting(true);
    setGenerationDialogError(null);
    try {
      await generateCampaignCalendarItemContent(token, workspaceId, selectedCampaignId, generationDialogItem.id, {
        keywords,
        contentType: generationForm.contentType,
        knowledgeBaseIds: generationForm.knowledgeBaseIds,
        publishFormatId: generationForm.contentType,
        skillPackageVersionId: generationForm.skillPackageVersionId || undefined,
        attribution: {
          source: 'workspace_campaign_workbench',
          entryPoint: 'campaign_calendar_item_generation',
          knowledgeBaseIds: generationForm.knowledgeBaseIds,
          skillPackageVersionId: generationForm.skillPackageVersionId || undefined,
          operatorNotes: generationForm.operatorNotes.trim(),
        },
      });
      closeGenerationDialog();
      await refreshSelectedCampaignDetails(false);
      onChanged();
    } catch (err) {
      await refreshDetailsOnConflict(err);
      setGenerationDialogError(errorMessage(err, 'AI 生成失败'));
    } finally {
      setSubmitting(false);
    }
  };

  const submitPublishLink = async () => {
    if (!selectedCampaignId || !publishLinkDialogItem) {
      return;
    }
    const effectiveAccountId = publishLinkDialogItem.mediaAccountId || publishLinkForm.mediaAccountId;
    if (!canCreateCampaignCalendarItemPublishLink(publishLinkDialogItem)) {
      setPublishLinkError('当前排期不能创建发布计划');
      return;
    }
    if (!effectiveAccountId || !publishLinkForm.nextRunAt) {
      setPublishLinkError('请选择媒体账号和计划发布时间');
      return;
    }
    setSubmitting(true);
    setPublishLinkError(null);
    setPageError(null);
    try {
      await createCampaignCalendarItemPublishLink(token, workspaceId, selectedCampaignId, publishLinkDialogItem.id, {
        name: publishLinkForm.name.trim() || undefined,
        mediaAccountId: effectiveAccountId,
        frequency: publishLinkForm.frequency,
        nextRunAt: datetimeLocalToISOString(publishLinkForm.nextRunAt) ?? '',
        attribution: {
          source: 'workspace_campaign_workbench',
          entryPoint: 'campaign_calendar_item_publish_link',
          operatorNotes: publishLinkForm.operatorNotes.trim(),
        },
        metadata: {
          uiSource: 'campaigns_view',
        },
      });
      closePublishLinkDialog();
      await refreshSelectedCampaignDetails(false);
      onChanged();
    } catch (err) {
      await refreshDetailsOnConflict(err);
      setPublishLinkError(errorMessage(err, '发布计划创建失败'));
    } finally {
      setSubmitting(false);
    }
  };

  const toggleAcceptedTopic = (clientId: string) => {
    setAcceptedTopicClientIds((current) => {
      if (current.includes(clientId)) {
        setAcceptedCalendarClientIds((calendarIds) =>
          calendarIds.filter((calendarId) => draftCalendarItems.find((item) => item.clientId === calendarId)?.topicClientId !== clientId),
        );
        return current.filter((id) => id !== clientId);
      }
      return [...current, clientId];
    });
  };

  const toggleAcceptedCalendar = (item: CampaignPlanDraftCalendarItem) => {
    setAcceptedCalendarClientIds((current) =>
      current.includes(item.clientId) ? current.filter((id) => id !== item.clientId) : [...current, item.clientId],
    );
    setAcceptedTopicClientIds((current) => (current.includes(item.topicClientId) ? current : [...current, item.topicClientId]));
  };

  const updateDraftTopic = (clientId: string, patch: Partial<CampaignPlanDraftTopic>) => {
    setDraftTopics((current) => current.map((topic) => (topic.clientId === clientId ? { ...topic, ...patch } : topic)));
  };

  const updateDraftCalendarItem = (clientId: string, patch: Partial<CampaignPlanDraftCalendarItem>) => {
    setDraftCalendarItems((current) => current.map((item) => (item.clientId === clientId ? { ...item, ...patch } : item)));
    if (patch.topicClientId) {
      setAcceptedTopicClientIds((current) => (current.includes(patch.topicClientId as string) ? current : [...current, patch.topicClientId as string]));
    }
  };

  const renderCalendarRows = (items: CampaignCalendarItem[], mode: 'content' | 'publish' | 'all' = 'all') => {
    if (detailLoading) {
      return <LoadingRow label="正在加载战役排期" />;
    }
    if (items.length === 0) {
      return <EmptyText>{mode === 'content' ? '暂无已加入内容的排期' : mode === 'publish' ? '暂无发布排期' : '暂无排期'}</EmptyText>;
    }
    return (
      <ProductTable minWidth={1160} size="small">
        <TableHead>
          <TableRow>
            <TableCell>标题</TableCell>
            <TableCell>内容</TableCell>
            <TableCell>账号</TableCell>
            <TableCell>渠道</TableCell>
            <TableCell>状态</TableCell>
            <TableCell>审核</TableCell>
            <TableCell>发布时间窗</TableCell>
            <TableCell>发布链路</TableCell>
            <TableCell>操作</TableCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {items.map((item) => {
            const canGenerate = canGenerateCalendarItem(item);
            const schedule = data.publishSchedules.find((entry) => entry.id === item.publishScheduleId);
            const job = data.publishJobs.find((entry) => entry.id === item.publishJobId);
            const canCreatePublishLink = canPublishCalendarItem(item);
            return (
              <TableRow key={item.id} hover onClick={() => setRowDetailItem(item)} sx={{ cursor: 'pointer' }}>
                <TableCell sx={{ minWidth: 190 }}>
                  <Typography fontWeight={700} sx={wrappingTextSx}>
                    {item.title}
                  </Typography>
                  <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                    {item.brief || item.contentType}
                  </Typography>
                </TableCell>
                <TableCell sx={{ minWidth: 160 }}>
                  <Typography variant="body2" sx={wrappingTextSx}>
                    {item.contentId ? contentName(data.contents, item.contentId) : '-'}
                  </Typography>
                </TableCell>
                <TableCell sx={{ minWidth: 150 }}>{accountName(data.mediaAccounts, item.mediaAccountId)}</TableCell>
                <TableCell sx={{ minWidth: 120 }}>{item.channel || '-'}</TableCell>
                <TableCell>
                  <Chip size="small" label={item.status} color={statusColor(item.status)} />
                </TableCell>
                <TableCell sx={{ minWidth: 120 }}>{item.approvalRequired ? item.approvalStatus || 'required' : '无需审核'}</TableCell>
                <TableCell sx={{ minWidth: 160 }}>
                  <Stack spacing={0.25}>
                    <Typography variant="body2">{item.publishWindowStartAt ? formatDate(item.publishWindowStartAt) : '-'}</Typography>
                    <Typography variant="body2" color="text.secondary">
                      {item.publishWindowEndAt ? formatDate(item.publishWindowEndAt) : '未设结束'}
                    </Typography>
                  </Stack>
                </TableCell>
                <TableCell sx={{ minWidth: 180 }}>
                  {item.publishScheduleId || item.publishJobId ? (
                    <Stack spacing={0.25}>
                      <Typography variant="body2" sx={wrappingTextSx}>
                        {schedule ? formatDate(schedule.nextRunAt) : item.publishScheduleId || '-'}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                        {job ? `${job.status} · ${job.id}` : item.publishJobId || '任务待刷新'}
                      </Typography>
                    </Stack>
                  ) : (
                    <Typography variant="body2" color="text.secondary">
                      未创建
                    </Typography>
                  )}
                </TableCell>
                <TableCell sx={{ minWidth: 210 }}>
                  <Stack direction={{ xs: 'column', sm: 'row' }} spacing={0.75} alignItems={{ xs: 'stretch', sm: 'center' }}>
                    <Button
                      size="small"
                      startIcon={<VisibilityOutlinedIcon />}
                      onClick={(event) => {
                        event.stopPropagation();
                        setRowDetailItem(item);
                      }}
                    >
                      查看
                    </Button>
                    <Button
                      size="small"
                      startIcon={<AutoAwesomeOutlinedIcon />}
                      onClick={(event) => {
                        event.stopPropagation();
                        openGenerationDialog(item);
                      }}
                      disabled={submitting || !hasUsableSelectedCampaign || !canGenerate}
                    >
                      AI生成
                    </Button>
                    <Button
                      size="small"
                      startIcon={<PublishOutlinedIcon />}
                      onClick={(event) => {
                        event.stopPropagation();
                        openPublishLinkDialog(item);
                      }}
                      disabled={submitting || !hasUsableSelectedCampaign || !canCreatePublishLink}
                    >
                      创建发布计划
                    </Button>
                  </Stack>
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </ProductTable>
    );
  };

  const renderOverviewTab = () => (
    <Grid container spacing={2}>
      <Grid size={{ xs: 12, lg: 5 }}>
        <Section title="战役摘要">
          {!selectedCampaign ? (
            <EmptyText>暂无选中的战役</EmptyText>
          ) : (
            <Stack spacing={1}>
              <InfoRow label="目标" value={selectedCampaign.goal || '-'} />
              <InfoRow label="产品" value={arrayText(selectedCampaign.products)} />
              <InfoRow label="受众" value={arrayText(selectedCampaign.targetAudiences)} />
              <InfoRow label="渠道" value={arrayText(selectedCampaign.channels)} />
              <InfoRow label="账号范围" value={campaignScopeLabel(selectedCampaign)} />
              <InfoRow label="预算" value={formatMoney(selectedCampaign.budgetCents, selectedCampaign.currency)} />
              <InfoRow label="内容配额" value={String(selectedCampaign.contentQuota)} />
            </Stack>
          )}
        </Section>
      </Grid>
      <Grid size={{ xs: 12, lg: 4 }}>
        <Section title="当前计数">
          {detailLoading ? (
            <LoadingRow label="正在加载汇总" />
          ) : (
            <Stack spacing={1}>
              <InfoRow label="排期" value={String(report?.calendarItemCount ?? calendarState.items.length)} />
              <InfoRow label="内容" value={String(report?.contentCount ?? 0)} />
              <InfoRow label="发布计划/任务" value={String(report?.publishJobCount ?? 0)} />
              <InfoRow label="计划中" value={String(report?.plannedItemCount ?? 0)} />
              <InfoRow label="已排程" value={String(report?.scheduledItemCount ?? 0)} />
              <InfoRow label="已发布" value={String(report?.publishedItemCount ?? 0)} />
            </Stack>
          )}
        </Section>
      </Grid>
      <Grid size={{ xs: 12, lg: 3 }}>
        <Section title="下一步">
          {nextActions.length === 0 ? (
            <EmptyText>暂无待处理动作</EmptyText>
          ) : (
            <Stack spacing={1}>
              {nextActions.map((action) => (
                <Box key={action.id} sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1, minWidth: 0 }}>
                  <Typography fontWeight={700} sx={secondaryTextSx}>
                    {action.title}
                  </Typography>
                  <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                    {action.detail}
                  </Typography>
                  {action.item && action.action && (
                    <Button
                      size="small"
                      sx={{ mt: 0.75 }}
                      startIcon={action.action === 'generate' ? <AutoAwesomeOutlinedIcon /> : <PublishOutlinedIcon />}
                      onClick={() => (action.action === 'generate' ? openGenerationDialog(action.item!) : openPublishLinkDialog(action.item!))}
                    >
                      {action.action === 'generate' ? 'AI生成' : '创建发布计划'}
                    </Button>
                  )}
                </Box>
              ))}
            </Stack>
          )}
        </Section>
      </Grid>
      <Grid size={{ xs: 12 }}>
        <Section title="后端建议">
          <RecommendationCards items={report?.recommendations ?? []} wrappingTextSx={wrappingTextSx} secondaryTextSx={secondaryTextSx} />
        </Section>
      </Grid>
    </Grid>
  );

  const renderPlanTab = () => (
    <Stack spacing={2}>
      <Section
        title="AI 计划草稿"
        action={
          <Button startIcon={<AutoAwesomeOutlinedIcon />} variant="contained" onClick={submitPlanDraft} disabled={draftLoading || !selectedCampaignId}>
            {draftLoading ? '生成中' : 'AI 生成计划'}
          </Button>
        }
      >
        <Stack spacing={2}>
          {planError && <Alert severity="error">{planError}</Alert>}
          <Grid container spacing={1.5}>
            <Grid size={{ xs: 12, md: 6 }}>
              <TextField
                size="small"
                label="计划主题"
                fullWidth
                value={planForm.theme}
                onChange={(event) => setPlanForm((current) => ({ ...current, theme: event.target.value }))}
                disabled={!selectedCampaignId || draftLoading}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 6 }}>
              <TextField
                size="small"
                label="内容类型"
                fullWidth
                value={planForm.contentTypes}
                onChange={(event) => setPlanForm((current) => ({ ...current, contentTypes: event.target.value }))}
                disabled={!selectedCampaignId || draftLoading}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 6 }}>
              <TextField
                size="small"
                label="目标受众"
                fullWidth
                value={planForm.targetAudiences}
                onChange={(event) => setPlanForm((current) => ({ ...current, targetAudiences: event.target.value }))}
                placeholder="逗号分隔"
                disabled={!selectedCampaignId || draftLoading}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 6 }}>
              <TextField
                size="small"
                label="产品"
                fullWidth
                value={planForm.products}
                onChange={(event) => setPlanForm((current) => ({ ...current, products: event.target.value }))}
                placeholder="逗号分隔"
                disabled={!selectedCampaignId || draftLoading}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 6 }}>
              <TextField
                size="small"
                label="渠道"
                fullWidth
                value={planForm.channels}
                onChange={(event) => setPlanForm((current) => ({ ...current, channels: event.target.value }))}
                placeholder="逗号分隔"
                disabled={!selectedCampaignId || draftLoading}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 6 }}>
              <TextField
                size="small"
                label="成功指标"
                fullWidth
                value={planForm.successMetrics}
                onChange={(event) => setPlanForm((current) => ({ ...current, successMetrics: event.target.value }))}
                placeholder="逗号分隔"
                disabled={!selectedCampaignId || draftLoading}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 4 }}>
              <FormControl size="small" fullWidth disabled={!selectedCampaignId || draftLoading}>
                <InputLabel>账号范围</InputLabel>
                <Select
                  label="账号范围"
                  value={planForm.accountScopeMode}
                  onChange={(event) => setPlanForm((current) => ({ ...current, accountScopeMode: event.target.value as AccountScopeMode }))}
                >
                  <MenuItem value="all">全部战役账号</MenuItem>
                  <MenuItem value="custom">指定账号</MenuItem>
                </Select>
              </FormControl>
            </Grid>
            <Grid size={{ xs: 12, md: 8 }}>
              <FormControl
                size="small"
                fullWidth
                disabled={!selectedCampaignId || draftLoading || planForm.accountScopeMode !== 'custom' || campaignScopedAccounts.length === 0}
              >
                <InputLabel>账号范围账号</InputLabel>
                <Select
                  multiple
                  label="账号范围账号"
                  value={planForm.accountScopeMediaAccountIds}
                  renderValue={(selected) => (selected as string[]).map((accountId) => accountName(data.mediaAccounts, accountId)).join(', ')}
                  onChange={(event) => {
                    const value = event.target.value;
                    setPlanForm((current) => ({
                      ...current,
                      accountScopeMediaAccountIds: typeof value === 'string' ? value.split(',') : value,
                    }));
                  }}
                >
                  {campaignScopedAccounts.map((account) => (
                    <MenuItem key={account.id} value={account.id}>
                      <Checkbox checked={planForm.accountScopeMediaAccountIds.includes(account.id)} />
                      <ListItemText primary={account.name} secondary={account.status} />
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>
            </Grid>
            <Grid size={{ xs: 12 }}>
              <TextField
                size="small"
                label="账号范围渠道"
                fullWidth
                value={planForm.accountScopeChannels}
                onChange={(event) => setPlanForm((current) => ({ ...current, accountScopeChannels: event.target.value }))}
                placeholder="逗号分隔，默认跟随渠道"
                disabled={!selectedCampaignId || draftLoading}
              />
            </Grid>
            <Grid size={{ xs: 12 }}>
              <TextField
                size="small"
                label="约束"
                fullWidth
                value={planForm.constraints}
                onChange={(event) => setPlanForm((current) => ({ ...current, constraints: event.target.value }))}
                placeholder="逗号分隔"
                disabled={!selectedCampaignId || draftLoading}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 4 }}>
              <TextField
                size="small"
                label="计划开始"
                type="datetime-local"
                fullWidth
                value={planForm.planningStartAt}
                onChange={(event) => setPlanForm((current) => ({ ...current, planningStartAt: event.target.value }))}
                InputLabelProps={{ shrink: true }}
                disabled={!selectedCampaignId || draftLoading}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 4 }}>
              <TextField
                size="small"
                label="计划结束"
                type="datetime-local"
                fullWidth
                value={planForm.planningEndAt}
                onChange={(event) => setPlanForm((current) => ({ ...current, planningEndAt: event.target.value }))}
                InputLabelProps={{ shrink: true }}
                disabled={!selectedCampaignId || draftLoading}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 4 }}>
              <TextField
                size="small"
                label="操作备注"
                fullWidth
                value={planForm.operatorNotes}
                onChange={(event) => setPlanForm((current) => ({ ...current, operatorNotes: event.target.value }))}
                disabled={!selectedCampaignId || draftLoading}
              />
            </Grid>
          </Grid>
          {planDraft && (
            <Stack spacing={1}>
              <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                <Chip size="small" label={`主题：${planDraft.theme}`} color="primary" />
                <Chip size="small" label={`选题 ${draftTopics.length}`} />
                <Chip size="small" label={`排期 ${draftCalendarItems.length}`} />
                <Chip size="small" label={planDraft.provenance.previewOnly ? '预览草稿' : '可落地草稿'} color="info" />
              </Stack>
              {planDraft.warnings.length > 0 && <Alert severity="warning">{planDraft.warnings.join(' / ')}</Alert>}
              <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                副作用：{planDraft.provenance.sideEffects.join(', ') || '无'}
              </Typography>
              {planDraftMismatched && <Alert severity="warning">当前计划草稿属于其他战役，请切回原战役或重新生成计划。</Alert>}
            </Stack>
          )}
        </Stack>
      </Section>

      <Section
        title="草稿选题"
        action={
          <Button
            startIcon={<FactCheckOutlinedIcon />}
            variant="contained"
            onClick={submitPlanConfirmation}
            disabled={draftConfirming || !planDraft || planDraftMismatched || acceptedCalendarClientIds.length === 0}
          >
            {draftConfirming ? '确认中' : '确认选中计划'}
          </Button>
        }
      >
        {!planDraft ? (
          <EmptyText>暂无计划草稿</EmptyText>
        ) : draftTopics.length === 0 ? (
          <EmptyText>草稿中暂无选题</EmptyText>
        ) : (
          <ProductTable minWidth={980} size="small">
            <TableHead>
              <TableRow>
                <TableCell>选择</TableCell>
                <TableCell>标题</TableCell>
                <TableCell>摘要</TableCell>
                <TableCell>类型</TableCell>
                <TableCell>受众</TableCell>
                <TableCell>漏斗</TableCell>
                <TableCell>关键词</TableCell>
                <TableCell>状态</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {draftTopics.map((topic) => (
                <TableRow key={topic.clientId} hover>
                  <TableCell>
                    <Checkbox
                      checked={acceptedTopicClientIds.includes(topic.clientId)}
                      onChange={() => toggleAcceptedTopic(topic.clientId)}
                      disabled={draftConfirming}
                    />
                  </TableCell>
                  <TableCell sx={{ minWidth: 180 }}>
                    <TextField
                      size="small"
                      value={topic.title}
                      onChange={(event) => updateDraftTopic(topic.clientId, { title: event.target.value })}
                      disabled={draftConfirming}
                    />
                  </TableCell>
                  <TableCell sx={{ minWidth: 220 }}>
                    <TextField
                      size="small"
                      value={topic.brief}
                      onChange={(event) => updateDraftTopic(topic.clientId, { brief: event.target.value })}
                      multiline
                      minRows={2}
                      disabled={draftConfirming}
                    />
                  </TableCell>
                  <TableCell sx={{ minWidth: 140 }}>
                    <TextField
                      size="small"
                      value={topic.contentType}
                      onChange={(event) => updateDraftTopic(topic.clientId, { contentType: event.target.value })}
                      disabled={draftConfirming}
                    />
                  </TableCell>
                  <TableCell sx={{ minWidth: 160 }}>
                    <TextField
                      size="small"
                      value={topic.targetAudience}
                      onChange={(event) => updateDraftTopic(topic.clientId, { targetAudience: event.target.value })}
                      disabled={draftConfirming}
                    />
                  </TableCell>
                  <TableCell sx={{ minWidth: 130 }}>
                    <TextField
                      size="small"
                      value={topic.funnelStage}
                      onChange={(event) => updateDraftTopic(topic.clientId, { funnelStage: event.target.value })}
                      disabled={draftConfirming}
                    />
                  </TableCell>
                  <TableCell sx={{ minWidth: 180 }}>
                    <TextField
                      size="small"
                      value={topic.keywords.join(', ')}
                      onChange={(event) => updateDraftTopic(topic.clientId, { keywords: commaValue(event.target.value) })}
                      disabled={draftConfirming}
                    />
                  </TableCell>
                  <TableCell sx={{ minWidth: 120 }}>
                    <FormControl size="small" fullWidth disabled={draftConfirming}>
                      <Select
                        value={topic.status}
                        onChange={(event) => updateDraftTopic(topic.clientId, { status: event.target.value as CampaignTopicStatus })}
                      >
                        <MenuItem value="idea">idea</MenuItem>
                        <MenuItem value="planned">planned</MenuItem>
                      </Select>
                    </FormControl>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </ProductTable>
        )}
      </Section>

      <Section title="草稿排期">
        {!planDraft ? (
          <EmptyText>暂无排期草稿</EmptyText>
        ) : draftCalendarItems.length === 0 ? (
          <EmptyText>草稿中暂无排期</EmptyText>
        ) : (
          <ProductTable minWidth={1180} size="small">
            <TableHead>
              <TableRow>
                <TableCell>选择</TableCell>
                <TableCell>标题</TableCell>
                <TableCell>选题</TableCell>
                <TableCell>账号</TableCell>
                <TableCell>渠道</TableCell>
                <TableCell>类型</TableCell>
                <TableCell>开始</TableCell>
                <TableCell>结束</TableCell>
                <TableCell>审核</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {draftCalendarItems.map((item) => (
                <TableRow key={item.clientId} hover>
                  <TableCell>
                    <Checkbox
                      checked={acceptedCalendarClientIds.includes(item.clientId)}
                      onChange={() => toggleAcceptedCalendar(item)}
                      disabled={draftConfirming}
                    />
                  </TableCell>
                  <TableCell sx={{ minWidth: 220 }}>
                    <Stack spacing={1}>
                      <TextField
                        size="small"
                        value={item.title}
                        onChange={(event) => updateDraftCalendarItem(item.clientId, { title: event.target.value })}
                        disabled={draftConfirming}
                      />
                      <TextField
                        size="small"
                        value={item.brief}
                        onChange={(event) => updateDraftCalendarItem(item.clientId, { brief: event.target.value })}
                        multiline
                        minRows={2}
                        disabled={draftConfirming}
                      />
                    </Stack>
                  </TableCell>
                  <TableCell sx={{ minWidth: 170 }}>
                    <FormControl size="small" fullWidth disabled={draftConfirming || draftTopics.length === 0}>
                      <Select
                        value={item.topicClientId}
                        onChange={(event) => updateDraftCalendarItem(item.clientId, { topicClientId: String(event.target.value) })}
                      >
                        {draftTopics.map((topic) => (
                          <MenuItem key={topic.clientId} value={topic.clientId}>
                            {topic.title || topic.clientId}
                          </MenuItem>
                        ))}
                      </Select>
                    </FormControl>
                  </TableCell>
                  <TableCell sx={{ minWidth: 170 }}>
                    <FormControl size="small" fullWidth disabled={draftConfirming || campaignScopedAccounts.length === 0}>
                      <Select
                        value={item.mediaAccountId}
                        onChange={(event) => updateDraftCalendarItem(item.clientId, { mediaAccountId: String(event.target.value) })}
                      >
                        <MenuItem value="">暂不指定</MenuItem>
                        {campaignScopedAccounts.map((account) => (
                          <MenuItem key={account.id} value={account.id}>
                            {account.name}
                          </MenuItem>
                        ))}
                      </Select>
                    </FormControl>
                  </TableCell>
                  <TableCell sx={{ minWidth: 140 }}>
                    {campaignChannelOptions.length > 0 ? (
                      <FormControl size="small" fullWidth disabled={draftConfirming}>
                        <Select
                          value={item.channel}
                          onChange={(event) => updateDraftCalendarItem(item.clientId, { channel: String(event.target.value) })}
                        >
                          {campaignChannelOptions.map((channel) => (
                            <MenuItem key={channel} value={channel}>
                              {channel}
                            </MenuItem>
                          ))}
                        </Select>
                      </FormControl>
                    ) : (
                      <TextField
                        size="small"
                        value={item.channel}
                        onChange={(event) => updateDraftCalendarItem(item.clientId, { channel: event.target.value })}
                        disabled={draftConfirming}
                      />
                    )}
                  </TableCell>
                  <TableCell sx={{ minWidth: 150 }}>
                    <TextField
                      size="small"
                      value={item.contentType}
                      onChange={(event) => updateDraftCalendarItem(item.clientId, { contentType: event.target.value })}
                      disabled={draftConfirming}
                    />
                  </TableCell>
                  <TableCell sx={{ minWidth: 170 }}>
                    <TextField
                      size="small"
                      type="datetime-local"
                      value={isoToDatetimeLocalInput(item.publishWindowStartAt)}
                      onChange={(event) =>
                        updateDraftCalendarItem(item.clientId, { publishWindowStartAt: datetimeLocalToISOString(event.target.value) ?? null })
                      }
                      InputLabelProps={{ shrink: true }}
                      disabled={draftConfirming}
                    />
                  </TableCell>
                  <TableCell sx={{ minWidth: 170 }}>
                    <TextField
                      size="small"
                      type="datetime-local"
                      value={isoToDatetimeLocalInput(item.publishWindowEndAt)}
                      onChange={(event) =>
                        updateDraftCalendarItem(item.clientId, { publishWindowEndAt: datetimeLocalToISOString(event.target.value) ?? null })
                      }
                      InputLabelProps={{ shrink: true }}
                      disabled={draftConfirming}
                    />
                  </TableCell>
                  <TableCell sx={{ minWidth: 170 }}>
                    <Stack spacing={0.5}>
                      <Stack direction="row" spacing={0.5} alignItems="center">
                        <Checkbox
                          size="small"
                          checked={item.approvalRequired}
                          onChange={(event) =>
                            updateDraftCalendarItem(item.clientId, {
                              approvalRequired: event.target.checked,
                              approvalStatus: event.target.checked ? item.approvalStatus || 'pending' : 'not_required',
                            })
                          }
                          disabled={draftConfirming}
                        />
                        <Typography variant="body2">需要审核</Typography>
                      </Stack>
                      <FormControl size="small" fullWidth disabled={draftConfirming || !item.approvalRequired}>
                        <Select
                          value={item.approvalStatus || (item.approvalRequired ? 'pending' : 'not_required')}
                          onChange={(event) => updateDraftCalendarItem(item.clientId, { approvalStatus: String(event.target.value) })}
                        >
                          <MenuItem value="pending">pending</MenuItem>
                          <MenuItem value="approved">approved</MenuItem>
                          <MenuItem value="rejected">rejected</MenuItem>
                          <MenuItem value="not_required">not_required</MenuItem>
                        </Select>
                      </FormControl>
                    </Stack>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </ProductTable>
        )}
      </Section>
    </Stack>
  );

  const renderTopicsTab = () => (
    <Grid container spacing={2}>
      <Grid size={{ xs: 12, lg: 4 }}>
        <Section title="新增选题">
          <Stack spacing={1.5}>
            <TextField size="small" label="标题" value={topicForm.title} onChange={(event) => setTopicForm((current) => ({ ...current, title: event.target.value }))} disabled={!selectedCampaignId || submitting} />
            <TextField size="small" label="摘要" value={topicForm.brief} onChange={(event) => setTopicForm((current) => ({ ...current, brief: event.target.value }))} multiline minRows={2} disabled={!selectedCampaignId || submitting} />
            <TextField size="small" label="内容类型" value={topicForm.contentType} onChange={(event) => setTopicForm((current) => ({ ...current, contentType: event.target.value }))} disabled={!selectedCampaignId || submitting} />
            <TextField size="small" label="目标受众" value={topicForm.targetAudience} onChange={(event) => setTopicForm((current) => ({ ...current, targetAudience: event.target.value }))} disabled={!selectedCampaignId || submitting} />
            <TextField size="small" label="漏斗阶段" value={topicForm.funnelStage} onChange={(event) => setTopicForm((current) => ({ ...current, funnelStage: event.target.value }))} disabled={!selectedCampaignId || submitting} />
            <TextField size="small" label="关键词" value={topicForm.keywords} onChange={(event) => setTopicForm((current) => ({ ...current, keywords: event.target.value }))} disabled={!selectedCampaignId || submitting} />
            <Button startIcon={<AddIcon />} variant="contained" onClick={submitTopic} disabled={submitting || !selectedCampaignId || !topicForm.title.trim()}>
              创建选题
            </Button>
          </Stack>
        </Section>
      </Grid>
      <Grid size={{ xs: 12, lg: 8 }}>
        <Section title="已确认选题">
          {detailLoading ? (
            <LoadingRow label="正在加载选题" />
          ) : topicsState.items.length === 0 ? (
            <EmptyText>暂无选题</EmptyText>
          ) : (
            <ProductTable minWidth={880} size="small">
              <TableHead>
                <TableRow>
                  <TableCell>标题</TableCell>
                  <TableCell>类型</TableCell>
                  <TableCell>受众</TableCell>
                  <TableCell>漏斗</TableCell>
                  <TableCell>关键词</TableCell>
                  <TableCell>状态</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {topicsState.items.map((topic) => (
                  <TableRow key={topic.id} hover>
                    <TableCell sx={{ minWidth: 220 }}>
                      <Typography fontWeight={700} sx={wrappingTextSx}>
                        {topic.title}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                        {topic.brief || topic.id}
                      </Typography>
                    </TableCell>
                    <TableCell sx={{ minWidth: 130 }}>{topic.contentType || '-'}</TableCell>
                    <TableCell sx={{ minWidth: 160 }}>{topic.targetAudience || '-'}</TableCell>
                    <TableCell sx={{ minWidth: 120 }}>{topic.funnelStage || '-'}</TableCell>
                    <TableCell sx={{ minWidth: 180 }}>{topic.keywords.join(', ') || '-'}</TableCell>
                    <TableCell>
                      <Chip size="small" label={topic.status} color={statusColor(topic.status)} />
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </ProductTable>
          )}
        </Section>
      </Grid>
    </Grid>
  );

  const renderContentTab = () => (
    <Stack spacing={2}>
      <Section
        title="内容动作"
        action={
          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
            <Button startIcon={<AddIcon />} variant="outlined" onClick={openCalendarDialog} disabled={!hasUsableSelectedCampaign}>
              手动创建排期
            </Button>
            <Button startIcon={<PlaylistAddCheckOutlinedIcon />} variant="contained" onClick={openEnrollmentDialog} disabled={!hasUsableSelectedCampaign || data.contents.length === 0}>
              加入已有内容
            </Button>
          </Stack>
        }
      >
        <Grid container spacing={1.5}>
          <Grid size={{ xs: 12, sm: 4 }}>
            <InfoRow label="待生成" value={String(rowsWithoutContent.length)} />
          </Grid>
          <Grid size={{ xs: 12, sm: 4 }}>
            <InfoRow label="已绑定内容" value={String(contentBackedItems.length)} />
          </Grid>
          <Grid size={{ xs: 12, sm: 4 }}>
            <InfoRow label="工作区内容" value={String(data.contents.length)} />
          </Grid>
        </Grid>
      </Section>
      <Section title="内容日历行">{renderCalendarRows(contentBackedItems, 'content')}</Section>
      <Section title="待生成日历行">{renderCalendarRows(rowsWithoutContent, 'all')}</Section>
    </Stack>
  );

  const renderPublishTab = () => (
    <Stack spacing={2}>
      <Section title="发布就绪">
        <Grid container spacing={1.5}>
          <Grid size={{ xs: 12, sm: 3 }}>
            <InfoRow label="可创建发布计划" value={String(publishReadyItems.length)} />
          </Grid>
          <Grid size={{ xs: 12, sm: 3 }}>
            <InfoRow label="已排程" value={String(report?.scheduledItemCount ?? 0)} />
          </Grid>
          <Grid size={{ xs: 12, sm: 3 }}>
            <InfoRow label="已发布" value={String(report?.publishedItemCount ?? 0)} />
          </Grid>
          <Grid size={{ xs: 12, sm: 3 }}>
            <InfoRow label="异常" value={String(report?.failedItemCount ?? 0)} />
          </Grid>
        </Grid>
      </Section>
      <Section title="发布排期">{renderCalendarRows(calendarState.items, 'publish')}</Section>
    </Stack>
  );

  const renderAccountsTab = () => (
    <Grid container spacing={2}>
      <Grid size={{ xs: 12, lg: 4 }}>
        <Section title="账号范围">
          {!selectedCampaign ? (
            <EmptyText>暂无选中的战役</EmptyText>
          ) : (
            <Stack spacing={1.25}>
              <InfoRow label="范围" value={campaignScopeLabel(selectedCampaign)} />
              <InfoRow label="渠道" value={arrayText(selectedCampaign.channels)} />
              <InfoRow label="可用账号" value={String(campaignScopedAccounts.length)} />
              <Divider />
              <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                {selectedCampaign.mediaAccountIds.length === 0 ? (
                  <Chip size="small" label="全部账号" color="primary" />
                ) : (
                  selectedCampaign.mediaAccountIds.map((accountId) => (
                    <Chip key={accountId} size="small" label={accountName(data.mediaAccounts, accountId)} color={accountScopedIds.has(accountId) ? 'primary' : 'error'} />
                  ))
                )}
              </Stack>
            </Stack>
          )}
        </Section>
      </Grid>
      <Grid size={{ xs: 12, lg: 8 }}>
        <Section title="账号覆盖">
          {campaignScopedAccounts.length === 0 ? (
            <EmptyText>当前工作区暂无媒体账号</EmptyText>
          ) : (
            <ProductTable minWidth={820} size="small">
              <TableHead>
                <TableRow>
                  <TableCell>账号</TableCell>
                  <TableCell>状态</TableCell>
                  <TableCell>健康</TableCell>
                  <TableCell>排期</TableCell>
                  <TableCell>内容</TableCell>
                  <TableCell>发布链路</TableCell>
                  <TableCell>上次同步</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {accountCoverage.map(({ account, plannedCount, contentCount, publishLinkedCount }) => (
                  <TableRow key={account.id} hover>
                    <TableCell sx={{ minWidth: 180 }}>
                      <Typography fontWeight={700} sx={wrappingTextSx}>
                        {account.name}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                        {account.positioning || account.platformId}
                      </Typography>
                    </TableCell>
                    <TableCell>
                      <Chip size="small" label={account.status || '-'} color={statusColor(account.status || '')} />
                    </TableCell>
                    <TableCell sx={{ minWidth: 160 }}>
                      <Typography variant="body2" sx={wrappingTextSx}>
                        {account.healthStatus || '-'}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                        {account.healthNotes || account.lastSyncMessage || '-'}
                      </Typography>
                    </TableCell>
                    <TableCell>{plannedCount}</TableCell>
                    <TableCell>{contentCount}</TableCell>
                    <TableCell>{publishLinkedCount}</TableCell>
                    <TableCell sx={{ minWidth: 150 }}>{account.lastMetricsSyncedAt ? formatDate(account.lastMetricsSyncedAt) : '-'}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </ProductTable>
          )}
        </Section>
      </Grid>
      <Grid size={{ xs: 12 }}>
        <Section title="渠道覆盖">
          {channelCoverage.length === 0 ? (
            <EmptyText>当前战役未限制渠道</EmptyText>
          ) : (
            <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
              {channelCoverage.map((item) => (
                <Chip key={item.channel} label={`${item.channel}: ${item.plannedCount}`} color={item.plannedCount > 0 ? 'success' : 'warning'} />
              ))}
            </Stack>
          )}
        </Section>
      </Grid>
    </Grid>
  );

  const renderAttributionBreakdowns = (summary: CampaignReportSummary) => {
    const totals = reportTotals(summary);
    const coverage = summary.attributionCoverage;
    const platformTotals = summary.platformTotals ?? [];
    const accountTotals = summary.accountTotals ?? [];
    const contentTotals = summary.contentTotals ?? [];
    const timeWindowTotals = summary.timeWindowTotals ?? [];
    return (
      <Stack spacing={2}>
        <Grid container spacing={1.5}>
          <MetricCard label="内容" value={totals?.contentCount ?? summary.contentCount} helper="战役去重内容" />
          <MetricCard label="发布任务" value={totals?.publishJobCount ?? summary.publishJobCount} helper="直接或排期关联" />
          <MetricCard label="已发布" value={totals?.publishedItemCount ?? summary.publishedItemCount} helper="成功发布项" />
          <MetricCard label="曝光" value={totals?.impressionCount ?? reportMetricTotal(summary, 'impressions')} helper="归因指标合计" />
          <MetricCard label="阅读/播放" value={totals?.viewCount ?? reportMetricTotal(summary, 'views')} helper="归因指标合计" />
          <MetricCard label="互动" value={totals?.engagementCount ?? reportMetricTotal(summary, 'engagements')} helper={`互动率 ${formatRate(totals?.engagementRate ?? reportMetricTotal(summary, 'engagementRate'))}`} />
          <MetricCard label="点击" value={totals?.clickCount ?? reportMetricTotal(summary, 'clicks')} helper="归因指标合计" />
          <MetricCard label="快照" value={totals?.metricSnapshotCount ?? summary.attributionReport?.metricSnapshotCount ?? 0} helper="去重后指标快照" />
        </Grid>

        <Section title="归因覆盖">
          {!coverage ? (
            <EmptyText>暂无归因覆盖数据</EmptyText>
          ) : (
            <Stack spacing={1.25}>
              <Grid container spacing={1.5}>
                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <InfoRow label="已归因排期" value={String(coverage.attributedCalendarItemCount)} />
                </Grid>
                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <InfoRow label="有内容排期" value={String(coverage.contentBackedItemCount)} />
                </Grid>
                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <InfoRow label="指标内容" value={String(coverage.metricBackedContentCount)} />
                </Grid>
                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <InfoRow label="指标账号" value={String(coverage.metricBackedAccountCount)} />
                </Grid>
                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <InfoRow label="缺指标内容" value={String(coverage.metricMissingContentCount)} />
                </Grid>
                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <InfoRow label="歧义匹配" value={String(coverage.ambiguousMetricMatchCount)} />
                </Grid>
              </Grid>
              {coverage.warnings.length > 0 && (
                <Alert severity="warning">
                  <Stack spacing={0.5}>
                    {coverage.warnings.map((warning) => (
                      <Typography key={warning} variant="body2" sx={wrappingTextSx}>
                        {warning}
                      </Typography>
                    ))}
                  </Stack>
                </Alert>
              )}
            </Stack>
          )}
        </Section>

        <Section title="平台表现">
          {platformTotals.length === 0 ? (
            <EmptyText>暂无平台维度指标</EmptyText>
          ) : (
            <ProductTable minWidth={900} size="small">
              <TableHead>
                <TableRow>
                  <TableCell>平台</TableCell>
                  <TableCell>账号</TableCell>
                  <TableCell>内容</TableCell>
                  <TableCell>已发布</TableCell>
                  <TableCell>阅读/播放</TableCell>
                  <TableCell>曝光</TableCell>
                  <TableCell>互动</TableCell>
                  <TableCell>点击</TableCell>
                  <TableCell>互动率</TableCell>
                  <TableCell>最近采集</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {platformTotals.map((item) => (
                  <TableRow key={item.platformId} hover>
                    <TableCell sx={{ minWidth: 160 }}>
                      <Typography fontWeight={700} sx={wrappingTextSx}>
                        {item.platformName || item.platformId}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                        {item.platformType || '-'}
                      </Typography>
                    </TableCell>
                    <TableCell>{item.accountCount}</TableCell>
                    <TableCell>{item.totals.contentCount}</TableCell>
                    <TableCell>{item.totals.publishedItemCount}</TableCell>
                    <TableCell>{formatNumber(item.totals.viewCount)}</TableCell>
                    <TableCell>{formatNumber(item.totals.impressionCount)}</TableCell>
                    <TableCell>{formatNumber(item.totals.engagementCount)}</TableCell>
                    <TableCell>{formatNumber(item.totals.clickCount)}</TableCell>
                    <TableCell>{formatRate(item.totals.engagementRate)}</TableCell>
                    <TableCell sx={{ minWidth: 150 }}>{item.latestCapturedAt ? formatDate(item.latestCapturedAt) : '-'}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </ProductTable>
          )}
        </Section>

        <Section title="账号表现">
          {accountTotals.length === 0 ? (
            <EmptyText>暂无账号维度指标</EmptyText>
          ) : (
            <ProductTable minWidth={1020} size="small">
              <TableHead>
                <TableRow>
                  <TableCell>账号</TableCell>
                  <TableCell>健康/同步</TableCell>
                  <TableCell>内容</TableCell>
                  <TableCell>已发布</TableCell>
                  <TableCell>阅读/播放</TableCell>
                  <TableCell>互动</TableCell>
                  <TableCell>点击</TableCell>
                  <TableCell>互动率</TableCell>
                  <TableCell>上次同步</TableCell>
                  <TableCell>最近采集</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {accountTotals.map((item) => (
                  <TableRow key={item.mediaAccountId} hover>
                    <TableCell sx={{ minWidth: 190 }}>
                      <Typography fontWeight={700} sx={wrappingTextSx}>
                        {item.mediaAccountName || item.mediaAccountId}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                        {item.platformName || item.platformId}
                      </Typography>
                    </TableCell>
                    <TableCell sx={{ minWidth: 150 }}>
                      <Stack direction="row" spacing={0.5} flexWrap="wrap" useFlexGap>
                        <Chip size="small" label={item.healthStatus || '-'} color={statusColor(item.healthStatus || '')} />
                        <Chip size="small" label={item.syncStatus || item.dataFreshness || '-'} color={statusColor(item.syncStatus || item.dataFreshness || '')} />
                      </Stack>
                    </TableCell>
                    <TableCell>{item.totals.contentCount}</TableCell>
                    <TableCell>{item.totals.publishedItemCount}</TableCell>
                    <TableCell>{formatNumber(item.totals.viewCount)}</TableCell>
                    <TableCell>{formatNumber(item.totals.engagementCount)}</TableCell>
                    <TableCell>{formatNumber(item.totals.clickCount)}</TableCell>
                    <TableCell>{formatRate(item.totals.engagementRate)}</TableCell>
                    <TableCell sx={{ minWidth: 150 }}>{item.lastMetricsSyncedAt ? formatDate(item.lastMetricsSyncedAt) : '-'}</TableCell>
                    <TableCell sx={{ minWidth: 150 }}>{item.latestCapturedAt ? formatDate(item.latestCapturedAt) : '-'}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </ProductTable>
          )}
        </Section>

        <Section title="内容表现">
          {contentTotals.length === 0 ? (
            <EmptyText>暂无内容维度指标</EmptyText>
          ) : (
            <ProductTable minWidth={1120} size="small">
              <TableHead>
                <TableRow>
                  <TableCell>内容</TableCell>
                  <TableCell>账号/平台</TableCell>
                  <TableCell>状态</TableCell>
                  <TableCell>阅读/播放</TableCell>
                  <TableCell>曝光</TableCell>
                  <TableCell>互动</TableCell>
                  <TableCell>点击</TableCell>
                  <TableCell>互动率</TableCell>
                  <TableCell>指标日期</TableCell>
                  <TableCell>外部链接</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {contentTotals.map((item) => (
                  <TableRow key={`${item.calendarItemId}_${item.publishJobId || item.mediaAccountId}`} hover>
                    <TableCell sx={{ minWidth: 240 }}>
                      <Typography fontWeight={700} sx={wrappingTextSx}>
                        {item.title || contentName(data.contents, item.contentId)}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                        {item.calendarItemId} / {item.contentId || '-'} / {item.publishJobId || '-'}
                      </Typography>
                    </TableCell>
                    <TableCell sx={{ minWidth: 150 }}>
                      <Typography variant="body2" sx={wrappingTextSx}>
                        {accountName(data.mediaAccounts, item.mediaAccountId) || item.mediaAccountId || '-'}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                        {item.platformId || '-'}
                      </Typography>
                    </TableCell>
                    <TableCell>
                      <Chip size="small" label={item.status || '-'} color={statusColor(item.status || '')} />
                    </TableCell>
                    <TableCell>{formatNumber(item.totals.viewCount)}</TableCell>
                    <TableCell>{formatNumber(item.totals.impressionCount)}</TableCell>
                    <TableCell>{formatNumber(item.totals.engagementCount)}</TableCell>
                    <TableCell>{formatNumber(item.totals.clickCount)}</TableCell>
                    <TableCell>{formatRate(item.totals.engagementRate)}</TableCell>
                    <TableCell sx={{ minWidth: 160 }}>{metricDateRange(item.firstMetricDate, item.lastMetricDate)}</TableCell>
                    <TableCell sx={{ minWidth: 180 }}>
                      {item.externalUrl ? (
                        <Button size="small" href={item.externalUrl} target="_blank" rel="noreferrer">
                          打开
                        </Button>
                      ) : (
                        '-'
                      )}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </ProductTable>
          )}
        </Section>

        <Section title="时间窗口">
          {timeWindowTotals.length === 0 ? (
            <EmptyText>暂无时间窗口指标</EmptyText>
          ) : (
            <ProductTable minWidth={860} size="small">
              <TableHead>
                <TableRow>
                  <TableCell>窗口</TableCell>
                  <TableCell>内容</TableCell>
                  <TableCell>已发布</TableCell>
                  <TableCell>阅读/播放</TableCell>
                  <TableCell>曝光</TableCell>
                  <TableCell>互动</TableCell>
                  <TableCell>点击</TableCell>
                  <TableCell>互动率</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {timeWindowTotals.map((item) => (
                  <TableRow key={item.windowKey} hover>
                    <TableCell sx={{ minWidth: 150 }}>{item.windowLabel}</TableCell>
                    <TableCell>{item.totals.contentCount}</TableCell>
                    <TableCell>{item.totals.publishedItemCount}</TableCell>
                    <TableCell>{formatNumber(item.totals.viewCount)}</TableCell>
                    <TableCell>{formatNumber(item.totals.impressionCount)}</TableCell>
                    <TableCell>{formatNumber(item.totals.engagementCount)}</TableCell>
                    <TableCell>{formatNumber(item.totals.clickCount)}</TableCell>
                    <TableCell>{formatRate(item.totals.engagementRate)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </ProductTable>
          )}
        </Section>
      </Stack>
    );
  };

  const renderReviewTab = () => (
    <Grid container spacing={2}>
      <Grid size={{ xs: 12, lg: 5 }}>
        <Section title="审核阻塞">
          {approvalBlockers.length === 0 ? (
            <EmptyText>暂无审核阻塞</EmptyText>
          ) : (
            <Stack spacing={1}>
              {approvalBlockers.map((item) => (
                <Box key={item.id} sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1, minWidth: 0 }}>
                  <Typography fontWeight={700} sx={wrappingTextSx}>
                    {item.title}
                  </Typography>
                  <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                    {item.approvalStatus || 'pending'} / {item.contentId ? contentName(data.contents, item.contentId) : '未绑定内容'}
                  </Typography>
                </Box>
              ))}
            </Stack>
          )}
        </Section>
      </Grid>
      <Grid size={{ xs: 12, lg: 7 }}>
        <Section title="复盘摘要">
          {detailLoading ? (
            <LoadingRow label="正在加载复盘数据" />
          ) : !report ? (
            <EmptyText>暂无复盘摘要</EmptyText>
          ) : (
            <Stack spacing={2}>
              <Grid container spacing={1.5}>
                {Object.entries(report.statusCounts).map(([status, count]) => (
                  <Grid key={status} size={{ xs: 12, sm: 6, md: 4 }}>
                    <InfoRow label={status} value={String(count)} />
                  </Grid>
                ))}
                {Object.keys(report.statusCounts).length === 0 && (
                  <Grid size={{ xs: 12 }}>
                    <EmptyText>暂无状态计数</EmptyText>
                  </Grid>
                )}
              </Grid>
              <Divider />
              <Typography fontWeight={700}>指标合计</Typography>
              <Grid container spacing={1.5}>
                {Object.entries(report.metricTotals).map(([name, value]) => (
                  <Grid key={name} size={{ xs: 12, sm: 6, md: 4 }}>
                    <InfoRow label={name} value={formatNumber(value)} />
                  </Grid>
                ))}
                {Object.keys(report.metricTotals).length === 0 && (
                  <Grid size={{ xs: 12 }}>
                    <EmptyText>暂无指标合计</EmptyText>
                  </Grid>
                )}
              </Grid>
              <Divider />
              <Typography fontWeight={700}>Rollup</Typography>
              {report.rollups.length === 0 ? (
                <EmptyText>暂无 rollup 记录</EmptyText>
              ) : (
                <ProductTable minWidth={760} size="small">
                  <TableHead>
                    <TableRow>
                      <TableCell>周期</TableCell>
                      <TableCell>内容</TableCell>
                      <TableCell>已排程</TableCell>
                      <TableCell>已发布</TableCell>
                      <TableCell>失败</TableCell>
                      <TableCell>互动</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {report.rollups.map((rollup) => (
                      <TableRow key={rollup.id} hover>
                        <TableCell sx={{ minWidth: 180 }}>
                          {formatDate(rollup.periodStart)} - {formatDate(rollup.periodEnd)}
                        </TableCell>
                        <TableCell>{rollup.contentCount}</TableCell>
                        <TableCell>{rollup.scheduledCount}</TableCell>
                        <TableCell>{rollup.publishedCount}</TableCell>
                        <TableCell>{rollup.failedCount}</TableCell>
                        <TableCell>{formatNumber(rollup.engagementCount)}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </ProductTable>
              )}
            </Stack>
          )}
        </Section>
      </Grid>
      <Grid size={{ xs: 12 }}>
        {detailLoading ? <LoadingRow label="正在加载归因报表" /> : !report ? <EmptyText>暂无复盘数据</EmptyText> : renderAttributionBreakdowns(report)}
      </Grid>
      <Grid size={{ xs: 12 }}>
        <Section title="复盘建议">
          <RecommendationCards items={report?.recommendations ?? []} wrappingTextSx={wrappingTextSx} secondaryTextSx={secondaryTextSx} />
        </Section>
      </Grid>
    </Grid>
  );

  const renderOptimizationTab = () => {
    const suggestions = optimization?.suggestions ?? [];
    const applicableCount = suggestions.filter((item) => !item.blocked && item.action !== 'diagnostic').length;
    const blockedCount = suggestions.filter((item) => item.blocked).length;
    return (
      <Grid container spacing={2}>
        <MetricCard label="建议" value={suggestions.length} helper="基于归因报表实时生成" />
        <MetricCard label="可应用" value={applicableCount} helper="需要人工确认" tone="primary" />
        <MetricCard label="受阻" value={blockedCount} helper="数据或状态不足" tone={blockedCount > 0 ? 'error' : 'primary'} />
        <MetricCard label="指标快照" value={optimization?.sourceReport.metricSnapshotCount ?? 0} helper={`归因 ${optimization?.sourceReport.attributedMetricRowCount ?? 0}`} />
        <Grid size={{ xs: 12 }}>
          <Section title="数据就绪">
            {optimizationState.loading ? (
              <LoadingRow label="正在加载优化建议" />
            ) : optimizationState.error ? (
              <Alert severity="error">{optimizationState.error}</Alert>
            ) : !optimization ? (
              <EmptyText>暂无优化数据</EmptyText>
            ) : (
              <Stack spacing={1.5}>
                <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                  <Chip size="small" color={optimization.dataReadiness.hasAttribution ? 'success' : 'warning'} label={`归因 ${optimization.dataReadiness.hasAttribution ? '已就绪' : '不足'}`} />
                  <Chip size="small" color={optimization.dataReadiness.hasMetricBackedContent ? 'success' : 'warning'} label={`指标内容 ${optimization.dataReadiness.hasMetricBackedContent ? '已就绪' : '不足'}`} />
                  <Chip size="small" color={optimization.dataReadiness.hasEnoughComparisons ? 'success' : 'warning'} label={`对比样本 ${optimization.dataReadiness.hasEnoughComparisons ? '可用' : '偏少'}`} />
                  <Chip size="small" label={`生成 ${formatDate(optimization.generatedAt)}`} />
                </Stack>
                {[...(optimization.warnings ?? []), ...(optimization.sourceReport.warnings ?? [])].length > 0 && (
                  <Alert severity="warning">{[...(optimization.warnings ?? []), ...(optimization.sourceReport.warnings ?? [])].join(' / ')}</Alert>
                )}
              </Stack>
            )}
          </Section>
        </Grid>
        <Grid size={{ xs: 12 }}>
          <Section title="优化建议">
            {optimizationState.loading ? (
              <LoadingRow label="正在加载优化建议" />
            ) : detailErrors.length > 0 || optimizationState.error ? (
              <Alert severity="error">{optimizationState.error || detailErrors[0]}</Alert>
            ) : suggestions.length === 0 ? (
              <EmptyText>暂无优化建议</EmptyText>
            ) : (
              <Stack spacing={1.5}>
                {suggestions.map((suggestion) => (
                  <Card key={suggestion.id} variant="outlined" sx={{ borderRadius: 1 }}>
                    <CardContent>
                      <Stack spacing={1.5}>
                        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} justifyContent="space-between" alignItems={{ xs: 'stretch', sm: 'center' }}>
                          <Box sx={{ minWidth: 0 }}>
                            <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap alignItems="center">
                              <Chip size="small" color={optimizationSeverityColor(suggestion.severity)} label={suggestion.severity} />
                              <Chip size="small" label={optimizationActionLabel(suggestion.action)} />
                              <Chip size="small" variant="outlined" label={suggestion.ruleId} />
                              {suggestion.blocked && <Chip size="small" color="warning" label="blocked" />}
                            </Stack>
                            <Typography fontWeight={700} sx={{ ...wrappingTextSx, mt: 1 }}>
                              {suggestion.title}
                            </Typography>
                            <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                              {suggestion.reason}
                            </Typography>
                          </Box>
                          <Button
                            variant="contained"
                            size="small"
                            onClick={() => openOptimizationDialog(suggestion)}
                            disabled={submitting || optimizationApplyUnavailable || suggestion.blocked || suggestion.action === 'diagnostic'}
                          >
                            确认应用
                          </Button>
                        </Stack>
                        {suggestion.blockedReason && <Alert severity="warning">{suggestion.blockedReason}</Alert>}
                        {suggestion.warnings.length > 0 && <Alert severity="warning">{suggestion.warnings.join(' / ')}</Alert>}
                        <Grid container spacing={1.5}>
                          <Grid size={{ xs: 12, md: 4 }}>
                            <InfoRow label="目标" value={optimizationTargetText(suggestion)} />
                          </Grid>
                          <Grid size={{ xs: 12, md: 4 }}>
                            <InfoRow label="置信度" value={`${Math.round(suggestion.confidence * 100)}%`} />
                          </Grid>
                          <Grid size={{ xs: 12, md: 4 }}>
                            <InfoRow label="变更" value={suggestion.proposedChange.status || suggestion.proposedChange.title || suggestion.proposedChange.publishWindowStartAt || '-'} />
                          </Grid>
                        </Grid>
                        {suggestion.evidence.length > 0 && (
                          <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                            {suggestion.evidence.map((item) => (
                              <Chip key={item} size="small" variant="outlined" label={item} sx={{ maxWidth: '100%', '& .MuiChip-label': { whiteSpace: 'normal' } }} />
                            ))}
                          </Stack>
                        )}
                      </Stack>
                    </CardContent>
                  </Card>
                ))}
              </Stack>
            )}
          </Section>
        </Grid>
      </Grid>
    );
  };

  const renderActiveTab = () => {
    switch (activeTab) {
      case 'overview':
        return renderOverviewTab();
      case 'plan':
        return renderPlanTab();
      case 'topics':
        return renderTopicsTab();
      case 'content':
        return renderContentTab();
      case 'publish':
        return renderPublishTab();
      case 'accounts':
        return renderAccountsTab();
      case 'review':
        return renderReviewTab();
      case 'optimization':
        return renderOptimizationTab();
      default:
        return null;
    }
  };

  const commandErrors = [pageError, campaignState.error, ...detailErrors].filter(Boolean) as string[];

  return (
    <Stack spacing={3}>
      <Section
        title="战役工作台"
        action={
          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
            <Button startIcon={<AddIcon />} variant="contained" onClick={() => setCampaignDialogOpen(true)} disabled={campaignState.loading}>
              新建战役
            </Button>
            <Button startIcon={<ContentCopyOutlinedIcon />} variant="outlined" onClick={openCopyDialog} disabled={!canCopySelectedCampaign}>
              复制战役
            </Button>
            <Button
              startIcon={<AutoAwesomeOutlinedIcon />}
              variant="outlined"
              onClick={() => {
                setActiveTab('plan');
                void submitPlanDraft();
              }}
              disabled={!hasUsableSelectedCampaign || draftLoading}
            >
              AI 生成计划
            </Button>
            <Button startIcon={<PlaylistAddCheckOutlinedIcon />} variant="outlined" onClick={openEnrollmentDialog} disabled={!hasUsableSelectedCampaign || data.contents.length === 0}>
              加入已有内容
            </Button>
            <Button startIcon={<AutorenewIcon />} onClick={() => void refreshWorkbench()} disabled={campaignState.loading || detailLoading}>
              刷新
            </Button>
          </Stack>
        }
      >
        <Stack spacing={2}>
          {commandErrors.map((message, index) => (
            <Alert key={`${message}_${index}`} severity="error">
              {message}
            </Alert>
          ))}
          {successNotice && <Alert severity="success" onClose={() => setSuccessNotice(null)}>{successNotice}</Alert>}
          {copyWarnings.length > 0 && (
            <Alert severity="warning" onClose={() => setCopyWarnings([])}>
              {copyWarnings.join(' / ')}
            </Alert>
          )}
          {optimizationWarnings.length > 0 && (
            <Alert severity="warning" onClose={() => setOptimizationWarnings([])}>
              {optimizationWarnings.join(' / ')}
            </Alert>
          )}
          <Grid container spacing={2} alignItems="stretch">
            <Grid size={{ xs: 12, md: 4 }}>
              <FormControl size="small" fullWidth disabled={campaignState.loading || campaignState.items.length === 0}>
                <InputLabel>战役</InputLabel>
                <Select label="战役" value={selectedCampaignId} onChange={(event) => setSelectedCampaignId(String(event.target.value))}>
                  {campaignState.items.map((campaign) => (
                    <MenuItem key={campaign.id} value={campaign.id}>
                      {campaign.name}
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>
            </Grid>
            <Grid size={{ xs: 12, md: 8 }}>
              {!selectedCampaign ? (
                campaignState.loading ? (
                  <LoadingRow label="正在加载战役" />
                ) : (
                  <EmptyText>暂无战役</EmptyText>
                )
              ) : (
                <Stack spacing={1}>
                  <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap alignItems="center">
                    <Chip size="small" label={selectedCampaign.status} color={statusColor(selectedCampaign.status)} />
                    <Chip size="small" label={campaignScopeLabel(selectedCampaign)} />
                    <Chip size="small" label={`预算 ${formatMoney(selectedCampaign.budgetCents, selectedCampaign.currency)}`} />
                    <Chip size="small" label={`内容 ${selectedCampaign.contentQuota}`} />
                  </Stack>
                  <Typography fontWeight={700} sx={wrappingTextSx}>
                    {selectedCampaign.name}
                  </Typography>
                  <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                    {selectedCampaign.goal || selectedCampaign.description || selectedCampaign.id}
                  </Typography>
                </Stack>
              )}
            </Grid>
          </Grid>
        </Stack>
      </Section>

      <Grid container spacing={2}>
        <MetricCard label="战役" value={campaignState.items.length} helper="跨账号内容项目" />
        <MetricCard label="排期" value={calendarState.items.length} helper="选中战役日历项" />
        <MetricCard label="内容" value={report?.contentCount ?? 0} helper="已加入的去重内容" />
        <MetricCard label="已排程" value={report?.scheduledItemCount ?? 0} helper="选中战役排程项" />
        <MetricCard label="已发布" value={report?.publishedItemCount ?? 0} helper="选中战役发布产出" />
        <MetricCard label="异常" value={report?.failedItemCount ?? 0} helper="选中战役失败项" tone={(report?.failedItemCount ?? 0) > 0 ? 'error' : 'primary'} />
      </Grid>

      <Box sx={{ borderBottom: 1, borderColor: 'divider' }}>
        <Tabs
          value={activeTab}
          onChange={(_, value: CampaignTab) => setActiveTab(value)}
          variant="scrollable"
          scrollButtons="auto"
          allowScrollButtonsMobile
        >
          {(Object.keys(campaignTabLabels) as CampaignTab[]).map((tab) => (
            <Tab key={tab} value={tab} label={campaignTabLabels[tab]} />
          ))}
        </Tabs>
      </Box>

      {renderActiveTab()}

      <Dialog open={campaignDialogOpen} onClose={() => !submitting && setCampaignDialogOpen(false)} fullWidth maxWidth="md" fullScreen={fullScreenDialog}>
        <DialogTitle>新建战役</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <TextField size="small" label="名称" value={campaignForm.name} onChange={(event) => setCampaignForm((current) => ({ ...current, name: event.target.value }))} disabled={submitting} />
            <TextField size="small" label="目标" value={campaignForm.goal} onChange={(event) => setCampaignForm((current) => ({ ...current, goal: event.target.value }))} multiline minRows={2} disabled={submitting} />
            <TextField size="small" label="产品" value={campaignForm.products} onChange={(event) => setCampaignForm((current) => ({ ...current, products: event.target.value }))} placeholder="逗号分隔" disabled={submitting} />
            <TextField size="small" label="目标受众" value={campaignForm.targetAudiences} onChange={(event) => setCampaignForm((current) => ({ ...current, targetAudiences: event.target.value }))} placeholder="逗号分隔" disabled={submitting} />
            <TextField size="small" label="渠道" value={campaignForm.channels} onChange={(event) => setCampaignForm((current) => ({ ...current, channels: event.target.value }))} placeholder="逗号分隔" disabled={submitting} />
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
              <TextField size="small" label="预算分" value={campaignForm.budgetCents} onChange={(event) => setCampaignForm((current) => ({ ...current, budgetCents: event.target.value }))} type="number" disabled={submitting} />
              <TextField size="small" label="内容配额" value={campaignForm.contentQuota} onChange={(event) => setCampaignForm((current) => ({ ...current, contentQuota: event.target.value }))} type="number" disabled={submitting} />
            </Stack>
            <FormControl size="small" fullWidth disabled={submitting}>
              <InputLabel>账号范围</InputLabel>
              <Select
                label="账号范围"
                value={campaignForm.accountScopeMode}
                onChange={(event) => setCampaignForm((current) => ({ ...current, accountScopeMode: event.target.value as AccountScopeMode }))}
              >
                <MenuItem value="all">全部工作区账号（不限制）</MenuItem>
                <MenuItem value="custom">指定媒体账号</MenuItem>
              </Select>
            </FormControl>
            {campaignForm.accountScopeMode === 'custom' && (
              <FormControl size="small" fullWidth disabled={submitting || data.mediaAccounts.length === 0}>
                <InputLabel>媒体账号</InputLabel>
                <Select
                  multiple
                  label="媒体账号"
                  value={campaignForm.mediaAccountIds}
                  renderValue={(selected) => (selected as string[]).map((accountId) => accountName(data.mediaAccounts, accountId)).join(', ')}
                  onChange={(event) => {
                    const value = event.target.value;
                    setCampaignForm((current) => ({
                      ...current,
                      mediaAccountIds: typeof value === 'string' ? value.split(',') : value,
                    }));
                  }}
                >
                  {data.mediaAccounts.map((account) => (
                    <MenuItem key={account.id} value={account.id}>
                      <Checkbox checked={campaignForm.mediaAccountIds.includes(account.id)} />
                      <ListItemText primary={account.name} secondary={account.status} />
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>
            )}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setCampaignDialogOpen(false)} disabled={submitting}>
            取消
          </Button>
          <Button startIcon={<AddIcon />} variant="contained" onClick={submitCampaign} disabled={submitting || !campaignForm.name.trim()}>
            {submitting ? '创建中' : '创建战役'}
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={copyDialogOpen} onClose={() => !submitting && closeCopyDialog()} fullWidth maxWidth="sm" fullScreen={fullScreenDialog}>
        <DialogTitle>复制为安全草稿</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            {copyDialogError && <Alert severity="error">{copyDialogError}</Alert>}
            {selectedCampaign && (
              <Box>
                <Typography variant="caption" color="text.secondary">
                  来源战役
                </Typography>
                <Typography fontWeight={700} sx={wrappingTextSx}>
                  {selectedCampaign.name}
                </Typography>
              </Box>
            )}
            <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
              <Chip size="small" label="不复制内容" color="info" />
              <Chip size="small" label="不复制发布计划" color="info" />
              <Chip size="small" label="不复制发布任务" color="info" />
              <Chip size="small" label="不复制指标" color="info" />
            </Stack>
            <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
              <Chip size="small" label={`选题 ${copySourceCounts.topics}`} />
              <Chip size="small" label={`排期 ${copySourceCounts.calendarItems}`} />
              <Chip size="small" label={`含内容 ${copySourceCounts.contentLinked}`} />
              <Chip size="small" label={`含发布链路 ${copySourceCounts.publishLinked}`} />
              <Chip size="small" label={`终态/跳过 ${copySourceCounts.terminalRows}`} />
            </Stack>
            <TextField
              size="small"
              label="新战役名称"
              value={copyForm.name}
              onChange={(event) => {
                setCopyDialogError(null);
                setCopyForm((current) => ({ ...current, name: event.target.value }));
              }}
              disabled={submitting}
            />
            <TextField
              size="small"
              label="描述覆盖"
              value={copyForm.description}
              onChange={(event) => setCopyForm((current) => ({ ...current, description: event.target.value }))}
              multiline
              minRows={2}
              disabled={submitting}
            />
            <TextField
              size="small"
              label="目标覆盖"
              value={copyForm.goal}
              onChange={(event) => setCopyForm((current) => ({ ...current, goal: event.target.value }))}
              multiline
              minRows={2}
              disabled={submitting}
            />
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
              <FormControl size="small" fullWidth disabled={submitting}>
                <InputLabel>新状态</InputLabel>
                <Select label="新状态" value={copyForm.status} onChange={(event) => setCopyForm((current) => ({ ...current, status: event.target.value as 'draft' | 'planned' }))}>
                  <MenuItem value="draft">draft</MenuItem>
                  <MenuItem value="planned">planned</MenuItem>
                </Select>
              </FormControl>
              <FormControl size="small" fullWidth disabled={submitting}>
                <InputLabel>审核策略</InputLabel>
                <Select
                  label="审核策略"
                  value={copyForm.approvalStrategy}
                  onChange={(event) => setCopyForm((current) => ({ ...current, approvalStrategy: event.target.value as CampaignCopyFormState['approvalStrategy'] }))}
                >
                  <MenuItem value="reset_pending">重置为待审核</MenuItem>
                  <MenuItem value="not_required">不需要审核</MenuItem>
                </Select>
              </FormControl>
            </Stack>
            <Grid container spacing={0.5}>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControlLabel
                  control={<Checkbox checked={copyForm.copyTopics} onChange={(event) => setCopyForm((current) => ({ ...current, copyTopics: event.target.checked }))} />}
                  label="复制选题"
                  disabled={submitting}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControlLabel
                  control={<Checkbox checked={copyForm.copyCalendarItems} onChange={(event) => setCopyForm((current) => ({ ...current, copyCalendarItems: event.target.checked }))} />}
                  label="复制排期"
                  disabled={submitting}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControlLabel
                  control={<Checkbox checked={copyForm.copyAccountScope} onChange={(event) => setCopyForm((current) => ({ ...current, copyAccountScope: event.target.checked }))} />}
                  label="保留账号范围"
                  disabled={submitting}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControlLabel
                  control={<Checkbox checked={copyForm.includeCanceledOrSkippedItems} onChange={(event) => setCopyForm((current) => ({ ...current, includeCanceledOrSkippedItems: event.target.checked }))} />}
                  label="包含取消/跳过排期"
                  disabled={submitting}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControlLabel
                  control={<Checkbox checked={copyForm.copyCampaignWindow} onChange={(event) => setCopyForm((current) => ({ ...current, copyCampaignWindow: event.target.checked }))} />}
                  label="复制战役时间窗"
                  disabled={submitting}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControlLabel
                  control={<Checkbox checked={copyForm.copyCalendarWindows} onChange={(event) => setCopyForm((current) => ({ ...current, copyCalendarWindows: event.target.checked }))} />}
                  label="复制排期时间窗"
                  disabled={submitting}
                />
              </Grid>
            </Grid>
            <TextField
              size="small"
              label="操作备注"
              value={copyForm.operatorNotes}
              onChange={(event) => setCopyForm((current) => ({ ...current, operatorNotes: event.target.value }))}
              multiline
              minRows={2}
              disabled={submitting}
            />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={closeCopyDialog} disabled={submitting}>
            取消
          </Button>
          <Button startIcon={<ContentCopyOutlinedIcon />} variant="contained" onClick={submitCampaignCopy} disabled={submitting || !selectedCampaign || !canCopySelectedCampaign || !copyForm.name.trim()}>
            {submitting ? '复制中' : '复制战役结构'}
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={Boolean(optimizationDialogSuggestion)} onClose={() => !submitting && closeOptimizationDialog()} fullWidth maxWidth="sm" fullScreen={fullScreenDialog}>
        <DialogTitle>确认应用优化建议</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            {optimizationDialogError && <Alert severity="error">{optimizationDialogError}</Alert>}
            {optimizationDialogSuggestion && (
              <>
                <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                  <Chip size="small" color={optimizationSeverityColor(optimizationDialogSuggestion.severity)} label={optimizationDialogSuggestion.severity} />
                  <Chip size="small" label={optimizationActionLabel(optimizationDialogSuggestion.action)} />
                  <Chip size="small" variant="outlined" label={optimizationDialogSuggestion.ruleId} />
                </Stack>
                <Box>
                  <Typography fontWeight={700} sx={wrappingTextSx}>
                    {optimizationDialogSuggestion.title}
                  </Typography>
                  <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                    {optimizationDialogSuggestion.reason}
                  </Typography>
                </Box>
                <Alert severity="info">
                  {optimizationDialogSuggestion.action === 'pause_topic'
                    ? '只会把符合条件的未来未链接排期设为 skipped，不取消选题。'
                    : optimizationDialogSuggestion.action === 'reschedule_item'
                      ? '只会更新目标排期的发布时间窗口和优化元数据。'
                      : '只会创建新的选题和 planned 排期，不创建内容、发布计划或发布任务。'}
                </Alert>
                {(optimizationDialogSuggestion.action === 'add_topic' || optimizationDialogSuggestion.action === 'reuse_topic') && (
                  <>
                    <TextField size="small" label="标题" value={optimizationForm.title} onChange={(event) => setOptimizationForm((current) => ({ ...current, title: event.target.value }))} disabled={submitting} />
                    <TextField size="small" label="摘要" value={optimizationForm.brief} onChange={(event) => setOptimizationForm((current) => ({ ...current, brief: event.target.value }))} multiline minRows={2} disabled={submitting} />
                    <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
                      <TextField size="small" label="内容类型" value={optimizationForm.contentType} onChange={(event) => setOptimizationForm((current) => ({ ...current, contentType: event.target.value }))} disabled={submitting} />
                      <TextField size="small" label="渠道" value={optimizationForm.channel} onChange={(event) => setOptimizationForm((current) => ({ ...current, channel: event.target.value }))} disabled={submitting} />
                    </Stack>
                    <FormControl size="small" fullWidth disabled={submitting || campaignScopedAccounts.length === 0}>
                      <InputLabel>媒体账号</InputLabel>
                      <Select label="媒体账号" value={optimizationForm.mediaAccountId} onChange={(event) => setOptimizationForm((current) => ({ ...current, mediaAccountId: String(event.target.value) }))}>
                        <MenuItem value="">不指定</MenuItem>
                        {campaignScopedAccounts.map((account) => (
                          <MenuItem key={account.id} value={account.id}>
                            {account.name}
                          </MenuItem>
                        ))}
                      </Select>
                    </FormControl>
                  </>
                )}
                {(optimizationDialogSuggestion.action === 'add_topic' || optimizationDialogSuggestion.action === 'reuse_topic' || optimizationDialogSuggestion.action === 'reschedule_item') && (
                  <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
                    <TextField
                      size="small"
                      label="窗口开始"
                      type="datetime-local"
                      value={optimizationForm.publishWindowStartAt}
                      onChange={(event) => setOptimizationForm((current) => ({ ...current, publishWindowStartAt: event.target.value }))}
                      InputLabelProps={{ shrink: true }}
                      disabled={submitting}
                      fullWidth
                    />
                    <TextField
                      size="small"
                      label="窗口结束"
                      type="datetime-local"
                      value={optimizationForm.publishWindowEndAt}
                      onChange={(event) => setOptimizationForm((current) => ({ ...current, publishWindowEndAt: event.target.value }))}
                      InputLabelProps={{ shrink: true }}
                      disabled={submitting}
                      fullWidth
                    />
                  </Stack>
                )}
                <TextField
                  size="small"
                  label="操作备注"
                  value={optimizationForm.operatorNotes}
                  onChange={(event) => setOptimizationForm((current) => ({ ...current, operatorNotes: event.target.value }))}
                  multiline
                  minRows={2}
                  required={optimizationDialogSuggestion.action === 'pause_topic' || optimizationDialogSuggestion.action === 'reschedule_item'}
                  disabled={submitting}
                />
                {optimizationDialogSuggestion.evidence.length > 0 && (
                  <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                    {optimizationDialogSuggestion.evidence.map((item) => (
                      <Chip key={item} size="small" variant="outlined" label={item} sx={{ maxWidth: '100%', '& .MuiChip-label': { whiteSpace: 'normal' } }} />
                    ))}
                  </Stack>
                )}
              </>
            )}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={closeOptimizationDialog} disabled={submitting}>
            取消
          </Button>
          <Button variant="contained" onClick={submitOptimizationApply} disabled={submitting || !optimizationDialogSuggestion || optimizationApplyUnavailable || optimizationWindowInvalid}>
            {submitting ? '应用中' : '确认应用'}
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={calendarDialogOpen} onClose={() => !submitting && closeCalendarDialog()} fullWidth maxWidth="md" fullScreen={fullScreenDialog}>
        <DialogTitle>手动创建排期</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            {calendarDialogError && <Alert severity="error">{calendarDialogError}</Alert>}
            <TextField size="small" label="排期标题" value={calendarForm.title} onChange={(event) => { setCalendarDialogError(null); setCalendarForm((current) => ({ ...current, title: event.target.value })); }} disabled={!selectedCampaignId || submitting} />
            <TextField size="small" label="摘要" value={calendarForm.brief} onChange={(event) => { setCalendarDialogError(null); setCalendarForm((current) => ({ ...current, brief: event.target.value })); }} multiline minRows={2} disabled={!selectedCampaignId || submitting} />
            <FormControl size="small" fullWidth disabled={!selectedCampaignId || submitting || topicsState.items.length === 0}>
              <InputLabel>关联选题</InputLabel>
              <Select label="关联选题" value={calendarForm.topicId} onChange={(event) => { setCalendarDialogError(null); setCalendarForm((current) => ({ ...current, topicId: String(event.target.value) })); }}>
                <MenuItem value="">暂不关联</MenuItem>
                {topicsState.items.map((topic) => (
                  <MenuItem key={topic.id} value={topic.id}>
                    {topic.title}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
              <TextField size="small" label="内容类型" value={calendarForm.contentType} onChange={(event) => { setCalendarDialogError(null); setCalendarForm((current) => ({ ...current, contentType: event.target.value })); }} disabled={!selectedCampaignId || submitting} fullWidth />
              {campaignChannelOptions.length > 0 ? (
                <FormControl size="small" fullWidth disabled={!selectedCampaignId || submitting}>
                  <InputLabel>渠道</InputLabel>
                  <Select label="渠道" value={calendarForm.channel} onChange={(event) => { setCalendarDialogError(null); setCalendarForm((current) => ({ ...current, channel: String(event.target.value) })); }}>
                    {campaignChannelOptions.map((channel) => (
                      <MenuItem key={channel} value={channel}>
                        {channel}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              ) : (
                <TextField size="small" label="渠道" value={calendarForm.channel} onChange={(event) => { setCalendarDialogError(null); setCalendarForm((current) => ({ ...current, channel: event.target.value })); }} disabled={!selectedCampaignId || submitting} fullWidth />
              )}
            </Stack>
            <FormControl size="small" fullWidth disabled={!selectedCampaignId || submitting || campaignScopedAccounts.length === 0}>
              <InputLabel>媒体账号</InputLabel>
              <Select label="媒体账号" value={calendarForm.mediaAccountId} onChange={(event) => { setCalendarDialogError(null); setCalendarForm((current) => ({ ...current, mediaAccountId: String(event.target.value) })); }}>
                <MenuItem value="">暂不指定</MenuItem>
                {campaignScopedAccounts.map((account) => (
                  <MenuItem key={account.id} value={account.id}>
                    {account.name}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
              <TextField size="small" label="发布时间窗开始" type="datetime-local" value={calendarForm.publishWindowStartAt} onChange={(event) => { setCalendarDialogError(null); setCalendarForm((current) => ({ ...current, publishWindowStartAt: event.target.value })); }} InputLabelProps={{ shrink: true }} disabled={!selectedCampaignId || submitting} fullWidth />
              <TextField size="small" label="发布时间窗结束" type="datetime-local" value={calendarForm.publishWindowEndAt} onChange={(event) => { setCalendarDialogError(null); setCalendarForm((current) => ({ ...current, publishWindowEndAt: event.target.value })); }} InputLabelProps={{ shrink: true }} disabled={!selectedCampaignId || submitting} fullWidth />
            </Stack>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={closeCalendarDialog} disabled={submitting}>
            取消
          </Button>
          <Button startIcon={<PlaylistAddCheckOutlinedIcon />} variant="contained" onClick={submitCalendarItem} disabled={submitting || !selectedCampaignId || !calendarForm.title.trim()}>
            {submitting ? '创建中' : '创建排期'}
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={enrollDialogOpen} onClose={() => !submitting && closeEnrollmentDialog()} fullWidth maxWidth="md" fullScreen={fullScreenDialog}>
        <DialogTitle>加入已有内容</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            {enrollmentDialogError && <Alert severity="error">{enrollmentDialogError}</Alert>}
            {data.contents.length === 0 ? (
              <EmptyText>暂无可加入的已有内容</EmptyText>
            ) : (
              <>
                <FormControl size="small" fullWidth disabled={!selectedCampaignId || submitting}>
                  <InputLabel>已有内容</InputLabel>
                  <Select label="已有内容" value={enrollmentForm.contentId} onChange={(event) => { setEnrollmentDialogError(null); setEnrollmentForm((current) => ({ ...current, contentId: String(event.target.value) })); }}>
                    {data.contents.map((content) => (
                      <MenuItem key={content.id} value={content.id}>
                        {content.title || content.id}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
                <FormControl size="small" fullWidth disabled={!selectedCampaignId || submitting || campaignScopedAccounts.length === 0}>
                  <InputLabel>媒体账号</InputLabel>
                  <Select label="媒体账号" value={enrollmentForm.mediaAccountId} onChange={(event) => { setEnrollmentDialogError(null); setEnrollmentForm((current) => ({ ...current, mediaAccountId: String(event.target.value) })); }}>
                    {campaignScopedAccounts.map((account) => (
                      <MenuItem key={account.id} value={account.id}>
                        {account.name}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
                {campaignScopedAccounts.length === 0 && <EmptyText>当前战役没有可用媒体账号</EmptyText>}
                {campaignChannelOptions.length > 0 ? (
                  <FormControl size="small" fullWidth disabled={!selectedCampaignId || submitting}>
                    <InputLabel>渠道</InputLabel>
                    <Select label="渠道" value={enrollmentForm.channel} onChange={(event) => { setEnrollmentDialogError(null); setEnrollmentForm((current) => ({ ...current, channel: String(event.target.value) })); }}>
                      {campaignChannelOptions.map((channel) => (
                        <MenuItem key={channel} value={channel}>
                          {channel}
                        </MenuItem>
                      ))}
                    </Select>
                  </FormControl>
                ) : (
                  <TextField size="small" label="渠道" value={enrollmentForm.channel} onChange={(event) => { setEnrollmentDialogError(null); setEnrollmentForm((current) => ({ ...current, channel: event.target.value })); }} disabled={!selectedCampaignId || submitting} />
                )}
                <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
                  <TextField size="small" label="发布时间窗开始" type="datetime-local" value={enrollmentForm.publishWindowStartAt} onChange={(event) => { setEnrollmentDialogError(null); setEnrollmentForm((current) => ({ ...current, publishWindowStartAt: event.target.value })); }} InputLabelProps={{ shrink: true }} disabled={!selectedCampaignId || submitting} fullWidth />
                  <TextField size="small" label="发布时间窗结束" type="datetime-local" value={enrollmentForm.publishWindowEndAt} onChange={(event) => { setEnrollmentDialogError(null); setEnrollmentForm((current) => ({ ...current, publishWindowEndAt: event.target.value })); }} InputLabelProps={{ shrink: true }} disabled={!selectedCampaignId || submitting} fullWidth />
                </Stack>
                <TextField size="small" label="标题覆盖" value={enrollmentForm.title} onChange={(event) => { setEnrollmentDialogError(null); setEnrollmentForm((current) => ({ ...current, title: event.target.value })); }} disabled={!selectedCampaignId || submitting} />
                <TextField size="small" label="备注" value={enrollmentForm.brief} onChange={(event) => { setEnrollmentDialogError(null); setEnrollmentForm((current) => ({ ...current, brief: event.target.value })); }} multiline minRows={2} disabled={!selectedCampaignId || submitting} />
              </>
            )}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={closeEnrollmentDialog} disabled={submitting}>
            取消
          </Button>
          <Button
            startIcon={<PlaylistAddCheckOutlinedIcon />}
            variant="contained"
            onClick={submitEnrollment}
            disabled={
              submitting ||
              !selectedCampaignId ||
              data.contents.length === 0 ||
              campaignScopedAccounts.length === 0 ||
              !enrollmentForm.contentId ||
              !enrollmentForm.mediaAccountId ||
              !enrollmentForm.channel.trim() ||
              !enrollmentForm.publishWindowStartAt
            }
          >
            {submitting ? '加入中' : '加入内容'}
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={Boolean(rowDetailItem)} onClose={() => setRowDetailItem(null)} fullWidth maxWidth="md" fullScreen={fullScreenDialog}>
        <DialogTitle>排期详情</DialogTitle>
        <DialogContent>
          {rowDetailItem && (
            <Stack spacing={2} sx={{ pt: 1 }}>
              <Box>
                <Typography fontWeight={800} sx={wrappingTextSx}>
                  {rowDetailItem.title}
                </Typography>
                <Typography color="text.secondary" sx={secondaryTextSx}>
                  {rowDetailItem.brief || rowDetailItem.contentType}
                </Typography>
              </Box>
              <Grid container spacing={1.5}>
                <Grid size={{ xs: 12, md: 6 }}>
                  <InfoRow label="选题" value={topicTitle(topicsState.items, rowDetailItem.topicId)} />
                  <InfoRow label="内容" value={rowDetailItem.contentId ? contentName(data.contents, rowDetailItem.contentId) : '-'} />
                  <InfoRow label="账号" value={accountName(data.mediaAccounts, rowDetailItem.mediaAccountId)} />
                  <InfoRow label="渠道" value={rowDetailItem.channel || '-'} />
                </Grid>
                <Grid size={{ xs: 12, md: 6 }}>
                  <InfoRow label="状态" value={rowDetailItem.status} />
                  <InfoRow label="审核" value={rowDetailItem.approvalRequired ? rowDetailItem.approvalStatus || 'pending' : '无需审核'} />
                  <InfoRow label="发布计划" value={rowDetailItem.publishScheduleId || '-'} />
                  <InfoRow label="发布任务" value={rowDetailItem.publishJobId || '-'} />
                </Grid>
              </Grid>
              <Divider />
              <InfoRow label="开始" value={rowDetailItem.publishWindowStartAt ? formatDate(rowDetailItem.publishWindowStartAt) : '-'} />
              <InfoRow label="结束" value={rowDetailItem.publishWindowEndAt ? formatDate(rowDetailItem.publishWindowEndAt) : '-'} />
              <Box>
                <Typography fontWeight={700}>元数据</Typography>
                <Box component="pre" sx={{ m: 0, mt: 1, p: 1.5, bgcolor: 'action.hover', borderRadius: 1, overflowX: 'auto', fontSize: 12 }}>
                  {metadataText(rowDetailItem.metadata)}
                </Box>
              </Box>
            </Stack>
          )}
        </DialogContent>
        <DialogActions>
          {rowDetailItem && (
            <>
              <Button
                startIcon={<AutoAwesomeOutlinedIcon />}
                onClick={() => {
                  openGenerationDialog(rowDetailItem);
                  setRowDetailItem(null);
                }}
                disabled={submitting || !hasUsableSelectedCampaign || !canGenerateCalendarItem(rowDetailItem)}
              >
                AI生成
              </Button>
              <Button
                startIcon={<PublishOutlinedIcon />}
                onClick={() => {
                  openPublishLinkDialog(rowDetailItem);
                  setRowDetailItem(null);
                }}
                disabled={submitting || !hasUsableSelectedCampaign || !canPublishCalendarItem(rowDetailItem)}
              >
                创建发布计划
              </Button>
            </>
          )}
          <Button onClick={() => setRowDetailItem(null)}>关闭</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={Boolean(generationDialogItem)} onClose={() => !submitting && closeGenerationDialog()} fullWidth maxWidth="sm" fullScreen={fullScreenDialog}>
        <DialogTitle>AI 生成内容</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            {generationDialogError && <Alert severity="error">{generationDialogError}</Alert>}
            {generationDialogItem && (
              <Box>
                <Typography fontWeight={700} sx={wrappingTextSx}>
                  {generationDialogItem.title}
                </Typography>
                <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                  {generationDialogItem.brief || generationDialogItem.contentType}
                </Typography>
              </Box>
            )}
            <TextField
              size="small"
              label="关键词"
              value={generationForm.keywords}
              onChange={(event) => { setGenerationDialogError(null); setGenerationForm((current) => ({ ...current, keywords: event.target.value })); }}
              placeholder="逗号分隔"
              multiline
              minRows={2}
              disabled={submitting}
            />
            <FormControl size="small" fullWidth disabled={submitting}>
              <InputLabel>内容类型</InputLabel>
              <Select label="内容类型" value={generationForm.contentType} onChange={(event) => { setGenerationDialogError(null); setGenerationForm((current) => ({ ...current, contentType: String(event.target.value) })); }}>
                {campaignGenerationContentTypeOptions.map((option) => (
                  <MenuItem key={option.value} value={option.value}>
                    {option.label}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            <FormControl size="small" fullWidth disabled={submitting || data.knowledgeBases.length === 0}>
              <InputLabel>知识库</InputLabel>
              <Select
                multiple
                label="知识库"
                value={generationForm.knowledgeBaseIds}
                renderValue={(selected) => knowledgeBaseNames(data.knowledgeBases, selected as string[])}
                onChange={(event) => {
                  const value = event.target.value;
                  setGenerationDialogError(null);
                  setGenerationForm((current) => ({
                    ...current,
                    knowledgeBaseIds: typeof value === 'string' ? value.split(',') : value,
                  }));
                }}
              >
                {data.knowledgeBases.map((base) => (
                  <MenuItem key={base.id} value={base.id}>
                    <Checkbox checked={generationForm.knowledgeBaseIds.includes(base.id)} />
                    <ListItemText primary={base.name} />
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            <FormControl size="small" fullWidth disabled={submitting || installedSkillPackages.length === 0}>
              <InputLabel>创作技能包</InputLabel>
              <Select
                label="创作技能包"
                value={generationForm.skillPackageVersionId}
                onChange={(event) => { setGenerationDialogError(null); setGenerationForm((current) => ({ ...current, skillPackageVersionId: String(event.target.value) })); }}
              >
                <MenuItem value="">不使用技能包</MenuItem>
                {installedSkillPackages.map((item) => (
                  <MenuItem key={item.entitlement.id} value={item.entitlement.versionId}>
                    {item.package?.name ?? item.entitlement.packageId}
                    {item.version?.version ? ` / ${item.version.version}` : ''}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            <TextField size="small" label="操作备注" value={generationForm.operatorNotes} onChange={(event) => { setGenerationDialogError(null); setGenerationForm((current) => ({ ...current, operatorNotes: event.target.value })); }} multiline minRows={2} disabled={submitting} />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={closeGenerationDialog} disabled={submitting}>
            取消
          </Button>
          <Button startIcon={<AutoAwesomeOutlinedIcon />} variant="contained" onClick={submitGeneration} disabled={submitting || !generationDialogItem || splitKeywords(generationForm.keywords).length === 0}>
            {submitting ? '生成中' : '确认生成'}
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={Boolean(publishLinkDialogItem)} onClose={() => !submitting && closePublishLinkDialog()} fullWidth maxWidth="sm" fullScreen={fullScreenDialog}>
        <DialogTitle>创建发布计划</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            {publishLinkDialogItem && (
              <Box>
                <Typography fontWeight={700} sx={wrappingTextSx}>
                  {publishLinkDialogItem.title}
                </Typography>
                <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                  {publishLinkDialogItem.contentId ? contentName(data.contents, publishLinkDialogItem.contentId) : '缺少内容'}
                </Typography>
              </Box>
            )}
            {publishLinkError && <Alert severity="error">{publishLinkError}</Alert>}
            <TextField
              size="small"
              label="计划名称"
              value={publishLinkForm.name}
              onChange={(event) => {
                setPublishLinkError(null);
                setPublishLinkForm((current) => ({ ...current, name: event.target.value }));
              }}
              disabled={submitting}
            />
            <FormControl size="small" fullWidth disabled={submitting || Boolean(publishLinkDialogItem?.mediaAccountId) || publishLinkAccountOptions.length === 0}>
              <InputLabel>媒体账号</InputLabel>
              <Select
                label="媒体账号"
                value={publishLinkDialogItem?.mediaAccountId || publishLinkForm.mediaAccountId}
                onChange={(event) => {
                  setPublishLinkError(null);
                  setPublishLinkForm((current) => ({ ...current, mediaAccountId: String(event.target.value) }));
                }}
              >
                {publishLinkAccountOptions.map((account) => (
                  <MenuItem key={account.id} value={account.id}>
                    {account.name}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            {publishLinkAccountOptions.length === 0 && <EmptyText>当前战役没有可用媒体账号</EmptyText>}
            <FormControl size="small" fullWidth disabled={submitting}>
              <InputLabel>频率</InputLabel>
              <Select
                label="频率"
                value={publishLinkForm.frequency}
                onChange={(event) => {
                  setPublishLinkError(null);
                  setPublishLinkForm((current) => ({ ...current, frequency: event.target.value as PublishScheduleFrequency }));
                }}
              >
                <MenuItem value="once">一次</MenuItem>
                <MenuItem value="daily">每天</MenuItem>
                <MenuItem value="weekly">每周</MenuItem>
                <MenuItem value="monthly">每月</MenuItem>
              </Select>
            </FormControl>
            <TextField
              size="small"
              label="计划发布时间"
              type="datetime-local"
              value={publishLinkForm.nextRunAt}
              onChange={(event) => {
                setPublishLinkError(null);
                setPublishLinkForm((current) => ({ ...current, nextRunAt: event.target.value }));
              }}
              InputLabelProps={{ shrink: true }}
              disabled={submitting}
            />
            <TextField
              size="small"
              label="操作备注"
              value={publishLinkForm.operatorNotes}
              onChange={(event) => {
                setPublishLinkError(null);
                setPublishLinkForm((current) => ({ ...current, operatorNotes: event.target.value }));
              }}
              multiline
              minRows={2}
              disabled={submitting}
            />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={closePublishLinkDialog} disabled={submitting}>
            取消
          </Button>
          <Button
            startIcon={<PublishOutlinedIcon />}
            variant="contained"
            onClick={submitPublishLink}
            disabled={
              submitting ||
              !publishLinkDialogItem ||
              !canPublishCalendarItem(publishLinkDialogItem) ||
              !(publishLinkDialogItem.mediaAccountId || publishLinkForm.mediaAccountId) ||
              !publishLinkForm.nextRunAt
            }
          >
            {submitting ? '创建中' : '确认创建'}
          </Button>
        </DialogActions>
      </Dialog>
    </Stack>
  );
}
