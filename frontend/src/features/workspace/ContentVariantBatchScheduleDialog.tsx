import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Checkbox,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  IconButton,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  TextField,
  Tooltip,
  Typography,
  useMediaQuery,
} from '@mui/material';
import CheckCircleOutlineIcon from '@mui/icons-material/CheckCircleOutline';
import CloseIcon from '@mui/icons-material/Close';
import ErrorOutlineIcon from '@mui/icons-material/ErrorOutline';
import EventAvailableOutlinedIcon from '@mui/icons-material/EventAvailableOutlined';
import ReplayIcon from '@mui/icons-material/Replay';
import WarningAmberOutlinedIcon from '@mui/icons-material/WarningAmberOutlined';
import { useTheme } from '@mui/material/styles';
import type {
  ContentVariant,
  CreatePublishBatchPayload,
  CreatePublishBatchResponse,
  MediaAccount,
  PublishBatchOutcome,
  WorkspaceData,
} from '../../types';
import { accountName, formatDate, mediaAccountStatusLabel, platformName } from '../../utils/formatters';
import { platformPublishFormatOption } from './contentFormatModel';

type BatchTargetDraft = {
  variantId: string;
  selected: boolean;
  mediaAccountId: string;
  nextRunAt: string;
  name: string;
};

type TargetReview = {
  blockers: string[];
  manualRequired: boolean;
};

const queueableVariantStatuses = new Set<ContentVariant['status']>(['draft', 'review', 'ready', 'scheduled']);

