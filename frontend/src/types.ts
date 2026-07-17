export type User = {
  id: string;
  name: string;
  email: string;
  isPlatformAdmin: boolean;
  subscriptionTier: 'free' | 'vip';
  subscriptionPlanId: 'free' | 'vip' | string;
  subscriptionStatus: 'active' | 'inactive' | 'expired' | 'canceled';
  subscriptionExpiresAt?: string;
  monthlyTokenBudgetCents: number;
  monthlyTokenUsedCents: number;
  monthlyTokenInputUsed: number;
  monthlyTokenOutputUsed: number;
  subscriptionCurrentPeriod: string;
  onboardingCompleted: boolean;
  onboardingCompletedAt?: string;
  createdAt: string;
};

export type SubscriptionPlan = {
  id: 'free' | 'vip' | string;
  name: string;
  tier: 'free' | 'vip';
  priceCents: number;
  currency: string;
  monthlyTokenBudgetCents: number;
  inputTokenPricePer1k: number;
  outputTokenPricePer1k: number;
  enabled: boolean;
};

export type WorkspaceType = 'personal' | 'company';

export type Workspace = {
  id: string;
  name: string;
  type: WorkspaceType;
  plan: string;
  status: string;
  industry: string;
  language: string;
  tone: string;
  createdAt: string;
};

export type CampaignGoalBrief = {
  objective: string;
  targetAudiences: string[];
  products: string[];
  period: string;
  successMetrics: string[];
};

export type CampaignKnowledgeRetrievalPlan = {
  intent: string;
  semanticQueries: string[];
  keywordQueries: string[];
};

export type CampaignKnowledgeEvidence = {
  chunkId: string;
  title: string;
  snippet: string;
  retrievalMode?: CampaignKnowledgeRetrievalMode;
  score?: number;
};

export type CampaignKnowledgeRetrievalMode = 'vector' | 'keyword' | 'hybrid' | 'metadata_only';

export type CampaignKnowledgeIndexCoverage = {
  readyVectorChunks: number;
  keywordOnlyChunks: number;
  failedVectorChunks: number;
  totalChunks: number;
};

export type CampaignKnowledgeCandidate = {
  knowledgeBaseId: string;
  knowledgeBaseName: string;
  knowledgeBaseDescription: string;
  status: string;
  score: number;
  matchedChunkIds: string[];
  retrievalMode?: CampaignKnowledgeRetrievalMode;
  vectorScore?: number;
  keywordScore?: number;
  indexCoverage?: CampaignKnowledgeIndexCoverage;
  warnings?: string[];
  evidence: CampaignKnowledgeEvidence[];
};

export type CampaignKnowledgeScanAssessment = {
  status: 'ready' | 'needs_more_facts' | 'insufficient_facts';
  confidence: number;
  recommendedAction: 'continue' | 'add_facts' | 'continue_with_warning';
  reasons: string[];
  blocking: boolean;
};

export type CampaignKnowledgeRecommendation = {
  knowledgeBaseId: string;
  reason: string;
};

export type AgentSessionStatus = 'active' | 'completed' | 'canceled' | 'failed';

export type AgentSessionWindowState = 'open' | 'hidden';

export type AgentSession = {
  id: string;
  workspaceId: string;
  userId: string;
  agentKey: string;
  surface: string;
  entryIntent: string;
  workflowDefinitionKey: string;
  workflowDefinitionVersion: string;
  activeWorkflowId: string;
  currentNodeKey: string;
  status: AgentSessionStatus;
  windowState: AgentSessionWindowState;
  allowedActions: string[];
  metadata: Record<string, unknown>;
  createdAt: string;
  updatedAt: string;
};

export type AgentMessage = {
  id: string;
  workspaceId: string;
  sessionId: string;
  workflowId: string;
  nodeId: string;
  actorType: 'user' | 'ai' | 'system' | 'tool';
  messageType: 'text' | 'prompt' | 'artifact' | 'action' | 'validation' | 'system';
  contentText: string;
  content: Record<string, unknown>;
  actionType: string;
  createdAt: string;
};

export type AgentSessionResponse = {
  session: AgentSession;
  messages: AgentMessage[];
  activeWorkflow?: CampaignWorkflow;
  currentNode?: CampaignWorkflowNode;
};

export type CampaignWorkflowStatus = 'draft' | 'running' | 'waiting_user' | 'completed' | 'failed' | 'canceled' | 'paused';

export type CampaignWorkflowNodeStatus = 'pending' | 'running' | 'waiting_user' | 'completed' | 'failed' | 'skipped' | 'canceled';

export type CampaignWorkflow = {
  id: string;
  workspaceId: string;
  userId: string;
  campaignId: string;
  agentSessionId: string;
  workflowDefinitionKey: string;
  workflowDefinitionVersion: string;
  sourceMessageId: string;
  triggerIntent: string;
  title: string;
  objective: string;
  automationMode: string;
  approvalPolicy: string;
  status: CampaignWorkflowStatus;
  currentNodeKey: string;
  brief: CampaignGoalBrief;
  contextSnapshot: Record<string, unknown>;
  metadata: Record<string, unknown>;
  createdAt: string;
  updatedAt: string;
};

export type CampaignWorkflowNode = {
  id: string;
  workspaceId: string;
  workflowId: string;
  nodeKey: string;
  nodeType: string;
  title: string;
  status: CampaignWorkflowNodeStatus;
  input: Record<string, unknown>;
  output: Record<string, unknown>;
  errorMessage: string;
  requiresUserAction: boolean;
  startedAt?: string;
  completedAt?: string;
  createdAt: string;
  updatedAt: string;
};

export type CampaignWorkflowAction = {
  id: string;
  workspaceId: string;
  workflowId: string;
  nodeId: string;
  actorType: 'user' | 'ai' | 'system';
  actorUserId: string;
  actionType: string;
  input: Record<string, unknown>;
  output: Record<string, unknown>;
  targetType: string;
  targetId: string;
  generationRequestId: string;
  createdAt: string;
};

export type CampaignWorkflowArtifact = {
  id: string;
  workspaceId: string;
  workflowId: string;
  nodeId: string;
  artifactType: string;
  version: number;
  status: 'draft' | 'active' | 'accepted' | 'rejected' | 'superseded';
  content: Record<string, unknown>;
  sourceActionId: string;
  generationRequestId: string;
  createdByType: 'user' | 'ai' | 'system';
  createdByUserId: string;
  createdAt: string;
};

export type CampaignGoalBriefWorkflowResponse = {
  workflow: CampaignWorkflow;
  node: CampaignWorkflowNode;
  action: CampaignWorkflowAction;
  artifact: CampaignWorkflowArtifact;
  warnings: string[];
  issues: string[];
  generated: boolean;
  validated: boolean;
  agentSession?: AgentSession;
  agentMessages?: AgentMessage[];
};

export type CampaignKnowledgeContextWorkflowResponse = {
  workflow: CampaignWorkflow;
  node: CampaignWorkflowNode;
  action: CampaignWorkflowAction;
  artifact: CampaignWorkflowArtifact;
  plan: CampaignKnowledgeRetrievalPlan;
  candidates: CampaignKnowledgeCandidate[];
  scanAssessment: CampaignKnowledgeScanAssessment;
  recommendations: CampaignKnowledgeRecommendation[];
  recommendedKnowledgeBaseIds: string[];
  summary: string;
  warnings: string[];
  agentSession?: AgentSession;
  agentMessages?: AgentMessage[];
};

export type CampaignAccountReadinessStatus = 'ready' | 'needs_setup' | 'blocked';

export type CampaignAccountRecommendedAction = 'continue' | 'review_accounts' | 'connect_account';

export type CampaignAccountReadiness = {
  status: CampaignAccountReadinessStatus;
  confidence: number;
  recommendedAction: CampaignAccountRecommendedAction;
  reasons: string[];
  blocking: boolean;
};

export type CampaignAccountResourceCandidate = {
  account: MediaAccount;
  platform: MediaPlatform;
  latestSnapshot?: MediaAccountMetricSnapshot;
  contentMetricCount: number;
  dataFreshness: string;
  score: number;
  recommended: boolean;
  publishable: boolean;
  reasons: string[];
  warnings: string[];
};

export type CampaignAccountResourceWorkflowResponse = {
  workflow: CampaignWorkflow;
  node: CampaignWorkflowNode;
  action: CampaignWorkflowAction;
  artifact: CampaignWorkflowArtifact;
  availableAccounts: CampaignAccountResourceCandidate[];
  recommendedAccountIds: string[];
  blockedAccounts: CampaignAccountResourceCandidate[];
  readiness: CampaignAccountReadiness;
  summary: string;
  warnings: string[];
  agentSession?: AgentSession;
  agentMessages?: AgentMessage[];
};

export type CampaignContentPlan = {
  objective: string;
  planningPeriod: string;
  strategySummary: string;
  items: CampaignContentPlanItem[];
  risks: string[];
  assumptions: string[];
};

export type CampaignContentPlanItem = {
  clientId: string;
  title: string;
  angle: string;
  targetAudience: string;
  accountIds: string[];
  platformFit: string;
  contentFormat: string;
  knowledgeReferences: string[];
  suggestedPublishWindow: string;
  successMetric: string;
  status: string;
};

export type CampaignContentPlanWorkflowResponse = {
  workflow: CampaignWorkflow;
  node: CampaignWorkflowNode;
  action: CampaignWorkflowAction;
  artifact: CampaignWorkflowArtifact;
  plan: CampaignContentPlan;
  summary: string;
  warnings: string[];
  agentSession?: AgentSession;
  agentMessages?: AgentMessage[];
};

export type CampaignContentMaterializationWorkflowResponse = {
  workflow: CampaignWorkflow;
  node: CampaignWorkflowNode;
  action: CampaignWorkflowAction;
  artifact: CampaignWorkflowArtifact;
  campaign: Campaign;
  result: CampaignPlanConfirmationResponse;
  summary: string;
  warnings: string[];
  agentSession?: AgentSession;
  agentMessages?: AgentMessage[];
};

export type CampaignGeneratedContentItem = {
  calendarItem: CampaignCalendarItem;
  content: Content;
  trace: GenerationTrace;
};

export type CampaignContentGenerationWorkflowResponse = {
  workflow: CampaignWorkflow;
  node: CampaignWorkflowNode;
  action: CampaignWorkflowAction;
  artifact: CampaignWorkflowArtifact;
  generatedItems: CampaignGeneratedContentItem[];
  calendarItemCount: number;
  summary: string;
  warnings: string[];
  agentSession?: AgentSession;
  agentMessages?: AgentMessage[];
};

