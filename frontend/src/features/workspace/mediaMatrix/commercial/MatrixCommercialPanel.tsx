import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Alert, Box, Button, Chip, CircularProgress, FormControl, Grid, InputLabel, MenuItem, Select, Stack,
  Table, TableBody, TableCell, TableContainer, TableHead, TableRow, TextField, Typography,
} from '@mui/material';
import AddOutlinedIcon from '@mui/icons-material/AddOutlined';
import AutorenewIcon from '@mui/icons-material/Autorenew';
import UndoOutlinedIcon from '@mui/icons-material/UndoOutlined';
import type { MediaAccount } from '../../../../types';
import { createCommercialEvent, fetchCommercialEvents, fetchCommercialSummary, fetchCommercialWorkspaceRole, fetchCreatorCommercialEvidence, reverseCommercialEvent } from './api';
import { canMutateCommercial, commercialCategories, commercialWindow, formatCommercialMoney, parseMoneyMinor, recognitionLabel, roiReasonLabel, roiStatusLabel } from './model';
import type { CommercialEvent, CommercialEventKind, CommercialRecognition, CommercialSummary, CreatorCommercialEvidence } from './types';

export function MatrixCommercialPanel({ token, workspaceId, currentUserId, accounts }: { token: string; workspaceId: string; currentUserId: string; accounts: MediaAccount[] }) {
  const [rangeDays, setRangeDays] = useState(30);
  const [window, setWindow] = useState(() => commercialWindow(30));
  const [currency, setCurrency] = useState('');
  const [accountId, setAccountId] = useState('');
  const [summary, setSummary] = useState<CommercialSummary | null>(null);
  const [events, setEvents] = useState<CommercialEvent[]>([]);
  const [creatorEvidence, setCreatorEvidence] = useState<CreatorCommercialEvidence[]>([]);
  const [role, setRole] = useState('');
  const [category, setCategory] = useState('commerce_revenue');
  const [kind, setKind] = useState<CommercialEventKind>('revenue');
  const [recognition, setRecognition] = useState<CommercialRecognition>('realized');
  const [amount, setAmount] = useState('');
  const [eventCurrency, setEventCurrency] = useState('CNY');
  const [eventAccountId, setEventAccountId] = useState('');
  const [loading, setLoading] = useState(false);
  const [acting, setActing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const query = useMemo(() => ({ ...window, ...(currency ? { currency } : {}), ...(accountId ? { accountId } : {}) }), [accountId, currency, window]);
  const canMutate = canMutateCommercial(role);

  const load = useCallback(async () => {
    setLoading(true); setError(null);
    try {
      const [nextSummary, nextEvents, evidence, currentRole] = await Promise.all([
        fetchCommercialSummary(token, workspaceId, query), fetchCommercialEvents(token, workspaceId, query),
        fetchCreatorCommercialEvidence(token, workspaceId), fetchCommercialWorkspaceRole(token, workspaceId, currentUserId),
      ]);
      setSummary(nextSummary); setEvents(nextEvents); setCreatorEvidence(evidence); setRole(currentRole);
    } catch (err) { setError(err instanceof Error ? err.message : '商业数据加载失败'); }
    finally { setLoading(false); }
  }, [currentUserId, query, token, workspaceId]);

  useEffect(() => { void load(); }, [load]);

  const chooseCategory = (value: string) => {
    setCategory(value);
    const option = commercialCategories.find((item) => item.value === value);
    if (option) { setKind(option.kind); setRecognition(option.recognition ?? (option.kind === 'proxy' ? 'proxy' : 'realized')); }
  };

  const submit = async () => {
    const amountMinor = parseMoneyMinor(amount);
    if (!amountMinor) { setError('金额格式无效'); return; }
    setActing(true); setError(null);
    try {
      await createCommercialEvent(token, workspaceId, {
        kind, category, amountMinor, currency: eventCurrency, recognition, occurredAt: new Date().toISOString(),
        factStatus: 'confirmed', factConfidence: 0.9,
        links: eventAccountId ? [{ linkRole: 'lineage', relationship: 'operator_asserted', attributionConfidence: 0.9, targetType: 'media_account', targetId: eventAccountId }] : [],
      }, `commercial:${Date.now()}:${Math.random().toString(36).slice(2)}`);
      setAmount(''); await load();
    } catch (err) { setError(err instanceof Error ? err.message : '商业事件保存失败'); }
    finally { setActing(false); }
  };

  const reverse = async (eventId: string) => {
    setActing(true); setError(null);
    try { await reverseCommercialEvent(token, workspaceId, eventId, `commercial-reversal:${eventId}:${Date.now()}`); await load(); }
    catch (err) { setError(err instanceof Error ? err.message : '商业事件冲正失败'); }
    finally { setActing(false); }
  };

  return (
    <Stack spacing={2.5}>
      <Stack direction={{ xs: 'column', lg: 'row' }} spacing={1} justifyContent="space-between" alignItems={{ xs: 'stretch', lg: 'center' }}>
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
          <FormControl size="small" sx={{ minWidth: 120 }}><InputLabel>时间范围</InputLabel><Select label="时间范围" value={rangeDays} onChange={(event) => { const days = Number(event.target.value); setRangeDays(days); setWindow(commercialWindow(days)); }}><MenuItem value={7}>近 7 天</MenuItem><MenuItem value={30}>近 30 天</MenuItem><MenuItem value={90}>近 90 天</MenuItem></Select></FormControl>
          <FormControl size="small" sx={{ minWidth: 120 }}><InputLabel>币种</InputLabel><Select label="币种" value={currency} onChange={(event) => setCurrency(String(event.target.value))}><MenuItem value="">全部币种</MenuItem><MenuItem value="CNY">CNY</MenuItem><MenuItem value="USD">USD</MenuItem></Select></FormControl>
          <FormControl size="small" sx={{ minWidth: 170 }}><InputLabel>归因账号</InputLabel><Select label="归因账号" value={accountId} onChange={(event) => setAccountId(String(event.target.value))}><MenuItem value="">全部账号</MenuItem>{accounts.map((item) => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}</Select></FormControl>
        </Stack>
        <Button variant="outlined" startIcon={<AutorenewIcon />} onClick={() => { setWindow(commercialWindow(rangeDays)); }} disabled={loading}>刷新</Button>
      </Stack>
      {error && <Alert severity="warning">{error}</Alert>}
      {loading ? <Stack direction="row" spacing={1} alignItems="center" sx={{ minHeight: 96 }}><CircularProgress size={20} /><Typography color="text.secondary">正在加载商业证据</Typography></Stack> : (
        <>
          {summary && summary.currencies.length > 0 ? <Grid container spacing={1.5}>{summary.currencies.map((item) => (
            <Grid key={item.currency} size={{ xs: 12, md: 6, xl: 4 }}><Box sx={{ border: 1, borderColor: 'divider', borderRadius: 1, p: 1.5, height: '100%' }}><Stack spacing={1}>
              <Stack direction="row" justifyContent="space-between" spacing={1}><Typography fontWeight={800}>{item.currency}</Typography><Chip size="small" label={roiStatusLabel(item.roi)} color={item.roi.status === 'comparable' ? 'success' : 'warning'} /></Stack>
              <Typography variant="h5">{formatCommercialMoney(item.realized.netMinor, item.currency)}</Typography>
              <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap><Chip size="small" variant="outlined" label={`收入 ${formatCommercialMoney(item.realized.revenueMinor, item.currency)}`} /><Chip size="small" variant="outlined" label={`成本 ${formatCommercialMoney(item.realized.costMinor, item.currency)}`} /><Chip size="small" variant="outlined" label={`计划 ${formatCommercialMoney(item.planned.revenueMinor - item.planned.costMinor, item.currency)}`} /><Chip size="small" variant="outlined" label={`应计 ${formatCommercialMoney(item.accrued.revenueMinor - item.accrued.costMinor, item.currency)}`} /><Chip size="small" variant="outlined" label={`代理值 ${formatCommercialMoney(item.proxy.proxyMinor, item.currency)}`} /></Stack>
              {item.roi.reasons.length > 0 && <Typography variant="caption" color="text.secondary">{item.roi.reasons.map(roiReasonLabel).join('；')}</Typography>}
              <Typography variant="caption" color="text.secondary">{item.attributionCoverage.explicitlyAttributedCount}/{item.attributionCoverage.eventCount} 条显式归因</Typography>
            </Stack></Box></Grid>
          ))}</Grid> : <Alert severity="info">当前范围暂无商业事件</Alert>}

          <Box sx={{ borderTop: 1, borderColor: 'divider', pt: 2 }}><Stack spacing={1.5}>
            <Typography variant="subtitle1" fontWeight={800}>登记商业事件</Typography>
            {!canMutate && role && <Alert severity="info">当前角色可查看商业数据，登记与冲正由工作区管理员处理。</Alert>}
            <Grid container spacing={1}>
              <Grid size={{ xs: 12, sm: 6, lg: 2.4 }}><FormControl fullWidth size="small"><InputLabel>类型</InputLabel><Select label="类型" value={category} onChange={(event) => chooseCategory(String(event.target.value))}>{commercialCategories.map((item) => <MenuItem key={item.value} value={item.value}>{item.label}</MenuItem>)}</Select></FormControl></Grid>
              {category === 'operator_adjustment' && <Grid size={{ xs: 12, sm: 6, lg: 1.6 }}><FormControl fullWidth size="small"><InputLabel>方向</InputLabel><Select label="方向" value={kind} onChange={(event) => setKind(event.target.value as CommercialEventKind)}><MenuItem value="revenue">收入</MenuItem><MenuItem value="cost">成本</MenuItem></Select></FormControl></Grid>}
              <Grid size={{ xs: 12, sm: 6, lg: 1.8 }}><TextField fullWidth size="small" label="金额" value={amount} onChange={(event) => setAmount(event.target.value)} inputMode="decimal" /></Grid>
              <Grid size={{ xs: 12, sm: 6, lg: 1.5 }}><FormControl fullWidth size="small"><InputLabel>币种</InputLabel><Select label="币种" value={eventCurrency} onChange={(event) => setEventCurrency(String(event.target.value))}><MenuItem value="CNY">CNY</MenuItem><MenuItem value="USD">USD</MenuItem></Select></FormControl></Grid>
              <Grid size={{ xs: 12, sm: 6, lg: 1.8 }}><FormControl fullWidth size="small"><InputLabel>确认口径</InputLabel><Select label="确认口径" value={recognition} disabled={kind === 'proxy'} onChange={(event) => setRecognition(event.target.value as CommercialRecognition)}><MenuItem value="planned">计划</MenuItem><MenuItem value="accrued">应计</MenuItem><MenuItem value="realized">已实现</MenuItem>{kind === 'proxy' && <MenuItem value="proxy">价值代理</MenuItem>}</Select></FormControl></Grid>
              <Grid size={{ xs: 12, sm: 6, lg: 2.2 }}><FormControl fullWidth size="small"><InputLabel>归因账号</InputLabel><Select label="归因账号" value={eventAccountId} onChange={(event) => setEventAccountId(String(event.target.value))}><MenuItem value="">未分配</MenuItem>{accounts.map((item) => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}</Select></FormControl></Grid>
              <Grid size={{ xs: 12, lg: 'auto' }}><Button fullWidth variant="contained" startIcon={<AddOutlinedIcon />} onClick={() => void submit()} disabled={!canMutate || acting || !amount}>登记</Button></Grid>
            </Grid>
          </Stack></Box>

          <Box sx={{ borderTop: 1, borderColor: 'divider', pt: 2 }}><Typography variant="subtitle1" fontWeight={800} sx={{ mb: 1 }}>事件账本</Typography><TableContainer sx={{ overflowX: 'auto' }}><Table size="small" sx={{ minWidth: 940 }}><TableHead><TableRow><TableCell>时间</TableCell><TableCell>类型</TableCell><TableCell>确认口径</TableCell><TableCell>金额</TableCell><TableCell>事实 / 归因置信度</TableCell><TableCell>来源</TableCell><TableCell align="right">操作</TableCell></TableRow></TableHead><TableBody>{events.map((item) => <TableRow key={item.id}><TableCell>{new Date(item.occurredAt).toLocaleString('zh-CN')}</TableCell><TableCell>{commercialCategories.find((categoryItem) => categoryItem.value === item.category)?.label ?? item.category}</TableCell><TableCell><Chip size="small" label={recognitionLabel(item.recognition)} color={item.recognition === 'realized' ? 'success' : 'default'} /></TableCell><TableCell>{item.effect === 'decrease' ? '-' : ''}{formatCommercialMoney(item.amountMinor, item.currency)}</TableCell><TableCell>{Math.round(item.factConfidence * 100)}% / {item.links.length ? `${Math.round(Math.max(...item.links.map((link) => link.attributionConfidence)) * 100)}%` : '-'}</TableCell><TableCell>{item.sourceType}</TableCell><TableCell align="right"><Button size="small" color="inherit" startIcon={<UndoOutlinedIcon />} onClick={() => void reverse(item.id)} disabled={!canMutate || acting || item.sourceType === 'correction'}>冲正</Button></TableCell></TableRow>)}</TableBody></Table></TableContainer>{events.length === 0 && <Typography color="text.secondary" sx={{ py: 2 }}>当前筛选暂无事件</Typography>}</Box>

          <Box sx={{ borderTop: 1, borderColor: 'divider', pt: 2 }}><Typography variant="subtitle1" fontWeight={800} sx={{ mb: 1 }}>达人商业证据</Typography><TableContainer sx={{ overflowX: 'auto' }}><Table size="small" sx={{ minWidth: 820 }}><TableHead><TableRow><TableCell>订单</TableCell><TableCell>交付 / 发布证明</TableCell><TableCell>结算</TableCell><TableCell>确认口径</TableCell><TableCell>金额</TableCell></TableRow></TableHead><TableBody>{creatorEvidence.map((item) => <TableRow key={item.orderId}><TableCell>{item.orderId}<Typography variant="caption" display="block" color="text.secondary">{item.orderStatus}</Typography></TableCell><TableCell>{item.deliverableCount} / {item.publicationProofCount}</TableCell><TableCell>{item.settlementStatus || '未结算'}</TableCell><TableCell><Chip size="small" label={recognitionLabel(item.recognition)} color={item.paymentConfirmed ? 'success' : item.recognition === 'accrued' ? 'warning' : 'default'} /></TableCell><TableCell>{formatCommercialMoney(item.amountMinor, item.currency)}</TableCell></TableRow>)}</TableBody></Table></TableContainer>{creatorEvidence.length === 0 && <Typography color="text.secondary" sx={{ py: 2 }}>暂无达人订单证据</Typography>}</Box>
        </>
      )}
    </Stack>
  );
}
