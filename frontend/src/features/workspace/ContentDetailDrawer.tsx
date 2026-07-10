import { useCallback, useEffect, useRef, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  ButtonBase,
  Chip,
  CircularProgress,
  Divider,
  Drawer,
  IconButton,
  Stack,
  Tab,
  Tabs,
  Typography,
} from '@mui/material';
import ArticleOutlinedIcon from '@mui/icons-material/ArticleOutlined';
import AutoAwesomeOutlinedIcon from '@mui/icons-material/AutoAwesomeOutlined';
import CloseIcon from '@mui/icons-material/Close';
import DevicesOtherOutlinedIcon from '@mui/icons-material/DevicesOtherOutlined';
import EventAvailableOutlinedIcon from '@mui/icons-material/EventAvailableOutlined';
import PublishedWithChangesOutlinedIcon from '@mui/icons-material/PublishedWithChangesOutlined';
import RefreshIcon from '@mui/icons-material/Refresh';
import { ApiRequestError, createPublishBatch, fetchContentVariant, fetchContentVariants, generateContentVariants } from '../../api';
import { selectedSurfaceSx } from '../../components/surfaceStyles';
import type {
  Content,
  ContentStatus,
  ContentVariant,
  ContentVariantGenerationOutcome,
  ContentVariantStatus,
  ContentVariantTarget,
  CreatePublishBatchPayload,
  CreatePublishBatchResponse,
  WorkspaceData,
} from '../../types';
import { accountName, formatDate, knowledgeBaseName, platformName } from '../../utils/formatters';
import { ContentVariantTargetDialog } from './ContentVariantTargetDialog';
import { ContentVariantBatchScheduleDialog } from './ContentVariantBatchScheduleDialog';
import { platformPublishFormatOption } from './contentFormatModel';
import { createPublishBatchIdempotencyKey, publishBatchPayloadFingerprint } from './publishBatchModel';
import { CreationPerformancePanel } from './CreationPerformancePanel';

const contentStatusMap: Record<ContentStatus, { label: string; color: StatusChipColor }> = {
  draft: { label: '草稿', color: 'default' },
  review: { label: '待审核', color: 'warning' },
  approved: { label: '已通过', color: 'success' },
  scheduled: { label: '已排程', color: 'info' },
  published: { label: '已发布', color: 'success' },
  failed: { label: '失败', color: 'error' },
  archived: { label: '已归档', color: 'default' },
};

const contentVariantStatusMap: Record<ContentVariantStatus, { label: string; color: StatusChipColor }> = {
  draft: { label: '草稿', color: 'default' },
  review: { label: '待审核', color: 'warning' },
  ready: { label: '可用', color: 'success' },
  scheduled: { label: '已排程', color: 'info' },
  published: { label: '已发布', color: 'success' },
  failed: { label: '失败', color: 'error' },
  archived: { label: '已归档', color: 'default' },
};

type StatusChipColor = 'default' | 'info' | 'warning' | 'success' | 'error';
type ContentDetailTab = 'master' | 'variants';

