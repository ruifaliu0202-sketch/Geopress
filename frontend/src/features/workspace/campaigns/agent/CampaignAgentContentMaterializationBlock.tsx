import { Box, Chip, Stack, Typography } from '@mui/material';
import type { SxProps, Theme } from '@mui/material/styles';
import type { CampaignContentMaterializationWorkflowResponse } from '../../../../types';

const wrappingTextSx: SxProps<Theme> = {
  minWidth: 0,
  overflowWrap: 'anywhere',
};

export function CampaignAgentContentMaterializationBlock({ response }: { response: CampaignContentMaterializationWorkflowResponse }) {
  const items = response.result.calendarItems ?? [];
  return (
    <Stack spacing={1.25}>
      <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
        <Stack spacing={0.75}>
          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
            <Chip size="small" color="success" label={`${response.result.createdTopicCount} 个选题`} />
            <Chip size="small" color="success" variant="outlined" label={`${response.result.createdCalendarItemCount} 个内容任务`} />
          </Stack>
          <Typography variant="subtitle2" fontWeight={800} sx={wrappingTextSx}>
            {response.campaign.name || '战役已创建'}
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
            {response.summary || '内容规划已落地为战役资源。'}
          </Typography>
        </Stack>
      </Box>
      <Stack spacing={1}>
        {items.slice(0, 5).map((item) => (
          <Box key={item.id} sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
            <Stack spacing={0.75}>
              <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
                <Chip size="small" label={item.status || 'planned'} />
                {item.contentType && <Chip size="small" variant="outlined" label={item.contentType} />}
                {item.channel && <Chip size="small" variant="outlined" label={item.channel} />}
              </Stack>
              <Typography variant="subtitle2" fontWeight={800} sx={wrappingTextSx}>
                {item.title}
              </Typography>
              {item.brief && (
                <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                  {item.brief}
                </Typography>
              )}
            </Stack>
          </Box>
        ))}
        {items.length > 5 && (
          <Typography variant="caption" color="text.secondary" sx={wrappingTextSx}>
            还有 {items.length - 5} 个内容任务已创建。
          </Typography>
        )}
      </Stack>
    </Stack>
  );
}
