import { Chip, Stack, Tooltip, Typography } from '@mui/material';
import type { NormalizedMetricValue as NormalizedMetricValueType } from '../../../types';
import { normalizedMetricLabel } from './viewModel';

type NormalizedMetricValueProps = {
  metric?: NormalizedMetricValueType;
  rate?: boolean;
  showStatus?: boolean;
};

const statusLabels = { observed: '观测', derived: '推导', unavailable: '缺失' } as const;

export function NormalizedMetricValue({ metric, rate = false, showStatus = false }: NormalizedMetricValueProps) {
  const status = metric?.status ?? 'unavailable';
  const details = [metric?.reason, metric?.sourceKey, metric?.aggregationMode, metric?.basis].filter(Boolean).join(' / ');
  return (
    <Tooltip title={details || '没有可用指标证据'} arrow>
      <Stack spacing={0.25} alignItems="flex-start" sx={{ minWidth: 0 }}>
        <Typography fontWeight={700} color={status === 'unavailable' ? 'text.secondary' : 'text.primary'}>
          {normalizedMetricLabel(metric, rate)}
        </Typography>
        {showStatus && (
          <Chip
            size="small"
            label={statusLabels[status]}
            color={status === 'observed' ? 'success' : status === 'derived' ? 'info' : 'default'}
            variant="outlined"
            sx={{ height: 20, '& .MuiChip-label': { px: 0.75, fontSize: 11 } }}
          />
        )}
      </Stack>
    </Tooltip>
  );
}
