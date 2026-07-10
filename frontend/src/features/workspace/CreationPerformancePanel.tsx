import { useEffect, useState } from 'react';
import AssessmentOutlinedIcon from '@mui/icons-material/AssessmentOutlined';
import RefreshIcon from '@mui/icons-material/Refresh';
import {
  Alert,
  Box,
  Button,
  Chip,
  CircularProgress,
  Stack,
  Typography,
} from '@mui/material';
import { fetchCreationPerformance } from '../../api';
import type { CreationPerformanceAggregate, CreationPerformanceResponse } from '../../types';
import { formatDate } from '../../utils/formatters';

export function CreationPerformancePanel({
  token,
  workspaceId,
  variantId,
}: {
  token: string;
  workspaceId: string;
  variantId: string;
}) {
  const [response, setResponse] = useState<CreationPerformanceResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [requestVersion, setRequestVersion] = useState(0);

  useEffect(() => {
    let active = true;
    setLoading(true);
    setError(null);
    setResponse(null);
    fetchCreationPerformance(token, workspaceId, { variantId })
      .then((result) => {
        if (active) {
          setResponse(result);
        }
      })
      .catch((requestError: unknown) => {
        if (active) {
          setError(requestError instanceof Error && requestError.message
            ? requestError.message
            : '表现数据加载失败');
        }
      })
      .finally(() => {
        if (active) {
          setLoading(false);
        }
      });
    return () => {
      active = false;
    };
  }, [requestVersion, token, variantId, workspaceId]);

  return (
    <Stack spacing={1.25} sx={{ minWidth: 0 }}>
      <Stack direction="row" spacing={0.75} alignItems="center">
        <AssessmentOutlinedIcon color="action" fontSize="small" />
        <Typography fontWeight={800}>表现回流</Typography>
      </Stack>
      {loading ? (
        <Stack
          direction="row"
          spacing={1}
          alignItems="center"
          justifyContent="center"
          sx={{ minHeight: 132 }}
        >
          <CircularProgress size={22} />
          <Typography color="text.secondary">正在加载发布表现</Typography>
        </Stack>
      ) : error ? (
        <Alert
          severity="error"
          action={(
            <Button
              color="inherit"
              size="small"
              startIcon={<RefreshIcon />}
              onClick={() => setRequestVersion((current) => current + 1)}
            >
              重试
            </Button>
          )}
        >
          {error}
        </Alert>
      ) : response && response.summary.sampleCount > 0 ? (
        <CreationPerformanceSummary aggregate={response.summary} response={response} />
      ) : (
        <Alert severity="info">
          当前统计窗口内没有成功发布样本。发布结果和内容指标回流后，这里会显示可核验的样本与新鲜度。
        </Alert>
      )}
    </Stack>
  );
}

function CreationPerformanceSummary({
  aggregate,
  response,
}: {
  aggregate: CreationPerformanceAggregate;
  response: CreationPerformanceResponse;
}) {
  const knowledgeEvidenceCount = aggregate.lineageIds.retrievedKnowledgeEvidenceIds.length;
  return (
    <Stack spacing={1.25} sx={{ minWidth: 0 }}>
      <Box
        sx={{
          display: 'grid',
          gridTemplateColumns: { xs: 'repeat(2, minmax(0, 1fr))', sm: 'repeat(5, minmax(0, 1fr))' },
          gap: 0.75,
          minWidth: 0,
        }}
      >
        <PerformanceCount label="成功发布" value={aggregate.sampleCount} />
        <PerformanceCount label="已有指标" value={aggregate.measuredCount} />
        <PerformanceCount label="新鲜指标" value={aggregate.freshMeasuredCount} />
        <PerformanceCount label="缺失指标" value={aggregate.missingCount} />
        <PerformanceCount label="过期指标" value={aggregate.staleCount} />
      </Box>

      <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
        <Chip size="small" variant="outlined" label={`新鲜度：${freshnessLabel(aggregate.freshnessStatus)}`} />
        <Chip size="small" variant="outlined" label={`置信度：${confidenceLabel(aggregate.confidence)}`} />
        <Chip
          size="small"
          variant="outlined"
          color={aggregate.comparisonEligible ? 'success' : 'default'}
          label={aggregate.comparisonEligible ? '达到比较门槛' : '未达到比较门槛'}
        />
      </Stack>

      {aggregate.freshMeasuredCount > 0 && (
        <Box
          sx={{
            display: 'grid',
            gridTemplateColumns: { xs: 'minmax(0, 1fr)', sm: 'repeat(2, minmax(0, 1fr))' },
            border: '1px solid',
            borderColor: 'divider',
            borderRadius: 1,
            overflow: 'hidden',
          }}
        >
          <NormalizedMetric label="平均阅读/播放" value={formatMetricNumber(aggregate.metrics.averageViewCount)} />
          <NormalizedMetric label="每次阅读互动" value={formatMetricRate(aggregate.metrics.engagementPerView)} />
        </Box>
      )}

      <Stack spacing={0.4}>
        <Typography variant="caption" color="text.secondary">
          {aggregate.latestCapturedAt
            ? `最近指标采集：${formatDate(aggregate.latestCapturedAt)}`
            : '尚无指标采集时间'}
          {' · '}
          新鲜指标阈值 {response.freshnessThresholdDays} 天
          {' · '}
          比较门槛 {response.minimumFreshSampleCount} 个新鲜样本
        </Typography>
        <Typography variant="caption" color="text.secondary">
          缺失或过期样本不计入均值，也不会按 0 处理。
        </Typography>
        <Typography variant="caption" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
          知识标识共 {knowledgeEvidenceCount} 个，仅作为生成链路证据，不代表效果归因。
        </Typography>
      </Stack>
    </Stack>
  );
}

function PerformanceCount({ label, value }: { label: string; value: number }) {
  return (
    <Box
      sx={{
        minWidth: 0,
        minHeight: 70,
        px: 1,
        py: 0.9,
        border: '1px solid',
        borderColor: 'divider',
        borderRadius: 1,
        bgcolor: 'background.default',
      }}
    >
      <Typography variant="caption" color="text.secondary" sx={{ display: 'block', overflowWrap: 'anywhere' }}>
        {label}
      </Typography>
      <Typography variant="h6" fontWeight={800} sx={{ mt: 0.25 }}>
        {value.toLocaleString('zh-CN')}
      </Typography>
    </Box>
  );
}

function NormalizedMetric({ label, value }: { label: string; value: string }) {
  return (
    <Stack
      spacing={0.25}
      sx={{
        minWidth: 0,
        px: 1.25,
        py: 1,
        '& + &': {
          borderTop: { xs: '1px solid', sm: 0 },
          borderLeft: { xs: 0, sm: '1px solid' },
          borderColor: { xs: 'divider', sm: 'divider' },
        },
      }}
    >
      <Typography variant="caption" color="text.secondary">{label}</Typography>
      <Typography fontWeight={800}>{value}</Typography>
    </Stack>
  );
}

function freshnessLabel(value: string) {
  const labels: Record<string, string> = {
    no_data: '无指标',
    fresh: '新鲜',
    stale: '已过期',
    mixed: '混合',
  };
  return labels[value] ?? value;
}

function confidenceLabel(value: string) {
  const labels: Record<string, string> = {
    none: '暂无',
    low: '较低',
    medium: '中等',
    high: '较高',
  };
  return labels[value] ?? value;
}

function formatMetricNumber(value: number) {
  return new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 1 }).format(value);
}

function formatMetricRate(value: number) {
  return new Intl.NumberFormat('zh-CN', { style: 'percent', maximumFractionDigits: 2 }).format(value);
}
