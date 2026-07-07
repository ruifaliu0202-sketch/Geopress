import { type ReactNode, useEffect, useMemo, useRef, useState } from 'react';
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
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import AddIcon from '@mui/icons-material/Add';
import AccountCircleOutlinedIcon from '@mui/icons-material/AccountCircleOutlined';
import AssignmentTurnedInOutlinedIcon from '@mui/icons-material/AssignmentTurnedInOutlined';
import ChevronLeftIcon from '@mui/icons-material/ChevronLeft';
import ChevronRightIcon from '@mui/icons-material/ChevronRight';
import CloudSyncOutlinedIcon from '@mui/icons-material/CloudSyncOutlined';
import ContentPasteSearchOutlinedIcon from '@mui/icons-material/ContentPasteSearchOutlined';
import LoginOutlinedIcon from '@mui/icons-material/LoginOutlined';
import ErrorOutlineOutlinedIcon from '@mui/icons-material/ErrorOutlineOutlined';
import FactCheckOutlinedIcon from '@mui/icons-material/FactCheckOutlined';
import Inventory2OutlinedIcon from '@mui/icons-material/Inventory2Outlined';
import LibraryBooksOutlinedIcon from '@mui/icons-material/LibraryBooksOutlined';
import PsychologyAltOutlinedIcon from '@mui/icons-material/PsychologyAltOutlined';
import PublishedWithChangesOutlinedIcon from '@mui/icons-material/PublishedWithChangesOutlined';
import ScheduleOutlinedIcon from '@mui/icons-material/ScheduleOutlined';
import SyncOutlinedIcon from '@mui/icons-material/SyncOutlined';
import TuneOutlinedIcon from '@mui/icons-material/TuneOutlined';
import DeleteOutlineIcon from '@mui/icons-material/DeleteOutline';
import DriveFileMoveOutlinedIcon from '@mui/icons-material/DriveFileMoveOutlined';
import type { DialogKey, ViewKey } from '../../appTypes';
import {
  completeOnboarding,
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
import { InfoRow, MetricCard, Section, VIPFeatureButton } from '../../components/common';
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
  MediaMatrixView,
  SkillPackagesView,
} from './productPages';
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