export type CampaignPublishPlanDraftItem = {
  calendarItemId: string;
  contentId: string;
  mediaAccountId: string;
  channel: string;
  title: string;
  frequency: PublishScheduleFrequency;
  nextRunAt: string;
  ready: boolean;
  blockers: string[];
};

export type CampaignPublishMaterializedItem = {
  calendarItem: CampaignCalendarItem;
  schedule: PublishSchedule;
  job: PublishJob;
};

export type CampaignPublishPlanWorkflowResponse = {
  workflow: CampaignWorkflow;
  node: CampaignWorkflowNode;
  action: CampaignWorkflowAction;
  artifact: CampaignWorkflowArtifact;
  planItems: CampaignPublishPlanDraftItem[];
  summary: string;
  warnings: string[];
  agentSession?: AgentSession;
  agentMessages?: AgentMessage[];
};

export type CampaignPublishMaterializationWorkflowResponse = {
  workflow: CampaignWorkflow;
  node: CampaignWorkflowNode;
  action: CampaignWorkflowAction;
  artifact: CampaignWorkflowArtifact;
  result: CampaignPublishMaterializedItem[];
  summary: string;
  warnings: string[];
  agentSession?: AgentSession;
  agentMessages?: AgentMessage[];
};

export type CreateCampaignGoalBriefWorkflowPayload = {
  goalInput: string;
  automationMode?: string;
  approvalPolicy?: string;
  agentSessionId?: string;
  metadata?: Record<string, unknown>;
};

export type RegenerateCampaignGoalBriefPayload = {
  instruction?: string;
  agentSessionId?: string;
  metadata?: Record<string, unknown>;
};

export type ConfirmCampaignGoalBriefPayload = {
  brief: CampaignGoalBrief;
  agentSessionId?: string;
  metadata?: Record<string, unknown>;
};

export type CreateCampaignKnowledgeContextPayload = {
  agentSessionId?: string;
  metadata?: Record<string, unknown>;
};

export type ContinueCampaignKnowledgeContextPayload = {
  agentSessionId?: string;
  metadata?: Record<string, unknown>;
};

export type CreateCampaignAccountResourcePayload = {
  agentSessionId?: string;
  metadata?: Record<string, unknown>;
};

export type ContinueCampaignAccountResourcePayload = {
  selectedAccountIds?: string[];
  agentSessionId?: string;
  metadata?: Record<string, unknown>;
};

export type CreateCampaignContentPlanPayload = {
  agentSessionId?: string;
  metadata?: Record<string, unknown>;
};

export type ContinueCampaignContentPlanPayload = {
  agentSessionId?: string;
  metadata?: Record<string, unknown>;
};

export type MaterializeCampaignContentPayload = {
  agentSessionId?: string;
  metadata?: Record<string, unknown>;
};

export type CreateCampaignContentGenerationPayload = {
  knowledgeBaseIds?: string[];
  skillPackageVersionId?: string;
  agentSessionId?: string;
  metadata?: Record<string, unknown>;
};

export type ConfirmCampaignContentGenerationPayload = {
  agentSessionId?: string;
  metadata?: Record<string, unknown>;
};

export type CreateCampaignPublishPlanPayload = {
  agentSessionId?: string;
  metadata?: Record<string, unknown>;
};

export type ConfirmCampaignPublishPlanPayload = {
  agentSessionId?: string;
  metadata?: Record<string, unknown>;
};

export type CreateAgentSessionPayload = {
  agentKey: string;
  surface?: string;
  entryIntent?: string;
  metadata?: Record<string, unknown>;
};

export type KnowledgeBase = {
  id: string;
  workspaceId: string;
  name: string;
  description: string;
  status: string;
  itemCount: number;
  deletedAt?: string;
  deleteExpiresAt?: string;
  updatedAt: string;
};

export type KnowledgeItem = {
  id: string;
  knowledgeBaseIds: string[];
  workspaceId: string;
  type: string;
  title: string;
  content: string;
  enabled: boolean;
  updatedAt: string;
};

export type KnowledgeAsset = {
  id: string;
  workspaceId: string;
  knowledgeBaseIds: string[];
  title: string;
  assetType: string;
  mimeType: string;
  originalFilename: string;
  storageKey: string;
  checksum: string;
  status: string;
  errorMessage: string;
  progress: number;
  extractedText: string;
  aiEnhancementEnabled: boolean;
  aiEnhancementStatus: string;
  metadata: Record<string, unknown>;
  deletedAt?: string;
  deleteExpiresAt?: string;
  createdAt: string;
  updatedAt: string;
};

export type KnowledgeTrash = {
  knowledgeBases: KnowledgeBase[];
  knowledgeAssets: KnowledgeAsset[];
};
export type KnowledgeChunk = {
  id: string;
  assetId: string;
  workspaceId: string;
  knowledgeBaseIds: string[];
  chunkIndex: number;
  title: string;
  content: string;
  searchText: string;
  summary: string;
  tags: string[];
  metadata: Record<string, unknown>;
  enabled: boolean;
  embeddingStatus: string;
  embeddingError: string;
  embeddingProvider: string;
  embeddingModel: string;
  embeddingDimensions: number;
  updatedAt: string;
};
export type KnowledgeProcessingTask = {
  id: string;
  assetId: string;
  workspaceId: string;
  taskType: string;
  status: string;
  progress: number;
  errorMessage: string;
  createdAt: string;
  startedAt?: string;
  finishedAt?: string;
  updatedAt: string;
};

export type PlatformKnowledgeBase = {
  id: string;
  name: string;
  description: string;
  category: string;
  priceCents: number;
  currency: string;
  marketplaceListed: boolean;
  itemCount: number;
  updatedAt: string;
};

export type PlatformKnowledgeItem = {
  id: string;
  knowledgeBaseIds: string[];
  type: string;
  title: string;
  content: string;
  enabled: boolean;
  updatedAt: string;
};

export type MediaPlatform = {
  id: string;
  name: string;
  type: string;
  enabled: boolean;
  supportsArticle: boolean;
  supportsImage: boolean;
  supportsScheduling: boolean;
  credentialFields: string[];
  capabilities?: {
    authorizationMethods?: string[];
    connectMethods?: MediaPlatformConnectMethod[];
    publishModes?: string[];
    contentFormats?: string[];
    capabilities?: Array<{ name: string; mode: string; enabled: boolean; manualFallback?: boolean; notes?: string }>;
  };
};

export type MediaPlatformConnectMethod = {
  id: string;
  label: string;
  description?: string;
  type: string;
  mode: string;
  recommended?: boolean;
  requiredFields: string[];
  unlocks: string[];
  notes?: string;
};

export type MediaAccount = {
  id: string;
  workspaceId: string;
  platformId: string;
  name: string;
  externalId: string;
  connectMethodId: string;
  loginMethod: string;
  credentialMeta?: Record<string, string>;
  status: string;
  accountGroup: string;
  parentAccountId: string;
  ownershipType: string;
  operatingRole: string;
  brand: string;
  businessLine: string;
  region: string;
  store: string;
  responsibleUserId: string;
  responsibleUserName: string;
  topologyVersion: number;
  persona: string;
  positioning: string;
  targetAudience: string;
  contentCategories: string[];
  healthStatus: string;
  healthNotes: string;
  authorizationScopes: string[];
  syncEnabled: boolean;
  lastSyncJobId: string;
  lastSyncStatus: string;
  lastSyncMessage: string;
  lastProfileSyncedAt?: string;
  lastMetricsSyncedAt?: string;
  nextSyncAt?: string;
  matrixMetadata: Record<string, unknown>;
  expiresAt?: string;
  lastCheckedAt: string;
};

export type WorkspaceMember = {
  userId: string;
  workspaceId: string;
  role: string;
  name?: string;
  email?: string;
};

export type MediaAccountAssignment = {
  id: string;
  workspaceId: string;
  mediaAccountId: string;
  parentAccountId: string;
  accountGroup: string;
  operatingRole: string;
  brand: string;
  businessLine: string;
  region: string;
  store: string;
  responsibleUserId: string;
  effectiveFrom: string;
  effectiveTo?: string;
  version: number;
  changedByUserId: string;
  bulkOperationId: string;
  createdAt: string;
};

export type MediaAccountBulkOperation = {
  id: string;
  workspaceId: string;
  userId: string;
  idempotencyKey: string;
  requestHash: string;
  action: string;
  targetIds: string[];
  outcomes: Array<Record<string, unknown>>;
  status: string;
  createdAt: string;
  updatedAt: string;
};

export type MediaAccountOperationAudit = {
  id: string;
  workspaceId: string;
  actorId: string;
  action: string;
  resourceType: string;
  resourceId: string;
  metadata: Record<string, unknown>;
  createdAt: string;
};

export type MediaAccountMetricSnapshot = {
  id: string;
  workspaceId: string;
  mediaAccountId: string;
  platformId: string;
  source: string;
  capturedAt: string;
  followerCount: number;
  followingCount: number;
  contentCount: number;
  totalLikeCount: number;
  totalFavoriteCount: number;
  totalCommentCount: number;
  totalShareCount: number;
  engagementRate: number;
  audienceSignals: Record<string, unknown>;
  profile: Record<string, unknown>;
  rawMetrics: Record<string, unknown>;
  freshnessStatus: string;
  createdAt: string;
  normalizedMetrics?: NormalizedAccountMetrics;
};

export type ContentMetric = {
  id: string;
  workspaceId: string;
  contentId: string;
  publishJobId: string;
  mediaAccountId: string;
  platformId: string;
  externalContentId: string;
  externalUrl: string;
  metricDate: string;
  capturedAt: string;
  impressionCount: number;
  viewCount: number;
  likeCount: number;
  commentCount: number;
  shareCount: number;
  favoriteCount: number;
  clickCount: number;
  engagementRate: number;
  attributionMetadata: Record<string, unknown>;
  rawMetrics: Record<string, unknown>;
  createdAt: string;
  normalizedMetrics?: NormalizedContentMetrics;
};

export type NormalizedMetricStatus = 'observed' | 'derived' | 'unavailable';
export type MetricAggregationMode = 'lifetime_cumulative' | 'rolling_window' | 'period_delta' | 'point_in_time' | 'unknown';
export type EngagementRateBasis = 'view' | 'impression' | 'platform_reported' | 'unknown';

export type NormalizedMetricValue = {
  value: number | null;
  status: NormalizedMetricStatus;
  reason?: string;
  sourceKey?: string;
  aggregationMode: MetricAggregationMode;
  basis?: EngagementRateBasis;
};

