import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Alert, Box, Button, Chip, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle,
  FormControl, InputLabel, MenuItem, Select, Stack, Table, TableBody, TableCell, TableContainer,
  TableHead, TableRow, TextField, Typography,
} from '@mui/material';
import AddIcon from '@mui/icons-material/Add';
import AutorenewIcon from '@mui/icons-material/Autorenew';
import CompareArrowsIcon from '@mui/icons-material/CompareArrows';
import ContentCopyIcon from '@mui/icons-material/ContentCopy';
import UploadFileIcon from '@mui/icons-material/UploadFile';
import {
  compareMatrixIntelligenceObservations, createMatrixIntelligenceTarget, createMatrixIntelligenceWatchlist,
  fetchMatrixIntelligenceInsights, fetchMatrixIntelligenceObservations, fetchMatrixIntelligenceRuns,
  fetchMatrixIntelligenceTargets, fetchMatrixIntelligenceWatchlists, fetchMediaAccountWorkspaceMembers,
  importMatrixIntelligenceObservations,
} from '../../../api';
import type {
  MatrixIntelligenceConfidence, MatrixIntelligenceInsight, MatrixIntelligenceObservation,
  MatrixIntelligenceRun, MatrixIntelligenceTarget, MatrixIntelligenceWatchlist, MatrixIntelligenceWatchType,
  MediaPlatform,
} from '../../../types';
import { canOperateMatrixReports } from './matrixAnalysisModel';
import {
  matrixIntelligenceFreshnessLabel, matrixIntelligenceInsightStatus, matrixIntelligenceReasonLabel,
  matrixIntelligenceWatchTypeLabel, matrixIntelligenceWatchTypes,
} from './matrixIntelligenceModel';

type DialogName = 'watchlist' | 'target' | 'import' | null;

function displayDate(value: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? '-' : date.toLocaleString('zh-CN', { hour12: false });
}

function newKey(prefix: string) {
  return `${prefix}:${Date.now()}:${Math.random().toString(36).slice(2, 8)}`;
}

