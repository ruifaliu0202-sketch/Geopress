import {
  Box,
  Button,
  Chip,
  Divider,
  Drawer,
  IconButton,
  Stack,
  Typography,
} from '@mui/material';
import CloseIcon from '@mui/icons-material/Close';
import PublishedWithChangesOutlinedIcon from '@mui/icons-material/PublishedWithChangesOutlined';
import type { Content, ContentStatus, WorkspaceData } from '../../types';
import { accountName, formatDate, knowledgeBaseName, platformName } from '../../utils/formatters';

const contentStatusMap: Record<ContentStatus, { label: string; color: 'default' | 'info' | 'warning' | 'success' | 'error' }> = {
  draft: { label: '草稿', color: 'default' },
  review: { label: '待审核', color: 'warning' },
  approved: { label: '已通过', color: 'success' },
  scheduled: { label: '已排程', color: 'info' },
  published: { label: '已发布', color: 'success' },
  failed: { label: '失败', color: 'error' },
  archived: { label: '已归档', color: 'default' },
};

export function ContentDetailDrawer({
  open,
  content,
  data,
  onClose,
  onPreparePublish,
}: {
  open: boolean;
  content: Content | null;
  data: WorkspaceData;
  onClose: () => void;
  onPreparePublish?: (contentId: string) => void;
}) {
  const status = content ? contentStatusMap[content.status] : null;
  const attributedAccount = content?.attributedMediaAccountId
    ? data.mediaAccounts.find((account) => account.id === content.attributedMediaAccountId)
    : undefined;
  const metadataPlatformId = metadataText(content?.attributionMetadata, 'platformId');
  const effectivePlatformId = attributedAccount?.platformId || metadataPlatformId;
  const canPreparePublish = Boolean(content && onPreparePublish && (content.status === 'draft' || content.status === 'approved'));
  const metadataEntries = visibleMetadataEntries(content?.attributionMetadata);

  return (
    <Drawer anchor="right" open={open} onClose={onClose} sx={{ zIndex: (theme) => theme.zIndex.modal + 2 }}>
      <Box sx={{ width: { xs: '100vw', sm: 560 }, maxWidth: '100vw', p: 2 }}>
        {content && (
          <Stack spacing={2.25}>
            <Stack direction="row" alignItems="flex-start" justifyContent="space-between" spacing={1.5}>
              <Box sx={{ minWidth: 0 }}>
                <Typography variant="h2" sx={{ overflowWrap: 'anywhere' }}>
                  {content.title || '未命名内容'}
                </Typography>
                <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap sx={{ mt: 1 }}>
                  {status && <Chip size="small" label={status.label} color={status.color} />}
                  <Chip size="small" variant="outlined" label={contentSourceLabel(content.source)} />
                  {effectivePlatformId && (
                    <Chip size="small" variant="outlined" label={platformName(data.mediaPlatforms, effectivePlatformId)} />
                  )}
                </Stack>
              </Box>
              <IconButton onClick={onClose} aria-label="关闭内容详情">
                <CloseIcon />
              </IconButton>
            </Stack>

            {canPreparePublish && (
              <Button
                variant="contained"
                startIcon={<PublishedWithChangesOutlinedIcon />}
                onClick={() => {
                  onClose();
                  onPreparePublish?.(content.id);
                }}
                sx={{ alignSelf: { xs: 'stretch', sm: 'flex-start' } }}
              >
                准备发布
              </Button>
            )}

            <ContentDetailSection title="基础信息">
              <DetailRow label="内容 ID" value={content.id} />
              <DetailRow label="知识库" value={content.knowledgeBaseId ? knowledgeBaseName(data.knowledgeBases, content.knowledgeBaseId) : '未关联'} />
              <DetailRow label="媒体账号" value={content.attributedMediaAccountId ? accountName(data.mediaAccounts, content.attributedMediaAccountId) : '未关联'} />
              <DetailRow label="作者" value={content.author || '-'} />
              <DetailRow label="更新时间" value={formatDate(content.updatedAt)} />
            </ContentDetailSection>

            <ContentDetailSection title="关键词">
              {content.keywords.length > 0 ? (
                <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                  {content.keywords.map((keyword) => (
                    <Chip key={keyword} size="small" variant="outlined" label={keyword} />
                  ))}
                </Stack>
              ) : (
                <Typography color="text.secondary">无关键词</Typography>
              )}
            </ContentDetailSection>

            <ContentDetailSection title="摘要">
              <Typography sx={{ overflowWrap: 'anywhere', whiteSpace: 'pre-wrap' }}>{content.summary || '无摘要'}</Typography>
            </ContentDetailSection>

            <ContentDetailSection title="正文">
              <Box
                sx={{
                  border: '1px solid',
                  borderColor: 'divider',
                  borderRadius: 1,
                  bgcolor: 'background.default',
                  p: 1.5,
                  maxHeight: '42vh',
                  overflow: 'auto',
                }}
              >
                <Typography sx={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere', lineHeight: 1.75 }}>
                  {content.body || '暂无正文'}
                </Typography>
              </Box>
            </ContentDetailSection>

            <ContentDetailSection title="生成归因">
              <DetailRow label="来源" value={content.source || '-'} />
              <DetailRow label="内容类型" value={metadataText(content.attributionMetadata, 'contentType') || '-'} />
              <DetailRow label="发布格式" value={metadataText(content.attributionMetadata, 'publishFormatId') || '-'} />
              <DetailRow label="写作技能" value={metadataText(content.attributionMetadata, 'writingSkillId') || '-'} />
              <DetailRow label="知识范围" value={knowledgeScopeLabel(metadataText(content.attributionMetadata, 'knowledgeScopeMode'))} />
              {metadataEntries.length > 0 && (
                <>
                  <Divider />
                  <Stack spacing={0.75}>
                    {metadataEntries.map(([key, value]) => (
                      <DetailRow key={key} label={key} value={value} />
                    ))}
                  </Stack>
                </>
              )}
            </ContentDetailSection>
          </Stack>
        )}
      </Box>
    </Drawer>
  );
}

function ContentDetailSection({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <Stack spacing={1.25} sx={{ minWidth: 0 }}>
      <Typography fontWeight={800}>{title}</Typography>
      {children}
    </Stack>
  );
}

function DetailRow({ label, value }: { label: string; value: string }) {
  return (
    <Stack direction={{ xs: 'column', sm: 'row' }} spacing={0.75} justifyContent="space-between" sx={{ minWidth: 0 }}>
      <Typography variant="body2" color="text.secondary" sx={{ flexShrink: 0 }}>
        {label}
      </Typography>
      <Typography variant="body2" fontWeight={700} sx={{ textAlign: { xs: 'left', sm: 'right' }, overflowWrap: 'anywhere', minWidth: 0 }}>
        {value || '-'}
      </Typography>
    </Stack>
  );
}

function contentSourceLabel(source: string) {
  if (source === 'manual') {
    return '手动创建';
  }
  if (source.startsWith('ai_')) {
    return 'AI 创作';
  }
  return source || '未知来源';
}

function metadataText(metadata: Record<string, unknown> | undefined, key: string) {
  const value = metadata?.[key];
  if (typeof value === 'string') {
    return value.trim();
  }
  if (typeof value === 'number' || typeof value === 'boolean') {
    return String(value);
  }
  return '';
}

function visibleMetadataEntries(metadata: Record<string, unknown> | undefined): Array<[string, string]> {
  const hiddenKeys = new Set(['contentType', 'publishFormatId', 'writingSkillId', 'knowledgeScopeMode', 'platformId']);
  return Object.entries(metadata ?? {})
    .filter(([key, value]) => !hiddenKeys.has(key) && value !== null && value !== undefined && typeof value !== 'object')
    .map(([key, value]) => [key, String(value)]);
}

function knowledgeScopeLabel(value: string) {
  if (value === 'none') {
    return '不使用知识库';
  }
  if (value === 'selected') {
    return '指定知识库';
  }
  if (value === 'auto') {
    return '自动选择';
  }
  return value || '-';
}