export type NormalizedAccountMetrics = {
  followerCount: NormalizedMetricValue;
  followingCount: NormalizedMetricValue;
  contentCount: NormalizedMetricValue;
  totalLikeCount: NormalizedMetricValue;
  totalFavoriteCount: NormalizedMetricValue;
  totalCommentCount: NormalizedMetricValue;
  totalShareCount: NormalizedMetricValue;
  likedAndFavoritedCount: NormalizedMetricValue;
  engagementRate: NormalizedMetricValue;
};

export type NormalizedContentMetrics = {
  impressionCount: NormalizedMetricValue;
  viewCount: NormalizedMetricValue;
  likeCount: NormalizedMetricValue;
  commentCount: NormalizedMetricValue;
  shareCount: NormalizedMetricValue;
  favoriteCount: NormalizedMetricValue;
  clickCount: NormalizedMetricValue;
  engagementCount: NormalizedMetricValue;
  engagementCompleteness: 'complete' | 'partial';
  engagementRate: NormalizedMetricValue;
};

export type MetricHistoryPageInfo = {
  limit: number;
  hasMore: boolean;
  nextCursor?: string;
};

export type MetricHistoryWindow = {
  from: string;
  to: string;
  field: 'capturedAt' | 'metricDate';
};

export type MetricHistoryResponse<T> = {
  items: T[];
  pageInfo: MetricHistoryPageInfo;
  window: MetricHistoryWindow;
  evaluatedAt: string;
  latestFreshnessStatus: 'fresh' | 'stale' | 'expired' | 'missing';
};

export type CreationPerformanceMetrics = {
  freshSampleCount: number;
  averageViewCount: number;
  averageImpressionCount: number;
  averageEngagementCount: number;
  engagementPerView: number;
  averageEngagementRate: number;
};

export type CreationPerformanceFreshnessStatus = 'no_data' | 'fresh' | 'stale' | 'mixed';

export type CreationPerformanceConfidence = 'none' | 'low' | 'medium' | 'high';

export type CreationPerformanceEligibilityReason = 'no_fresh_metrics' | 'insufficient_fresh_samples' | 'eligible';

export type CreationPerformanceLineageIds = {
  publishJobIds: string[];
  publishResultIds: string[];
  contentIds: string[];
  contentVariantIds: string[];
  sourceGenerationRequestIds: string[];
  variantGenerationRequestIds: string[];
  generationRunIds: string[];
  skillPackageVersionIds: string[];
  retrievedKnowledgeEvidenceIds: string[];
  mediaAccountIds: string[];
  platformIds: string[];
  publishFormatIds: string[];
  metricIds: string[];
};

export type CreationPerformanceAggregate = {
  dimension: string;
  key: string;
  label: string;
  sampleCount: number;
  measuredCount: number;
  missingCount: number;
  staleCount: number;
  freshMeasuredCount: number;
  latestCapturedAt?: string;
  freshnessStatus: CreationPerformanceFreshnessStatus;
  confidence: CreationPerformanceConfidence;
  comparisonEligible: boolean;
  eligibilityReason: CreationPerformanceEligibilityReason;
  metrics: CreationPerformanceMetrics;
  diagnostics: string[];
  lineageIds: CreationPerformanceLineageIds;
};

export type CreationPerformanceMetricSnapshot = {
  impressionCount: number;
  viewCount: number;
  likeCount: number;
  commentCount: number;
  shareCount: number;
  favoriteCount: number;
  clickCount: number;
  engagementRate: number;
};

export type CreationPerformanceLineage = {
  publishJobId: string;
  publishResultId: string;
  publishedAt: string;
  contentId: string;
  contentVariantId: string;
  variantGenerationRequestId: string;
  sourceGenerationRequestId: string;
  generationRunId: string;
  skillPackageVersionId: string;
  skillId: string;
  skillVersion: string;
  promptVersion: string;
  retrievedKnowledgeIds: string[];
  mediaAccountId: string;
  mediaAccountLabel: string;
  platformId: string;
  platformLabel: string;
  publishFormatId: string;
  metricId: string;
  metricCapturedAt?: string;
  metricFreshness: 'missing' | 'stale' | 'fresh';
  metricSnapshot?: CreationPerformanceMetricSnapshot;
};

export type CreationPerformanceResponse = {
  generatedAt: string;
  window: {
    from: string;
    to: string;
  };
  minimumFreshSampleCount: number;
  freshnessThresholdDays: number;
  summary: CreationPerformanceAggregate;
  byVariant: CreationPerformanceAggregate[];
  byAccount: CreationPerformanceAggregate[];
  byPlatform: CreationPerformanceAggregate[];
  byPublishFormat: CreationPerformanceAggregate[];
  bySkillPackage: CreationPerformanceAggregate[];
  byKnowledgeEvidence: CreationPerformanceAggregate[];
  lineage: CreationPerformanceLineage[];
};

export type MediaAccountSyncJob = {
  id: string;
  workspaceId: string;
  mediaAccountId: string;
  platformId: string;
  requestedByUserId: string;
  syncType: string;
  status: string;
  requestedAt: string;
  startedAt?: string;
  finishedAt?: string;
  idempotencyKey: string;
  requestPayload: Record<string, unknown>;
  resultSummary: Record<string, unknown>;
  errorMessage: string;
  attemptCount: number;
  maxAttempts: number;
  lastAttemptAt?: string;
  nextAttemptAt?: string;
  lastErrorCode: string;
  attemptHistory: Array<{
    attempt: number;
    status: string;
    startedAt: string;
    finishedAt: string;
    errorCode?: string;
    message?: string;
  }>;
  createdAt: string;
  updatedAt: string;
};

export type MediaAccountMatrixItem = {
  account: MediaAccount;
  platform: MediaPlatform;
  latestSnapshot?: MediaAccountMetricSnapshot;
  latestSyncJob?: MediaAccountSyncJob;
  contentMetricCount: number;
  dataFreshness: string;
  warnings: string[];
};

export type CreatorVerificationState = 'unverified' | 'pending' | 'verified' | 'rejected';

export type CreatorAvailabilityStatus = 'available' | 'limited' | 'unavailable';

export type Creator = {
  id: string;
  displayName: string;
  legalName?: string;
  bio: string;
  avatarUrl: string;
  contactEmail?: string;
  verticals: string[];
  audienceAttributes: Record<string, string>;
  basePriceCents: number;
  currency: string;
  availabilityStatus: CreatorAvailabilityStatus;
  collaborationPolicy: string;
  verificationState: CreatorVerificationState;
  brandSafetyLevel: string;
  createdAt: string;
  updatedAt: string;
};

export type CreatorMediaAccount = {
  id: string;
  creatorId: string;
  platformId: string;
  platformName: string;
  handle: string;
  profileUrl: string;
  followerCount: number;
  averageEngagementRate: number;
  verticals: string[];
  audienceAttributes: Record<string, string>;
  accountAccessMode: 'creator_operated' | 'agency_authorized' | 'public_profile' | string;
  verified: boolean;
  createdAt: string;
  updatedAt: string;
};

export type CreatorShortlist = {
  id: string;
  workspaceId: string;
  creatorId: string;
  name: string;
  fitScore: number;
  qualificationStatus: 'watching' | 'qualified' | 'rejected' | 'ordered' | string;
  brandSafetyLevel: string;
  brandSafetyNotes: string;
  operatorNotes: string;
  createdByUserId: string;
  createdAt: string;
  updatedAt: string;
};

export type CreatorCampaignBriefStatus = 'draft' | 'active' | 'archived';

export type CreatorCampaignBrief = {
  id: string;
  workspaceId: string;
  title: string;
  objective: string;
  productName: string;
  targetAudience: string;
  platformTargets: string[];
  deliverableRequirements: string[];
  disclosureRequirements: string[];
  prohibitedClaims: string[];
  authorizationScope: string;
  contentUsageRights: string;
  reviewWindowHours: number;
  deadlineAt?: string;
  budgetCents: number;
  currency: string;
  status: CreatorCampaignBriefStatus;
  createdByUserId: string;
  createdAt: string;
  updatedAt: string;
};

export type CreatorOrderStatus =
  | 'proposed'
  | 'accepted'
  | 'in_progress'
  | 'submitted'
  | 'approved'
  | 'published'
  | 'completed'
  | 'canceled'
  | 'disputed';

export type CreatorOrder = {
  id: string;
  workspaceId: string;
  briefId: string;
  creatorId: string;
  status: CreatorOrderStatus;
  priceCents: number;
  depositCents: number;
  serviceFeeCents: number;
  currency: string;
  disclosureRequirements: string[];
  deliverableRequirements: string[];
  authorizationScope: string;
  contentUsageRights: string;
  dueAt?: string;
  acceptedAt?: string;
  completedAt?: string;
  lastMessage: string;
  createdByUserId: string;
  createdAt: string;
  updatedAt: string;
};

export type CreatorDeliverableStatus = 'submitted' | 'revision_requested' | 'approved' | 'rejected' | 'published';

export type CreatorDeliverable = {
  id: string;
  workspaceId: string;
  orderId: string;
  creatorId: string;
  type: string;
  title: string;
  content: string;
  assetUrls: string[];
  status: CreatorDeliverableStatus;
  externalUrl: string;
  publicationProofUrl: string;
  publicationProofNote: string;
  reviewFeedback: string;
  revision: number;
  submittedAt: string;
  reviewedAt?: string;
  publishedAt?: string;
  createdAt: string;
  updatedAt: string;
};

export type CreatorSettlementStatus = 'pending' | 'invoiced' | 'payable' | 'paid' | 'refunded' | 'disputed' | 'canceled';

export type CreatorSettlement = {
  id: string;
  workspaceId: string;
  orderId: string;
  creatorId: string;
  status: CreatorSettlementStatus;
  priceCents: number;
  depositCents: number;
  serviceFeeCents: number;
  creatorPayoutCents: number;
  currency: string;
  invoiceId: string;
  dueAt?: string;
  paidAt?: string;
  createdAt: string;
  updatedAt: string;
};

export type CreatorComplianceEvidenceType =
  | 'ad_disclosure'
  | 'authorization_record'
  | 'usage_rights'
  | 'review_log'
  | 'publication_proof'
  | 'dispute_record';

export type CreatorComplianceEvidence = {
  id: string;
  workspaceId: string;
  orderId: string;
  deliverableId: string;
  creatorId: string;
  evidenceType: CreatorComplianceEvidenceType;
  disclosureText: string;
  authorizationScope: string;
  contentUsageRights: string;
  externalUrl: string;
  fileUrl: string;
  notes: string;
  createdByUserId: string;
  createdAt: string;
};

export type CreatorDetail = {
  creator: Creator;
  mediaAccounts: CreatorMediaAccount[];
  shortlists: CreatorShortlist[];
};

