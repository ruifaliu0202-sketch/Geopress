package ai

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"geopress/backend/internal/model"
)

const (
	ProviderMock             = "mock"
	ProviderOpenAI           = "openai"
	ProviderGemini           = "gemini"
	PromptVersion            = "content-generation-v1"
	PerformancePromptVersion = "content-generation-v1-performance-v1"
	VariantPromptVersion     = "content-variant-generation-v1"

	CampaignPlanDraftPromptVersion              = "campaign-plan-draft-v1"
	CampaignGoalBriefPromptVersion              = "campaign-goal-brief-v1"
	CampaignGoalBriefValidationPromptVersion    = "campaign-goal-brief-validation-v1"
	CampaignKnowledgeRetrievalPlanPromptVersion = "campaign-knowledge-retrieval-plan-v1"
	CampaignKnowledgeContextPromptVersion       = "campaign-knowledge-context-v1"
	CampaignContentPlanPromptVersion            = "campaign-content-plan-v1"

	FormatTypeGenerationKeywords = "generation_keywords"

	GenerationStageInputAnalysis = "input_analysis"
	GenerationStageRetrieval     = "knowledge_retrieval"
	GenerationStagePerformance   = "performance_feedback"
	GenerationStagePlan          = "content_plan"
	GenerationStageDraft         = "draft_generation"
	GenerationStageQualityCheck  = "quality_check"
	GenerationStageRewrite       = "rewrite"
	GenerationStagePersist       = "persist_draft"
)

type Config struct {
	Provider            string
	OpenAIAPIKey        string
	OpenAIBaseURL       string
	OpenAIModel         string
	EmbeddingProvider   string
	EmbeddingModel      string
	EmbeddingDimensions int
	GeminiAPIKey        string
	RequestTimeout      int
	GenerationPipeline  GenerationPipelineSettings
}

type RuntimeConfig struct {
	mu     sync.RWMutex
	config Config
}

type PublicConfig struct {
	Provider                  string                     `json:"provider"`
	OpenAIBaseURL             string                     `json:"openAIBaseUrl"`
	OpenAIModel               string                     `json:"openAIModel"`
	RequestTimeout            int                        `json:"requestTimeoutSeconds"`
	APIKeyConfigured          bool                       `json:"apiKeyConfigured"`
	APIKeyPreview             string                     `json:"apiKeyPreview"`
	EmbeddingProvider         string                     `json:"embeddingProvider"`
	EmbeddingModel            string                     `json:"embeddingModel"`
	EmbeddingDimensions       int                        `json:"embeddingDimensions"`
	EmbeddingAPIKeyConfigured bool                       `json:"embeddingApiKeyConfigured"`
	EmbeddingAPIKeyPreview    string                     `json:"embeddingApiKeyPreview"`
	GenerationPipeline        GenerationPipelineSettings `json:"generationPipeline"`
}

type Provider interface {
	Name() string
	Model() string
	Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error)
	AnalyzeGenerationInput(ctx context.Context, req GenerateRequest) (GenerationStageResponse, error)
	PlanGeneration(ctx context.Context, req GenerateRequest, analysis GenerationStageResponse) (GenerationStageResponse, error)
	CheckGeneratedDraft(ctx context.Context, req GenerateRequest, draft GeneratedDraft) (GenerationStageResponse, error)
	RewriteGeneratedDraft(ctx context.Context, req GenerateRequest, draft GeneratedDraft, check GenerationStageResponse) (GenerateResponse, error)
	FormatKnowledgeContent(ctx context.Context, req FormatKnowledgeContentRequest) (FormatKnowledgeContentResponse, error)
}

type OCRProvider interface {
	Name() string
	Model() string
	ExtractDocumentText(ctx context.Context, req OCRRequest) (OCRResponse, error)
}

type EmbeddingProvider interface {
	Name() string
	Model() string
	EmbedText(ctx context.Context, req EmbeddingRequest) (EmbeddingResponse, error)
}

type CampaignPlanDraftProvider interface {
	Name() string
	Model() string
	DraftCampaignPlan(ctx context.Context, req CampaignPlanDraftRequest) (CampaignPlanDraftResult, error)
}

type CampaignGoalBriefProvider interface {
	Name() string
	Model() string
	GenerateCampaignGoalBrief(ctx context.Context, req CampaignGoalBriefRequest) (CampaignGoalBriefResult, error)
	ValidateCampaignGoalBrief(ctx context.Context, req CampaignGoalBriefValidationRequest) (CampaignGoalBriefValidationResult, error)
}

type CampaignKnowledgeContextProvider interface {
	Name() string
	Model() string
	PlanCampaignKnowledgeRetrieval(ctx context.Context, req CampaignKnowledgeRetrievalPlanRequest) (CampaignKnowledgeRetrievalPlanResult, error)
	ExplainCampaignKnowledgeContext(ctx context.Context, req CampaignKnowledgeContextRequest) (CampaignKnowledgeContextResult, error)
}

