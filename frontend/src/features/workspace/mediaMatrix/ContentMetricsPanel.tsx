import AutorenewIcon from '@mui/icons-material/Autorenew';
import OpenInNewIcon from '@mui/icons-material/OpenInNew';
import { Alert, Box, Button, CircularProgress, IconButton, Stack, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, Tooltip, Typography } from '@mui/material';
import type { ContentMetric, MetricHistoryPageInfo } from '../../../types';
import { NormalizedMetricValue } from './NormalizedMetricValue';
import { contentMetricValue, formatMetricCapturedAt } from './viewModel';

type ContentMetricsPanelProps = {
  items: ContentMetric[];
  pageInfo: MetricHistoryPageInfo;
  loading: boolean;
  loadingMore: boolean;
  error: string | null;
  freshnessStatus: 'fresh' | 'stale' | 'expired' | 'missing';
  accountName: (id: string) => string;
  platformName: (id: string) => string;
  contentName: (id: string) => string;
  onLoadMore: () => void;
  onSync: () => void;
  canSync: boolean;
};

export function ContentMetricsPanel({ items, pageInfo, loading, loadingMore, error, freshnessStatus, accountName, platformName, contentName, onLoadMore, onSync, canSync }: ContentMetricsPanelProps) {
  if (loading && items.length === 0) {
    return <Stack direction="row" spacing={1} alignItems="center" sx={{ minHeight: 120 }}><CircularProgress size={20} /><Typography color="text.secondary">正在加载内容指标</Typography></Stack>;
  }
  if (error && items.length === 0) return <Alert severity="warning">{error}</Alert>;
  if (items.length === 0) {
    return (
      <Stack spacing={1.5} alignItems="flex-start">
        <Alert severity="info" sx={{ width: '100%' }}>当前筛选范围没有内容指标。请选择已有发布任务的内容执行单篇指标同步。</Alert>
        {canSync && <Button startIcon={<AutorenewIcon />} onClick={onSync}>同步当前发布任务</Button>}
      </Stack>
    );
  }
  const partialCount = items.filter((item) => item.normalizedMetrics?.engagementCompleteness === 'partial').length;
  return (
    <Stack spacing={1.5}>
      {(freshnessStatus === 'stale' || freshnessStatus === 'expired' || partialCount > 0 || error) && (
        <Alert severity={error || freshnessStatus === 'expired' ? 'warning' : 'info'}>
          {error || `${freshnessStatus === 'stale' ? '最近指标超过 24 小时。' : freshnessStatus === 'expired' ? '最近指标超过 72 小时。' : ''}${partialCount > 0 ? `${partialCount} 条记录的互动指标不完整。` : ''}`}
        </Alert>
      )}
      <TableContainer sx={{ width: '100%', overflowX: 'auto', WebkitOverflowScrolling: 'touch' }}>
        <Table size="small" sx={{ minWidth: 1260, '& .MuiTableCell-root': { verticalAlign: 'top', whiteSpace: 'nowrap' } }}>
          <TableHead>
            <TableRow>
              <TableCell>内容 / 账号</TableCell>
              <TableCell>平台</TableCell>
              <TableCell>日期</TableCell>
              <TableCell>曝光</TableCell>
              <TableCell>播放/阅读</TableCell>
              <TableCell>点赞</TableCell>
              <TableCell>评论</TableCell>
              <TableCell>分享</TableCell>
              <TableCell>收藏</TableCell>
              <TableCell>点击</TableCell>
              <TableCell>互动率</TableCell>
              <TableCell align="right">链接</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {items.map((item) => (
              <TableRow key={item.id} hover>
                <TableCell sx={{ minWidth: 220, whiteSpace: 'normal !important' }}>
                  <Typography fontWeight={700} sx={{ overflowWrap: 'anywhere' }}>{contentName(item.contentId)}</Typography>
                  <Typography variant="body2" color="text.secondary">{accountName(item.mediaAccountId)}</Typography>
                </TableCell>
                <TableCell>{platformName(item.platformId)}</TableCell>
                <TableCell><Typography>{item.metricDate}</Typography><Typography variant="caption" color="text.secondary">{formatMetricCapturedAt(item.capturedAt)}</Typography></TableCell>
                <TableCell><NormalizedMetricValue metric={contentMetricValue(item, 'impressionCount')} /></TableCell>
                <TableCell><NormalizedMetricValue metric={contentMetricValue(item, 'viewCount')} /></TableCell>
                <TableCell><NormalizedMetricValue metric={contentMetricValue(item, 'likeCount')} /></TableCell>
                <TableCell><NormalizedMetricValue metric={contentMetricValue(item, 'commentCount')} /></TableCell>
                <TableCell><NormalizedMetricValue metric={contentMetricValue(item, 'shareCount')} /></TableCell>
                <TableCell><NormalizedMetricValue metric={contentMetricValue(item, 'favoriteCount')} /></TableCell>
                <TableCell><NormalizedMetricValue metric={contentMetricValue(item, 'clickCount')} /></TableCell>
                <TableCell><NormalizedMetricValue metric={contentMetricValue(item, 'engagementRate')} rate showStatus /></TableCell>
                <TableCell align="right">
                  {item.externalUrl ? <Tooltip title="打开平台内容"><IconButton size="small" component="a" href={item.externalUrl} target="_blank" rel="noreferrer"><OpenInNewIcon fontSize="small" /></IconButton></Tooltip> : <Box component="span" color="text.secondary">-</Box>}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      <Stack direction={{ xs: 'column', sm: 'row' }} justifyContent="space-between" alignItems={{ xs: 'stretch', sm: 'center' }} spacing={1}>
        <Typography variant="body2" color="text.secondary">已加载 {items.length} 条</Typography>
        <Stack direction="row" spacing={1}>
          {canSync && <Button size="small" startIcon={<AutorenewIcon />} onClick={onSync}>同步当前发布任务</Button>}
          {pageInfo.hasMore && <Button size="small" variant="outlined" onClick={onLoadMore} disabled={loadingMore}>{loadingMore ? '加载中' : '加载更多'}</Button>}
        </Stack>
      </Stack>
    </Stack>
  );
}
