import AutorenewIcon from '@mui/icons-material/Autorenew';
import { useState } from 'react';
import { Alert, Box, Button, CircularProgress, FormControl, InputLabel, MenuItem, Select, Stack, Typography } from '@mui/material';
import type { MediaAccountMetricSnapshot, NormalizedAccountMetrics } from '../../../types';
import { NormalizedMetricValue } from './NormalizedMetricValue';
import { accountMetricValue, formatMetricCapturedAt, normalizedMetricLabel } from './viewModel';

type AccountTrendPanelProps = {
  accountName: string;
  items: MediaAccountMetricSnapshot[];
  loading: boolean;
  error: string | null;
  freshnessStatus: 'fresh' | 'stale' | 'expired' | 'missing';
  onSync: () => void;
  syncing: boolean;
};

type AccountMetricKey = keyof NormalizedAccountMetrics;

const trendOptions: Array<{ key: AccountMetricKey; label: string; rate?: boolean }> = [
  { key: 'followerCount', label: '粉丝' },
  { key: 'followingCount', label: '关注' },
  { key: 'contentCount', label: '内容' },
  { key: 'totalLikeCount', label: '累计点赞' },
  { key: 'totalFavoriteCount', label: '累计收藏' },
  { key: 'likedAndFavoritedCount', label: '赞藏合计' },
  { key: 'totalCommentCount', label: '累计评论' },
  { key: 'totalShareCount', label: '累计分享' },
  { key: 'engagementRate', label: '互动率', rate: true },
];

export function AccountTrendPanel({ accountName, items, loading, error, freshnessStatus, onSync, syncing }: AccountTrendPanelProps) {
  const [trendMetric, setTrendMetric] = useState<AccountMetricKey>('followerCount');
  if (loading && items.length === 0) {
    return <Stack direction="row" spacing={1} alignItems="center" sx={{ minHeight: 120 }}><CircularProgress size={20} /><Typography color="text.secondary">正在加载账号趋势</Typography></Stack>;
  }
  if (error) return <Alert severity="warning">{error}</Alert>;
  if (items.length === 0) {
    return (
      <Stack spacing={1.5} alignItems="flex-start">
        <Alert severity="info" sx={{ width: '100%' }}>{accountName ? `${accountName} 暂无历史快照` : '请选择账号查看历史趋势'}</Alert>
        {accountName && <Button startIcon={<AutorenewIcon />} onClick={onSync} disabled={syncing}>同步账号数据</Button>}
      </Stack>
    );
  }

  const latest = items[0];
  const selectedOption = trendOptions.find((option) => option.key === trendMetric) ?? trendOptions[0];
  const trendPoints = [...items].reverse().map((item) => ({
    id: item.id,
    label: formatMetricCapturedAt(item.capturedAt),
    metric: accountMetricValue(item, trendMetric),
  }));
  const observed = trendPoints.flatMap((point) => point.metric.value === null ? [] : [point.metric.value]);
  const max = Math.max(...observed, 1);
  const min = observed.length > 0 ? Math.min(...observed) : 0;
  const span = Math.max(max - min, 1);
  return (
    <Stack spacing={2}>
      {freshnessStatus !== 'fresh' && (
        <Alert severity={freshnessStatus === 'stale' ? 'warning' : 'error'}>
          {freshnessStatus === 'missing' ? '该账号没有指标快照' : freshnessStatus === 'stale' ? '最近快照已超过 24 小时' : '最近快照已超过 72 小时'}
        </Alert>
      )}
      <Box sx={{ display: 'grid', gridTemplateColumns: { xs: 'repeat(2, minmax(0, 1fr))', sm: 'repeat(3, minmax(0, 1fr))', lg: 'repeat(5, minmax(0, 1fr))' }, gap: 1.5 }}>
        {trendOptions.map((option) => (
          <Box key={option.key} sx={{ minWidth: 0, pb: 1, borderBottom: '1px solid', borderColor: 'divider' }}>
            <Typography variant="body2" color="text.secondary">{option.label}</Typography>
            <NormalizedMetricValue metric={accountMetricValue(latest, option.key)} rate={option.rate} showStatus />
          </Box>
        ))}
      </Box>
      <Box>
        <Stack direction="row" justifyContent="space-between" alignItems="center" spacing={1}>
          <FormControl size="small" sx={{ minWidth: 150 }}>
            <InputLabel>趋势指标</InputLabel>
            <Select label="趋势指标" value={trendMetric} onChange={(event) => setTrendMetric(event.target.value as AccountMetricKey)}>
              {trendOptions.map((option) => <MenuItem key={option.key} value={option.key}>{option.label}</MenuItem>)}
            </Select>
          </FormControl>
          <Stack direction="row" spacing={1} alignItems="center">
            <NormalizedMetricValue metric={accountMetricValue(latest, trendMetric)} rate={selectedOption.rate} />
            <Button size="small" startIcon={<AutorenewIcon />} onClick={onSync} disabled={syncing}>同步</Button>
          </Stack>
        </Stack>
        <Box sx={{ width: '100%', overflowX: 'auto', WebkitOverflowScrolling: 'touch' }}>
          <Box sx={{ minWidth: '100%', width: Math.max(320, trendPoints.length * 10), height: 96, display: 'flex', alignItems: 'flex-end', gap: 0.5, borderBottom: '1px solid', borderColor: 'divider', pt: 1 }}>
            {trendPoints.map((point) => {
              const height = point.metric.value === null ? 4 : 18 + ((point.metric.value - min) / span) * 62;
              return (
                <Box key={point.id} title={`${point.label}: ${normalizedMetricLabel(point.metric, selectedOption.rate)}`} sx={{ width: 6, flex: '1 0 6px', maxWidth: 20, height, bgcolor: point.metric.value === null ? 'action.disabledBackground' : 'primary.main', borderRadius: '2px 2px 0 0' }} />
              );
            })}
          </Box>
        </Box>
        <Stack direction="row" justifyContent="space-between" mt={0.75}>
          <Typography variant="caption" color="text.secondary">{trendPoints[0]?.label}</Typography>
          <Typography variant="caption" color="text.secondary">{trendPoints.at(-1)?.label}</Typography>
        </Stack>
      </Box>
    </Stack>
  );
}