type CampaignContentPlanProvider interface {
	Name() string
	Model() string
	GenerateCampaignContentPlan(ctx context.Context, req CampaignContentPlanRequest) (CampaignContentPlanResult, error)
}

type GenerationPipelineSettings struct {
	Free GenerationPipelinePlan `json:"free"`
	VIP  GenerationPipelinePlan `json:"vip"`
}

type GenerationPipelinePlan struct {
	InputAnalysis bool `json:"inputAnalysis"`
	ContentPlan   bool `json:"contentPlan"`
	QualityCheck  bool `json:"qualityCheck"`
	RewriteRounds int  `json:"rewriteRounds"`
}

// GenerationExecutionPlan 是生成任务接收时冻结的订阅执行计划，避免排队期间订阅或系统配置变化造成展示与实际执行不一致。
type GenerationExecutionPlan struct {
	SubscriptionTier model.SubscriptionTier `json:"subscriptionTier"`
	Pipeline         GenerationPipelinePlan `json:"pipeline"`
}

type GenerateRequest struct {
	WorkspaceID      string
	UserID           string
	KnowledgeBaseIDs []string
	ContentType      string
	Keywords         []string
	KeywordPrompt    string
	Workspace        WorkspaceContext
	Skill            WritingSkill
	SkillPackage     SkillPackageContext
	PublishFormat    PublishFormat
	KnowledgeChunks  []KnowledgeChunk
	Campaign         *CampaignGenerationContext
	MasterContent    *MasterContentContext
	VariantTarget    *VariantTargetContext
	Performance      PerformanceInsightContext
}

const PerformanceInsightContextVersion = "creation-performance-context-v1"

const (
	PerformanceInsightDecisionPending        = "pending"
	PerformanceInsightDecisionDisabled       = "disabled"
	PerformanceInsightDecisionNoEligibleData = "no_eligible_data"
	PerformanceInsightDecisionSelected       = "selected"
)

type PerformanceInsightContext struct {
	Requested             bool                       `json:"requested"`
	Decision              string                     `json:"decision"`
	Reason                string                     `json:"reason"`
	ContextVersion        string                     `json:"contextVersion"`
	GeneratedAt           time.Time                  `json:"generatedAt"`
	Target                PerformanceInsightTarget   `json:"target"`
	SelectedAggregateKeys []string                   `json:"selectedAggregateKeys"`
	Signals               []PerformanceInsightSignal `json:"signals"`
	Guidance              []string                   `json:"guidance"`
	SerializedBytes       int                        `json:"serializedBytes"`
}

type PerformanceInsightTarget struct {
	PlatformID            string   `json:"platformId"`
	PublishFormatID       string   `json:"publishFormatId"`
	MediaAccountID        string   `json:"mediaAccountId"`
	SkillPackageVersionID string   `json:"skillPackageVersionId"`
	KnowledgeEvidenceIDs  []string `json:"knowledgeEvidenceIds"`
}

type PerformanceInsightSignal struct {
	Dimension          string                     `json:"dimension"`
	Key                string                     `json:"key"`
	Label              string                     `json:"label"`
	SampleCount        int                        `json:"sampleCount"`
	MeasuredCount      int                        `json:"measuredCount"`
	MissingCount       int                        `json:"missingCount"`
	StaleCount         int                        `json:"staleCount"`
	FreshMeasuredCount int                        `json:"freshMeasuredCount"`
	FreshnessStatus    string                     `json:"freshnessStatus"`
	Confidence         string                     `json:"confidence"`
	ComparisonEligible bool                       `json:"comparisonEligible"`
	LatestCapturedAt   *time.Time                 `json:"latestCapturedAt,omitempty"`
	Metrics            PerformanceInsightMetrics  `json:"metrics"`
	Evidence           PerformanceInsightEvidence `json:"evidence"`
}

type PerformanceInsightMetrics struct {
	AverageViewCount       float64 `json:"averageViewCount"`
	AverageImpressionCount float64 `json:"averageImpressionCount"`
	AverageEngagementCount float64 `json:"averageEngagementCount"`
	EngagementPerView      float64 `json:"engagementPerView"`
	AverageEngagementRate  float64 `json:"averageEngagementRate"`
}

type PerformanceInsightEvidence struct {
	PublishJobIDs                 []string `json:"publishJobIds"`
	MetricIDs                     []string `json:"metricIds"`
	ContentVariantIDs             []string `json:"contentVariantIds"`
	SourceGenerationRequestIDs    []string `json:"sourceGenerationRequestIds"`
	RetrievedKnowledgeEvidenceIDs []string `json:"retrievedKnowledgeEvidenceIds"`
}