export function ContentVariantBatchScheduleDialog({
  open,
  variants,
  preferredVariantId,
  data,
  submitting,
  error,
  response,
  onClose,
  onSubmit,
}: {
  open: boolean;
  variants: ContentVariant[];
  preferredVariantId: string;
  data: WorkspaceData;
  submitting: boolean;
  error: string | null;
  response: CreatePublishBatchResponse | null;
  onClose: () => void;
  onSubmit: (payload: CreatePublishBatchPayload) => void;
}) {
  const theme = useTheme();
  const fullScreen = useMediaQuery(theme.breakpoints.down('sm'));
  const wasOpen = useRef(false);
  const [targets, setTargets] = useState<BatchTargetDraft[]>([]);

  useEffect(() => {
    if (open && !wasOpen.current) {
      setTargets(createInitialTargets(variants, preferredVariantId, data.mediaAccounts));
    }
    wasOpen.current = open;
  }, [data.mediaAccounts, open, preferredVariantId, variants]);

  const selectedTargets = targets.filter((target) => target.selected);
  const reviews = useMemo(() => new Map(
    targets.map((target) => [target.variantId, reviewTarget(target, variants, data)]),
  ), [data, targets, variants]);
  const selectedBlockerCount = selectedTargets.reduce(
    (total, target) => total + (reviews.get(target.variantId)?.blockers.length ?? 0),
    0,
  );
  const selectableTargetIds = targets
    .filter((target) => queueableVariantStatuses.has(variants.find((variant) => variant.id === target.variantId)?.status ?? 'archived'))
    .map((target) => target.variantId);
  const allSelectableSelected = selectableTargetIds.length > 0
    && selectableTargetIds.every((variantId) => targets.find((target) => target.variantId === variantId)?.selected);
  const someSelectableSelected = selectableTargetIds.some(
    (variantId) => targets.find((target) => target.variantId === variantId)?.selected,
  );
  const canSubmit = selectedTargets.length > 0 && selectedBlockerCount === 0 && !submitting;

  const updateTarget = (variantId: string, patch: Partial<BatchTargetDraft>) => {
    setTargets((current) => current.map((target) => (
      target.variantId === variantId ? { ...target, ...patch } : target
    )));
  };

  const selectAll = (selected: boolean) => {
    const selectable = new Set(selectableTargetIds);
    setTargets((current) => current.map((target) => (
      selectable.has(target.variantId) ? { ...target, selected } : target
    )));
  };

  const submit = () => {
    if (!canSubmit) {
      return;
    }
    onSubmit({
      targets: selectedTargets.map((target) => ({
        variantId: target.variantId,
        mediaAccountId: target.mediaAccountId,
        frequency: 'once',
        nextRunAt: new Date(target.nextRunAt).toISOString(),
        ...(target.name.trim() ? { name: target.name.trim() } : {}),
      })),
    });
  };

  return (
    <Dialog
      open={open}
      onClose={submitting ? undefined : onClose}
      fullScreen={fullScreen}
      fullWidth
      maxWidth="lg"
      style={{ zIndex: theme.zIndex.modal + 4 }}
      slotProps={{
        paper: {
          sx: {
            width: { sm: 'min(1080px, calc(100vw - 48px))' },
            maxHeight: { sm: 'calc(100dvh - 48px)' },
            m: { xs: 0, sm: 2 },
          },
        },
      }}
    >
      <DialogTitle sx={{ pr: 7 }}>
        <Stack direction="row" spacing={1} alignItems="center">
          <EventAvailableOutlinedIcon color="primary" />
          <Box sx={{ minWidth: 0 }}>
            <Typography component="span" variant="h6" fontWeight={800}>
              批量排程
            </Typography>
            <Typography variant="body2" color="text.secondary">
              审阅渠道稿、账号与发布时间后统一入队
            </Typography>
          </Box>
        </Stack>
        <IconButton
          aria-label="关闭批量排程"
          onClick={onClose}
          disabled={submitting}
          sx={{ position: 'absolute', top: 12, right: 12 }}
        >
          <CloseIcon />
        </IconButton>
      </DialogTitle>
      <DialogContent dividers sx={{ px: { xs: 2, sm: 3 }, py: 2 }}>
        <Stack spacing={2}>
          {error && <Alert severity="error">{error}</Alert>}
          {response && <PublishBatchOutcomeSummary response={response} data={data} variants={variants} />}
          {selectedTargets.length === 0 && <Alert severity="warning">至少选择一个可排程的渠道变体。</Alert>}
          {selectedBlockerCount > 0 && (
            <Alert severity="warning">当前有 {selectedBlockerCount} 项静态检查未通过，请先修正后再入队。</Alert>
          )}

          <Stack
            direction={{ xs: 'column', sm: 'row' }}
            alignItems={{ xs: 'flex-start', sm: 'center' }}
            justifyContent="space-between"
            spacing={1}
          >
            <Stack direction="row" alignItems="center" spacing={0.5}>
              <Checkbox
                size="small"
                checked={allSelectableSelected}
                indeterminate={!allSelectableSelected && someSelectableSelected}
                onChange={(event) => selectAll(event.target.checked)}
                disabled={submitting || selectableTargetIds.length === 0}
                inputProps={{ 'aria-label': '选择全部可排程渠道变体' }}
              />
              <Typography fontWeight={800}>选择全部可用变体</Typography>
            </Stack>
            <Typography variant="body2" color="text.secondary">
              已选择 {selectedTargets.length} / {selectableTargetIds.length}
            </Typography>
          </Stack>

          <Stack spacing={0} sx={{ borderTop: '1px solid', borderColor: 'divider' }}>
            {targets.map((target) => {
              const variant = variants.find((item) => item.id === target.variantId);
              if (!variant) {
                return null;
              }
              const platform = data.mediaPlatforms.find((item) => item.id === variant.platformId);
              const format = platformPublishFormatOption(platform, variant.publishFormatId);
              const accounts = data.mediaAccounts.filter((account) => account.platformId === variant.platformId);
              const selectedAccount = accounts.find((account) => account.id === target.mediaAccountId);
              const review = reviews.get(target.variantId) ?? { blockers: ['无法检查该目标'], manualRequired: true };
              const queueable = queueableVariantStatuses.has(variant.status);

              return (
                <Box
                  key={variant.id}
                  sx={{
                    py: 2,
                    borderBottom: '1px solid',
                    borderColor: 'divider',
                    opacity: queueable ? 1 : 0.62,
                    minWidth: 0,
                  }}
                >
                  <Stack spacing={1.25}>
                    <Stack direction="row" spacing={1} alignItems="flex-start">
                      <Tooltip title={queueable ? '选择此渠道变体' : '该变体当前状态不可排程'}>
                        <span>
                          <Checkbox
                            checked={target.selected}
                            onChange={(event) => updateTarget(variant.id, { selected: event.target.checked })}
                            disabled={submitting || !queueable}
                            inputProps={{ 'aria-label': `选择 ${variant.title}` }}
                            sx={{ mt: -0.75 }}
                          />
                        </span>
                      </Tooltip>
                      <Stack spacing={0.75} sx={{ minWidth: 0, flex: 1 }}>
                        <Stack direction={{ xs: 'column', md: 'row' }} justifyContent="space-between" spacing={0.75}>
                          <Box sx={{ minWidth: 0 }}>
                            <Typography fontWeight={800} sx={{ overflowWrap: 'anywhere' }}>
                              {variant.title || '未命名渠道变体'}
                            </Typography>
                            <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
                              {platformName(data.mediaPlatforms, variant.platformId)} · {format?.label ?? variant.publishFormatId}
                            </Typography>
                          </Box>
                          <Stack direction="row" spacing={0.5} flexWrap="wrap" useFlexGap sx={{ flexShrink: 0 }}>
                            <Chip size="small" variant="outlined" label={variantStatusLabel(variant.status)} />
                            <Chip
                              size="small"
                              color={review.manualRequired ? 'warning' : 'success'}
                              variant="outlined"
                              label={review.manualRequired ? '人工交接' : '自动发布'}
                            />
                          </Stack>
                        </Stack>

                        {target.selected && (
                          <Box
                            sx={{
                              display: 'grid',
                              gridTemplateColumns: { xs: 'minmax(0, 1fr)', md: 'repeat(3, minmax(0, 1fr))' },
                              gap: 1.25,
                              minWidth: 0,
                            }}
                          >
                            <FormControl size="small" fullWidth error={target.selected && !selectedAccount}>
                              <InputLabel>同平台账号</InputLabel>
                              <Select
                                label="同平台账号"
                                value={target.mediaAccountId}
                                onChange={(event) => updateTarget(variant.id, { mediaAccountId: event.target.value })}
                                disabled={submitting || accounts.length === 0}
                              >
                                {accounts.length === 0 && <MenuItem value="">无可选账号</MenuItem>}
                                {accounts.map((account) => (
                                  <MenuItem key={account.id} value={account.id}>
                                    {account.name} / {mediaAccountStatusLabel(account.status)}
                                  </MenuItem>
                                ))}
                              </Select>
                            </FormControl>
                            <TextField
                              size="small"
                              type="datetime-local"
                              label="计划发布时间"
                              value={target.nextRunAt}
                              onChange={(event) => updateTarget(variant.id, { nextRunAt: event.target.value })}
                              disabled={submitting}
                              slotProps={{
                                inputLabel: { shrink: true },
                                htmlInput: { min: futureDateTimeMinimum() },
                              }}
                              error={target.selected && !isFutureDateTime(target.nextRunAt)}
                              fullWidth
                            />
                            <TextField
                              size="small"
                              label="排程名称（可选）"
                              value={target.name}
                              onChange={(event) => updateTarget(variant.id, { name: event.target.value })}
                              disabled={submitting}
                              inputProps={{ maxLength: 160 }}
                              fullWidth
                            />
                          </Box>
                        )}

                        {target.selected && (
                          <Stack spacing={0.5}>
                            <Stack direction="row" spacing={0.5} flexWrap="wrap" useFlexGap>
                              <Chip
                                size="small"
                                color={selectedAccount?.status === 'connected' ? 'success' : 'warning'}
                                label={selectedAccount
                                  ? `账号：${mediaAccountStatusLabel(selectedAccount.status)}`
                                  : '未选择账号'}
                              />
                              {selectedAccount?.healthStatus && (
                                <Chip size="small" variant="outlined" label={`健康：${selectedAccount.healthStatus}`} />
                              )}
                            </Stack>
                            {review.manualRequired && (
                              <Typography variant="body2" color="warning.main">
                                该格式会创建排程和人工交接任务，不会误标为自动发布。
                              </Typography>
                            )}
                            {review.blockers.map((blocker) => (
                              <Typography key={blocker} variant="body2" color="error.main" sx={{ overflowWrap: 'anywhere' }}>
                                {blocker}
                              </Typography>
                            ))}
                          </Stack>
                        )}
                      </Stack>
                    </Stack>
                  </Stack>
                </Box>
              );
            })}
          </Stack>
        </Stack>
      </DialogContent>
      <DialogActions sx={{ px: { xs: 2, sm: 3 }, py: 1.5 }}>
        <Button onClick={onClose} disabled={submitting}>关闭</Button>
        <Button
          variant="contained"
          startIcon={response ? <ReplayIcon /> : <EventAvailableOutlinedIcon />}
          disabled={!canSubmit}
          onClick={submit}
        >
          {submitting ? '正在入队' : response ? '按当前内容重试' : `审阅后入队 (${selectedTargets.length})`}
        </Button>
      </DialogActions>
    </Dialog>
  );
}

