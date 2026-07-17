import { useEffect, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Chip,
  Divider,
  Drawer,
  IconButton,
  Link,
  Stack,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import CheckCircleOutlineIcon from '@mui/icons-material/CheckCircleOutline';
import CloseIcon from '@mui/icons-material/Close';
import OpenInNewIcon from '@mui/icons-material/OpenInNew';
import ReplayIcon from '@mui/icons-material/Replay';
import SyncIcon from '@mui/icons-material/Sync';
import type { MediaAccountPublishWorkload, PublishJobRunResponse } from '../../../types';
import { InfoRow } from '../../../components/common';
import {
  canConfirmPublishJob,
  canRetryPublishJob,
  isActivePublishRun,
  publishJobStatusColor,
  publishJobStatusLabel,
} from './publishWorkflowModel';

export function PublishJobDetailDrawer({
  item,
  open,
  actionLoading,
  actionError,
  packageInvalid,
  liveRun,
  onClose,
  onRetry,
  onConfirm,
  onPrepare,
  onObserve,
}: {
  item: MediaAccountPublishWorkload | null;
  open: boolean;
  actionLoading: boolean;
  actionError: string | null;
  packageInvalid: boolean;
  liveRun: PublishJobRunResponse | null;
  onClose: () => void;
  onRetry: () => void;
  onConfirm: (externalUrl: string) => void;
  onPrepare: () => void;
  onObserve: () => void;
}) {
  const [externalUrl, setExternalUrl] = useState('');
  useEffect(() => {
    setExternalUrl(item?.job.externalUrl ?? '');
  }, [item?.job.externalUrl, item?.job.id]);

  const run = liveRun && liveRun.run.jobId === item?.job.id ? liveRun.run : item?.latestRun;
  const resultUrl = item?.job.externalUrl || item?.latestResult?.externalUrl || '';
  return (
    <Drawer anchor="right" open={open} onClose={onClose} PaperProps={{ sx: { width: { xs: '100%', sm: 520 }, maxWidth: '100%' } }}>
      <Stack sx={{ height: '100%', minWidth: 0 }}>
        <Stack direction="row" alignItems="center" justifyContent="space-between" spacing={1} sx={{ px: 2.5, py: 2 }}>
          <Box sx={{ minWidth: 0 }}>
            <Typography variant="h6" fontWeight={800}>发布任务详情</Typography>
            <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>{item?.job.id ?? '-'}</Typography>
          </Box>
          <Tooltip title="关闭">
            <IconButton onClick={onClose} aria-label="关闭发布任务详情"><CloseIcon /></IconButton>
          </Tooltip>
        </Stack>
        <Divider />
        {item && (
          <Stack spacing={2.5} sx={{ px: 2.5, py: 2, overflowY: 'auto', flex: 1 }}>
            <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
              <Chip label={publishJobStatusLabel(item.job.status)} color={publishJobStatusColor(item.job.status)} />
              {run && <Chip label={`执行 #${run.attempt} · ${run.status}`} variant="outlined" />}
              {item.variant && <Chip label="渠道变体" variant="outlined" />}
            </Stack>
            {actionError && <Alert severity="warning">{actionError}</Alert>}
            {packageInvalid && (
              <Alert severity="info" action={<Button size="small" onClick={onPrepare}>重新准备</Button>}>
                当前冻结发布包需要重新确认。
              </Alert>
            )}

            <Stack spacing={1}>
              <Typography variant="subtitle2">任务关联</Typography>
              <InfoRow label="内容" value={item.variant?.title || item.content?.title || item.job.contentId || '-'} />
              <InfoRow label="账号" value={item.job.mediaAccountId} />
              <InfoRow label="计划" value={item.schedule?.name || item.job.scheduleId || '立即发布'} />
              <InfoRow label="计划时间" value={new Date(item.job.scheduledAt).toLocaleString('zh-CN')} />
              <InfoRow label="最近消息" value={item.job.lastMessage || '-'} />
            </Stack>
            <Divider />
            <Stack spacing={1}>
              <Typography variant="subtitle2">最近执行</Typography>
              <InfoRow label="执行状态" value={run?.status ?? '尚无执行记录'} />
              <InfoRow label="执行次数" value={run ? String(run.attempt) : '0'} />
              <InfoRow label="错误" value={run?.errorMessage || item.latestResult?.errorMessage || '-'} />
              {run && isActivePublishRun(run.status) && (
                <Button size="small" startIcon={<SyncIcon />} onClick={onObserve} disabled={actionLoading} sx={{ alignSelf: 'flex-start' }}>
                  追踪执行进度
                </Button>
              )}
            </Stack>
            <Divider />
            <Stack spacing={1}>
              <Typography variant="subtitle2">发布结果</Typography>
              <InfoRow label="结果状态" value={item.latestResult?.status || item.job.status} />
              <InfoRow label="外部内容 ID" value={item.latestResult?.externalId || '-'} />
              {resultUrl ? (
                <Link href={resultUrl} target="_blank" rel="noreferrer" display="inline-flex" alignItems="center" gap={0.5} sx={{ overflowWrap: 'anywhere' }}>
                  打开平台内容 <OpenInNewIcon fontSize="small" />
                </Link>
              ) : (
                <Typography variant="body2" color="text.secondary">尚未记录平台内容链接</Typography>
              )}
            </Stack>

            {canConfirmPublishJob(item.job.status) && (
              <Stack spacing={1.25}>
                <TextField
                  label="平台内容链接"
                  value={externalUrl}
                  onChange={(event) => setExternalUrl(event.target.value)}
                  fullWidth
                  placeholder="https://"
                />
                <Button
                  variant="contained"
                  startIcon={<CheckCircleOutlineIcon />}
                  disabled={actionLoading || !externalUrl.trim()}
                  onClick={() => onConfirm(externalUrl.trim())}
                >
                  确认已发布
                </Button>
              </Stack>
            )}
            {canRetryPublishJob(item.job.status) && !packageInvalid && (
              <Button variant="contained" startIcon={<ReplayIcon />} onClick={onRetry} disabled={actionLoading}>
                重试发布
              </Button>
            )}
          </Stack>
        )}
      </Stack>
    </Drawer>
  );
}