// MasterContentContext 是渠道变体生成时唯一可扩写的事实源；目标渠道只改变表达，不扩大事实边界。
type MasterContentContext struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Summary  string   `json:"summary"`
	Body     string   `json:"body"`
	Keywords []string `json:"keywords"`
	Source   string   `json:"source"`
}

type VariantTargetContext struct {
	PlatformID       string `json:"platformId"`
	PlatformType     string `json:"platformType"`
	PlatformName     string `json:"platformName"`
	MediaAccountID   string `json:"mediaAccountId,omitempty"`
	MediaAccountName string `json:"mediaAccountName,omitempty"`
}

type CampaignGenerationContext struct {
	CampaignID           string
	CampaignName         string
	CampaignGoal         string
	Products             []string
	TargetAudiences      []string
	Channels             []string
	SuccessMetrics       []string
	CalendarItemID       string
	CalendarItemTitle    string
	CalendarItemBrief    string
	CalendarItemChannel  string
	MediaAccountID       string
	PublishWindowStartAt *time.Time
	PublishWindowEndAt   *time.Time
	TopicID              string
	TopicTitle           string
	TopicBrief           string
	TopicKeywords        []string
}

type CampaignPlanDraftRequest struct {
	WorkspaceID     string
	UserID          string
	Workspace       WorkspaceContext
	CampaignID      string
	CampaignName    string
	CampaignGoal    string
	CampaignStatus  model.CampaignStatus
	Theme           string
	Constraints     []string
	TargetAudiences []string
	Products        []string
	Channels        []string
	ContentTypes    []string
	SuccessMetrics  []string
	AccountScope    model.CampaignAccountScope
	PlanningWindow  model.CampaignPublishWindowIntent
	Attribution     model.CampaignAttributionMetadata
	Metadata        map[string]any
}

type CampaignGoalBriefRequest struct {
	WorkspaceID string
	UserID      string
	Workspace   WorkspaceContext
	GoalInput   string
}

type CampaignGoalBriefValidationRequest struct {
	WorkspaceID       string
	UserID            string
	Workspace         WorkspaceContext
	OriginalGoalInput string
	Brief             CampaignGoalBrief
}

type CampaignGoalBrief struct {
	Objective       string   `json:"objective"`
	TargetAudiences []string `json:"targetAudiences"`
	Products        []string `json:"products"`
	Period          string   `json:"period"`
	SuccessMetrics  []string `json:"successMetrics"`
}

type CampaignKnowledgeRetrievalPlanRequest struct {
	WorkspaceID string
	UserID      string
	Workspace   WorkspaceContext
	Brief       CampaignGoalBrief
}

type CampaignKnowledgeRetrievalPlan struct {
	Intent          string   `json:"intent"`
	SemanticQueries []string `json:"semanticQueries"`
	KeywordQueries  []string `json:"keywordQueries"`
}

type CampaignKnowledgeRetrievalPlanResult struct {
	Plan          CampaignKnowledgeRetrievalPlan `json:"plan"`
	Warnings      []string                       `json:"warnings"`
	Prompt        PromptTranscript               `json:"prompt"`
	RawOutput     json.RawMessage                `json:"rawOutput"`
	Provider      string                         `json:"provider"`
	Model         string                         `json:"model"`
	TokenUsage    TokenUsage                     `json:"tokenUsage"`
	PromptVersion string                         `json:"promptVersion"`
}

type CampaignKnowledgeContextRequest struct {
	WorkspaceID string
	UserID      string
	Workspace   WorkspaceContext
	Brief       CampaignGoalBrief
	Plan        CampaignKnowledgeRetrievalPlan
	Candidates  []CampaignKnowledgeCandidate
}

type CampaignContentPlanRequest struct {
	Workspace        WorkspaceContext
	WorkspaceID      string
	UserID           string
	Brief            CampaignGoalBrief
	KnowledgeContext CampaignContentPlanKnowledgeContext
	AccountResource  CampaignContentPlanAccountResource
}

type CampaignContentPlanKnowledgeContext struct {
	Summary                     string                            `json:"summary"`
	RecommendedKnowledgeBaseIDs []string                          `json:"recommendedKnowledgeBaseIds"`
	Candidates                  []CampaignKnowledgeCandidate      `json:"candidates"`
	Recommendations             []CampaignKnowledgeRecommendation `json:"recommendations"`
	Warnings                    []string                          `json:"warnings"`
}

type CampaignContentPlanAccountResource struct {
	AvailableAccounts     []CampaignContentPlanAccountCandidate `json:"availableAccounts"`
	RecommendedAccountIDs []string                              `json:"recommendedAccountIds"`
	Summary               string                                `json:"summary"`
	Warnings              []string                              `json:"warnings"`
}

