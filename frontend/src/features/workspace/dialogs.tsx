import { type ReactNode, useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  ButtonBase,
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
  IconButton,
  InputLabel,
  Link,
  LinearProgress,
  List,
  ListItem,
  ListItemText,
  MenuItem,
  Paper,
  Select,
  Stack,
  Switch,
  TextField,
  Tooltip,
  ToggleButton,
  ToggleButtonGroup,
  Typography,
} from '@mui/material';
import ChevronLeftIcon from '@mui/icons-material/ChevronLeft';
import ChevronRightIcon from '@mui/icons-material/ChevronRight';
import CheckCircleIcon from '@mui/icons-material/CheckCircle';
import ContentCopyIcon from '@mui/icons-material/ContentCopy';
import ErrorIcon from '@mui/icons-material/Error';
import FiberManualRecordIcon from '@mui/icons-material/FiberManualRecord';
import ScheduleOutlinedIcon from '@mui/icons-material/ScheduleOutlined';
import SendOutlinedIcon from '@mui/icons-material/SendOutlined';
import UploadFileOutlinedIcon from '@mui/icons-material/UploadFileOutlined';
import neteaseIcon from '../../assets/channel-icons/netease.ico';
import sohuIcon from '../../assets/channel-icons/sohu.ico';
import toutiaoIcon from '../../assets/channel-icons/toutiao.ico';
import xiaohongshuIcon from '../../assets/channel-icons/xiaohongshu.ico';
import type { DialogKey, ViewKey } from '../../appTypes';
import {
  confirmPublishJob,
  completeMediaAccountBrowserLogin,
  createContent,
  createContentGenerationRun,
  createKnowledgeAssetFromText,
  createKnowledgeBase,
  createMediaAccount,
  createPublishJob,
  createPublishJobRun,
  createPublishSchedule,
  fetchMediaAccountAuthStatus,
  fetchInstalledSkillPackages,
  fetchContentGenerationRun,
  preparePublish,
  sendMediaAccountAuthAction,
  startMediaAccountAuth,
  startMediaAccountBrowserLogin,
  streamContentGenerationRunEvents,
  streamPublishJobRunEvents,
  uploadKnowledgeAsset,
} from '../../api';
import {
  normalizeGenerationTrace,
  normalizeGenerationTraceStep,
  normalizePerformanceInsightContext,
} from '../../generationTrace';
import { DialogBaseProps, FormDialog, InfoRow, SelectField, VIPFeatureButton } from '../../components/common';
import { WorkflowDrawer } from '../../components/WorkflowDrawer';
import type { WorkflowState, WorkflowStep, WorkflowStepStatus } from '../../components/workflowModel';
import type {
  Content,
  ContentGenerationRunEvent,
  GenerationTrace,
  GenerationTraceStep,
  InstalledSkillPackage,
  KnowledgeBase,
  MediaAccount,
  MediaAccountAuthState,
  MediaPlatform,
  PreparedPost,
  PreparePublishResponse,
  PublishJobRunEvent,
  PublishJobRunStreamEvent,
  PublishScheduleFrequency,
  StartMediaAccountBrowserLoginResponse,
  StartMediaAccountAuthResponse,
  User,
  WorkspaceData,
  MediaPlatformConnectMethod,
  XiaohongshuContentDeclarationType,
  XiaohongshuContentSource,
  XiaohongshuPlatformPayload,
  XiaohongshuTemplateIntent,
  XiaohongshuVisibility,
} from '../../types';
import {
  defaultScheduleInputValue,
  connectMethodLabel,
  isMarkdownPrompt,
  knowledgeBaseNames,
  mediaAccountStatusLabel,
  platformName,
  splitGenerationKeywords,
  splitKeywords,
} from '../../utils/formatters';
import {
  contentPublishFormatId,
  platformContentFormatOptions,
  supportsAutomaticPublishFormat,
} from './contentFormatModel';

type KnowledgeScopeMode = 'auto' | 'selected' | 'none';

const publishWorkflowStageLabels: Record<string, string> = {
  prepare_post: '准备发布稿',
  validate_account: '校验发布账号',
  start_publish_adapter: '启动发布适配器',
  load_browser_profile: '加载浏览器登录态',
  check_login_state: '检查账号登录态',
  open_editor: '打开发布编辑器',
  fill_content: '填写发布内容',
  platform_precheck: '平台发布前校验',
  select_template: '选择排版模板',
  apply_cover_settings: '应用封面设置',
  fill_final_content: '填写最终笔记内容',
  apply_content_declaration: '应用内容类型声明',
  apply_visibility: '应用可见范围',
  apply_permissions: '应用互动权限',
  submit_publish: '提交发布',
  capture_result: '捕捉发布结果',
  persist_result: '保存发布结果',
  schedule_reconcile: '等待结果回流',
  publish_failed: '发布执行失败',
};

const publishWorkflowStageOrder = [
  'prepare_post',
  'validate_account',
  'start_publish_adapter',
  'load_browser_profile',
  'check_login_state',
  'open_editor',
  'fill_content',
  'platform_precheck',
  'select_template',
  'apply_cover_settings',
  'fill_final_content',
  'apply_content_declaration',
  'apply_visibility',
  'apply_permissions',
  'submit_publish',
  'capture_result',
  'persist_result',
  'schedule_reconcile',
];

function knowledgeAssetFilename(title: string) {
  const normalized = title.trim().replace(/[\\/:*?"<>|]/g, '-');
  return `${normalized || 'knowledge-asset'}.md`;
}

function createPublishWorkflowState(platformNameValue: string): WorkflowState {
  return {
    open: true,
    blocking: false,
    title: '自动发布进度',
    subtitle: `${platformNameValue || '媒体平台'}浏览器发布任务已启动`,
    steps: publishWorkflowStageOrder.map((stage, index) => ({
      id: stage,
      label: publishWorkflowStageLabels[stage] ?? stage,
      status: index === 0 ? 'running' : 'pending',
      summary: index === 0 ? '正在提交发布执行请求。' : '等待前置节点完成。',
      details: [],
      warnings: [],
    })),
    warnings: [],
  };
}

function publishWorkflowStatus(status: string): WorkflowStepStatus {
  if (status === 'manual_required') {
    return 'manual_required';
  }
  if (status === 'timeout' || status === 'canceled') {
    return 'failed';
  }
  if (status === 'pending' || status === 'running' || status === 'succeeded' || status === 'failed' || status === 'skipped') {
    return status;
  }
  return 'running';
}

function publishEventDetailLines(event: PublishJobRunEvent) {
  const lines: string[] = [];
  for (const [key, value] of Object.entries(event.details ?? {})) {
    if (value === undefined || value === null || value === '') {
      continue;
    }
    lines.push(`${key}: ${typeof value === 'object' ? JSON.stringify(value) : String(value)}`);
  }
  if (event.evidence?.pageUrl) {
    lines.push(`页面: ${String(event.evidence.pageUrl)}`);
  }
  if (event.evidence?.screenshotPath) {
    lines.push(`截图: ${String(event.evidence.screenshotPath)}`);
  }
  return lines.slice(0, 6);
}

function applyPublishWorkflowEvent(steps: WorkflowStep[], event: PublishJobRunEvent): WorkflowStep[] {
  const id = event.nodeId || event.stage;
  const existingIndex = steps.findIndex((step) => step.id === id);
  const nextStatus = publishWorkflowStatus(event.status);
  const warning =
    event.status === 'manual_required'
      ? event.message || event.errorMessage || '平台需要人工接管。'
      : event.errorMessage || '';
  if (existingIndex < 0) {
    return [
      ...steps,
      {
        id,
        label: event.title || publishWorkflowStageLabels[id] || id,
        status: nextStatus,
        summary: event.message || event.title || '发布节点状态已更新。',
        details: publishEventDetailLines(event),
        warnings: warning ? [warning] : [],
      },
    ];
  }
  return steps.map((step, index) => {
    if (index < existingIndex && step.status === 'pending') {
      return { ...step, status: 'succeeded' };
    }
    if (index !== existingIndex) {
      return step;
    }
    return {
      ...step,
      label: event.title || step.label,
      status: nextStatus,
      summary: event.message || step.summary,
      details: publishEventDetailLines(event),
      warnings: warning ? [warning] : [],
    };
  });
}

function applyPublishRunTerminal(steps: WorkflowStep[], streamEvent: PublishJobRunStreamEvent): WorkflowStep[] {
  if (streamEvent.type === 'failed') {
    const activeIndex = Math.max(0, steps.findIndex((step) => step.status === 'running' || step.status === 'pending'));
    return steps.map((step, index) => ({
      ...step,
      status: index < activeIndex ? 'succeeded' : index === activeIndex ? 'failed' : step.status,
      warnings: index === activeIndex && streamEvent.error ? [streamEvent.error] : step.warnings,
    }));
  }
  const manualRequired = streamEvent.run?.status === 'manual_required';
  return steps.map((step) => ({
    ...step,
    status: step.status === 'pending' || step.status === 'running' ? (manualRequired ? 'skipped' : 'succeeded') : step.status,
  }));
}

function ComposerSection({ title, helper, children }: { title: string; helper?: string; children: ReactNode }) {
  return (
    <Paper
      variant="outlined"
      sx={{
        p: { xs: 1.5, sm: 2 },
        borderRadius: 1,
        bgcolor: 'background.paper',
        borderColor: 'divider',
        minWidth: 0,
      }}
    >
      <Stack spacing={1.5} sx={{ minWidth: 0 }}>
        <Box>
          <Typography fontWeight={700} sx={{ lineHeight: 1.35 }}>
            {title}
          </Typography>
          {helper && (
            <Typography variant="body2" color="text.secondary" sx={{ mt: 0.25, overflowWrap: 'anywhere' }}>
              {helper}
            </Typography>
          )}
        </Box>
        {children}
      </Stack>
    </Paper>
  );
}

function ComposerPreviewShell({
  title,
  subtitle,
  children,
}: {
  title: string;
  subtitle?: string;
  children: ReactNode;
}) {
  return (
    <Paper
      variant="outlined"
      sx={{
        p: { xs: 1.5, sm: 2 },
        borderRadius: 1,
        bgcolor: '#F7F8FA',
        borderColor: 'divider',
        minHeight: { md: 420 },
        maxHeight: { md: 'calc(100vh - 220px)' },
        overflowY: { md: 'auto' },
        minWidth: 0,
      }}
    >
      <Stack spacing={1.5} sx={{ minWidth: 0 }}>
        <Box>
          <Typography fontWeight={800} sx={{ lineHeight: 1.35 }}>
            {title}
          </Typography>
          {subtitle && (
            <Typography variant="body2" color="text.secondary" sx={{ mt: 0.25, overflowWrap: 'anywhere' }}>
              {subtitle}
            </Typography>
          )}
        </Box>
        {children}
      </Stack>
    </Paper>
  );
}

function ComposerEmptyState({ title, description }: { title: string; description: string }) {
  return (
    <Box
      sx={{
        border: '1px dashed',
        borderColor: 'divider',
        borderRadius: 1,
        p: 2,
        bgcolor: 'background.paper',
        minHeight: 140,
        display: 'flex',
        flexDirection: 'column',
        justifyContent: 'center',
      }}
    >
      <Typography fontWeight={700}>{title}</Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5, overflowWrap: 'anywhere' }}>
        {description}
      </Typography>
    </Box>
  );
}

function ComposerMetaRow({ label, value }: { label: string; value: string }) {
  return (
    <Stack direction="row" justifyContent="space-between" spacing={1.5} sx={{ minWidth: 0 }}>
      <Typography variant="body2" color="text.secondary" sx={{ flexShrink: 0 }}>
        {label}
      </Typography>
      <Typography variant="body2" fontWeight={700} sx={{ textAlign: 'right', overflowWrap: 'anywhere', minWidth: 0 }}>
        {value}
      </Typography>
    </Stack>
  );
}

function upsertGenerationTraceStep(trace: GenerationTrace, step: GenerationTraceStep): GenerationTrace {
  const normalizedStep = normalizeGenerationTraceStep(step);
  const steps = trace.steps ?? [];
  const nextSteps = steps.some((item) => item.id === normalizedStep.id)
    ? steps.map((item) => (item.id === normalizedStep.id ? normalizedStep : item))
    : [...steps, normalizedStep];
  return {
    ...trace,
    steps: nextSteps,
    warnings: collectGenerationTraceWarnings(nextSteps),
    performanceInsights: normalizedStep.performanceInsights
      ? normalizePerformanceInsightContext(normalizedStep.performanceInsights)
      : trace.performanceInsights,
  };
}

function collectGenerationTraceWarnings(steps: GenerationTraceStep[]) {
  return Array.from(new Set(steps.flatMap((step) => step.warnings ?? []).filter(Boolean)));
}

function traceFromGenerationRunEvent(trace: GenerationTrace, event: ContentGenerationRunEvent): GenerationTrace {
  if (event.trace) {
    return normalizeGenerationTrace(event.trace);
  }
  if (event.step) {
    return upsertGenerationTraceStep(trace, event.step);
  }
  return trace;
}

function enabledComposerPlatforms(data: WorkspaceData) {
  return data.mediaPlatforms.filter((platform) => platform.enabled);
}

function defaultComposerPlatformId(data: WorkspaceData) {
  const connectedAccount = data.mediaAccounts.find((account) => account.status === 'connected');
  if (connectedAccount && data.mediaPlatforms.some((platform) => platform.id === connectedAccount.platformId && platform.enabled)) {
    return connectedAccount.platformId;
  }
  return enabledComposerPlatforms(data)[0]?.id ?? '';
}

function defaultComposerAccountId(data: WorkspaceData, platformId: string) {
  return data.mediaAccounts.find((account) => account.platformId === platformId && account.status === 'connected')?.id ?? '';
}

function summarizeKeywords(items: string[]) {
  if (items.length === 0) {
    return '等待输入关键词';
  }
  return items.slice(0, 4).join('、') + (items.length > 4 ? ` 等 ${items.length} 项` : '');
}

export function WorkspaceDialogs({
  dialog,
  token,
  workspaceId,
  data,
  selectedContentId,
  selectedMediaAccountId,
  onClose,
  onCreated,
  onStartGenerationThinking,
  onGeneratedTrace,
  onThinkingFailed,
  onGenerationAccepted,
  onGenerationCanceled,
  onGenerationCompleted,
}: {
  dialog: DialogKey;
  token: string;
  workspaceId: string;
  data: WorkspaceData;
  selectedContentId: string;
  selectedMediaAccountId: string;
  onClose: () => void;
  onCreated: (nextView?: ViewKey, options?: { keepOpen?: boolean }) => void;
  onStartGenerationThinking: () => void;
  onGeneratedTrace: (trace: GenerationTrace, status: string) => void;
  onThinkingFailed: (message: string) => void;
  onGenerationAccepted: (runId: string) => void;
  onGenerationCanceled: (trace: GenerationTrace) => void;
  onGenerationCompleted: (content: Content) => void;
}) {
  const selectedMediaAccount = data.mediaAccounts.find((account) => account.id === selectedMediaAccountId) ?? null;

  return (
    <>
      <KnowledgeBaseDialog
        open={dialog === 'knowledgeBase'}
        token={token}
        workspaceId={workspaceId}
        onClose={onClose}
        onCreated={() => onCreated('knowledge')}
      />
      <KnowledgeAssetDialog
        open={dialog === 'knowledgeAsset'}
        token={token}
        workspaceId={workspaceId}
        bases={data.knowledgeBases}
        user={data.user}
        onClose={onClose}
        onCreated={() => onCreated('knowledge')}
      />
      <MediaAccountDialog
        open={dialog === 'mediaAccount'}
        token={token}
        workspaceId={workspaceId}
        platforms={data.mediaPlatforms}
        onClose={onClose}
        onCreated={() => onCreated('accounts')}
      />
      <MediaAccountConnectDialog
        open={dialog === 'mediaAccountLogin'}
        token={token}
        workspaceId={workspaceId}
        account={selectedMediaAccount}
        platform={selectedMediaAccount ? data.mediaPlatforms.find((platform) => platform.id === selectedMediaAccount.platformId) ?? null : null}
        onClose={onClose}
        onCreated={() => onCreated()}
      />
      <ContentDialog
        open={dialog === 'content'}
        token={token}
        workspaceId={workspaceId}
        bases={data.knowledgeBases}
        onClose={onClose}
        onCreated={() => onCreated('contents')}
      />
      <GenerateDialog
        open={dialog === 'generate'}
        token={token}
        workspaceId={workspaceId}
        data={data}
        bases={data.knowledgeBases}
        onClose={onClose}
        onStartGenerationThinking={onStartGenerationThinking}
        onGeneratedTrace={onGeneratedTrace}
        onThinkingFailed={onThinkingFailed}
        onGenerationAccepted={onGenerationAccepted}
        onGenerationCanceled={onGenerationCanceled}
        onGenerationCompleted={onGenerationCompleted}
      />
      <ScheduleDialog
        open={dialog === 'schedule'}
        token={token}
        workspaceId={workspaceId}
        contents={data.contents}
        accounts={data.mediaAccounts}
        platforms={data.mediaPlatforms}
        onClose={onClose}
        onCreated={() => onCreated('schedules')}
      />
      <PublishPrepareDialog
        open={dialog === 'publishPrepare'}
        token={token}
        workspaceId={workspaceId}
        data={data}
        selectedContentId={selectedContentId}
        onClose={onClose}
        onCreated={(_, options) => onCreated('jobs', options)}
      />
    </>
  );
}