export type ContentStatus = 'draft' | 'review' | 'approved' | 'scheduled' | 'published' | 'failed' | 'archived';

export type Content = {
  id: string;
  workspaceId: string;
  knowledgeBaseId: string;
  attributedMediaAccountId: string;
  title: string;
  summary: string;
  body: string;
  keywords: string[];
  status: ContentStatus;
  author: string;
  source: string;
  attributionMetadata: Record<string, unknown>;
  updatedAt: string;
};

export type ContentVariantStatus = 'draft' | 'review' | 'ready' | 'scheduled' | 'published' | 'failed' | 'archived';

export type ContentVariant = {
  id: string;
  workspaceId: string;
  masterContentId: string;
  platformId: string;
  publishFormatId: string;
  mediaAccountId: string;
  title: string;
  summary: string;
  body: string;
  keywords: string[];
  status: ContentVariantStatus;
  source: string;
  generationRequestId: string;
  generationRunId: string;
  provenance: Record<string, unknown>;
  createdAt: string;
  updatedAt: string;
};

export type ContentVariantTarget = {
  platformId: string;
  publishFormatId: string;
  mediaAccountId?: string;
};

export type GenerateContentVariantsPayload = {
  targets: ContentVariantTarget[];
};

export type ContentVariantGenerationOutcome = {
  target: ContentVariantTarget;
  status: 'created' | 'reused' | 'failed';
  variant?: ContentVariant;
  error?: string;
};

export type GenerateContentVariantsResponse = {
  masterContentId: string;
  outcomes: ContentVariantGenerationOutcome[];
};

export type GenerationPipelinePlan = {
  inputAnalysis: boolean;
  contentPlan: boolean;
  qualityCheck: boolean;
  rewriteRounds: number;
};

export type GenerationPipelineSettings = {
  free: GenerationPipelinePlan;
  vip: GenerationPipelinePlan;
};

export type PerformanceInsightTarget = {
  platformId: string;
  publishFormatId: string;
  mediaAccountId: string;
  skillPackageVersionId: string;
  knowledgeEvidenceIds: string[];
};

export type PerformanceInsightMetrics = {
  averageViewCount: number;
  averageImpressionCount: number;
  averageEngagementCount: number;
  engagementPerView: number;
  averageEngagementRate: number;
};

export type PerformanceInsightEvidence = {
  publishJobIds: string[];
  metricIds: string[];
  contentVariantIds: string[];
  sourceGenerationRequestIds: string[];
  retrievedKnowledgeEvidenceIds: string[];
};

export type PerformanceInsightSignal = {
  dimension: string;
  key: string;
  label: string;
  sampleCount: number;
  measuredCount: number;
  missingCount: number;
  staleCount: number;
  freshMeasuredCount: number;
  freshnessStatus: string;
  confidence: string;
  comparisonEligible: boolean;
  latestCapturedAt?: string;
  metrics: PerformanceInsightMetrics;
  evidence: PerformanceInsightEvidence;
};

export type PerformanceInsightContext = {
  requested: boolean;
  decision: 'pending' | 'disabled' | 'no_eligible_data' | 'selected' | string;
  reason: string;
  contextVersion: string;
  generatedAt: string;
  target: PerformanceInsightTarget;
  selectedAggregateKeys: string[];
  signals: PerformanceInsightSignal[];
  guidance: string[];
  serializedBytes: number;
};

export type GenerationTraceStep = {
  id: string;
  label: string;
  status: 'succeeded' | 'failed' | 'skipped' | string;
  summary: string;
  details: string[];
  warnings: string[];
  performanceInsights?: PerformanceInsightContext;
};

export type GenerationTrace = {
  subscriptionTier: string;
  pipeline: GenerationPipelinePlan;
  steps: GenerationTraceStep[];
  warnings: string[];
  retrievedKnowledgeIds: string[];
  performanceInsights: PerformanceInsightContext;
};

export type GenerateContentResponse = {
  content: Content;
  trace: GenerationTrace;
};

export type ContentGenerationRunStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled';

export type ContentGenerationRunResponse = {
  runId: string;
  status: ContentGenerationRunStatus | string;
  content?: Content;
  trace: GenerationTrace;
  error?: string;
  lastEventSequence: number;
  createdAt: string;
  updatedAt: string;
  finishedAt?: string;
};

export type ContentGenerationRunEvent = {
  eventId: string;
  runId: string;
  type: 'step' | 'done' | 'failed' | 'canceled' | string;
  sequence: number;
  step?: GenerationTraceStep;
  trace?: GenerationTrace;
  content?: Content;
  error?: string;
  createdAt: string;
};

export type GenerateCampaignCalendarItemContentResponse = {
  content: Content;
  trace: GenerationTrace;
  calendarItem: CampaignCalendarItem;
  attribution: CampaignAttributionMetadata;
};

export type SkillPackageStatus = 'draft' | 'in_review' | 'approved' | 'published' | 'rejected' | 'deprecated';

export type SkillPackageVersionStatus = 'draft' | 'submitted' | 'approved' | 'rejected' | 'published' | 'deprecated';

export type SkillPackage = {
  id: string;
  name: string;
  slug: string;
  description: string;
  category: string;
  targetPlatform: string;
  targetIndustry: string;
  supportedContentFormats: string[];
  authorId: string;
  authorName: string;
  listingStatus: SkillPackageStatus;
  priceCents: number;
  currency: string;
  revenueShareBps: number;
  latestVersionId: string;
  publishedVersionId: string;
  createdAt: string;
  updatedAt: string;
};

export type SkillPackageVersion = {
  id: string;
  packageId: string;
  version: string;
  status: SkillPackageVersionStatus;
  promptContract: string;
  outputSchema: string;
  qualityRules: string;
  qaRules: string;
  publishPrepRules: string;
  changeNote: string;
  submittedAt?: string;
  reviewedAt?: string;
  publishedAt?: string;
  createdAt: string;
  updatedAt: string;
};

export type WorkspaceSkillEntitlement = {
  id: string;
  workspaceId: string;
  packageId: string;
  versionId: string;
  status: 'active' | 'expired' | 'canceled' | 'uninstalled';
  source: 'trial' | 'purchase' | 'subscription' | 'admin_grant';
  seats: number;
  priceCents: number;
  currency: string;
  currentPeriod: string;
  currentPeriodStartedAt?: string;
  currentPeriodEndsAt?: string;
  installedAt: string;
  expiresAt?: string;
  createdAt: string;
  updatedAt: string;
};

export type SkillPackageMarketplaceItem = {
  package: SkillPackage;
  version?: SkillPackageVersion;
  installed: boolean;
  entitlement?: WorkspaceSkillEntitlement;
};

export type InstalledSkillPackage = {
  entitlement: WorkspaceSkillEntitlement;
  package?: SkillPackage;
  version?: SkillPackageVersion;
};

export type SkillPackageUsageMetric = {
  id: string;
  workspaceId: string;
  packageId: string;
  versionId: string;
  generationRequestId: string;
  contentId: string;
  metricType: 'generation' | 'formatting' | 'qa' | 'publish_prep';
  count: number;
  status: string;
  createdAt: string;
};

export type PublishScheduleFrequency = 'once' | 'daily' | 'weekly' | 'monthly';

export type PublishSchedule = {
  id: string;
  workspaceId: string;
  name: string;
  contentId: string;
  contentVariantId: string;
  variantPublishBatchId: string;
  mediaAccountId: string;
  frequency: PublishScheduleFrequency;
  nextRunAt: string;
  enabled: boolean;
  createdAt: string;
};

export type PublishJobStatus = 'queued' | 'running' | 'manual_pending' | 'succeeded' | 'failed' | 'retrying';

export type PublishJob = {
  id: string;
  workspaceId: string;
  scheduleId: string;
  contentId: string;
  contentVariantId: string;
  variantPublishBatchId: string;
  mediaAccountId: string;
  status: PublishJobStatus;
  scheduledAt: string;
  externalUrl: string;
  lastMessage: string;
  attributionMetadata: Record<string, unknown>;
  packageSnapshot?: PreparedPost | Record<string, unknown> | null;
  packageVersion?: number;
  packageDigest?: string;
};

export type MediaAccountPublishResult = {
  id: string;
  workspaceId: string;
  jobId: string;
  mediaAccountId: string;
  status: string;
  externalUrl: string;
  externalId: string;
  response: Record<string, unknown>;
  errorMessage: string;
  createdAt: string;
};

export type MediaAccountPublishWorkload = {
  job: PublishJob;
  schedule?: PublishSchedule;
  content?: Content;
  variant?: ContentVariant;
  latestResult?: MediaAccountPublishResult;
  latestRun?: PublishJobRun;
};

export type MediaAccountPublishWorkloadSummary = {
  total: number;
  queued: number;
  running: number;
  manualPending: number;
  failed: number;
  succeeded: number;
  retrying: number;
};

export type MediaAccountPublishWorkloadPage = {
  items: MediaAccountPublishWorkload[];
  summary: MediaAccountPublishWorkloadSummary;
  hasMore: boolean;
  nextCursor?: string;
};

export type MatrixAlertStatus = 'open' | 'acknowledged' | 'resolved';
export type MatrixAlertSeverity = 'info' | 'warning' | 'critical';
export type MatrixAlertRuleType = 'authorization_expired' | 'health_changed' | 'metrics_stale' | 'sync_exhausted' | 'follower_anomaly' | 'publish_failed';

export type MatrixAlert = {
  id: string;
  workspaceId: string;
  mediaAccountId: string;
  ruleType: MatrixAlertRuleType;
  resourceType: string;
  resourceId: string;
  status: MatrixAlertStatus;
  severity: MatrixAlertSeverity;
  title: string;
  message: string;
  dedupeKey: string;
  fingerprint: string;
  evidence: Record<string, unknown>;
  firstObservedAt: string;
  lastObservedAt: string;
  currentCycleStartedAt: string;
  evaluatedAt: string;
  occurrenceCount: number;
  recurrenceCount: number;
  assigneeUserId: string;
  acknowledgedByUserId: string;
  acknowledgedAt?: string;
  resolvedByUserId: string;
  resolvedAt?: string;
  version: number;
  createdAt: string;
  updatedAt: string;
};

export type MatrixAlertEvent = {
  id: string;
  workspaceId: string;
  alertId: string;
  eventType: string;
  fromStatus?: MatrixAlertStatus;
  toStatus?: MatrixAlertStatus;
  actorUserId: string;
  evidence: Record<string, unknown>;
  createdAt: string;
};