type SummaryCardItem = {
  label: string;
  value: string | number;
  helper: string;
  tone?: OperationalTone;
  selected?: boolean;
  onClick?: () => void;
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

const generatedContentStatusLegendOptions: StatusChipOption[] = [
  contentStatusOptions.draft,
  contentStatusOptions.review,
  contentStatusOptions.approved,
  contentStatusOptions.scheduled,
  contentStatusOptions.published,
  contentStatusOptions.failed,
];

const allContentStatusLegendOptions: StatusChipOption[] = [...generatedContentStatusLegendOptions, contentStatusOptions.archived];

const publishJobStatusLegendOptions: StatusChipOption[] = [
  publishJobStatusOptions.queued,
  publishJobStatusOptions.running,
  publishJobStatusOptions.manual_pending,
  publishJobStatusOptions.retrying,
  publishJobStatusOptions.succeeded,
  publishJobStatusOptions.failed,
];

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

function countBy<T>(items: T[], predicate: (item: T) => boolean) {
  return items.reduce((total, item) => total + (predicate(item) ? 1 : 0), 0);
}

function percentageLabel(value: number, total: number) {
  if (total <= 0) {
    return '0%';
  }
  return `${Math.round((value / total) * 100)}%`;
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
  onLoginMediaAccount: (accountId: string) => void;
  onPreparePublish: (contentId: string) => void;
}) {
  if (view === 'knowledge') {
    return <KnowledgeView token={token} workspaceId={workspaceId} data={workspace} openDialog={openDialog} onChanged={onChanged} />;
  }
  if (view === 'accounts') {
    return <AccountsView data={workspace} openDialog={openDialog} onLoginMediaAccount={onLoginMediaAccount} />;
  }
  if (view === 'mediaMatrix') {
    return <MediaMatrixView token={token} workspaceId={workspaceId} data={workspace} onChanged={onChanged} />;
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
    return <GenerateView data={workspace} openDialog={openDialog} />;
  }
  if (view === 'contents') {
    return <ContentsView contents={workspace.contents} openDialog={openDialog} onPreparePublish={onPreparePublish} />;
  }
  if (view === 'schedules') {
    return <SchedulesView data={workspace} openDialog={openDialog} />;
  }
  if (view === 'jobs') {
    return <JobsView data={workspace} />;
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
  const publishableContents = data.contents.filter((content) => content.status === 'draft' || content.status === 'approved');
  const activeJobs = data.publishJobs.filter((job) => matchesJobFilter(job, 'active') || job.status === 'manual_pending');
  const failedJobs = data.publishJobs.filter((job) => job.status === 'failed');
  const nextPublishContent = publishableContents[0];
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

  return (
    <Stack spacing={3}>
      <Section
        title="下一步"
        action={<Button size="small" startIcon={<SyncOutlinedIcon />} onClick={() => openDialog('generate')}>生成内容</Button>}
      >
        <Grid container spacing={1.5}>
          <Grid size={{ xs: 12, md: 6, xl: 3 }}>
            <OperationActionCard
              icon={<LibraryBooksOutlinedIcon />}
              title="补齐知识上下文"
              status={knowledgeStatus}
              description="先保证知识库包里有可用资产，再让创作和活动 Agent 引用真实资料。"
              tone={failedKnowledgeAssets > 0 ? 'error' : readyKnowledgeAssets > 0 ? 'success' : 'warning'}
              actionLabel={data.knowledgeBases.length === 0 ? '新建知识库包' : '上传/创建资产'}
              onAction={() => openDialog(data.knowledgeBases.length === 0 ? 'knowledgeBase' : 'knowledgeAsset')}
            />
          </Grid>
          <Grid size={{ xs: 12, md: 6, xl: 3 }}>
            <OperationActionCard
              icon={<AccountCircleOutlinedIcon />}
              title="准备媒体账号"
              status={accountStatus}
              description="发布前确认账号已连接，避免计划触发后停在登录或授权步骤。"
              tone={accountsNeedAuth > 0 ? 'warning' : connectedAccounts > 0 ? 'success' : 'default'}
              actionLabel="绑定账号"
              onAction={() => openDialog('mediaAccount')}
            />
          </Grid>
          <Grid size={{ xs: 12, md: 6, xl: 3 }}>
            <OperationActionCard
              icon={<ContentPasteSearchOutlinedIcon />}
              title="推进内容到发布"
              status={contentStatus}
              description="草稿和审核通过内容可以直接进入发布准备，缺内容时先用关键词生成。"
              tone={publishableContents.length > 0 ? 'info' : 'default'}
              actionLabel={nextPublishContent ? '准备发布' : '开始创作'}
              onAction={() => (nextPublishContent ? onPreparePublish(nextPublishContent.id) : openDialog('generate'))}
            />
          </Grid>
          <Grid size={{ xs: 12, md: 6, xl: 3 }}>
            <OperationActionCard
              icon={<PublishedWithChangesOutlinedIcon />}
              title="检查发布队列"
              status={jobStatus}
              description="失败和待人工发布任务优先处理；没有队列时先把内容排入计划。"
              tone={failedJobs.length > 0 ? 'error' : activeJobs.length > 0 ? 'warning' : 'default'}
              actionLabel="新建计划"
              onAction={() => openDialog('schedule')}
            />
          </Grid>
        </Grid>
      </Section>
      <Grid container spacing={2}>
        <MetricCard label="知识库" value={data.overview.knowledgeBaseCount} helper="生成内容的上下文资产" />
        <MetricCard label="媒体账号" value={data.overview.mediaAccountCount} helper="当前工作区绑定账号" />
        <MetricCard label="内容草稿" value={data.overview.draftCount} helper="等待编辑或排程" />
        <MetricCard label="异常任务" value={data.overview.failedJobs} helper="需要人工处理或重试" tone="error" />
      </Grid>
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
  data,
  openDialog,
  onLoginMediaAccount,
}: {
  data: WorkspaceData;
  openDialog: (dialog: DialogKey) => void;
  onLoginMediaAccount: (accountId: string) => void;
}) {
  const connectedAccounts = countBy(data.mediaAccounts, (account) => account.status === 'connected');
  const accountsNeedAuth = data.mediaAccounts.filter(accountRequiresAuthorization);
  const warningAccounts = data.mediaAccounts.filter(accountHasHealthWarning);
  const matrixReadyAccounts = countBy(
    data.mediaAccounts,
    (account) => Boolean(account.lastProfileSyncedAt || account.lastMetricsSyncedAt || account.lastSyncStatus === 'succeeded') || matrixMetadataCount(account) > 0,
  );
  const loginTarget = accountsNeedAuth[0] ?? warningAccounts.find((account) => account.status !== 'connected');

  return (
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
          <MediaAccountsTable accounts={data.mediaAccounts} platforms={data.mediaPlatforms} onLogin={onLoginMediaAccount} />
        </Stack>
      </Section>
    </Stack>
  );
}

function GenerateView({ data, openDialog }: { data: WorkspaceData; openDialog: (dialog: DialogKey) => void }) {
  const [contentFilter, setContentFilter] = useState<ContentFilter>('all');
  const generatedContents = data.contents.filter((item) => item.source !== 'manual');
  const filteredGeneratedContents = generatedContents.filter((content) => matchesContentFilter(content, contentFilter));
  const contentCounts: Record<ContentFilter, number> = {
    all: generatedContents.length,
    draft: countBy(generatedContents, (content) => content.status === 'draft'),
    review: countBy(generatedContents, (content) => content.status === 'review'),
    approved: countBy(generatedContents, (content) => content.status === 'approved'),
    scheduled: countBy(generatedContents, (content) => content.status === 'scheduled'),
    published: countBy(generatedContents, (content) => content.status === 'published'),
    failed: countBy(generatedContents, (content) => content.status === 'failed'),
    archived: countBy(generatedContents, (content) => content.status === 'archived'),
    manual: 0,
    ai: generatedContents.length,
  };
  const readyKnowledgeAssets = countBy(data.knowledgeAssets, (asset) => asset.status === 'ready');
  const connectedAccounts = countBy(data.mediaAccounts, (account) => account.status === 'connected');

  return (
    <Section
      title="AI 创作"
      action={
        <Button startIcon={<PsychologyAltOutlinedIcon />} variant="contained" onClick={() => openDialog('generate')} data-tour-id="generate-start">
          开始创作
        </Button>
      }
    >
      <Stack spacing={2}>
        <SummaryGrid
          items={[
            {
              label: 'AI 内容',
              value: generatedContents.length,
              helper: '由关键词或 Agent 生成',
              tone: generatedContents.length > 0 ? 'info' : 'default',
            },
            {
              label: '草稿池',
              value: contentCounts.draft,
              helper: '等待编辑和发布准备',
              tone: contentCounts.draft > 0 ? 'warning' : 'default',
            },
            {
              label: '可用知识资产',
              value: readyKnowledgeAssets,
              helper: '影响生成事实密度',
              tone: readyKnowledgeAssets > 0 ? 'success' : 'warning',
            },
            {
              label: '可发布账号',
              value: connectedAccounts,
              helper: '影响创作后的投放闭环',
              tone: connectedAccounts > 0 ? 'success' : 'default',
            },
          ]}
        />
        <Grid container spacing={1.5}>
          <Grid size={{ xs: 12, md: 6 }}>
            <OperationActionCard
              icon={<PsychologyAltOutlinedIcon />}
              title="从关键词生成"
              status={readyKnowledgeAssets > 0 ? '会优先引用可用知识资产' : '缺少可用知识资产时仅能按关键词生成'}
              description="输入主题、关键词和目标平台，生成后进入内容表继续编辑或准备发布。"
              tone={readyKnowledgeAssets > 0 ? 'info' : 'warning'}
              actionLabel="开始创作"
              onAction={() => openDialog('generate')}
            />
          </Grid>
          <Grid size={{ xs: 12, md: 6 }}>
            <OperationActionCard
              icon={<FactCheckOutlinedIcon />}
              title="检查生成结果"
              status={`${contentCounts.review + contentCounts.approved} 篇内容已进入审核或通过状态`}
              description="用状态筛选生成内容，优先处理草稿、失败和待审核项，避免生成后堆积。"
              actionLabel="查看草稿"
              onAction={() => setContentFilter('draft')}
            />
          </Grid>
        </Grid>
        <StatusLegend
          icon={<TuneOutlinedIcon fontSize="small" />}
          title="创作流转状态"
          options={generatedContentStatusLegendOptions}
        />
        <FilterChipBar<ContentFilter>
          value={contentFilter}
          options={['all', 'draft', 'review', 'approved', 'scheduled', 'published', 'failed']}
          labels={contentFilterLabels}
          counts={contentCounts}
          onChange={setContentFilter}
        />
        <ContentTable contents={filteredGeneratedContents} />
      </Stack>
    </Section>
  );
}

function ContentsView({
  contents,
  openDialog,
  onPreparePublish,
}: {
  contents: Content[];
  openDialog: (dialog: DialogKey) => void;
  onPreparePublish: (contentId: string) => void;
}) {
  const [contentFilter, setContentFilter] = useState<ContentFilter>('all');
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
        <ContentTable contents={filteredContents} onPreparePublish={onPreparePublish} />
      </Stack>
    </Section>
  );
}