export function ContentDetailDrawer({
  open,
  content,
  data,
  token,
  workspaceId,
  onClose,
  onPreparePublish,
  onScheduled,
}: {
  open: boolean;
  content: Content | null;
  data: WorkspaceData;
  token: string;
  workspaceId: string;
  onClose: () => void;
  onPreparePublish?: (contentId: string) => void;
  onScheduled?: () => void;
}) {
  const [activeTab, setActiveTab] = useState<ContentDetailTab>('master');
  const [variants, setVariants] = useState<ContentVariant[]>([]);
  const [variantsLoading, setVariantsLoading] = useState(false);
  const [variantsError, setVariantsError] = useState<string | null>(null);
  const [selectedVariantId, setSelectedVariantId] = useState('');
  const [selectedVariant, setSelectedVariant] = useState<ContentVariant | null>(null);
  const [variantDetailLoading, setVariantDetailLoading] = useState(false);
  const [variantDetailError, setVariantDetailError] = useState<string | null>(null);
  const [targetDialogOpen, setTargetDialogOpen] = useState(false);
  const [variantGenerationSubmitting, setVariantGenerationSubmitting] = useState(false);
  const [variantGenerationError, setVariantGenerationError] = useState<string | null>(null);
  const [variantGenerationOutcomes, setVariantGenerationOutcomes] = useState<ContentVariantGenerationOutcome[]>([]);
  const [batchDialogOpen, setBatchDialogOpen] = useState(false);
  const [batchSubmitting, setBatchSubmitting] = useState(false);
  const [batchError, setBatchError] = useState<string | null>(null);
  const [batchResponse, setBatchResponse] = useState<CreatePublishBatchResponse | null>(null);
  const [batchRefreshPending, setBatchRefreshPending] = useState(false);
  const batchRequestIdentity = useRef<{ fingerprint: string; idempotencyKey: string } | null>(null);

  useEffect(() => {
    setActiveTab('master');
    setVariants([]);
    setVariantsError(null);
    setSelectedVariantId('');
    setSelectedVariant(null);
    setVariantDetailError(null);
    setTargetDialogOpen(false);
    setVariantGenerationError(null);
    setVariantGenerationOutcomes([]);
    setBatchDialogOpen(false);
    setBatchError(null);
    setBatchResponse(null);
    setBatchRefreshPending(false);
    batchRequestIdentity.current = null;
  }, [content?.id, open]);

  const loadVariants = useCallback(async (preferredVariantId?: string) => {
    if (!content) {
      return;
    }
    setVariantsLoading(true);
    setVariantsError(null);
    try {
      const items = await fetchContentVariants(token, workspaceId, content.id);
      setVariants(items);
      setSelectedVariantId((current) => {
        if (preferredVariantId && items.some((item) => item.id === preferredVariantId)) {
          return preferredVariantId;
        }
        if (items.some((item) => item.id === current)) {
          return current;
        }
        return items[0]?.id ?? '';
      });
      if (items.length === 0) {
        setSelectedVariant(null);
      }
    } catch (error) {
      setVariantsError(errorMessage(error, '渠道变体加载失败'));
    } finally {
      setVariantsLoading(false);
    }
  }, [content, token, workspaceId]);

  useEffect(() => {
    if (open && content && activeTab === 'variants') {
      void loadVariants();
    }
  }, [activeTab, content, loadVariants, open]);

  useEffect(() => {
    if (!open || activeTab !== 'variants' || !selectedVariantId) {
      setSelectedVariant(null);
      setVariantDetailError(null);
      return;
    }
    let active = true;
    const listedVariant = variants.find((item) => item.id === selectedVariantId) ?? null;
    setSelectedVariant(listedVariant);
    setVariantDetailLoading(true);
    setVariantDetailError(null);
    fetchContentVariant(token, workspaceId, selectedVariantId)
      .then((item) => {
        if (active) {
          setSelectedVariant(item);
        }
      })
      .catch((error: unknown) => {
        if (active) {
          setVariantDetailError(errorMessage(error, '渠道变体详情加载失败'));
        }
      })
      .finally(() => {
        if (active) {
          setVariantDetailLoading(false);
        }
      });
    return () => {
      active = false;
    };
  }, [activeTab, open, selectedVariantId, token, variants, workspaceId]);

  const submitVariantGeneration = async (targets: ContentVariantTarget[]) => {
    if (!content) {
      return;
    }
    setVariantGenerationSubmitting(true);
    setVariantGenerationError(null);
    try {
      const response = await generateContentVariants(token, workspaceId, content.id, { targets });
      setVariantGenerationOutcomes(response.outcomes);
      setTargetDialogOpen(false);
      const selectedId = response.outcomes.find((outcome) => outcome.variant)?.variant?.id;
      await loadVariants(selectedId);
    } catch (error) {
      setVariantGenerationError(errorMessage(error, '渠道变体生成失败'));
    } finally {
      setVariantGenerationSubmitting(false);
    }
  };

  const submitPublishBatch = async (payload: CreatePublishBatchPayload) => {
    const fingerprint = publishBatchPayloadFingerprint(payload);
    const currentIdentity = batchRequestIdentity.current;
    const idempotencyKey = currentIdentity?.fingerprint === fingerprint
      ? currentIdentity.idempotencyKey
      : createPublishBatchIdempotencyKey();
    if (currentIdentity?.fingerprint !== fingerprint) {
      setBatchResponse(null);
    }
    batchRequestIdentity.current = { fingerprint, idempotencyKey };
    setBatchSubmitting(true);
    setBatchError(null);
    try {
      const response = await createPublishBatch(token, workspaceId, payload, idempotencyKey);
      batchRequestIdentity.current = null;
      setBatchResponse(response);
      if (response.outcomes.some((outcome) => outcome.status === 'queued' || outcome.status === 'manual_pending')) {
        await loadVariants(selectedVariantId);
        setBatchRefreshPending(true);
      }
    } catch (error) {
      if (error instanceof ApiRequestError && error.status < 500) {
        batchRequestIdentity.current = null;
      }
      setBatchError(errorMessage(error, '批量排程失败'));
    } finally {
      setBatchSubmitting(false);
    }
  };

  const status = content ? contentStatusMap[content.status] : null;
  const attributedAccount = content?.attributedMediaAccountId
    ? data.mediaAccounts.find((account) => account.id === content.attributedMediaAccountId)
    : undefined;
  const metadataPlatformId = metadataText(content?.attributionMetadata, 'platformId');
  const effectivePlatformId = attributedAccount?.platformId || metadataPlatformId;
  const canPreparePublish = Boolean(content && onPreparePublish && (content.status === 'draft' || content.status === 'approved'));

  return (
    <>
      <Drawer
        anchor="right"
        open={open}
        onClose={onClose}
        sx={{ zIndex: (theme) => targetDialogOpen || batchDialogOpen ? theme.zIndex.modal - 1 : theme.zIndex.modal + 2 }}
      >
        <Box sx={{ width: { xs: '100vw', sm: 680 }, maxWidth: '100vw', p: 2 }}>
          {content && (
            <Stack spacing={2}>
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

              <Tabs
                value={activeTab}
                onChange={(_, value: ContentDetailTab) => setActiveTab(value)}
                variant="fullWidth"
                sx={{ minHeight: 42, '& .MuiTab-root': { minHeight: 42, fontWeight: 800 } }}
              >
                <Tab value="master" icon={<ArticleOutlinedIcon fontSize="small" />} iconPosition="start" label="主草稿" />
                <Tab
                  value="variants"
                  icon={<DevicesOtherOutlinedIcon fontSize="small" />}
                  iconPosition="start"
                  label={variants.length > 0 ? `渠道变体 ${variants.length}` : '渠道变体'}
                />
              </Tabs>

              {activeTab === 'master' ? (
                <MasterContentDetail
                  content={content}
                  data={data}
                  canPreparePublish={canPreparePublish}
                  onPreparePublish={() => {
                    onClose();
                    onPreparePublish?.(content.id);
                  }}
                />
              ) : (
                <ContentVariantsDetail
                  variants={variants}
                  loading={variantsLoading}
                  error={variantsError}
                  selectedVariantId={selectedVariantId}
                  selectedVariant={selectedVariant}
                  detailLoading={variantDetailLoading}
                  detailError={variantDetailError}
                  outcomes={variantGenerationOutcomes}
                  data={data}
                  token={token}
                  workspaceId={workspaceId}
                  onSelect={setSelectedVariantId}
                  onRetry={() => void loadVariants()}
                  onGenerate={() => {
                    setVariantGenerationError(null);
                    setTargetDialogOpen(true);
                  }}
                  onBatchSchedule={() => {
                    setBatchError(null);
                    setBatchResponse(null);
                    setBatchDialogOpen(true);
                  }}
                />
              )}
            </Stack>
          )}
        </Box>
      </Drawer>
      <ContentVariantTargetDialog
        open={targetDialogOpen}
        data={data}
        submitting={variantGenerationSubmitting}
        error={variantGenerationError}
        onClose={() => {
          setTargetDialogOpen(false);
          setVariantGenerationError(null);
        }}
        onSubmit={(targets) => void submitVariantGeneration(targets)}
      />
      <ContentVariantBatchScheduleDialog
        open={batchDialogOpen}
        variants={variants}
        preferredVariantId={selectedVariantId}
        data={data}
        submitting={batchSubmitting}
        error={batchError}
        response={batchResponse}
        onClose={() => {
          setBatchDialogOpen(false);
          setBatchError(null);
          if (batchRefreshPending) {
            setBatchRefreshPending(false);
            onScheduled?.();
          }
        }}
        onSubmit={(payload) => void submitPublishBatch(payload)}
      />
    </>
  );
}