function KnowledgeAssetDialog({
  bases,
  user,
  ...props
}: DialogBaseProps & {
  bases: KnowledgeBase[];
  user: User;
}) {
  const [mode, setMode] = useState<'upload' | 'text'>('upload');
  const [knowledgeBaseIds, setKnowledgeBaseIds] = useState<string[]>([]);
  const [title, setTitle] = useState('');
  const [text, setText] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const [aiEnhancementEnabled, setAIEnhancementEnabled] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const isVIP = user.subscriptionTier === 'vip' && user.subscriptionStatus === 'active';
  const selectedFileIsOCRTarget = mode === 'upload' && file ? isOCRTargetFile(file) : false;

  useEffect(() => {
    if (props.open) {
      setMode('upload');
      setKnowledgeBaseIds([]);
      setTitle('');
      setText('');
      setFile(null);
      setAIEnhancementEnabled(false);
      setError(null);
    }
  }, [bases, props.open]);

  const submit = async () => {
    if (mode === 'upload' && !file) {
      setError('请选择要上传的文件');
      return;
    }
    if (mode === 'text' && (!title.trim() || !text.trim())) {
      setError('请填写标题和文本内容');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      if (mode === 'upload') {
        await uploadKnowledgeAsset(props.token, props.workspaceId, {
          file: file as File,
          title: title.trim() || undefined,
          knowledgeBaseIds,
          aiEnhancementEnabled: isVIP && aiEnhancementEnabled,
          mimeType: file?.type,
          assetType: 'upload',
        });
      } else {
        await createKnowledgeAssetFromText(props.token, props.workspaceId, {
          title: title.trim(),
          text: text.trim(),
          knowledgeBaseIds,
          aiEnhancementEnabled: isVIP && aiEnhancementEnabled,
          mimeType: 'text/markdown',
          originalFilename: knowledgeAssetFilename(title),
          assetType: 'text',
        });
      }
      props.onCreated();
    } catch (err) {
      setError(err instanceof Error ? err.message : '知识资产创建失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <FormDialog title="新增知识资产" open={props.open} error={error} submitting={submitting} onClose={props.onClose} onSubmit={submit}>
      <Alert severity="info">
        支持上传 Word、文本、PDF、图片，也可以直接粘贴文本创建资产。图片和 PDF 会使用 AI 视觉 OCR 解析。
      </Alert>
      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
        <Button variant={mode === 'upload' ? 'contained' : 'outlined'} onClick={() => setMode('upload')} disabled={submitting}>
          文件上传
        </Button>
        <Button variant={mode === 'text' ? 'contained' : 'outlined'} onClick={() => setMode('text')} disabled={submitting}>
          文本创建
        </Button>
      </Stack>
      <FormControl fullWidth disabled={bases.length === 0 || submitting}>
        <InputLabel shrink>知识库包（可选）</InputLabel>
        <Select
          multiple
          displayEmpty
          label="知识库包（可选）"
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
      <TextField
        label={mode === 'upload' ? '标题（可选）' : '标题'}
        value={title}
        onChange={(event) => setTitle(event.target.value)}
        fullWidth
        required={mode === 'text'}
      />
      {mode === 'upload' ? (
        <Stack spacing={1}>
          <Button component="label" variant="outlined" startIcon={<UploadFileOutlinedIcon />} disabled={submitting}>
            选择文件
            <input
              hidden
              type="file"
              accept=".doc,.docx,.txt,.md,.markdown,.pdf,image/*,text/plain,text/markdown,application/pdf,application/msword,application/vnd.openxmlformats-officedocument.wordprocessingml.document"
              onChange={(event) => {
                setFile(event.target.files?.[0] ?? null);
              }}
            />
          </Button>
          <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
            {file ? `${file.name} / ${Math.ceil(file.size / 1024)} KB` : '未选择文件'}
          </Typography>
          {selectedFileIsOCRTarget && (
            <Alert severity={isVIP ? 'info' : 'warning'}>
              图片和 PDF 解析需要付费订阅；当前账号{isVIP ? '可使用 AI 视觉 OCR。' : '不是付费订阅，上传后知识资产解析会失败。'}
            </Alert>
          )}
        </Stack>
      ) : (
        <TextField
          label="文本内容"
          value={text}
          onChange={(event) => setText(event.target.value)}
          fullWidth
          multiline
          minRows={6}
          required
        />
      )}
      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.25} alignItems={{ xs: 'stretch', sm: 'center' }}>
        <Tooltip title={isVIP ? '使用 AI 生成标题、摘要、标签和结构化 Markdown，不替代原始资产。' : 'AI 增强仅 VIP 订阅可用。'}>
          <span>
            <VIPFeatureButton
              type="button"
              selected={aiEnhancementEnabled && isVIP}
              disabled={!isVIP || submitting}
              onClick={() => setAIEnhancementEnabled((value) => !value)}
            >
              AI增强
            </VIPFeatureButton>
          </span>
        </Tooltip>
      </Stack>
      {!isVIP && (
        <Alert severity="warning">
          当前订阅不可使用 AI 增强，请升级 VIP 后启用。
        </Alert>
      )}
    </FormDialog>
  );
}

function isOCRTargetFile(file: File) {
  const name = file.name.toLowerCase();
  const mimeType = file.type.toLowerCase();
  return mimeType.startsWith('image/') || mimeType === 'application/pdf' || /\.(png|jpe?g|webp|gif|bmp|tiff?|heic|pdf)$/.test(name);
}

function KnowledgeBaseDialog(props: DialogBaseProps) {
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
    if (!name.trim()) {
      setError('请填写知识库名称');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      await createKnowledgeBase(props.token, props.workspaceId, { name: name.trim(), description: description.trim() });
      setName('');
      setDescription('');
      props.onCreated();
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <FormDialog title="新建知识库" open={props.open} error={error} submitting={submitting} onClose={props.onClose} onSubmit={submit}>
      <TextField label="名称" value={name} onChange={(event) => setName(event.target.value)} fullWidth required />
      <TextField label="描述" value={description} onChange={(event) => setDescription(event.target.value)} fullWidth multiline minRows={3} />
    </FormDialog>
  );
}

function MediaAccountDialog({
  platforms,
  ...props
}: DialogBaseProps & {
  platforms: MediaPlatform[];
}) {
  const enabledPlatforms = useMemo(() => platforms.filter((platform) => platform.enabled), [platforms]);
  const channelRailRef = useRef<HTMLDivElement | null>(null);
  const [platformId, setPlatformId] = useState('');
  const [connectMethodId, setConnectMethodId] = useState('');
  const [name, setName] = useState('');
  const [externalId, setExternalId] = useState('');
  const [phoneNumber, setPhoneNumber] = useState('');
  const [connectedAccount, setConnectedAccount] = useState<MediaAccount | null>(null);
  const [sessionId, setSessionId] = useState('');
  const [qrScreenshotData, setQRScreenshotData] = useState('');
  const [qrLoginUrl, setQRLoginUrl] = useState('');
  const [authState, setAuthState] = useState<MediaAccountAuthState | null>(null);
  const [captchaCode, setCaptchaCode] = useState('');
  const [smsCode, setSMSCode] = useState('');
  const [sessionReused, setSessionReused] = useState(false);
  const [sessionRenewed, setSessionRenewed] = useState(false);
  const [completed, setCompleted] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const selectedPlatform = enabledPlatforms.find((platform) => platform.id === platformId);
  const connectMethods = selectedPlatform?.capabilities?.connectMethods ?? [];
  const selectedMethod = connectMethods.find((method) => method.id === connectMethodId) ?? connectMethods[0];
  const requiresPhone = selectedMethod?.requiredFields.includes('phoneNumber') ?? false;
  const selectedPlatformName = selectedPlatform?.name ?? '媒体平台';
  const methodUnlocks = selectedMethod?.unlocks ?? [];

  useEffect(() => {
    if (props.open) {
      const defaultPlatform =
        enabledPlatforms.find((platform) => platform.capabilities?.connectMethods?.some((method) => method.recommended)) ?? enabledPlatforms[0];
      setPlatformId(defaultPlatform?.id ?? '');
      setConnectMethodId(defaultConnectMethodId(defaultPlatform));
      setName('');
      setExternalId('');
      setPhoneNumber('');
      resetChannelConnectionSession();
      setError(null);
    }
  }, [enabledPlatforms, props.open]);

  const updatePlatform = (value: string) => {
    const nextPlatform = enabledPlatforms.find((platform) => platform.id === value);
    setPlatformId(value);
    setConnectMethodId(defaultConnectMethodId(nextPlatform));
    setPhoneNumber('');
    resetChannelConnectionSession();
  };

  const updateConnectMethod = (value: string) => {
    setConnectMethodId(value);
    setPhoneNumber('');
    resetChannelConnectionSession();
  };

  function resetChannelConnectionSession() {
    setConnectedAccount(null);
    setSessionId('');
    setQRScreenshotData('');
    setQRLoginUrl('');
    setAuthState(null);
    setCaptchaCode('');
    setSMSCode('');
    setSessionReused(false);
    setSessionRenewed(false);
    setCompleted(false);
  }

  const submit = async () => {
    if (!platformId || !selectedMethod || !name.trim()) {
      setError('请选择渠道、连接方式并填写账号名称');
      return;
    }
    if (requiresPhone && !phoneNumber.trim()) {
      setError('请填写手机号');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      resetChannelConnectionSession();
      const account = await createMediaAccount(props.token, props.workspaceId, {
        platformId,
        name: name.trim(),
        externalId: externalId.trim(),
        connectMethodId: selectedMethod.id,
        phoneNumber: phoneNumber.trim(),
      });
      setConnectedAccount(account);
      if (selectedMethod.mode === 'browser') {
        await startChannelConnection(account, selectedMethod);
      } else {
        setCompleted(true);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建失败');
    } finally {
      setSubmitting(false);
    }
  };

  const startChannelConnection = async (account: MediaAccount, method: MediaPlatformConnectMethod) => {
    if (method.type === 'qr_login') {
      await startChannelQRConnection(account);
      return;
    }
    if (method.type === 'phone_sms') {
      await startChannelPhoneConnection(account);
      return;
    }
    setCompleted(true);
  };

  const startChannelQRConnection = async (account = connectedAccount) => {
    if (!account) {
      setError('请先创建渠道账号');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const response = await startMediaAccountBrowserLogin(props.token, props.workspaceId, account.id, {});
      applyQRConnectionResponse(response);
    } catch (err) {
      setError(err instanceof Error ? err.message : '启动扫码连接失败');
    } finally {
      setSubmitting(false);
    }
  };

  const startChannelPhoneConnection = async (account = connectedAccount) => {
    if (!account) {
      setError('请先创建渠道账号');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const response = await startMediaAccountAuth(props.token, props.workspaceId, account.id);
      applyInteractiveConnectionResponse(response);
    } catch (err) {
      setError(err instanceof Error ? err.message : '启动手机号连接失败');
    } finally {
      setSubmitting(false);
    }
  };

  const refreshChannelPhoneConnection = async () => {
    if (!connectedAccount) {
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const response = await fetchMediaAccountAuthStatus(props.token, props.workspaceId, connectedAccount.id);
      setConnectedAccount(response.account);
      setAuthState(response.state);
      if (response.account.status === 'connected' || response.state.status === 'connected') {
        setCompleted(true);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '读取连接状态失败');
    } finally {
      setSubmitting(false);
    }
  };

  const sendChannelPhoneAction = async (action: string) => {
    if (!connectedAccount || !sessionId) {
      setError('请先启动连接会话');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const response = await sendMediaAccountAuthAction(props.token, props.workspaceId, connectedAccount.id, {
        sessionId,
        action,
        phoneNumber: phoneNumber.trim(),
        captchaCode: captchaCode.trim(),
        smsCode: smsCode.trim(),
      });
      setConnectedAccount(response.account);
      setAuthState(response.state);
      if (response.account.status === 'connected' || response.state.status === 'connected') {
        setCompleted(true);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '提交连接信息失败');
    } finally {
      setSubmitting(false);
    }
  };

  const completeChannelQRConnection = async () => {
    if (!connectedAccount || !sessionId) {
      setError('请先启动扫码连接');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const account = await completeMediaAccountBrowserLogin(props.token, props.workspaceId, connectedAccount.id, { sessionId });
      setConnectedAccount(account);
      setCompleted(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : '确认扫码连接失败');
    } finally {
      setSubmitting(false);
    }
  };

  const finishChannelConnect = () => {
    props.onCreated();
  };

  const closeChannelConnect = () => {
    if (connectedAccount) {
      props.onCreated();
      return;
    }
    props.onClose();
  };

  const applyQRConnectionResponse = (response: StartMediaAccountBrowserLoginResponse) => {
    setConnectedAccount(response.account);
    setSessionId(response.sessionId);
    setQRScreenshotData(response.qrScreenshotData);
    setQRLoginUrl(response.qrLoginUrl);
    setSessionReused(Boolean(response.reused));
    setSessionRenewed(Boolean(response.renewed));
  };

  const applyInteractiveConnectionResponse = (response: StartMediaAccountAuthResponse) => {
    setConnectedAccount(response.account);
    setSessionId(response.sessionId);
    setAuthState(response.state);
    setSessionReused(Boolean(response.reused));
    setSessionRenewed(Boolean(response.renewed));
    setPhoneNumber(response.account.credentialMeta?.phoneNumber ?? phoneNumber);
  };

  const connectionStarted = Boolean(connectedAccount);
  const actionDisabled = submitting || enabledPlatforms.length === 0 || !selectedMethod || (connectionStarted && !completed);

  return (
    <Dialog open={props.open} onClose={submitting ? undefined : closeChannelConnect} fullWidth maxWidth="lg">
      <DialogTitle>连接渠道账号</DialogTitle>
      <DialogContent dividers>
        <Stack spacing={2.5}>
          {error && <Alert severity="error">{error}</Alert>}
          {enabledPlatforms.length === 0 ? (
            <Alert severity="warning">当前系统没有启用可连接渠道，请先在平台管理中配置 channel。</Alert>
          ) : (
            <>
              <Stack spacing={1}>
                <Stack direction="row" alignItems="center" justifyContent="space-between" spacing={1}>
                  <Typography fontWeight={800}>选择 Channel</Typography>
                  <Stack direction="row" spacing={0.75}>
                    <Tooltip title="向左浏览渠道">
                      <span>
                        <IconButton size="small" onClick={() => scrollChannelRail(channelRailRef.current, -1)} disabled={enabledPlatforms.length <= 4}>
                          <ChevronLeftIcon fontSize="small" />
                        </IconButton>
                      </span>
                    </Tooltip>
                    <Tooltip title="向右浏览渠道">
                      <span>
                        <IconButton size="small" onClick={() => scrollChannelRail(channelRailRef.current, 1)} disabled={enabledPlatforms.length <= 4}>
                          <ChevronRightIcon fontSize="small" />
                        </IconButton>
                      </span>
                    </Tooltip>
                  </Stack>
                </Stack>
                <Box
                  ref={channelRailRef}
                  sx={{
                    display: 'flex',
                    gap: 1,
                    overflowX: 'auto',
                    scrollBehavior: 'smooth',
                    pb: 0.5,
                    scrollbarWidth: 'none',
                    '&::-webkit-scrollbar': { display: 'none' },
                  }}
                >
                  {enabledPlatforms.map((platform) => (
                    <ChannelIconItem
                      key={platform.id}
                      platform={platform}
                      selected={platform.id === platformId}
                      onClick={() => updatePlatform(platform.id)}
                    />
                  ))}
                </Box>
              </Stack>

              <Grid container spacing={2}>
                <Grid size={{ xs: 12, md: 7 }}>
                  <Stack spacing={2}>
                    <Paper variant="outlined" sx={{ p: 2, borderRadius: 1 }}>
                      <Stack spacing={1.5}>
                        <Box>
                          <Typography fontWeight={800}>{selectedPlatformName}</Typography>
                          <Typography variant="body2" color="text.secondary">
                            根据系统配置选择该渠道支持的连接方式。
                          </Typography>
                        </Box>
                        <Grid container spacing={1.25}>
                          {connectMethods.map((method) => (
                            <Grid key={method.id} size={{ xs: 12, sm: 6 }}>
                              <ButtonBase
                                disabled={connectionStarted}
                                onClick={() => updateConnectMethod(method.id)}
                                sx={{
                                  width: '100%',
                                  textAlign: 'left',
                                  border: '1px solid',
                                  borderColor: method.id === selectedMethod?.id ? 'primary.main' : 'divider',
                                  bgcolor: method.id === selectedMethod?.id ? 'primary.50' : 'background.paper',
                                  borderRadius: 1,
                                  p: 1.5,
                                  alignItems: 'stretch',
                                  justifyContent: 'flex-start',
                                }}
                              >
                                <Stack spacing={1} sx={{ width: '100%', minWidth: 0 }}>
                                  <Stack direction="row" alignItems="center" justifyContent="space-between" spacing={1}>
                                    <Typography fontWeight={800}>{method.label}</Typography>
                                    {method.recommended && <Chip size="small" label="推荐" color="primary" />}
                                  </Stack>
                                  <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
                                    {method.description || connectMethodDescription(method)}
                                  </Typography>
                                  <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                                    <Chip size="small" label={connectMethodModeLabel(method.mode)} variant="outlined" />
                                    <Chip size="small" label={connectMethodTypeLabel(method.type)} variant="outlined" />
                                  </Stack>
                                </Stack>
                              </ButtonBase>
                            </Grid>
                          ))}
                          {connectMethods.length === 0 && (
                            <Grid size={{ xs: 12 }}>
                              <Alert severity="warning">该渠道没有配置连接方式。</Alert>
                            </Grid>
                          )}
                        </Grid>
                      </Stack>
                    </Paper>

                    <Paper variant="outlined" sx={{ p: 2, borderRadius: 1 }}>
                      <Stack spacing={1.5}>
                        <Typography fontWeight={800}>账号识别信息</Typography>
                        <TextField label="账号名称" value={name} onChange={(event) => setName(event.target.value)} fullWidth required disabled={connectionStarted} />
                        <Typography variant="body2" color="text.secondary">
                          建议填写“品牌官方号”“华东门店小红书”这类内部可识别名称。
                        </Typography>
                        <TextField label="外部账号标识" value={externalId} onChange={(event) => setExternalId(event.target.value)} fullWidth disabled={connectionStarted} />
                        {requiresPhone && (
                          <TextField
                            label="登录手机号"
                            value={phoneNumber}
                            onChange={(event) => setPhoneNumber(event.target.value)}
                            fullWidth
                            required
                            placeholder="+86 13800000000"
                            disabled={connectionStarted && selectedMethod?.type !== 'phone_sms'}
                          />
                        )}
                      </Stack>
                    </Paper>
                  </Stack>
                </Grid>

                <Grid size={{ xs: 12, md: 5 }}>
                  <Paper variant="outlined" sx={{ p: 2, borderRadius: 1, height: '100%', bgcolor: '#F7F8FA' }}>
                    <ChannelConnectionPanel
                      account={connectedAccount}
                      authState={authState}
                      completed={completed}
                      method={selectedMethod}
                      methodUnlocks={methodUnlocks}
                      platformName={selectedPlatformName}
                      qrLoginUrl={qrLoginUrl}
                      qrScreenshotData={qrScreenshotData}
                      sessionId={sessionId}
                      sessionReused={sessionReused}
                      sessionRenewed={sessionRenewed}
                      submitting={submitting}
                      phoneNumber={phoneNumber}
                      captchaCode={captchaCode}
                      smsCode={smsCode}
                      onPhoneNumberChange={setPhoneNumber}
                      onCaptchaCodeChange={setCaptchaCode}
                      onSMSCodeChange={setSMSCode}
                      onCompleteQR={completeChannelQRConnection}
                      onRefreshQR={() => startChannelQRConnection()}
                      onSubmitPhone={() => sendChannelPhoneAction('submit_phone')}
                      onRefreshCaptcha={() => sendChannelPhoneAction('refresh_captcha')}
                      onSubmitCaptcha={() => sendChannelPhoneAction('submit_captcha')}
                      onSubmitSMSCode={() => sendChannelPhoneAction('submit_sms_code')}
                      onRefreshStatus={refreshChannelPhoneConnection}
                      onFinish={finishChannelConnect}
                    />
                  </Paper>
                </Grid>
              </Grid>
            </>
          )}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={closeChannelConnect} disabled={submitting}>
          取消
        </Button>
        <Button variant="contained" onClick={completed ? finishChannelConnect : submit} disabled={actionDisabled}>
          {completed ? '完成' : selectedMethod?.mode === 'browser' ? '创建并开始连接' : '创建账号'}
        </Button>
      </DialogActions>
    </Dialog>
  );
}

function MediaAccountConnectDialog({
  account,
  platform,
  ...props
}: DialogBaseProps & {
  account: MediaAccount | null;
  platform: MediaPlatform | null;
}) {
  const [connectedAccount, setConnectedAccount] = useState<MediaAccount | null>(null);
  const [sessionId, setSessionId] = useState('');
  const [qrScreenshotData, setQRScreenshotData] = useState('');
  const [qrLoginUrl, setQRLoginUrl] = useState('');
  const [authState, setAuthState] = useState<MediaAccountAuthState | null>(null);
  const [phoneNumber, setPhoneNumber] = useState('');
  const [captchaCode, setCaptchaCode] = useState('');
  const [smsCode, setSMSCode] = useState('');
  const [sessionReused, setSessionReused] = useState(false);
  const [sessionRenewed, setSessionRenewed] = useState(false);
  const [completed, setCompleted] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const autoStartedRef = useRef('');

  const selectedMethod = mediaAccountConnectMethod(platform, account);
  const methodUnlocks = selectedMethod?.unlocks ?? [];
  const platformNameValue = platform?.name ?? '媒体平台';

  useEffect(() => {
    if (!props.open) {
      autoStartedRef.current = '';
      return;
    }
    setConnectedAccount(account);
    setSessionId('');
    setQRScreenshotData('');
    setQRLoginUrl('');
    setAuthState(null);
    setPhoneNumber(account?.credentialMeta?.phoneNumber ?? '');
    setCaptchaCode('');
    setSMSCode('');
    setSessionReused(false);
    setSessionRenewed(false);
    setCompleted(false);
    setError(null);
  }, [account, props.open]);

  useEffect(() => {
    if (!props.open || !account || !selectedMethod || selectedMethod.mode !== 'browser') {
      return;
    }
    const autoStartKey = `${account.id}:${selectedMethod.id}:${account.credentialMeta?.loginSessionId ?? ''}`;
    if (autoStartedRef.current === autoStartKey) {
      return;
    }
    autoStartedRef.current = autoStartKey;
    let cancelled = false;

    const start = async () => {
      setSubmitting(true);
      setError(null);
      try {
        if (selectedMethod.type === 'qr_login') {
          const response = await startMediaAccountBrowserLogin(props.token, props.workspaceId, account.id, {});
          if (!cancelled) {
            setConnectedAccount(response.account);
            setSessionId(response.sessionId);
            setQRScreenshotData(response.qrScreenshotData);
            setQRLoginUrl(response.qrLoginUrl);
            setSessionReused(Boolean(response.reused));
            setSessionRenewed(Boolean(response.renewed));
            if (response.account.status === 'connected') {
              setCompleted(true);
            }
          }
          return;
        }
        if (selectedMethod.type === 'phone_sms') {
          const response = await startMediaAccountAuth(props.token, props.workspaceId, account.id);
          if (!cancelled) {
            setConnectedAccount(response.account);
            setSessionId(response.sessionId);
            setAuthState(response.state);
            setSessionReused(Boolean(response.reused));
            setSessionRenewed(Boolean(response.renewed));
            setPhoneNumber((current) => response.account.credentialMeta?.phoneNumber ?? current);
            if (response.account.status === 'connected' || response.state.status === 'connected') {
              setCompleted(true);
            }
          }
          return;
        }
        if (!cancelled) {
          setCompleted(true);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : '恢复连接失败');
        }
      } finally {
        if (!cancelled) {
          setSubmitting(false);
        }
      }
    };

    void start();
    return () => {
      cancelled = true;
    };
  }, [account, props.open, props.token, props.workspaceId, selectedMethod]);

  const startExistingConnection = async (targetAccount = connectedAccount, method = selectedMethod) => {
    if (!targetAccount || !method) {
      setError('请选择媒体账号和连接方式');
      return;
    }
    if (method.type === 'qr_login') {
      await startExistingQRConnection(targetAccount);
      return;
    }
    if (method.type === 'phone_sms') {
      await startExistingPhoneConnection(targetAccount);
      return;
    }
    setCompleted(true);
  };

  const startExistingQRConnection = async (targetAccount = connectedAccount) => {
    if (!targetAccount) {
      setError('请选择媒体账号');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const response = await startMediaAccountBrowserLogin(props.token, props.workspaceId, targetAccount.id, {});
      applyQRConnectionResponse(response);
    } catch (err) {
      setError(err instanceof Error ? err.message : '恢复扫码连接失败');
    } finally {
      setSubmitting(false);
    }
  };

  const startExistingPhoneConnection = async (targetAccount = connectedAccount) => {
    if (!targetAccount) {
      setError('请选择媒体账号');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const response = await startMediaAccountAuth(props.token, props.workspaceId, targetAccount.id);
      applyInteractiveConnectionResponse(response);
    } catch (err) {
      setError(err instanceof Error ? err.message : '恢复手机号连接失败');
    } finally {
      setSubmitting(false);
    }
  };

  const refreshExistingPhoneConnection = async () => {
    if (!connectedAccount) {
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const response = await fetchMediaAccountAuthStatus(props.token, props.workspaceId, connectedAccount.id);
      setConnectedAccount(response.account);
      setAuthState(response.state);
      if (response.account.status === 'connected' || response.state.status === 'connected') {
        setCompleted(true);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '读取连接状态失败');
    } finally {
      setSubmitting(false);
    }
  };

  const sendExistingPhoneAction = async (action: string) => {
    if (!connectedAccount || !sessionId) {
      setError('请先启动连接会话');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const response = await sendMediaAccountAuthAction(props.token, props.workspaceId, connectedAccount.id, {
        sessionId,
        action,
        phoneNumber: phoneNumber.trim(),
        captchaCode: captchaCode.trim(),
        smsCode: smsCode.trim(),
      });
      setConnectedAccount(response.account);
      setAuthState(response.state);
      if (response.account.status === 'connected' || response.state.status === 'connected') {
        setCompleted(true);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '提交连接信息失败');
    } finally {
      setSubmitting(false);
    }
  };

  const completeExistingQRConnection = async () => {
    if (!connectedAccount || !sessionId) {
      setError('请先启动扫码连接');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const nextAccount = await completeMediaAccountBrowserLogin(props.token, props.workspaceId, connectedAccount.id, { sessionId });
      setConnectedAccount(nextAccount);
      setCompleted(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : '确认扫码连接失败');
    } finally {
      setSubmitting(false);
    }
  };

  const finishConnection = () => {
    props.onCreated();
  };

  const closeConnection = () => {
    if (connectedAccount && (sessionId || completed)) {
      props.onCreated();
      return;
    }
    props.onClose();
  };

  const applyQRConnectionResponse = (response: StartMediaAccountBrowserLoginResponse) => {
    setConnectedAccount(response.account);
    setSessionId(response.sessionId);
    setQRScreenshotData(response.qrScreenshotData);
    setQRLoginUrl(response.qrLoginUrl);
    setSessionReused(Boolean(response.reused));
    setSessionRenewed(Boolean(response.renewed));
    if (response.account.status === 'connected') {
      setCompleted(true);
    }
  };

  const applyInteractiveConnectionResponse = (response: StartMediaAccountAuthResponse) => {
    setConnectedAccount(response.account);
    setSessionId(response.sessionId);
    setAuthState(response.state);
    setSessionReused(Boolean(response.reused));
    setSessionRenewed(Boolean(response.renewed));
    setPhoneNumber(response.account.credentialMeta?.phoneNumber ?? phoneNumber);
    if (response.account.status === 'connected' || response.state.status === 'connected') {
      setCompleted(true);
    }
  };

  const actionDisabled = submitting || !account || !selectedMethod || (Boolean(sessionId) && !completed);

  return (
    <Dialog open={props.open} onClose={submitting ? undefined : closeConnection} fullWidth maxWidth="lg">
      <DialogTitle>恢复渠道账号连接</DialogTitle>
      <DialogContent dividers>
        <Stack spacing={2.5}>
          {error && <Alert severity="error">{error}</Alert>}
          {!account && <Alert severity="warning">请选择需要恢复连接的媒体账号。</Alert>}
          {account && !selectedMethod && <Alert severity="warning">当前账号没有可用的浏览器连接方式，请检查渠道能力配置。</Alert>}

          <Grid container spacing={2}>
            <Grid size={{ xs: 12, md: 7 }}>
              <Stack spacing={2}>
                <Paper variant="outlined" sx={{ p: 2, borderRadius: 1 }}>
                  <Stack spacing={1.5}>
                    <Box>
                      <Typography fontWeight={800}>{account?.name ?? '未选择账号'}</Typography>
                      <Typography variant="body2" color="text.secondary">
                        已创建的渠道账号会继续使用原浏览器 profile 和登录状态文件。
                      </Typography>
                    </Box>
                    <Stack spacing={1}>
                      <InfoRow label="渠道" value={platformNameValue} />
                      <InfoRow label="连接方式" value={connectMethodLabel(platform, account?.connectMethodId, account?.loginMethod)} />
                      <InfoRow label="账号状态" value={account ? mediaAccountStatusLabel(account.status) : '-'} />
                      <InfoRow label="账号 ID" value={account?.id ?? '-'} />
                    </Stack>
                  </Stack>
                </Paper>

                <Paper variant="outlined" sx={{ p: 2, borderRadius: 1 }}>
                  <Stack spacing={1.5}>
                    <Typography fontWeight={800}>恢复策略</Typography>
                    <Typography variant="body2" color="text.secondary">
                      打开后优先恢复数据库中仍为 active 的登录会话；如果原会话不可用，后端会启动新的浏览器登录会话。
                    </Typography>
                    {selectedMethod && (
                      <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                        <Chip size="small" label={connectMethodModeLabel(selectedMethod.mode)} color={selectedMethod.mode === 'browser' ? 'primary' : 'default'} />
                        <Chip size="small" label={connectMethodTypeLabel(selectedMethod.type)} variant="outlined" />
                        {selectedMethod.recommended && <Chip size="small" label="推荐" color="primary" />}
                      </Stack>
                    )}
                    {selectedMethod?.notes && <Alert severity="info">{selectedMethod.notes}</Alert>}
                  </Stack>
                </Paper>
              </Stack>
            </Grid>

            <Grid size={{ xs: 12, md: 5 }}>
              <Paper variant="outlined" sx={{ p: 2, borderRadius: 1, height: '100%', bgcolor: '#F7F8FA' }}>
                <ChannelConnectionPanel
                  account={connectedAccount}
                  authState={authState}
                  completed={completed}
                  method={selectedMethod}
                  methodUnlocks={methodUnlocks}
                  platformName={platformNameValue}
                  qrLoginUrl={qrLoginUrl}
                  qrScreenshotData={qrScreenshotData}
                  sessionId={sessionId}
                  sessionReused={sessionReused}
                  sessionRenewed={sessionRenewed}
                  submitting={submitting}
                  phoneNumber={phoneNumber}
                  captchaCode={captchaCode}
                  smsCode={smsCode}
                  onPhoneNumberChange={setPhoneNumber}
                  onCaptchaCodeChange={setCaptchaCode}
                  onSMSCodeChange={setSMSCode}
                  onCompleteQR={completeExistingQRConnection}
                  onRefreshQR={() => startExistingQRConnection()}
                  onSubmitPhone={() => sendExistingPhoneAction('submit_phone')}
                  onRefreshCaptcha={() => sendExistingPhoneAction('refresh_captcha')}
                  onSubmitCaptcha={() => sendExistingPhoneAction('submit_captcha')}
                  onSubmitSMSCode={() => sendExistingPhoneAction('submit_sms_code')}
                  onRefreshStatus={refreshExistingPhoneConnection}
                  onFinish={finishConnection}
                />
              </Paper>
            </Grid>
          </Grid>
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={closeConnection} disabled={submitting}>
          取消
        </Button>
        <Button variant="contained" onClick={completed ? finishConnection : () => startExistingConnection()} disabled={actionDisabled}>
          {completed ? '完成' : sessionId ? '连接进行中' : '恢复连接'}
        </Button>
      </DialogActions>
    </Dialog>
  );
}

function mediaAccountConnectMethod(platform: MediaPlatform | null, account: MediaAccount | null) {
  const methods = platform?.capabilities?.connectMethods ?? [];
  if (!account) {
    return methods[0];
  }
  return (
    methods.find((method) => method.id === account.connectMethodId) ??
    methods.find((method) => method.type === 'qr_login' && account.loginMethod === 'qr') ??
    methods.find((method) => method.type === 'phone_sms' && account.loginMethod === 'phone') ??
    methods[0]
  );
}

function defaultConnectMethodId(platform?: MediaPlatform) {
  const methods = platform?.capabilities?.connectMethods ?? [];
  return methods.find((method) => method.recommended)?.id ?? methods[0]?.id ?? '';
}

function ChannelConnectionPanel({
  account,
  authState,
  completed,
  method,
  methodUnlocks,
  platformName,
  qrLoginUrl,
  qrScreenshotData,
  sessionId,
  sessionReused,
  sessionRenewed,
  submitting,
  phoneNumber,
  captchaCode,
  smsCode,
  onPhoneNumberChange,
  onCaptchaCodeChange,
  onSMSCodeChange,
  onCompleteQR,
  onRefreshQR,
  onSubmitPhone,
  onRefreshCaptcha,
  onSubmitCaptcha,
  onSubmitSMSCode,
  onRefreshStatus,
  onFinish,
}: {
  account: MediaAccount | null;
  authState: MediaAccountAuthState | null;
  completed: boolean;
  method?: MediaPlatformConnectMethod;
  methodUnlocks: string[];
  platformName: string;
  qrLoginUrl: string;
  qrScreenshotData: string;
  sessionId: string;
  sessionReused: boolean;
  sessionRenewed: boolean;
  submitting: boolean;
  phoneNumber: string;
  captchaCode: string;
  smsCode: string;
  onPhoneNumberChange: (value: string) => void;
  onCaptchaCodeChange: (value: string) => void;
  onSMSCodeChange: (value: string) => void;
  onCompleteQR: () => void;
  onRefreshQR: () => void;
  onSubmitPhone: () => void;
  onRefreshCaptcha: () => void;
  onSubmitCaptcha: () => void;
  onSubmitSMSCode: () => void;
  onRefreshStatus: () => void;
  onFinish: () => void;
}) {
  if (!method) {
    return <Alert severity="warning">请选择渠道和连接方式。</Alert>;
  }

  return (
    <Stack spacing={2}>
      <Box>
        <Typography fontWeight={800}>连接会话</Typography>
        <Typography variant="body2" color="text.secondary">
          {platformName} / {method.label}
        </Typography>
      </Box>

      <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
        <Chip label={connectMethodModeLabel(method.mode)} color={method.mode === 'browser' ? 'primary' : 'default'} />
        <Chip label={connectMethodTypeLabel(method.type)} variant="outlined" />
        {sessionReused && <Chip label="已恢复会话" color="info" />}
        {sessionRenewed && <Chip label="会话已续期" color="info" variant="outlined" />}
      </Stack>

      <ChannelConnectionSteps method={method} account={account} authState={authState} completed={completed} submitting={submitting} qrReady={Boolean(qrScreenshotData)} />

      {!account && (
        <>
          <Stack spacing={1}>
            <InfoRow label="连接后状态" value={method.mode === 'browser' ? '待用户确认' : '账号资产已创建'} />
            <InfoRow label="发布方式" value={methodUnlocks.includes('content_publish') ? '可进入自动发布链路' : '生成发布包后手动发布'} />
            <InfoRow label="必填信息" value={method.requiredFields.length > 0 ? method.requiredFields.map(connectFieldLabel).join('、') : '无'} />
          </Stack>
          {method.notes && <Alert severity="info">{method.notes}</Alert>}
        </>
      )}

      {account && (
        <Paper variant="outlined" sx={{ p: 1.5, borderRadius: 1, bgcolor: 'background.paper' }}>
          <Stack spacing={1}>
            <InfoRow label="账号名称" value={account.name} />
            <InfoRow label="连接状态" value={completed ? '已连接' : sessionId ? '连接会话进行中' : '账号资产已创建'} />
            <InfoRow label="账号 ID" value={account.id} />
          </Stack>
        </Paper>
      )}

      {method.type === 'qr_login' && account && !completed && (
        <ChannelQRSessionControls
          platformName={platformName}
          qrLoginUrl={qrLoginUrl}
          qrScreenshotData={qrScreenshotData}
          sessionId={sessionId}
          submitting={submitting}
          onCompleteQR={onCompleteQR}
          onRefreshQR={onRefreshQR}
        />
      )}

      {method.type === 'phone_sms' && account && !completed && (
        <ChannelPhoneSessionControls
          authState={authState}
          platformName={platformName}
          phoneNumber={phoneNumber}
          captchaCode={captchaCode}
          smsCode={smsCode}
          submitting={submitting}
          onPhoneNumberChange={onPhoneNumberChange}
          onCaptchaCodeChange={onCaptchaCodeChange}
          onSMSCodeChange={onSMSCodeChange}
          onSubmitPhone={onSubmitPhone}
          onRefreshCaptcha={onRefreshCaptcha}
          onSubmitCaptcha={onSubmitCaptcha}
          onSubmitSMSCode={onSubmitSMSCode}
          onRefreshStatus={onRefreshStatus}
        />
      )}

      {completed && (
        <Alert
          severity="success"
          action={
            <Button size="small" color="inherit" onClick={onFinish}>
              完成
            </Button>
          }
        >
          渠道账号已保存，后续可以用于发布计划和媒体矩阵。
        </Alert>
      )}
    </Stack>
  );
}

function ChannelConnectionSteps({
  method,
  account,
  authState,
  completed,
  submitting,
  qrReady,
}: {
  method: MediaPlatformConnectMethod;
  account: MediaAccount | null;
  authState: MediaAccountAuthState | null;
  completed: boolean;
  submitting: boolean;
  qrReady: boolean;
}) {
  const steps = channelConnectionSteps(method, account, authState, completed, submitting, qrReady);
  const progressValue = channelConnectionProgress(steps);
  return (
    <Stack spacing={1.15}>
      <LinearProgress
        variant="determinate"
        value={progressValue}
        sx={{
          height: 6,
          borderRadius: 999,
          bgcolor: 'action.hover',
          '& .MuiLinearProgress-bar': { borderRadius: 999 },
        }}
      />
      {steps.map((step) => (
        <Stack key={step.label} direction="row" alignItems="center" spacing={1}>
          <ChannelStepStatusIcon status={step.status} />
          <Typography variant="body2" color={step.status === 'wait' ? 'text.secondary' : 'text.primary'}>
            {step.label}
          </Typography>
        </Stack>
      ))}
    </Stack>
  );
}

function channelConnectionSteps(
  method: MediaPlatformConnectMethod,
  account: MediaAccount | null,
  authState: MediaAccountAuthState | null,
  completed: boolean,
  submitting: boolean,
  qrReady: boolean,
) {
  const browserMethod = method.mode === 'browser';
  const sessionReady = Boolean(qrReady || authState || completed);
  const failed = authState?.status === 'action_failed' || authState?.status === 'expired';
  return [
    { label: '保存账号名称和渠道资产', status: account ? 'done' : submitting ? 'active' : 'wait' },
    { label: browserMethod ? '启动连接会话' : '确认手动发布账号', status: !browserMethod && account ? 'done' : sessionReady ? 'done' : account || submitting ? 'active' : 'wait' },
    { label: connectUserActionStepLabel(method, authState), status: completed ? 'done' : failed ? 'error' : sessionReady ? 'active' : 'wait' },
    { label: '保存连接状态', status: completed ? 'done' : 'wait' },
  ] as Array<{ label: string; status: ChannelConnectionStepStatus }>;
}

function connectUserActionStepLabel(method: MediaPlatformConnectMethod, authState: MediaAccountAuthState | null) {
  if (method.type === 'qr_login') {
    return '等待扫码和手机确认';
  }
  if (method.type === 'phone_sms') {
    if (authState?.status === 'captcha_required') {
      return '填写图形验证码';
    }
    if (authState?.status === 'sms_code_required') {
      return '填写短信验证码';
    }
    return '填写手机号并完成验证';
  }
  return '确认连接方式';
}

type ChannelConnectionStepStatus = 'done' | 'active' | 'wait' | 'error';

function channelConnectionProgress(steps: Array<{ status: ChannelConnectionStepStatus }>) {
  if (steps.length === 0) {
    return 0;
  }
  const completedUnits = steps.reduce((sum, step) => {
    if (step.status === 'done') {
      return sum + 1;
    }
    if (step.status === 'active') {
      return sum + 0.55;
    }
    return sum;
  }, 0);
  return Math.min(100, Math.round((completedUnits / steps.length) * 100));
}

function ChannelStepStatusIcon({ status }: { status: ChannelConnectionStepStatus }) {
  const commonSx = {
    width: 24,
    height: 24,
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    flexShrink: 0,
  } as const;

  if (status === 'done') {
    return (
      <Box sx={commonSx} aria-label="完成">
        <CheckCircleIcon color="success" fontSize="small" />
      </Box>
    );
  }
  if (status === 'active') {
    return (
      <Box sx={commonSx} aria-label="进行中">
        <CircularProgress size={18} thickness={5} />
      </Box>
    );
  }
  if (status === 'error') {
    return (
      <Box sx={commonSx} aria-label="错误">
        <ErrorIcon color="error" fontSize="small" />
      </Box>
    );
  }
  return <WaitingDotsIcon />;
}

function WaitingDotsIcon() {
  return (
    <Box
      aria-label="等待中"
      sx={{
        width: 24,
        height: 24,
        display: 'inline-flex',
        alignItems: 'center',
        justifyContent: 'center',
        gap: 0.25,
        flexShrink: 0,
        '@keyframes channelWaitDot': {
          '0%, 80%, 100%': { opacity: 0.32, transform: 'translateY(0)' },
          '40%': { opacity: 1, transform: 'translateY(-2px)' },
        },
      }}
    >
      {[0, 1, 2].map((index) => (
        <FiberManualRecordIcon
          key={index}
          sx={{
            fontSize: 6,
            color: 'text.disabled',
            animation: 'channelWaitDot 1.15s ease-in-out infinite',
            animationDelay: `${index * 0.16}s`,
          }}
        />
      ))}
    </Box>
  );
}

function ChannelQRSessionControls({
  platformName,
  qrLoginUrl,
  qrScreenshotData,
  sessionId,
  submitting,
  onCompleteQR,
  onRefreshQR,
}: {
  platformName: string;
  qrLoginUrl: string;
  qrScreenshotData: string;
  sessionId: string;
  submitting: boolean;
  onCompleteQR: () => void;
  onRefreshQR: () => void;
}) {
  return (
    <Paper variant="outlined" sx={{ p: 1.5, borderRadius: 1, bgcolor: 'background.paper' }}>
      <Stack spacing={1.4} alignItems="stretch">
        {qrScreenshotData ? (
          <Box component="img" src={qrScreenshotData} alt={`${platformName}连接二维码`} sx={{ width: 220, height: 220, alignSelf: 'center' }} />
        ) : (
          <Alert severity="info">正在准备扫码二维码，请稍候。</Alert>
        )}
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
          <Button variant="outlined" onClick={onRefreshQR} disabled={submitting}>
            重新获取二维码
          </Button>
          <Button variant="contained" onClick={onCompleteQR} disabled={submitting || !sessionId}>
            我已扫码并确认
          </Button>
        </Stack>
        {qrLoginUrl && (
          <Link href={qrLoginUrl} target="_blank" rel="noreferrer" variant="body2">
            在新窗口打开登录页
          </Link>
        )}
      </Stack>
    </Paper>
  );
}

function ChannelPhoneSessionControls({
  authState,
  platformName,
  phoneNumber,
  captchaCode,
  smsCode,
  submitting,
  onPhoneNumberChange,
  onCaptchaCodeChange,
  onSMSCodeChange,
  onSubmitPhone,
  onRefreshCaptcha,
  onSubmitCaptcha,
  onSubmitSMSCode,
  onRefreshStatus,
}: {
  authState: MediaAccountAuthState | null;
  platformName: string;
  phoneNumber: string;
  captchaCode: string;
  smsCode: string;
  submitting: boolean;
  onPhoneNumberChange: (value: string) => void;
  onCaptchaCodeChange: (value: string) => void;
  onSMSCodeChange: (value: string) => void;
  onSubmitPhone: () => void;
  onRefreshCaptcha: () => void;
  onSubmitCaptcha: () => void;
  onSubmitSMSCode: () => void;
  onRefreshStatus: () => void;
}) {
  if (!authState) {
    return <Alert severity="info">正在准备手机号连接会话，请稍候。</Alert>;
  }

  return (
    <Paper variant="outlined" sx={{ p: 1.5, borderRadius: 1, bgcolor: 'background.paper' }}>
      <Stack spacing={1.4}>
        <InfoRow label="当前步骤" value={interactiveConnectStatusLabel(authState.status)} />
        <Typography variant="body2" color="text.secondary">
          {channelAuthMessage(authState, platformName)}
        </Typography>
        {authState.status === 'phone_required' && (
          <Stack spacing={1}>
            <TextField label="手机号" value={phoneNumber} onChange={(event) => onPhoneNumberChange(event.target.value)} fullWidth />
            <Button variant="contained" onClick={onSubmitPhone} disabled={submitting || !phoneNumber.trim()}>
              下一步
            </Button>
          </Stack>
        )}
        {authState.status === 'captcha_required' && (
          <Stack spacing={1}>
            {authState.captchaScreenshotData ? (
              <Box
                component="img"
                src={authState.captchaScreenshotData}
                alt={`${platformName}图形验证码`}
                sx={{ width: 176, height: 70, objectFit: 'contain', border: '1px solid', borderColor: 'divider', borderRadius: 1 }}
              />
            ) : (
              <Alert severity="warning">暂时没有拿到验证码图片，请刷新验证码或继续检测。</Alert>
            )}
            <TextField label="图形验证码" value={captchaCode} onChange={(event) => onCaptchaCodeChange(event.target.value)} fullWidth />
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
              <Button variant="outlined" onClick={onRefreshCaptcha} disabled={submitting}>
                刷新验证码
              </Button>
              <Button variant="contained" onClick={onSubmitCaptcha} disabled={submitting || !captchaCode.trim()}>
                发送短信验证码
              </Button>
            </Stack>
          </Stack>
        )}
        {authState.status === 'sms_code_required' && (
          <Stack spacing={1}>
            <TextField label="短信验证码" value={smsCode} onChange={(event) => onSMSCodeChange(event.target.value)} fullWidth />
            <Button variant="contained" onClick={onSubmitSMSCode} disabled={submitting || !smsCode.trim()}>
              完成连接
            </Button>
          </Stack>
        )}
        {authState.status === 'manual_intervention_required' && (
          <Alert severity="warning">平台需要你完成额外验证。请在已打开的登录窗口完成验证后，再点击继续检测。</Alert>
        )}
        {authState.status === 'profile_in_use' && (
          <Alert severity="warning">这个账号已有登录窗口正在进行。请回到原窗口继续，或稍后重新开始。</Alert>
        )}
        <Button variant="text" onClick={onRefreshStatus} disabled={submitting}>
          继续检测
        </Button>
      </Stack>
    </Paper>
  );
}

function interactiveConnectStatusLabel(value: string) {
  const labels: Record<string, string> = {
    starting: '准备连接',
    phone_required: '填写手机号',
    captcha_required: '填写图形验证码',
    sms_code_required: '填写短信验证码',
    manual_intervention_required: '需要额外验证',
    profile_in_use: '已有连接窗口',
    action_failed: '操作未成功',
    debug_screenshot_ready: '连接页面已准备',
    connected: '已连接',
    expired: '已超时',
  };
  return labels[value] ?? value;
}

function channelAuthMessage(authState: MediaAccountAuthState, platformName: string) {
  const messages: Record<string, string> = {
    starting: `正在连接${platformName}，请稍候。`,
    phone_required: `请输入用于连接${platformName}的手机号。`,
    captcha_required: '请根据图片填写图形验证码，然后发送短信验证码。',
    sms_code_required: '短信验证码已发送，请填写手机收到的验证码。',
    manual_intervention_required: '平台需要额外验证。请在已打开的登录窗口完成验证，然后继续检测。',
    profile_in_use: '这个账号已有连接窗口正在进行，请回到原窗口继续，或稍后重新开始。',
    action_failed: '本次操作没有成功，请检查输入后重试。',
    debug_screenshot_ready: '连接页面已准备好，请继续按提示操作。',
    connected: `${platformName}账号已成功连接。`,
    expired: '本次连接等待时间已结束，请重新开始。',
  };
  return messages[authState.status] ?? authState.message ?? '请按提示继续完成连接。';
}

function scrollChannelRail(node: HTMLDivElement | null, direction: -1 | 1) {
  if (!node) {
    return;
  }
  node.scrollBy({ left: direction * Math.max(160, Math.round(node.clientWidth * 0.7)), behavior: 'smooth' });
}

function ChannelIconItem({
  platform,
  selected,
  onClick,
}: {
  platform: MediaPlatform;
  selected: boolean;
  onClick: () => void;
}) {
  const icon = channelIconForPlatform(platform.type);
  return (
    <Tooltip title={platform.name}>
      <ButtonBase
        onClick={onClick}
        sx={{
          flex: '0 0 auto',
          width: 74,
          height: 66,
          borderRadius: 1,
          border: '1px solid',
          borderColor: selected ? 'primary.main' : 'divider',
          bgcolor: selected ? 'primary.50' : 'background.paper',
          boxShadow: selected ? '0 6px 14px rgba(37, 99, 235, 0.14)' : 'none',
        }}
      >
        <Stack alignItems="center" spacing={0.75} sx={{ minWidth: 0 }}>
          {icon ? (
            <Box component="img" src={icon} alt={platform.name} sx={{ width: 28, height: 28, objectFit: 'contain' }} />
          ) : (
            <Box
              sx={{
                width: 28,
                height: 28,
                borderRadius: '50%',
                bgcolor: 'text.primary',
                color: 'background.paper',
                display: 'grid',
                placeItems: 'center',
                fontWeight: 800,
                fontSize: 13,
              }}
            >
              {platform.name.slice(0, 1)}
            </Box>
          )}
          <Typography variant="caption" sx={{ maxWidth: 62, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
            {platform.name}
          </Typography>
        </Stack>
      </ButtonBase>
    </Tooltip>
  );
}

function channelIconForPlatform(platformType: string) {
  const icons: Record<string, string> = {
    xiaohongshu: xiaohongshuIcon,
    netease: neteaseIcon,
    toutiao: toutiaoIcon,
    sohu: sohuIcon,
  };
  return icons[platformType] ?? '';
}

function connectMethodModeLabel(value: string) {
  if (value === 'browser') {
    return '浏览器连接';
  }
  if (value === 'api') {
    return '接口连接';
  }
  if (value === 'manual') {
    return '手动连接';
  }
  return value || '未配置';
}

function connectMethodTypeLabel(value: string) {
  const labels: Record<string, string> = {
    qr_login: '扫码',
    phone_sms: '手机号验证码',
    oauth: 'OAuth',
    api_token: 'API Token',
    manual_only: '手动',
  };
  return labels[value] ?? value;
}

function connectFieldLabel(value: string) {
  const labels: Record<string, string> = {
    apiToken: 'API Token',
    phoneNumber: '手机号',
  };
  return labels[value] ?? value;
}

function connectMethodDescription(method: MediaPlatformConnectMethod) {
  if (method.mode === 'browser') {
    return '通过托管浏览器完成平台登录，并保存可复用的发布会话。';
  }
  if (method.mode === 'manual') {
    return '只创建渠道账号资产，后续使用发布包手动提交。';
  }
  return '使用平台配置的连接能力接入账号。';
}

function ContentDialog({
  bases,
  ...props
}: DialogBaseProps & {
  bases: KnowledgeBase[];
}) {
  const [title, setTitle] = useState('');
  const [summary, setSummary] = useState('');
  const [body, setBody] = useState('');
  const [keywords, setKeywords] = useState('');
  const [knowledgeBaseId, setKnowledgeBaseId] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (props.open) {
      setKnowledgeBaseId(bases[0]?.id ?? '');
      setError(null);
    }
  }, [bases, props.open]);

  const submit = async () => {
    if (!title.trim()) {
      setError('请填写标题');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      await createContent(props.token, props.workspaceId, {
        title: title.trim(),
        summary: summary.trim(),
        body: body.trim(),
        author: 'Current User',
        knowledgeBaseId,
        keywords: splitKeywords(keywords),
      });
      setTitle('');
      setSummary('');
      setBody('');
      setKeywords('');
      props.onCreated();
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <FormDialog title="新建内容" open={props.open} error={error} submitting={submitting} onClose={props.onClose} onSubmit={submit}>
      <SelectField label="关联知识库" value={knowledgeBaseId} onChange={setKnowledgeBaseId} items={bases.map((base) => ({ value: base.id, label: base.name }))} />
      <TextField label="标题" value={title} onChange={(event) => setTitle(event.target.value)} fullWidth required />
      <TextField label="摘要" value={summary} onChange={(event) => setSummary(event.target.value)} fullWidth />
      <TextField label="关键词" value={keywords} onChange={(event) => setKeywords(event.target.value)} fullWidth />
      <TextField label="正文" value={body} onChange={(event) => setBody(event.target.value)} fullWidth multiline minRows={5} />
    </FormDialog>
  );
}

function GenerateDialog({
  data,
  bases,
  onStartGenerationThinking,
  onGeneratedTrace,
  onThinkingFailed,
  onGenerationAccepted,
  onGenerationCanceled,
  onGenerationCompleted,
  ...props
}: Omit<DialogBaseProps, 'onCreated'> & {
  data: WorkspaceData;
  bases: KnowledgeBase[];
  onStartGenerationThinking: () => void;
  onGeneratedTrace: (trace: GenerationTrace, status: string) => void;
  onThinkingFailed: (message: string) => void;
  onGenerationAccepted: (runId: string) => void;
  onGenerationCanceled: (trace: GenerationTrace) => void;
  onGenerationCompleted: (content: Content) => void;
}) {
  const [keywords, setKeywords] = useState('内容营销, 增长');
  const [platformId, setPlatformId] = useState('');
  const [formatId, setFormatId] = useState('');
  const [mediaAccountId, setMediaAccountId] = useState('');
  const [knowledgeScopeMode, setKnowledgeScopeMode] = useState<KnowledgeScopeMode>('auto');
  const [knowledgeBaseIds, setKnowledgeBaseIds] = useState<string[]>([]);
  const [usePerformanceInsights, setUsePerformanceInsights] = useState(false);
  const [installedSkillPackages, setInstalledSkillPackages] = useState<InstalledSkillPackage[]>([]);
  const [skillPackageVersionId, setSkillPackageVersionId] = useState('');
  const [loadingSkillPackages, setLoadingSkillPackages] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const channelRailRef = useRef<HTMLDivElement | null>(null);
  const generationIdempotencyRef = useRef<{ fingerprint: string; key: string } | null>(null);
  const keywordItems = useMemo(() => splitGenerationKeywords(keywords), [keywords]);
  const enabledPlatforms = useMemo(() => enabledComposerPlatforms(data), [data]);
  const selectedPlatform = data.mediaPlatforms.find((platform) => platform.id === platformId);
  const formatOptions = useMemo(() => platformContentFormatOptions(selectedPlatform), [selectedPlatform]);
  const selectedFormat = formatOptions.find((item) => item.id === formatId) ?? formatOptions[0];
  const platformAccounts = data.mediaAccounts.filter((account) => account.platformId === platformId);
  const connectedPlatformAccounts = platformAccounts.filter((account) => account.status === 'connected');
  const selectedAccount = platformAccounts.find((account) => account.id === mediaAccountId);

  useEffect(() => {
    if (props.open) {
      const nextPlatformID = defaultComposerPlatformId(data);
      const nextFormats = platformContentFormatOptions(data.mediaPlatforms.find((platform) => platform.id === nextPlatformID));
      setPlatformId(nextPlatformID);
      setFormatId(nextFormats[0]?.id ?? '');
      setMediaAccountId(defaultComposerAccountId(data, nextPlatformID));
      setKnowledgeScopeMode('auto');
      setKnowledgeBaseIds([]);
      setUsePerformanceInsights(false);
      setError(null);
    }
  }, [data, props.open]);

  useEffect(() => {
    if (!props.open || !selectedPlatform) {
      return;
    }
    const nextFormats = platformContentFormatOptions(selectedPlatform);
    if (!nextFormats.some((item) => item.id === formatId)) {
      setFormatId(nextFormats[0]?.id ?? '');
    }
    if (mediaAccountId && !data.mediaAccounts.some((account) => account.id === mediaAccountId && account.platformId === selectedPlatform.id)) {
      setMediaAccountId(defaultComposerAccountId(data, selectedPlatform.id));
    }
  }, [data, formatId, mediaAccountId, props.open, selectedPlatform]);

  useEffect(() => {
    if (!props.open) {
      return;
    }
    let mounted = true;
    setLoadingSkillPackages(true);
    fetchInstalledSkillPackages(props.token, props.workspaceId)
      .then((items) => {
        if (!mounted) {
          return;
        }
        setInstalledSkillPackages(items);
        setSkillPackageVersionId((current) =>
          current && items.some((item) => item.entitlement.versionId === current) ? current : '',
        );
      })
      .catch(() => {
        if (!mounted) {
          return;
        }
        setInstalledSkillPackages([]);
        setSkillPackageVersionId('');
      })
      .finally(() => {
        if (mounted) {
          setLoadingSkillPackages(false);
        }
      });
    return () => {
      mounted = false;
    };
  }, [props.open, props.token, props.workspaceId]);

  const submit = async () => {
    const values = keywordItems;
    if (values.length === 0) {
      setError('请至少填写一个关键词');
      return;
    }
    setSubmitting(true);
    setError(null);
    onStartGenerationThinking();
    try {
      const keywordPrompt = isMarkdownPrompt(keywords) ? keywords.trim() : undefined;
      const payload = {
        keywords: values,
        keywordPrompt,
        contentType: selectedFormat?.publishFormatId ?? 'article',
        platformId,
        mediaAccountId: mediaAccountId || undefined,
        knowledgeScope: {
          mode: knowledgeScopeMode,
          knowledgeBaseIds: knowledgeScopeMode === 'selected' ? knowledgeBaseIds : undefined,
        },
        knowledgeBaseIds: knowledgeScopeMode === 'selected' ? knowledgeBaseIds : undefined,
        publishFormatId: selectedFormat?.publishFormatId ?? 'article',
        skillPackageVersionId: skillPackageVersionId || undefined,
        usePerformanceInsights,
      };
      const payloadFingerprint = JSON.stringify(payload);
      const idempotencyKey =
        generationIdempotencyRef.current?.fingerprint === payloadFingerprint
          ? generationIdempotencyRef.current.key
          : newGenerationIdempotencyKey();
      generationIdempotencyRef.current = { fingerprint: payloadFingerprint, key: idempotencyKey };
      const run = await createContentGenerationRun(props.token, props.workspaceId, payload, idempotencyKey);
      onGenerationAccepted(run.runId);
      let currentTrace = normalizeGenerationTrace(run.trace);
      onGeneratedTrace(currentTrace, run.status);

      let completed = false;
      let generatedContent: Content | undefined;
      let streamFailure: string | null = null;
      let generationCanceled = false;
      let streamError: unknown;
      try {
        await streamContentGenerationRunEvents(props.token, props.workspaceId, run.runId, {
          onEvent: (event) => {
            currentTrace = traceFromGenerationRunEvent(currentTrace, event);
            const eventStatus = event.type === 'done' ? 'succeeded' : event.type === 'failed' ? 'failed' : event.type === 'canceled' ? 'canceled' : 'running';
            onGeneratedTrace(currentTrace, eventStatus);
            if (event.type === 'done') {
              completed = true;
              generatedContent = event.content;
            }
            if (event.type === 'failed') {
              completed = true;
              streamFailure = event.error || '生成失败';
              generationIdempotencyRef.current = null;
            }
            if (event.type === 'canceled') {
              completed = true;
              generationCanceled = true;
              generationIdempotencyRef.current = null;
            }
          },
        });
      } catch (err) {
        streamError = err;
      }
      if (generationCanceled) {
        onGenerationCanceled(currentTrace);
        return;
      }
      if (streamFailure) {
        throw new Error(streamFailure);
      }
      if (streamError || !completed || !generatedContent) {
        const latest = await fetchContentGenerationRun(props.token, props.workspaceId, run.runId);
        currentTrace = normalizeGenerationTrace(latest.trace);
        onGeneratedTrace(currentTrace, latest.status);
        if (latest.status === 'failed') {
          generationIdempotencyRef.current = null;
          throw new Error(latest.error || '生成失败');
        }
        if (latest.status === 'canceled') {
          generationIdempotencyRef.current = null;
          onGenerationCanceled(currentTrace);
          return;
        }
        if (latest.status !== 'succeeded') {
          const detail = streamError instanceof Error ? streamError.message : '连接中断';
          throw new Error(`生成仍在服务端执行，但事件流已中断：${detail}`);
        }
        generatedContent = latest.content;
      }
      if (!generatedContent) {
        throw new Error('草稿已生成但服务端未返回内容，请刷新内容列表后查看');
      }
      generationIdempotencyRef.current = null;
      onGenerationCompleted(generatedContent);
    } catch (err) {
      const message = err instanceof Error ? err.message : '生成失败';
      setError(message);
      onThinkingFailed(message);
    } finally {
      setSubmitting(false);
    }
  };

  const selectedSkillPackage = installedSkillPackages.find((item) => item.entitlement.versionId === skillPackageVersionId);
  const selectedSkillPackageLabel = selectedSkillPackage
    ? `${selectedSkillPackage.package?.name ?? selectedSkillPackage.entitlement.packageId}${
        selectedSkillPackage.version?.version ? ` / ${selectedSkillPackage.version.version}` : ''
      }`
    : '不使用技能包';
  const selectedKnowledgeLabel =
    knowledgeScopeMode === 'none'
      ? '不使用知识库'
      : knowledgeScopeMode === 'auto'
        ? '自动选择相关知识'
        : knowledgeBaseIds.length === 0
          ? '尚未选择知识库'
          : knowledgeBaseNames(bases, knowledgeBaseIds);

  return (
    <Dialog
      open={props.open}
      onClose={submitting ? undefined : props.onClose}
      fullWidth
      maxWidth="lg"
      PaperProps={{ sx: { borderRadius: 2, overflow: 'hidden' } }}
    >
      <DialogTitle sx={{ pb: 1 }}>
        <Stack spacing={0.5}>
          <Typography variant="h6" fontWeight={800}>
            关键词生成发布内容
          </Typography>
          <Typography variant="body2" color="text.secondary">
            先选择发布渠道和内容形态，再组织账号语境、知识上下文和创作素材。
          </Typography>
        </Stack>
      </DialogTitle>
      <DialogContent sx={{ bgcolor: '#F7F8FA' }}>
        <Stack spacing={2} sx={{ pt: 1 }}>
          {error && <Alert severity="error">{error}</Alert>}
          {enabledPlatforms.length === 0 && <Alert severity="warning">当前系统没有启用可创作的媒体平台。</Alert>}
          {selectedPlatform && connectedPlatformAccounts.length === 0 && (
            <Alert severity="warning">{selectedPlatform.name} 暂无已连接账号，本次可生成草稿，但账号语境和后续自动发布会受限。</Alert>
          )}
          <Stack spacing={1}>
            <Stack direction="row" alignItems="center" justifyContent="space-between" spacing={1}>
              <Typography fontWeight={800}>选择创作渠道</Typography>
              <Stack direction="row" spacing={0.75}>
                <Tooltip title="向左浏览渠道">
                  <span>
                    <IconButton size="small" onClick={() => scrollChannelRail(channelRailRef.current, -1)} disabled={enabledPlatforms.length <= 4}>
                      <ChevronLeftIcon fontSize="small" />
                    </IconButton>
                  </span>
                </Tooltip>
                <Tooltip title="向右浏览渠道">
                  <span>
                    <IconButton size="small" onClick={() => scrollChannelRail(channelRailRef.current, 1)} disabled={enabledPlatforms.length <= 4}>
                      <ChevronRightIcon fontSize="small" />
                    </IconButton>
                  </span>
                </Tooltip>
              </Stack>
            </Stack>
            <Box
              ref={channelRailRef}
              sx={{
                display: 'flex',
                gap: 1,
                overflowX: 'auto',
                scrollBehavior: 'smooth',
                pb: 0.5,
                scrollbarWidth: 'none',
                '&::-webkit-scrollbar': { display: 'none' },
              }}
            >
              {enabledPlatforms.map((platform) => (
                <ChannelIconItem
                  key={platform.id}
                  platform={platform}
                  selected={platform.id === platformId}
                  onClick={() => {
                    const nextFormats = platformContentFormatOptions(platform);
                    setPlatformId(platform.id);
                    setFormatId(nextFormats[0]?.id ?? '');
                    setMediaAccountId(defaultComposerAccountId(data, platform.id));
                  }}
                />
              ))}
            </Box>
          </Stack>
          <Grid container spacing={2} alignItems="stretch">
            <Grid size={{ xs: 12, md: 7 }}>
              <Stack spacing={2} sx={{ height: '100%' }}>
                <ComposerSection title="平台与形态" helper="内容类型由渠道能力决定，后续生成和发布包会按该形态适配。">
                  <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                    {formatOptions.map((format) => (
                      <Button
                        key={format.id}
                        variant={format.id === selectedFormat?.id ? 'contained' : 'outlined'}
                        onClick={() => setFormatId(format.id)}
                        sx={{ justifyContent: 'flex-start' }}
                      >
                        {format.label}
                      </Button>
                    ))}
                  </Stack>
                  {selectedFormat && (
                    <Alert severity={selectedFormat.publishingCapability === 'manual' ? 'warning' : 'info'}>
                      {selectedFormat.description}
                    </Alert>
                  )}
                  <Grid container spacing={1.5}>
                    <Grid size={{ xs: 12, sm: 6 }}>
                      <SelectField
                        label="账号语境"
                        value={mediaAccountId}
                        onChange={setMediaAccountId}
                        items={[
                          { value: '', label: connectedPlatformAccounts.length > 0 ? '不指定账号' : '暂无已连接账号' },
                          ...connectedPlatformAccounts.map((account) => ({
                            value: account.id,
                            label: `${account.name} / ${mediaAccountStatusLabel(account.status)}`,
                          })),
                        ]}
                      />
                    </Grid>
                    <Grid size={{ xs: 12, sm: 6 }}>
                      <SelectField
                        label="创作技能包"
                        value={skillPackageVersionId}
                        onChange={setSkillPackageVersionId}
                        items={[
                          { value: '', label: loadingSkillPackages ? '正在加载技能包' : '不使用技能包' },
                          ...installedSkillPackages.map((item) => ({
                            value: item.entitlement.versionId,
                            label: `${item.package?.name ?? item.entitlement.packageId}${item.version?.version ? ` / ${item.version.version}` : ''}`,
                          })),
                        ]}
                      />
                    </Grid>
                  </Grid>
                </ComposerSection>

                <ComposerSection title="知识上下文" helper="默认由系统在当前工作区自动选择相关知识；需要隔离品牌或产品时可限定范围。">
                  <SelectField
                    label="知识范围"
                    value={knowledgeScopeMode}
                    onChange={(value) => setKnowledgeScopeMode(value as KnowledgeScopeMode)}
                    items={[
                      { value: 'auto', label: '自动选择相关知识' },
                      { value: 'selected', label: '限定知识库范围' },
                      { value: 'none', label: '不使用知识库' },
                    ]}
                  />
                  {knowledgeScopeMode === 'selected' && (
                    <FormControl fullWidth>
                      <InputLabel>知识库包</InputLabel>
                      <Select
                        multiple
                        label="知识库包"
                        value={knowledgeBaseIds}
                        onChange={(event) => {
                          const value = event.target.value;
                          setKnowledgeBaseIds(typeof value === 'string' ? value.split(',') : value);
                        }}
                        renderValue={(selected) => (selected.length === 0 ? '尚未选择知识库' : knowledgeBaseNames(bases, selected))}
                      >
                        {bases.map((base) => (
                          <MenuItem key={base.id} value={base.id}>
                            <Checkbox checked={knowledgeBaseIds.includes(base.id)} />
                            <ListItemText primary={base.name} />
                          </MenuItem>
                        ))}
                      </Select>
                    </FormControl>
                  )}
                </ComposerSection>

                <ComposerSection
                  title="历史表现参考"
                  helper="需要你主动启用；仅参考符合新鲜度和最小样本门槛的历史观察，不作因果判断，也不会覆盖知识、品牌或渠道约束。"
                >
                  <FormControlLabel
                    control={
                      <Switch
                        checked={usePerformanceInsights}
                        onChange={(event) => setUsePerformanceInsights(event.target.checked)}
                        disabled={submitting}
                        slotProps={{ input: { 'aria-label': '使用历史表现参考' } }}
                      />
                    }
                    label={
                      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={{ xs: 0.25, sm: 1 }} alignItems={{ xs: 'flex-start', sm: 'center' }}>
                        <Typography variant="body2" fontWeight={700}>
                          启用历史表现参考
                        </Typography>
                        <Chip
                          label={usePerformanceInsights ? '已主动启用' : '默认关闭'}
                          size="small"
                          color={usePerformanceInsights ? 'success' : 'default'}
                          variant="outlined"
                        />
                      </Stack>
                    }
                    sx={{ m: 0, alignItems: { xs: 'flex-start', sm: 'center' } }}
                  />
                </ComposerSection>

                <ComposerSection title="关键词与素材" helper="可以输入逗号分隔关键词，也可以粘贴 Markdown 结构化提示。">
                  <TextField
                    label="关键词"
                    value={keywords}
                    onChange={(event) => setKeywords(event.target.value)}
                    fullWidth
                    required
                    multiline
                    minRows={10}
                  />
                  <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                    {keywordItems.length > 0 ? (
                      keywordItems.slice(0, 8).map((keyword) => <Chip key={keyword} label={keyword} size="small" />)
                    ) : (
                      <Chip label="尚未填写关键词" color="warning" size="small" variant="outlined" />
                    )}
                  </Stack>
                </ComposerSection>
              </Stack>
            </Grid>

            <Grid size={{ xs: 12, md: 5 }}>
              <ComposerPreviewShell title="创作上下文预览" subtitle="确认后会进入 AI 思考流程，并在完成后写入内容草稿。">
                <Paper variant="outlined" sx={{ p: 1.5, borderRadius: 1, bgcolor: 'background.paper', minWidth: 0 }}>
                  <Stack spacing={1.25}>
                    <ComposerMetaRow label="渠道" value={selectedPlatform?.name ?? '未选择'} />
                    <ComposerMetaRow label="内容形态" value={selectedFormat?.label ?? '未选择'} />
                    <ComposerMetaRow label="发布方式" value={selectedFormat?.publishingCapability === 'automatic' ? '支持自动发布' : '人工发布交接'} />
                    <ComposerMetaRow label="账号语境" value={selectedAccount?.name ?? '不指定账号'} />
                    <ComposerMetaRow label="知识库" value={selectedKnowledgeLabel} />
                    <ComposerMetaRow label="技能包" value={selectedSkillPackageLabel} />
                    <ComposerMetaRow label="历史表现" value={usePerformanceInsights ? '参考符合门槛的观察' : '本次不参考'} />
                    <ComposerMetaRow label="关键词" value={summarizeKeywords(keywordItems)} />
                  </Stack>
                </Paper>

                <ComposerSection title="流程节点产物" helper="主界面展示摘要，完整 trace 仍在右侧思考抽屉查看。">
                  <List dense disablePadding>
                    <ListItem disableGutters>
                      <ListItemText primary="意图分析" secondary={`${selectedPlatform?.name ?? '目标平台'} / ${selectedFormat?.label ?? '内容形态'} / ${summarizeKeywords(keywordItems)}`} />
                    </ListItem>
                    <ListItem disableGutters>
                      <ListItemText
                        primary="知识检索"
                        secondary={
                          knowledgeScopeMode === 'auto'
                            ? '自动从工作区知识中选择相关片段'
                            : knowledgeScopeMode === 'none'
                              ? '本次不使用知识库片段'
                              : `${knowledgeBaseIds.length} 个指定知识库包`
                        }
                      />
                    </ListItem>
                    <ListItem disableGutters>
                      <ListItemText primary="上下文卡片" secondary="生成后会在 AI 思考抽屉中展示意图、证据、约束和缺失信息。" />
                    </ListItem>
                    <ListItem disableGutters>
                      <ListItemText
                        primary="表现参考"
                        secondary={
                          usePerformanceInsights
                            ? '仅选择符合新鲜度和样本门槛的历史观察；最终决策与引用依据会记录在思考链路中'
                            : '本次生成不使用历史表现观察'
                        }
                      />
                    </ListItem>
                    <ListItem disableGutters>
                      <ListItemText
                        primary="关键词素材"
                        secondary={keywordItems.length > 0 ? `${keywordItems.length} 个关键词或提示片段` : '需要至少填写一个关键词'}
                      />
                    </ListItem>
                  </List>
                </ComposerSection>

                {submitting ? (
                  <Alert severity="info">正在生成内容，右侧 AI 思考抽屉会同步展示生成过程。</Alert>
                ) : (
                  <Alert severity="info">生成结果会保存为内容草稿，并记录渠道、账号、知识范围和技能包归因。</Alert>
                )}
              </ComposerPreviewShell>
            </Grid>
          </Grid>
        </Stack>
      </DialogContent>
      <DialogActions sx={{ px: 3, py: 2, bgcolor: 'background.paper' }}>
        <Button onClick={props.onClose} disabled={submitting}>
          取消
        </Button>
        <Button onClick={submit} disabled={submitting || !selectedPlatform || !selectedFormat || enabledPlatforms.length === 0} variant="contained">
          {submitting ? '生成中' : '生成草稿'}
        </Button>
      </DialogActions>
    </Dialog>
  );
}

function newGenerationIdempotencyKey() {
  if (typeof globalThis.crypto?.randomUUID === 'function') {
    return globalThis.crypto.randomUUID();
  }
  const values = new Uint32Array(4);
  if (globalThis.crypto?.getRandomValues) {
    globalThis.crypto.getRandomValues(values);
  } else {
    values.set([Date.now(), Math.random() * 0xffffffff, Math.random() * 0xffffffff, Math.random() * 0xffffffff]);
  }
  return `cgr-${Array.from(values, (value) => value.toString(16).padStart(8, '0')).join('')}`;
}

function ScheduleDialog({
  contents,
  accounts,
  platforms,
  ...props
}: DialogBaseProps & {
  contents: Content[];
  accounts: MediaAccount[];
  platforms: MediaPlatform[];
}) {
  const [name, setName] = useState('');
  const [contentId, setContentId] = useState('');
  const [mediaAccountId, setMediaAccountId] = useState('');
  const [frequency, setFrequency] = useState<PublishScheduleFrequency>('once');
  const [nextRunAt, setNextRunAt] = useState(defaultScheduleInputValue());
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (props.open) {
      setContentId(contents[0]?.id ?? '');
      setMediaAccountId(accounts[0]?.id ?? '');
      setNextRunAt(defaultScheduleInputValue());
      setError(null);
    }
  }, [accounts, contents, props.open]);

  const submit = async () => {
    if (!contentId || !mediaAccountId || !nextRunAt) {
      setError('请选择内容、媒体账号和计划时间');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      await createPublishSchedule(props.token, props.workspaceId, {
        name: name.trim(),
        contentId,
        mediaAccountId,
        frequency,
        nextRunAt: new Date(nextRunAt).toISOString(),
      });
      setName('');
      props.onCreated();
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <FormDialog title="新建发布计划" open={props.open} error={error} submitting={submitting} onClose={props.onClose} onSubmit={submit}>
      <TextField label="计划名称" value={name} onChange={(event) => setName(event.target.value)} fullWidth />
      <SelectField label="内容" value={contentId} onChange={setContentId} items={contents.map((content) => ({ value: content.id, label: content.title }))} />
      <SelectField
        label="媒体账号"
        value={mediaAccountId}
        onChange={setMediaAccountId}
        items={accounts.map((account) => ({ value: account.id, label: `${account.name} / ${platformName(platforms, account.platformId)}` }))}
      />
      <SelectField
        label="频率"
        value={frequency}
        onChange={(value) => setFrequency(value as PublishScheduleFrequency)}
        items={[
          { value: 'once', label: '一次性' },
          { value: 'daily', label: '每天' },
          { value: 'weekly', label: '每周' },
          { value: 'monthly', label: '每月' },
        ]}
      />
      <TextField
        label="下次执行"
        type="datetime-local"
        value={nextRunAt}
        onChange={(event) => setNextRunAt(event.target.value)}
        InputLabelProps={{ shrink: true }}
        fullWidth
      />
    </FormDialog>
  );
}

type PublishTimingMode = 'now' | 'scheduled';

const xiaohongshuTemplateIntentOptions: Array<{
  value: XiaohongshuTemplateIntent;
  label: string;
  description: string;
}> = [
  { value: 'auto', label: '平台推荐', description: '保留平台当前推荐模板' },
  { value: 'minimal', label: '极简专业', description: '克制留白，突出信息' },
  { value: 'literary', label: '清新文艺', description: '柔和轻盈，适合生活方式' },
  { value: 'structured', label: '知识结构', description: '层级清晰，适合教程干货' },
  { value: 'notebook', label: '手帐随笔', description: '自然亲近，适合经验分享' },
  { value: 'visual', label: '视觉创意', description: '对比鲜明，强化视觉表达' },
];

const xiaohongshuDeclarationOptions: Array<{ value: XiaohongshuContentDeclarationType; label: string }> = [
  { value: 'none', label: '不添加内容声明' },
  { value: 'fictional_entertainment', label: '虚构演绎，仅供娱乐' },
  { value: 'ai_generated', label: '笔记含 AI 合成内容' },
  { value: 'marketing', label: '内容包含营销广告' },
  { value: 'content_source', label: '内容来源声明' },
];

const xiaohongshuVisibilityOptions: Array<{ value: XiaohongshuVisibility; label: string }> = [
  { value: 'public', label: '公开可见' },
  { value: 'private', label: '仅自己可见' },
  { value: 'mutual', label: '仅互关好友可见' },
];

function textCharacterCount(value: string) {
  return Array.from(value).length;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value);
}