function SchedulesView({ data, openDialog }: { data: WorkspaceData; openDialog: (dialog: DialogKey) => void }) {
  const [scheduleFilter, setScheduleFilter] = useState<ScheduleFilter>('all');
  const filteredSchedules = data.publishSchedules.filter((schedule) => matchesScheduleFilter(schedule, scheduleFilter));
  const enabledSchedules = countBy(data.publishSchedules, (schedule) => schedule.enabled);
  const scheduleCounts: Record<ScheduleFilter, number> = {
    all: data.publishSchedules.length,
    enabled: enabledSchedules,
    paused: data.publishSchedules.length - enabledSchedules,
  };
  const connectedAccounts = countBy(data.mediaAccounts, (account) => account.status === 'connected');
  const schedulableContents = countBy(data.contents, (content) => content.status === 'draft' || content.status === 'approved');

  return (
    <Section
      title="发布计划"
      action={<Button startIcon={<ScheduleOutlinedIcon />} variant="contained" onClick={() => openDialog('schedule')}>新建计划</Button>}
    >
      <Stack spacing={2}>
        <SummaryGrid
          items={[
            { label: '计划总数', value: data.publishSchedules.length, helper: '自动发布触发器', tone: data.publishSchedules.length > 0 ? 'info' : 'default' },
            { label: '启用中', value: enabledSchedules, helper: '会继续生成发布任务', tone: enabledSchedules > 0 ? 'success' : 'default' },
            { label: '可排程内容', value: schedulableContents, helper: '草稿或已通过内容', tone: schedulableContents > 0 ? 'warning' : 'default' },
            { label: '可用账号', value: connectedAccounts, helper: '已连接媒体账号', tone: connectedAccounts > 0 ? 'success' : 'warning' },
          ]}
        />
        <Alert severity={connectedAccounts > 0 && schedulableContents > 0 ? 'info' : 'warning'}>
          发布计划需要同时选择内容和已连接媒体账号。没有账号或内容时，先完成账号绑定和内容准备，再创建计划。
        </Alert>
        <StatusLegend
          icon={<ScheduleOutlinedIcon fontSize="small" />}
          title="计划分组"
          options={[
            { label: '启用中', color: 'success' },
            { label: '已暂停', color: 'default' },
          ]}
        />
        <FilterChipBar<ScheduleFilter>
          value={scheduleFilter}
          options={['all', 'enabled', 'paused']}
          labels={scheduleFilterLabels}
          counts={scheduleCounts}
          onChange={setScheduleFilter}
        />
        <SchedulesTable data={{ ...data, publishSchedules: filteredSchedules }} />
      </Stack>
    </Section>
  );
}