type CampaignContentPlanAccountCandidate struct {
	AccountID      string   `json:"accountId"`
	AccountName    string   `json:"accountName"`
	PlatformID     string   `json:"platformId"`
	PlatformName   string   `json:"platformName"`
	PlatformType   string   `json:"platformType"`
	Positioning    string   `json:"positioning"`
	TargetAudience string   `json:"targetAudience"`
	Categories     []string `json:"categories"`
	Score          float64  `json:"score"`
	Recommended    bool     `json:"recommended"`
}

type CampaignKnowledgeCandidate struct {
	KnowledgeBaseID          string                         `json:"knowledgeBaseId"`
	KnowledgeBaseName        string                         `json:"knowledgeBaseName"`
	KnowledgeBaseDescription string                         `json:"knowledgeBaseDescription"`
	Status                   string                         `json:"status"`
	Score                    int                            `json:"score"`
	MatchedChunkIDs          []string                       `json:"matchedChunkIds"`
	RetrievalMode            string                         `json:"retrievalMode"`
	VectorScore              float64                        `json:"vectorScore"`
	KeywordScore             int                            `json:"keywordScore"`
	IndexCoverage            CampaignKnowledgeIndexCoverage `json:"indexCoverage"`
	Warnings                 []string                       `json:"warnings"`
	Evidence                 []CampaignKnowledgeEvidence    `json:"evidence"`
}

type CampaignKnowledgeEvidence struct {
	ChunkID       string  `json:"chunkId"`
	Title         string  `json:"title"`
	Snippet       string  `json:"snippet"`
	RetrievalMode string  `json:"retrievalMode,omitempty"`
	Score         float64 `json:"score,omitempty"`
}

type CampaignKnowledgeIndexCoverage struct {
	ReadyVectorChunks  int `json:"readyVectorChunks"`
	KeywordOnlyChunks  int `json:"keywordOnlyChunks"`
	FailedVectorChunks int `json:"failedVectorChunks"`
	TotalChunks        int `json:"totalChunks"`
}

type CampaignKnowledgeRecommendation struct {
	KnowledgeBaseID string `json:"knowledgeBaseId"`
	Reason          string `json:"reason"`
}

type CampaignContentPlan struct {
	Objective       string                    `json:"objective"`
	PlanningPeriod  string                    `json:"planningPeriod"`
	StrategySummary string                    `json:"strategySummary"`
	Items           []CampaignContentPlanItem `json:"items"`
	Risks           []string                  `json:"risks"`
	Assumptions     []string                  `json:"assumptions"`
}

type CampaignContentPlanItem struct {
	ClientID               string   `json:"clientId"`
	Title                  string   `json:"title"`
	Angle                  string   `json:"angle"`
	TargetAudience         string   `json:"targetAudience"`
	AccountIDs             []string `json:"accountIds"`
	PlatformFit            string   `json:"platformFit"`
	ContentFormat          string   `json:"contentFormat"`
	KnowledgeReferences    []string `json:"knowledgeReferences"`
	SuggestedPublishWindow string   `json:"suggestedPublishWindow"`
	SuccessMetric          string   `json:"successMetric"`
	Status                 string   `json:"status"`
}

type CampaignContentPlanResult struct {
	Plan          CampaignContentPlan `json:"plan"`
	Warnings      []string            `json:"warnings"`
	Prompt        PromptTranscript    `json:"prompt"`
	RawOutput     json.RawMessage     `json:"rawOutput"`
	Provider      string              `json:"provider"`
	Model         string              `json:"model"`
	TokenUsage    TokenUsage          `json:"tokenUsage"`
	PromptVersion string              `json:"promptVersion"`
}

type CampaignKnowledgeContextResult struct {
	RecommendedKnowledgeBaseIDs []string                          `json:"recommendedKnowledgeBaseIds"`
	Recommendations             []CampaignKnowledgeRecommendation `json:"recommendations"`
	Summary                     string                            `json:"summary"`
	Warnings                    []string                          `json:"warnings"`
	Prompt                      PromptTranscript                  `json:"prompt"`
	RawOutput                   json.RawMessage                   `json:"rawOutput"`
	Provider                    string                            `json:"provider"`
	Model                       string                            `json:"model"`
	TokenUsage                  TokenUsage                        `json:"tokenUsage"`
	PromptVersion               string                            `json:"promptVersion"`
}

type CampaignGoalBriefResult struct {
	Brief         CampaignGoalBrief `json:"brief"`
	Warnings      []string          `json:"warnings"`
	Prompt        PromptTranscript  `json:"prompt"`
	RawOutput     json.RawMessage   `json:"rawOutput"`
	Provider      string            `json:"provider"`
	Model         string            `json:"model"`
	TokenUsage    TokenUsage        `json:"tokenUsage"`
	PromptVersion string            `json:"promptVersion"`
}