function MasterContentDetail({
  content,
  data,
  canPreparePublish,
  onPreparePublish,
}: {
  content: Content;
  data: WorkspaceData;
  canPreparePublish: boolean;
  onPreparePublish: () => void;
}) {
  const metadataEntries = visibleMetadataEntries(content.attributionMetadata);
  return (
    <Stack spacing={2.25}>
      {canPreparePublish && (
        <Button
          variant="contained"
          startIcon={<PublishedWithChangesOutlinedIcon />}
          onClick={onPreparePublish}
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
      <KeywordSection keywords={content.keywords} />
      <ContentCopy summary={content.summary} body={content.body} />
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
  );
}

function ContentVariantsDetail({
  variants,
  loading,
  error,
  selectedVariantId,
  selectedVariant,
  detailLoading,
  detailError,
  outcomes,
  data,
  token,
  workspaceId,
  onSelect,
  onRetry,
  onGenerate,
  onBatchSchedule,
}: {
  variants: ContentVariant[];
  loading: boolean;
  error: string | null;
  selectedVariantId: string;
  selectedVariant: ContentVariant | null;
  detailLoading: boolean;
  detailError: string | null;
  outcomes: ContentVariantGenerationOutcome[];
  data: WorkspaceData;
  token: string;
  workspaceId: string;
  onSelect: (variantId: string) => void;
  onRetry: () => void;
  onGenerate: () => void;
  onBatchSchedule: () => void;
}) {
  return (
    <Stack spacing={1.75}>
      <Stack direction={{ xs: 'column', sm: 'row' }} justifyContent="space-between" alignItems={{ xs: 'stretch', sm: 'center' }} spacing={1}>
        <Typography fontWeight={800}>渠道适配稿</Typography>
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={0.75}>
          <Button
            variant="outlined"
            size="small"
            startIcon={<EventAvailableOutlinedIcon />}
            onClick={onBatchSchedule}
            disabled={variants.length === 0}
          >
            批量排程
          </Button>
          <Button variant="contained" size="small" startIcon={<AutoAwesomeOutlinedIcon />} onClick={onGenerate}>
            生成渠道变体
          </Button>
        </Stack>
      </Stack>
      {outcomes.length > 0 && <VariantGenerationOutcomeAlert outcomes={outcomes} data={data} />}
      {error && (
        <Alert
          severity="error"
          action={(
            <IconButton color="inherit" size="small" aria-label="重新加载渠道变体" onClick={onRetry}>
              <RefreshIcon fontSize="small" />
            </IconButton>
          )}
        >
          {error}
        </Alert>
      )}
      {loading && variants.length === 0 ? (
        <Stack direction="row" spacing={1} alignItems="center" sx={{ py: 4, justifyContent: 'center' }}>
          <CircularProgress size={22} />
          <Typography color="text.secondary">正在加载渠道变体</Typography>
        </Stack>
      ) : variants.length === 0 && !error ? (
        <Stack alignItems="center" spacing={1} sx={{ py: 5 }}>
          <DevicesOtherOutlinedIcon color="disabled" sx={{ fontSize: 38 }} />
          <Typography fontWeight={800}>暂无渠道变体</Typography>
        </Stack>
      ) : (
        <Box
          sx={{
            display: 'grid',
            gridTemplateColumns: { xs: 'minmax(0, 1fr)', sm: '220px minmax(0, 1fr)' },
            gap: 1.5,
            alignItems: 'start',
            minWidth: 0,
          }}
        >
          <Stack spacing={0.75} sx={{ minWidth: 0 }}>
            {variants.map((variant) => {
              const platform = data.mediaPlatforms.find((item) => item.id === variant.platformId);
              const format = platformPublishFormatOption(platform, variant.publishFormatId);
              const status = contentVariantStatusMap[variant.status];
              return (
                <ButtonBase
                  key={variant.id}
                  onClick={() => onSelect(variant.id)}
                  aria-pressed={selectedVariantId === variant.id}
                  sx={[
                    {
                      display: 'block',
                      width: '100%',
                      minWidth: 0,
                      p: 1.25,
                      border: '1px solid',
                      borderRadius: 1,
                      textAlign: 'left',
                    },
                    selectedSurfaceSx(selectedVariantId === variant.id),
                  ]}
                >
                  <Stack spacing={0.75} sx={{ minWidth: 0 }}>
                    <Typography fontWeight={800} noWrap title={variant.title}>
                      {platformName(data.mediaPlatforms, variant.platformId)}
                    </Typography>
                    <Typography variant="body2" color="text.secondary" noWrap>
                      {format?.label ?? variant.publishFormatId}
                    </Typography>
                    <Stack direction="row" spacing={0.5} flexWrap="wrap" useFlexGap>
                      <Chip size="small" color={status.color} label={status.label} />
                      {variant.mediaAccountId && <Chip size="small" variant="outlined" label={accountName(data.mediaAccounts, variant.mediaAccountId)} />}
                    </Stack>
                  </Stack>
                </ButtonBase>
              );
            })}
          </Stack>
          <Box sx={{ minWidth: 0 }}>
            {detailError && <Alert severity="error">{detailError}</Alert>}
            {detailLoading && !selectedVariant ? (
              <Stack direction="row" spacing={1} alignItems="center" sx={{ py: 4, justifyContent: 'center' }}>
                <CircularProgress size={22} />
                <Typography color="text.secondary">正在加载变体详情</Typography>
              </Stack>
            ) : selectedVariant ? (
              <ContentVariantDetail
                variant={selectedVariant}
                data={data}
                token={token}
                workspaceId={workspaceId}
              />
            ) : !detailError ? (
              <Typography color="text.secondary">未选择渠道变体</Typography>
            ) : null}
          </Box>
        </Box>
      )}
    </Stack>
  );
}

function ContentVariantDetail({
  variant,
  data,
  token,
  workspaceId,
}: {
  variant: ContentVariant;
  data: WorkspaceData;
  token: string;
  workspaceId: string;
}) {
  const platform = data.mediaPlatforms.find((item) => item.id === variant.platformId);
  const format = platformPublishFormatOption(platform, variant.publishFormatId);
  const status = contentVariantStatusMap[variant.status];
  const capabilityLabel = format?.capabilityFormat === 'image'
    ? '需补齐图片后人工发布'
    : format?.publishingCapability === 'automatic'
      ? '支持自动发布'
      : '需人工发布';
  return (
    <Stack spacing={2} sx={{ minWidth: 0 }}>
      <Stack spacing={0.75}>
        <Typography variant="h6" fontWeight={800} sx={{ overflowWrap: 'anywhere' }}>
          {variant.title || '未命名渠道变体'}
        </Typography>
        <Stack direction="row" spacing={0.5} flexWrap="wrap" useFlexGap>
          <Chip size="small" color={status.color} label={status.label} />
          <Chip size="small" variant="outlined" label={format?.label ?? variant.publishFormatId} />
          <Chip
            size="small"
            variant="outlined"
            color={format?.publishingCapability === 'automatic' && format.capabilityFormat !== 'image' ? 'success' : 'warning'}
            label={capabilityLabel}
          />
        </Stack>
      </Stack>
      <ContentDetailSection title="目标信息">
        <DetailRow label="平台" value={platformName(data.mediaPlatforms, variant.platformId)} />
        <DetailRow label="媒体账号" value={variant.mediaAccountId ? accountName(data.mediaAccounts, variant.mediaAccountId) : '未绑定'} />
        <DetailRow label="发布格式" value={format?.label ?? variant.publishFormatId} />
        <DetailRow label="更新时间" value={formatDate(variant.updatedAt)} />
      </ContentDetailSection>
      <KeywordSection keywords={variant.keywords} />
      <ContentCopy summary={variant.summary} body={variant.body} />
      <ContentDetailSection title="生成归因">
        <DetailRow label="来源" value={contentVariantSourceLabel(variant.source)} />
        <DetailRow label="生成请求" value={variant.generationRequestId || '-'} />
        <DetailRow label="生成 Run" value={variant.generationRunId || '-'} />
      </ContentDetailSection>
      <CreationPerformancePanel key={variant.id} token={token} workspaceId={workspaceId} variantId={variant.id} />
    </Stack>
  );
}

function VariantGenerationOutcomeAlert({ outcomes, data }: { outcomes: ContentVariantGenerationOutcome[]; data: WorkspaceData }) {
  const created = outcomes.filter((outcome) => outcome.status === 'created').length;
  const reused = outcomes.filter((outcome) => outcome.status === 'reused').length;
  const failed = outcomes.filter((outcome) => outcome.status === 'failed');
  return (
    <Alert severity={failed.length === outcomes.length ? 'error' : failed.length > 0 ? 'warning' : 'success'}>
      <Stack spacing={0.5}>
        <Typography variant="body2">已创建 {created} 个，复用 {reused} 个，失败 {failed.length} 个。</Typography>
        {failed.map((outcome, index) => (
          <Typography key={`${targetLabel(outcome.target, data)}-${index}`} variant="caption" sx={{ overflowWrap: 'anywhere' }}>
            {targetLabel(outcome.target, data)}：{outcome.error || '生成失败'}
          </Typography>
        ))}
      </Stack>
    </Alert>
  );
}

function KeywordSection({ keywords }: { keywords: string[] }) {
  return (
    <ContentDetailSection title="关键词">
      {keywords.length > 0 ? (
        <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
          {keywords.map((keyword) => (
            <Chip key={keyword} size="small" variant="outlined" label={keyword} />
          ))}
        </Stack>
      ) : (
        <Typography color="text.secondary">无关键词</Typography>
      )}
    </ContentDetailSection>
  );
}

function ContentCopy({ summary, body }: { summary: string; body: string }) {
  return (
    <>
      <ContentDetailSection title="摘要">
        <Typography sx={{ overflowWrap: 'anywhere', whiteSpace: 'pre-wrap' }}>{summary || '无摘要'}</Typography>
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
            {body || '暂无正文'}
          </Typography>
        </Box>
      </ContentDetailSection>
    </>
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

function targetLabel(target: ContentVariantTarget, data: WorkspaceData) {
  const platform = data.mediaPlatforms.find((item) => item.id === target.platformId);
  const format = platformPublishFormatOption(platform, target.publishFormatId);
  const account = target.mediaAccountId ? accountName(data.mediaAccounts, target.mediaAccountId) : '';
  return [platformName(data.mediaPlatforms, target.platformId), format?.label ?? target.publishFormatId, account].filter(Boolean).join(' / ');
}

function errorMessage(error: unknown, fallback: string) {
  return error instanceof Error && error.message ? error.message : fallback;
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

function contentVariantSourceLabel(source: string) {
  if (source === 'manual_variant') {
    return '人工渠道适配';
  }
  if (source === 'ai_channel_variant' || source === 'generated_variant') {
    return 'AI 渠道适配';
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
