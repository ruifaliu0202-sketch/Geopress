import { Alert, Box, Chip, Stack, Typography } from '@mui/material';
import type { SxProps, Theme } from '@mui/material/styles';
import type { CampaignPublishMaterializationWorkflowResponse, CampaignPublishPlanWorkflowResponse } from '../../../../types';

const wrappingTextSx: SxProps<Theme> = {
  minWidth: 0,
  overflowWrap: 'anywhere',
};

function formatCampaignAgentDateTime(value?: string) {
  if (!value) {
    return '-';
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }
  return date.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function CampaignAgentPublishPlanBlock({ response }: { response: CampaignPublishPlanWorkflowResponse }) {
  const readyCount = response.planItems.filter((item) => item.ready).length;
  return (
    <Stack spacing={1.25}>
      <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
        <Stack spacing={0.75}>
          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
            <Chip size="small" color="primary" label={`${readyCount} 条可落定时任务`} />
            <Chip size="small" variant="outlined" label={`${response.planItems.length} 条发布安排`} />
          </Stack>
          <Typography variant="subtitle2" fontWeight={800} sx={wrappingTextSx}>
            发布计划草稿
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
            {response.summary || '请确认账号和发布时间后创建定时任务。'}
          </Typography>
        </Stack>
      </Box>
      {response.warnings?.length > 0 && <Alert severity="warning">{response.warnings.join(' / ')}</Alert>}
      <Stack spacing={1}>
        {response.planItems.slice(0, 6).map((item, index) => (
          <Box key={item.calendarItemId || `${item.title}-${index}`} sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
            <Stack spacing={0.75}>
              <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
                <Chip size="small" color={item.ready ? 'success' : 'warning'} label={item.ready ? '可发布' : '需处理'} />
                {item.channel && <Chip size="small" variant="outlined" label={item.channel} />}
                {item.mediaAccountId && <Chip size="small" variant="outlined" label={`账号 ${item.mediaAccountId}`} />}
              </Stack>
              <Typography variant="subtitle2" fontWeight={800} sx={wrappingTextSx}>
                {item.title || `发布安排 ${index + 1}`}
              </Typography>
              <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                {formatCampaignAgentDateTime(item.nextRunAt)}
              </Typography>
              {item.blockers?.length > 0 && (
                <Typography variant="caption" color="warning.main" sx={wrappingTextSx}>
                  {item.blockers.join(' / ')}
                </Typography>
              )}
            </Stack>
          </Box>
        ))}
      </Stack>
    </Stack>
  );
}

export function CampaignAgentPublishMaterializationBlock({ response }: { response: CampaignPublishMaterializationWorkflowResponse }) {
  return (
    <Stack spacing={1.25}>
      <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
        <Stack spacing={0.75}>
          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
            <Chip size="small" color="success" label={`${response.result.length} 个定时任务`} />
            <Chip size="small" color="success" variant="outlined" label="已创建发布 Job" />
          </Stack>
          <Typography variant="subtitle2" fontWeight={800} sx={wrappingTextSx}>
            发布计划已确认
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
            {response.summary || '系统已创建定时任务和待发布 Job。'}
          </Typography>
        </Stack>
      </Box>
      <Stack spacing={1}>
        {response.result.slice(0, 6).map((item, index) => (
          <Box key={item.job.id || `${item.calendarItem.id}-${index}`} sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
            <Stack spacing={0.75}>
              <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
                <Chip size="small" color="success" label={item.job.status || 'queued'} />
                <Chip size="small" variant="outlined" label={formatCampaignAgentDateTime(item.schedule.nextRunAt)} />
              </Stack>
              <Typography variant="subtitle2" fontWeight={800} sx={wrappingTextSx}>
                {item.calendarItem.title || item.schedule.name || `发布任务 ${index + 1}`}
              </Typography>
              <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                {item.schedule.mediaAccountId}
              </Typography>
            </Stack>
          </Box>
        ))}
      </Stack>
    </Stack>
  );
}
