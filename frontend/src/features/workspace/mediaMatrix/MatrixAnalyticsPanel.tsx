import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Alert, Box, Button, Chip, CircularProgress, FormControl, InputLabel, MenuItem, Select, Stack,
  Table, TableBody, TableCell, TableContainer, TableHead, TableRow, TextField, Typography,
} from '@mui/material';
import AutorenewIcon from '@mui/icons-material/Autorenew';
import DownloadIcon from '@mui/icons-material/Download';
import ArchiveOutlinedIcon from '@mui/icons-material/ArchiveOutlined';
import AssessmentOutlinedIcon from '@mui/icons-material/AssessmentOutlined';
import {
  archiveMatrixReportDefinition, createMatrixReportDefinition, downloadMatrixAnalysisCSV, fetchMatrixAnalysis,
  fetchMatrixReportDefinitions, fetchMatrixReportSnapshots, fetchMediaAccountWorkspaceMembers, generateMatrixReportSnapshot,
} from '../../../api';
import type {
  MatrixAnalysisDimension, MatrixAnalysisQuery, MatrixAnalysisResult, MatrixReportCadence, MatrixReportDefinition,
  MatrixReportSnapshot, MediaAccount, MediaPlatform,
} from '../../../types';
import {
  canOperateMatrixReports, compactMatrixMetric, matrixAnalysisDimensions, matrixAnalysisItems, matrixAnalysisWindow,
  matrixCoverageLabel,
} from './matrixAnalysisModel';