export type MatrixAlertPage = {
  items: MatrixAlert[];
  summary: { total: number; open: number; acknowledged: number; resolved: number; critical: number };
  hasMore: boolean;
  nextCursor?: string;
};

export type MatrixAnalysisDimension = 'summary' | 'platform' | 'account' | 'group' | 'role' | 'region' | 'owner';

export type MatrixAnalysisCoverage = {
  sampleCount: number;
  fresh: number;
  stale: number;
  expired: number;
  missing: number;
};

export type MatrixAnalysisRate = {
  basis: string;
  value?: number;
  sampleCount: number;
};

export type MatrixAnalysisAggregate = {
  key: string;
  label: string;
  rank?: number;
  accountCount: number;
  publicationCount: number;
  followerStart?: number;
  followerEnd?: number;
  followerDelta?: number;
  followerSampleCount: number;
  followerAggregation: 'per_account_endpoint' | 'account_sum' | string;
  impressionCount?: number;
  viewCount?: number;
  likeCount?: number;
  commentCount?: number;
  shareCount?: number;
  favoriteCount?: number;
  clickCount?: number;
  engagementRates: MatrixAnalysisRate[];
  unifiedEngagementRate?: number;
  coverage: MatrixAnalysisCoverage;
  confidence: 'high' | 'medium' | 'low' | 'insufficient' | string;
  comparisonEligible: boolean;
  comparisonReasons: string[];
  rankingEligible: boolean;
  rankingReasons: string[];
};

export type MatrixExcludedEvidence = {
  evidenceId: string;
  platformId: string;
  mediaAccountId: string;
  metric: string;
  observedValue?: number;
  sourceKey?: string;
  aggregationMode?: string;
  basis?: string;
  reason: string;
};

export type MatrixAnalysisResult = {
  workspaceId: string;
  from: string;
  to: string;
  evaluatedAt: string;
  schemaVersion: number;
  dimensionBasis: 'assignment_at_metric_time' | string;
  summary: MatrixAnalysisAggregate;
  byPlatform: MatrixAnalysisAggregate[];
  byAccount: MatrixAnalysisAggregate[];
  byGroup: MatrixAnalysisAggregate[];
  byRole: MatrixAnalysisAggregate[];
  byRegion: MatrixAnalysisAggregate[];
  byOwner: MatrixAnalysisAggregate[];
  evidenceIds: string[];
  excludedEvidence: MatrixExcludedEvidence[];
};

export type MatrixAnalysisQuery = {
  from: string;
  to: string;
  platformId?: string;
  accountId?: string;
  group?: string;
  role?: string;
  region?: string;
  ownerId?: string;
};

export type MatrixReportCadence = 'weekly' | 'monthly' | 'brand';

export type MatrixReportDefinition = {
  id: string;
  workspaceId: string;
  name: string;
  cadence: MatrixReportCadence;
  status: 'active' | 'archived';
  filters: Record<string, string>;
  version: number;
  createdByUserId: string;
  createdAt: string;
  updatedAt: string;
};

export type MatrixReportSnapshot = {
  id: string;
  workspaceId: string;
  definitionId: string;
  definitionVersion: number;
  idempotencyKey: string;
  requestHash: string;
  from: string;
  to: string;
  evaluatedAt: string;
  schemaVersion: number;
  definitionSnapshot: MatrixReportDefinition;
  analysisSnapshot: MatrixAnalysisResult;
  evidenceIds: string[];
  createdByUserId: string;
  createdAt: string;
};

export type MatrixIntelligenceWatchType = 'hotspot' | 'competitor_account' | 'competitor_content' | 'industry_benchmark';
export type MatrixIntelligenceCaptureMethod = 'manual_import' | 'partner_api' | 'public_feed';
export type MatrixIntelligenceFreshness = 'fresh' | 'stale' | 'expired';
export type MatrixIntelligenceConfidence = 'high' | 'medium' | 'low';

export type MatrixIntelligenceWatchlist = {
  id: string;
  workspaceId: string;
  name: string;
  watchType: MatrixIntelligenceWatchType;
  status: 'active' | 'paused';
  createdByUserId?: string;
  createdAt: string;
  updatedAt: string;
};

export type MatrixIntelligenceTarget = {
  id: string;
  workspaceId: string;
  watchlistId: string;
  targetType: MatrixIntelligenceWatchType;
  platformId?: string;
  label: string;
  externalReference: string;
  status: 'active' | 'paused';
  createdAt: string;
  updatedAt: string;
};

export type MatrixIntelligenceRun = {
  id: string;
  workspaceId: string;
  watchlistId: string;
  source: string;
  captureMethod: MatrixIntelligenceCaptureMethod;
  status: 'succeeded' | 'partial' | 'failed';
  idempotencyKey: string;
  observationCount: number;
  resultSummary: Record<string, unknown>;
  requestedByUserId?: string;
  startedAt: string;
  finishedAt: string;
  createdAt: string;
};

export type MatrixIntelligenceObservation = {
  id: string;
  workspaceId: string;
  watchlistId: string;
  targetId: string;
  collectionRunId: string;
  source: string;
  captureMethod: MatrixIntelligenceCaptureMethod;
  platformId?: string;
  metricKey: string;
  metricUnit: string;
  metricValue: number;
  aggregationSemantics: 'point_in_time' | 'interval' | 'cumulative';
  engagementRateBasis?: string;
  windowFrom: string;
  windowTo: string;
  observedAt: string;
  capturedAt: string;
  freshness: MatrixIntelligenceFreshness;
  freshnessEvaluatedAt: string;
  confidence: MatrixIntelligenceConfidence;
  evidence: Record<string, unknown>;
  dedupeKey: string;
  createdAt: string;
};

export type MatrixIntelligenceInsight = {
  id: string;
  workspaceId: string;
  insightType: MatrixIntelligenceWatchType;
  leftObservationId: string;
  rightObservationId: string;
  comparisonEligible: boolean;
  comparisonScore?: number;
  comparisonReasons: string[];
  title: string;
  summary: string;
  evidenceIds: string[];
  evaluatedAt: string;
  createdByUserId?: string;
  createdAt: string;
  handoffReference: { insightId: string };
};

export type MatrixIntelligenceObservationInput = {
  targetId: string;
  platformId?: string;
  metricKey: string;
  metricUnit: string;
  metricValue: number;
  aggregationSemantics: 'point_in_time' | 'interval' | 'cumulative';
  engagementRateBasis?: string;
  windowFrom: string;
  windowTo: string;
  observedAt: string;
  dedupeKey: string;
  confidence: MatrixIntelligenceConfidence;
  evidence: Record<string, string>;
};

export type PublishBatchTarget = {
  variantId: string;
  mediaAccountId: string;
  name?: string;
  frequency?: PublishScheduleFrequency;
  nextRunAt: string;
};

export type CreatePublishBatchPayload = {
  targets: PublishBatchTarget[];
};

export type PublishBatchOutcome = {
  target: PublishBatchTarget;
  status: 'queued' | 'manual_pending' | 'failed';
  schedule?: PublishSchedule;
  job?: PublishJob;
  code?: string;
  error?: string;
};

export type CreatePublishBatchResponse = {
  batchId: string;
  outcomes: PublishBatchOutcome[];
  idempotentReplay: boolean;
};

export type PublishJobRunStatus = 'queued' | 'running' | 'succeeded' | 'manual_required' | 'failed' | 'timeout' | 'canceled';

export type PublishJobRunEventStatus = 'pending' | 'running' | 'succeeded' | 'failed' | 'skipped' | 'manual_required' | 'timeout' | 'canceled';

export type PublishJobRun = {
  id: string;
  workspaceId: string;
  jobId: string;
  attempt: number;
  status: PublishJobRunStatus;
  preparedPost: Record<string, unknown>;
  publishResult: Record<string, unknown>;
  errorMessage: string;
  createdBy: string;
  startedAt?: string | null;
  finishedAt?: string | null;
  createdAt: string;
  updatedAt: string;
};

export type PublishJobRunEvent = {
  id: string;
  workspaceId: string;
  jobId: string;
  runId: string;
  stage: string;
  nodeId: string;
  status: PublishJobRunEventStatus;
  title: string;
  message: string;
  details: Record<string, unknown>;
  evidence: Record<string, unknown>;
  errorCode: string;
  errorMessage: string;
  sequence: number;
  startedAt?: string | null;
  finishedAt?: string | null;
  createdAt: string;
};

export type CampaignStatus = 'draft' | 'planned' | 'active' | 'paused' | 'completed' | 'archived';

export type Campaign = {
  id: string;
  workspaceId: string;
  name: string;
  description: string;
  status: CampaignStatus;
  goal: string;
  products: string[];
  targetAudiences: string[];
  channels: string[];
  mediaAccountIds: string[];
  startAt?: string | null;
  endAt?: string | null;
  budgetCents: number;
  currency: string;
  contentQuota: number;
  approvalPolicy: string;
  successMetrics: string[];
  metadata: Record<string, unknown>;
  createdAt: string;
  updatedAt: string;
};

export type CampaignTopicStatus =
  | 'idea'
  | 'planned'
  | 'drafted'
  | 'approved'
  | 'scheduled'
  | 'published'
  | 'canceled';

export type CampaignTopic = {
  id: string;
  workspaceId: string;
  campaignId: string;
  title: string;
  brief: string;
  contentType: string;
  targetAudience: string;
  funnelStage: string;
  keywords: string[];
  status: CampaignTopicStatus;
  contentId: string;
  metadata: Record<string, unknown>;
  createdAt: string;
  updatedAt: string;
};

export type CampaignCalendarItemStatus =
  | 'planned'
  | 'drafting'
  | 'review'
  | 'scheduled'
  | 'published'
  | 'skipped'
  | 'canceled';

export type CampaignCalendarItem = {
  id: string;
  workspaceId: string;
  campaignId: string;
  topicId: string;
  contentId: string;
  publishScheduleId: string;
  publishJobId: string;
  mediaAccountId: string;
  assignedUserId: string;
  title: string;
  brief: string;
  contentType: string;
  channel: string;
  publishWindowStartAt?: string | null;
  publishWindowEndAt?: string | null;
  status: CampaignCalendarItemStatus;
  dependencyItemIds: string[];
  approvalRequired: boolean;
  approvalStatus: string;
  metadata: Record<string, unknown>;
  createdAt: string;
  updatedAt: string;
};

export type CampaignMetric = {
  id: string;
  workspaceId: string;
  campaignId: string;
  calendarItemId: string;
  contentId: string;
  publishJobId: string;
  mediaAccountId: string;
  metricName: string;
  metricValue: number;
  metricUnit: string;
  source: string;
  collectedAt: string;
  metadata: Record<string, unknown>;
  createdAt: string;
};