type CampaignGoalBriefValidationResult struct {
	Valid         bool              `json:"valid"`
	Brief         CampaignGoalBrief `json:"brief"`
	Issues        []string          `json:"issues"`
	Warnings      []string          `json:"warnings"`
	Prompt        PromptTranscript  `json:"prompt"`
	RawOutput     json.RawMessage   `json:"rawOutput"`
	Provider      string            `json:"provider"`
	Model         string            `json:"model"`
	TokenUsage    TokenUsage        `json:"tokenUsage"`
	PromptVersion string            `json:"promptVersion"`
}

type CampaignPlanDraftResult struct {
	DraftTopics        []CampaignPlanDraftTopic        `json:"draftTopics"`
	DraftCalendarItems []CampaignPlanDraftCalendarItem `json:"draftCalendarItems"`
	Warnings           []string                        `json:"warnings"`
	Prompt             PromptTranscript                `json:"prompt"`
	RawOutput          json.RawMessage                 `json:"rawOutput"`
	Provider           string                          `json:"provider"`
	Model              string                          `json:"model"`
	TokenUsage         TokenUsage                      `json:"tokenUsage"`
	PromptVersion      string                          `json:"promptVersion"`
}

type CampaignPlanDraftTopic struct {
	ClientID       string                    `json:"clientId"`
	Title          string                    `json:"title"`
	Brief          string                    `json:"brief"`
	ContentType    string                    `json:"contentType"`
	TargetAudience string                    `json:"targetAudience"`
	FunnelStage    string                    `json:"funnelStage"`
	Keywords       []string                  `json:"keywords"`
	Status         model.CampaignTopicStatus `json:"status"`
	Metadata       map[string]any            `json:"metadata,omitempty"`
}

type CampaignPlanDraftCalendarItem struct {
	ClientID             string                           `json:"clientId"`
	TopicClientID        string                           `json:"topicClientId"`
	Title                string                           `json:"title"`
	Brief                string                           `json:"brief"`
	ContentType          string                           `json:"contentType"`
	Channel              string                           `json:"channel"`
	MediaAccountID       string                           `json:"mediaAccountId"`
	PublishWindowStartAt *time.Time                       `json:"publishWindowStartAt,omitempty"`
	PublishWindowEndAt   *time.Time                       `json:"publishWindowEndAt,omitempty"`
	Status               model.CampaignCalendarItemStatus `json:"status"`
	ApprovalRequired     bool                             `json:"approvalRequired"`
	ApprovalStatus       string                           `json:"approvalStatus"`
	Metadata             map[string]any                   `json:"metadata,omitempty"`
}

type SkillPackageContext struct {
	PackageID        string   `json:"packageId"`
	VersionID        string   `json:"versionId"`
	Version          string   `json:"version"`
	Name             string   `json:"name"`
	Category         string   `json:"category"`
	TargetPlatform   string   `json:"targetPlatform"`
	TargetIndustry   string   `json:"targetIndustry"`
	SupportedFormats []string `json:"supportedContentFormats"`
	PromptContract   string   `json:"promptContract"`
	QualityRules     string   `json:"qualityRules"`
	QARules          string   `json:"qaRules"`
	PublishPrepRules string   `json:"publishPrepRules"`
}

type WorkspaceContext struct {
	Name     string              `json:"name"`
	Type     model.WorkspaceType `json:"type"`
	Industry string              `json:"industry"`
	Language string              `json:"language"`
	Tone     string              `json:"tone"`
}

type KnowledgeChunk struct {
	ID               string   `json:"id"`
	KnowledgeBaseIDs []string `json:"knowledgeBaseIds"`
	Type             string   `json:"type"`
	Title            string   `json:"title"`
	Content          string   `json:"content"`
}

type GenerateResponse struct {
	Draft           GeneratedDraft   `json:"draft"`
	Prompt          PromptTranscript `json:"prompt"`
	RawOutput       json.RawMessage  `json:"rawOutput"`
	Provider        string           `json:"provider"`
	Model           string           `json:"model"`
	TokenUsage      TokenUsage       `json:"tokenUsage"`
	RetrievedIDs    []string         `json:"retrievedKnowledgeIds"`
	PromptVersion   string           `json:"promptVersion"`
	SkillID         string           `json:"skillId"`
	SkillVersion    string           `json:"skillVersion"`
	GenerationError string           `json:"generationError,omitempty"`
}

type GenerationStageResponse struct {
	Summary    string           `json:"summary"`
	Details    []string         `json:"details"`
	Warnings   []string         `json:"warnings"`
	Prompt     PromptTranscript `json:"prompt"`
	RawOutput  json.RawMessage  `json:"rawOutput"`
	Provider   string           `json:"provider"`
	Model      string           `json:"model"`
	TokenUsage TokenUsage       `json:"tokenUsage"`
}