function JobsView({ data }: { data: WorkspaceData }) {
  const [jobFilter, setJobFilter] = useState<JobFilter>('all');
  const filteredJobs = data.publishJobs.filter((job) => matchesJobFilter(job, jobFilter));
  const activeJobs = countBy(data.publishJobs, (job) => matchesJobFilter(job, 'active'));
  const manualPendingJobs = countBy(data.publishJobs, (job) => job.status === 'manual_pending');
  const failedJobs = countBy(data.publishJobs, (job) => job.status === 'failed');
  const jobCounts: Record<JobFilter, number> = {
    all: data.publishJobs.length,
    active: activeJobs,
    manual_pending: manualPendingJobs,
    failed: failedJobs,
    succeeded: countBy(data.publishJobs, (job) => job.status === 'succeeded'),
  };

  return (
    <Section title="发布任务">
      <Stack spacing={2} data-tour-id="jobs-list">
        <SummaryGrid
          items={[
            { label: '任务总数', value: data.publishJobs.length, helper: '由计划或手动发布产生', tone: data.publishJobs.length > 0 ? 'info' : 'default' },
            { label: '进行中', value: activeJobs, helper: '排队、发布中或重试中', tone: activeJobs > 0 ? 'warning' : 'default' },
            { label: '待人工发布', value: manualPendingJobs, helper: '需要进入平台完成确认', tone: manualPendingJobs > 0 ? 'warning' : 'default' },
            { label: '失败', value: failedJobs, helper: '查看消息后重新准备', tone: failedJobs > 0 ? 'error' : 'default' },
          ]}
        />
        {(failedJobs > 0 || manualPendingJobs > 0) && (
          <Alert severity={failedJobs > 0 ? 'error' : 'warning'}>
            {failedJobs > 0
              ? '存在失败任务。请查看任务消息、账号状态和外部结果，再重新准备发布或创建新的计划。'
              : '存在待人工发布任务。请根据任务消息进入对应平台完成人工确认。'}
          </Alert>
        )}
        <StatusLegend
          icon={<ErrorOutlineOutlinedIcon fontSize="small" />}
          title="发布任务状态"
          options={publishJobStatusLegendOptions}
        />
        <FilterChipBar<JobFilter>
          value={jobFilter}
          options={['all', 'active', 'manual_pending', 'failed', 'succeeded']}
          labels={jobFilterLabels}
          counts={jobCounts}
          onChange={setJobFilter}
        />
        <JobsTable data={{ ...data, publishJobs: filteredJobs }} />
      </Stack>
    </Section>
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