export type CampaignRollup = {
  id: string;
  workspaceId: string;
  campaignId: string;
  periodStart: string;
  periodEnd: string;
  contentCount: number;
  scheduledCount: number;
  publishedCount: number;
  failedCount: number;
  impressionCount: number;
  engagementCount: number;
  clickCount: number;
  conversionCount: number;
  spendCents: number;
  revenueCents: number;
  metadata: Record<string, unknown>;
  createdAt: string;
};

export type CampaignAttributionMetadata = {
  source: string;
  entryPoint: string;
  requestId: string;
  skillPackageVersionId: string;
  knowledgeBaseIds: string[];
  operatorNotes: string;
};

export type CampaignAccountScope = {
  mediaAccountIds: string[];
  channels: string[];
};

export type CampaignPublishWindowIntent = {
  startAt?: string | null;
  endAt?: string | null;
};

export type CampaignPlanDraftTopic = {
  clientId: string;
  title: string;
  brief: string;
  contentType: string;
  targetAudience: string;
  funnelStage: string;
  keywords: string[];
  status: CampaignTopicStatus;
  accountScope: CampaignAccountScope;
  metadata: Record<string, unknown>;
};

export type CampaignPlanDraftCalendarItem = {
  clientId: string;
  topicClientId: string;
  title: string;
  brief: string;
  contentType: string;
  channel: string;
  mediaAccountId: string;
  publishWindowStartAt?: string | null;
  publishWindowEndAt?: string | null;
  status: CampaignCalendarItemStatus;
  approvalRequired: boolean;
  approvalStatus: string;
  metadata: Record<string, unknown>;
};

export type CampaignPlanDraftProvenance = {
  mode: string;
  provider: string;
  generatedBy: string;
  previewOnly: boolean;
  sideEffects: string[];
  createdAt: string;
  contractVersion: string;
};

export type CampaignPlanDraftResponse = {
  workspaceId: string;
  campaignId: string;
  theme: string;
  constraints: string[];
  targetAudiences: string[];
  products: string[];
  channels: string[];
  contentTypes: string[];
  successMetrics: string[];
  accountScope: CampaignAccountScope;
  planningWindow: CampaignPublishWindowIntent;
  draftTopics: CampaignPlanDraftTopic[];
  draftCalendarItems: CampaignPlanDraftCalendarItem[];
  warnings: string[];
  provenance: CampaignPlanDraftProvenance;
  attribution: CampaignAttributionMetadata;
  metadata: Record<string, unknown>;
};

export type CampaignContentEnrollmentResponse = {
  calendarItem: CampaignCalendarItem;
  attribution: CampaignAttributionMetadata;
};

export type CampaignRecommendation = {
  type: string;
  title: string;
  reason: string;
  metadata: Record<string, unknown>;
  severity?: string;
  ruleId?: string;
  evidence?: string[];
  actionLabel?: string;
  actionTarget?: string;
};

export type CampaignAttributionMetricTotals = {
  calendarItemCount: number;
  contentCount: number;
  publishJobCount: number;
  scheduledItemCount: number;
  publishedItemCount: number;
  failedItemCount: number;
  impressionCount: number;
  viewCount: number;
  engagementCount: number;
  likeCount: number;
  commentCount: number;
  shareCount: number;
  favoriteCount: number;
  clickCount: number;
  engagementRate: number;
};

export type CampaignAttributionTotals = CampaignAttributionMetricTotals & {
  metricSnapshotCount: number;
  firstMetricDate: string;
  lastMetricDate: string;
  latestCapturedAt?: string;
};

export type CampaignPlatformAttributionTotal = {
  platformId: string;
  platformName: string;
  platformType: string;
  accountCount: number;
  metricSnapshotCount: number;
  latestCapturedAt?: string;
  totals: CampaignAttributionMetricTotals;
};

export type CampaignAccountAttributionTotal = {
  mediaAccountId: string;
  mediaAccountName: string;
  platformId: string;
  platformName: string;
  platformType: string;
  healthStatus: string;
  syncStatus: string;
  lastMetricsSyncedAt?: string;
  dataFreshness: string;
  metricSnapshotCount: number;
  latestCapturedAt?: string;
  totals: CampaignAttributionMetricTotals;
};

export type CampaignContentAttributionTotal = {
  calendarItemId: string;
  contentId: string;
  publishJobId: string;
  mediaAccountId: string;
  platformId: string;
  title: string;
  status: string;
  externalUrl: string;
  metricSnapshotCount: number;
  firstMetricDate: string;
  lastMetricDate: string;
  latestCapturedAt?: string;
  totals: CampaignAttributionMetricTotals;
};

export type CampaignTimeWindowAttributionTotal = {
  windowKey: string;
  windowLabel: string;
  windowStart: string;
  windowEnd: string;
  granularity: string;
  metricSnapshotCount: number;
  totals: CampaignAttributionMetricTotals;
};

export type CampaignAttributionCoverage = {
  attributedCalendarItemCount: number;
  contentBackedItemCount: number;
  publishedOrSucceededJobCount: number;
  metricBackedContentCount: number;
  metricBackedAccountCount: number;
  metricMissingContentCount: number;
  metricMissingPublishJobCount: number;
  staleMetricAccountCount: number;
  ambiguousMetricMatchCount: number;
  unattributedMetricRowCount: number;
  warnings: string[];
};

export type CampaignAttributionReportMeta = {
  metricSource: string;
  metricSnapshotCount: number;
  attributedMetricRowCount: number;
  unattributedMetricRowCount: number;
  reportingWindowFrom?: string;
  reportingWindowTo?: string;
  generatedAt: string;
  warnings: string[];
};

export type CampaignReportSummary = {
  workspaceId: string;
  campaignId: string;
  status: CampaignStatus;
  calendarItemCount: number;
  contentCount: number;
  publishJobCount: number;
  plannedItemCount: number;
  scheduledItemCount: number;
  publishedItemCount: number;
  failedItemCount: number;
  statusCounts: Record<string, number>;
  metricTotals: Record<string, number>;
  metrics: CampaignMetric[];
  rollups: CampaignRollup[];
  recommendations: CampaignRecommendation[];
  reportingWindowFrom?: string;
  reportingWindowTo?: string;
  updatedAt: string;
  totals?: CampaignAttributionTotals;
  platformTotals?: CampaignPlatformAttributionTotal[];
  accountTotals?: CampaignAccountAttributionTotal[];
  contentTotals?: CampaignContentAttributionTotal[];
  timeWindowTotals?: CampaignTimeWindowAttributionTotal[];
  attributionCoverage?: CampaignAttributionCoverage;
  attributionReport?: CampaignAttributionReportMeta;
};

export type CampaignOptimizationAction = 'add_topic' | 'pause_topic' | 'reschedule_item' | 'reuse_topic' | 'diagnostic';

export type CampaignOptimizationSuggestion = {
  id: string;
  ruleId: string;
  action: CampaignOptimizationAction;
  severity: 'info' | 'warning' | 'critical';
  title: string;
  reason: string;
  evidence: string[];
  confidence: number;
  target: {
    topicId?: string;
    calendarItemId?: string;
    contentId?: string;
    publishJobId?: string;
    mediaAccountId?: string;
    platformId?: string;
    windowKey?: string;
  };
  proposedChange: {
    title?: string;
    brief?: string;
    contentType?: string;
    channel?: string;
    mediaAccountId?: string;
    publishWindowStartAt?: string | null;
    publishWindowEndAt?: string | null;
    status?: string;
    sourceTopicId?: string;
    sourceCalendarItemId?: string;
  };
  previewOnly: boolean;
  requiresConfirmation: boolean;
  blocked: boolean;
  blockedReason: string;
  warnings: string[];
  metadata: Record<string, unknown>;
};

export type CampaignOptimizationSuggestionsResponse = {
  workspaceId: string;
  campaignId: string;
  generatedAt: string;
  sourceReport: {
    metricSource: string;
    metricSnapshotCount: number;
    attributedMetricRowCount: number;
    reportingWindowFrom?: string;
    reportingWindowTo?: string;
    warnings: string[];
  };
  dataReadiness: {
    hasAttribution: boolean;
    hasMetricBackedContent: boolean;
    hasEnoughComparisons: boolean;
    warnings: string[];
  };
  suggestions: CampaignOptimizationSuggestion[];
  warnings: string[];
};

export type BrandAssetStatus = 'active' | 'archived';

export type BrandAsset = {
  id: string;
  workspaceId: string;
  type: string;
  name: string;
  description: string;
  content: string;
  channels: string[];
  tags: string[];
  source: string;
  status: BrandAssetStatus;
  metadata: Record<string, string>;
  createdAt: string;
  updatedAt: string;
};

export type BrandGuardrail = {
  id: string;
  workspaceId: string;
  assetId: string;
  name: string;
  category: string;
  channel: string;
  sourceType: string;
  sourceId: string;
  severity: string;
  rules: string[];
  action: string;
  enabled: boolean;
  createdAt: string;
  updatedAt: string;
};

export type ApprovalWorkflowStatus = 'draft' | 'active' | 'completed' | 'canceled';

export type ApprovalStage = {
  name: string;
  approverRole: string;
  requiredApprovals: number;
};

export type ApprovalWorkflow = {
  id: string;
  workspaceId: string;
  resourceType: string;
  resourceId: string;
  name: string;
  status: ApprovalWorkflowStatus;
  stages: ApprovalStage[];
  createdByUserId: string;
  createdAt: string;
  updatedAt: string;
};

export type ApprovalTaskStatus = 'pending' | 'approved' | 'rejected' | 'skipped' | 'canceled';

export type ApprovalTask = {
  id: string;
  workspaceId: string;
  workflowId: string;
  resourceType: string;
  resourceId: string;
  stageName: string;
  assigneeUserId: string;
  assigneeRole: string;
  status: ApprovalTaskStatus;
  decision: string;
  comment: string;
  processedByUserId: string;
  dueAt?: string;
  processedAt?: string;
  createdAt: string;
  updatedAt: string;
};

export type ComplianceFinding = {
  id: string;
  checkId: string;
  workspaceId: string;
  severity: string;
  category: string;
  evidence: string;
  finding: string;
  action: string;
  sourceType: string;
  sourceId: string;
  createdAt: string;
};

export type ComplianceCheckStatus = 'queued' | 'running' | 'completed' | 'failed';

export type ComplianceCheck = {
  id: string;
  workspaceId: string;
  resourceType: string;
  resourceId: string;
  channel: string;
  status: ComplianceCheckStatus;
  riskLevel: string;
  summary: string;
  findings: ComplianceFinding[];
  createdByUserId: string;
  createdAt: string;
  updatedAt: string;
};