type GenerationTrace struct {
	SubscriptionTier string                    `json:"subscriptionTier"`
	Pipeline         GenerationPipelinePlan    `json:"pipeline"`
	Steps            []GenerationTraceStep     `json:"steps"`
	Warnings         []string                  `json:"warnings"`
	RetrievedIDs     []string                  `json:"retrievedKnowledgeIds"`
	Performance      PerformanceInsightContext `json:"performanceInsights"`
}

type GenerationTraceStep struct {
	ID                  string                     `json:"id"`
	Label               string                     `json:"label"`
	Status              string                     `json:"status"`
	Summary             string                     `json:"summary"`
	Details             []string                   `json:"details"`
	Warnings            []string                   `json:"warnings"`
	PerformanceInsights *PerformanceInsightContext `json:"performanceInsights,omitempty"`
}

func (trace *GenerationTrace) AddStage(id, label string, stage GenerationStageResponse) {
	trace.AddStep(id, label, "succeeded", stage.Summary, stage.Details, stage.Warnings)
}

func (trace *GenerationTrace) AddStep(id, label, status, summary string, details []string, warnings []string) {
	trace.Steps = append(trace.Steps, GenerationTraceStep{
		ID:       id,
		Label:    label,
		Status:   status,
		Summary:  summary,
		Details:  cleanTraceStrings(details),
		Warnings: cleanTraceStrings(warnings),
	})
}

type FormatKnowledgeContentRequest struct {
	WorkspaceID string
	UserID      string
	Type        string
	Title       string
	Content     string
}

type FormatKnowledgeContentResponse struct {
	Content    string           `json:"content"`
	Prompt     PromptTranscript `json:"prompt"`
	RawOutput  json.RawMessage  `json:"rawOutput"`
	Provider   string           `json:"provider"`
	Model      string           `json:"model"`
	TokenUsage TokenUsage       `json:"tokenUsage"`
}

type OCRRequest struct {
	WorkspaceID string
	UserID      string
	Filename    string
	MimeType    string
	Data        []byte
	FileKind    string
}

type OCRResponse struct {
	Text       string          `json:"text"`
	RawOutput  json.RawMessage `json:"rawOutput"`
	Provider   string          `json:"provider"`
	Model      string          `json:"model"`
	TokenUsage TokenUsage      `json:"tokenUsage"`
}

type EmbeddingRequest struct {
	WorkspaceID string
	UserID      string
	Input       string
}

type EmbeddingResponse struct {
	Embedding  []float32       `json:"-"`
	RawOutput  json.RawMessage `json:"rawOutput"`
	Provider   string          `json:"provider"`
	Model      string          `json:"model"`
	Dimensions int             `json:"dimensions"`
	TokenUsage TokenUsage      `json:"tokenUsage"`
}

type PromptTranscript struct {
	System string `json:"system"`
	User   string `json:"user"`
	Schema any    `json:"schema,omitempty"`
}

type TokenUsage struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
	TotalTokens  int `json:"totalTokens"`
}

type GeneratedDraft struct {
	Title            string             `json:"title"`
	Summary          string             `json:"summary"`
	Body             string             `json:"body"`
	Keywords         []string           `json:"keywords"`
	Sections         []GeneratedSection `json:"sections"`
	UsedKnowledgeIDs []string           `json:"usedKnowledgeIds"`
	Warnings         []string           `json:"warnings"`
}

type GeneratedSection struct {
	Heading string `json:"heading"`
	Body    string `json:"body"`
}

type PublishFormat struct {
	ID                   string   `json:"id"`
	PlatformType         string   `json:"platformType"`
	PlatformName         string   `json:"platformName"`
	Mode                 string   `json:"mode"`
	Name                 string   `json:"name"`
	Description          string   `json:"description"`
	TitleMaxRunes        int      `json:"titleMaxRunes"`
	BodyMaxRunes         int      `json:"bodyMaxRunes"`
	RequiredFields       []string `json:"requiredFields"`
	Structure            []string `json:"structure"`
	StyleGuidelines      []string `json:"styleGuidelines"`
	ValidationRules      []string `json:"validationRules"`
	MediaRequirements    []string `json:"mediaRequirements"`
	PublishingCapability string   `json:"publishingCapability"`
	AutomationChannel    string   `json:"automationChannel"`
}

func (draft GeneratedDraft) Validate() error {
	if strings.TrimSpace(draft.Title) == "" {
		return errors.New("generated title is empty")
	}
	if strings.TrimSpace(draft.Summary) == "" {
		return errors.New("generated summary is empty")
	}
	if strings.TrimSpace(draft.Body) == "" {
		return errors.New("generated body is empty")
	}
	if len(draft.Keywords) == 0 {
		return errors.New("generated keywords are empty")
	}
	return nil
}