function stringValue(value: unknown, fallback = '') {
  return typeof value === 'string' ? value : fallback;
}

function booleanValue(value: unknown, fallback: boolean) {
  return typeof value === 'boolean' ? value : fallback;
}

function normalizeXiaohongshuTopics(value: string) {
  return Array.from(
    new Set(
      value
        .split(/[\s,，、]+/u)
        .map((item) => item.trim().replace(/^#+/u, ''))
        .filter(Boolean),
    ),
  ).slice(0, 5);
}

function buildXiaohongshuFinalCaption(caption: string, topics: string[]) {
  const topicLine = topics.map((topic) => `#${topic}`).join(' ');
  if (!topicLine) {
    return caption;
  }
  return caption ? `${caption}\n\n${topicLine}` : topicLine;
}

function defaultXiaohongshuCaption(post: PreparedPost) {
  const firstParagraph = post.body
    .split(/\n+/u)
    .map((item) => item.trim())
    .find(Boolean) ?? '';
  return textCharacterCount(firstParagraph) > 220 ? `${Array.from(firstParagraph).slice(0, 220).join('')}...` : firstParagraph;
}

function normalizeXiaohongshuPayload(post: PreparedPost): XiaohongshuPlatformPayload {
  const payload = isRecord(post.platformPayload) ? post.platformPayload : {};
  const cover = isRecord(payload.cover) ? payload.cover : {};
  const declaration = isRecord(payload.contentDeclaration) ? payload.contentDeclaration : {};
  const templateIntentValues = new Set<XiaohongshuTemplateIntent>(['auto', 'minimal', 'literary', 'structured', 'notebook', 'visual']);
  const declarationValues = new Set<XiaohongshuContentDeclarationType>([
    'none',
    'fictional_entertainment',
    'ai_generated',
    'marketing',
    'content_source',
  ]);
  const sourceValues = new Set<XiaohongshuContentSource>(['self_created', 'reposted']);
  const visibilityValues = new Set<XiaohongshuVisibility>(['public', 'private', 'mutual']);
  const rawTemplateIntent = stringValue(payload.templateIntent) as XiaohongshuTemplateIntent;
  const rawDeclarationType = stringValue(declaration.type) as XiaohongshuContentDeclarationType;
  const rawSource = stringValue(declaration.source) as XiaohongshuContentSource;
  const rawVisibility = stringValue(payload.visibility) as XiaohongshuVisibility;
  const rawTopics = Array.isArray(payload.topics)
    ? payload.topics.filter((item): item is string => typeof item === 'string')
    : Array.isArray(post.hashtags)
      ? post.hashtags
      : [];
  const noteTitle = stringValue(payload.noteTitle, Array.from(post.title).slice(0, 20).join(''));

  return {
    noteTitle: Array.from(noteTitle).slice(0, 20).join(''),
    caption: Array.from(stringValue(payload.caption, defaultXiaohongshuCaption(post))).slice(0, 1000).join(''),
    topics: normalizeXiaohongshuTopics(rawTopics.join(' ')),
    templateIntent: templateIntentValues.has(rawTemplateIntent) ? rawTemplateIntent : 'auto',
    cover: {
      showAuthor: booleanValue(cover.showAuthor, false),
      authorName: stringValue(cover.authorName),
      showReadingInfo: booleanValue(cover.showReadingInfo, false),
    },
    contentDeclaration: {
      type: declarationValues.has(rawDeclarationType) ? rawDeclarationType : 'none',
      ...(declarationValues.has(rawDeclarationType) && rawDeclarationType === 'content_source'
        ? { source: sourceValues.has(rawSource) ? rawSource : 'self_created' }
        : {}),
    },
    visibility: visibilityValues.has(rawVisibility) ? rawVisibility : 'public',
    allowRemix: booleanValue(payload.allowRemix, true),
    allowCopy: booleanValue(payload.allowCopy, true),
  };
}

function mediaAccountCanAutoPublish(account?: MediaAccount, platform?: MediaPlatform) {
  if (!account || !platform) {
    return false;
  }
  const connectMethod = platform.capabilities?.connectMethods?.find((method) => method.id === account.connectMethodId);
  if (connectMethod) {
    return connectMethod.mode !== 'manual' && (connectMethod.unlocks ?? []).includes('content_publish');
  }
  const publishCapability = platform.capabilities?.capabilities?.find((capability) => capability.name === 'content_publish');
  if (publishCapability) {
    return publishCapability.enabled && ['browser', 'api'].includes(publishCapability.mode) && account.loginMethod !== 'manual';
  }
  return ['xiaohongshu', 'netease', 'toutiao', 'sohu'].includes(platform.type) && account.loginMethod !== 'manual';
}

function buildEditedPreparedPost(
  source: PreparedPost,
  title: string,
  body: string,
  xiaohongshuPayload: XiaohongshuPlatformPayload | null,
): PreparedPost {
  const nextTitle = title.trim();
  const nextBody = body.trim();
  const copyBlocks = source.copyBlocks.map((block) => {
    if (block.label.includes('正文')) {
      return { ...block, value: nextBody };
    }
    if (block.label.includes('标题')) {
      return { ...block, value: nextTitle };
    }
    return block;
  });
  return {
    ...source,
    title: nextTitle,
    body: nextBody,
    characterCount: textCharacterCount(nextBody),
    ...(xiaohongshuPayload
      ? {
          hashtags: xiaohongshuPayload.topics,
          platformPayload: xiaohongshuPayload,
          publishFormatId: source.publishFormatId || 'xiaohongshu_long_article',
          publishMode: source.publishMode || 'long_article',
        }
      : {}),
    copyBlocks,
  };
}

function PublishPrepareDialog({
  data,
  selectedContentId,
  ...props
}: DialogBaseProps & {
  data: WorkspaceData;
  selectedContentId: string;
}) {
  const connectedAccounts = useMemo(
    () => data.mediaAccounts.filter((account) => account.status === 'connected'),
    [data.mediaAccounts],
  );
  const [contentId, setContentId] = useState('');
  const [mediaAccountId, setMediaAccountId] = useState('');
  const [prepared, setPrepared] = useState<PreparePublishResponse | null>(null);
  const [publishResult, setPublishResult] = useState<PreparePublishResponse['publishResult']>(undefined);
  const [publishTitle, setPublishTitle] = useState('');
  const [publishBody, setPublishBody] = useState('');
  const [xiaohongshuPayload, setXiaohongshuPayload] = useState<XiaohongshuPlatformPayload | null>(null);
  const [topicsInput, setTopicsInput] = useState('');
  const [publishTiming, setPublishTiming] = useState<PublishTimingMode>('now');
  const [scheduledAt, setScheduledAt] = useState(defaultScheduleInputValue());
  const [createdJobId, setCreatedJobId] = useState('');
  const [runTerminalStatus, setRunTerminalStatus] = useState<'none' | 'succeeded' | 'manual_required'>('none');
  const [externalUrl, setExternalUrl] = useState('');
  const [confirmationMessage, setConfirmationMessage] = useState('');
  const [copiedLabel, setCopiedLabel] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [running, setRunning] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [publishWorkflow, setPublishWorkflow] = useState<WorkflowState>(() => ({
    open: false,
    blocking: false,
    title: '',
    subtitle: '',
    steps: [],
    warnings: [],
  }));
  const publishStreamAbortRef = useRef<AbortController | null>(null);
  const wasOpenRef = useRef(false);

  useEffect(() => {
    const wasOpen = wasOpenRef.current;
    wasOpenRef.current = props.open;
    if (!props.open || wasOpen) {
      return;
    }
    publishStreamAbortRef.current?.abort();
    publishStreamAbortRef.current = null;
    const requestedContent = data.contents.find((content) => content.id === selectedContentId);
    setContentId(requestedContent?.id ?? data.contents[0]?.id ?? '');
    setMediaAccountId(connectedAccounts[0]?.id ?? '');
    setPrepared(null);
    setPublishResult(undefined);
    setPublishTitle('');
    setPublishBody('');
    setXiaohongshuPayload(null);
    setTopicsInput('');
    setPublishTiming('now');
    setScheduledAt(defaultScheduleInputValue());
    setCreatedJobId('');
    setRunTerminalStatus('none');
    setExternalUrl('');
    setConfirmationMessage('');
    setCopiedLabel('');
    setError(null);
    setPublishWorkflow({ open: false, blocking: false, title: '', subtitle: '', steps: [], warnings: [] });
  }, [connectedAccounts, data.contents, props.open, selectedContentId]);

  useEffect(
    () => () => {
      publishStreamAbortRef.current?.abort();
    },
    [],
  );

  const selectedContent = data.contents.find((content) => content.id === contentId);
  const selectedAccount = connectedAccounts.find((account) => account.id === mediaAccountId);
  const selectedPlatform = selectedAccount ? data.mediaPlatforms.find((platform) => platform.id === selectedAccount.platformId) : undefined;
  const selectedPlatformType = selectedPlatform?.type ?? prepared?.preparedPost.platformType ?? '';
  const selectedPublishFormatId = contentPublishFormatId(selectedContent, selectedPlatformType);
  const isXiaohongshu = selectedPlatformType === 'xiaohongshu' && (
    prepared?.preparedPost.publishFormatId ?? selectedPublishFormatId
  ) === 'xiaohongshu_long_article';
  const canAutoPublish = mediaAccountCanAutoPublish(selectedAccount, selectedPlatform) && (
    prepared
      ? prepared.preparedPost.mode === 'browser_automation'
      : supportsAutomaticPublishFormat(selectedPlatformType, selectedPublishFormatId)
  );
  const dialogTitle = canAutoPublish ? `发布${selectedPlatform?.name ?? prepared?.preparedPost.platformName ?? '媒体平台'}内容` : '准备媒体平台发布包';
  const committed = Boolean(createdJobId);

  const discardPreparedPreview = () => {
    setPrepared(null);
    setPublishResult(undefined);
    setPublishTitle('');
    setPublishBody('');
    setXiaohongshuPayload(null);
    setTopicsInput('');
    setPublishTiming('now');
    setScheduledAt(defaultScheduleInputValue());
    setCreatedJobId('');
    setRunTerminalStatus('none');
    setExternalUrl('');
    setConfirmationMessage('');
    setCopiedLabel('');
    setError(null);
  };

  const handleDialogClose = () => {
    if (submitting || (running && !committed)) {
      return;
    }
    if (!committed) {
      discardPreparedPreview();
    }
    props.onClose();
  };

  const editedXiaohongshuPayload = xiaohongshuPayload
    ? {
        ...xiaohongshuPayload,
        topics: normalizeXiaohongshuTopics(topicsInput),
        contentDeclaration:
          xiaohongshuPayload.contentDeclaration.type === 'content_source'
            ? {
                type: 'content_source' as const,
                source: xiaohongshuPayload.contentDeclaration.source ?? 'self_created',
              }
            : { type: xiaohongshuPayload.contentDeclaration.type },
      }
    : null;
  const previewPost = prepared
    ? buildEditedPreparedPost(prepared.preparedPost, publishTitle, publishBody, editedXiaohongshuPayload)
    : null;
  const publishValidation = previewPost
    ? [
        {
          label: isXiaohongshu ? '长文标题' : '平台标题',
          valid: textCharacterCount(previewPost.title) > 0 && textCharacterCount(previewPost.title) <= (isXiaohongshu ? 64 : 80),
          message: isXiaohongshu ? '必填，最多 64 字' : '必填，最多 80 字',
        },
        { label: '正文内容', valid: textCharacterCount(previewPost.body) > 0, message: '正文不能为空' },
        ...(editedXiaohongshuPayload
          ? [
              {
                label: '笔记标题',
                valid: textCharacterCount(editedXiaohongshuPayload.noteTitle) > 0 && textCharacterCount(editedXiaohongshuPayload.noteTitle) <= 20,
                message: '必填，最多 20 字',
              },
              {
                label: '笔记描述',
                valid:
                  textCharacterCount(
                    buildXiaohongshuFinalCaption(editedXiaohongshuPayload.caption, editedXiaohongshuPayload.topics),
                  ) <= 1000,
                message: '描述与话题合计最多 1000 字',
              },
              {
                label: '封面作者名',
                valid:
                  !editedXiaohongshuPayload.cover.showAuthor ||
                  (Boolean(editedXiaohongshuPayload.cover.authorName.trim()) && textCharacterCount(editedXiaohongshuPayload.cover.authorName) <= 20),
                message: '展示作者时需要填写作者名，最多 20 字',
              },
              {
                label: '封面阅读信息',
                valid:
                  !editedXiaohongshuPayload.cover.showReadingInfo ||
                  textCharacterCount(previewPost.body) >= 1500,
                message: '正文达到 1500 字后才能展示字数和阅读时长',
              },
              {
                label: '内容来源',
                valid:
                  editedXiaohongshuPayload.contentDeclaration.type !== 'content_source' ||
                  Boolean(editedXiaohongshuPayload.contentDeclaration.source),
                message: '选择来源声明后需要指定来源',
              },
            ]
          : []),
        ...(canAutoPublish && publishTiming === 'scheduled'
          ? [
              {
                label: '系统计划时间',
                valid: Boolean(scheduledAt) && new Date(scheduledAt).getTime() > Date.now(),
                message: '计划时间需要晚于当前时间',
              },
            ]
          : []),
      ]
    : [];
  const hasInvalidFields = publishValidation.some((item) => !item.valid);

  const handlePrepare = async () => {
    if (!contentId || !mediaAccountId) {
      setError('请选择内容和媒体账号');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const result = await preparePublish(props.token, props.workspaceId, {
        contentId,
        mediaAccountId,
        publishFormatId: selectedPublishFormatId,
      });
      const nextXiaohongshuPayload = result.preparedPost.platformType === 'xiaohongshu' && result.preparedPost.publishFormatId === 'xiaohongshu_long_article'
        ? normalizeXiaohongshuPayload(result.preparedPost)
        : null;
      setPrepared(result);
      setPublishResult(result.publishResult);
      setPublishTitle(result.preparedPost.title);
      setPublishBody(result.preparedPost.body);
      setXiaohongshuPayload(nextXiaohongshuPayload);
      setTopicsInput(nextXiaohongshuPayload?.topics.map((topic) => `#${topic}`).join(' ') ?? '');
      setExternalUrl('');
      setConfirmationMessage('');
    } catch (err) {
      setError(err instanceof Error ? err.message : '发布预览生成失败');
    } finally {
      setSubmitting(false);
    }
  };

  const ensurePublishJob = async (preparedPost: PreparedPost) => {
    if (createdJobId) {
      return { jobId: createdJobId, preparedPost };
    }
    const response = await createPublishJob(props.token, props.workspaceId, {
      contentId,
      mediaAccountId,
      preparedPost,
      ...(canAutoPublish && publishTiming === 'scheduled' ? { scheduledAt: new Date(scheduledAt).toISOString() } : {}),
    });
    setCreatedJobId(response.job.id);
    setPrepared((current) =>
      current
        ? {
            ...current,
            job: response.job,
            preparedPost: response.preparedPost,
          }
        : current,
    );
    props.onCreated(undefined, { keepOpen: true });
    return { jobId: response.job.id, preparedPost: response.preparedPost };
  };

  const handleRun = async () => {
    if (!previewPost || hasInvalidFields) {
      setError('请先修正发布检查中的问题');
      return;
    }
    setRunning(true);
    setError(null);
    setRunTerminalStatus('none');
    const platformDisplayName = previewPost.platformName || selectedPlatform?.name || '媒体平台';
    let abortController: AbortController | null = null;
    let jobWasCommitted = Boolean(createdJobId);
    try {
      const committedPost = await ensurePublishJob(previewPost);
      jobWasCommitted = true;
      if (publishTiming === 'scheduled') {
        const timeLabel = new Date(scheduledAt).toLocaleString('zh-CN', { hour12: false });
        setPublishResult({
          status: 'scheduled',
          message: `发布包快照已保存，将由 Geopress 在 ${timeLabel} 执行。`,
          externalId: '',
          externalUrl: '',
          rawResponse: {},
        });
        return;
      }

      publishStreamAbortRef.current?.abort();
      abortController = new AbortController();
      publishStreamAbortRef.current = abortController;
      setPublishWorkflow(createPublishWorkflowState(platformDisplayName));
      const runResponse = await createPublishJobRun(props.token, props.workspaceId, committedPost.jobId, {
        preparedPost: committedPost.preparedPost,
      });
      setPrepared((current) =>
        current
          ? {
              ...current,
              job: runResponse.job,
              preparedPost: runResponse.preparedPost,
              publishResult: runResponse.publishResult,
            }
          : current,
      );
      setPublishResult(runResponse.publishResult);
      if (runResponse.events) {
        setPublishWorkflow((current) => ({
          ...current,
          steps: runResponse.events?.reduce((steps, event) => applyPublishWorkflowEvent(steps, event), current.steps) ?? current.steps,
        }));
      }
      await streamPublishJobRunEvents(props.token, props.workspaceId, runResponse.run.id, {
        signal: abortController.signal,
        onEvent: (event) => {
          if (event.event) {
            setPublishWorkflow((current) => ({
              ...current,
              open: true,
              subtitle: `${platformDisplayName}自动发布执行中`,
              steps: applyPublishWorkflowEvent(current.steps, event.event!),
            }));
          }
          if (event.type === 'done' || event.type === 'failed') {
            if (event.type === 'done') {
              setRunTerminalStatus(event.run?.status === 'manual_required' ? 'manual_required' : 'succeeded');
            }
            setPublishWorkflow((current) => ({
              ...current,
              blocking: false,
              subtitle: event.type === 'failed' ? `${platformDisplayName}自动发布失败` : `${platformDisplayName}自动发布已结束`,
              steps: applyPublishRunTerminal(current.steps, event),
              warnings: event.error ? [event.error] : current.warnings,
            }));
            if (event.job || event.publishResult) {
              setPrepared((current) =>
                current
                  ? {
                      ...current,
                      job: event.job ?? current.job,
                      preparedPost: committedPost.preparedPost,
                      publishResult: event.publishResult ?? current.publishResult,
                    }
                  : current,
              );
              if (event.publishResult) {
                setPublishResult(event.publishResult);
              }
            }
            props.onCreated(undefined, { keepOpen: true });
          }
        },
      });
    } catch (err) {
      if (!abortController?.signal.aborted) {
        const message = err instanceof Error ? err.message : '浏览器自动发布失败';
        setError(jobWasCommitted ? `${message}。发布任务已保留，可重试执行。` : message);
        setPublishWorkflow((current) => ({
          ...current,
          open: current.open || jobWasCommitted,
          blocking: false,
          subtitle: `${platformDisplayName}自动发布失败`,
          steps: current.steps.length
            ? applyPublishRunTerminal(current.steps, { eventId: '', type: 'failed', error: message, createdAt: new Date().toISOString() })
            : current.steps,
          warnings: [message],
        }));
      }
    } finally {
      setRunning(false);
      if (abortController && publishStreamAbortRef.current === abortController) {
        publishStreamAbortRef.current = null;
      }
    }
  };

  const handleConfirmManualPublish = async () => {
    if (!previewPost) {
      return;
    }
    if (!externalUrl.trim()) {
      setError('请填写发布后的外部链接');
      return;
    }
    setRunning(true);
    setError(null);
    try {
      const committedPost = await ensurePublishJob(previewPost);
      const job = await confirmPublishJob(props.token, props.workspaceId, committedPost.jobId, {
        externalUrl: externalUrl.trim(),
        message: confirmationMessage.trim() || '已人工确认发布完成。',
      });
      setPrepared((current) => (current ? { ...current, job, preparedPost: committedPost.preparedPost } : current));
      setPublishResult({
        status: 'published',
        message: job.lastMessage || '已人工确认发布完成。',
        externalId: '',
        externalUrl: job.externalUrl,
        rawResponse: {},
      });
      props.onCreated(undefined, { keepOpen: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : '人工确认失败');
    } finally {
      setRunning(false);
    }
  };

  const handleCopy = async (block: { label: string; value: string }) => {
    try {
      await navigator.clipboard.writeText(block.value);
      setCopiedLabel(block.label);
    } catch {
      setCopiedLabel('');
      setError('复制失败，请手动选中文案复制');
    }
  };

  const busy = submitting || running;
  const publishCompleted =
    runTerminalStatus !== 'none' ||
    ['published', 'scheduled', 'submitted_pending_verification', 'manual_required'].includes(publishResult?.status ?? '');

  return (
    <>
      <Dialog
        open={props.open}
        onClose={submitting || (running && !committed) ? undefined : handleDialogClose}
        fullWidth
        maxWidth="xl"
        PaperProps={{ sx: { borderRadius: 2, overflow: 'hidden' } }}
      >
        <DialogTitle sx={{ pb: 1 }}>
          <Stack spacing={0.5}>
            <Typography variant="h6" fontWeight={800}>
              {dialogTitle}
            </Typography>
            <Typography variant="body2" color="text.secondary">
              发布包仅在本窗口临时编辑；确认后才保存任务快照，取消不会留下发布任务。
            </Typography>
          </Stack>
        </DialogTitle>
        <DialogContent sx={{ bgcolor: '#F7F8FA' }}>
          <Stack spacing={2} sx={{ pt: 1 }}>
            {error && <Alert severity="error">{error}</Alert>}
            {connectedAccounts.length === 0 && <Alert severity="warning">当前工作区还没有已连接的媒体账号。</Alert>}
            <Grid container spacing={2} alignItems="stretch">
              <Grid size={{ xs: 12, md: 7 }}>
                <Stack spacing={2}>
                  <ComposerSection title="发布目标" helper="选择内容和已连接账号，先生成无副作用预览，再在本窗口完成发布。">
                    <Grid container spacing={1.5}>
                      <Grid
                        size={{ xs: 12, sm: 7 }}
                        sx={{ opacity: busy || committed ? 0.65 : 1, pointerEvents: busy || committed ? 'none' : 'auto' }}
                      >
                        <SelectField
                          label="内容"
                          value={contentId}
                          onChange={(value) => {
                            if (busy || committed) {
                              return;
                            }
                            setContentId(value);
                            discardPreparedPreview();
                          }}
                          items={data.contents.map((content) => ({ value: content.id, label: content.title }))}
                        />
                      </Grid>
                      <Grid
                        size={{ xs: 12, sm: 5 }}
                        sx={{ opacity: busy || committed ? 0.65 : 1, pointerEvents: busy || committed ? 'none' : 'auto' }}
                      >
                        <SelectField
                          label="媒体账号"
                          value={mediaAccountId}
                          onChange={(value) => {
                            if (busy || committed) {
                              return;
                            }
                            setMediaAccountId(value);
                            discardPreparedPreview();
                          }}
                          items={connectedAccounts.map((account) => ({ value: account.id, label: `${account.name} / ${platformName(data.mediaPlatforms, account.platformId)}` }))}
                        />
                      </Grid>
                    </Grid>
                    {selectedContent && (
                      <Box sx={{ borderTop: '1px solid', borderColor: 'divider', pt: 1.5, minWidth: 0 }}>
                        <Typography fontWeight={700} sx={{ overflowWrap: 'anywhere' }}>
                          {selectedContent.title}
                        </Typography>
                        <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5, overflowWrap: 'anywhere' }}>
                          {selectedContent.summary || selectedContent.body.slice(0, 140)}
                        </Typography>
                      </Box>
                    )}
                  </ComposerSection>

                  {prepared && isXiaohongshu && xiaohongshuPayload ? (
                    <>
                      <ComposerSection title="长文内容" helper="这部分会写入小红书长文编辑器，再执行一键排版。">
                        <TextField
                          label="长文标题"
                          value={publishTitle}
                          onChange={(event) => setPublishTitle(Array.from(event.target.value).slice(0, 64).join(''))}
                          helperText={`${textCharacterCount(publishTitle)}/64`}
                          fullWidth
                          disabled={committed}
                        />
                        <TextField
                          label="长文正文"
                          value={publishBody}
                          onChange={(event) => setPublishBody(event.target.value)}
                          helperText={`${textCharacterCount(publishBody)} 字`}
                          fullWidth
                          multiline
                          minRows={10}
                          disabled={committed}
                        />
                      </ComposerSection>

                      <ComposerSection title="笔记信息" helper="一键排版后的最终标题和描述，右侧预览与实际提交共用这些值。">
                        <TextField
                          label="笔记标题"
                          value={xiaohongshuPayload.noteTitle}
                          onChange={(event) =>
                            setXiaohongshuPayload((current) =>
                              current ? { ...current, noteTitle: Array.from(event.target.value).slice(0, 20).join('') } : current,
                            )
                          }
                          helperText={`${textCharacterCount(xiaohongshuPayload.noteTitle)}/20`}
                          fullWidth
                          disabled={committed}
                        />
                        <TextField
                          label="笔记描述"
                          value={xiaohongshuPayload.caption}
                          onChange={(event) =>
                            setXiaohongshuPayload((current) =>
                              current ? { ...current, caption: Array.from(event.target.value).slice(0, 1000).join('') } : current,
                            )
                          }
                          helperText={`${textCharacterCount(xiaohongshuPayload.caption)}/1000`}
                          fullWidth
                          multiline
                          minRows={4}
                          disabled={committed}
                        />
                        <TextField
                          label="话题"
                          value={topicsInput}
                          onChange={(event) => setTopicsInput(event.target.value)}
                          helperText="使用空格或逗号分隔，最多保留 5 个话题"
                          placeholder="#品牌内容 #经验分享"
                          fullWidth
                          disabled={committed}
                        />
                      </ComposerSection>

                      <ComposerSection title="排版与封面" helper="选择宽泛风格，由发布适配器在平台模板中匹配最合适且可用的一项。">
                        <ToggleButtonGroup
                          exclusive
                          value={xiaohongshuPayload.templateIntent}
                          onChange={(_, value: XiaohongshuTemplateIntent | null) => {
                            if (value) {
                              setXiaohongshuPayload((current) => (current ? { ...current, templateIntent: value } : current));
                            }
                          }}
                          disabled={committed}
                          sx={{
                            display: 'grid',
                            gridTemplateColumns: { xs: 'minmax(0, 1fr)', sm: 'repeat(2, minmax(0, 1fr))' },
                            gap: 1,
                            '& .MuiToggleButtonGroup-grouped': {
                              m: 0,
                              border: '1px solid !important',
                              borderColor: (theme) => `${theme.palette.divider} !important`,
                              borderRadius: '4px !important',
                            },
                          }}
                        >
                          {xiaohongshuTemplateIntentOptions.map((option) => (
                            <ToggleButton key={option.value} value={option.value} sx={{ px: 1.25, py: 1, justifyContent: 'flex-start', textAlign: 'left' }}>
                              <Box sx={{ minWidth: 0 }}>
                                <Typography variant="body2" fontWeight={700} color="text.primary">
                                  {option.label}
                                </Typography>
                                <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 0.25 }}>
                                  {option.description}
                                </Typography>
                              </Box>
                            </ToggleButton>
                          ))}
                        </ToggleButtonGroup>
                        <Divider />
                        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={{ xs: 0.5, sm: 2 }}>
                          <FormControlLabel
                            control={
                              <Switch
                                checked={xiaohongshuPayload.cover.showAuthor}
                                onChange={(event) =>
                                  setXiaohongshuPayload((current) =>
                                    current ? { ...current, cover: { ...current.cover, showAuthor: event.target.checked } } : current,
                                  )
                                }
                              />
                            }
                            label="封面展示作者"
                            disabled={committed}
                          />
                          <FormControlLabel
                            control={
                              <Switch
                                checked={xiaohongshuPayload.cover.showReadingInfo}
                                onChange={(event) =>
                                  setXiaohongshuPayload((current) =>
                                    current ? { ...current, cover: { ...current.cover, showReadingInfo: event.target.checked } } : current,
                                  )
                                }
                              />
                            }
                            label="封面展示阅读信息"
                            disabled={committed}
                          />
                        </Stack>
                        {xiaohongshuPayload.cover.showAuthor && (
                          <TextField
                            label="封面作者名"
                            value={xiaohongshuPayload.cover.authorName}
                            onChange={(event) =>
                              setXiaohongshuPayload((current) =>
                                current
                                  ? { ...current, cover: { ...current.cover, authorName: Array.from(event.target.value).slice(0, 20).join('') } }
                                  : current,
                              )
                            }
                            helperText={`${textCharacterCount(xiaohongshuPayload.cover.authorName)}/20`}
                            fullWidth
                            disabled={committed}
                          />
                        )}
                      </ComposerSection>

                      <ComposerSection title="发布设置" helper="确认内容声明、可见范围和互动权限。">
                        <Grid container spacing={1.5}>
                          <Grid size={{ xs: 12, sm: 6 }}>
                            <FormControl fullWidth disabled={committed}>
                              <InputLabel id="xiaohongshu-content-declaration-label">内容声明</InputLabel>
                              <Select
                                labelId="xiaohongshu-content-declaration-label"
                                label="内容声明"
                                value={xiaohongshuPayload.contentDeclaration.type}
                                onChange={(event) => {
                                  const type = event.target.value as XiaohongshuContentDeclarationType;
                                  setXiaohongshuPayload((current) =>
                                    current
                                      ? {
                                          ...current,
                                          contentDeclaration:
                                            type === 'content_source'
                                              ? { type, source: current.contentDeclaration.source ?? 'self_created' }
                                              : { type },
                                        }
                                      : current,
                                  );
                                }}
                              >
                                {xiaohongshuDeclarationOptions.map((option) => (
                                  <MenuItem key={option.value} value={option.value}>
                                    {option.label}
                                  </MenuItem>
                                ))}
                              </Select>
                            </FormControl>
                          </Grid>
                          <Grid size={{ xs: 12, sm: 6 }}>
                            <FormControl fullWidth disabled={committed}>
                              <InputLabel id="xiaohongshu-visibility-label">可见范围</InputLabel>
                              <Select
                                labelId="xiaohongshu-visibility-label"
                                label="可见范围"
                                value={xiaohongshuPayload.visibility}
                                onChange={(event) =>
                                  setXiaohongshuPayload((current) =>
                                    current ? { ...current, visibility: event.target.value as XiaohongshuVisibility } : current,
                                  )
                                }
                              >
                                {xiaohongshuVisibilityOptions.map((option) => (
                                  <MenuItem key={option.value} value={option.value}>
                                    {option.label}
                                  </MenuItem>
                                ))}
                              </Select>
                            </FormControl>
                          </Grid>
                        </Grid>
                        {xiaohongshuPayload.contentDeclaration.type === 'content_source' && (
                          <FormControl fullWidth disabled={committed}>
                            <InputLabel id="xiaohongshu-content-source-label">内容来源</InputLabel>
                            <Select
                              labelId="xiaohongshu-content-source-label"
                              label="内容来源"
                              value={xiaohongshuPayload.contentDeclaration.source ?? 'self_created'}
                              onChange={(event) =>
                                setXiaohongshuPayload((current) =>
                                  current
                                    ? {
                                        ...current,
                                        contentDeclaration: {
                                          type: 'content_source',
                                          source: event.target.value as XiaohongshuContentSource,
                                        },
                                      }
                                    : current,
                                )
                              }
                            >
                              <MenuItem value="self_created">自主拍摄</MenuItem>
                              <MenuItem value="reposted">来源转载</MenuItem>
                            </Select>
                          </FormControl>
                        )}
                        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={{ xs: 0.5, sm: 2 }}>
                          <FormControlLabel
                            control={
                              <Switch
                                checked={xiaohongshuPayload.allowRemix}
                                onChange={(event) =>
                                  setXiaohongshuPayload((current) => (current ? { ...current, allowRemix: event.target.checked } : current))
                                }
                              />
                            }
                            label="允许合拍"
                            disabled={committed}
                          />
                          <FormControlLabel
                            control={
                              <Switch
                                checked={xiaohongshuPayload.allowCopy}
                                onChange={(event) =>
                                  setXiaohongshuPayload((current) => (current ? { ...current, allowCopy: event.target.checked } : current))
                                }
                              />
                            }
                            label="允许正文复制"
                            disabled={committed}
                          />
                        </Stack>
                      </ComposerSection>

                      {canAutoPublish && (
                        <ComposerSection title="发布时机" helper="系统计划发布由 Geopress 保存本次发布包快照并在指定时间执行。">
                          <ToggleButtonGroup
                            exclusive
                            fullWidth
                            value={publishTiming}
                            onChange={(_, value: PublishTimingMode | null) => value && setPublishTiming(value)}
                            disabled={committed}
                            aria-label="发布时机"
                          >
                            <ToggleButton value="now">
                              <SendOutlinedIcon fontSize="small" sx={{ mr: 0.75 }} />
                              立即发布
                            </ToggleButton>
                            <ToggleButton value="scheduled">
                              <ScheduleOutlinedIcon fontSize="small" sx={{ mr: 0.75 }} />
                              系统计划发布
                            </ToggleButton>
                          </ToggleButtonGroup>
                          {publishTiming === 'scheduled' && (
                            <TextField
                              label="计划执行时间"
                              type="datetime-local"
                              value={scheduledAt}
                              onChange={(event) => setScheduledAt(event.target.value)}
                              slotProps={{ inputLabel: { shrink: true } }}
                              fullWidth
                              disabled={committed}
                            />
                          )}
                        </ComposerSection>
                      )}
                      {!canAutoPublish && (
                        <ComposerSection title="人工发布确认" helper="完成平台发布后，填写结果链接以回写任务状态。">
                          <TextField
                            label="发布后的外部链接"
                            value={externalUrl}
                            onChange={(event) => setExternalUrl(event.target.value)}
                            placeholder="https://..."
                            fullWidth
                          />
                          <TextField
                            label="确认说明"
                            value={confirmationMessage}
                            onChange={(event) => setConfirmationMessage(event.target.value)}
                            placeholder="已人工发布并核对链接"
                            fullWidth
                          />
                        </ComposerSection>
                      )}
                    </>
                  ) : prepared ? (
                    <ComposerSection
                      title="发布包编辑"
                      helper={canAutoPublish ? '确认后会使用当前账号的连接能力自动发布。' : '复制到目标平台发布后，填写外部链接完成任务确认。'}
                    >
                      <TextField
                        label={`${prepared.preparedPost.platformName}标题`}
                        value={publishTitle}
                        onChange={(event) => setPublishTitle(Array.from(event.target.value).slice(0, 80).join(''))}
                        helperText={`${textCharacterCount(publishTitle)}/80`}
                        fullWidth
                        disabled={committed}
                      />
                      <TextField
                        label={`${prepared.preparedPost.platformName}正文`}
                        value={publishBody}
                        onChange={(event) => setPublishBody(event.target.value)}
                        helperText={`${textCharacterCount(publishBody)} 字`}
                        fullWidth
                        multiline
                        minRows={12}
                        disabled={committed}
                      />
                      {!canAutoPublish && (
                        <Stack spacing={1.5}>
                          <TextField
                            label="发布后的外部链接"
                            value={externalUrl}
                            onChange={(event) => setExternalUrl(event.target.value)}
                            placeholder="https://..."
                            fullWidth
                          />
                          <TextField
                            label="确认说明"
                            value={confirmationMessage}
                            onChange={(event) => setConfirmationMessage(event.target.value)}
                            placeholder="已人工发布并核对链接"
                            fullWidth
                          />
                        </Stack>
                      )}
                    </ComposerSection>
                  ) : (
                    <ComposerSection title="发布包编辑" helper="预览不会创建发布任务，关闭窗口后临时内容会被丢弃。">
                      <ComposerEmptyState title="等待生成预览" description="选择内容和账号后点击底部“生成发布预览”，这里会显示可编辑的最终发布包。" />
                    </ComposerSection>
                  )}
                </Stack>
              </Grid>

              <Grid
                size={{ xs: 12, md: 5 }}
                sx={{ alignSelf: 'flex-start', position: { md: 'sticky' }, top: { md: 8 } }}
              >
                <ComposerPreviewShell
                  title="平台预览与检查"
                  subtitle={selectedAccount ? `${selectedAccount.name} / ${selectedPlatform?.name ?? '媒体平台'}` : '请选择媒体账号'}
                >
                  {previewPost && editedXiaohongshuPayload ? (
                    <XiaohongshuPreparedPostPanel
                      post={previewPost}
                      payload={editedXiaohongshuPayload}
                      validation={publishValidation}
                      timing={publishTiming}
                      scheduledAt={scheduledAt}
                      publishResult={publishResult}
                    />
                  ) : previewPost ? (
                    <PreparedPostPanel post={previewPost} copiedLabel={copiedLabel} publishResult={publishResult} onCopy={handleCopy} />
                  ) : (
                    <Stack spacing={1.5}>
                      <ComposerEmptyState title="尚未生成预览" description="生成后会显示与任务快照一致的平台文案、选项和校验结果。" />
                      <ComposerSection title="当前选择" helper="准备发布前请确认账号授权和内容来源。">
                        <Stack spacing={1}>
                          <ComposerMetaRow label="内容" value={selectedContent?.title ?? '未选择'} />
                          <ComposerMetaRow label="账号" value={selectedAccount?.name ?? '未选择'} />
                          <ComposerMetaRow label="平台" value={selectedPlatform?.name ?? '未选择'} />
                          <ComposerMetaRow label="发布能力" value={canAutoPublish ? '自动发布' : '人工发布'} />
                        </Stack>
                      </ComposerSection>
                    </Stack>
                  )}
                </ComposerPreviewShell>
              </Grid>
            </Grid>
          </Stack>
        </DialogContent>
        <DialogActions sx={{ px: { xs: 2, sm: 3 }, py: 2, bgcolor: 'background.paper', flexWrap: 'wrap', gap: 1 }}>
          <Button onClick={handleDialogClose} disabled={submitting || (running && !committed)}>
            {running || committed ? '关闭窗口' : '取消'}
          </Button>
          {!prepared && (
            <Button onClick={handlePrepare} disabled={busy || connectedAccounts.length === 0 || !contentId || !mediaAccountId} variant="contained">
              {submitting ? '生成中' : '生成发布预览'}
            </Button>
          )}
          {prepared && canAutoPublish && (
            <Button
              onClick={handleRun}
              disabled={busy || hasInvalidFields || publishCompleted || (publishTiming === 'scheduled' && committed)}
              variant="contained"
              startIcon={running ? <CircularProgress size={16} color="inherit" /> : publishTiming === 'scheduled' ? <ScheduleOutlinedIcon /> : <SendOutlinedIcon />}
            >
              {publishTiming === 'scheduled' ? '保存系统发布计划' : committed ? '重试自动发布' : '立即发布'}
            </Button>
          )}
          {prepared && !canAutoPublish && (
            <Button onClick={handleConfirmManualPublish} disabled={busy || hasInvalidFields || !externalUrl.trim() || publishCompleted} variant="contained">
              确认人工发布
            </Button>
          )}
        </DialogActions>
      </Dialog>
      <WorkflowDrawer
        state={publishWorkflow}
        onClose={() => setPublishWorkflow((current) => ({ ...current, open: false, blocking: false }))}
        emptyText="开始自动发布后，这里会显示浏览器发布链路。"
      />
    </>
  );
}