export type AgencyClientRelation = {
  id: string;
  agencyWorkspaceId: string;
  clientWorkspaceId: string;
  clientName: string;
  status: string;
  scopes: string[];
  notes: string;
  createdAt: string;
  updatedAt: string;
};

export type ReportPackage = {
  id: string;
  workspaceId: string;
  name: string;
  reportType: string;
  audience: string;
  periodStart: string;
  periodEnd: string;
  status: string;
  sections: string[];
  metrics: Record<string, unknown>;
  summary: string;
  generatedByUserId: string;
  createdAt: string;
  updatedAt: string;
};

export type StrategyRecommendation = {
  id: string;
  workspaceId: string;
  sourceType: string;
  recommendationType: string;
  title: string;
  rationale: string;
  evidence: string[];
  action: string;
  confidence: number;
  status: string;
  createdAt: string;
  updatedAt: string;
};

export type PreparedPostCopyBlock = {
  label: string;
  value: string;
};

export type XiaohongshuTemplateIntent = 'auto' | 'minimal' | 'literary' | 'structured' | 'notebook' | 'visual';

export type XiaohongshuContentDeclarationType =
  | 'none'
  | 'fictional_entertainment'
  | 'ai_generated'
  | 'marketing'
  | 'content_source';

export type XiaohongshuContentSource = 'self_created' | 'reposted';

export type XiaohongshuVisibility = 'public' | 'private' | 'mutual';

export type XiaohongshuPlatformPayload = {
  noteTitle: string;
  caption: string;
  topics: string[];
  templateIntent: XiaohongshuTemplateIntent;
  cover: {
    showAuthor: boolean;
    authorName: string;
    showReadingInfo: boolean;
  };
  contentDeclaration: {
    type: XiaohongshuContentDeclarationType;
    source?: XiaohongshuContentSource;
  };
  visibility: XiaohongshuVisibility;
  allowRemix: boolean;
  allowCopy: boolean;
};

export type PreparedPostPlatformPayload = XiaohongshuPlatformPayload | Record<string, unknown>;

export type PreparedPost = {
  mode: string;
  platformType: string;
  platformName: string;
  publishFormatId: string;
  publishMode: string;
  title: string;
  body: string;
  hashtags: string[];
  copyBlocks: PreparedPostCopyBlock[];
  checklist: string[];
  warnings: string[];
  characterCount: number;
  preparedAt: string;
  platformPayload?: PreparedPostPlatformPayload;
};

export type PublishResult = {
  status: string;
  message: string;
  externalId: string;
  externalUrl: string;
  rawResponse: Record<string, unknown>;
};

export type Overview = {
  workspaceId: string;
  knowledgeBaseCount: number;
  mediaAccountCount: number;
  contentCount: number;
  scheduleCount: number;
  publishJobCount: number;
  draftCount: number;
  queuedJobs: number;
  failedJobs: number;
};

export type LoginResponse = {
  token: string;
  user: User;
  workspaces: Workspace[];
};

export type RegisterPayload = {
  name: string;
  email: string;
  password: string;
  workspaceName?: string;
};

export type CompleteOnboardingPayload = {
  workspaceId: string;
  industry: string;
  tones: string[];
  subscriptionPlanId?: string;
  skipSubscription?: boolean;
};

export type CompleteOnboardingResponse = {
  user: User;
  workspace: Workspace;
};

export type WorkspaceData = {
  user: User;
  workspaces: Workspace[];
  overview: Overview;
  knowledgeBases: KnowledgeBase[];
  knowledgeAssets: KnowledgeAsset[];
  mediaPlatforms: MediaPlatform[];
  mediaAccounts: MediaAccount[];
  contents: Content[];
  publishSchedules: PublishSchedule[];
  publishJobs: PublishJob[];
};

export type CreateKnowledgeBasePayload = {
  name: string;
  description: string;
};

export type CreateKnowledgeAssetFromTextPayload = {
  title?: string;
  text?: string;
  content?: string;
  knowledgeBaseId?: string;
  knowledgeBaseIds: string[];
  aiEnhancementEnabled?: boolean;
  summary?: string;
  tags?: string[];
  metadata?: Record<string, unknown>;
  mimeType?: string;
  originalFilename?: string;
  assetType?: string;
};

export type UploadKnowledgeAssetPayload = {
  file: File | Blob;
  title?: string;
  knowledgeBaseId?: string;
  knowledgeBaseIds: string[];
  aiEnhancementEnabled?: boolean;
  summary?: string;
  tags?: string[];
  mimeType?: string;
  assetType?: string;
};

export type CreateKnowledgeAssetResponse = {
  asset: KnowledgeAsset;
  task: KnowledgeProcessingTask;
  chunks: KnowledgeChunk[];
};

export type UpdateKnowledgeAssetBasesPayload = {
  knowledgeBaseIds: string[];
};

export type CreatePlatformKnowledgeBasePayload = {
  name: string;
  description: string;
  category: string;
  priceCents: number;
  currency: string;
  marketplaceListed: boolean;
};

export type CreatePlatformKnowledgeItemPayload = {
  knowledgeBaseId?: string;
  knowledgeBaseIds?: string[];
  type: string;
  title: string;
  content: string;
  enabled: boolean;
};

export type CreateMediaAccountPayload = {
  platformId: string;
  name: string;
  externalId: string;
  connectMethodId: string;
  loginMethod?: string;
  phoneNumber?: string;
  accountGroup?: string;
  ownershipType?: string;
  operatingRole?: string;
  persona?: string;
  positioning?: string;
  targetAudience?: string;
  contentCategories?: string[];
  healthNotes?: string;
  authorizationScopes?: string[];
  syncEnabled?: boolean;
  matrixMetadata?: Record<string, unknown>;
};

export type PatchMediaAccountProfilePayload = {
  version: number;
  parentAccountId?: string;
  accountGroup?: string;
  operatingRole?: string;
  brand?: string;
  businessLine?: string;
  region?: string;
  store?: string;
  responsibleUserId?: string;
};

export type PatchMediaAccountProfileResponse = {
  account: MediaAccount;
  assignment: MediaAccountAssignment;
};

export type MediaAccountBulkAction = 'assign_group' | 'assign_responsible' | 'set_sync_enabled' | 'request_sync';

export type MediaAccountBulkOperationPayload = {
  action: MediaAccountBulkAction;
  targets: Array<{ accountId: string; version: number }>;
  group?: string;
  responsibleUserId?: string;
  syncEnabled?: boolean;
  syncType?: 'profile' | 'metrics' | 'full';
};

export type MediaAccountBulkOperationResponse = {
  operation: MediaAccountBulkOperation;
  accounts: MediaAccount[];
  jobs?: MediaAccountSyncJob[];
  replayed: boolean;
  conflict: boolean;
};

export type CreateCreatorShortlistPayload = {
  creatorId: string;
  name?: string;
  fitScore?: number;
  qualificationStatus?: string;
  brandSafetyLevel?: string;
  brandSafetyNotes?: string;
  operatorNotes?: string;
};

export type CreateCreatorCampaignBriefPayload = {
  title: string;
  objective?: string;
  productName?: string;
  targetAudience?: string;
  platformTargets?: string[];
  deliverableRequirements?: string[];
  disclosureRequirements?: string[];
  prohibitedClaims?: string[];
  authorizationScope?: string;
  contentUsageRights?: string;
  reviewWindowHours?: number;
  deadlineAt?: string;
  budgetCents?: number;
  currency?: string;
  status?: CreatorCampaignBriefStatus;
};

export type CreateCreatorOrderPayload = {
  briefId: string;
  creatorId: string;
  priceCents?: number;
  depositCents?: number;
  serviceFeeCents?: number;
  currency?: string;
  disclosureRequirements?: string[];
  deliverableRequirements?: string[];
  authorizationScope?: string;
  contentUsageRights?: string;
  dueAt?: string;
  lastMessage?: string;
};

export type CreateCreatorOrderResponse = {
  order: CreatorOrder;
  settlement: CreatorSettlement;
};

export type SubmitCreatorDeliverablePayload = {
  type?: string;
  title?: string;
  content?: string;
  assetUrls?: string[];
};

export type ReviewCreatorDeliverablePayload = {
  decision: 'approve' | 'request_revision' | 'reject';
  feedback?: string;
};

export type RecordCreatorPublicationProofPayload = {
  externalUrl: string;
  publicationProofUrl?: string;
  publicationProofNote?: string;
  disclosureText: string;
  notes?: string;
  publishedAt?: string;
};

export type RecordCreatorPublicationProofResponse = {
  deliverable: CreatorDeliverable;
  order: CreatorOrder;
  settlement: CreatorSettlement;
  evidence: CreatorComplianceEvidence;
};

export type StartMediaAccountBrowserLoginPayload = Record<string, never>;

export type StartMediaAccountBrowserLoginResponse = {
  account: MediaAccount;
  expiresAt: string;
  mode?: string;
  strategy?: string;
  qrScreenshotData: string;
  qrLoginUrl: string;
  sessionId: string;
  browserProfile: string;
  stateFile: string;
  reused?: boolean;
  renewed?: boolean;
};

export type CompleteMediaAccountBrowserLoginPayload = {
  sessionId: string;
};

export type MediaAccountAuthState = {
  sessionId: string;
  platform: string;
  loginUrl: string;
  pageUrl: string;
  profileDir: string;
  stateFile: string;
  commandFile?: string;
  leaseFile?: string;
  status: string;
  message: string;
  loggedIn: boolean;
  captchaScreenshotData?: string;
  allowedActions: string[];
  warnings: string[];
  startedAt: string;
  lastCheckedAt: string;
  completedAt?: string;
  lastCommandId?: string;
};

export type StartMediaAccountAuthResponse = {
  account: MediaAccount;
  expiresAt: string;
  mode?: string;
  strategy?: string;
  sessionId: string;
  state: MediaAccountAuthState;
  stateFile: string;
  commandFile: string;
  reused?: boolean;
  renewed?: boolean;
};

export type MediaAccountAuthStatusResponse = {
  account: MediaAccount;
  state: MediaAccountAuthState;
};

export type MediaAccountAuthActionPayload = {
  sessionId: string;
  action: string;
  phoneNumber?: string;
  captchaCode?: string;
  smsCode?: string;
  payload?: Record<string, unknown>;
};