function PublishBatchOutcomeSummary({
  response,
  data,
  variants,
}: {
  response: CreatePublishBatchResponse;
  data: WorkspaceData;
  variants: ContentVariant[];
}) {
  const queued = response.outcomes.filter((outcome) => outcome.status === 'queued').length;
  const manualPending = response.outcomes.filter((outcome) => outcome.status === 'manual_pending').length;
  const failed = response.outcomes.filter((outcome) => outcome.status === 'failed').length;
  const conflicts = response.outcomes.filter((outcome) => outcome.code === 'schedule_conflict').length;
  const severity = failed === response.outcomes.length ? 'error' : failed > 0 ? 'warning' : 'success';
  return (
    <Alert severity={severity} icon={response.idempotentReplay ? <ReplayIcon /> : undefined}>
      <Stack spacing={1} sx={{ minWidth: 0 }}>
        <Stack direction="row" spacing={0.75} alignItems="center" flexWrap="wrap" useFlexGap>
          <Typography variant="body2" fontWeight={800}>
            自动入队 {queued} 个，人工交接 {manualPending} 个，失败 {failed} 个{conflicts > 0 ? `（含冲突 ${conflicts} 个）` : ''}
          </Typography>
          {response.idempotentReplay && <Chip size="small" label="幂等重放" />}
        </Stack>
        {response.outcomes.map((outcome, index) => (
          <PublishBatchOutcomeRow
            key={`${outcome.target.variantId}-${outcome.target.mediaAccountId}-${index}`}
            outcome={outcome}
            data={data}
            variant={variants.find((item) => item.id === outcome.target.variantId)}
          />
        ))}
      </Stack>
    </Alert>
  );
}