export function MatrixAnalyticsPanel({
  token, workspaceId, currentUserId, accounts, platforms,
}: {
  token: string;
  workspaceId: string;
  currentUserId: string;
  accounts: MediaAccount[];
  platforms: MediaPlatform[];
}) {
  const [rangeDays, setRangeDays] = useState(30);
  const [window, setWindow] = useState(() => matrixAnalysisWindow(30));
  const [dimension, setDimension] = useState<MatrixAnalysisDimension>('platform');
  const [platformId, setPlatformId] = useState('');
  const [accountId, setAccountId] = useState('');
  const [analysis, setAnalysis] = useState<MatrixAnalysisResult | null>(null);
  const [definitions, setDefinitions] = useState<MatrixReportDefinition[]>([]);
  const [snapshots, setSnapshots] = useState<MatrixReportSnapshot[]>([]);
  const [currentRole, setCurrentRole] = useState('');
  const [reportName, setReportName] = useState('矩阵运营周报');
  const [cadence, setCadence] = useState<MatrixReportCadence>('weekly');
  const [loading, setLoading] = useState(false);
  const [acting, setActing] = useState(false);
  const [showExcluded, setShowExcluded] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const query = useMemo<MatrixAnalysisQuery>(() => ({ ...window, platformId: platformId || undefined, accountId: accountId || undefined }), [accountId, platformId, window]);
  const rows = matrixAnalysisItems(analysis, dimension);
  const canMutate = canOperateMatrixReports(currentRole);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [result, reportDefinitions, reportSnapshots, members] = await Promise.all([
        fetchMatrixAnalysis(token, workspaceId, query),
        fetchMatrixReportDefinitions(token, workspaceId),
        fetchMatrixReportSnapshots(token, workspaceId),
        fetchMediaAccountWorkspaceMembers(token, workspaceId),
      ]);
      setAnalysis(result);
      setDefinitions(reportDefinitions);
      setSnapshots(reportSnapshots);
      setCurrentRole(members.find((member) => member.userId === currentUserId)?.role || '');
    } catch (err) {
      setError(err instanceof Error ? err.message : '矩阵分析加载失败');
    } finally {
      setLoading(false);
    }
  }, [currentUserId, query, token, workspaceId]);

  useEffect(() => { void load(); }, [load]);

  const refresh = () => {
    setWindow(matrixAnalysisWindow(rangeDays));
  };

  const changeRange = (days: number) => {
    setRangeDays(days);
    setWindow(matrixAnalysisWindow(days));
  };

  const exportCSV = async () => {
    setActing(true);
    setError(null);
    try {
      const blob = await downloadMatrixAnalysisCSV(token, workspaceId, query, dimension);
      const href = URL.createObjectURL(blob);
      const anchor = document.createElement('a');
      anchor.href = href;
      anchor.download = `matrix-${dimension}-${window.to.slice(0, 10)}.csv`;
      anchor.click();
      URL.revokeObjectURL(href);
    } catch (err) {
      setError(err instanceof Error ? err.message : '矩阵数据导出失败');
    } finally {
      setActing(false);
    }
  };

  const createDefinition = async () => {
    if (!reportName.trim()) return;
    setActing(true);
    setError(null);
    try {
      await createMatrixReportDefinition(token, workspaceId, {
        name: reportName.trim(), cadence,
        filters: { ...(platformId ? { platformId } : {}), ...(accountId ? { accountId } : {}) },
      });
      const items = await fetchMatrixReportDefinitions(token, workspaceId);
      setDefinitions(items);
    } catch (err) {
      setError(err instanceof Error ? err.message : '报表定义创建失败');
    } finally {
      setActing(false);
    }
  };

  const generateSnapshot = async (definition: MatrixReportDefinition) => {
    setActing(true);
    setError(null);
    try {
      const key = `${definition.id}:${definition.version}:${window.from}:${window.to}`;
      await generateMatrixReportSnapshot(token, workspaceId, definition.id, window, key);
      setSnapshots(await fetchMatrixReportSnapshots(token, workspaceId));
    } catch (err) {
      setError(err instanceof Error ? err.message : '报表快照生成失败');
    } finally {
      setActing(false);
    }
  };

  const archiveDefinition = async (definition: MatrixReportDefinition) => {
    setActing(true);
    setError(null);
    try {
      await archiveMatrixReportDefinition(token, workspaceId, definition.id, definition.version);
      setDefinitions(await fetchMatrixReportDefinitions(token, workspaceId));
    } catch (err) {
      setError(err instanceof Error ? err.message : '报表归档失败');
    } finally {
      setActing(false);
    }
  };

  return (
    <Stack spacing={2.5}>
      <Stack direction={{ xs: 'column', lg: 'row' }} spacing={1} justifyContent="space-between" alignItems={{ xs: 'stretch', lg: 'center' }}>
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} flexWrap="wrap" useFlexGap>
          <FormControl size="small" sx={{ minWidth: 120 }}><InputLabel>时间范围</InputLabel><Select label="时间范围" value={rangeDays} onChange={(event) => changeRange(Number(event.target.value))}><MenuItem value={7}>近 7 天</MenuItem><MenuItem value={30}>近 30 天</MenuItem><MenuItem value={90}>近 90 天</MenuItem></Select></FormControl>
          <FormControl size="small" sx={{ minWidth: 130 }}><InputLabel>对比维度</InputLabel><Select label="对比维度" value={dimension} onChange={(event) => setDimension(event.target.value as MatrixAnalysisDimension)}>{matrixAnalysisDimensions.map((item) => <MenuItem key={item.value} value={item.value}>{item.label}</MenuItem>)}</Select></FormControl>
          <FormControl size="small" sx={{ minWidth: 150 }}><InputLabel>平台</InputLabel><Select label="平台" value={platformId} onChange={(event) => { setPlatformId(String(event.target.value)); setAccountId(''); }}><MenuItem value="">全部平台</MenuItem>{platforms.filter((item) => item.enabled).map((item) => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}</Select></FormControl>
          <FormControl size="small" sx={{ minWidth: 170 }}><InputLabel>账号</InputLabel><Select label="账号" value={accountId} onChange={(event) => setAccountId(String(event.target.value))}><MenuItem value="">全部账号</MenuItem>{accounts.filter((item) => !platformId || item.platformId === platformId).map((item) => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}</Select></FormControl>
        </Stack>
        <Stack direction="row" spacing={1}>
          <Button variant="outlined" startIcon={<AutorenewIcon />} onClick={refresh} disabled={loading}>刷新</Button>
          <Button variant="outlined" startIcon={<DownloadIcon />} onClick={() => void exportCSV()} disabled={loading || acting}>导出 CSV</Button>
        </Stack>
      </Stack>

      {error && <Alert severity="warning">{error}</Alert>}
      {loading ? (
        <Stack direction="row" spacing={1} alignItems="center" sx={{ minHeight: 96 }}><CircularProgress size={20} /><Typography color="text.secondary">正在计算矩阵分析</Typography></Stack>
      ) : analysis ? (
        <>
          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
            <Chip label={`账号 ${analysis.summary.accountCount}`} variant="outlined" />
            <Chip label={`内容 ${analysis.summary.publicationCount}`} variant="outlined" />
            <Chip label={`涨粉 ${compactMatrixMetric(analysis.summary.followerDelta)}`} color={analysis.summary.followerDelta !== undefined ? 'success' : 'default'} variant="outlined" />
            <Chip label={`浏览 ${compactMatrixMetric(analysis.summary.viewCount)}`} variant="outlined" />
            <Chip label={`覆盖 ${matrixCoverageLabel(analysis.summary)}`} color={analysis.summary.coverage.expired + analysis.summary.coverage.missing > 0 ? 'warning' : 'success'} variant="outlined" />
            <Chip label={`排除证据 ${analysis.excludedEvidence.length}`} color={analysis.excludedEvidence.length > 0 ? 'warning' : 'default'} variant="outlined" />
          </Stack>
          <TableContainer sx={{ overflowX: 'auto' }}>
            <Table sx={{ minWidth: 900 }} size="small">
              <TableHead><TableRow><TableCell>排名 / 对象</TableCell><TableCell>账号</TableCell><TableCell>内容</TableCell><TableCell>涨粉</TableCell><TableCell>曝光</TableCell><TableCell>浏览</TableCell><TableCell>互动</TableCell><TableCell>覆盖</TableCell><TableCell>可信度</TableCell></TableRow></TableHead>
              <TableBody>{rows.map((item) => (
                <TableRow key={item.key} hover>
                  <TableCell sx={{ minWidth: 180 }}><Stack direction="row" spacing={1} alignItems="center">{item.rank ? <Chip size="small" label={`#${item.rank}`} color="primary" /> : <Chip size="small" label="未入榜" variant="outlined" />}<Typography fontWeight={700}>{item.label}</Typography></Stack></TableCell>
                  <TableCell>{item.accountCount}</TableCell><TableCell>{item.publicationCount}</TableCell><TableCell>{compactMatrixMetric(item.followerDelta)}</TableCell><TableCell>{compactMatrixMetric(item.impressionCount)}</TableCell><TableCell>{compactMatrixMetric(item.viewCount)}</TableCell>
                  <TableCell>{compactMatrixMetric(item.unifiedEngagementRate === undefined ? undefined : item.unifiedEngagementRate * 100)}{item.unifiedEngagementRate !== undefined ? '%' : ''}</TableCell>
                  <TableCell><Chip size="small" label={matrixCoverageLabel(item)} color={item.coverage.expired + item.coverage.missing > 0 ? 'warning' : 'success'} variant="outlined" /></TableCell>
                  <TableCell><Chip size="small" label={item.confidence} color={item.confidence === 'high' ? 'success' : item.confidence === 'insufficient' ? 'default' : 'warning'} /></TableCell>
                </TableRow>
              ))}</TableBody>
            </Table>
          </TableContainer>
          {rows.length === 0 && <Box sx={{ minHeight: 80, display: 'flex', alignItems: 'center', px: 2, border: '1px dashed', borderColor: 'divider', borderRadius: 1 }}><Typography color="text.secondary">当前筛选没有可比较数据</Typography></Box>}
          {analysis.excludedEvidence.length > 0 && (
            <Stack spacing={1}>
              <Button size="small" color="inherit" onClick={() => setShowExcluded((current) => !current)} sx={{ alignSelf: 'flex-start' }}>
                {showExcluded ? '收起排除证据' : `查看排除证据（${analysis.excludedEvidence.length}）`}
              </Button>
              {showExcluded && (
                <TableContainer sx={{ overflowX: 'auto' }}>
                  <Table size="small" sx={{ minWidth: 760 }}>
                    <TableHead><TableRow><TableCell>指标</TableCell><TableCell>平台 / 账号</TableCell><TableCell>观测值</TableCell><TableCell>聚合口径</TableCell><TableCell>比率基准</TableCell><TableCell>排除原因</TableCell></TableRow></TableHead>
                    <TableBody>{analysis.excludedEvidence.map((item) => (
                      <TableRow key={`${item.evidenceId}:${item.metric}:${item.reason}`}>
                        <TableCell>{item.metric}</TableCell>
                        <TableCell>{platforms.find((platform) => platform.id === item.platformId)?.name || item.platformId} / {accounts.find((account) => account.id === item.mediaAccountId)?.name || item.mediaAccountId}</TableCell>
                        <TableCell>{compactMatrixMetric(item.observedValue)}</TableCell>
                        <TableCell>{item.aggregationMode || '-'}</TableCell>
                        <TableCell>{item.basis || '-'}</TableCell>
                        <TableCell>{item.reason}</TableCell>
                      </TableRow>
                    ))}</TableBody>
                  </Table>
                </TableContainer>
              )}
            </Stack>
          )}
        </>
      ) : null}

      <Box sx={{ borderTop: 1, borderColor: 'divider', pt: 2.5 }}>
        <Stack spacing={2}>
          <Stack direction={{ xs: 'column', lg: 'row' }} spacing={1} justifyContent="space-between" alignItems={{ xs: 'stretch', lg: 'center' }}>
            <Typography variant="subtitle1" fontWeight={800}>定期报表</Typography>
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
              <TextField size="small" label="报表名称" value={reportName} onChange={(event) => setReportName(event.target.value)} sx={{ minWidth: 190 }} />
              <FormControl size="small" sx={{ minWidth: 130 }}><InputLabel>类型</InputLabel><Select label="类型" value={cadence} onChange={(event) => setCadence(event.target.value as MatrixReportCadence)}><MenuItem value="weekly">周报</MenuItem><MenuItem value="monthly">月报</MenuItem><MenuItem value="brand">品牌战报</MenuItem></Select></FormControl>
              <Button variant="contained" startIcon={<AssessmentOutlinedIcon />} onClick={() => void createDefinition()} disabled={!canMutate || acting || !reportName.trim()}>保存定义</Button>
            </Stack>
          </Stack>
          {!canMutate && currentRole && <Alert severity="info">当前角色可查看报表和快照，定义、归档和生成操作由工作区管理员处理。</Alert>}
          <TableContainer sx={{ overflowX: 'auto' }}>
            <Table size="small" sx={{ minWidth: 760 }}><TableHead><TableRow><TableCell>报表</TableCell><TableCell>类型</TableCell><TableCell>状态</TableCell><TableCell>筛选</TableCell><TableCell>版本</TableCell><TableCell align="right">操作</TableCell></TableRow></TableHead>
              <TableBody>{definitions.map((item) => <TableRow key={item.id}><TableCell><Typography fontWeight={700}>{item.name}</Typography></TableCell><TableCell>{{ weekly: '周报', monthly: '月报', brand: '品牌战报' }[item.cadence]}</TableCell><TableCell><Chip size="small" label={item.status === 'active' ? '启用' : '已归档'} color={item.status === 'active' ? 'success' : 'default'} /></TableCell><TableCell>{Object.values(item.filters).filter(Boolean).join(' / ') || '全部账号'}</TableCell><TableCell>v{item.version}</TableCell><TableCell align="right"><Stack direction="row" spacing={0.5} justifyContent="flex-end"><Button size="small" startIcon={<AssessmentOutlinedIcon />} onClick={() => void generateSnapshot(item)} disabled={!canMutate || acting || item.status !== 'active'}>生成快照</Button><Button size="small" color="inherit" startIcon={<ArchiveOutlinedIcon />} onClick={() => void archiveDefinition(item)} disabled={!canMutate || acting || item.status !== 'active'}>归档</Button></Stack></TableCell></TableRow>)}</TableBody>
            </Table>
          </TableContainer>
          {definitions.length === 0 && <Typography color="text.secondary">尚未保存矩阵周报、月报或品牌战报定义。</Typography>}
          {snapshots.length > 0 && <Stack spacing={1}><Typography variant="subtitle2" fontWeight={800}>最近快照</Typography>{snapshots.slice(0, 5).map((item) => <Stack key={item.id} direction={{ xs: 'column', sm: 'row' }} spacing={1} justifyContent="space-between" sx={{ py: 1, borderBottom: 1, borderColor: 'divider' }}><Typography>{item.definitionSnapshot.name} · v{item.definitionVersion}</Typography><Typography variant="body2" color="text.secondary">{new Date(item.createdAt).toLocaleString('zh-CN')} · {item.evidenceIds.length} 条证据</Typography></Stack>)}</Stack>}
        </Stack>
      </Box>
    </Stack>
  );
}