function XiaohongshuPreparedPostPanel({
  post,
  payload,
  validation,
  timing,
  scheduledAt,
  publishResult,
}: {
  post: PreparedPost;
  payload: XiaohongshuPlatformPayload;
  validation: Array<{ label: string; valid: boolean; message: string }>;
  timing: PublishTimingMode;
  scheduledAt: string;
  publishResult?: PreparePublishResponse['publishResult'];
}) {
  const templateLabel = xiaohongshuTemplateIntentOptions.find((option) => option.value === payload.templateIntent)?.label ?? payload.templateIntent;
  const declarationLabel = xiaohongshuDeclarationOptions.find((option) => option.value === payload.contentDeclaration.type)?.label ?? '不添加内容声明';
  const visibilityLabel = xiaohongshuVisibilityOptions.find((option) => option.value === payload.visibility)?.label ?? '公开可见';
  const sourceLabel = payload.contentDeclaration.source === 'reposted' ? '来源转载' : '自主拍摄';
  const scheduledTime = scheduledAt && !Number.isNaN(new Date(scheduledAt).getTime())
    ? new Date(scheduledAt).toLocaleString('zh-CN', { hour12: false })
    : '尚未选择';

  return (
    <Stack spacing={1.75}>
      <Box
        sx={{
          border: '1px solid',
          borderColor: 'divider',
          borderRadius: 1,
          bgcolor: 'background.paper',
          overflow: 'hidden',
        }}
      >
        <Stack direction="row" alignItems="center" spacing={1} sx={{ px: 1.5, py: 1.25, borderBottom: '1px solid', borderColor: 'divider' }}>
          <Box component="img" src={xiaohongshuIcon} alt="" sx={{ width: 24, height: 24, borderRadius: 0.5 }} />
          <Box sx={{ minWidth: 0 }}>
            <Typography variant="body2" fontWeight={800}>
              小红书笔记预览
            </Typography>
            <Typography variant="caption" color="text.secondary">
              {templateLabel}
            </Typography>
          </Box>
        </Stack>
        <Box
          sx={{
            aspectRatio: '3 / 4',
            minHeight: 260,
            px: { xs: 2, sm: 3 },
            py: 3,
            bgcolor: '#F2F4F3',
            display: 'flex',
            flexDirection: 'column',
            justifyContent: 'space-between',
          }}
        >
          <Stack spacing={1.5}>
            <Chip label={templateLabel} size="small" sx={{ alignSelf: 'flex-start', bgcolor: 'background.paper' }} />
            <Typography variant="h6" fontWeight={800} sx={{ overflowWrap: 'anywhere', lineHeight: 1.45 }}>
              {post.title || '长文标题'}
            </Typography>
            <Typography
              variant="body2"
              color="text.secondary"
              sx={{
                whiteSpace: 'pre-wrap',
                overflowWrap: 'anywhere',
                display: '-webkit-box',
                WebkitLineClamp: 7,
                WebkitBoxOrient: 'vertical',
                overflow: 'hidden',
              }}
            >
              {post.body || '长文正文'}
            </Typography>
          </Stack>
          {(payload.cover.showAuthor || payload.cover.showReadingInfo) && (
            <Stack direction="row" justifyContent="space-between" spacing={1} sx={{ pt: 2 }}>
              <Typography variant="caption" fontWeight={700} sx={{ overflowWrap: 'anywhere', minWidth: 0 }}>
                {payload.cover.showAuthor ? payload.cover.authorName : ''}
              </Typography>
              {payload.cover.showReadingInfo && (
                <Typography variant="caption" color="text.secondary" sx={{ flexShrink: 0 }}>
                  长文 · {post.characterCount} 字
                </Typography>
              )}
            </Stack>
          )}
        </Box>
        <Stack spacing={1} sx={{ p: 1.5 }}>
          <Typography fontWeight={800} sx={{ overflowWrap: 'anywhere' }}>
            {payload.noteTitle || '笔记标题'}
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere', maxHeight: 180, overflowY: 'auto' }}>
            {payload.caption || '暂无笔记描述'}
          </Typography>
          {payload.topics.length > 0 && (
            <Stack direction="row" spacing={0.75} useFlexGap flexWrap="wrap">
              {payload.topics.map((topic) => (
                <Typography key={topic} variant="body2" color="primary.main" fontWeight={700}>
                  #{topic}
                </Typography>
              ))}
            </Stack>
          )}
        </Stack>
      </Box>

      <Box sx={{ borderTop: '1px solid', borderColor: 'divider', pt: 1.5 }}>
        <Typography fontWeight={700}>发布选项快照</Typography>
        <Stack spacing={0.75} sx={{ mt: 1 }}>
          <ComposerMetaRow label="排版主题" value={templateLabel} />
          <ComposerMetaRow
            label="封面信息"
            value={[
              payload.cover.showAuthor ? `作者：${payload.cover.authorName}` : '',
              payload.cover.showReadingInfo ? '阅读信息' : '',
            ].filter(Boolean).join('、') || '均不展示'}
          />
          <ComposerMetaRow
            label="内容声明"
            value={payload.contentDeclaration.type === 'content_source' ? `${declarationLabel} · ${sourceLabel}` : declarationLabel}
          />
          <ComposerMetaRow label="可见范围" value={visibilityLabel} />
          <ComposerMetaRow label="互动权限" value={`${payload.allowRemix ? '允许合拍' : '禁止合拍'} · ${payload.allowCopy ? '允许复制' : '禁止复制'}`} />
          <ComposerMetaRow label="发布时机" value={timing === 'scheduled' ? `系统计划 · ${scheduledTime}` : '立即发布'} />
        </Stack>
      </Box>

      {post.warnings.length > 0 && (
        <Stack spacing={1}>
          {post.warnings.map((warning) => (
            <Alert key={warning} severity="warning">
              {warning}
            </Alert>
          ))}
        </Stack>
      )}

      <Box sx={{ borderTop: '1px solid', borderColor: 'divider', pt: 1.5 }}>
        <Typography fontWeight={700}>发布检查</Typography>
        <List dense disablePadding sx={{ mt: 0.5 }}>
          {validation.map((item) => (
            <ListItem key={item.label} disableGutters sx={{ alignItems: 'flex-start', gap: 1 }}>
              {item.valid ? (
                <CheckCircleIcon color="success" fontSize="small" sx={{ mt: 0.25 }} />
              ) : (
                <ErrorIcon color="error" fontSize="small" sx={{ mt: 0.25 }} />
              )}
              <ListItemText
                primary={item.label}
                secondary={item.valid ? '已通过' : item.message}
                primaryTypographyProps={{ variant: 'body2', fontWeight: 700 }}
                secondaryTypographyProps={{ variant: 'caption' }}
              />
            </ListItem>
          ))}
          {post.checklist.map((item) => (
            <ListItem key={item} disableGutters sx={{ alignItems: 'flex-start', gap: 1 }}>
              <CheckCircleIcon color="success" fontSize="small" sx={{ mt: 0.25 }} />
              <ListItemText primary={item} primaryTypographyProps={{ variant: 'body2' }} />
            </ListItem>
          ))}
        </List>
      </Box>

      {publishResult && (
        <Alert
          severity={
            publishResult.status === 'published' || publishResult.status === 'scheduled'
              ? 'success'
              : publishResult.status === 'submitted_pending_verification' || publishResult.status === 'manual_required'
                ? 'warning'
                : 'info'
          }
        >
          {publishResult.message}
          {publishResult.externalId ? ` 笔记 ID：${publishResult.externalId}` : ''}
          {publishResult.externalUrl ? ` 链接：${publishResult.externalUrl}` : ''}
        </Alert>
      )}
    </Stack>
  );
}