export function MatrixIntelligencePanel({ token, workspaceId, currentUserId, platforms }: {
  token: string;
  workspaceId: string;
  currentUserId: string;
  platforms: MediaPlatform[];
}) {
  const [watchlists, setWatchlists] = useState<MatrixIntelligenceWatchlist[]>([]);
  const [targets, setTargets] = useState<MatrixIntelligenceTarget[]>([]);
  const [runs, setRuns] = useState<MatrixIntelligenceRun[]>([]);
  const [observations, setObservations] = useState<MatrixIntelligenceObservation[]>([]);
  const [insights, setInsights] = useState<MatrixIntelligenceInsight[]>([]);
  const [selectedWatchlistId, setSelectedWatchlistId] = useState('');
  const [watchTypeFilter, setWatchTypeFilter] = useState<MatrixIntelligenceWatchType | ''>('');
  const [currentRole, setCurrentRole] = useState('');
  const [loading, setLoading] = useState(false);
  const [acting, setActing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [dialog, setDialog] = useState<DialogName>(null);
  const [watchlistName, setWatchlistName] = useState('行业观察');
  const [watchType, setWatchType] = useState<MatrixIntelligenceWatchType>('competitor_account');
  const [targetLabel, setTargetLabel] = useState('');
  const [externalReference, setExternalReference] = useState('');
  const [platformId, setPlatformId] = useState('');
  const [importTargetId, setImportTargetId] = useState('');
  const [metricKey, setMetricKey] = useState('view_count');
  const [metricUnit, setMetricUnit] = useState('count');
  const [metricValue, setMetricValue] = useState('');
  const [aggregation, setAggregation] = useState<'point_in_time' | 'interval' | 'cumulative'>('interval');
  const [rateBasis, setRateBasis] = useState('');
  const [confidence, setConfidence] = useState<MatrixIntelligenceConfidence>('medium');
  const [sourceTitle, setSourceTitle] = useState('');
  const [windowDate, setWindowDate] = useState(() => new Date(Date.now() - 24 * 60 * 60 * 1000).toISOString().slice(0, 10));
  const [leftObservationId, setLeftObservationId] = useState('');
  const [rightObservationId, setRightObservationId] = useState('');

  const canMutate = canOperateMatrixReports(currentRole);
  const selectedWatchlist = watchlists.find((item) => item.id === selectedWatchlistId);
  const visibleWatchlists = watchlists.filter((item) => !watchTypeFilter || item.watchType === watchTypeFilter);
  const visibleTargets = targets.filter((item) => !selectedWatchlistId || item.watchlistId === selectedWatchlistId);
  const visibleRuns = runs.filter((item) => !selectedWatchlistId || item.watchlistId === selectedWatchlistId);
  const visibleObservations = observations.filter((item) => !selectedWatchlistId || item.watchlistId === selectedWatchlistId);
  const visibleObservationIds = new Set(visibleObservations.map((item) => item.id));
  const visibleInsights = insights.filter((item) => !selectedWatchlistId || item.evidenceIds.some((id) => visibleObservationIds.has(id)));
  const targetById = useMemo(() => new Map(targets.map((item) => [item.id, item])), [targets]);
  const requiresRateBasis = metricKey.toLowerCase().includes('rate') || metricUnit.toLowerCase() === 'ratio' || metricUnit === '%';

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [watchlistItems, targetItems, runItems, observationItems, insightItems, members] = await Promise.all([
        fetchMatrixIntelligenceWatchlists(token, workspaceId), fetchMatrixIntelligenceTargets(token, workspaceId),
        fetchMatrixIntelligenceRuns(token, workspaceId), fetchMatrixIntelligenceObservations(token, workspaceId),
        fetchMatrixIntelligenceInsights(token, workspaceId), fetchMediaAccountWorkspaceMembers(token, workspaceId),
      ]);
      setWatchlists(watchlistItems); setTargets(targetItems); setRuns(runItems); setObservations(observationItems); setInsights(insightItems);
      setSelectedWatchlistId((current) => current && watchlistItems.some((item) => item.id === current) ? current : watchlistItems[0]?.id ?? '');
      setCurrentRole(members.find((member) => member.userId === currentUserId)?.role ?? '');
    } catch (err) {
      setError(err instanceof Error ? err.message : '矩阵情报加载失败');
    } finally { setLoading(false); }
  }, [currentUserId, token, workspaceId]);

  useEffect(() => { void load(); }, [load]);
  useEffect(() => {
    const compatible = visibleObservations;
    if (!compatible.some((item) => item.id === leftObservationId)) setLeftObservationId(compatible[0]?.id ?? '');
    if (!compatible.some((item) => item.id === rightObservationId)) setRightObservationId(compatible[1]?.id ?? '');
  }, [leftObservationId, rightObservationId, visibleObservations]);

  const runAction = async (action: () => Promise<void>) => {
    setActing(true); setError(null);
    try { await action(); await load(); setDialog(null); }
    catch (err) { setError(err instanceof Error ? err.message : '矩阵情报操作失败'); }
    finally { setActing(false); }
  };

  const createWatchlist = () => runAction(async () => {
    const created = await createMatrixIntelligenceWatchlist(token, workspaceId, { name: watchlistName.trim(), watchType });
    setSelectedWatchlistId(created.id);
  });

  const createTarget = () => runAction(async () => {
    if (!selectedWatchlistId) return;
    await createMatrixIntelligenceTarget(token, workspaceId, selectedWatchlistId, { label: targetLabel.trim(), externalReference: externalReference.trim(), platformId: platformId || undefined });
    setTargetLabel(''); setExternalReference('');
  });

  const importObservation = () => runAction(async () => {
    if (!selectedWatchlistId || !importTargetId) return;
    const value = Number(metricValue); const now = new Date(); const from = new Date(`${windowDate}T00:00:00.000Z`); const to = new Date(from.getTime() + 24 * 60 * 60 * 1000);
    const key = newKey('matrix-intelligence-import');
    await importMatrixIntelligenceObservations(token, workspaceId, {
      watchlistId: selectedWatchlistId, source: 'matrix_manual_entry', captureMethod: 'manual_import', observations: [{
        targetId: importTargetId, platformId: targetById.get(importTargetId)?.platformId, metricKey: metricKey.trim(), metricUnit: metricUnit.trim(), metricValue: value,
        aggregationSemantics: aggregation, engagementRateBasis: rateBasis.trim() || undefined, windowFrom: from.toISOString(), windowTo: to.toISOString(), observedAt: now.toISOString(),
        dedupeKey: key, confidence, evidence: sourceTitle.trim() ? { title: sourceTitle.trim() } : {},
      }],
    }, key);
    setMetricValue(''); setSourceTitle('');
  });

  const compare = () => runAction(async () => {
    await compareMatrixIntelligenceObservations(token, workspaceId, leftObservationId, rightObservationId);
  });

  const copyInsightReference = async (insightId: string) => {
    try { await navigator.clipboard.writeText(insightId); }
    catch { setError('洞察引用复制失败'); }
  };

  return (
    <Stack spacing={2}>
      <Stack direction={{ xs: 'column', lg: 'row' }} spacing={1} justifyContent="space-between" alignItems={{ xs: 'stretch', lg: 'center' }}>
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
          <FormControl size="small" sx={{ minWidth: 150 }}><InputLabel>观察类型</InputLabel><Select label="观察类型" value={watchTypeFilter} onChange={(event) => { const value = event.target.value as MatrixIntelligenceWatchType | ''; setWatchTypeFilter(value); setSelectedWatchlistId(watchlists.find((item) => !value || item.watchType === value)?.id ?? ''); }}><MenuItem value="">全部类型</MenuItem>{matrixIntelligenceWatchTypes.map((item) => <MenuItem key={item.value} value={item.value}>{item.label}</MenuItem>)}</Select></FormControl>
          <FormControl size="small" sx={{ minWidth: 200 }}><InputLabel>观察清单</InputLabel><Select label="观察清单" value={selectedWatchlistId} onChange={(event) => setSelectedWatchlistId(String(event.target.value))}><MenuItem value="">全部清单</MenuItem>{visibleWatchlists.map((item) => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}</Select></FormControl>
        </Stack>
        <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
          <Button startIcon={<AutorenewIcon />} variant="outlined" onClick={() => void load()} disabled={loading}>刷新</Button>
          <Button startIcon={<AddIcon />} variant="outlined" onClick={() => setDialog('watchlist')} disabled={!canMutate}>新建清单</Button>
          <Button startIcon={<AddIcon />} variant="outlined" onClick={() => setDialog('target')} disabled={!canMutate || !selectedWatchlist}>添加目标</Button>
          <Button startIcon={<UploadFileIcon />} variant="contained" onClick={() => { setImportTargetId(visibleTargets[0]?.id ?? ''); setDialog('import'); }} disabled={!canMutate || visibleTargets.length === 0}>录入观察</Button>
        </Stack>
      </Stack>
      {error && <Alert severity="warning">{error}</Alert>}
      {loading ? <Stack direction="row" spacing={1} alignItems="center" sx={{ minHeight: 96 }}><CircularProgress size={20} /><Typography color="text.secondary">正在加载矩阵情报</Typography></Stack> : (
        <>
          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
            <Chip label={`清单 ${visibleWatchlists.length}`} variant="outlined" /><Chip label={`目标 ${visibleTargets.length}`} variant="outlined" />
            <Chip label={`观察 ${visibleObservations.length}`} variant="outlined" /><Chip label={`可比洞察 ${visibleInsights.filter((item) => item.comparisonEligible).length}`} color="success" variant="outlined" />
            {visibleRuns[0] && <Chip label={`最近采集 ${displayDate(visibleRuns[0].finishedAt)}`} color={visibleRuns[0].status === 'succeeded' ? 'success' : 'warning'} variant="outlined" />}
          </Stack>

          <Box sx={{ borderTop: 1, borderColor: 'divider', pt: 2 }}>
            <Stack direction={{ xs: 'column', lg: 'row' }} spacing={1} alignItems={{ xs: 'stretch', lg: 'center' }}>
              <Typography variant="subtitle1" fontWeight={800} sx={{ minWidth: 110 }}>证据对比</Typography>
              <FormControl size="small" sx={{ minWidth: 260, flex: 1 }}><InputLabel>观察 A</InputLabel><Select label="观察 A" value={leftObservationId} onChange={(event) => setLeftObservationId(String(event.target.value))}>{visibleObservations.map((item) => <MenuItem key={item.id} value={item.id}>{targetById.get(item.targetId)?.label ?? item.targetId} · {item.metricKey} {item.metricValue}</MenuItem>)}</Select></FormControl>
              <FormControl size="small" sx={{ minWidth: 260, flex: 1 }}><InputLabel>观察 B</InputLabel><Select label="观察 B" value={rightObservationId} onChange={(event) => setRightObservationId(String(event.target.value))}>{visibleObservations.map((item) => <MenuItem key={item.id} value={item.id}>{targetById.get(item.targetId)?.label ?? item.targetId} · {item.metricKey} {item.metricValue}</MenuItem>)}</Select></FormControl>
              <Button startIcon={<CompareArrowsIcon />} variant="outlined" onClick={() => void compare()} disabled={!canMutate || acting || !leftObservationId || !rightObservationId || leftObservationId === rightObservationId}>生成洞察</Button>
            </Stack>
          </Box>

          <TableContainer sx={{ overflowX: 'auto' }}><Table size="small" sx={{ minWidth: 920 }}>
            <TableHead><TableRow><TableCell>对象 / 指标</TableCell><TableCell>数值</TableCell><TableCell>口径</TableCell><TableCell>窗口</TableCell><TableCell>新鲜度</TableCell><TableCell>可信度</TableCell><TableCell>来源</TableCell></TableRow></TableHead>
            <TableBody>{visibleObservations.map((item) => <TableRow key={item.id} hover><TableCell><Typography fontWeight={700}>{targetById.get(item.targetId)?.label ?? item.targetId}</Typography><Typography variant="body2" color="text.secondary">{item.metricKey}</Typography></TableCell><TableCell>{item.metricValue} {item.metricUnit}</TableCell><TableCell>{item.aggregationSemantics}{item.engagementRateBasis ? ` / ${item.engagementRateBasis}` : ''}</TableCell><TableCell>{displayDate(item.windowFrom)}<br />{displayDate(item.windowTo)}</TableCell><TableCell><Chip size="small" label={matrixIntelligenceFreshnessLabel(item.freshness)} color={item.freshness === 'fresh' ? 'success' : 'warning'} /></TableCell><TableCell>{item.confidence}</TableCell><TableCell>{item.source}</TableCell></TableRow>)}</TableBody>
          </Table></TableContainer>
          {visibleObservations.length === 0 && <Alert severity="info">当前清单还没有外部观察记录</Alert>}

          <Stack spacing={1}>
            <Typography variant="subtitle1" fontWeight={800}>机会洞察</Typography>
            {visibleInsights.map((item) => { const status = matrixIntelligenceInsightStatus(item); return <Box key={item.id} sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.5 }}><Stack direction={{ xs: 'column', md: 'row' }} spacing={1} justifyContent="space-between"><Box><Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap><Chip size="small" label={matrixIntelligenceWatchTypeLabel(item.insightType)} variant="outlined" /><Chip size="small" label={status.label} color={status.tone} /></Stack><Typography fontWeight={800} sx={{ mt: 1 }}>{item.summary}</Typography>{item.comparisonReasons.length > 0 && <Typography variant="body2" color="text.secondary">{item.comparisonReasons.map(matrixIntelligenceReasonLabel).join(' · ')}</Typography>}</Box><Button size="small" startIcon={<ContentCopyIcon />} onClick={() => void copyInsightReference(item.handoffReference.insightId)}>复制引用</Button></Stack></Box>; })}
            {visibleInsights.length === 0 && <Alert severity="info">完成两条同口径观察后可生成机会洞察</Alert>}
          </Stack>
        </>
      )}

      <Dialog open={dialog === 'watchlist'} onClose={() => setDialog(null)} fullWidth maxWidth="sm"><DialogTitle>新建观察清单</DialogTitle><DialogContent><Stack spacing={2} sx={{ pt: 1 }}><TextField label="清单名称" value={watchlistName} onChange={(event) => setWatchlistName(event.target.value)} /><FormControl><InputLabel>观察类型</InputLabel><Select label="观察类型" value={watchType} onChange={(event) => setWatchType(event.target.value as MatrixIntelligenceWatchType)}>{matrixIntelligenceWatchTypes.map((item) => <MenuItem key={item.value} value={item.value}>{item.label}</MenuItem>)}</Select></FormControl></Stack></DialogContent><DialogActions><Button onClick={() => setDialog(null)}>取消</Button><Button variant="contained" onClick={() => void createWatchlist()} disabled={acting || !watchlistName.trim()}>创建</Button></DialogActions></Dialog>
      <Dialog open={dialog === 'target'} onClose={() => setDialog(null)} fullWidth maxWidth="sm"><DialogTitle>添加外部观察目标</DialogTitle><DialogContent><Stack spacing={2} sx={{ pt: 1 }}><TextField label="目标名称" value={targetLabel} onChange={(event) => setTargetLabel(event.target.value)} /><TextField label="外部稳定标识" value={externalReference} onChange={(event) => setExternalReference(event.target.value)} /><FormControl><InputLabel>平台</InputLabel><Select label="平台" value={platformId} onChange={(event) => setPlatformId(String(event.target.value))}><MenuItem value="">跨平台 / 行业</MenuItem>{platforms.filter((item) => item.enabled).map((item) => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}</Select></FormControl></Stack></DialogContent><DialogActions><Button onClick={() => setDialog(null)}>取消</Button><Button variant="contained" onClick={() => void createTarget()} disabled={acting || !targetLabel.trim() || !externalReference.trim()}>添加</Button></DialogActions></Dialog>
      <Dialog open={dialog === 'import'} onClose={() => setDialog(null)} fullWidth maxWidth="md"><DialogTitle>录入外部观察</DialogTitle><DialogContent><Stack spacing={2} sx={{ pt: 1 }}><FormControl><InputLabel>观察目标</InputLabel><Select label="观察目标" value={importTargetId} onChange={(event) => setImportTargetId(String(event.target.value))}>{visibleTargets.map((item) => <MenuItem key={item.id} value={item.id}>{item.label}</MenuItem>)}</Select></FormControl><Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}><TextField label="指标" value={metricKey} onChange={(event) => setMetricKey(event.target.value)} fullWidth /><TextField label="单位" value={metricUnit} onChange={(event) => setMetricUnit(event.target.value)} fullWidth /><TextField label="数值" type="number" value={metricValue} onChange={(event) => setMetricValue(event.target.value)} fullWidth /></Stack><Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}><FormControl fullWidth><InputLabel>聚合口径</InputLabel><Select label="聚合口径" value={aggregation} onChange={(event) => setAggregation(event.target.value as typeof aggregation)}><MenuItem value="point_in_time">时点</MenuItem><MenuItem value="interval">区间</MenuItem><MenuItem value="cumulative">累计</MenuItem></Select></FormControl><TextField label="数据窗口日期" type="date" value={windowDate} onChange={(event) => setWindowDate(event.target.value)} slotProps={{ inputLabel: { shrink: true } }} fullWidth /><TextField label="互动率分母" value={rateBasis} onChange={(event) => setRateBasis(event.target.value)} fullWidth /><FormControl fullWidth><InputLabel>可信度</InputLabel><Select label="可信度" value={confidence} onChange={(event) => setConfidence(event.target.value as MatrixIntelligenceConfidence)}><MenuItem value="high">高</MenuItem><MenuItem value="medium">中</MenuItem><MenuItem value="low">低</MenuItem></Select></FormControl></Stack><TextField label="来源标题" value={sourceTitle} onChange={(event) => setSourceTitle(event.target.value)} /></Stack></DialogContent><DialogActions><Button onClick={() => setDialog(null)}>取消</Button><Button variant="contained" onClick={() => void importObservation()} disabled={acting || !importTargetId || !metricKey.trim() || !metricUnit.trim() || metricValue === '' || !windowDate || !Number.isFinite(Number(metricValue)) || (requiresRateBasis && !rateBasis.trim())}>录入</Button></DialogActions></Dialog>
    </Stack>
  );
}
