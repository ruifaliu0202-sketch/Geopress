import { Alert, Box, Chip, Stack, Typography } from '@mui/material';
import type { SxProps, Theme } from '@mui/material/styles';
import type { CampaignAccountResourceWorkflowResponse } from '../../../../types';
import {
  campaignAccountReadinessLabel,
  campaignAccountReadinessSeverity,
  campaignAccountContinueButtonLabel,
  campaignAccountScoreText,
} from './model';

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

export function CampaignAgentAccountResourceBlock({ response }: { response: CampaignAccountResourceWorkflowResponse }) {
  const readiness = response.readiness;
  const available = response.availableAccounts ?? [];
  const blocked = response.blockedAccounts ?? [];
  return (
    <Stack spacing={1.25}>
      <Alert severity={campaignAccountReadinessSeverity(readiness.status)}>
        <Stack spacing={0.75}>
          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
            <Chip size="small" color={campaignAccountReadinessSeverity(readiness.status)} label={campaignAccountReadinessLabel(readiness.status)} />
            <Chip size="small" variant="outlined" label={`confidence ${Math.round(readiness.confidence * 100)}%`} />
            <Chip size="small" variant="outlined" label={campaignAccountContinueButtonLabel(readiness.status)} />
          </Stack>
          {readiness.reasons.length > 0 && (
            <Stack spacing={0.25}>
              {readiness.reasons.slice(0, 3).map((reason) => (
                <Typography key={reason} variant="caption" sx={wrappingTextSx}>
                  {reason}
                </Typography>
              ))}
            </Stack>
          )}
        </Stack>
      </Alert>
      <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
        {response.summary || '已完成工作区账号资源扫描。'}
      </Typography>
      {response.warnings?.length > 0 && <Alert severity="warning">{response.warnings.join(' / ')}</Alert>}
      <Stack spacing={1}>
        <Typography variant="subtitle2" fontWeight={800}>
          可用账号
        </Typography>
        {available.length === 0 ? (
          <EmptyText>暂无可直接用于发布的账号</EmptyText>
        ) : (
          available.map((candidate) => (
            <AccountCandidateCard
              key={candidate.account.id}
              candidate={candidate}
              recommended={response.recommendedAccountIds.includes(candidate.account.id) || candidate.recommended}
            />
          ))
        )}
      </Stack>
      {blocked.length > 0 && (
        <Stack spacing={1}>
          <Typography variant="subtitle2" fontWeight={800}>
            暂不可用账号
          </Typography>
          {blocked.slice(0, 4).map((candidate) => (
            <AccountCandidateCard key={candidate.account.id} candidate={candidate} blocked />
          ))}
        </Stack>
      )}
    </Stack>
  );
}

function AccountCandidateCard({
  candidate,
  recommended = false,
  blocked = false,
}: {
  candidate: CampaignAccountResourceWorkflowResponse['availableAccounts'][number];
  recommended?: boolean;
  blocked?: boolean;
}) {
  return (
    <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
      <Stack spacing={0.75}>
        <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
          <Chip size="small" color={recommended ? 'success' : blocked ? 'warning' : 'default'} label={candidate.account.name || candidate.account.id} />
          <Chip size="small" variant="outlined" label={candidate.platform.name || candidate.platform.type || candidate.account.platformId} />
          <Chip size="small" variant="outlined" label={`score ${campaignAccountScoreText(candidate.score)}`} />
          <Chip size="small" variant="outlined" label={candidate.account.status || 'unknown'} />
          <Chip size="small" variant="outlined" label={candidate.dataFreshness || 'missing'} />
        </Stack>
        {(candidate.account.positioning || candidate.account.targetAudience) && (
          <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
            {[candidate.account.positioning, candidate.account.targetAudience].filter(Boolean).join(' / ')}
          </Typography>
        )}
        {candidate.reasons?.length > 0 && (
          <Typography variant="caption" color="text.secondary" sx={wrappingTextSx}>
            {candidate.reasons.slice(0, 2).join(' / ')}
          </Typography>
        )}
        {candidate.warnings?.length > 0 && <Alert severity="warning">{candidate.warnings.slice(0, 3).join(' / ')}</Alert>}
      </Stack>
    </Box>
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
