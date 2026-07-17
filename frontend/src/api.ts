import type {
  AgencyClientRelation,
  ApprovalTask,
  ApprovalWorkflow,
  BrandAsset,
  BrandGuardrail,
  CompleteOnboardingPayload,
  CompleteOnboardingResponse,
  ComplianceCheck,
  Content,
  ContentVariant,
  GenerateContentVariantsPayload,
  GenerateContentVariantsResponse,
  ContentMetric,
  CreationPerformanceResponse,
  CreateAgencyClientRelationPayload,
  CreateApprovalWorkflowPayload,
  CreateApprovalWorkflowResponse,
  CreateBrandAssetPayload,
  CreateBrandGuardrailPayload,
  CreateContentPayload,
  ContentGenerationRunEvent,
  ContentGenerationRunResponse,
  CreateKnowledgeBasePayload,
  CreateMediaAccountPayload,
  CreatePublishBatchPayload,
  CreatePublishBatchResponse,
  CreatePublishJobPayload,
  CreatePublishJobResponse,
  CreatePublishSchedulePayload,
  GenerateReportPackagePayload,
  GenerateContentPayload,
  GenerateContentResponse,
  GenerateCampaignCalendarItemContentPayload,
  GenerateCampaignCalendarItemContentResponse,
  InstalledSkillPackage,
  CreateKnowledgeAssetFromTextPayload,
  CreateKnowledgeAssetResponse,
  KnowledgeBase,
  KnowledgeAsset,
  KnowledgeChunk,
  KnowledgeProcessingTask,
  KnowledgeTrash,
  LoginResponse,
  MediaAccount,
  MediaAccountBulkOperationPayload,
  MediaAccountBulkOperationResponse,
  MediaAccountMatrixItem,
  MediaAccountPublishWorkloadPage,
  MatrixAlert,
  MatrixAlertEvent,
  MatrixAlertPage,
  MatrixAlertRuleType,
  MatrixAlertSeverity,
  MatrixAlertStatus,
  MatrixAnalysisDimension,
  MatrixAnalysisQuery,
  MatrixAnalysisResult,
  MatrixReportCadence,
  MatrixReportDefinition,
  MatrixReportSnapshot,
  MatrixIntelligenceInsight,
  MatrixIntelligenceObservation,
  MatrixIntelligenceObservationInput,
  MatrixIntelligenceRun,
  MatrixIntelligenceTarget,
  MatrixIntelligenceWatchlist,
  MatrixIntelligenceWatchType,
  MediaAccountOperationAudit,
  MediaAccountMetricSnapshot,
  MetricHistoryResponse,
  MediaAccountSyncJob,
  MediaPlatform,
  PatchMediaAccountProfilePayload,
  PatchMediaAccountProfileResponse,
  Overview,
  ConfirmPublishPayload,
  PreparePublishPayload,
  PreparePublishResponse,
  PublishJobRunResponse,
  PublishJobRunStreamEvent,
  RequestMediaAccountSyncPayload,
  ProcessApprovalTaskPayload,
  ReportPackage,
  RunPublishJobPayload,
  RunPublishJobResponse,
  SkillPackageMarketplaceItem,
  SkillPackageUsageMetric,
  StartMediaAccountBrowserLoginPayload,
  StartMediaAccountBrowserLoginResponse,
  CompleteMediaAccountBrowserLoginPayload,
  MediaAccountAuthActionPayload,
  MediaAccountAuthStatusResponse,
  StartMediaAccountAuthResponse,
  WorkspaceMember,
  CreateCreatorCampaignBriefPayload,
  CreateCreatorOrderPayload,
  CreateCreatorOrderResponse,
  CreateCreatorShortlistPayload,
  StrategyRecommendation,
  SubmitComplianceCheckPayload,
  PublishJob,
  PublishSchedule,
  Campaign,
  CampaignCalendarItem,
  CampaignGoalBriefWorkflowResponse,
  CampaignAccountResourceWorkflowResponse,
  CampaignContentGenerationWorkflowResponse,
  CampaignContentMaterializationWorkflowResponse,
  CampaignContentPlanWorkflowResponse,
  CampaignKnowledgeContextWorkflowResponse,
  CampaignPublishMaterializationWorkflowResponse,
  CampaignPublishPlanWorkflowResponse,
  ApplyCampaignOptimizationSuggestionPayload,
  ApplyCampaignOptimizationSuggestionResponse,
  CampaignContentEnrollmentResponse,
  CampaignCopyResponse,
  CampaignCalendarItemPublishLinkResponse,
  CampaignPlanConfirmationResponse,
  CampaignPlanDraftResponse,
  CampaignOptimizationSuggestionsResponse,
  CampaignReportSummary,
  CampaignTopic,
  CreateCampaignPayload,
  AgentSessionResponse,
  CreateAgentSessionPayload,
  CreateCampaignGoalBriefWorkflowPayload,
  UpdateCampaignPayload,
  ConfirmCampaignGoalBriefPayload,
  CreateCampaignKnowledgeContextPayload,
  ContinueCampaignKnowledgeContextPayload,
  CreateCampaignAccountResourcePayload,
  ContinueCampaignAccountResourcePayload,
  ConfirmCampaignContentGenerationPayload,
  ConfirmCampaignPublishPlanPayload,
  CreateCampaignContentGenerationPayload,
  CreateCampaignContentPlanPayload,
  CreateCampaignPublishPlanPayload,
  ContinueCampaignContentPlanPayload,
  MaterializeCampaignContentPayload,
  CreateCampaignCalendarItemPayload,
  CreateCampaignCalendarItemPublishLinkPayload,
  CreateCampaignCopyPayload,
  CreateCampaignPlanConfirmationPayload,
  CreateCampaignPlanDraftPayload,
  CreateCampaignTopicPayload,
  RegenerateCampaignGoalBriefPayload,
  EnrollCampaignContentPayload,
  Creator,
  CreatorCampaignBrief,
  CreatorComplianceEvidence,
  CreatorDeliverable,
  CreatorDetail,
  CreatorOrder,
  CreatorSettlement,
  CreatorShortlist,
  RecordCreatorPublicationProofPayload,
  RecordCreatorPublicationProofResponse,
  RegisterPayload,
  ReviewCreatorDeliverablePayload,
  SubscriptionPlan,
  SubmitCreatorDeliverablePayload,
  UploadKnowledgeAssetPayload,
  UpdateKnowledgeAssetBasesPayload,
  User,
  WorkspaceSkillEntitlement,
  Workspace,
  WorkspaceData,
} from './types';
import { emptyPerformanceInsightContext } from './generationTrace';

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL ?? '/api';

type ListResponse<T> = {
  items: T[];
};

export class ApiRequestError extends Error {
  status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = 'ApiRequestError';
    this.status = status;
  }
}

type MeResponse = {
  user: User;
  workspaces: Workspace[];
};

async function request<T>(path: string, token?: string, workspaceId?: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers);
  const isFormDataBody = typeof FormData !== 'undefined' && init?.body instanceof FormData;
  if (init?.body && !isFormDataBody && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }
  if (workspaceId) {
    headers.set('X-Workspace-ID', workspaceId);
  }

  const response = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    headers,
  });

  if (!response.ok) {
    const message = await response.text();
    let errorMessage = message;
    try {
      const data = JSON.parse(message) as { error?: string };
      if (data.error) {
        errorMessage = data.error;
      }
    } catch {
      errorMessage = message;
    }
    throw new ApiRequestError(errorMessage || `API request failed: ${response.status}`, response.status);
  }

  return response.json() as Promise<T>;
}

async function requestAllowingStatuses<T>(path: string, allowedStatuses: number[], token?: string, workspaceId?: string, init?: RequestInit): Promise<{ data: T; status: number }> {
  const headers = new Headers(init?.headers);
  const isFormDataBody = typeof FormData !== 'undefined' && init?.body instanceof FormData;
  if (init?.body && !isFormDataBody && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }
  if (workspaceId) {
    headers.set('X-Workspace-ID', workspaceId);
  }

  const response = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    headers,
  });

  if (!response.ok && !allowedStatuses.includes(response.status)) {
    const message = await response.text();
    let errorMessage = message;
    try {
      const data = JSON.parse(message) as { error?: string };
      if (data.error) {
        errorMessage = data.error;
      }
    } catch {
      errorMessage = message;
    }
    throw new ApiRequestError(errorMessage || `API request failed: ${response.status}`, response.status);
  }

  return { data: (await response.json()) as T, status: response.status };
}