function PublishBatchOutcomeRow({
  outcome,
  data,
  variant,
}: {
  outcome: PublishBatchOutcome;
  data: WorkspaceData;
  variant?: ContentVariant;
}) {
  const icon = outcome.status === 'queued'
    ? <CheckCircleOutlineIcon color="success" fontSize="small" />
    : outcome.status === 'manual_pending' || outcome.code === 'schedule_conflict'
      ? <WarningAmberOutlinedIcon color="warning" fontSize="small" />
      : <ErrorOutlineIcon color="error" fontSize="small" />;
  return (
    <Stack direction="row" spacing={0.75} alignItems="flex-start" sx={{ minWidth: 0 }}>
      {icon}
      <Typography variant="caption" sx={{ overflowWrap: 'anywhere', minWidth: 0 }}>
        {variant?.title || outcome.target.variantId} / {accountName(data.mediaAccounts, outcome.target.mediaAccountId)} / {formatDate(outcome.target.nextRunAt)}：
        {publishBatchOutcomeLabel(outcome)}
        {outcome.error ? `，${outcome.error}` : ''}
        {outcome.job?.id ? `，任务 ${outcome.job.id}` : ''}
      </Typography>
    </Stack>
  );
}

function createInitialTargets(
  variants: ContentVariant[],
  preferredVariantId: string,
  accounts: MediaAccount[],
): BatchTargetDraft[] {
  const queueable = variants.filter((variant) => queueableVariantStatuses.has(variant.status));
  const usePreferred = queueable.some((variant) => variant.id === preferredVariantId);
  const nextRunAt = defaultScheduledAt();
  return variants.map((variant) => {
    const platformAccounts = accounts.filter((account) => account.platformId === variant.platformId);
    const attributedAccount = platformAccounts.find((account) => account.id === variant.mediaAccountId);
    const account = attributedAccount
      ?? platformAccounts.find((item) => item.status === 'connected')
      ?? platformAccounts[0];
    return {
      variantId: variant.id,
      selected: queueableVariantStatuses.has(variant.status) && (usePreferred ? variant.id === preferredVariantId : true),
      mediaAccountId: account?.id ?? '',
      nextRunAt,
      name: '',
    };
  });
}