export type GenerateContentPayload = {
  keywords: string[];
  keywordPrompt?: string;
  contentType: string;
  platformId?: string;
  knowledgeBaseId?: string;
  knowledgeBaseIds?: string[];
  knowledgeScope?: {
    mode: 'auto' | 'selected' | 'none';
    knowledgeBaseIds?: string[];
  };
  publishFormatId?: string;
  mediaAccountId?: string;
  skillPackageVersionId?: string;
  usePerformanceInsights: boolean;
};

export type CreateContentPayload = {
  title: string;
  summary: string;
  body: string;
  author: string;
  knowledgeBaseId: string;
  keywords: string[];
  attributedMediaAccountId?: string;
  attributionMetadata?: Record<string, unknown>;
};

export type RequestMediaAccountSyncPayload = {
  syncType?: 'profile' | 'metrics' | 'content_metrics' | 'full' | string;
  idempotencyKey?: string;
  requestPayload?: Record<string, unknown>;
};

export type CreatePublishSchedulePayload = {
  name: string;
  contentId: string;
  mediaAccountId: string;
  frequency: PublishScheduleFrequency;
  nextRunAt: string;
};

export type CreateCampaignPayload = {
  name: string;
  description?: string;
  status?: CampaignStatus;
  goal?: string;
  products?: string[];
  targetAudiences?: string[];
  channels?: string[];
  mediaAccountIds?: string[];
  startAt?: string | null;
  endAt?: string | null;
  budgetCents?: number;
  currency?: string;
  contentQuota?: number;
  approvalPolicy?: string;
  successMetrics?: string[];
  metadata?: Record<string, unknown>;
};

export type UpdateCampaignPayload = Partial<CreateCampaignPayload>;

export type CreateCampaignTopicPayload = {
  title: string;
  brief?: string;
  contentType?: string;
  targetAudience?: string;
  funnelStage?: string;
  keywords?: string[];
  status?: CampaignTopicStatus;
  contentId?: string;
  metadata?: Record<string, unknown>;
};

export type CreateCampaignCalendarItemPayload = {
  topicId?: string;
  contentId?: string;
  publishScheduleId?: string;
  publishJobId?: string;
  mediaAccountId?: string;
  assignedUserId?: string;
  title: string;
  brief?: string;
  contentType?: string;
  channel?: string;
  publishWindowStartAt?: string;
  publishWindowEndAt?: string;
  status?: CampaignCalendarItemStatus;
  dependencyItemIds?: string[];
  approvalRequired?: boolean;
  approvalStatus?: string;
  metadata?: Record<string, unknown>;
};

export type CampaignAttributionPayload = {
  source?: string;
  entryPoint?: string;
  requestId?: string;
  skillPackageVersionId?: string;
  knowledgeBaseIds?: string[];
  operatorNotes?: string;
};

export type CreateCampaignPlanDraftPayload = {
  campaignId?: string;
  theme: string;
  constraints?: string[];
  targetAudiences?: string[];
  products?: string[];
  channels?: string[];
  contentTypes?: string[];
  successMetrics?: string[];
  accountScope?: Partial<CampaignAccountScope>;
  planningWindow?: CampaignPublishWindowIntent;
  metadata?: Record<string, unknown>;
  attribution?: CampaignAttributionPayload;
};

export type CampaignPlanTopicLinkPayload = {
  clientId: string;
  topicId: string;
};

export type CampaignPlanConfirmationSourceDraftPayload = {
  campaignId?: string;
  theme?: string;
  provenance?: Record<string, unknown>;
};

export type CreateCampaignPlanConfirmationPayload = {
  draftTopics: CampaignPlanDraftTopic[];
  draftCalendarItems: CampaignPlanDraftCalendarItem[];
  topicLinks?: CampaignPlanTopicLinkPayload[];
  attribution?: CampaignAttributionPayload;
  metadata?: Record<string, unknown>;
  sourceDraft?: CampaignPlanConfirmationSourceDraftPayload;
};

export type CampaignPlanConfirmationResponse = {
  campaignId: string;
  topics: CampaignTopic[];
  calendarItems: CampaignCalendarItem[];
  topicIdByClientId: Record<string, string>;
  calendarItemIdByClientId: Record<string, string>;
  createdTopicCount: number;
  linkedTopicCount: number;
  createdCalendarItemCount: number;
  attribution: CampaignAttributionMetadata;
  metadata: Record<string, unknown>;
};

export type CreateCampaignCopyPayload = {
  name?: string;
  description?: string;
  goal?: string;
  status?: Extract<CampaignStatus, 'draft' | 'planned'>;
  copyTopics?: boolean;
  copyCalendarItems?: boolean;
  copyAccountScope?: boolean;
  copyCampaignWindow?: boolean;
  copyCalendarWindows?: boolean;
  includeCanceledOrSkippedItems?: boolean;
  approvalStrategy?: 'reset_pending' | 'not_required';
  metadata?: Record<string, unknown>;
  attribution?: CampaignAttributionPayload;
};

export type CampaignCopyResponse = {
  sourceCampaignId: string;
  campaign: Campaign;
  topics: CampaignTopic[];
  calendarItems: CampaignCalendarItem[];
  topicIdBySourceId: Record<string, string>;
  calendarItemIdBySourceId: Record<string, string>;
  copiedTopicCount: number;
  copiedCalendarItemCount: number;
  skippedTopicCount: number;
  skippedCalendarItemCount: number;
  warnings: string[];
  attribution: CampaignAttributionMetadata;
  metadata: Record<string, unknown>;
};

export type ApplyCampaignOptimizationSuggestionPayload = {
  confirmation: boolean;
  action: CampaignOptimizationAction;
  proposedChange?: Partial<CampaignOptimizationSuggestion['proposedChange']>;
  attribution?: CampaignAttributionPayload;
  metadata?: Record<string, unknown>;
};

export type ApplyCampaignOptimizationSuggestionResponse = {
  workspaceId: string;
  campaignId: string;
  suggestion: CampaignOptimizationSuggestion;
  createdTopics: CampaignTopic[];
  updatedTopics: CampaignTopic[];
  createdCalendarItems: CampaignCalendarItem[];
  updatedCalendarItems: CampaignCalendarItem[];
  reportSummary?: CampaignReportSummary;
  warnings: string[];
  attribution: CampaignAttributionMetadata;
  metadata: Record<string, unknown>;
};

export type EnrollCampaignContentPayload = {
  topicId?: string;
  contentId: string;
  mediaAccountId?: string;
  assignedUserId?: string;
  title?: string;
  brief?: string;
  contentType?: string;
  channel?: string;
  publishWindowStartAt?: string;
  publishWindowEndAt?: string;
  dependencyItemIds?: string[];
  approvalRequired?: boolean;
  approvalStatus?: string;
  metadata?: Record<string, unknown>;
  attribution?: CampaignAttributionPayload;
};

export type GenerateCampaignCalendarItemContentPayload = {
  keywords?: string[];
  keywordPrompt?: string;
  contentType?: string;
  knowledgeBaseId?: string;
  knowledgeBaseIds?: string[];
  publishFormatId?: string;
  mediaAccountId?: string;
  skillPackageVersionId?: string;
  attribution?: CampaignAttributionPayload;
};

export type CreateCampaignCalendarItemPublishLinkPayload = {
  name?: string;
  mediaAccountId?: string;
  frequency?: PublishScheduleFrequency;
  nextRunAt: string;
  attribution?: CampaignAttributionPayload;
  metadata?: Record<string, unknown>;
};

export type CampaignCalendarItemPublishLinkResponse = {
  calendarItem: CampaignCalendarItem;
  schedule: PublishSchedule;
  job: PublishJob;
  attribution: CampaignAttributionMetadata;
};

export type PreparePublishPayload = {
  contentId: string;
  mediaAccountId: string;
  publishFormatId?: string;
  assetPaths?: string[];
  runNow?: boolean;
};

export type PreparePublishResponse = {
  job?: PublishJob;
  preparedPost: PreparedPost;
  publishResult?: PublishResult;
};

export type CreatePublishJobPayload = {
  contentId: string;
  mediaAccountId: string;
  preparedPost: PreparedPost;
  scheduledAt?: string;
};

export type CreatePublishJobResponse = {
  job: PublishJob;
  schedule?: PublishSchedule;
  preparedPost: PreparedPost;
};

export type ConfirmPublishPayload = {
  externalUrl: string;
  message?: string;
};

export type RunPublishJobPayload = {
  assetPaths?: string[];
  preparedPost?: PreparedPost;
};

export type RunPublishJobResponse = {
  job: PublishJob;
  preparedPost: PreparedPost;
  publishResult: PublishResult;
};

export type PublishJobRunResponse = {
  run: PublishJobRun;
  job: PublishJob;
  preparedPost: PreparedPost;
  publishResult?: PublishResult;
  events?: PublishJobRunEvent[];
};

export type PublishJobRunStreamEvent = {
  eventId: string;
  type: 'node' | 'done' | 'failed' | string;
  run?: PublishJobRun;
  job?: PublishJob;
  event?: PublishJobRunEvent;
  publishResult?: PublishResult;
  error?: string;
  createdAt: string;
};

export type CreateBrandAssetPayload = {
  type?: string;
  name: string;
  description?: string;
  content?: string;
  channels?: string[];
  tags?: string[];
  source?: string;
  status?: BrandAssetStatus;
  metadata?: Record<string, string>;
};

export type CreateBrandGuardrailPayload = {
  assetId?: string;
  name: string;
  category?: string;
  channel?: string;
  sourceType?: string;
  sourceId?: string;
  severity?: string;
  rules: string[];
  action?: string;
  enabled?: boolean;
};

export type CreateApprovalWorkflowPayload = {
  resourceType?: string;
  resourceId?: string;
  name: string;
  status?: 'draft' | 'active';
  stages: ApprovalStage[];
};

export type CreateApprovalWorkflowResponse = {
  workflow: ApprovalWorkflow;
  tasks: ApprovalTask[];
};

export type ProcessApprovalTaskPayload = {
  decision: 'approve' | 'reject' | 'skip' | 'cancel' | string;
  comment?: string;
};

export type SubmitComplianceCheckPayload = {
  resourceType?: string;
  resourceId?: string;
  channel?: string;
  title?: string;
  content?: string;
};

export type CreateAgencyClientRelationPayload = {
  clientWorkspaceId: string;
  clientName?: string;
  status?: string;
  scopes?: string[];
  notes?: string;
};

export type GenerateReportPackagePayload = {
  name?: string;
  reportType?: string;
  audience?: string;
  periodStart?: string;
  periodEnd?: string;
  sections?: string[];
};

export type CreateMediaPlatformPayload = {
  name: string;
  type: string;
  enabled: boolean;
  supportsArticle: boolean;
  supportsImage: boolean;
  supportsScheduling: boolean;
  credentialFields: string[];
};
