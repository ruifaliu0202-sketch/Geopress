import { useEffect, useMemo, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  InputLabel,
  Link,
  MenuItem,
  Paper,
  Select,
  Stack,
  TextField,
  Typography,
} from '@mui/material';
import {
  completeMediaAccountBrowserLogin,
  fetchMediaAccountAuthStatus,
  sendMediaAccountAuthAction,
  startMediaAccountAuth,
  startMediaAccountBrowserLogin,
} from '../../api';
import { DialogBaseProps, InfoRow } from '../../components/common';
import { WorkflowDrawer } from '../../components/WorkflowDrawer';
import type { WorkflowState, WorkflowStep } from '../../components/workflowModel';
import type { MediaAccount, MediaAccountAuthState, MediaPlatform } from '../../types';
import {
  mediaAccountStatusLabel,
  platformConnectMethod,
  supportsBrowserLogin,
  supportsInteractiveLogin,
} from '../../utils/formatters';

export type MediaLoginMethod = 'qr' | 'phone';

type LoginMethodOption = {
  value: MediaLoginMethod;
  label: string;
  helper: string;
};

export type MediaAccountLoginDrawerStepTemplate = {
  id: string;
  label: string;
  summary: string;
};

const defaultQRSteps: MediaAccountLoginDrawerStepTemplate[] = [
  { id: 'prepare', label: '准备登录', summary: '正在为本次账号绑定准备登录环境。' },
  { id: 'open_platform', label: '打开平台登录', summary: '正在进入平台登录页面，请稍候。' },
  { id: 'show_qr', label: '获取二维码', summary: '正在生成可扫码的登录二维码。' },
  { id: 'confirm', label: '等待手机确认', summary: '请使用平台 App 扫码，并在手机端确认登录。' },
];

const defaultPhoneSteps: MediaAccountLoginDrawerStepTemplate[] = [
  { id: 'prepare', label: '准备登录', summary: '正在为本次账号绑定准备登录环境。' },
  { id: 'phone', label: '填写手机号', summary: '请确认登录手机号，并按提示继续。' },
  { id: 'captcha', label: '填写图形验证码', summary: '请根据图片输入图形验证码。' },
  { id: 'sms', label: '填写短信验证码', summary: '请填写手机收到的短信验证码。' },
  { id: 'confirm', label: '确认连接结果', summary: '正在确认账号是否已经成功连接。' },
];

