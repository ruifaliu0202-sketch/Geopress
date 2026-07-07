import { Alert, Box, Chip, Stack, Typography } from '@mui/material';
import type { SxProps, Theme } from '@mui/material/styles';
import type { CampaignContentPlanWorkflowResponse } from '../../../../types';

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

export function CampaignAgentContentPlanBlock({ response }: { response: CampaignContentPlanWorkflowResponse }) {
  const plan = response.plan;
  return (
    <Stack spacing={1.25}>
      <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
        <Stack spacing={0.75}>
          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
            <Chip size="small" color="primary" label={`${plan.items.length} 条内容任务`} />
            <Chip size="small" variant="outlined" label={plan.planningPeriod || '待确认周期'} />
          </Stack>
          <Typography variant="subtitle2" fontWeight={800} sx={wrappingTextSx}>
            {plan.objective || '内容规划'}
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
            {plan.strategySummary || response.summary || '已生成内容规划。'}
          </Typography>
        </Stack>
      </Box>
      {response.warnings?.length > 0 && <Alert severity="warning">{response.warnings.join(' / ')}</Alert>}
      {plan.risks?.length > 0 && <Alert severity="warning">{plan.risks.slice(0, 3).join(' / ')}</Alert>}
      {plan.assumptions?.length > 0 && (
        <Typography variant="caption" color="text.secondary" sx={wrappingTextSx}>
          假设：{plan.assumptions.slice(0, 3).join(' / ')}
        </Typography>
      )}
      <Stack spacing={1}>
        <Typography variant="subtitle2" fontWeight={800}>
          内容任务
        </Typography>
        {plan.items.length === 0 ? (
          <EmptyText>暂无内容任务</EmptyText>
        ) : (
          plan.items.map((item, index) => (
            <Box key={item.clientId || `${item.title}-${index}`} sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
              <Stack spacing={0.75}>
                <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
                  <Chip size="small" color={item.status === 'planned' ? 'success' : 'default'} label={item.status || 'planned'} />
                  <Chip size="small" variant="outlined" label={item.contentFormat || 'article'} />
                  <Chip size="small" variant="outlined" label={item.suggestedPublishWindow || '待排期'} />
                </Stack>
                <Typography variant="subtitle2" fontWeight={800} sx={wrappingTextSx}>
                  {item.title || `内容任务 ${index + 1}`}
                </Typography>
                <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                  {item.angle}
                </Typography>
                <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                  {item.targetAudience && <Chip size="small" variant="outlined" label={item.targetAudience} />}
                  {item.accountIds?.slice(0, 3).map((accountId) => <Chip key={accountId} size="small" variant="outlined" label={`账号 ${accountId}`} />)}
                  {item.knowledgeReferences?.slice(0, 3).map((knowledgeId) => <Chip key={knowledgeId} size="small" variant="outlined" label={`知识库 ${knowledgeId}`} />)}
                </Stack>
                {(item.platformFit || item.successMetric) && (
                  <Typography variant="caption" color="text.secondary" sx={wrappingTextSx}>
                    {[item.platformFit, item.successMetric ? `指标：${item.successMetric}` : ''].filter(Boolean).join(' / ')}
                  </Typography>
                )}
              </Stack>
            </Box>
          ))
        )}
      </Stack>
    </Stack>
  );
}

function EmptyText({ children }: { children: string }) {
  return (
    <Box
      sx={{
        minHeight: 72,
        display: 'flex',
        alignItems: 'center',
        border: '1px dashed',
        borderColor: 'divider',
        borderRadius: 1,
        bgcolor: 'action.hover',
        px: 2,
        py: 1.5,
        width: '100%',
        boxSizing: 'border-box',
      }}
    >
      <Typography color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
        {children}
      </Typography>
    </Box>
  );
}
