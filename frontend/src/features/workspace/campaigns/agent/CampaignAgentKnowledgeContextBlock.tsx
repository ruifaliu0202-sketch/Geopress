import { Alert, Box, Chip, Stack, Typography } from '@mui/material';
import type { SxProps, Theme } from '@mui/material/styles';
import type { CampaignKnowledgeContextWorkflowResponse } from '../../../../types';
import {
  campaignKnowledgeAssessmentLabel,
  campaignKnowledgeAssessmentSeverity,
  campaignKnowledgeCandidateName,
  campaignKnowledgeContinueButtonLabel,
  campaignKnowledgeRetrievalModeLabel,
  campaignKnowledgeScoreText,
  defaultCampaignKnowledgeScanAssessment,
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

export function CampaignAgentKnowledgeContextBlock({ response }: { response: CampaignKnowledgeContextWorkflowResponse }) {
  const recommended = response.recommendations ?? [];
  const candidates = response.candidates ?? [];
  const assessment = response.scanAssessment ?? defaultCampaignKnowledgeScanAssessment();
  return (
    <Stack spacing={1.25}>
      <Alert severity={campaignKnowledgeAssessmentSeverity(assessment.status)}>
        <Stack spacing={0.75}>
          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
            <Chip size="small" color={campaignKnowledgeAssessmentSeverity(assessment.status)} label={campaignKnowledgeAssessmentLabel(assessment.status)} />
            <Chip size="small" variant="outlined" label={`confidence ${Math.round(assessment.confidence * 100)}%`} />
            <Chip size="small" variant="outlined" label={campaignKnowledgeContinueButtonLabel(assessment.status)} />
          </Stack>
          {assessment.reasons.length > 0 && (
            <Stack spacing={0.25}>
              {assessment.reasons.slice(0, 3).map((reason) => (
                <Typography key={reason} variant="caption" sx={wrappingTextSx}>
                  {reason}
                </Typography>
              ))}
            </Stack>
          )}
        </Stack>
      </Alert>
      <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
        {response.summary || '已完成工作区知识库扫描。'}
      </Typography>
      {response.warnings?.length > 0 && <Alert severity="warning">{response.warnings.join(' / ')}</Alert>}
      {recommended.length > 0 && (
        <Stack spacing={1}>
          <Typography variant="subtitle2" fontWeight={800}>
            推荐知识库
          </Typography>
          {recommended.map((item) => (
            <Box key={item.knowledgeBaseId} sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
              <Stack spacing={0.75}>
                <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
                  <Chip size="small" color="primary" label={campaignKnowledgeCandidateName(candidates, item.knowledgeBaseId)} />
                  <Chip size="small" variant="outlined" label={item.knowledgeBaseId} />
                </Stack>
                <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                  {item.reason}
                </Typography>
              </Stack>
            </Box>
          ))}
        </Stack>
      )}
      <Stack spacing={1}>
        <Typography variant="subtitle2" fontWeight={800}>
          候选条目
        </Typography>
        {candidates.length === 0 ? (
          <EmptyText>暂无可用知识库候选</EmptyText>
        ) : (
          candidates.map((candidate) => {
            const coverage = candidate.indexCoverage;
            return (
              <Box key={candidate.knowledgeBaseId} sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
                <Stack spacing={0.75}>
                  <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
                    <Chip size="small" label={candidate.knowledgeBaseName || candidate.knowledgeBaseId} color={response.recommendedKnowledgeBaseIds.includes(candidate.knowledgeBaseId) ? 'success' : 'default'} />
                    <Chip size="small" variant="outlined" label={`mode ${campaignKnowledgeRetrievalModeLabel(candidate.retrievalMode)}`} />
                    <Chip size="small" variant="outlined" label={`score ${candidate.score ?? 0}`} />
                    <Chip size="small" variant="outlined" label={`vector ${campaignKnowledgeScoreText(candidate.vectorScore)}`} />
                    <Chip size="small" variant="outlined" label={`keyword ${candidate.keywordScore ?? 0}`} />
                    <Chip size="small" variant="outlined" label={`${candidate.matchedChunkIds?.length ?? 0} 个片段`} />
                  </Stack>
                  <Typography variant="caption" color="text.secondary" sx={wrappingTextSx}>
                    覆盖：向量 {coverage?.readyVectorChunks ?? 0} / 关键词 {coverage?.keywordOnlyChunks ?? 0} / 失败 {coverage?.failedVectorChunks ?? 0} / 总计 {coverage?.totalChunks ?? 0}
                  </Typography>
                  {candidate.warnings?.length ? <Alert severity="warning">{candidate.warnings.join(' / ')}</Alert> : null}
                  {candidate.knowledgeBaseDescription && (
                    <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                      {candidate.knowledgeBaseDescription}
                    </Typography>
                  )}
                  {candidate.evidence?.slice(0, 2).map((evidence) => (
                    <Box key={evidence.chunkId} sx={{ bgcolor: 'action.hover', borderRadius: 1, p: 1 }}>
                      <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
                        <Typography variant="caption" fontWeight={800} sx={wrappingTextSx}>
                          {evidence.title || evidence.chunkId}
                        </Typography>
                        {evidence.retrievalMode && <Chip size="small" variant="outlined" label={campaignKnowledgeRetrievalModeLabel(evidence.retrievalMode)} />}
                        {typeof evidence.score === 'number' && <Chip size="small" variant="outlined" label={campaignKnowledgeScoreText(evidence.score)} />}
                      </Stack>
                      <Typography variant="caption" color="text.secondary" sx={{ ...secondaryTextSx, display: 'block' }}>
                        {evidence.snippet}
                      </Typography>
                    </Box>
                  ))}
                </Stack>
              </Box>
            );
          })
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