export function MediaAccountLoginDialog({
  account,
  platform,
  ...props
}: DialogBaseProps & {
  account: MediaAccount | null;
  platform: MediaPlatform | null;
}) {
  const [selectedLoginMethod, setSelectedLoginMethod] = useState<MediaLoginMethod | ''>('');
  const [sessionId, setSessionId] = useState('');
  const [qrScreenshotData, setQRScreenshotData] = useState('');
  const [qrLoginUrl, setQRLoginUrl] = useState('');
  const [authState, setAuthState] = useState<MediaAccountAuthState | null>(null);
  const [phoneNumber, setPhoneNumber] = useState('');
  const [captchaCode, setCaptchaCode] = useState('');
  const [smsCode, setSMSCode] = useState('');
  const [sessionStarted, setSessionStarted] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const platformNameValue = platform?.name ?? '媒体平台';
  const loginOptions = useMemo(() => mediaAccountLoginOptions(account, platform), [account, platform]);

  useEffect(() => {
    if (props.open) {
      const defaultOption = loginOptions[0]?.value ?? '';
      setSelectedLoginMethod(defaultOption);
      setSessionId('');
      setQRScreenshotData('');
      setQRLoginUrl('');
      setAuthState(null);
      setPhoneNumber(account?.credentialMeta?.phoneNumber ?? '');
      setCaptchaCode('');
      setSMSCode('');
      setSessionStarted(false);
      setDrawerOpen(false);
      setError(null);
    }
  }, [account, loginOptions, props.open]);

  const startQRLogin = async () => {
    if (!account) {
      setError('请选择媒体账号');
      return;
    }
    setDrawerOpen(true);
    if (sessionStarted && sessionId) {
      return;
    }
    setSessionStarted(true);
    setQRScreenshotData('');
    setQRLoginUrl('');
    setSubmitting(true);
    setError(null);
    try {
      const response = await startMediaAccountBrowserLogin(props.token, props.workspaceId, account.id, {});
      setSessionId(response.sessionId);
      setQRScreenshotData(response.qrScreenshotData);
      setQRLoginUrl(response.qrLoginUrl);
    } catch (err) {
      setSessionStarted(false);
      setError(err instanceof Error ? err.message : '启动二维码登录失败');
    } finally {
      setSubmitting(false);
    }
  };

  const requestNewQRLogin = async () => {
    if (sessionStarted && sessionId) {
      setDrawerOpen(true);
      setError('当前登录还在进行中，请继续使用已打开的二维码；如二维码失效，请等待本次登录超时后重新开始。');
      return;
    }
    await startQRLogin();
  };

  const startInteractiveLogin = async () => {
    if (!account) {
      setError('请选择媒体账号');
      return;
    }
    setDrawerOpen(true);
    if (sessionStarted && sessionId) {
      if (!authState) {
        await refreshInteractiveLogin();
      }
      return;
    }
    setSessionStarted(true);
    setAuthState(null);
    setSubmitting(true);
    setError(null);
    try {
      const response = await startMediaAccountAuth(props.token, props.workspaceId, account.id);
      setSessionId(response.sessionId);
      setAuthState(response.state);
    } catch (err) {
      setSessionStarted(false);
      setError(err instanceof Error ? err.message : '启动登录失败');
    } finally {
      setSubmitting(false);
    }
  };

  const startSelectedLogin = async () => {
    if (selectedLoginMethod === 'qr') {
      await startQRLogin();
      return;
    }
    if (selectedLoginMethod === 'phone') {
      await startInteractiveLogin();
      return;
    }
    setError('当前账号暂不支持在线登录绑定');
  };

  const refreshInteractiveLogin = async () => {
    if (!account || !sessionId) {
      return;
    }
    try {
      const response = await fetchMediaAccountAuthStatus(props.token, props.workspaceId, account.id);
      setAuthState(response.state);
      if (response.account.status === 'connected') {
        props.onCreated();
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '读取登录状态失败');
    }
  };

  const sendInteractiveAction = async (action: string) => {
    if (!account || !sessionId) {
      setError('请先开始登录');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const response = await sendMediaAccountAuthAction(props.token, props.workspaceId, account.id, {
        sessionId,
        action,
        phoneNumber: phoneNumber.trim(),
        captchaCode: captchaCode.trim(),
        smsCode: smsCode.trim(),
      });
      setAuthState(response.state);
      if (response.account.status === 'connected') {
        props.onCreated();
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '提交登录信息失败');
    } finally {
      setSubmitting(false);
    }
  };

  const completeLogin = async () => {
    if (!account) {
      setError('请选择媒体账号');
      return;
    }
    if (!sessionId) {
      setError('请先开始登录');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      await completeMediaAccountBrowserLogin(props.token, props.workspaceId, account.id, {
        sessionId,
      });
      props.onCreated();
    } catch (err) {
      const message = err instanceof Error ? err.message : '登录绑定失败';
      setError(message);
    } finally {
      setSubmitting(false);
    }
  };

  const canLogin = loginOptions.length > 0;
  const selectedOption = loginOptions.find((option) => option.value === selectedLoginMethod);
  const hasActiveSession = sessionStarted && Boolean(sessionId);
  const startButtonLabel = hasActiveSession ? '继续连接' : '开始连接';
  const qrDrawerOpen = selectedLoginMethod === 'qr' && drawerOpen && (submitting || sessionStarted || Boolean(qrScreenshotData));
  const phoneDrawerOpen = selectedLoginMethod === 'phone' && drawerOpen && (submitting || sessionStarted || Boolean(authState));

  const closeQRDrawer = () => {
    setDrawerOpen(false);
  };

  const closePhoneDrawer = () => {
    setDrawerOpen(false);
  };

  return (
    <>
      <Dialog open={props.open} onClose={submitting ? undefined : props.onClose} fullWidth maxWidth="sm">
        <DialogTitle>{platformNameValue}账号连接</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <Alert severity="info">
              点击“开始连接”后，屏幕右侧会打开连接抽屉。请按抽屉里的提示完成扫码、手机号或验证码步骤；短信验证码和图形验证码仅用于本次连接，不会被保存。
            </Alert>
            {error && <Alert severity="error">{error}</Alert>}
            {!canLogin && <Alert severity="warning">当前账号暂不支持在线登录绑定，请确认平台授权方式配置。</Alert>}
            {account && (
              <Paper variant="outlined" sx={{ p: 1.5, borderRadius: 1 }}>
                <InfoRow label="媒体账号" value={account.name} />
                <InfoRow label="平台" value={platform?.name ?? account.platformId} />
                <InfoRow label="状态" value={mediaAccountStatusLabel(account.status)} />
              </Paper>
            )}
            <Stack spacing={1}>
              <FormControl fullWidth disabled={!canLogin || loginOptions.length <= 1}>
                <InputLabel>连接动作</InputLabel>
                <Select
                  label="连接动作"
                  value={selectedLoginMethod}
                  onChange={(event) => setSelectedLoginMethod(event.target.value as MediaLoginMethod)}
                >
                  {loginOptions.map((option) => (
                    <MenuItem key={option.value} value={option.value}>
                      {option.label}
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>
              {selectedOption && (
                <Typography variant="body2" color="text.secondary">
                  {selectedOption.helper}
                </Typography>
              )}
              {hasActiveSession && !drawerOpen && (
                <Alert severity="info">连接还在进行中。点击“继续连接”会重新打开右侧抽屉，不会重新启动登录。</Alert>
              )}
            </Stack>
            {canLogin && (
              <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
                <Button variant="contained" onClick={startSelectedLogin} disabled={submitting || !selectedLoginMethod} sx={{ minWidth: 136 }}>
                  {startButtonLabel}
                </Button>
                {selectedLoginMethod === 'qr' && (
                  <Button variant="outlined" onClick={completeLogin} disabled={submitting || !sessionStarted}>
                    我已扫码确认
                  </Button>
                )}
              </Stack>
            )}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={props.onClose} disabled={submitting}>
            取消
          </Button>
          {selectedLoginMethod === 'qr' && (
            <Button onClick={completeLogin} disabled={submitting || !sessionStarted} variant="contained">
              完成绑定
            </Button>
          )}
        </DialogActions>
      </Dialog>
      <MediaAccountLoginDrawer
        mode="qr"
        open={qrDrawerOpen}
        blocking={submitting}
        platformName={platformNameValue}
        qrScreenshotData={qrScreenshotData}
        qrLoginUrl={qrLoginUrl}
        sessionId={sessionId}
        onClose={closeQRDrawer}
        onGenerate={requestNewQRLogin}
        onComplete={completeLogin}
      />
      <MediaAccountLoginDrawer
        mode="phone"
        open={phoneDrawerOpen}
        blocking={submitting}
        platformName={platformNameValue}
        authState={authState}
        phoneNumber={phoneNumber}
        captchaCode={captchaCode}
        smsCode={smsCode}
        onClose={closePhoneDrawer}
        onPhoneNumberChange={setPhoneNumber}
        onCaptchaCodeChange={setCaptchaCode}
        onSMSCodeChange={setSMSCode}
        onSubmitPhone={() => sendInteractiveAction('submit_phone')}
        onRefreshCaptcha={() => sendInteractiveAction('refresh_captcha')}
        onSubmitCaptcha={() => sendInteractiveAction('submit_captcha')}
        onSubmitSMSCode={() => sendInteractiveAction('submit_sms_code')}
        onRefreshStatus={refreshInteractiveLogin}
      />
    </>
  );
}

function mediaAccountLoginOptions(account: MediaAccount | null, platform: MediaPlatform | null): LoginMethodOption[] {
  if (!account) {
    return [];
  }
  const options: LoginMethodOption[] = [];
  const connectMethod = platformConnectMethod(platform, account.connectMethodId);
  if ((connectMethod?.type === 'qr_login' || supportsBrowserLogin(platform?.type)) && account.loginMethod === 'qr') {
    options.push({
      value: 'qr',
      label: '扫码登录',
      helper: '适用于平台 App 扫码确认的账号绑定方式。',
    });
  }
  if ((connectMethod?.type === 'phone_sms' || supportsInteractiveLogin(platform)) && account.loginMethod === 'phone') {
    options.push({
      value: 'phone',
      label: '手机号登录',
      helper: '适用于需要手机号、图形验证码和短信验证码的账号绑定方式。',
    });
  }
  return options;
}

export type MediaAccountLoginDrawerProps = {
  mode: MediaLoginMethod;
  open: boolean;
  blocking: boolean;
  platformName: string;
  qrScreenshotData?: string;
  qrLoginUrl?: string;
  sessionId?: string;
  authState?: MediaAccountAuthState | null;
  phoneNumber?: string;
  captchaCode?: string;
  smsCode?: string;
  qrSteps?: MediaAccountLoginDrawerStepTemplate[];
  phoneSteps?: MediaAccountLoginDrawerStepTemplate[];
  onClose: () => void;
  onGenerate?: () => void;
  onComplete?: () => void;
  onPhoneNumberChange?: (value: string) => void;
  onCaptchaCodeChange?: (value: string) => void;
  onSMSCodeChange?: (value: string) => void;
  onSubmitPhone?: () => void;
  onRefreshCaptcha?: () => void;
  onSubmitCaptcha?: () => void;
  onSubmitSMSCode?: () => void;
  onRefreshStatus?: () => void;
};

export function MediaAccountLoginDrawer({
  mode,
  open,
  blocking,
  platformName,
  qrScreenshotData = '',
  qrLoginUrl = '',
  sessionId = '',
  authState = null,
  phoneNumber = '',
  captchaCode = '',
  smsCode = '',
  qrSteps = defaultQRSteps,
  phoneSteps = defaultPhoneSteps,
  onClose,
  onGenerate,
  onComplete,
  onPhoneNumberChange,
  onCaptchaCodeChange,
  onSMSCodeChange,
  onSubmitPhone,
  onRefreshCaptcha,
  onSubmitCaptcha,
  onSubmitSMSCode,
  onRefreshStatus,
}: MediaAccountLoginDrawerProps) {
  const state = mode === 'qr'
    ? mediaAccountQRDrawerState(platformName, qrScreenshotData, open, blocking, qrSteps)
    : mediaAccountPhoneDrawerState(platformName, authState, open, blocking, phoneSteps);

  return (
    <WorkflowDrawer state={state} onClose={onClose} emptyText="开始后，这里会显示下一步要做什么。">
      {mode === 'qr' ? (
        <QRLoginDrawerControls
          platformName={platformName}
          qrScreenshotData={qrScreenshotData}
          qrLoginUrl={qrLoginUrl}
          sessionId={sessionId}
          submitting={blocking}
          onGenerate={onGenerate}
          onComplete={onComplete}
        />
      ) : (
        <PhoneLoginDrawerControls
          authState={authState}
          platformName={platformName}
          phoneNumber={phoneNumber}
          captchaCode={captchaCode}
          smsCode={smsCode}
          submitting={blocking}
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
    </WorkflowDrawer>
  );
}

function mediaAccountQRDrawerState(
  platformName: string,
  qrScreenshotData: string,
  open: boolean,
  blocking: boolean,
  stepTemplates: MediaAccountLoginDrawerStepTemplate[],
): WorkflowState {
  return {
    open,
    blocking,
    title: `${platformName}账号登录`,
    subtitle: qrScreenshotData ? '请扫码并在手机端确认登录' : `正在连接${platformName}，请按提示完成登录。`,
    steps: mediaAccountQRDrawerSteps(qrScreenshotData, blocking, stepTemplates),
    warnings: [],
  };
}

function mediaAccountQRDrawerSteps(qrScreenshotData: string, blocking: boolean, stepTemplates: MediaAccountLoginDrawerStepTemplate[]): WorkflowStep[] {
  const hasQR = Boolean(qrScreenshotData);
  const activeIndex = hasQR ? 3 : blocking ? 2 : 0;
  return stepTemplates.map((item, index) => ({
    ...item,
    status: hasQR && index < 3 ? 'succeeded' : index === activeIndex ? 'running' : index < activeIndex ? 'succeeded' : 'pending',
    details: [],
    warnings: [],
  }));
}

function mediaAccountPhoneDrawerState(
  platformName: string,
  authState: MediaAccountAuthState | null,
  open: boolean,
  blocking: boolean,
  stepTemplates: MediaAccountLoginDrawerStepTemplate[],
): WorkflowState {
  return {
    open,
    blocking,
    title: `${platformName}账号登录`,
    subtitle: authState ? userFacingAuthMessage(authState, platformName) : `正在连接${platformName}，请按提示完成登录。`,
    steps: mediaAccountPhoneDrawerSteps(authState, blocking, platformName, stepTemplates),
    warnings: userFacingWarnings(authState?.warnings ?? []),
  };
}

function mediaAccountPhoneDrawerSteps(
  authState: MediaAccountAuthState | null,
  blocking: boolean,
  platformName: string,
  stepTemplates: MediaAccountLoginDrawerStepTemplate[],
): WorkflowStep[] {
  const status = authState?.status ?? 'starting';
  const activeIndex = mediaAccountAuthActiveStepIndex(status);
  return stepTemplates.map((step, index) => {
    const failed = status === 'action_failed' || status === 'expired';
    const needsAttention = status === 'manual_intervention_required' || status === 'profile_in_use';
    const isActive = index === activeIndex;
    return {
      ...step,
      status:
        status === 'connected'
          ? 'succeeded'
          : failed && isActive
            ? 'failed'
            : needsAttention && isActive
              ? 'running'
              : index < activeIndex
                ? 'succeeded'
                : isActive
                  ? blocking ? 'running' : 'running'
                  : 'pending',
      details: isActive && authState ? [userFacingAuthMessage(authState, platformName)] : [],
      warnings: isActive && failed && authState ? [userFacingAuthMessage(authState, platformName)] : [],
    };
  });
}

function mediaAccountAuthActiveStepIndex(status: string) {
  if (status === 'starting' || status === 'profile_in_use') {
    return 0;
  }
  if (status === 'phone_required') {
    return 1;
  }
  if (status === 'captcha_required') {
    return 2;
  }
  if (status === 'sms_code_required') {
    return 3;
  }
  if (status === 'manual_intervention_required' || status === 'action_failed' || status === 'expired') {
    return 4;
  }
  if (status === 'connected') {
    return 4;
  }
  return 0;
}

function QRLoginDrawerControls({
  platformName,
  qrScreenshotData,
  qrLoginUrl,
  sessionId,
  submitting,
  onGenerate,
  onComplete,
}: {
  platformName: string;
  qrScreenshotData: string;
  qrLoginUrl: string;
  sessionId: string;
  submitting: boolean;
  onGenerate?: () => void;
  onComplete?: () => void;
}) {
  return (
    <Paper variant="outlined" sx={{ p: 1.5, borderRadius: 1 }}>
      <Stack spacing={1.4} alignItems="stretch">
        {qrScreenshotData ? (
          <Box component="img" src={qrScreenshotData} alt={`${platformName}登录二维码`} sx={{ width: 240, height: 240, alignSelf: 'center' }} />
        ) : (
          <Alert severity="info">正在准备登录二维码，请稍候。</Alert>
        )}
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
          <Button variant="outlined" onClick={onGenerate} disabled={submitting || !onGenerate}>
            重新获取二维码
          </Button>
          <Button variant="contained" onClick={onComplete} disabled={submitting || !sessionId || !onComplete}>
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

function PhoneLoginDrawerControls({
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
  onPhoneNumberChange?: (value: string) => void;
  onCaptchaCodeChange?: (value: string) => void;
  onSMSCodeChange?: (value: string) => void;
  onSubmitPhone?: () => void;
  onRefreshCaptcha?: () => void;
  onSubmitCaptcha?: () => void;
  onSubmitSMSCode?: () => void;
  onRefreshStatus?: () => void;
}) {
  if (!authState) {
    return <Alert severity="info">登录抽屉已打开，请稍候。</Alert>;
  }

  return (
    <Paper variant="outlined" sx={{ p: 1.5, borderRadius: 1 }}>
      <Stack spacing={1.4}>
        <InfoRow label="当前步骤" value={interactiveLoginStatusLabel(authState.status)} />
        <Typography variant="body2" color="text.secondary">
          {userFacingAuthMessage(authState, platformName)}
        </Typography>
        {authState.status === 'phone_required' && (
          <Stack spacing={1}>
            <TextField label="手机号" value={phoneNumber} onChange={(event) => onPhoneNumberChange?.(event.target.value)} fullWidth />
            <Button variant="contained" onClick={onSubmitPhone} disabled={submitting || !phoneNumber.trim() || !onSubmitPhone}>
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
            <TextField label="图形验证码" value={captchaCode} onChange={(event) => onCaptchaCodeChange?.(event.target.value)} fullWidth />
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
              <Button variant="outlined" onClick={onRefreshCaptcha} disabled={submitting || !onRefreshCaptcha}>
                刷新验证码
              </Button>
              <Button variant="contained" onClick={onSubmitCaptcha} disabled={submitting || !captchaCode.trim() || !onSubmitCaptcha}>
                发送短信验证码
              </Button>
            </Stack>
          </Stack>
        )}
        {authState.status === 'sms_code_required' && (
          <Stack spacing={1}>
            <TextField label="短信验证码" value={smsCode} onChange={(event) => onSMSCodeChange?.(event.target.value)} fullWidth />
            <Button variant="contained" onClick={onSubmitSMSCode} disabled={submitting || !smsCode.trim() || !onSubmitSMSCode}>
              完成登录
            </Button>
          </Stack>
        )}
        {authState.status === 'manual_intervention_required' && (
          <Alert severity="warning">平台需要你完成额外验证。请在已打开的登录窗口完成验证后，再点击继续检测。</Alert>
        )}
        {authState.status === 'profile_in_use' && (
          <Alert severity="warning">这个账号已有登录窗口正在进行。请回到原窗口继续，或稍后重新开始。</Alert>
        )}
        <Button variant="text" onClick={onRefreshStatus} disabled={submitting || !onRefreshStatus}>
          继续检测
        </Button>
      </Stack>
    </Paper>
  );
}

function interactiveLoginStatusLabel(value: string) {
  const labels: Record<string, string> = {
    starting: '准备登录',
    phone_required: '填写手机号',
    captcha_required: '填写图形验证码',
    sms_code_required: '填写短信验证码',
    manual_intervention_required: '需要额外验证',
    profile_in_use: '已有登录窗口',
    action_failed: '操作未成功',
    debug_screenshot_ready: '登录页面已准备',
    connected: '已连接',
    expired: '已超时',
  };
  return labels[value] ?? value;
}

function userFacingAuthMessage(authState: MediaAccountAuthState, platformName: string) {
  const messages: Record<string, string> = {
    starting: `正在连接${platformName}，请稍候。`,
    phone_required: `请输入用于登录${platformName}的手机号。`,
    captcha_required: '请根据图片填写图形验证码，然后发送短信验证码。',
    sms_code_required: '短信验证码已发送，请填写手机收到的验证码。',
    manual_intervention_required: '平台需要额外验证。请在已打开的登录窗口完成验证，然后继续检测。',
    profile_in_use: '这个账号已有登录窗口正在进行，请回到原窗口继续，或稍后重新开始。',
    action_failed: '本次操作没有成功，请检查输入后重试。',
    debug_screenshot_ready: '登录页面已准备好，请继续按提示操作。',
    connected: `${platformName}账号已成功连接。`,
    expired: '本次登录等待时间已结束，请重新开始。',
  };
  return messages[authState.status] ?? authState.message ?? '请按提示继续完成登录。';
}

function userFacingWarnings(warnings: string[]) {
  return warnings.map((warning) => {
    if (/profile|chromium|browser|state file|command file|singleton/i.test(warning)) {
      return '登录环境暂时不可用，请稍后重试，或关闭已有登录窗口后重新开始。';
    }
    return warning;
  });
}
