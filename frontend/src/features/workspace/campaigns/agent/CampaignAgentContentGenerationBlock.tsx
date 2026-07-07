import { Alert, Box, Chip, Stack, Typography } from '@mui/material';
import type { SxProps, Theme } from '@mui/material/styles';
import type { CampaignContentGenerationWorkflowResponse } from '../../../../types';

const wrappingTextSx: SxProps<Theme> = {
  minWidth: 0,
  overflowWrap: 'anywhere',
};

const secondaryTextSx: SxProps<Theme> = {
  ...wrappingTextSx,
  display: '-webkit-box',
  WebkitBoxOrient: 'vertical',
  WebkitLineClamp: 2,
  overflow: 'hidden',
};

export function CampaignAgentContentGenerationBlock({ response }: { response: CampaignContentGenerationWorkflowResponse }) {
  const items = response.generatedItems ?? [];
  return (
    <Stack spacing={1.25}>
      <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
        <Stack spacing={0.75}>
          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
            <Chip size="small" color="primary" label={`${items.length} 篇正文草稿`} />
            <Chip size="small" variant="outlined" label={response.node.status === 'waiting_user' ? '待确认' : '已确认'} />
          </Stack>
          <Typography variant="subtitle2" fontWeight={800} sx={wrappingTextSx}>
            正文草稿已生成
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
            {response.summary || '请确认草稿后绑定到对应内容任务。'}
          </Typography>
        </Stack>
      </Box>
      {response.warnings?.length > 0 && <Alert severity="warning">{response.warnings.join(' / ')}</Alert>}
      <Stack spacing={1}>
        {items.slice(0, 5).map((item, index) => (
          <Box key={item.content.id || `${item.calendarItem.id}-${index}`} sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
            <Stack spacing={0.75}>
              <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
                <Chip size="small" label={item.content.status || 'draft'} />
                {item.calendarItem.channel && <Chip size="small" variant="outlined" label={item.calendarItem.channel} />}
                {item.calendarItem.mediaAccountId && <Chip size="small" variant="outlined" label={`账号 ${item.calendarItem.mediaAccountId}`} />}
              </Stack>
              <Typography variant="subtitle2" fontWeight={800} sx={wrappingTextSx}>
                {item.content.title || item.calendarItem.title || `正文草稿 ${index + 1}`}
              </Typography>
              <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                {item.content.summary || item.calendarItem.brief || '已创建正文草稿。'}
              </Typography>
            </Stack>
          </Box>
        ))}
        {items.length > 5 && (
          <Typography variant="caption" color="text.secondary" sx={wrappingTextSx}>
            还有 {items.length - 5} 篇正文草稿已生成。
          </Typography>
        )}
      </Stack>
    </Stack>
  );
}
