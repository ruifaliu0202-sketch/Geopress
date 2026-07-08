import { type ReactNode, useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  ButtonBase,
  Checkbox,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  FormControl,
  Grid,
  IconButton,
  InputLabel,
  Link,
  List,
  ListItem,
  ListItemText,
  MenuItem,
  Paper,
  Select,
  Stack,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import ChevronLeftIcon from '@mui/icons-material/ChevronLeft';
import ChevronRightIcon from '@mui/icons-material/ChevronRight';
import ContentCopyIcon from '@mui/icons-material/ContentCopy';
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
  createKnowledgeAssetFromText,
  createKnowledgeBase,
  createMediaAccount,
  createPublishSchedule,
  fetchMediaAccountAuthStatus,
  fetchInstalledSkillPackages,
  generateContent,
  preparePublish,
  runPublishJob,
  sendMediaAccountAuthAction,
  startMediaAccountAuth,
  startMediaAccountBrowserLogin,
  uploadKnowledgeAsset,
} from '../../api';
import { DialogBaseProps, FormDialog, InfoRow, SelectField, VIPFeatureButton } from '../../components/common';
import type {
  Content,
  GenerationTrace,
  InstalledSkillPackage,
  KnowledgeBase,
  MediaAccount,
  MediaAccountAuthState,
  MediaPlatform,
  PreparedPost,
  PreparePublishResponse,
  PublishScheduleFrequency,
  StartMediaAccountBrowserLoginResponse,
  StartMediaAccountAuthResponse,
  User,
  WorkspaceData,
  MediaPlatformConnectMethod,
} from '../../types';
import {
  defaultScheduleInputValue,
  isMarkdownPrompt,
  knowledgeBaseNames,
  platformName,
  splitGenerationKeywords,
  splitKeywords,
} from '../../utils/formatters';
import { MediaAccountLoginDialog } from './MediaAccountLoginDialog';

const contentTypeOptions = [
  { value: 'xiaohongshu_long_article', label: '小红书长文' },
  { value: 'article', label: '通用长文章' },
  { value: 'brief', label: '短文' },
  { value: 'case_study', label: '案例稿' },
  { value: 'product_intro', label: '产品介绍' },
];