function PreparedPostPanel({
  post,
  copiedLabel,
  publishResult,
  onCopy,
}: {
  post: PreparedPost;
  copiedLabel: string;
  publishResult?: PreparePublishResponse['publishResult'];
  onCopy: (block: { label: string; value: string }) => void;
}) {
  return (
    <Stack spacing={1.5}>
      <Paper variant="outlined" sx={{ p: 1.5, borderRadius: 1, bgcolor: 'background.paper', minWidth: 0 }}>
        <Stack spacing={1}>
          <Typography fontWeight={800} sx={{ overflowWrap: 'anywhere' }}>
            {post.title || '未生成标题'}
          </Typography>
          <Typography
            variant="body2"
            color="text.secondary"
            sx={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere', maxHeight: 260, overflowY: 'auto' }}
          >
            {post.body || '未生成正文'}
          </Typography>
          {post.hashtags.length > 0 && (
            <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
              {post.hashtags.map((tag) => (
                <Chip key={tag} label={tag} size="small" variant="outlined" />
              ))}
            </Stack>
          )}
        </Stack>
      </Paper>

      <ComposerSection title="复制块" helper="人工发布时可逐项复制到平台编辑器。">
        <Stack spacing={1}>
          {post.copyBlocks.map((block) => (
            <Paper key={block.label} variant="outlined" sx={{ p: 1.25, borderRadius: 1, bgcolor: '#F9FAFB', minWidth: 0 }}>
              <Stack direction="row" justifyContent="space-between" alignItems="center" spacing={1.5}>
                <Typography fontWeight={700} sx={{ overflowWrap: 'anywhere', minWidth: 0 }}>
                  {block.label}
                </Typography>
                <Tooltip title={`复制${block.label}`}>
                  <span>
                    <IconButton size="small" onClick={() => onCopy(block)}>
                      <ContentCopyIcon fontSize="small" />
                    </IconButton>
                  </span>
                </Tooltip>
              </Stack>
              <Typography
                variant="body2"
                sx={{ mt: 1, whiteSpace: 'pre-wrap', overflowWrap: 'anywhere', maxHeight: 150, overflowY: 'auto' }}
              >
                {block.value}
              </Typography>
              {copiedLabel === block.label && (
                <Typography variant="caption" color="success.main">
                  已复制
                </Typography>
              )}
            </Paper>
          ))}
        </Stack>
      </ComposerSection>

      {post.warnings.length > 0 && (
        <Stack spacing={1}>
          {post.warnings.map((warning) => (
            <Alert key={warning} severity="warning">
              {warning}
            </Alert>
          ))}
        </Stack>
      )}

      <ComposerSection title="发布检查">
        <List dense disablePadding>
          {post.checklist.map((item) => (
            <ListItem key={item} disableGutters>
              <ListItemText primary={item} />
            </ListItem>
          ))}
        </List>
        <Divider />
        <Stack spacing={1}>
          <InfoRow label="平台" value={post.platformName} />
          <InfoRow label="字数" value={`${post.characterCount}`} />
          <InfoRow label="话题" value={post.hashtags.join(' ') || '未生成'} />
        </Stack>
      </ComposerSection>

      {publishResult && (
        <Alert severity={publishResult.status === 'published' ? 'success' : 'info'}>
          {publishResult.message}
          {publishResult.externalId ? ` 笔记 ID：${publishResult.externalId}` : ''}
          {publishResult.externalUrl ? ` 链接：${publishResult.externalUrl}` : ''}
        </Alert>
      )}
    </Stack>
  );
}