function reviewTarget(
  target: BatchTargetDraft,
  variants: ContentVariant[],
  data: WorkspaceData,
): TargetReview {
  const blockers: string[] = [];
  const variant = variants.find((item) => item.id === target.variantId);
  if (!variant) {
    return { blockers: ['渠道变体不存在，请刷新后重试。'], manualRequired: true };
  }
  if (!queueableVariantStatuses.has(variant.status)) {
    blockers.push(`变体状态“${variantStatusLabel(variant.status)}”不可排程。`);
  }
  const platform = data.mediaPlatforms.find((item) => item.id === variant.platformId);
  if (!platform?.enabled) {
    blockers.push('目标平台未启用。');
  }
  const format = platformPublishFormatOption(platform, variant.publishFormatId);
  if (!format) {
    blockers.push('发布格式与目标平台不匹配。');
  }
  const account = data.mediaAccounts.find((item) => item.id === target.mediaAccountId);
  if (!account) {
    blockers.push('请选择媒体账号。');
  } else {
    if (account.platformId !== variant.platformId) {
      blockers.push('媒体账号与渠道变体不属于同一平台。');
    }
    if (account.status !== 'connected') {
      blockers.push(`账号当前为“${mediaAccountStatusLabel(account.status)}”，需连接后才能入队。`);
    }
    if (variant.mediaAccountId && account.id !== variant.mediaAccountId) {
      blockers.push('该渠道变体已绑定其他媒体账号，请选择其归属账号。');
    }
  }
  if (!isFutureDateTime(target.nextRunAt)) {
    blockers.push('计划发布时间必须晚于当前时间。');
  }
  const manualRequired = !format || format.capabilityFormat === 'image' || format.publishingCapability === 'manual';
  return {
    blockers,
    manualRequired,
  };
}

function defaultScheduledAt() {
  const date = new Date(Date.now() + 60 * 60 * 1000);
  date.setMinutes(Math.ceil(date.getMinutes() / 5) * 5, 0, 0);
  return toLocalDateTimeInput(date);
}

function futureDateTimeMinimum() {
  return toLocalDateTimeInput(new Date(Date.now() + 60 * 1000));
}

function toLocalDateTimeInput(date: Date) {
  const offset = date.getTimezoneOffset() * 60 * 1000;
  return new Date(date.getTime() - offset).toISOString().slice(0, 16);
}

function isFutureDateTime(value: string) {
  const timestamp = new Date(value).getTime();
  return Number.isFinite(timestamp) && timestamp > Date.now();
}

function publishBatchOutcomeLabel(outcome: PublishBatchOutcome) {
  if (outcome.status === 'queued') {
    return '已创建自动发布排程';
  }
  if (outcome.status === 'manual_pending') {
    return '已创建人工交接排程';
  }
  if (outcome.code === 'schedule_conflict') {
    return '目标冲突，未重复创建';
  }
  return '入队失败';
}

function variantStatusLabel(status: ContentVariant['status']) {
  const labels: Record<ContentVariant['status'], string> = {
    draft: '草稿',
    review: '待审核',
    ready: '可用',
    scheduled: '已排程',
    published: '已发布',
    failed: '失败',
    archived: '已归档',
  };
  return labels[status];
}
