import { useCallback, useEffect, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Chip,
  CircularProgress,
  FormControl,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material';
import OpenInNewIcon from '@mui/icons-material/OpenInNew';
import VisibilityOutlinedIcon from '@mui/icons-material/VisibilityOutlined';
import { confirmPublishJob, fetchMediaAccountPublishWorkload } from '../../../api';
import type {
  MediaAccount,
  MediaAccountPublishWorkload,
  MediaAccountPublishWorkloadPage,
  PublishJobStatus,
} from '../../../types';
import { PublishJobDetailDrawer } from './PublishJobDetailDrawer';
import {
  isInvalidPublishPackageError,
  publishJobStatusColor,
  publishJobStatusLabel,
  publishJobStatusOptions,
} from './publishWorkflowModel';
import { usePublishJobRun } from './usePublishJobRun';

const emptyPage: MediaAccountPublishWorkloadPage = {
  items: [],
  summary: { total: 0, queued: 0, running: 0, manualPending: 0, failed: 0, succeeded: 0, retrying: 0 },
  hasMore: false,
};

export function PublishWorkloadPanel({
  token,
  workspaceId,
  accounts,
  initialAccountId,
  onChanged,
  onPreparePublish,
}: {
  token: string;
  workspaceId: string;
  accounts: MediaAccount[];
  initialAccountId?: string;
  onChanged: () => void;
  onPreparePublish: (contentId: string, accountId: string) => void;
}) {
  const [accountId, setAccountId] = useState(initialAccountId ?? '');
  const [status, setStatus] = useState<PublishJobStatus | 'all'>('all');
  const [page, setPage] = useState<MediaAccountPublishWorkloadPage>(emptyPage);
  const [loading, setLoading] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<MediaAccountPublishWorkload | null>(null);
  const [actionLoading, setActionLoading] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const [packageInvalidJobId, setPackageInvalidJobId] = useState('');

  useEffect(() => {
    if (initialAccountId && accounts.some((account) => account.id === initialAccountId)) {
      setAccountId(initialAccountId);
    }
  }, [accounts, initialAccountId]);

  const load = useCallback(async (cursor = '', append = false) => {
    if (append) setLoadingMore(true);
    else setLoading(true);
    setError(null);
    try {
      const response = await fetchMediaAccountPublishWorkload(token, workspaceId, {
        accountId: accountId || undefined,
        status: status === 'all' ? undefined : status,
        limit: 20,
        cursor: cursor || undefined,
      });
      setPage((current) => append ? { ...response, items: [...current.items, ...response.items] } : response);
      setSelected((current) => current ? response.items.find((item) => item.job.id === current.job.id) ?? current : current);
    } catch (err) {
      setError(err instanceof Error ? err.message : '发布任务加载失败');
    } finally {
      setLoading(false);
      setLoadingMore(false);
    }
  }, [accountId, status, token, workspaceId]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleTerminal = useCallback(async () => {
    await load();
    onChanged();
  }, [load, onChanged]);
  const run = usePublishJobRun({ token, workspaceId, onTerminal: handleTerminal });

  const retry = async () => {
    if (!selected) return;
    setActionError(null);
    setPackageInvalidJobId('');
    try {
      await run.start(selected.job.id);
    } catch (err) {
      if (isInvalidPublishPackageError(err)) setPackageInvalidJobId(selected.job.id);
      setActionError(err instanceof Error ? err.message : '发布重试启动失败');
      await load();
    }
  };

  const confirm = async (externalUrl: string) => {
    if (!selected) return;
    setActionLoading(true);
    setActionError(null);
    try {
      await confirmPublishJob(token, workspaceId, selected.job.id, { externalUrl });
      await load();
      setSelected((current) => current ? { ...current, job: { ...current.job, status: 'succeeded', externalUrl } } : current);
      onChanged();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : '人工发布确认失败');
    } finally {
      setActionLoading(false);
    }
  };

  const summary = page.summary;
  const summaryItems = [
    ['全部', summary.total, 'default'],
    ['排队 / 执行', summary.queued + summary.running, 'info'],
    ['待确认', summary.manualPending, 'warning'],
    ['失败 / 重试', summary.failed + summary.retrying, 'error'],
    ['成功', summary.succeeded, 'success'],
  ] as const;

  return (
    <Stack spacing={2}>
      <Stack direction={{ xs: 'column', md: 'row' }} spacing={1.5} justifyContent="space-between" alignItems={{ xs: 'stretch', md: 'center' }}>
        <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
          {summaryItems.map(([label, value, color]) => <Chip key={label} label={`${label} ${value}`} color={color} variant="outlined" />)}
        </Stack>
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
          <FormControl size="small" sx={{ minWidth: 180 }}>
            <InputLabel>账号</InputLabel>
            <Select label="账号" value={accountId} onChange={(event) => setAccountId(String(event.target.value))}>
              <MenuItem value="">全部账号</MenuItem>
              {accounts.map((account) => <MenuItem key={account.id} value={account.id}>{account.name}</MenuItem>)}
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ minWidth: 150 }}>
            <InputLabel>任务状态</InputLabel>
            <Select label="任务状态" value={status} onChange={(event) => setStatus(event.target.value as PublishJobStatus | 'all')}>
              {publishJobStatusOptions.map((option) => <MenuItem key={option.value} value={option.value}>{option.label}</MenuItem>)}
            </Select>
          </FormControl>
        </Stack>
      </Stack>

      {(error || run.error) && <Alert severity="warning">{error || run.error}</Alert>}
      {loading ? (
        <Stack direction="row" spacing={1} alignItems="center" sx={{ minHeight: 96 }}><CircularProgress size={20} /><Typography color="text.secondary">正在加载账号发布任务</Typography></Stack>
      ) : page.items.length === 0 ? (
        <Box sx={{ minHeight: 96, display: 'flex', alignItems: 'center', px: 2, border: '1px dashed', borderColor: 'divider', borderRadius: 1 }}>
          <Typography color="text.secondary">当前筛选下没有发布任务</Typography>
        </Box>
      ) : (
        <TableContainer sx={{ overflowX: 'auto' }}>
          <Table sx={{ minWidth: 840 }}>
            <TableHead>
              <TableRow><TableCell>内容</TableCell><TableCell>账号</TableCell><TableCell>状态</TableCell><TableCell>计划时间</TableCell><TableCell>最近执行</TableCell><TableCell align="right">操作</TableCell></TableRow>
            </TableHead>
            <TableBody>
              {page.items.map((item) => {
                const externalUrl = item.job.externalUrl || item.latestResult?.externalUrl;
                return (
                  <TableRow key={item.job.id} hover>
                    <TableCell sx={{ minWidth: 220 }}>
                      <Typography fontWeight={700}>{item.variant?.title || item.content?.title || item.job.contentId || '未命名内容'}</Typography>
                      <Typography variant="body2" color="text.secondary">{item.schedule?.name || '立即发布'}</Typography>
                    </TableCell>
                    <TableCell>{accounts.find((account) => account.id === item.job.mediaAccountId)?.name || item.job.mediaAccountId}</TableCell>
                    <TableCell><Chip size="small" label={publishJobStatusLabel(item.job.status)} color={publishJobStatusColor(item.job.status)} /></TableCell>
                    <TableCell>{new Date(item.job.scheduledAt).toLocaleString('zh-CN')}</TableCell>
                    <TableCell>{item.latestRun ? `#${item.latestRun.attempt} · ${item.latestRun.status}` : '-'}</TableCell>
                    <TableCell align="right">
                      <Stack direction="row" spacing={0.5} justifyContent="flex-end">
                        {item.job.status === 'succeeded' && externalUrl && (
                          <Button size="small" component="a" href={externalUrl} target="_blank" rel="noreferrer" startIcon={<OpenInNewIcon />}>打开</Button>
                        )}
                        <Button size="small" startIcon={<VisibilityOutlinedIcon />} onClick={() => { setSelected(item); setActionError(null); }}>详情</Button>
                      </Stack>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </TableContainer>
      )}
      {page.hasMore && (
        <Button variant="outlined" onClick={() => void load(page.nextCursor, true)} disabled={loadingMore} sx={{ alignSelf: 'center' }}>
          {loadingMore ? '加载中' : '加载更多'}
        </Button>
      )}

      <PublishJobDetailDrawer
        item={selected}
        open={Boolean(selected)}
        actionLoading={actionLoading || run.loading}
        actionError={actionError || run.error}
        packageInvalid={Boolean(selected && packageInvalidJobId === selected.job.id)}
        liveRun={run.response}
        onClose={() => setSelected(null)}
        onRetry={() => void retry()}
        onConfirm={(externalUrl) => void confirm(externalUrl)}
        onPrepare={() => selected && onPreparePublish(selected.job.contentId, selected.job.mediaAccountId)}
        onObserve={() => selected?.latestRun && void run.observe(selected.latestRun.id)}
      />
    </Stack>
  );
}