func NewProvider(cfg Config) Provider {
	if strings.EqualFold(strings.TrimSpace(cfg.Provider), ProviderOpenAI) {
		return NewOpenAIProvider(cfg)
	}
	return NewMockProvider()
}

func NewOCRProvider(cfg Config) OCRProvider {
	if strings.EqualFold(strings.TrimSpace(cfg.Provider), ProviderOpenAI) {
		return NewOpenAIProvider(cfg)
	}
	return nil
}

func NewEmbeddingProvider(cfg Config) EmbeddingProvider {
	cfg = normalizeConfig(cfg)
	switch cfg.EmbeddingProvider {
	case ProviderOpenAI:
		return NewOpenAIEmbeddingProvider(cfg)
	case ProviderGemini:
		return NewGeminiEmbeddingProvider(cfg)
	}
	return nil
}

func NewCampaignPlanDraftProvider(cfg Config) CampaignPlanDraftProvider {
	if strings.EqualFold(strings.TrimSpace(cfg.Provider), ProviderOpenAI) {
		return NewOpenAIProvider(cfg)
	}
	return NewMockProvider()
}

func NewCampaignGoalBriefProvider(cfg Config) CampaignGoalBriefProvider {
	if strings.EqualFold(strings.TrimSpace(cfg.Provider), ProviderOpenAI) {
		return NewOpenAIProvider(cfg)
	}
	return NewMockProvider()
}

func NewCampaignKnowledgeContextProvider(cfg Config) CampaignKnowledgeContextProvider {
	if strings.EqualFold(strings.TrimSpace(cfg.Provider), ProviderOpenAI) {
		return NewOpenAIProvider(cfg)
	}
	return NewMockProvider()
}

func NewCampaignContentPlanProvider(cfg Config) CampaignContentPlanProvider {
	if strings.EqualFold(strings.TrimSpace(cfg.Provider), ProviderOpenAI) {
		return NewOpenAIProvider(cfg)
	}
	return NewMockProvider()
}

func NewRuntimeConfig(cfg Config) *RuntimeConfig {
	return &RuntimeConfig{config: normalizeConfig(cfg)}
}