function knowledgeAssetFilename(title: string) {
  const normalized = title.trim().replace(/[\\/:*?"<>|]/g, '-');
  return `${normalized || 'knowledge-asset'}.md`;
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

function generationContentTypeLabel(value: string) {
  return contentTypeOptions.find((option) => option.value === value)?.label ?? value;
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
}: {
  dialog: DialogKey;
  token: string;
  workspaceId: string;
  data: WorkspaceData;
  selectedContentId: string;
  selectedMediaAccountId: string;
  onClose: () => void;
  onCreated: (nextView?: ViewKey) => void;
  onStartGenerationThinking: () => void;
  onGeneratedTrace: (trace: GenerationTrace) => void;
  onThinkingFailed: (message: string) => void;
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
      <MediaAccountLoginDialog
        open={dialog === 'mediaAccountLogin'}
        token={token}
        workspaceId={workspaceId}
        account={selectedMediaAccount}
        platform={selectedMediaAccount ? data.mediaPlatforms.find((platform) => platform.id === selectedMediaAccount.platformId) ?? null : null}
        onClose={onClose}
        onCreated={() => onCreated('accounts')}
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
        bases={data.knowledgeBases}
        onClose={onClose}
        onCreated={() => onCreated('contents')}
        onStartGenerationThinking={onStartGenerationThinking}
        onGeneratedTrace={onGeneratedTrace}
        onThinkingFailed={onThinkingFailed}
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
        onCreated={() => onCreated('jobs')}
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
  return (
    <Stack spacing={1}>
      {steps.map((step) => (
        <Stack key={step.label} direction="row" alignItems="center" spacing={1}>
          <Chip size="small" label={stepStatusLabel(step.status)} color={step.status === 'done' ? 'success' : step.status === 'active' ? 'primary' : 'default'} variant={step.status === 'wait' ? 'outlined' : 'filled'} />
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
  return [
    { label: '保存账号名称和渠道资产', status: account ? 'done' : submitting ? 'active' : 'wait' },
    { label: browserMethod ? '启动连接会话' : '确认手动发布账号', status: !browserMethod && account ? 'done' : sessionReady ? 'done' : account || submitting ? 'active' : 'wait' },
    { label: connectUserActionStepLabel(method, authState), status: completed ? 'done' : sessionReady ? 'active' : 'wait' },
    { label: '保存连接状态', status: completed ? 'done' : 'wait' },
  ] as Array<{ label: string; status: 'done' | 'active' | 'wait' }>;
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

function stepStatusLabel(value: 'done' | 'active' | 'wait') {
  if (value === 'done') {
    return '完成';
  }
  if (value === 'active') {
    return '进行中';
  }
  return '等待';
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
  bases,
  onStartGenerationThinking,
  onGeneratedTrace,
  onThinkingFailed,
  ...props
}: DialogBaseProps & {
  bases: KnowledgeBase[];
  onStartGenerationThinking: () => void;
  onGeneratedTrace: (trace: GenerationTrace) => void;
  onThinkingFailed: (message: string) => void;
}) {
  const [keywords, setKeywords] = useState('内容营销, 增长');
  const [contentType, setContentType] = useState('xiaohongshu_long_article');
  const [knowledgeBaseIds, setKnowledgeBaseIds] = useState<string[]>([]);
  const [installedSkillPackages, setInstalledSkillPackages] = useState<InstalledSkillPackage[]>([]);
  const [skillPackageVersionId, setSkillPackageVersionId] = useState('');
  const [loadingSkillPackages, setLoadingSkillPackages] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const keywordItems = useMemo(() => splitGenerationKeywords(keywords), [keywords]);

  useEffect(() => {
    if (props.open) {
      setKnowledgeBaseIds(bases.map((base) => base.id));
      setError(null);
    }
  }, [bases, props.open]);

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
      const response = await generateContent(props.token, props.workspaceId, {
        keywords: values,
        keywordPrompt,
        contentType,
        knowledgeBaseIds,
        publishFormatId: contentType,
        skillPackageVersionId: skillPackageVersionId || undefined,
      });
      onGeneratedTrace(response.trace);
      props.onCreated();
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
  const selectedKnowledgeLabel = knowledgeBaseIds.length === 0 ? '全部知识库包' : knowledgeBaseNames(bases, knowledgeBaseIds);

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
            在左侧组织平台格式、知识库和关键词，右侧预览生成前的发布包检查。
          </Typography>
        </Stack>
      </DialogTitle>
      <DialogContent sx={{ bgcolor: '#F7F8FA' }}>
        <Stack spacing={2} sx={{ pt: 1 }}>
          {error && <Alert severity="error">{error}</Alert>}
          <Grid container spacing={2} alignItems="stretch">
            <Grid size={{ xs: 12, md: 7 }}>
              <Stack spacing={2} sx={{ height: '100%' }}>
                <ComposerSection title="平台与上下文" helper="选择生成时要使用的知识包、内容类型和可选创作技能。">
                  <FormControl fullWidth>
                    <InputLabel>知识库包上下文</InputLabel>
                    <Select
                      multiple
                      label="知识库包上下文"
                      value={knowledgeBaseIds}
                      onChange={(event) => {
                        const value = event.target.value;
                        setKnowledgeBaseIds(typeof value === 'string' ? value.split(',') : value);
                      }}
                      renderValue={(selected) => (selected.length === 0 ? '全部知识库包' : knowledgeBaseNames(bases, selected))}
                    >
                      {bases.map((base) => (
                        <MenuItem key={base.id} value={base.id}>
                          <Checkbox checked={knowledgeBaseIds.includes(base.id)} />
                          <ListItemText primary={base.name} />
                        </MenuItem>
                      ))}
                    </Select>
                  </FormControl>
                  <Grid container spacing={1.5}>
                    <Grid size={{ xs: 12, sm: 6 }}>
                      <SelectField
                        label="内容类型"
                        value={contentType}
                        onChange={setContentType}
                        items={contentTypeOptions}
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
              <ComposerPreviewShell title="生成预览" subtitle="确认后会进入 AI 思考流程，并在完成后写入内容草稿。">
                <Paper variant="outlined" sx={{ p: 1.5, borderRadius: 1, bgcolor: 'background.paper', minWidth: 0 }}>
                  <Stack spacing={1.25}>
                    <ComposerMetaRow label="内容类型" value={generationContentTypeLabel(contentType)} />
                    <ComposerMetaRow label="知识库" value={selectedKnowledgeLabel} />
                    <ComposerMetaRow label="技能包" value={selectedSkillPackageLabel} />
                    <ComposerMetaRow label="关键词" value={summarizeKeywords(keywordItems)} />
                  </Stack>
                </Paper>

                <ComposerSection title="生成检查" helper="提交前确认素材和输出方向。">
                  <List dense disablePadding>
                    <ListItem disableGutters>
                      <ListItemText primary="已选择发布内容格式" secondary={generationContentTypeLabel(contentType)} />
                    </ListItem>
                    <ListItem disableGutters>
                      <ListItemText
                        primary="知识库检索范围"
                        secondary={knowledgeBaseIds.length === 0 ? '使用工作区全部知识库包' : `${knowledgeBaseIds.length} 个知识库包`}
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
                  <Alert severity="info">生成结果会保存为内容草稿，可继续进入发布准备流程。</Alert>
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
        <Button onClick={submit} disabled={submitting} variant="contained">
          {submitting ? '生成中' : '生成草稿'}
        </Button>
      </DialogActions>
    </Dialog>
  );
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
  const [externalUrl, setExternalUrl] = useState('');
  const [confirmationMessage, setConfirmationMessage] = useState('');
  const [copiedLabel, setCopiedLabel] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [running, setRunning] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (props.open) {
      const requestedContent = data.contents.find((content) => content.id === selectedContentId);
      setContentId(requestedContent?.id ?? data.contents[0]?.id ?? '');
      setMediaAccountId(connectedAccounts[0]?.id ?? '');
      setPrepared(null);
      setPublishResult(undefined);
      setPublishTitle('');
      setPublishBody('');
      setExternalUrl('');
      setConfirmationMessage('');
      setCopiedLabel('');
      setError(null);
    }
  }, [connectedAccounts, data.contents, props.open, selectedContentId]);

  const selectedContent = data.contents.find((content) => content.id === contentId);
  const selectedAccount = connectedAccounts.find((account) => account.id === mediaAccountId);
  const selectedPlatform = selectedAccount ? data.mediaPlatforms.find((platform) => platform.id === selectedAccount.platformId) : undefined;
  const selectedPlatformType = selectedPlatform?.type ?? '';
  const canAutoPublish = prepared?.preparedPost.platformType === 'xiaohongshu';
  const dialogTitle = canAutoPublish || selectedPlatformType === 'xiaohongshu' ? '发布小红书长文' : '准备媒体平台发布包';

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
        publishFormatId: selectedPlatformType === 'xiaohongshu' ? 'xiaohongshu_long_article' : 'article',
      });
      setPrepared(result);
      setPublishResult(result.publishResult);
      setPublishTitle(result.preparedPost.title);
      setPublishBody(result.preparedPost.body);
      setExternalUrl('');
      setConfirmationMessage('');
    } catch (err) {
      setError(err instanceof Error ? err.message : '发布准备失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleRun = async () => {
    if (!prepared) {
      return;
    }
    setRunning(true);
    setError(null);
    try {
      const preparedPost: PreparedPost = {
        ...prepared.preparedPost,
        title: publishTitle.trim(),
        body: publishBody.trim(),
        characterCount: publishBody.trim().length,
        publishFormatId: 'xiaohongshu_long_article',
        publishMode: 'long_article',
      };
      const result = await runPublishJob(props.token, props.workspaceId, prepared.job.id, {
        preparedPost,
      });
      setPrepared({ job: result.job, preparedPost: result.preparedPost, publishResult: result.publishResult });
      setPublishResult(result.publishResult);
      props.onCreated();
    } catch (err) {
      setError(err instanceof Error ? err.message : '小红书浏览器发布失败');
    } finally {
      setRunning(false);
    }
  };

  const handleConfirmManualPublish = async () => {
    if (!prepared) {
      return;
    }
    if (!externalUrl.trim()) {
      setError('请填写发布后的外部链接');
      return;
    }
    setRunning(true);
    setError(null);
    try {
      const job = await confirmPublishJob(props.token, props.workspaceId, prepared.job.id, {
        externalUrl: externalUrl.trim(),
        message: confirmationMessage.trim() || '已人工确认发布完成。',
      });
      setPrepared({ ...prepared, job });
      setPublishResult({
        status: 'published',
        message: job.lastMessage || '已人工确认发布完成。',
        externalId: '',
        externalUrl: job.externalUrl,
        rawResponse: {},
      });
      props.onCreated();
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
  const previewPost = prepared
    ? {
        ...prepared.preparedPost,
        title: publishTitle,
        body: publishBody,
        characterCount: publishBody.length,
        copyBlocks: prepared.preparedPost.copyBlocks.map((block) => {
          if (block.label.includes('标题')) {
            return { ...block, value: publishTitle };
          }
          if (block.label.includes('正文')) {
            return { ...block, value: publishBody };
          }
          return block;
        }),
      }
    : null;

  return (
    <Dialog
      open={props.open}
      onClose={busy ? undefined : props.onClose}
      fullWidth
      maxWidth="lg"
      PaperProps={{ sx: { borderRadius: 2, overflow: 'hidden' } }}
    >
      <DialogTitle sx={{ pb: 1 }}>
        <Stack spacing={0.5}>
          <Typography variant="h6" fontWeight={800}>
            {dialogTitle}
          </Typography>
          <Typography variant="body2" color="text.secondary">
            左侧编辑发布包和确认信息，右侧检查平台预览、复制块与发布状态。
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
                <ComposerSection title="发布目标" helper="选择要发布的内容和已授权媒体账号，生成发布包后可继续微调文案。">
                  <Grid container spacing={1.5}>
                    <Grid size={{ xs: 12, md: 7 }}>
                      <SelectField
                        label="内容"
                        value={contentId}
                        onChange={(value) => {
                          setContentId(value);
                          setPrepared(null);
                        }}
                        items={data.contents.map((content) => ({ value: content.id, label: content.title }))}
                      />
                    </Grid>
                    <Grid size={{ xs: 12, md: 5 }}>
                      <SelectField
                        label="媒体账号"
                        value={mediaAccountId}
                        onChange={(value) => {
                          setMediaAccountId(value);
                          setPrepared(null);
                        }}
                        items={connectedAccounts.map((account) => ({ value: account.id, label: `${account.name} / ${platformName(data.mediaPlatforms, account.platformId)}` }))}
                      />
                    </Grid>
                  </Grid>

                  {selectedContent && (
                    <Paper variant="outlined" sx={{ p: 1.5, borderRadius: 1, bgcolor: '#F9FAFB', minWidth: 0 }}>
                      <Stack spacing={0.5}>
                        <Typography fontWeight={700} sx={{ overflowWrap: 'anywhere' }}>
                          {selectedContent.title}
                        </Typography>
                        <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
                          {selectedContent.summary || selectedContent.body.slice(0, 140)}
                        </Typography>
                      </Stack>
                    </Paper>
                  )}
                </ComposerSection>

                {prepared ? (
                  <ComposerSection
                    title="发布包编辑"
                    helper={
                      canAutoPublish
                        ? '确认后后台会用已登录浏览器打开小红书长文编辑器并点击发布。'
                        : '复制发布包到目标平台发布后，填写外部链接完成任务确认。'
                    }
                  >
                    <TextField
                      label={`${prepared.preparedPost.platformName}标题`}
                      value={publishTitle}
                      onChange={(event) => setPublishTitle(event.target.value.slice(0, canAutoPublish ? 64 : 80))}
                      helperText={`${publishTitle.length}/${canAutoPublish ? 64 : 80}`}
                      fullWidth
                    />
                    <TextField
                      label={`${prepared.preparedPost.platformName}正文`}
                      value={publishBody}
                      onChange={(event) => setPublishBody(event.target.value)}
                      helperText={canAutoPublish ? `${publishBody.length} 字` : `${publishBody.length} 字。复制发布后填写外部链接完成任务确认。`}
                      fullWidth
                      multiline
                      minRows={12}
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
                  <ComposerSection title="发布包编辑" helper="先生成发布包，系统会按平台规则整理标题、正文、话题和检查项。">
                    <ComposerEmptyState title="等待生成发布包" description="选择内容和账号后点击底部“生成发布包”，这里会显示可编辑的发布文案。" />
                  </ComposerSection>
                )}
              </Stack>
            </Grid>

            <Grid size={{ xs: 12, md: 5 }}>
              <ComposerPreviewShell
                title="平台预览与检查"
                subtitle={selectedAccount ? `${selectedAccount.name} / ${selectedPlatform?.name ?? '媒体平台'}` : '请选择媒体账号'}
              >
                {previewPost ? (
                  <PreparedPostPanel post={previewPost} copiedLabel={copiedLabel} publishResult={publishResult} onCopy={handleCopy} />
                ) : (
                  <Stack spacing={1.5}>
                    <ComposerEmptyState title="尚未生成预览" description="发布包生成后会展示平台、字数、话题、复制块、警告和发布检查清单。" />
                    <ComposerSection title="当前选择" helper="准备发布前请确认账号授权和内容来源。">
                      <Stack spacing={1}>
                        <ComposerMetaRow label="内容" value={selectedContent?.title ?? '未选择'} />
                        <ComposerMetaRow label="账号" value={selectedAccount?.name ?? '未选择'} />
                        <ComposerMetaRow label="平台" value={selectedPlatform?.name ?? '未选择'} />
                      </Stack>
                    </ComposerSection>
                  </Stack>
                )}
              </ComposerPreviewShell>
            </Grid>
          </Grid>
        </Stack>
      </DialogContent>
      <DialogActions sx={{ px: 3, py: 2, bgcolor: 'background.paper' }}>
        <Button onClick={props.onClose} disabled={busy}>
          取消
        </Button>
        {!prepared && (
          <Button onClick={handlePrepare} disabled={busy || connectedAccounts.length === 0} variant="contained">
            生成发布包
          </Button>
        )}
        {prepared && canAutoPublish && (
          <Button onClick={handleRun} disabled={busy || !publishTitle.trim() || !publishBody.trim()} variant="contained">
            确认发布
          </Button>
        )}
        {prepared && !canAutoPublish && (
          <Button onClick={handleConfirmManualPublish} disabled={busy || !externalUrl.trim()} variant="contained">
            确认人工发布
          </Button>
        )}
      </DialogActions>
    </Dialog>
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