function consumeSSEBuffer<T>(buffer: string, onEvent: (event: T) => void) {
  const frames = buffer.split(/\n\n/);
  const remainder = frames.pop() ?? '';
  for (const frame of frames) {
    const dataLines = frame
      .split(/\n/)
      .filter((line) => line.startsWith('data:'))
      .map((line) => line.slice(5).trimStart());
    if (dataLines.length === 0) {
      continue;
    }
    try {
      onEvent(JSON.parse(dataLines.join('\n')) as T);
    } catch {
      // Ignore malformed stream frames; the next valid event can still update the workflow.
    }
  }
  return remainder;
}

export async function login(email: string, password: string): Promise<LoginResponse> {
  return request<LoginResponse>('/auth/login', undefined, undefined, {
    method: 'POST',
    body: JSON.stringify({ email, password }),
  });
}

export async function registerUser(payload: RegisterPayload): Promise<LoginResponse> {
  return request<LoginResponse>('/auth/register', undefined, undefined, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchSubscriptionPlans(token: string, workspaceId: string): Promise<SubscriptionPlan[]> {
  const response = await request<ListResponse<SubscriptionPlan>>('/subscription-plans', token, workspaceId);
  return Array.isArray(response.items) ? response.items : [];
}

export async function completeOnboarding(
  token: string,
  workspaceId: string,
  payload: CompleteOnboardingPayload,
): Promise<CompleteOnboardingResponse> {
  return request<CompleteOnboardingResponse>('/onboarding/complete', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchWorkspace(token: string, workspaceId: string): Promise<WorkspaceData> {
  const [
    me,
    overview,
    knowledgeBases,
    knowledgeAssets,
    mediaPlatforms,
    mediaAccounts,
    contents,
    schedules,
    jobs,
  ] =
    await Promise.all([
      request<MeResponse>('/me', token, workspaceId),
      request<Overview>('/overview', token, workspaceId),
      request<ListResponse<KnowledgeBase>>('/knowledge-bases', token, workspaceId),
      fetchKnowledgeAssets(token, workspaceId).catch(() => []),
      request<ListResponse<MediaPlatform>>('/media-platforms', token, workspaceId),
      request<ListResponse<MediaAccount>>('/media-accounts', token, workspaceId),
      request<ListResponse<Content>>('/contents', token, workspaceId),
      request<ListResponse<PublishSchedule>>('/publish-schedules', token, workspaceId),
      request<ListResponse<PublishJob>>('/publish-jobs', token, workspaceId),
    ]);

  return {
    user: me.user,
    workspaces: me.workspaces,
    overview,
    knowledgeBases: knowledgeBases.items,
    knowledgeAssets,
    mediaPlatforms: mediaPlatforms.items,
    mediaAccounts: mediaAccounts.items,
    contents: contents.items,
    publishSchedules: schedules.items,
    publishJobs: jobs.items,
  };
}

export async function createKnowledgeBase(
  token: string,
  workspaceId: string,
  payload: CreateKnowledgeBasePayload,
): Promise<KnowledgeBase> {
  return request<KnowledgeBase>('/knowledge-bases', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function trashKnowledgeBase(token: string, workspaceId: string, baseId: string): Promise<KnowledgeBase> {
  return request<KnowledgeBase>(`/knowledge-bases/${baseId}/trash`, token, workspaceId, {
    method: 'POST',
  });
}

export async function restoreKnowledgeBase(token: string, workspaceId: string, baseId: string): Promise<KnowledgeBase> {
  return request<KnowledgeBase>(`/knowledge-bases/${baseId}/restore`, token, workspaceId, {
    method: 'POST',
  });
}

export async function deleteKnowledgeBaseForever(token: string, workspaceId: string, baseId: string): Promise<{ deleted: boolean }> {
  return request<{ deleted: boolean }>(`/knowledge-bases/${baseId}`, token, workspaceId, {
    method: 'DELETE',
  });
}

export async function fetchKnowledgeTrash(token: string, workspaceId: string): Promise<KnowledgeTrash> {
  return request<KnowledgeTrash>('/knowledge-trash', token, workspaceId);
}

export async function purgeExpiredKnowledgeTrash(
  token: string,
  workspaceId: string,
): Promise<{ knowledgeBaseCount: number; knowledgeAssetCount: number }> {
  return request<{ knowledgeBaseCount: number; knowledgeAssetCount: number }>('/knowledge-trash/purge-expired', token, workspaceId, {
    method: 'POST',
  });
}

export async function fetchKnowledgeAssets(
  token: string,
  workspaceId: string,
  params: { knowledgeBaseId?: string } = {},
): Promise<KnowledgeAsset[]> {
  const query = new URLSearchParams();
  if (params.knowledgeBaseId) {
    query.set('knowledgeBaseId', params.knowledgeBaseId);
  }
  const suffix = query.toString() ? `?${query.toString()}` : '';
  const response = await request<ListResponse<KnowledgeAsset>>(`/knowledge-assets${suffix}`, token, workspaceId);
  return response.items;
}

export async function createKnowledgeAssetFromText(
  token: string,
  workspaceId: string,
  payload: CreateKnowledgeAssetFromTextPayload,
): Promise<CreateKnowledgeAssetResponse> {
  return request<CreateKnowledgeAssetResponse>('/knowledge-assets', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function uploadKnowledgeAsset(
  token: string,
  workspaceId: string,
  payload: UploadKnowledgeAssetPayload,
): Promise<CreateKnowledgeAssetResponse> {
  const formData = new FormData();
  formData.append('file', payload.file);
  if (payload.title) {
    formData.append('title', payload.title);
  }
  if (payload.knowledgeBaseId) {
    formData.append('knowledgeBaseId', payload.knowledgeBaseId);
  }
  if (payload.knowledgeBaseIds.length > 0) {
    formData.append('knowledgeBaseIds', payload.knowledgeBaseIds.join(','));
  }
  if (payload.aiEnhancementEnabled !== undefined) {
    formData.append('aiEnhancementEnabled', String(payload.aiEnhancementEnabled));
  }
  if (payload.summary) {
    formData.append('summary', payload.summary);
  }
  if (payload.tags && payload.tags.length > 0) {
    formData.append('tags', payload.tags.join(','));
  }
  if (payload.mimeType) {
    formData.append('mimeType', payload.mimeType);
  }
  if (payload.assetType) {
    formData.append('assetType', payload.assetType);
  }

  return request<CreateKnowledgeAssetResponse>('/knowledge-assets', token, workspaceId, {
    method: 'POST',
    body: formData,
  });
}

export async function fetchKnowledgeAssetChunks(
  token: string,
  workspaceId: string,
  assetId: string,
): Promise<KnowledgeChunk[]> {
  const response = await request<ListResponse<KnowledgeChunk>>(
    `/knowledge-assets/${assetId}/chunks`,
    token,
    workspaceId,
  );
  return response.items;
}

export async function fetchKnowledgeAssetTasks(
  token: string,
  workspaceId: string,
  assetId: string,
): Promise<KnowledgeProcessingTask[]> {
  const response = await request<ListResponse<KnowledgeProcessingTask>>(
    `/knowledge-assets/${assetId}/tasks`,
    token,
    workspaceId,
  );
  return response.items;
}

export async function updateKnowledgeAssetBases(
  token: string,
  workspaceId: string,
  assetId: string,
  payload: UpdateKnowledgeAssetBasesPayload,
): Promise<KnowledgeAsset> {
  const response = await request<{ asset: KnowledgeAsset; chunks: KnowledgeChunk[] }>(`/knowledge-assets/${assetId}/bases`, token, workspaceId, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
  return response.asset;
}

export async function trashKnowledgeAsset(token: string, workspaceId: string, assetId: string): Promise<KnowledgeAsset> {
  return request<KnowledgeAsset>(`/knowledge-assets/${assetId}/trash`, token, workspaceId, {
    method: 'POST',
  });
}

export async function restoreKnowledgeAsset(token: string, workspaceId: string, assetId: string): Promise<KnowledgeAsset> {
  return request<KnowledgeAsset>(`/knowledge-assets/${assetId}/restore`, token, workspaceId, {
    method: 'POST',
  });
}

export async function deleteKnowledgeAssetForever(token: string, workspaceId: string, assetId: string): Promise<{ deleted: boolean }> {
  return request<{ deleted: boolean }>(`/knowledge-assets/${assetId}`, token, workspaceId, {
    method: 'DELETE',
  });
}

export async function retryKnowledgeAssetProcessing(
  token: string,
  workspaceId: string,
  assetId: string,
): Promise<CreateKnowledgeAssetResponse> {
  return request<CreateKnowledgeAssetResponse>(`/knowledge-assets/${assetId}/retry`, token, workspaceId, {
    method: 'POST',
  });
}

export async function enhanceKnowledgeAsset(
  token: string,
  workspaceId: string,
  assetId: string,
): Promise<CreateKnowledgeAssetResponse> {
  return request<CreateKnowledgeAssetResponse>(`/knowledge-assets/${assetId}/ai-enhancement`, token, workspaceId, {
    method: 'POST',
  });
}

export async function fetchSkillPackageMarketplace(
  token: string,
  workspaceId: string,
): Promise<SkillPackageMarketplaceItem[]> {
  const response = await request<ListResponse<SkillPackageMarketplaceItem>>('/skill-packages/marketplace', token, workspaceId);
  return response.items;
}

export async function fetchInstalledSkillPackages(
  token: string,
  workspaceId: string,
): Promise<InstalledSkillPackage[]> {
  const response = await request<ListResponse<InstalledSkillPackage>>('/skill-packages/installed', token, workspaceId);
  return response.items;
}

export async function installSkillPackage(
  token: string,
  workspaceId: string,
  packageId: string,
  payload: { versionId?: string; seats?: number } = {},
): Promise<WorkspaceSkillEntitlement> {
  return request<WorkspaceSkillEntitlement>(`/skill-package-entitlements/${packageId}/install`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function purchaseSkillPackage(
  token: string,
  workspaceId: string,
  packageId: string,
  payload: { versionId?: string; seats?: number } = {},
): Promise<WorkspaceSkillEntitlement> {
  return request<WorkspaceSkillEntitlement>(`/skill-package-entitlements/${packageId}/purchase`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function subscribeSkillPackage(
  token: string,
  workspaceId: string,
  packageId: string,
  payload: { versionId?: string; seats?: number } = {},
): Promise<WorkspaceSkillEntitlement> {
  return request<WorkspaceSkillEntitlement>(`/skill-package-entitlements/${packageId}/subscribe`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchSkillPackageUsage(
  token: string,
  workspaceId: string,
  packageId?: string,
): Promise<SkillPackageUsageMetric[]> {
  const query = packageId ? `?packageId=${encodeURIComponent(packageId)}` : '';
  const response = await request<ListResponse<SkillPackageUsageMetric>>(`/skill-packages/usage${query}`, token, workspaceId);
  return response.items;
}

export async function createMediaAccount(
  token: string,
  workspaceId: string,
  payload: CreateMediaAccountPayload,
): Promise<MediaAccount> {
  return request<MediaAccount>('/media-accounts', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchMediaAccountOperationAccounts(token: string, workspaceId: string): Promise<MediaAccount[]> {
  const response = await request<ListResponse<MediaAccount>>('/media-account-matrix/accounts', token, workspaceId);
  return response.items;
}

export async function fetchMediaAccountWorkspaceMembers(token: string, workspaceId: string): Promise<WorkspaceMember[]> {
  const response = await request<ListResponse<WorkspaceMember>>('/media-account-matrix/workspace-members', token, workspaceId);
  return response.items;
}

export async function patchMediaAccountProfile(
  token: string,
  workspaceId: string,
  accountId: string,
  payload: PatchMediaAccountProfilePayload,
): Promise<PatchMediaAccountProfileResponse> {
  return request<PatchMediaAccountProfileResponse>(`/media-account-matrix/${accountId}/profile`, token, workspaceId, {
    method: 'PATCH',
    body: JSON.stringify(payload),
  });
}

export async function executeMediaAccountBulkOperation(
  token: string,
  workspaceId: string,
  payload: MediaAccountBulkOperationPayload,
  idempotencyKey: string,
): Promise<MediaAccountBulkOperationResponse> {
  return request<MediaAccountBulkOperationResponse>('/media-account-matrix/bulk-operations', token, workspaceId, {
    method: 'POST',
    headers: { 'Idempotency-Key': idempotencyKey },
    body: JSON.stringify(payload),
  });
}

export async function fetchMediaAccountOperationAudit(
  token: string,
  workspaceId: string,
  limit = 50,
): Promise<MediaAccountOperationAudit[]> {
  const response = await request<ListResponse<MediaAccountOperationAudit>>(`/media-account-matrix/audit-logs?limit=${limit}`, token, workspaceId);
  return response.items;
}

export async function deleteMediaAccount(token: string, workspaceId: string, accountId: string): Promise<void> {
  const headers = new Headers();
  headers.set('Authorization', `Bearer ${token}`);
  headers.set('X-Workspace-ID', workspaceId);

  const response = await fetch(`${API_BASE_URL}/media-accounts/${accountId}`, {
    method: 'DELETE',
    headers,
  });
  if (!response.ok) {
    const message = await response.text();
    let errorMessage = message;
    try {
      const data = JSON.parse(message) as { error?: string };
      if (data.error) {
        errorMessage = data.error;
      }
    } catch {
      errorMessage = message;
    }
    throw new ApiRequestError(errorMessage || `API request failed: ${response.status}`, response.status);
  }
}

export async function fetchCreators(token: string, workspaceId: string): Promise<Creator[]> {
  const response = await request<ListResponse<Creator>>('/creators', token, workspaceId);
  return response.items;
}

export async function fetchCreator(token: string, workspaceId: string, creatorId: string): Promise<CreatorDetail> {
  return request<CreatorDetail>(`/creators/${creatorId}`, token, workspaceId);
}

export async function fetchCreatorShortlists(token: string, workspaceId: string): Promise<CreatorShortlist[]> {
  const response = await request<ListResponse<CreatorShortlist>>('/creator-shortlists', token, workspaceId);
  return response.items;
}

export async function createCreatorShortlist(
  token: string,
  workspaceId: string,
  payload: CreateCreatorShortlistPayload,
): Promise<CreatorShortlist> {
  return request<CreatorShortlist>('/creator-shortlists', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchCreatorCampaignBriefs(token: string, workspaceId: string): Promise<CreatorCampaignBrief[]> {
  const response = await request<ListResponse<CreatorCampaignBrief>>('/creator-briefs', token, workspaceId);
  return response.items;
}

export async function createCreatorCampaignBrief(
  token: string,
  workspaceId: string,
  payload: CreateCreatorCampaignBriefPayload,
): Promise<CreatorCampaignBrief> {
  return request<CreatorCampaignBrief>('/creator-briefs', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchCreatorOrders(token: string, workspaceId: string): Promise<CreatorOrder[]> {
  const response = await request<ListResponse<CreatorOrder>>('/creator-orders', token, workspaceId);
  return response.items;
}

export async function createCreatorOrder(
  token: string,
  workspaceId: string,
  payload: CreateCreatorOrderPayload,
): Promise<CreateCreatorOrderResponse> {
  return request<CreateCreatorOrderResponse>('/creator-orders', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchCreatorDeliverables(token: string, workspaceId: string): Promise<CreatorDeliverable[]> {
  const response = await request<ListResponse<CreatorDeliverable>>('/creator-deliverables', token, workspaceId);
  return response.items;
}

export async function submitCreatorDeliverable(
  token: string,
  workspaceId: string,
  orderId: string,
  payload: SubmitCreatorDeliverablePayload,
): Promise<CreatorDeliverable> {
  return request<CreatorDeliverable>(`/creator-orders/${orderId}/deliverables`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function reviewCreatorDeliverable(
  token: string,
  workspaceId: string,
  deliverableId: string,
  payload: ReviewCreatorDeliverablePayload,
): Promise<CreatorDeliverable> {
  return request<CreatorDeliverable>(`/creator-deliverables/${deliverableId}/review`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function recordCreatorPublicationProof(
  token: string,
  workspaceId: string,
  deliverableId: string,
  payload: RecordCreatorPublicationProofPayload,
): Promise<RecordCreatorPublicationProofResponse> {
  return request<RecordCreatorPublicationProofResponse>(
    `/creator-deliverables/${deliverableId}/publication-proof`,
    token,
    workspaceId,
    {
      method: 'POST',
      body: JSON.stringify(payload),
    },
  );
}

export async function fetchCreatorSettlements(token: string, workspaceId: string): Promise<CreatorSettlement[]> {
  const response = await request<ListResponse<CreatorSettlement>>('/creator-settlements', token, workspaceId);
  return response.items;
}

export async function fetchCreatorComplianceEvidence(
  token: string,
  workspaceId: string,
): Promise<CreatorComplianceEvidence[]> {
  const response = await request<ListResponse<CreatorComplianceEvidence>>('/creator-compliance-evidence', token, workspaceId);
  return response.items;
}

export async function startMediaAccountBrowserLogin(
  token: string,
  workspaceId: string,
  accountId: string,
  payload: StartMediaAccountBrowserLoginPayload,
): Promise<StartMediaAccountBrowserLoginResponse> {
  return request<StartMediaAccountBrowserLoginResponse>(`/media-accounts/${accountId}/browser-login/start`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function completeMediaAccountBrowserLogin(
  token: string,
  workspaceId: string,
  accountId: string,
  payload: CompleteMediaAccountBrowserLoginPayload,
): Promise<MediaAccount> {
  return request<MediaAccount>(`/media-accounts/${accountId}/browser-login/complete`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function startMediaAccountAuth(
  token: string,
  workspaceId: string,
  accountId: string,
): Promise<StartMediaAccountAuthResponse> {
  return request<StartMediaAccountAuthResponse>(`/media-accounts/${accountId}/auth/start`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify({}),
  });
}

export async function fetchMediaAccountAuthStatus(
  token: string,
  workspaceId: string,
  accountId: string,
): Promise<MediaAccountAuthStatusResponse> {
  return request<MediaAccountAuthStatusResponse>(`/media-accounts/${accountId}/auth/status`, token, workspaceId);
}

export async function sendMediaAccountAuthAction(
  token: string,
  workspaceId: string,
  accountId: string,
  payload: MediaAccountAuthActionPayload,
): Promise<MediaAccountAuthStatusResponse> {
  return request<MediaAccountAuthStatusResponse>(`/media-accounts/${accountId}/auth/actions`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchMediaAccountMatrix(
  token: string,
  workspaceId: string,
): Promise<MediaAccountMatrixItem[]> {
  const response = await request<ListResponse<MediaAccountMatrixItem>>('/media-account-matrix', token, workspaceId);
  return response.items;
}

function matrixAnalysisSearch(params: MatrixAnalysisQuery) {
  const query = new URLSearchParams();
  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== '') query.set(key, String(value));
  });
  return query;
}

export async function fetchMatrixAnalysis(token: string, workspaceId: string, params: MatrixAnalysisQuery): Promise<MatrixAnalysisResult> {
  return request<MatrixAnalysisResult>(`/media-account-matrix/analysis?${matrixAnalysisSearch(params).toString()}`, token, workspaceId);
}

export async function downloadMatrixAnalysisCSV(
  token: string,
  workspaceId: string,
  params: MatrixAnalysisQuery,
  dimension: MatrixAnalysisDimension,
): Promise<Blob> {
  const query = matrixAnalysisSearch(params);
  query.set('dimension', dimension);
  const response = await fetch(`${API_BASE_URL}/media-account-matrix/export.csv?${query.toString()}`, {
    headers: { Authorization: `Bearer ${token}`, 'X-Workspace-ID': workspaceId },
  });
  if (!response.ok) throw new ApiRequestError((await response.text()) || '矩阵 CSV 导出失败', response.status);
  return response.blob();
}

export async function fetchMatrixReportDefinitions(token: string, workspaceId: string): Promise<MatrixReportDefinition[]> {
  const response = await request<ListResponse<MatrixReportDefinition>>('/media-account-matrix/report-definitions', token, workspaceId);
  return response.items;
}

export async function createMatrixReportDefinition(
  token: string,
  workspaceId: string,
  payload: { name: string; cadence: MatrixReportCadence; filters: Record<string, string> },
): Promise<MatrixReportDefinition> {
  return request<MatrixReportDefinition>('/media-account-matrix/report-definitions', token, workspaceId, {
    method: 'POST', body: JSON.stringify(payload),
  });
}

export async function archiveMatrixReportDefinition(
  token: string,
  workspaceId: string,
  definitionId: string,
  expectedVersion: number,
): Promise<MatrixReportDefinition> {
  return request<MatrixReportDefinition>(`/media-account-matrix/report-definitions/${encodeURIComponent(definitionId)}/archive`, token, workspaceId, {
    method: 'POST', body: JSON.stringify({ expectedVersion }),
  });
}

export async function fetchMatrixReportSnapshots(token: string, workspaceId: string, definitionId?: string): Promise<MatrixReportSnapshot[]> {
  const query = definitionId ? `?definitionId=${encodeURIComponent(definitionId)}` : '';
  const response = await request<ListResponse<MatrixReportSnapshot>>(`/media-account-matrix/report-snapshots${query}`, token, workspaceId);
  return response.items;
}

export async function generateMatrixReportSnapshot(
  token: string,
  workspaceId: string,
  definitionId: string,
  payload: { from: string; to: string },
  idempotencyKey: string,
): Promise<MatrixReportSnapshot> {
  return request<MatrixReportSnapshot>(`/media-account-matrix/report-definitions/${encodeURIComponent(definitionId)}/snapshots`, token, workspaceId, {
    method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(payload),
  });
}

export async function fetchMatrixIntelligenceWatchlists(token: string, workspaceId: string, watchType = ''): Promise<MatrixIntelligenceWatchlist[]> {
  const query = watchType ? `?watchType=${encodeURIComponent(watchType)}&limit=100` : '?limit=100';
  const response = await request<ListResponse<MatrixIntelligenceWatchlist>>(`/media-account-matrix/intelligence/watchlists${query}`, token, workspaceId);
  return response.items;
}

export async function createMatrixIntelligenceWatchlist(token: string, workspaceId: string, payload: { name: string; watchType: MatrixIntelligenceWatchType }): Promise<MatrixIntelligenceWatchlist> {
  return request<MatrixIntelligenceWatchlist>('/media-account-matrix/intelligence/watchlists', token, workspaceId, { method: 'POST', body: JSON.stringify(payload) });
}

export async function fetchMatrixIntelligenceTargets(token: string, workspaceId: string, watchlistId = ''): Promise<MatrixIntelligenceTarget[]> {
  const query = watchlistId ? `?watchlistId=${encodeURIComponent(watchlistId)}&limit=100` : '?limit=100';
  const response = await request<ListResponse<MatrixIntelligenceTarget>>(`/media-account-matrix/intelligence/targets${query}`, token, workspaceId);
  return response.items;
}

export async function createMatrixIntelligenceTarget(token: string, workspaceId: string, watchlistId: string, payload: { label: string; externalReference: string; platformId?: string }): Promise<MatrixIntelligenceTarget> {
  return request<MatrixIntelligenceTarget>(`/media-account-matrix/intelligence/watchlists/${encodeURIComponent(watchlistId)}/targets`, token, workspaceId, { method: 'POST', body: JSON.stringify(payload) });
}

export async function fetchMatrixIntelligenceRuns(token: string, workspaceId: string, watchlistId = ''): Promise<MatrixIntelligenceRun[]> {
  const query = watchlistId ? `?watchlistId=${encodeURIComponent(watchlistId)}&limit=50` : '?limit=50';
  const response = await request<ListResponse<MatrixIntelligenceRun>>(`/media-account-matrix/intelligence/runs${query}`, token, workspaceId);
  return response.items;
}

export async function importMatrixIntelligenceObservations(token: string, workspaceId: string, payload: { watchlistId: string; source: string; captureMethod: 'manual_import' | 'partner_api' | 'public_feed'; observations: MatrixIntelligenceObservationInput[] }, idempotencyKey: string): Promise<{ run: MatrixIntelligenceRun; observations: MatrixIntelligenceObservation[]; replayed: boolean }> {
  return request<{ run: MatrixIntelligenceRun; observations: MatrixIntelligenceObservation[]; replayed: boolean }>('/media-account-matrix/intelligence/imports', token, workspaceId, { method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(payload) });
}

export async function fetchMatrixIntelligenceObservations(token: string, workspaceId: string, watchlistId = ''): Promise<MatrixIntelligenceObservation[]> {
  const query = watchlistId ? `?watchlistId=${encodeURIComponent(watchlistId)}&limit=100` : '?limit=100';
  const response = await request<ListResponse<MatrixIntelligenceObservation>>(`/media-account-matrix/intelligence/observations${query}`, token, workspaceId);
  return response.items;
}

export async function compareMatrixIntelligenceObservations(token: string, workspaceId: string, leftObservationId: string, rightObservationId: string): Promise<MatrixIntelligenceInsight> {
  return request<MatrixIntelligenceInsight>('/media-account-matrix/intelligence/comparisons', token, workspaceId, { method: 'POST', body: JSON.stringify({ leftObservationId, rightObservationId }) });
}

export async function fetchMatrixIntelligenceInsights(token: string, workspaceId: string): Promise<MatrixIntelligenceInsight[]> {
  const response = await request<ListResponse<MatrixIntelligenceInsight>>('/media-account-matrix/intelligence/insights?limit=100', token, workspaceId);
  return response.items;
}

export async function fetchMediaAccountMatrixItem(
  token: string,
  workspaceId: string,
  accountId: string,
): Promise<MediaAccountMatrixItem> {
  return request<MediaAccountMatrixItem>(`/media-account-matrix/${accountId}`, token, workspaceId);
}

export async function fetchMediaAccountPublishWorkload(
  token: string,
  workspaceId: string,
  params: { accountId?: string; status?: string; limit?: number; cursor?: string } = {},
): Promise<MediaAccountPublishWorkloadPage> {
  const query = new URLSearchParams();
  if (params.status) query.set('status', params.status);
  if (params.limit !== undefined) query.set('limit', String(params.limit));
  if (params.cursor) query.set('cursor', params.cursor);
  const suffix = query.toString() ? `?${query.toString()}` : '';
  const path = params.accountId
    ? `/media-account-matrix/${encodeURIComponent(params.accountId)}/publish-workload`
    : '/media-account-matrix/publish-workload';
  return request<MediaAccountPublishWorkloadPage>(`${path}${suffix}`, token, workspaceId);
}

export async function fetchMatrixAlerts(
  token: string,
  workspaceId: string,
  params: { status?: MatrixAlertStatus; severity?: MatrixAlertSeverity; ruleType?: MatrixAlertRuleType; accountId?: string; assigneeUserId?: string; limit?: number; cursor?: string } = {},
): Promise<MatrixAlertPage> {
  const query = new URLSearchParams();
  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== '') query.set(key, String(value));
  });
  const suffix = query.toString() ? `?${query.toString()}` : '';
  return request<MatrixAlertPage>(`/media-account-matrix/alerts${suffix}`, token, workspaceId);
}

export async function fetchMatrixAlert(token: string, workspaceId: string, alertId: string): Promise<MatrixAlert> {
  return request<MatrixAlert>(`/media-account-matrix/alerts/${encodeURIComponent(alertId)}`, token, workspaceId);
}

export async function fetchMatrixAlertEvents(token: string, workspaceId: string, alertId: string): Promise<MatrixAlertEvent[]> {
  const response = await request<ListResponse<MatrixAlertEvent>>(`/media-account-matrix/alerts/${encodeURIComponent(alertId)}/events`, token, workspaceId);
  return response.items;
}

export async function mutateMatrixAlert(
  token: string,
  workspaceId: string,
  alertId: string,
  action: 'acknowledge' | 'assign' | 'resolve',
  payload: { expectedVersion: number; assigneeUserId?: string; note?: string },
): Promise<MatrixAlert> {
  return request<MatrixAlert>(`/media-account-matrix/alerts/${encodeURIComponent(alertId)}/${action}`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchMediaAccountMetricSnapshots(
  token: string,
  workspaceId: string,
  accountId: string,
  limit = 90,
): Promise<MediaAccountMetricSnapshot[]> {
  const response = await fetchMediaAccountMetricSnapshotPage(token, workspaceId, accountId, { limit });
  return response.items;
}

export async function fetchMediaAccountMetricSnapshotPage(
  token: string,
  workspaceId: string,
  accountId: string,
  params: { from?: string; to?: string; limit?: number; cursor?: string } = {},
): Promise<MetricHistoryResponse<MediaAccountMetricSnapshot>> {
  const query = new URLSearchParams();
  if (params.from) query.set('from', params.from);
  if (params.to) query.set('to', params.to);
  if (params.limit !== undefined) query.set('limit', String(params.limit));
  if (params.cursor) query.set('cursor', params.cursor);
  const suffix = query.toString() ? `?${query.toString()}` : '';
  return request<MetricHistoryResponse<MediaAccountMetricSnapshot>>(
    `/media-account-matrix/${accountId}/metric-snapshots${suffix}`,
    token,
    workspaceId,
  );
}

export async function fetchContentMetrics(
  token: string,
  workspaceId: string,
  params: { mediaAccountId?: string; contentId?: string; limit?: number } = {},
): Promise<ContentMetric[]> {
  const response = await fetchContentMetricPage(token, workspaceId, params);
  return response.items;
}

export async function fetchContentMetricPage(
  token: string,
  workspaceId: string,
  params: { platformId?: string; mediaAccountId?: string; contentId?: string; from?: string; to?: string; limit?: number; cursor?: string } = {},
): Promise<MetricHistoryResponse<ContentMetric>> {
  const query = new URLSearchParams();
  if (params.platformId) {
    query.set('platformId', params.platformId);
  }
  if (params.mediaAccountId) {
    query.set('mediaAccountId', params.mediaAccountId);
  }
  if (params.contentId) {
    query.set('contentId', params.contentId);
  }
  if (params.from) {
    query.set('from', params.from);
  }
  if (params.to) {
    query.set('to', params.to);
  }
  if (params.limit !== undefined) {
    query.set('limit', String(params.limit));
  }
  if (params.cursor) {
    query.set('cursor', params.cursor);
  }
  const suffix = query.toString() ? `?${query.toString()}` : '';
  return request<MetricHistoryResponse<ContentMetric>>(`/content-metrics${suffix}`, token, workspaceId);
}

export async function fetchCreationPerformance(
  token: string,
  workspaceId: string,
  params: { variantId?: string; from?: string; to?: string } = {},
): Promise<CreationPerformanceResponse> {
  const query = new URLSearchParams();
  if (params.variantId) {
    query.set('variantId', params.variantId);
  }
  if (params.from) {
    query.set('from', params.from);
  }
  if (params.to) {
    query.set('to', params.to);
  }
  const suffix = query.toString() ? `?${query.toString()}` : '';
  return request<CreationPerformanceResponse>(`/creation-performance${suffix}`, token, workspaceId);
}

export async function requestMediaAccountSync(
  token: string,
  workspaceId: string,
  accountId: string,
  payload: RequestMediaAccountSyncPayload = {},
): Promise<MediaAccountSyncJob> {
  return request<MediaAccountSyncJob>(`/media-account-matrix/${accountId}/sync-jobs`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function createContent(
  token: string,
  workspaceId: string,
  payload: CreateContentPayload,
): Promise<Content> {
  return request<Content>('/contents', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchContentVariants(
  token: string,
  workspaceId: string,
  contentId: string,
): Promise<ContentVariant[]> {
  const response = await request<ListResponse<ContentVariant>>(
    `/contents/${encodeURIComponent(contentId)}/variants`,
    token,
    workspaceId,
  );
  return response.items;
}

export async function fetchContentVariant(
  token: string,
  workspaceId: string,
  variantId: string,
): Promise<ContentVariant> {
  return request<ContentVariant>(`/content-variants/${encodeURIComponent(variantId)}`, token, workspaceId);
}

export async function generateContentVariants(
  token: string,
  workspaceId: string,
  contentId: string,
  payload: GenerateContentVariantsPayload,
): Promise<GenerateContentVariantsResponse> {
  return request<GenerateContentVariantsResponse>(
    `/contents/${encodeURIComponent(contentId)}/variant-generations`,
    token,
    workspaceId,
    {
      method: 'POST',
      body: JSON.stringify(payload),
    },
  );
}

export async function generateContent(
  token: string,
  workspaceId: string,
  payload: GenerateContentPayload,
): Promise<GenerateContentResponse> {
  const response = await request<GenerateContentResponse | Content>('/contents/generate', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  if ('content' in response && 'trace' in response) {
    return response;
  }
  return {
    content: response,
    trace: {
      subscriptionTier: '',
      pipeline: { inputAnalysis: false, contentPlan: false, qualityCheck: false, rewriteRounds: 0 },
      steps: [],
      warnings: [],
      retrievedKnowledgeIds: [],
      performanceInsights: emptyPerformanceInsightContext(),
    },
  };
}

export async function createContentGenerationRun(
  token: string,
  workspaceId: string,
  payload: GenerateContentPayload,
  idempotencyKey: string,
): Promise<ContentGenerationRunResponse> {
  return request<ContentGenerationRunResponse>('/contents/generation-runs', token, workspaceId, {
    method: 'POST',
    headers: { 'Idempotency-Key': idempotencyKey },
    body: JSON.stringify(payload),
  });
}

export async function cancelContentGenerationRun(
  token: string,
  workspaceId: string,
  runId: string,
): Promise<ContentGenerationRunResponse> {
  return request<ContentGenerationRunResponse>(`/contents/generation-runs/${encodeURIComponent(runId)}/cancel`, token, workspaceId, {
    method: 'POST',
  });
}

export async function fetchContentGenerationRun(
  token: string,
  workspaceId: string,
  runId: string,
): Promise<ContentGenerationRunResponse> {
  return request<ContentGenerationRunResponse>(`/contents/generation-runs/${encodeURIComponent(runId)}`, token, workspaceId);
}

export async function streamContentGenerationRunEvents(
  token: string,
  workspaceId: string,
  runId: string,
  handlers: {
    signal?: AbortSignal;
    afterSequence?: number;
    maxReconnects?: number;
    onEvent: (event: ContentGenerationRunEvent) => void;
  },
): Promise<number> {
  let cursor = Math.max(0, handlers.afterSequence ?? 0);
  const maxReconnects = Math.max(0, handlers.maxReconnects ?? 3);
  let reconnects = 0;
  for (;;) {
    let terminal = false;
    const onEvent = (event: ContentGenerationRunEvent) => {
      cursor = Math.max(cursor, event.sequence ?? 0);
      terminal = event.type === 'done' || event.type === 'failed' || event.type === 'canceled';
      handlers.onEvent(event);
    };
    try {
      const headers = new Headers();
      headers.set('Authorization', `Bearer ${token}`);
      headers.set('X-Workspace-ID', workspaceId);
      if (cursor > 0) {
        headers.set('Last-Event-ID', String(cursor));
      }
      const query = cursor > 0 ? `?afterSequence=${cursor}` : '';
      const response = await fetch(`${API_BASE_URL}/contents/generation-runs/${encodeURIComponent(runId)}/events${query}`, {
        headers,
        signal: handlers.signal,
      });
      if (!response.ok) {
        const message = await response.text();
        throw new ApiRequestError(message || `generation event stream failed: ${response.status}`, response.status);
      }
      if (response.body) {
        const reader = response.body.getReader();
        const decoder = new TextDecoder();
        let buffer = '';
        try {
          for (;;) {
            const { value, done } = await reader.read();
            if (done) break;
            buffer += decoder.decode(value, { stream: true });
            buffer = consumeSSEBuffer<ContentGenerationRunEvent>(buffer, onEvent);
          }
          buffer += decoder.decode();
          consumeSSEBuffer<ContentGenerationRunEvent>(`${buffer}\n\n`, onEvent);
        } finally {
          reader.releaseLock();
        }
      }
      if (terminal) return cursor;
    } catch (error) {
      if (terminal) return cursor;
      if (handlers.signal?.aborted) throw error;
      if (error instanceof ApiRequestError && error.status < 500) throw error;
      if (reconnects >= maxReconnects) throw error;
    }
    if (reconnects >= maxReconnects) {
      throw new Error('generation event stream disconnected before a terminal event');
    }
    reconnects += 1;
    await new Promise((resolve) => setTimeout(resolve, Math.min(1000, reconnects * 250)));
  }
}

export async function createPublishSchedule(
  token: string,
  workspaceId: string,
  payload: CreatePublishSchedulePayload,
): Promise<{ schedule: PublishSchedule; job: PublishJob }> {
  return request<{ schedule: PublishSchedule; job: PublishJob }>('/publish-schedules', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function createPublishBatch(
  token: string,
  workspaceId: string,
  payload: CreatePublishBatchPayload,
  idempotencyKey: string,
): Promise<CreatePublishBatchResponse> {
  return request<CreatePublishBatchResponse>('/content-variant-publish-batches', token, workspaceId, {
    method: 'POST',
    headers: { 'Idempotency-Key': idempotencyKey },
    body: JSON.stringify(payload),
  });
}

export async function fetchCampaigns(token: string, workspaceId: string): Promise<Campaign[]> {
  const response = await request<ListResponse<Campaign>>('/campaigns', token, workspaceId);
  return response.items;
}

export async function createCampaign(
  token: string,
  workspaceId: string,
  payload: CreateCampaignPayload,
): Promise<Campaign> {
  return request<Campaign>('/campaigns', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function createAgentSession(
  token: string,
  workspaceId: string,
  payload: CreateAgentSessionPayload,
): Promise<AgentSessionResponse> {
  return request<AgentSessionResponse>('/agent-sessions', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchAgentSession(
  token: string,
  workspaceId: string,
  sessionId: string,
): Promise<AgentSessionResponse> {
  return request<AgentSessionResponse>(`/agent-sessions/${sessionId}`, token, workspaceId);
}

export async function hideAgentSession(
  token: string,
  workspaceId: string,
  sessionId: string,
): Promise<AgentSessionResponse> {
  return request<AgentSessionResponse>(`/agent-sessions/${sessionId}/hide`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify({}),
  });
}

export async function cancelAgentSession(
  token: string,
  workspaceId: string,
  sessionId: string,
): Promise<AgentSessionResponse> {
  return request<AgentSessionResponse>(`/agent-sessions/${sessionId}/cancel`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify({}),
  });
}

export async function createCampaignGoalBriefWorkflow(
  token: string,
  workspaceId: string,
  payload: CreateCampaignGoalBriefWorkflowPayload,
): Promise<CampaignGoalBriefWorkflowResponse> {
  return request<CampaignGoalBriefWorkflowResponse>('/campaign-workflows/goal-briefs', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function regenerateCampaignGoalBrief(
  token: string,
  workspaceId: string,
  workflowId: string,
  payload: RegenerateCampaignGoalBriefPayload,
): Promise<CampaignGoalBriefWorkflowResponse> {
  return request<CampaignGoalBriefWorkflowResponse>(`/campaign-workflows/${workflowId}/goal-briefs/regenerate`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function confirmCampaignGoalBrief(
  token: string,
  workspaceId: string,
  workflowId: string,
  payload: ConfirmCampaignGoalBriefPayload,
): Promise<{ response: CampaignGoalBriefWorkflowResponse; accepted: boolean }> {
  const result = await requestAllowingStatuses<CampaignGoalBriefWorkflowResponse>(
    `/campaign-workflows/${workflowId}/goal-briefs/confirm`,
    [422],
    token,
    workspaceId,
    {
      method: 'POST',
      body: JSON.stringify(payload),
    },
  );
  return { response: result.data, accepted: result.status >= 200 && result.status < 300 };
}

export async function createCampaignKnowledgeContext(
  token: string,
  workspaceId: string,
  workflowId: string,
  payload: CreateCampaignKnowledgeContextPayload,
): Promise<CampaignKnowledgeContextWorkflowResponse> {
  return request<CampaignKnowledgeContextWorkflowResponse>(`/campaign-workflows/${workflowId}/knowledge-context`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function continueCampaignKnowledgeContext(
  token: string,
  workspaceId: string,
  workflowId: string,
  payload: ContinueCampaignKnowledgeContextPayload,
): Promise<CampaignKnowledgeContextWorkflowResponse> {
  return request<CampaignKnowledgeContextWorkflowResponse>(`/campaign-workflows/${workflowId}/knowledge-context/continue`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function createCampaignAccountResource(
  token: string,
  workspaceId: string,
  workflowId: string,
  payload: CreateCampaignAccountResourcePayload,
): Promise<CampaignAccountResourceWorkflowResponse> {
  return request<CampaignAccountResourceWorkflowResponse>(`/campaign-workflows/${workflowId}/account-resource`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function continueCampaignAccountResource(
  token: string,
  workspaceId: string,
  workflowId: string,
  payload: ContinueCampaignAccountResourcePayload,
): Promise<CampaignAccountResourceWorkflowResponse> {
  return request<CampaignAccountResourceWorkflowResponse>(`/campaign-workflows/${workflowId}/account-resource/continue`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function createCampaignContentPlan(
  token: string,
  workspaceId: string,
  workflowId: string,
  payload: CreateCampaignContentPlanPayload,
): Promise<CampaignContentPlanWorkflowResponse> {
  return request<CampaignContentPlanWorkflowResponse>(`/campaign-workflows/${workflowId}/content-plan`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function continueCampaignContentPlan(
  token: string,
  workspaceId: string,
  workflowId: string,
  payload: ContinueCampaignContentPlanPayload,
): Promise<CampaignContentPlanWorkflowResponse> {
  return request<CampaignContentPlanWorkflowResponse>(`/campaign-workflows/${workflowId}/content-plan/continue`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function materializeCampaignContent(
  token: string,
  workspaceId: string,
  workflowId: string,
  payload: MaterializeCampaignContentPayload,
): Promise<CampaignContentMaterializationWorkflowResponse> {
  return request<CampaignContentMaterializationWorkflowResponse>(`/campaign-workflows/${workflowId}/content-materialization`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function createCampaignContentGeneration(
  token: string,
  workspaceId: string,
  workflowId: string,
  payload: CreateCampaignContentGenerationPayload,
): Promise<CampaignContentGenerationWorkflowResponse> {
  return request<CampaignContentGenerationWorkflowResponse>(`/campaign-workflows/${workflowId}/content-generation`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function confirmCampaignContentGeneration(
  token: string,
  workspaceId: string,
  workflowId: string,
  payload: ConfirmCampaignContentGenerationPayload,
): Promise<CampaignContentGenerationWorkflowResponse> {
  return request<CampaignContentGenerationWorkflowResponse>(`/campaign-workflows/${workflowId}/content-generation/confirm`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function createCampaignPublishPlan(
  token: string,
  workspaceId: string,
  workflowId: string,
  payload: CreateCampaignPublishPlanPayload,
): Promise<CampaignPublishPlanWorkflowResponse> {
  return request<CampaignPublishPlanWorkflowResponse>(`/campaign-workflows/${workflowId}/publish-plan`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function confirmCampaignPublishPlan(
  token: string,
  workspaceId: string,
  workflowId: string,
  payload: ConfirmCampaignPublishPlanPayload,
): Promise<CampaignPublishMaterializationWorkflowResponse> {
  return request<CampaignPublishMaterializationWorkflowResponse>(`/campaign-workflows/${workflowId}/publish-plan/confirm`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function discardCampaignWorkflow(
  token: string,
  workspaceId: string,
  workflowId: string,
): Promise<CampaignGoalBriefWorkflowResponse> {
  return request<CampaignGoalBriefWorkflowResponse>(`/campaign-workflows/${workflowId}/discard`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify({}),
  });
}

export async function updateCampaign(
  token: string,
  workspaceId: string,
  campaignId: string,
  payload: UpdateCampaignPayload,
): Promise<Campaign> {
  return request<Campaign>(`/campaigns/${campaignId}`, token, workspaceId, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export async function copyCampaign(
  token: string,
  workspaceId: string,
  campaignId: string,
  payload: CreateCampaignCopyPayload,
): Promise<CampaignCopyResponse> {
  return request<CampaignCopyResponse>(`/campaigns/${campaignId}/copies`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchCampaignTopics(
  token: string,
  workspaceId: string,
  campaignId: string,
): Promise<CampaignTopic[]> {
  const response = await request<ListResponse<CampaignTopic>>(`/campaigns/${campaignId}/topics`, token, workspaceId);
  return response.items;
}

export async function createCampaignTopic(
  token: string,
  workspaceId: string,
  campaignId: string,
  payload: CreateCampaignTopicPayload,
): Promise<CampaignTopic> {
  return request<CampaignTopic>(`/campaigns/${campaignId}/topics`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function createCampaignPlanDraft(
  token: string,
  workspaceId: string,
  payload: CreateCampaignPlanDraftPayload,
): Promise<CampaignPlanDraftResponse> {
  return request<CampaignPlanDraftResponse>('/campaigns/plan-drafts', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function createCampaignPlanConfirmation(
  token: string,
  workspaceId: string,
  campaignId: string,
  payload: CreateCampaignPlanConfirmationPayload,
): Promise<CampaignPlanConfirmationResponse> {
  return request<CampaignPlanConfirmationResponse>(`/campaigns/${campaignId}/plan-confirmations`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchCampaignCalendarItems(
  token: string,
  workspaceId: string,
  campaignId: string,
): Promise<CampaignCalendarItem[]> {
  const response = await request<ListResponse<CampaignCalendarItem>>(
    `/campaigns/${campaignId}/calendar-items`,
    token,
    workspaceId,
  );
  return response.items;
}

export async function createCampaignCalendarItem(
  token: string,
  workspaceId: string,
  campaignId: string,
  payload: CreateCampaignCalendarItemPayload,
): Promise<CampaignCalendarItem> {
  return request<CampaignCalendarItem>(`/campaigns/${campaignId}/calendar-items`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function enrollCampaignContent(
  token: string,
  workspaceId: string,
  campaignId: string,
  payload: EnrollCampaignContentPayload,
): Promise<CampaignContentEnrollmentResponse> {
  return request<CampaignContentEnrollmentResponse>(`/campaigns/${campaignId}/content-enrollments`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function generateCampaignCalendarItemContent(
  token: string,
  workspaceId: string,
  campaignId: string,
  itemId: string,
  payload: GenerateCampaignCalendarItemContentPayload,
): Promise<GenerateCampaignCalendarItemContentResponse> {
  return request<GenerateCampaignCalendarItemContentResponse>(
    `/campaigns/${campaignId}/calendar-items/${itemId}/generate-content`,
    token,
    workspaceId,
    {
      method: 'POST',
      body: JSON.stringify(payload),
    },
  );
}

export async function createCampaignCalendarItemPublishLink(
  token: string,
  workspaceId: string,
  campaignId: string,
  itemId: string,
  payload: CreateCampaignCalendarItemPublishLinkPayload,
): Promise<CampaignCalendarItemPublishLinkResponse> {
  return request<CampaignCalendarItemPublishLinkResponse>(
    `/campaigns/${campaignId}/calendar-items/${itemId}/publish-link`,
    token,
    workspaceId,
    {
      method: 'POST',
      body: JSON.stringify(payload),
    },
  );
}

export async function fetchCampaignReportSummary(
  token: string,
  workspaceId: string,
  campaignId: string,
): Promise<CampaignReportSummary> {
  return request<CampaignReportSummary>(`/campaigns/${campaignId}/report-summary`, token, workspaceId);
}

export async function fetchCampaignOptimizationSuggestions(
  token: string,
  workspaceId: string,
  campaignId: string,
): Promise<CampaignOptimizationSuggestionsResponse> {
  return request<CampaignOptimizationSuggestionsResponse>(`/campaigns/${campaignId}/optimization-suggestions`, token, workspaceId);
}

export async function applyCampaignOptimizationSuggestion(
  token: string,
  workspaceId: string,
  campaignId: string,
  suggestionId: string,
  payload: ApplyCampaignOptimizationSuggestionPayload,
): Promise<ApplyCampaignOptimizationSuggestionResponse> {
  return request<ApplyCampaignOptimizationSuggestionResponse>(
    `/campaigns/${campaignId}/optimization-suggestions/${suggestionId}/apply`,
    token,
    workspaceId,
    {
      method: 'POST',
      body: JSON.stringify(payload),
    },
  );
}

export async function preparePublish(
  token: string,
  workspaceId: string,
  payload: PreparePublishPayload,
): Promise<PreparePublishResponse> {
  return request<PreparePublishResponse>('/publish/prepare', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function createPublishJob(
  token: string,
  workspaceId: string,
  payload: CreatePublishJobPayload,
): Promise<CreatePublishJobResponse> {
  return request<CreatePublishJobResponse>('/publish-jobs', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function confirmPublishJob(
  token: string,
  workspaceId: string,
  jobId: string,
  payload: ConfirmPublishPayload,
): Promise<PublishJob> {
  return request<PublishJob>(`/publish-jobs/${jobId}/confirm`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function runPublishJob(
  token: string,
  workspaceId: string,
  jobId: string,
  payload: RunPublishJobPayload,
): Promise<RunPublishJobResponse> {
  return request<RunPublishJobResponse>(`/publish-jobs/${jobId}/run`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function createPublishJobRun(
  token: string,
  workspaceId: string,
  jobId: string,
  payload: RunPublishJobPayload,
): Promise<PublishJobRunResponse> {
  return request<PublishJobRunResponse>(`/publish-jobs/${jobId}/runs`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchPublishJobRun(
  token: string,
  workspaceId: string,
  runId: string,
): Promise<PublishJobRunResponse> {
  return request<PublishJobRunResponse>(`/publish-runs/${encodeURIComponent(runId)}`, token, workspaceId);
}

export async function streamPublishJobRunEvents(
  token: string,
  workspaceId: string,
  runId: string,
  handlers: {
    signal?: AbortSignal;
    onEvent: (event: PublishJobRunStreamEvent) => void;
  },
): Promise<void> {
  const headers = new Headers();
  headers.set('Authorization', `Bearer ${token}`);
  headers.set('X-Workspace-ID', workspaceId);

  const response = await fetch(`${API_BASE_URL}/publish-runs/${encodeURIComponent(runId)}/events`, {
    headers,
    signal: handlers.signal,
  });
  if (!response.ok) {
    const message = await response.text();
    throw new ApiRequestError(message || `publish event stream failed: ${response.status}`, response.status);
  }
  if (!response.body) {
    return;
  }

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  try {
    for (;;) {
      const { value, done } = await reader.read();
      if (done) {
        break;
      }
      buffer += decoder.decode(value, { stream: true });
      const nextBuffer = consumeSSEBuffer<PublishJobRunStreamEvent>(buffer, handlers.onEvent);
      buffer = nextBuffer;
    }
    buffer += decoder.decode();
    consumeSSEBuffer<PublishJobRunStreamEvent>(`${buffer}\n\n`, handlers.onEvent);
  } finally {
    reader.releaseLock();
  }
}

export async function fetchBrandAssets(token: string, workspaceId: string): Promise<BrandAsset[]> {
  const response = await request<ListResponse<BrandAsset>>('/brand-assets', token, workspaceId);
  return response.items;
}

export async function createBrandAsset(
  token: string,
  workspaceId: string,
  payload: CreateBrandAssetPayload,
): Promise<BrandAsset> {
  return request<BrandAsset>('/brand-assets', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function updateBrandAsset(
  token: string,
  workspaceId: string,
  assetId: string,
  payload: CreateBrandAssetPayload,
): Promise<BrandAsset> {
  return request<BrandAsset>(`/brand-assets/${assetId}`, token, workspaceId, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export async function archiveBrandAsset(token: string, workspaceId: string, assetId: string): Promise<BrandAsset> {
  return request<BrandAsset>(`/brand-assets/${assetId}`, token, workspaceId, {
    method: 'DELETE',
  });
}

export async function fetchBrandGuardrails(token: string, workspaceId: string): Promise<BrandGuardrail[]> {
  const response = await request<ListResponse<BrandGuardrail>>('/brand-guardrails', token, workspaceId);
  return response.items;
}

export async function createBrandGuardrail(
  token: string,
  workspaceId: string,
  payload: CreateBrandGuardrailPayload,
): Promise<BrandGuardrail> {
  return request<BrandGuardrail>('/brand-guardrails', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchApprovalWorkflows(token: string, workspaceId: string): Promise<ApprovalWorkflow[]> {
  const response = await request<ListResponse<ApprovalWorkflow>>('/approval-workflows', token, workspaceId);
  return response.items;
}

export async function createApprovalWorkflow(
  token: string,
  workspaceId: string,
  payload: CreateApprovalWorkflowPayload,
): Promise<CreateApprovalWorkflowResponse> {
  return request<CreateApprovalWorkflowResponse>('/approval-workflows', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchApprovalTasks(token: string, workspaceId: string): Promise<ApprovalTask[]> {
  const response = await request<ListResponse<ApprovalTask>>('/approval-tasks', token, workspaceId);
  return response.items;
}

export async function processApprovalTask(
  token: string,
  workspaceId: string,
  taskId: string,
  payload: ProcessApprovalTaskPayload,
): Promise<ApprovalTask> {
  return request<ApprovalTask>(`/approval-tasks/${taskId}/process`, token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchComplianceChecks(token: string, workspaceId: string): Promise<ComplianceCheck[]> {
  const response = await request<ListResponse<ComplianceCheck>>('/compliance-checks', token, workspaceId);
  return response.items;
}

export async function submitComplianceCheck(
  token: string,
  workspaceId: string,
  payload: SubmitComplianceCheckPayload,
): Promise<ComplianceCheck> {
  return request<ComplianceCheck>('/compliance-checks', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchAgencyClientRelations(
  token: string,
  workspaceId: string,
): Promise<AgencyClientRelation[]> {
  const response = await request<ListResponse<AgencyClientRelation>>('/agency-client-relations', token, workspaceId);
  return response.items;
}

export async function createAgencyClientRelation(
  token: string,
  workspaceId: string,
  payload: CreateAgencyClientRelationPayload,
): Promise<AgencyClientRelation> {
  return request<AgencyClientRelation>('/agency-client-relations', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchReportPackages(token: string, workspaceId: string): Promise<ReportPackage[]> {
  const response = await request<ListResponse<ReportPackage>>('/report-packages', token, workspaceId);
  return response.items;
}

export async function generateReportPackage(
  token: string,
  workspaceId: string,
  payload: GenerateReportPackagePayload,
): Promise<ReportPackage> {
  return request<ReportPackage>('/report-packages/generate', token, workspaceId, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchStrategyRecommendations(
  token: string,
  workspaceId: string,
): Promise<StrategyRecommendation[]> {
  const response = await request<ListResponse<StrategyRecommendation>>('/strategy-recommendations', token, workspaceId);
  return response.items;
}