func (c *RuntimeConfig) Snapshot() Config {
	if c == nil {
		return normalizeConfig(Config{})
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.config
}

func (c *RuntimeConfig) Public() PublicConfig {
	cfg := c.Snapshot()
	embeddingAPIKey := ""
	switch cfg.EmbeddingProvider {
	case ProviderOpenAI:
		embeddingAPIKey = cfg.OpenAIAPIKey
	case ProviderGemini:
		embeddingAPIKey = cfg.GeminiAPIKey
	}
	return PublicConfig{
		Provider:                  cfg.Provider,
		OpenAIBaseURL:             cfg.OpenAIBaseURL,
		OpenAIModel:               cfg.OpenAIModel,
		RequestTimeout:            cfg.RequestTimeout,
		APIKeyConfigured:          cfg.OpenAIAPIKey != "",
		APIKeyPreview:             maskSecret(cfg.OpenAIAPIKey),
		EmbeddingProvider:         cfg.EmbeddingProvider,
		EmbeddingModel:            cfg.EmbeddingModel,
		EmbeddingDimensions:       cfg.EmbeddingDimensions,
		EmbeddingAPIKeyConfigured: embeddingAPIKey != "",
		EmbeddingAPIKeyPreview:    maskSecret(embeddingAPIKey),
		GenerationPipeline:        cfg.GenerationPipeline,
	}
}

func (c *RuntimeConfig) Update(next Config, clearAPIKey bool, clearEmbeddingAPIKey bool) Config {
	if c == nil {
		return normalizeConfig(next)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	current := c.config
	if strings.TrimSpace(next.OpenAIAPIKey) == "" && !clearAPIKey {
		next.OpenAIAPIKey = current.OpenAIAPIKey
	}
	if clearAPIKey {
		next.OpenAIAPIKey = ""
	}
	if strings.TrimSpace(next.GeminiAPIKey) == "" && !clearEmbeddingAPIKey {
		next.GeminiAPIKey = current.GeminiAPIKey
	}
	if clearEmbeddingAPIKey {
		next.GeminiAPIKey = ""
	}
	c.config = normalizeConfig(next)
	return c.config
}

func (c *RuntimeConfig) Provider() Provider {
	return NewProvider(c.Snapshot())
}

func (c *RuntimeConfig) EmbeddingProvider() EmbeddingProvider {
	return NewEmbeddingProvider(c.Snapshot())
}

func (c *RuntimeConfig) CampaignPlanDraftProvider() CampaignPlanDraftProvider {
	return NewCampaignPlanDraftProvider(c.Snapshot())
}

func (c *RuntimeConfig) CampaignGoalBriefProvider() CampaignGoalBriefProvider {
	return NewCampaignGoalBriefProvider(c.Snapshot())
}

func (c *RuntimeConfig) CampaignKnowledgeContextProvider() CampaignKnowledgeContextProvider {
	return NewCampaignKnowledgeContextProvider(c.Snapshot())
}

func (c *RuntimeConfig) CampaignContentPlanProvider() CampaignContentPlanProvider {
	return NewCampaignContentPlanProvider(c.Snapshot())
}

func (c *RuntimeConfig) GenerationPipelineForUser(user model.User) GenerationPipelinePlan {
	return c.GenerationPlanForUser(user, time.Now()).Pipeline
}

func (c *RuntimeConfig) GenerationPlanForUser(user model.User, now time.Time) GenerationExecutionPlan {
	cfg := c.Snapshot()
	if user.HasActiveVIP(now) {
		return GenerationExecutionPlan{
			SubscriptionTier: model.SubscriptionTierVIP,
			Pipeline:         cfg.GenerationPipeline.VIP,
		}
	}
	return GenerationExecutionPlan{
		SubscriptionTier: model.SubscriptionTierFree,
		Pipeline:         cfg.GenerationPipeline.Free,
	}
}

func normalizeConfig(cfg Config) Config {
	cfg.Provider = strings.TrimSpace(strings.ToLower(cfg.Provider))
	if cfg.Provider == "" {
		cfg.Provider = ProviderMock
	}
	if cfg.Provider != ProviderOpenAI {
		cfg.Provider = ProviderMock
	}
	cfg.OpenAIAPIKey = strings.TrimSpace(cfg.OpenAIAPIKey)
	cfg.OpenAIBaseURL = strings.TrimRight(emptyAs(cfg.OpenAIBaseURL, "https://api.openai.com/v1"), "/")
	cfg.OpenAIModel = emptyAs(cfg.OpenAIModel, "gpt-5.5")
	cfg.EmbeddingProvider = strings.TrimSpace(strings.ToLower(cfg.EmbeddingProvider))
	if cfg.EmbeddingProvider == "" {
		cfg.EmbeddingProvider = ProviderMock
	}
	if cfg.EmbeddingProvider != ProviderOpenAI && cfg.EmbeddingProvider != ProviderGemini {
		cfg.EmbeddingProvider = ProviderMock
	}
	cfg.EmbeddingModel = strings.TrimSpace(cfg.EmbeddingModel)
	if cfg.EmbeddingProvider == ProviderMock {
		cfg.EmbeddingModel = ""
		cfg.EmbeddingDimensions = 0
	} else if cfg.EmbeddingProvider == ProviderGemini {
		cfg.EmbeddingModel = emptyAs(cfg.EmbeddingModel, "gemini-embedding-2")
	} else if cfg.EmbeddingProvider == ProviderOpenAI {
		cfg.EmbeddingModel = emptyAs(cfg.EmbeddingModel, "text-embedding-3-small")
	}
	cfg.EmbeddingDimensions = clampInt(cfg.EmbeddingDimensions, 0, 3072)
	if cfg.EmbeddingDimensions == 0 && cfg.EmbeddingProvider != ProviderMock {
		cfg.EmbeddingDimensions = 1536
	}
	cfg.GeminiAPIKey = strings.TrimSpace(cfg.GeminiAPIKey)
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = 45
	}
	cfg.GenerationPipeline = normalizeGenerationPipeline(cfg.GenerationPipeline)
	return cfg
}

func normalizeGenerationPipeline(value GenerationPipelineSettings) GenerationPipelineSettings {
	if !value.Free.InputAnalysis && !value.Free.ContentPlan && !value.Free.QualityCheck && value.Free.RewriteRounds == 0 {
		value.Free = GenerationPipelinePlan{
			InputAnalysis: true,
			ContentPlan:   false,
			QualityCheck:  false,
			RewriteRounds: 0,
		}
	}
	if !value.VIP.InputAnalysis && !value.VIP.ContentPlan && !value.VIP.QualityCheck && value.VIP.RewriteRounds == 0 {
		value.VIP = GenerationPipelinePlan{
			InputAnalysis: true,
			ContentPlan:   true,
			QualityCheck:  true,
			RewriteRounds: 1,
		}
	}
	value.Free.RewriteRounds = clampInt(value.Free.RewriteRounds, 0, 2)
	value.VIP.RewriteRounds = clampInt(value.VIP.RewriteRounds, 0, 3)
	return value
}

func clampInt(value, min, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func maskSecret(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if len(value) <= 8 {
		return "****"
	}
	return value[:4] + "..." + value[len(value)-4:]
}

func cleanTraceStrings(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}
