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
import VisibilityOutlinedIcon from '@mui/icons-material/VisibilityOutlined';
import {
  fetchMatrixAlert,
  fetchMatrixAlertEvents,
  fetchMatrixAlerts,
  fetchMediaAccountWorkspaceMembers,
  mutateMatrixAlert,
} from '../../../api';
import type {
  MatrixAlert,
  MatrixAlertEvent,
  MatrixAlertPage,
  MatrixAlertRuleType,
  MatrixAlertSeverity,
  MatrixAlertStatus,
  MediaAccount,
  WorkspaceMember,
} from '../../../types';
import { MatrixAlertDetailDrawer } from './MatrixAlertDetailDrawer';
import {
  canOperateMatrixAlerts,
  matrixAlertRuleLabel,
  matrixAlertRuleOptions,
  matrixAlertSeverityColor,
  matrixAlertSeverityLabel,
  matrixAlertStatusLabel,
} from './matrixAlertModel';

const emptyPage: MatrixAlertPage = { items: [], summary: { total: 0, open: 0, acknowledged: 0, resolved: 0, critical: 0 }, hasMore: false };

export function MatrixAlertsPanel({
  token,
  workspaceId,
  currentUserId,
  accounts,
  onOpenPublishRecovery,
}: {
  token: string;
  workspaceId: string;
  currentUserId: string;
  accounts: MediaAccount[];
  onOpenPublishRecovery: (accountId: string) => void;
}) {
  const [status, setStatus] = useState<MatrixAlertStatus | ''>('open');
  const [severity, setSeverity] = useState<MatrixAlertSeverity | ''>('');
  const [ruleType, setRuleType] = useState<MatrixAlertRuleType | ''>('');
  const [accountId, setAccountId] = useState('');
  const [page, setPage] = useState<MatrixAlertPage>(emptyPage);
  const [members, setMembers] = useState<WorkspaceMember[]>([]);
  const [selected, setSelected] = useState<MatrixAlert | null>(null);
  const [events, setEvents] = useState<MatrixAlertEvent[]>([]);
  const [loading, setLoading] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [actionLoading, setActionLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  const load = useCallback(async (cursor = '', append = false) => {
    if (append) setLoadingMore(true);
    else setLoading(true);
    setError(null);
    try {
      const response = await fetchMatrixAlerts(token, workspaceId, {
        status: status || undefined,
        severity: severity || undefined,
        ruleType: ruleType || undefined,
        accountId: accountId || undefined,
        limit: 20,
        cursor: cursor || undefined,
      });
      setPage((current) => append ? { ...response, items: [...current.items, ...response.items] } : response);
    } catch (err) {
      setError(err instanceof Error ? err.message : '告警列表加载失败');
    } finally {
      setLoading(false);
      setLoadingMore(false);
    }
  }, [accountId, ruleType, severity, status, token, workspaceId]);

  useEffect(() => { void load(); }, [load]);
  useEffect(() => {
    void fetchMediaAccountWorkspaceMembers(token, workspaceId).then(setMembers).catch((err) => setError(err instanceof Error ? err.message : '工作区成员加载失败'));
  }, [token, workspaceId]);

  const openDetail = async (item: MatrixAlert) => {
    setSelected(item);
    setEvents([]);
    setActionError(null);
    try {
      const [detail, history] = await Promise.all([
        fetchMatrixAlert(token, workspaceId, item.id),
        fetchMatrixAlertEvents(token, workspaceId, item.id),
      ]);
      setSelected(detail);
      setEvents(history);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : '告警详情加载失败');
    }
  };

  const mutate = async (action: 'acknowledge' | 'assign' | 'resolve', assigneeUserId?: string) => {
    if (!selected) return;
    setActionLoading(true);
    setActionError(null);
    try {
      const updated = await mutateMatrixAlert(token, workspaceId, selected.id, action, {
        expectedVersion: selected.version,
        assigneeUserId,
      });
      setSelected(updated);
      const history = await fetchMatrixAlertEvents(token, workspaceId, selected.id);
      setEvents(history);
      await load();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : '告警操作失败');
    } finally {
      setActionLoading(false);
    }
  };

  const currentRole = members.find((member) => member.userId === currentUserId)?.role;
  const canMutate = canOperateMatrixAlerts(currentRole);
  const summaryItems = [
    ['待处理', page.summary.open, page.summary.open > 0 ? 'warning' : 'default'],
    ['严重', page.summary.critical, page.summary.critical > 0 ? 'error' : 'default'],
    ['已确认', page.summary.acknowledged, 'info'],
    ['已解决', page.summary.resolved, 'success'],
  ] as const;

  return (
    <Stack spacing={2}>
      <Stack direction={{ xs: 'column', lg: 'row' }} spacing={1.5} justifyContent="space-between" alignItems={{ xs: 'stretch', lg: 'center' }}>
        <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
          {summaryItems.map(([label, value, color]) => <Chip key={label} label={`${label} ${value}`} color={color} variant="outlined" />)}
        </Stack>
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} flexWrap="wrap" useFlexGap>
          <FormControl size="small" sx={{ minWidth: 130 }}><InputLabel>状态</InputLabel><Select label="状态" value={status} onChange={(event) => setStatus(event.target.value as MatrixAlertStatus | '')}><MenuItem value="">全部状态</MenuItem><MenuItem value="open">待处理</MenuItem><MenuItem value="acknowledged">已确认</MenuItem><MenuItem value="resolved">已解决</MenuItem></Select></FormControl>
          <FormControl size="small" sx={{ minWidth: 130 }}><InputLabel>级别</InputLabel><Select label="级别" value={severity} onChange={(event) => setSeverity(event.target.value as MatrixAlertSeverity | '')}><MenuItem value="">全部级别</MenuItem><MenuItem value="critical">严重</MenuItem><MenuItem value="warning">警告</MenuItem><MenuItem value="info">提示</MenuItem></Select></FormControl>
          <FormControl size="small" sx={{ minWidth: 150 }}><InputLabel>规则</InputLabel><Select label="规则" value={ruleType} onChange={(event) => setRuleType(event.target.value as MatrixAlertRuleType | '')}>{matrixAlertRuleOptions.map((option) => <MenuItem key={option.value || 'all'} value={option.value}>{option.label}</MenuItem>)}</Select></FormControl>
          <FormControl size="small" sx={{ minWidth: 170 }}><InputLabel>账号</InputLabel><Select label="账号" value={accountId} onChange={(event) => setAccountId(String(event.target.value))}><MenuItem value="">全部账号</MenuItem>{accounts.map((account) => <MenuItem key={account.id} value={account.id}>{account.name}</MenuItem>)}</Select></FormControl>
        </Stack>
      </Stack>
      {error && <Alert severity="warning">{error}</Alert>}
      {loading ? (
        <Stack direction="row" spacing={1} alignItems="center" sx={{ minHeight: 96 }}><CircularProgress size={20} /><Typography color="text.secondary">正在加载矩阵告警</Typography></Stack>
      ) : page.items.length === 0 ? (
        <Box sx={{ minHeight: 96, display: 'flex', alignItems: 'center', px: 2, border: '1px dashed', borderColor: 'divider', borderRadius: 1 }}><Typography color="text.secondary">当前筛选下没有告警</Typography></Box>
      ) : (
        <TableContainer sx={{ overflowX: 'auto' }}>
          <Table sx={{ minWidth: 860 }}>
            <TableHead><TableRow><TableCell>告警</TableCell><TableCell>账号</TableCell><TableCell>规则</TableCell><TableCell>状态</TableCell><TableCell>最近发现</TableCell><TableCell align="right">操作</TableCell></TableRow></TableHead>
            <TableBody>{page.items.map((item) => (
              <TableRow key={item.id} hover>
                <TableCell sx={{ minWidth: 240 }}><Stack direction="row" spacing={1} alignItems="flex-start"><Chip size="small" label={matrixAlertSeverityLabel(item.severity)} color={matrixAlertSeverityColor(item.severity)} /><Box><Typography fontWeight={700}>{item.title}</Typography><Typography variant="body2" color="text.secondary">发生 {item.occurrenceCount} 次</Typography></Box></Stack></TableCell>
                <TableCell>{accounts.find((account) => account.id === item.mediaAccountId)?.name || item.mediaAccountId || '-'}</TableCell>
                <TableCell>{matrixAlertRuleLabel(item.ruleType)}</TableCell>
                <TableCell><Chip size="small" label={matrixAlertStatusLabel(item.status)} variant="outlined" /></TableCell>
                <TableCell>{new Date(item.lastObservedAt).toLocaleString('zh-CN')}</TableCell>
                <TableCell align="right"><Button size="small" startIcon={<VisibilityOutlinedIcon />} onClick={() => void openDetail(item)}>详情</Button></TableCell>
              </TableRow>
            ))}</TableBody>
          </Table>
        </TableContainer>
      )}
      {page.hasMore && <Button variant="outlined" disabled={loadingMore} onClick={() => void load(page.nextCursor, true)} sx={{ alignSelf: 'center' }}>{loadingMore ? '加载中' : '加载更多'}</Button>}
      <MatrixAlertDetailDrawer
        alert={selected}
        events={events}
        members={members}
        canMutate={canMutate}
        loading={actionLoading}
        error={actionError}
        onClose={() => setSelected(null)}
        onAcknowledge={() => void mutate('acknowledge')}
        onAssign={(userId) => void mutate('assign', userId)}
        onResolve={() => void mutate('resolve')}
        onOpenPublishRecovery={() => { if (selected) onOpenPublishRecovery(selected.mediaAccountId); }}
      />
    </Stack>
  );
}
