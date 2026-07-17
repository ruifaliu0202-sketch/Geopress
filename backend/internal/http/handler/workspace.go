package handler

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/database"
	"geopress/backend/internal/domain"
	"geopress/backend/internal/engagement"
	"geopress/backend/internal/http/middleware"
	"geopress/backend/internal/integration/browseridentity"
	"geopress/backend/internal/integration/browserplatform"
	"geopress/backend/internal/integration/manual"
	publishing "geopress/backend/internal/integration/publisher"
	"geopress/backend/internal/integration/xiaohongshu"
	"geopress/backend/internal/leads"
	"geopress/backend/internal/matrixalerts"
	"geopress/backend/internal/matrixanalysis"
	"geopress/backend/internal/matrixcommercial"
	"geopress/backend/internal/matrixintelligence"
	"geopress/backend/internal/mediaaccountops"
	"geopress/backend/internal/model"
	"geopress/backend/internal/service"
	"geopress/backend/internal/systemconfig"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

type WorkspaceHandler struct {
	mu                           sync.RWMutex
	db                           *database.DB
	aiConfig                     *ai.RuntimeConfig
	generationProvider           func() ai.Provider
	users                        []model.User
	subscriptionPlans            []model.SubscriptionPlan
	workspaces                   []model.Workspace
	members                      []model.WorkspaceMember
	knowledgeBases               []model.KnowledgeBase
	knowledgeItems               []model.KnowledgeItem
	knowledgeAssets              []model.KnowledgeAsset
	knowledgeChunks              []model.KnowledgeChunk
	knowledgeProcessingTasks     []model.KnowledgeProcessingTask
	platformKnowledgeBases       []model.PlatformKnowledgeBase
	platformKnowledgeItems       []model.PlatformKnowledgeItem
	platforms                    []model.MediaPlatform
	accounts                     []model.MediaAccount
	contents                     []model.Content
	contentVariants              []model.ContentVariant
	contentMetrics               []model.ContentMetric
	mediaAccountMetricSnapshots  []model.MediaAccountMetricSnapshot
	mediaAccountSyncJobs         []model.MediaAccountSyncJob
	mediaAccountAssignments      []model.MediaAccountAssignment
	mediaAccountBulkOperations   []model.MediaAccountBulkOperation
	mediaAccountAuditLogs        []mediaaccountops.AuditLog
	matrixAlertStore             matrixalerts.Store
	matrixAnalysisStore          matrixanalysis.Store
	matrixCommercialStore        matrixcommercial.Store
	matrixIntelligenceService    *matrixintelligence.Service
	engagementService            *engagement.Service
	leadsService                 *leads.Service
	publishResults               []model.PublishResultRecord
	schedules                    []model.PublishSchedule
	jobs                         []model.PublishJob
	variantPublishBatches        []model.VariantPublishBatch
	publishJobRuns               []model.PublishJobRun
	publishJobRunEvents          []model.PublishJobRunEvent
	generations                  []model.GenerationRequest
	tokenUsageEvents             []model.AITokenUsageEvent
	campaigns                    []model.Campaign
	agentSessions                []model.AgentSession
	agentMessages                []model.AgentMessage
	campaignWorkflows            []model.CampaignWorkflow
	campaignWorkflowNodes        []model.CampaignWorkflowNode
	campaignWorkflowActions      []model.CampaignWorkflowAction
	campaignWorkflowArtifacts    []model.CampaignWorkflowArtifact
	campaignTopics               []model.CampaignTopic
	campaignCalendarItems        []model.CampaignCalendarItem
	campaignMetrics              []model.CampaignMetric
	campaignRollups              []model.CampaignRollup
	creators                     []model.Creator
	creatorMediaAccounts         []model.CreatorMediaAccount
	creatorShortlists            []model.CreatorShortlist
	creatorBriefs                []model.CreatorCampaignBrief
	creatorOrders                []model.CreatorOrder
	creatorDeliverables          []model.CreatorDeliverable
	creatorSettlements           []model.CreatorSettlement
	creatorComplianceEvidence    []model.CreatorComplianceEvidence
	skillPackages                []model.SkillPackage
	skillPackageVersions         []model.SkillPackageVersion
	skillPackageAssets           []model.SkillPackageAsset
	skillPackageExamples         []model.SkillPackageExample
	skillPackageReviews          []model.SkillPackageReview
	skillEntitlements            []model.WorkspaceSkillEntitlement
	skillUsageMetrics            []model.SkillPackageUsageMetric
	skillRevenueMetrics          []model.SkillPackageRevenueMetric
	brandAssets                  []model.BrandAsset
	brandGuardrails              []model.BrandGuardrail
	approvalWorkflows            []model.ApprovalWorkflow
	approvalTasks                []model.ApprovalTask
	complianceChecks             []model.ComplianceCheck
	agencyClientRelations        []model.AgencyClientRelation
	reportPackages               []model.ReportPackage
	strategyRecommendations      []model.StrategyRecommendation
	contentVariantService        service.ContentVariantService
	variantGenerationService     service.ContentVariantGenerationService
	variantPublishBatchService   service.VariantPublishBatchService
	userSessions                 map[string]string
	browserLogin                 xiaohongshu.BrowserLoginService
	interactiveLoginForPlatform  func(platformType string) (interactiveLoginService, bool)
	interactiveLoginStartLocks   map[string]*sync.Mutex
	campaignGenerationLocks      map[string]*sync.Mutex
	campaignPublishLinkLocks     map[string]*sync.Mutex
	contentGenerationRunMu       sync.RWMutex
	contentGenerationRuns        map[string]*contentGenerationRunState
	contentGenerationRunCancels  map[string]context.CancelFunc
	variantPublishBatchMu        sync.Mutex
	publishRunMu                 sync.RWMutex
	publishRuns                  map[string]*publishJobRunState
	knowledgeAssetAIQueue        chan knowledgeAssetAIEnhancementJob
	knowledgeAssetAIWorkerCancel context.CancelFunc
	publishScheduleWorkerCancel  context.CancelFunc
	workerWG                     sync.WaitGroup
	stopWorkersOnce              sync.Once
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type registerRequest struct {
	Name          string `json:"name"`
	Email         string `json:"email"`
	Password      string `json:"password"`
	WorkspaceName string `json:"workspaceName"`
}

type completeOnboardingRequest struct {
	WorkspaceID        string   `json:"workspaceId"`
	Industry           string   `json:"industry"`
	Tones              []string `json:"tones"`
	SubscriptionPlanID string   `json:"subscriptionPlanId"`
	SkipSubscription   bool     `json:"skipSubscription"`
}

type createKnowledgeBaseRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type createPlatformKnowledgeBaseRequest struct {
	Name              string `json:"name"`
	Description       string `json:"description"`
	Category          string `json:"category"`
	PriceCents        int    `json:"priceCents"`
	Currency          string `json:"currency"`
	MarketplaceListed bool   `json:"marketplaceListed"`
}

type createPlatformKnowledgeItemRequest struct {
	KnowledgeBaseID  string   `json:"knowledgeBaseId"`
	KnowledgeBaseIDs []string `json:"knowledgeBaseIds"`
	Type             string   `json:"type"`
	Title            string   `json:"title"`
	Content          string   `json:"content"`
	Enabled          *bool    `json:"enabled"`
}

type createMediaAccountRequest struct {
	PlatformID          string         `json:"platformId"`
	Name                string         `json:"name"`
	ExternalID          string         `json:"externalId"`
	ConnectMethodID     string         `json:"connectMethodId"`
	LoginMethod         string         `json:"loginMethod"`
	PhoneNumber         string         `json:"phoneNumber"`
	AccountGroup        string         `json:"accountGroup"`
	OwnershipType       string         `json:"ownershipType"`
	OperatingRole       string         `json:"operatingRole"`
	Persona             string         `json:"persona"`
	Positioning         string         `json:"positioning"`
	TargetAudience      string         `json:"targetAudience"`
	ContentCategories   []string       `json:"contentCategories"`
	HealthNotes         string         `json:"healthNotes"`
	AuthorizationScopes []string       `json:"authorizationScopes"`
	SyncEnabled         bool           `json:"syncEnabled"`
	MatrixMetadata      map[string]any `json:"matrixMetadata"`
}

type startMediaAccountBrowserLoginRequest struct {
}

type completeMediaAccountBrowserLoginRequest struct {
	SessionID string `json:"sessionId"`
}

type mediaAccountAuthActionRequest struct {
	SessionID   string         `json:"sessionId"`
	Action      string         `json:"action"`
	PhoneNumber string         `json:"phoneNumber"`
	CaptchaCode string         `json:"captchaCode"`
	SMSCode     string         `json:"smsCode"`
	Payload     map[string]any `json:"payload"`
}

type generateContentRequest struct {
	Keywords               []string `json:"keywords"`
	KeywordPrompt          string   `json:"keywordPrompt"`
	ContentType            string   `json:"contentType"`
	KnowledgeBaseID        string   `json:"knowledgeBaseId"`
	KnowledgeBaseIDs       []string `json:"knowledgeBaseIds"`
	PublishFormatID        string   `json:"publishFormatId"`
	PlatformID             string   `json:"platformId"`
	MediaAccountID         string   `json:"mediaAccountId"`
	SkillPackageVersionID  string   `json:"skillPackageVersionId"`
	UsePerformanceInsights bool     `json:"usePerformanceInsights"`
	KnowledgeScope         struct {
		Mode             string   `json:"mode"`
		KnowledgeBaseIDs []string `json:"knowledgeBaseIds"`
	} `json:"knowledgeScope"`
}

type generateContentResponse struct {
	Content model.Content      `json:"content"`
	Trace   ai.GenerationTrace `json:"trace"`
}

type contentGenerationRunResponse struct {
	RunID             string             `json:"runId"`
	Status            string             `json:"status"`
	Content           *model.Content     `json:"content,omitempty"`
	Trace             ai.GenerationTrace `json:"trace"`
	Error             string             `json:"error,omitempty"`
	LastEventSequence int                `json:"lastEventSequence"`
	CreatedAt         time.Time          `json:"createdAt"`
	UpdatedAt         time.Time          `json:"updatedAt"`
	FinishedAt        *time.Time         `json:"finishedAt,omitempty"`
}

type contentGenerationRunEvent struct {
	EventID   string                  `json:"eventId"`
	RunID     string                  `json:"runId"`
	Type      string                  `json:"type"`
	Sequence  int                     `json:"sequence"`
	Step      *ai.GenerationTraceStep `json:"step,omitempty"`
	Trace     *ai.GenerationTrace     `json:"trace,omitempty"`
	Content   *model.Content          `json:"content,omitempty"`
	Error     string                  `json:"error,omitempty"`
	CreatedAt time.Time               `json:"createdAt"`
}

type contentGenerationRunState struct {
	workspaceID    string
	userID         string
	idempotencyKey string
	requestHash    string
	request        generateContentRequest
	executionPlan  ai.GenerationExecutionPlan
	response       contentGenerationRunResponse
	events         []contentGenerationRunEvent
	subscribers    map[chan contentGenerationRunEvent]struct{}
}

type publishJobRunResponse struct {
	Run           model.PublishJobRun        `json:"run"`
	Job           model.PublishJob           `json:"job"`
	PreparedPost  publishing.PreparedPost    `json:"preparedPost"`
	PublishResult *publishing.PublishResult  `json:"publishResult,omitempty"`
	Events        []model.PublishJobRunEvent `json:"events,omitempty"`
}

type publishJobRunStreamEvent struct {
	EventID       string                    `json:"eventId"`
	Type          string                    `json:"type"`
	Run           *model.PublishJobRun      `json:"run,omitempty"`
	Job           *model.PublishJob         `json:"job,omitempty"`
	Event         *model.PublishJobRunEvent `json:"event,omitempty"`
	PublishResult *publishing.PublishResult `json:"publishResult,omitempty"`
	Error         string                    `json:"error,omitempty"`
	CreatedAt     time.Time                 `json:"createdAt"`
}

type publishJobRunState struct {
	workspaceID string
	jobID       string
	runID       string
	subscribers map[chan publishJobRunStreamEvent]struct{}
}

const (
	contentGenerationRunQueued     = "queued"
	contentGenerationRunRunning    = "running"
	contentGenerationRunSucceeded  = "succeeded"
	contentGenerationRunFailed     = "failed"
	contentGenerationRunCanceled   = "canceled"
	contentGenerationEventStep     = "step"
	contentGenerationEventDone     = "done"
	contentGenerationEventFailed   = "failed"
	contentGenerationEventCanceled = "canceled"
)

const (
	publishRunEventNode   = "node"
	publishRunEventDone   = "done"
	publishRunEventFailed = "failed"
)

const (
	publishSchedulePollInterval = 5 * time.Second
	publishScheduleClaimBatch   = 8
)

type contentGenerationInput struct {
	Keywords                 []string
	KeywordPrompt            string
	ContentType              string
	KnowledgeBaseID          string
	KnowledgeBaseIDs         []string
	PublishFormatID          string
	PlatformID               string
	MediaAccountID           string
	SkillPackageVersionID    string
	KnowledgeScopeMode       string
	UsePerformanceInsights   bool
	TrackPerformanceInsights bool
	AttributionMetadata      map[string]any
	CampaignContext          *ai.CampaignGenerationContext
	ExecutionPlan            *ai.GenerationExecutionPlan
	TraceObserver            func(ai.GenerationTraceStep)
}

type contentGenerationResult struct {
	Content model.Content
	Trace   ai.GenerationTrace
}

type contentGenerationError struct {
	status  int
	message string
}

func (err contentGenerationError) Error() string {
	return err.message
}

type publishRunInputError struct {
	status  int
	message string
}

type createContentRequest struct {
	Title                    string         `json:"title"`
	Summary                  string         `json:"summary"`
	Body                     string         `json:"body"`
	Author                   string         `json:"author"`
	KnowledgeBaseID          string         `json:"knowledgeBaseId"`
	Keywords                 []string       `json:"keywords"`
	AttributedMediaAccountID string         `json:"attributedMediaAccountId"`
	AttributionMetadata      map[string]any `json:"attributionMetadata"`
}

type createPublishScheduleRequest struct {
	Name           string                         `json:"name"`
	ContentID      string                         `json:"contentId"`
	MediaAccountID string                         `json:"mediaAccountId"`
	Frequency      model.PublishScheduleFrequency `json:"frequency"`
	NextRunAt      time.Time                      `json:"nextRunAt"`
}

type campaignCalendarItemPublishLinkRequest struct {
	Name           string                         `json:"name"`
	MediaAccountID string                         `json:"mediaAccountId"`
	Frequency      model.PublishScheduleFrequency `json:"frequency"`
	NextRunAt      time.Time                      `json:"nextRunAt"`
	Attribution    campaignAttributionRequest     `json:"attribution"`
	Metadata       map[string]any                 `json:"metadata"`
}

type campaignCalendarItemPublishLinkResponse struct {
	CalendarItem model.CampaignCalendarItem        `json:"calendarItem"`
	Schedule     model.PublishSchedule             `json:"schedule"`
	Job          model.PublishJob                  `json:"job"`
	Attribution  model.CampaignAttributionMetadata `json:"attribution"`
}

type preparePublishRequest struct {
	ContentID       string   `json:"contentId"`
	MediaAccountID  string   `json:"mediaAccountId"`
	PublishFormatID string   `json:"publishFormatId"`
	AssetPaths      []string `json:"assetPaths"`
	RunNow          bool     `json:"runNow"`
}

type createPublishJobRequest struct {
	ContentID      string                  `json:"contentId"`
	MediaAccountID string                  `json:"mediaAccountId"`
	PreparedPost   publishing.PreparedPost `json:"preparedPost"`
	ScheduledAt    *time.Time              `json:"scheduledAt"`
}

type createPublishJobResponse struct {
	Job          model.PublishJob        `json:"job"`
	Schedule     *model.PublishSchedule  `json:"schedule,omitempty"`
	PreparedPost publishing.PreparedPost `json:"preparedPost"`
}

type confirmPublishRequest struct {
	ExternalURL string `json:"externalUrl"`
	Message     string `json:"message"`
}

type runPublishJobRequest struct {
	AssetPaths   []string                `json:"assetPaths"`
	PreparedPost publishing.PreparedPost `json:"preparedPost"`
}

type createMediaPlatformRequest struct {
	Name               string                           `json:"name"`
	Type               string                           `json:"type"`
	Enabled            bool                             `json:"enabled"`
	SupportsArticle    bool                             `json:"supportsArticle"`
	SupportsImage      bool                             `json:"supportsImage"`
	SupportsScheduling bool                             `json:"supportsScheduling"`
	CredentialFields   []string                         `json:"credentialFields"`
	Capabilities       domain.MediaPlatformCapabilities `json:"capabilities"`
}

type updateAIConfigRequest struct {
	Provider              string                        `json:"provider"`
	OpenAIAPIKey          string                        `json:"openAIAPIKey"`
	OpenAIBaseURL         string                        `json:"openAIBaseUrl"`
	OpenAIModel           string                        `json:"openAIModel"`
	EmbeddingProvider     string                        `json:"embeddingProvider"`
	EmbeddingModel        string                        `json:"embeddingModel"`
	EmbeddingDimensions   int                           `json:"embeddingDimensions"`
	EmbeddingAPIKey       string                        `json:"embeddingApiKey"`
	RequestTimeoutSeconds int                           `json:"requestTimeoutSeconds"`
	ClearAPIKey           bool                          `json:"clearAPIKey"`
	ClearEmbeddingAPIKey  bool                          `json:"clearEmbeddingApiKey"`
	GenerationPipeline    ai.GenerationPipelineSettings `json:"generationPipeline"`
}

type updateUserSubscriptionRequest struct {
	SubscriptionTier      model.SubscriptionTier   `json:"subscriptionTier"`
	SubscriptionStatus    model.SubscriptionStatus `json:"subscriptionStatus"`
	SubscriptionExpiresAt string                   `json:"subscriptionExpiresAt"`
}

const registrationPasswordMinLength = 8

var registrationEmailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

const (
	platformTypeNetease = "netease"
	platformTypeToutiao = "toutiao"
	platformTypeSohu    = "sohu"
)

func NewWorkspaceHandler(db *database.DB, aiConfig *ai.RuntimeConfig) *WorkspaceHandler {
	h, err := NewWorkspaceHandlerWithError(db, aiConfig)
	if err != nil {
		panic(err)
	}
	return h
}

func NewWorkspaceHandlerWithError(db *database.DB, aiConfig *ai.RuntimeConfig) (*WorkspaceHandler, error) {
	if aiConfig == nil {
		aiConfig = ai.NewRuntimeConfig(ai.Config{Provider: ai.ProviderMock})
	}

	now := time.Now().UTC()
	demoSubscriptionExpiresAt := now.AddDate(1, 0, 0)

	h := &WorkspaceHandler{
		db:                          db,
		aiConfig:                    aiConfig,
		generationProvider:          aiConfig.Provider,
		userSessions:                map[string]string{},
		browserLogin:                xiaohongshu.NewPlaywrightBrowserLoginService(),
		interactiveLoginForPlatform: nil,
		interactiveLoginStartLocks:  map[string]*sync.Mutex{},
		campaignGenerationLocks:     map[string]*sync.Mutex{},
		campaignPublishLinkLocks:    map[string]*sync.Mutex{},
		contentGenerationRuns:       map[string]*contentGenerationRunState{},
		contentGenerationRunCancels: map[string]context.CancelFunc{},
		publishRuns:                 map[string]*publishJobRunState{},
		knowledgeAssetAIQueue:       make(chan knowledgeAssetAIEnhancementJob, knowledgeAssetAIEnhancementQueueSize),
		subscriptionPlans: []model.SubscriptionPlan{
			{
				ID:                      model.SubscriptionPlanFree,
				Name:                    "Free",
				Tier:                    model.SubscriptionTierFree,
				PriceCents:              0,
				Currency:                "USD",
				MonthlyTokenBudgetCents: 0,
				InputTokenPricePer1K:    1,
				OutputTokenPricePer1K:   4,
				Enabled:                 true,
			},
			{
				ID:                      model.SubscriptionPlanVIP,
				Name:                    "VIP",
				Tier:                    model.SubscriptionTierVIP,
				PriceCents:              10000,
				Currency:                "USD",
				MonthlyTokenBudgetCents: 10000,
				InputTokenPricePer1K:    1,
				OutputTokenPricePer1K:   4,
				Enabled:                 true,
			},
		},
		users: []model.User{
			{
				ID:                        "usr_demo",
				Name:                      "Ava Chen",
				Email:                     "demo@geopress.local",
				IsPlatformAdmin:           true,
				SubscriptionTier:          model.SubscriptionTierVIP,
				SubscriptionPlanID:        model.SubscriptionPlanVIP,
				SubscriptionStatus:        model.SubscriptionStatusActive,
				SubscriptionExpiresAt:     &demoSubscriptionExpiresAt,
				MonthlyTokenBudgetCents:   10000,
				SubscriptionCurrentPeriod: now.Format("2006-01"),
				OnboardingCompleted:       true,
				OnboardingCompletedAt:     &now,
				CreatedAt:                 now.AddDate(0, -3, 0),
			},
			{
				ID:                        "usr_growth",
				Name:                      "Noah Wang",
				Email:                     "growth@geopress.local",
				IsPlatformAdmin:           false,
				SubscriptionTier:          model.SubscriptionTierFree,
				SubscriptionPlanID:        model.SubscriptionPlanFree,
				SubscriptionStatus:        model.SubscriptionStatusActive,
				SubscriptionCurrentPeriod: now.Format("2006-01"),
				OnboardingCompleted:       true,
				OnboardingCompletedAt:     &now,
				CreatedAt:                 now.AddDate(0, -2, 0),
			},
		},
		workspaces: []model.Workspace{
			{
				ID:        "wks_personal",
				Name:      "Ava 的个人工作区",
				Type:      model.WorkspacePersonal,
				Plan:      "Personal",
				Status:    "active",
				Industry:  "独立创作者",
				Language:  "zh-CN",
				Tone:      "专业、清晰、克制",
				CreatedAt: now.AddDate(0, -3, 0),
			},
			{
				ID:        "wks_acme",
				Name:      "Acme Growth Team",
				Type:      model.WorkspaceCompany,
				Plan:      "Team",
				Status:    "active",
				Industry:  "B2B SaaS",
				Language:  "zh-CN",
				Tone:      "可信、实用、面向增长负责人",
				CreatedAt: now.AddDate(0, -2, 0),
			},
		},
		members: []model.WorkspaceMember{
			{UserID: "usr_demo", WorkspaceID: "wks_personal", Role: "owner"},
			{UserID: "usr_demo", WorkspaceID: "wks_acme", Role: "admin"},
			{UserID: "usr_growth", WorkspaceID: "wks_acme", Role: "editor"},
		},
		knowledgeBases: []model.KnowledgeBase{
			{
				ID:          "kb_brand",
				WorkspaceID: "wks_acme",
				Name:        "品牌与产品资料",
				Description: "公司定位、产品价值、目标客户和常用表达。",
				ItemCount:   2,
				UpdatedAt:   now.Add(-5 * time.Hour),
			},
			{
				ID:          "kb_personal",
				WorkspaceID: "wks_personal",
				Name:        "个人写作素材",
				Description: "个人介绍、服务范围、案例和写作风格。",
				ItemCount:   1,
				UpdatedAt:   now.Add(-24 * time.Hour),
			},
		},
		knowledgeItems: []model.KnowledgeItem{
			{
				ID:               "kbi_1001",
				KnowledgeBaseIDs: []string{"kb_brand"},
				WorkspaceID:      "wks_acme",
				Type:             "brand",
				Title:            "品牌定位",
				Content:          "Acme 面向 B2B SaaS 团队，帮助市场和增长负责人规划内容生产、分发和复盘。",
				Enabled:          true,
				UpdatedAt:        now.Add(-5 * time.Hour),
			},
			{
				ID:               "kbi_1002",
				KnowledgeBaseIDs: []string{"kb_brand"},
				WorkspaceID:      "wks_acme",
				Type:             "audience",
				Title:            "目标受众",
				Content:          "主要读者是市场负责人、内容运营、创始人和增长团队。",
				Enabled:          true,
				UpdatedAt:        now.Add(-6 * time.Hour),
			},
			{
				ID:               "kbi_2001",
				KnowledgeBaseIDs: []string{"kb_personal"},
				WorkspaceID:      "wks_personal",
				Type:             "style",
				Title:            "写作风格",
				Content:          "文章应直接、具体，避免夸张营销话术，强调可执行建议。",
				Enabled:          true,
				UpdatedAt:        now.Add(-24 * time.Hour),
			},
		},
		platformKnowledgeBases: []model.PlatformKnowledgeBase{
			{
				ID:                "pkb_xhs_local_life",
				Name:              "小红书本地生活种草包",
				Description:       "适合餐饮、门店、本地服务账号的选题、结构和表达规则。",
				Category:          "小红书",
				PriceCents:        9900,
				Currency:          "CNY",
				MarketplaceListed: true,
				ItemCount:         2,
				UpdatedAt:         now.Add(-12 * time.Hour),
			},
			{
				ID:                "pkb_b2b_saas_seo",
				Name:              "B2B SaaS SEO 文章包",
				Description:       "面向 SaaS 官网博客的文章结构、受众痛点和 CTA 写法。",
				Category:          "SEO",
				PriceCents:        12900,
				Currency:          "CNY",
				MarketplaceListed: false,
				ItemCount:         1,
				UpdatedAt:         now.Add(-18 * time.Hour),
			},
		},
		platformKnowledgeItems: []model.PlatformKnowledgeItem{
			{
				ID:               "pki_xhs_1001",
				KnowledgeBaseIDs: []string{"pkb_xhs_local_life"},
				Type:             "structure",
				Title:            "本地生活笔记结构",
				Content:          "开头直接给场景和人群，正文按到店理由、体验细节、价格/预约信息、避坑提醒组织，结尾用低压行动引导。",
				Enabled:          true,
				UpdatedAt:        now.Add(-12 * time.Hour),
			},
			{
				ID:               "pki_xhs_1002",
				KnowledgeBaseIDs: []string{"pkb_xhs_local_life"},
				Type:             "compliance",
				Title:            "本地生活表达边界",
				Content:          "避免绝对化承诺和医疗化效果描述，优惠信息需明确适用条件，体验描述不要伪装成未披露广告。",
				Enabled:          true,
				UpdatedAt:        now.Add(-12 * time.Hour),
			},
			{
				ID:               "pki_seo_1001",
				KnowledgeBaseIDs: []string{"pkb_b2b_saas_seo"},
				Type:             "template",
				Title:            "SaaS SEO 文章骨架",
				Content:          "标题围绕具体问题，导语定义读者处境，正文使用问题-原因-操作步骤-指标复盘结构，结尾连接产品能力但避免硬广。",
				Enabled:          true,
				UpdatedAt:        now.Add(-18 * time.Hour),
			},
		},
		platforms: defaultMediaPlatforms(),
		accounts: []model.MediaAccount{
			{
				ID:                  "acc_xhs_acme",
				WorkspaceID:         "wks_acme",
				PlatformID:          "plt_xiaohongshu",
				Name:                "Acme 小红书",
				ExternalID:          "AcmeGrowth",
				ConnectMethodID:     "qr_browser",
				LoginMethod:         "qr",
				CredentialMeta:      map[string]string{},
				Status:              "pending_login",
				AccountGroup:        "品牌主账号",
				OwnershipType:       "owned",
				OperatingRole:       "primary",
				Persona:             "B2B SaaS 增长顾问",
				Positioning:         "增长内容与运营方法论",
				TargetAudience:      "市场负责人、内容运营、创始人",
				ContentCategories:   []string{"SaaS", "增长", "内容营销"},
				HealthStatus:        "needs_authorization",
				AuthorizationScopes: []string{"profile:read"},
				LastSyncStatus:      "never_synced",
				MatrixMetadata:      map[string]any{},
				LastCheckedAt:       now.Add(-90 * time.Minute),
			},
			{
				ID:                  "acc_xhs_personal",
				WorkspaceID:         "wks_personal",
				PlatformID:          "plt_xiaohongshu",
				Name:                "Ava 小红书",
				ExternalID:          "AvaCreator",
				ConnectMethodID:     "qr_browser",
				LoginMethod:         "qr",
				CredentialMeta:      map[string]string{},
				Status:              "pending_login",
				AccountGroup:        "个人账号",
				OwnershipType:       "owned",
				OperatingRole:       "primary",
				Persona:             "独立顾问",
				Positioning:         "个人服务与方法沉淀",
				TargetAudience:      "独立顾问、早期创业者",
				ContentCategories:   []string{"独立顾问", "内容飞轮"},
				HealthStatus:        "needs_authorization",
				AuthorizationScopes: []string{"profile:read"},
				LastSyncStatus:      "never_synced",
				MatrixMetadata:      map[string]any{},
				LastCheckedAt:       now.Add(-3 * time.Hour),
			},
		},
		creators: []model.Creator{
			{
				ID:                  "crt_lina",
				DisplayName:         "Lina 本地生活",
				LegalName:           "Lin Na",
				Bio:                 "小红书本地生活探店达人，擅长门店体验和消费决策内容。",
				AvatarURL:           "https://example.com/creators/lina.png",
				ContactEmail:        "lina@example.com",
				Verticals:           []string{"本地生活", "餐饮", "小红书"},
				AudienceAttributes:  map[string]string{"city": "上海", "primaryAge": "25-34"},
				BasePriceCents:      120000,
				Currency:            "CNY",
				AvailabilityStatus:  model.CreatorAvailabilityAvailable,
				CollaborationPolicy: "只接受品牌提供素材和审核意见，不提供账号登录权限。",
				VerificationState:   model.CreatorVerificationVerified,
				BrandSafetyLevel:    "medium",
				CreatedAt:           now.AddDate(0, -4, 0),
				UpdatedAt:           now.Add(-4 * time.Hour),
			},
			{
				ID:                  "crt_mason",
				DisplayName:         "Mason SaaS 增长",
				Bio:                 "B2B SaaS 增长内容作者，适合白皮书、案例和深度测评合作。",
				AvatarURL:           "https://example.com/creators/mason.png",
				Verticals:           []string{"B2B SaaS", "增长", "内容营销"},
				AudienceAttributes:  map[string]string{"audience": "创始人/市场负责人", "region": "中国"},
				BasePriceCents:      180000,
				Currency:            "CNY",
				AvailabilityStatus:  model.CreatorAvailabilityLimited,
				CollaborationPolicy: "达人自行发布，品牌获得约定范围内的内容使用权。",
				VerificationState:   model.CreatorVerificationVerified,
				BrandSafetyLevel:    "low",
				CreatedAt:           now.AddDate(0, -5, 0),
				UpdatedAt:           now.Add(-8 * time.Hour),
			},
		},
		creatorMediaAccounts: []model.CreatorMediaAccount{
			{
				ID:                    "cma_lina_xhs",
				CreatorID:             "crt_lina",
				PlatformID:            "plt_xiaohongshu",
				PlatformName:          "小红书",
				Handle:                "lina_local",
				ProfileURL:            "https://www.xiaohongshu.com/user/profile/lina_local",
				FollowerCount:         86000,
				AverageEngagementRate: 0.073,
				Verticals:             []string{"本地生活", "餐饮"},
				AudienceAttributes:    map[string]string{"city": "上海", "gender": "女性为主"},
				AccountAccessMode:     "creator_operated",
				Verified:              true,
				CreatedAt:             now.AddDate(0, -4, 0),
				UpdatedAt:             now.Add(-4 * time.Hour),
			},
			{
				ID:                    "cma_mason_xhs",
				CreatorID:             "crt_mason",
				PlatformID:            "plt_xiaohongshu",
				PlatformName:          "小红书",
				Handle:                "mason_growth",
				ProfileURL:            "https://www.xiaohongshu.com/user/profile/mason_growth",
				FollowerCount:         42000,
				AverageEngagementRate: 0.041,
				Verticals:             []string{"B2B SaaS", "增长"},
				AudienceAttributes:    map[string]string{"audience": "市场/增长负责人"},
				AccountAccessMode:     "creator_operated",
				Verified:              true,
				CreatedAt:             now.AddDate(0, -5, 0),
				UpdatedAt:             now.Add(-8 * time.Hour),
			},
		},
		contents: []model.Content{
			{
				ID:                       "cnt_1001",
				WorkspaceID:              "wks_acme",
				KnowledgeBaseID:          "kb_brand",
				AttributedMediaAccountID: "acc_xhs_acme",
				Title:                    "Q3 SaaS 增长内容规划",
				Summary:                  "围绕获客、转化和留存的内容发布计划。",
				Body:                     "这是一篇示例草稿，用于展示内容生命周期和排程发布。",
				Keywords:                 []string{"SaaS", "增长", "内容营销"},
				Status:                   model.ContentScheduled,
				Author:                   "Ava Chen",
				Source:                   "mock_ai",
				AttributionMetadata: map[string]any{
					"mediaAccountId":    "acc_xhs_acme",
					"attributionSource": "seed_demo",
					"attributedAt":      now.Add(-2 * time.Hour).Format(time.RFC3339),
				},
				UpdatedAt: now.Add(-2 * time.Hour),
			},
			{
				ID:                  "cnt_2001",
				WorkspaceID:         "wks_personal",
				KnowledgeBaseID:     "kb_personal",
				Title:               "独立顾问如何搭建内容飞轮",
				Summary:             "用稳定输出和案例沉淀提升获客效率。",
				Body:                "这是一篇个人工作区示例内容。",
				Keywords:            []string{"独立顾问", "内容飞轮"},
				Status:              model.ContentDraft,
				Author:              "Ava Chen",
				Source:              "manual",
				AttributionMetadata: map[string]any{},
				UpdatedAt:           now.Add(-20 * time.Hour),
			},
		},
		schedules: []model.PublishSchedule{
			{
				ID:             "sch_1001",
				WorkspaceID:    "wks_acme",
				Name:           "每周三小红书长文",
				ContentID:      "cnt_1001",
				MediaAccountID: "acc_xhs_acme",
				Frequency:      model.PublishScheduleWeekly,
				NextRunAt:      now.Add(48 * time.Hour),
				Enabled:        true,
				CreatedAt:      now.Add(-24 * time.Hour),
			},
		},
		jobs: []model.PublishJob{
			{
				ID:             "job_9001",
				WorkspaceID:    "wks_acme",
				ScheduleID:     "sch_1001",
				ContentID:      "cnt_1001",
				MediaAccountID: "acc_xhs_acme",
				Status:         model.PublishJobManual,
				ScheduledAt:    now.Add(48 * time.Hour),
				LastMessage:    "小红书发布需要登录浏览器确认。",
				AttributionMetadata: map[string]any{
					"contentId":         "cnt_1001",
					"mediaAccountId":    "acc_xhs_acme",
					"scheduleId":        "sch_1001",
					"attributionSource": "seed_demo",
					"attributedAt":      now.Add(-24 * time.Hour).Format(time.RFC3339),
				},
			},
		},
	}
	if db != nil && db.SQL() != nil {
		h.matrixAlertStore = matrixalerts.NewPostgresStore(db)
		h.engagementService = engagement.NewService(engagement.NewPostgresStore(db.SQL()), engagement.NewDefaultRegistry())
		h.leadsService = leads.NewService(leads.NewPostgresStore(db.SQL()))
	} else {
		memoryAlerts := matrixalerts.NewMemoryStore()
		for _, member := range h.members {
			memoryAlerts.AddMember(member.WorkspaceID, member.UserID)
		}
		h.matrixAlertStore = memoryAlerts
		h.engagementService = engagement.NewService(engagement.NewMemoryStore(), engagement.NewDefaultRegistry())
		h.leadsService = leads.NewService(leads.NewMemoryStore())
	}
	h.matrixAnalysisStore = matrixanalysis.EnsureStore(db, h.matrixAnalysisInputLocked())
	h.matrixCommercialStore = matrixcommercial.EnsureStore(db, h.matrixCommercialInput())
	h.matrixIntelligenceService = matrixintelligence.NewService(matrixintelligence.EnsureStore(db))

	if !h.seedDatabase(context.Background()) {
		return nil, fmt.Errorf("database seed failed")
	}
	if !h.loadDatabaseSnapshot(context.Background()) {
		return nil, fmt.Errorf("database snapshot load failed")
	}
	if h.db != nil && h.db.SQL() != nil {
		recoveryCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		recovered, recoveryErr := h.db.RecoverInterruptedContentGenerationRuns(recoveryCtx, time.Now().UTC())
		cancel()
		if recoveryErr != nil {
			return nil, fmt.Errorf("recover interrupted content generation runs: %w", recoveryErr)
		}
		if recovered > 0 {
			log.Printf("recovered %d interrupted content generation runs as failed", recovered)
		}
	}
	h.mu.Lock()
	h.ensureLegacyKnowledgeAssetsLocked(now)
	h.recountKnowledgeBaseItemsLocked("")
	h.mu.Unlock()
	h.startKnowledgeAssetAIWorker()
	h.startPublishScheduleWorker()
	return h, nil
}

func (h *WorkspaceHandler) StopWorkers() {
	if h == nil {
		return
	}
	h.stopWorkersOnce.Do(func() {
		if h.knowledgeAssetAIWorkerCancel != nil {
			h.knowledgeAssetAIWorkerCancel()
		}
		if h.publishScheduleWorkerCancel != nil {
			h.publishScheduleWorkerCancel()
		}
		h.contentGenerationRunMu.Lock()
		for _, cancel := range h.contentGenerationRunCancels {
			cancel()
		}
		h.contentGenerationRunMu.Unlock()
		h.workerWG.Wait()
	})
}

func defaultMediaPlatforms() []model.MediaPlatform {
	return []model.MediaPlatform{
		{
			ID:                 "plt_xiaohongshu",
			Name:               "小红书",
			Type:               xiaohongshu.PlatformType,
			Enabled:            true,
			SupportsArticle:    true,
			SupportsImage:      true,
			SupportsScheduling: false,
			CredentialFields:   []string{"qrLogin"},
			Capabilities:       domain.DefaultXiaohongshuCapabilities(),
		},
		defaultBrowserArticlePlatform("plt_netease", "网易号", platformTypeNetease),
		defaultBrowserArticlePlatform("plt_toutiao", "头条号", platformTypeToutiao),
		defaultPhoneSMSBrowserArticlePlatform("plt_sohu", "搜狐号", platformTypeSohu),
	}
}

func defaultBrowserArticlePlatform(id string, name string, platformType string) model.MediaPlatform {
	platform := model.MediaPlatform{
		ID:                 id,
		Name:               name,
		Type:               platformType,
		Enabled:            true,
		SupportsArticle:    true,
		SupportsImage:      true,
		SupportsScheduling: false,
		CredentialFields:   []string{"qrLogin"},
		Capabilities: domain.MediaPlatformCapabilities{
			AuthorizationMethods: []domain.AuthorizationMethod{domain.AuthorizationMethodQRLogin},
			ConnectMethods: []domain.ConnectMethod{
				{
					ID:             "qr_browser",
					Label:          "扫码登录",
					Description:    "使用平台 App 扫码确认，由 Geopress 托管浏览器登录态。",
					Type:           domain.AuthorizationMethodQRLogin,
					Mode:           domain.ConnectorCapabilityModeBrowser,
					Recommended:    true,
					RequiredFields: []string{},
					Unlocks:        append([]domain.ConnectorCapability{domain.ConnectorCapabilityAuthorization, domain.ConnectorCapabilityContentPublish}, domain.MediaSyncUnlocks(platformType)...),
					Notes:          "适合需要自动发布和账号资料同步的官方账号。",
				},
				{
					ID:             "manual_publish",
					Label:          "手动发布",
					Description:    "只创建渠道账号资产，系统生成发布包，由用户复制到平台后台。",
					Type:           domain.AuthorizationMethodManualOnly,
					Mode:           domain.ConnectorCapabilityModeManual,
					RequiredFields: []string{},
					Unlocks:        []domain.ConnectorCapability{domain.ConnectorCapabilityManualPublish},
					Notes:          "适合账号风控较高或暂不保存浏览器登录态的场景。",
				},
			},
			PublishModes:   []domain.PublishMode{domain.PublishModeManual, domain.PublishModeBrowser},
			ContentFormats: []string{"article", "image"},
			Capabilities: []domain.ConnectorCapabilityContract{
				{
					Name:           domain.ConnectorCapabilityAuthorization,
					Mode:           domain.ConnectorCapabilityModeBrowser,
					Enabled:        true,
					ManualFallback: true,
					Notes:          "通过服务端托管浏览器完成二维码登录；不保存动态平台请求头。",
				},
				{
					Name:           domain.ConnectorCapabilityContentPublish,
					Mode:           domain.ConnectorCapabilityModeBrowser,
					Enabled:        true,
					ManualFallback: true,
					Notes:          "通过已登录浏览器会话发布文章，失败时保留人工确认路径。",
				},
			},
			RateLimits: map[string]domain.ConnectorRateLimit{},
		},
	}
	platform.EnsureCapabilities()
	return platform
}

func defaultPhoneSMSBrowserArticlePlatform(id string, name string, platformType string) model.MediaPlatform {
	platform := defaultBrowserArticlePlatform(id, name, platformType)
	platform.CredentialFields = []string{"phoneNumber"}
	platform.Capabilities.AuthorizationMethods = []domain.AuthorizationMethod{domain.AuthorizationMethodPhoneSMS}
	platform.Capabilities.ConnectMethods = []domain.ConnectMethod{
		{
			ID:             "phone_sms_browser",
			Label:          "手机号验证码",
			Description:    "通过托管浏览器进入平台登录页，用户在 Geopress 中提交手机号、图形验证码和短信验证码。",
			Type:           domain.AuthorizationMethodPhoneSMS,
			Mode:           domain.ConnectorCapabilityModeBrowser,
			Recommended:    true,
			RequiredFields: []string{"phoneNumber"},
			Unlocks:        append([]domain.ConnectorCapability{domain.ConnectorCapabilityAuthorization, domain.ConnectorCapabilityContentPublish}, domain.MediaSyncUnlocks(platformType)...),
			Notes:          "验证码只用于本次登录流程，不作为长期凭证保存。",
		},
		{
			ID:             "manual_publish",
			Label:          "手动发布",
			Description:    "只创建渠道账号资产，系统生成发布包，由用户复制到平台后台。",
			Type:           domain.AuthorizationMethodManualOnly,
			Mode:           domain.ConnectorCapabilityModeManual,
			RequiredFields: []string{},
			Unlocks:        []domain.ConnectorCapability{domain.ConnectorCapabilityManualPublish},
			Notes:          "适合账号风控较高或暂不保存浏览器登录态的场景。",
		},
	}
	for index := range platform.Capabilities.Capabilities {
		if platform.Capabilities.Capabilities[index].Name == domain.ConnectorCapabilityAuthorization {
			platform.Capabilities.Capabilities[index].Notes = "通过服务端托管浏览器完成手机号短信验证码登录；验证码由用户在前端输入，不保存短信验证码。"
		}
	}
	platform.EnsureCapabilities()
	return platform
}

func (h *WorkspaceHandler) Register(router gin.IRouter, auth gin.HandlerFunc) {
	router.POST("/auth/login", h.Login)
	router.POST("/auth/register", h.RegisterUser)

	protected := router.Group("/")
	protected.Use(auth)
	protected.Use(h.databaseSnapshotMiddleware())
	protected.GET("/me", h.Me)
	protected.GET("/workspaces", h.ListWorkspaces)
	protected.GET("/subscription-plans", h.ListSubscriptionPlans)
	protected.POST("/onboarding/complete", h.CompleteOnboarding)
	protected.GET("/overview", h.Overview)
	protected.GET("/knowledge-bases", h.ListKnowledgeBases)
	protected.POST("/knowledge-bases", h.CreateKnowledgeBase)
	protected.POST("/knowledge-bases/:baseId/trash", h.TrashKnowledgeBase)
	protected.POST("/knowledge-bases/:baseId/restore", h.RestoreKnowledgeBase)
	protected.POST("/knowledge-bases/:baseId/embeddings/rebuild", h.RebuildKnowledgeBaseEmbeddings)
	protected.DELETE("/knowledge-bases/:baseId", h.DeleteKnowledgeBase)
	protected.GET("/knowledge-assets", h.ListKnowledgeAssets)
	protected.POST("/knowledge-assets", h.CreateKnowledgeAsset)
	protected.GET("/knowledge-trash", h.ListKnowledgeTrash)
	protected.POST("/knowledge-trash/purge-expired", h.PurgeKnowledgeTrash)
	protected.GET("/knowledge-assets/:assetId", h.GetKnowledgeAsset)
	protected.PUT("/knowledge-assets/:assetId/bases", h.UpdateKnowledgeAssetBases)
	protected.POST("/knowledge-assets/:assetId/trash", h.TrashKnowledgeAsset)
	protected.POST("/knowledge-assets/:assetId/restore", h.RestoreKnowledgeAsset)
	protected.POST("/knowledge-assets/:assetId/retry", h.RetryKnowledgeAssetProcessing)
	protected.POST("/knowledge-assets/:assetId/ai-enhancement", h.EnhanceKnowledgeAsset)
	protected.DELETE("/knowledge-assets/:assetId", h.DeleteKnowledgeAsset)
	protected.GET("/knowledge-assets/:assetId/chunks", h.ListKnowledgeAssetChunks)
	protected.GET("/knowledge-assets/:assetId/tasks", h.ListKnowledgeAssetTasks)
	protected.GET("/skill-packages/marketplace", h.ListSkillPackageMarketplace)
	protected.GET("/skill-packages/installed", h.ListInstalledSkillPackages)
	protected.GET("/skill-packages/usage", h.ListWorkspaceSkillPackageUsage)
	protected.POST("/skill-package-entitlements/:packageId/install", h.InstallSkillPackage)
	protected.POST("/skill-package-entitlements/:packageId/purchase", h.PurchaseSkillPackage)
	protected.POST("/skill-package-entitlements/:packageId/subscribe", h.SubscribeSkillPackage)
	protected.GET("/media-platforms", h.ListMediaPlatforms)
	protected.GET("/media-accounts", h.ListMediaAccounts)
	protected.POST("/media-accounts", h.CreateMediaAccount)
	protected.DELETE("/media-accounts/:accountId", h.DeleteMediaAccount)
	protected.GET("/media-account-matrix/accounts", h.ListMediaAccountOperationAccounts)
	protected.GET("/media-account-matrix/workspace-members", h.ListMediaAccountOperationMembers)
	protected.POST("/media-account-matrix/bulk-operations", h.ExecuteMediaAccountBulkOperation)
	protected.GET("/media-account-matrix/audit-logs", h.ListMediaAccountOperationAudit)
	protected.GET("/media-account-matrix/alerts", h.ListMatrixAlerts)
	protected.GET("/media-account-matrix/alerts/:alertId", h.GetMatrixAlert)
	protected.GET("/media-account-matrix/alerts/:alertId/events", h.ListMatrixAlertEvents)
	protected.POST("/media-account-matrix/alerts/:alertId/acknowledge", h.AcknowledgeMatrixAlert)
	protected.POST("/media-account-matrix/alerts/:alertId/assign", h.AssignMatrixAlert)
	protected.POST("/media-account-matrix/alerts/:alertId/resolve", h.ResolveMatrixAlert)
	protected.GET("/media-account-matrix/analysis", h.GetMatrixAnalysis)
	protected.GET("/media-account-matrix/export.csv", h.ExportMatrixAnalysisCSV)
	protected.GET("/media-account-matrix/report-definitions", h.ListMatrixReportDefinitions)
	protected.POST("/media-account-matrix/report-definitions", h.CreateMatrixReportDefinition)
	protected.POST("/media-account-matrix/report-definitions/:definitionId/archive", h.ArchiveMatrixReportDefinition)
	protected.GET("/media-account-matrix/report-snapshots", h.ListMatrixReportSnapshots)
	protected.POST("/media-account-matrix/report-definitions/:definitionId/snapshots", h.GenerateMatrixReportSnapshot)
	protected.GET("/media-account-matrix/commercial/events", h.ListMatrixCommercialEvents)
	protected.POST("/media-account-matrix/commercial/events", h.CreateMatrixCommercialEvent)
	protected.POST("/media-account-matrix/commercial/events/:eventId/reversals", h.ReverseMatrixCommercialEvent)
	protected.POST("/media-account-matrix/commercial/imports", h.ImportMatrixCommercialEvents)
	protected.GET("/media-account-matrix/commercial/summary", h.GetMatrixCommercialSummary)
	protected.GET("/media-account-matrix/commercial/creator-evidence", h.ListMatrixCreatorCommercialEvidence)
	protected.GET("/media-account-matrix/intelligence/watchlists", h.ListMatrixIntelligenceWatchlists)
	protected.POST("/media-account-matrix/intelligence/watchlists", h.CreateMatrixIntelligenceWatchlist)
	protected.POST("/media-account-matrix/intelligence/watchlists/:watchlistId/targets", h.CreateMatrixIntelligenceTarget)
	protected.GET("/media-account-matrix/intelligence/targets", h.ListMatrixIntelligenceTargets)
	protected.POST("/media-account-matrix/intelligence/imports", h.ImportMatrixIntelligenceObservations)
	protected.GET("/media-account-matrix/intelligence/runs", h.ListMatrixIntelligenceRuns)
	protected.GET("/media-account-matrix/intelligence/observations", h.ListMatrixIntelligenceObservations)
	protected.POST("/media-account-matrix/intelligence/comparisons", h.CompareMatrixIntelligenceObservations)
	protected.GET("/media-account-matrix/intelligence/insights", h.ListMatrixIntelligenceInsights)
	h.registerEngagementRoutes(protected)
	h.registerLeadRoutes(protected)
	protected.GET("/media-account-matrix", h.ListMediaAccountMatrix)
	protected.GET("/media-account-matrix/publish-workload", h.ListMediaAccountPublishWorkload)
	protected.GET("/media-account-matrix/:accountId", h.GetMediaAccountMatrixItem)
	protected.GET("/media-account-matrix/:accountId/publish-workload", h.ListMediaAccountPublishWorkload)
	protected.GET("/media-account-matrix/:accountId/metric-snapshots", h.ListMediaAccountMetricSnapshots)
	protected.PATCH("/media-account-matrix/:accountId/profile", h.PatchMediaAccountProfile)
	protected.GET("/content-metrics", h.ListContentMetrics)
	protected.GET("/creation-performance", h.GetCreationPerformance)
	protected.POST("/media-account-matrix/:accountId/sync-jobs", h.CreateMediaAccountSyncJob)
	protected.POST("/media-accounts/:accountId/browser-login/start", h.StartMediaAccountBrowserLogin)
	protected.POST("/media-accounts/:accountId/browser-login/complete", h.CompleteMediaAccountBrowserLogin)
	protected.POST("/media-accounts/:accountId/auth/start", h.StartMediaAccountAuth)
	protected.GET("/media-accounts/:accountId/auth/status", h.MediaAccountAuthStatus)
	protected.POST("/media-accounts/:accountId/auth/actions", h.MediaAccountAuthAction)
	protected.GET("/contents", h.ListContents)
	protected.POST("/contents", h.CreateContent)
	protected.GET("/contents/:contentId/variants", h.ListContentVariants)
	protected.POST("/contents/:contentId/variants", h.CreateContentVariant)
	protected.POST("/contents/:contentId/variant-generations", h.GenerateContentVariants)
	protected.GET("/content-variants/:variantId", h.GetContentVariant)
	protected.POST("/contents/generation-runs", h.CreateContentGenerationRun)
	protected.GET("/contents/generation-runs/:runId", h.GetContentGenerationRun)
	protected.GET("/contents/generation-runs/:runId/events", h.StreamContentGenerationRunEvents)
	protected.POST("/contents/generation-runs/:runId/cancel", h.CancelContentGenerationRun)
	protected.POST("/contents/generate", h.GenerateContent)
	protected.GET("/publish-schedules", h.ListPublishSchedules)
	protected.POST("/publish-schedules", h.CreatePublishSchedule)
	protected.POST("/content-variant-publish-batches", h.CreateVariantPublishBatch)
	protected.GET("/publish-jobs", h.ListPublishJobs)
	protected.POST("/publish/prepare", h.PreparePublish)
	protected.POST("/publish-jobs", h.CreatePublishJob)
	protected.POST("/publish-jobs/:jobId/runs", h.CreatePublishJobRun)
	protected.POST("/publish-jobs/:jobId/run", h.RunPublishJob)
	protected.GET("/publish-runs/:runId", h.GetPublishJobRun)
	protected.GET("/publish-runs/:runId/events", h.StreamPublishJobRunEvents)
	protected.POST("/publish-jobs/:jobId/confirm", h.ConfirmPublishJob)
	protected.POST("/agent-sessions", h.CreateAgentSession)
	protected.GET("/agent-sessions/:sessionId", h.GetAgentSession)
	protected.POST("/agent-sessions/:sessionId/hide", h.HideAgentSession)
	protected.POST("/agent-sessions/:sessionId/cancel", h.CancelAgentSession)
	protected.GET("/campaigns", h.ListCampaigns)
	protected.POST("/campaigns", h.CreateCampaign)
	protected.POST("/campaigns/plan-drafts", h.CreateCampaignPlanDraft)
	protected.POST("/campaign-workflows/goal-briefs", h.CreateCampaignGoalBriefWorkflow)
	protected.POST("/campaign-workflows/:workflowId/goal-briefs/regenerate", h.RegenerateCampaignGoalBrief)
	protected.POST("/campaign-workflows/:workflowId/goal-briefs/confirm", h.ConfirmCampaignGoalBrief)
	protected.POST("/campaign-workflows/:workflowId/knowledge-context", h.CreateCampaignKnowledgeContext)
	protected.POST("/campaign-workflows/:workflowId/knowledge-context/continue", h.ContinueCampaignKnowledgeContext)
	protected.POST("/campaign-workflows/:workflowId/account-resource", h.CreateCampaignAccountResource)
	protected.POST("/campaign-workflows/:workflowId/account-resource/continue", h.ContinueCampaignAccountResource)
	protected.POST("/campaign-workflows/:workflowId/content-plan", h.CreateCampaignContentPlan)
	protected.POST("/campaign-workflows/:workflowId/content-plan/continue", h.ContinueCampaignContentPlan)
	protected.POST("/campaign-workflows/:workflowId/content-materialization", h.MaterializeCampaignContent)
	protected.POST("/campaign-workflows/:workflowId/content-generation", h.CreateCampaignContentGeneration)
	protected.POST("/campaign-workflows/:workflowId/content-generation/confirm", h.ConfirmCampaignContentGeneration)
	protected.POST("/campaign-workflows/:workflowId/publish-plan", h.CreateCampaignPublishPlan)
	protected.POST("/campaign-workflows/:workflowId/publish-plan/confirm", h.ConfirmCampaignPublishPlan)
	protected.POST("/campaign-workflows/:workflowId/discard", h.DiscardCampaignWorkflow)
	protected.PUT("/campaigns/:campaignId", h.UpdateCampaign)
	protected.POST("/campaigns/:campaignId/copies", h.CopyCampaign)
	protected.POST("/campaigns/:campaignId/plan-confirmations", h.CreateCampaignPlanConfirmation)
	protected.GET("/campaigns/:campaignId/topics", h.ListCampaignTopics)
	protected.POST("/campaigns/:campaignId/topics", h.CreateCampaignTopic)
	protected.GET("/campaigns/:campaignId/calendar-items", h.ListCampaignCalendarItems)
	protected.POST("/campaigns/:campaignId/calendar-items", h.CreateCampaignCalendarItem)
	protected.POST("/campaigns/:campaignId/calendar-items/:itemId/generate-content", h.GenerateCampaignCalendarItemContent)
	protected.POST("/campaigns/:campaignId/calendar-items/:itemId/publish-link", h.CreateCampaignCalendarItemPublishLink)
	protected.POST("/campaigns/:campaignId/content-enrollments", h.EnrollCampaignContent)
	protected.GET("/campaigns/:campaignId/report-summary", h.CampaignReportSummary)
	protected.GET("/campaigns/:campaignId/optimization-suggestions", h.CampaignOptimizationSuggestions)
	protected.POST("/campaigns/:campaignId/optimization-suggestions/:suggestionId/apply", h.ApplyCampaignOptimizationSuggestion)
	protected.GET("/creators", h.ListCreators)
	protected.GET("/creators/:creatorId", h.GetCreator)
	protected.GET("/creator-shortlists", h.ListCreatorShortlists)
	protected.POST("/creator-shortlists", h.CreateCreatorShortlist)
	protected.GET("/creator-briefs", h.ListCreatorCampaignBriefs)
	protected.POST("/creator-briefs", h.CreateCreatorCampaignBrief)
	protected.GET("/creator-orders", h.ListCreatorOrders)
	protected.POST("/creator-orders", h.CreateCreatorOrder)
	protected.GET("/creator-deliverables", h.ListCreatorDeliverables)
	protected.POST("/creator-orders/:orderId/deliverables", h.SubmitCreatorDeliverable)
	protected.POST("/creator-deliverables/:deliverableId/review", h.ReviewCreatorDeliverable)
	protected.POST("/creator-deliverables/:deliverableId/publication-proof", h.RecordCreatorPublicationProof)
	protected.GET("/creator-settlements", h.ListCreatorSettlements)
	protected.GET("/creator-compliance-evidence", h.ListCreatorComplianceEvidence)
	protected.GET("/brand-assets", h.ListBrandAssets)
	protected.POST("/brand-assets", h.CreateBrandAsset)
	protected.GET("/brand-assets/:assetId", h.GetBrandAsset)
	protected.PUT("/brand-assets/:assetId", h.UpdateBrandAsset)
	protected.DELETE("/brand-assets/:assetId", h.ArchiveBrandAsset)
	protected.GET("/brand-guardrails", h.ListBrandGuardrails)
	protected.POST("/brand-guardrails", h.CreateBrandGuardrail)
	protected.GET("/approval-workflows", h.ListApprovalWorkflows)
	protected.POST("/approval-workflows", h.CreateApprovalWorkflow)
	protected.GET("/approval-tasks", h.ListApprovalTasks)
	protected.POST("/approval-tasks/:taskId/process", h.ProcessApprovalTask)
	protected.GET("/compliance-checks", h.ListComplianceChecks)
	protected.POST("/compliance-checks", h.SubmitComplianceCheck)
	protected.GET("/agency-client-relations", h.ListAgencyClientRelations)
	protected.POST("/agency-client-relations", h.CreateAgencyClientRelation)
	protected.GET("/report-packages", h.ListReportPackages)
	protected.POST("/report-packages/generate", h.GenerateReportPackage)
	protected.GET("/strategy-recommendations", h.ListStrategyRecommendations)

	admin := protected.Group("/admin")
	admin.Use(h.requirePlatformAdmin())
	admin.GET("/overview", h.AdminOverview)
	admin.GET("/users", h.AdminListUsers)
	admin.PUT("/users/:userId/subscription", h.AdminUpdateUserSubscription)
	admin.GET("/workspaces", h.AdminListWorkspaces)
	admin.GET("/workspace-members", h.AdminListWorkspaceMembers)
	admin.GET("/platform-knowledge-bases", h.AdminListPlatformKnowledgeBases)
	admin.POST("/platform-knowledge-bases", h.AdminCreatePlatformKnowledgeBase)
	admin.PUT("/platform-knowledge-bases/:knowledgeBaseId", h.AdminUpdatePlatformKnowledgeBase)
	admin.GET("/platform-knowledge-items", h.AdminListPlatformKnowledgeItems)
	admin.POST("/platform-knowledge-items", h.AdminCreatePlatformKnowledgeItem)
	admin.PUT("/platform-knowledge-items/:knowledgeItemId", h.AdminUpdatePlatformKnowledgeItem)
	admin.GET("/skill-packages", h.AdminListSkillPackages)
	admin.POST("/skill-packages", h.AdminCreateSkillPackage)
	admin.PUT("/skill-packages/:packageId", h.AdminUpdateSkillPackage)
	admin.GET("/skill-packages/:packageId/versions", h.AdminListSkillPackageVersions)
	admin.GET("/skill-package-reviews", h.AdminListSkillPackageReviews)
	admin.GET("/skill-package-entitlements", h.AdminListSkillPackageEntitlements)
	admin.GET("/skill-package-usage", h.AdminListSkillPackageUsage)
	admin.GET("/skill-package-revenue", h.AdminListSkillPackageRevenue)
	admin.POST("/skill-packages/:packageId/versions/:versionId/submit", h.AdminSubmitSkillPackageVersion)
	admin.POST("/skill-packages/:packageId/versions/:versionId/review", h.AdminReviewSkillPackageVersion)
	admin.POST("/skill-packages/:packageId/versions/:versionId/publish", h.AdminPublishSkillPackageVersion)
	admin.GET("/media-platforms", h.AdminListMediaPlatforms)
	admin.POST("/media-platforms", h.AdminCreateMediaPlatform)
	admin.PUT("/media-platforms/:platformId", h.AdminUpdateMediaPlatform)
	admin.GET("/media-accounts", h.AdminListMediaAccounts)
	admin.GET("/ai-config", h.AdminGetAIConfig)
	admin.PUT("/ai-config", h.AdminUpdateAIConfig)
}

func (h *WorkspaceHandler) Login(c *gin.Context) {
	if !h.loadDatabaseSnapshot(c.Request.Context()) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database snapshot load failed"})
		return
	}

	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	email := strings.TrimSpace(strings.ToLower(req.Email))
	password := req.Password
	if h.db != nil && h.db.SQL() != nil {
		if email == "" || password == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "email and password are required"})
			return
		}

		dbCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		credentials, ok, err := h.db.UserCredentialsByEmail(dbCtx, email)
		cancel()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "user lookup failed"})
			return
		}
		if !ok || bcrypt.CompareHashAndPassword([]byte(credentials.PasswordHash), []byte(password)) != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
			return
		}

		token, err := h.createLoginSession(c.Request.Context(), credentials.User.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "login session was not created"})
			return
		}

		h.mu.RLock()
		workspaces := h.workspacesForUser(credentials.User.ID)
		h.mu.RUnlock()

		c.JSON(http.StatusOK, gin.H{
			"token":      token,
			"user":       credentials.User,
			"workspaces": workspaces,
		})
		return
	}

	userID, token := "usr_demo", "demo-token"
	if email == "" {
		email = "demo@geopress.local"
	}
	if password != "demo" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}
	switch email {
	case "demo@geopress.local":
	case "growth@geopress.local":
		userID = "usr_growth"
		token = "growth-token"
	default:
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}

	h.mu.RLock()
	user, _ := h.userByID(userID)
	workspaces := h.workspacesForUser(userID)
	h.mu.RUnlock()

	c.JSON(http.StatusOK, gin.H{
		"token":      token,
		"user":       user,
		"workspaces": workspaces,
	})
}

func (h *WorkspaceHandler) RegisterUser(c *gin.Context) {
	if !h.loadDatabaseSnapshot(c.Request.Context()) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database snapshot load failed"})
		return
	}

	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	name := strings.TrimSpace(req.Name)
	email := strings.TrimSpace(strings.ToLower(req.Email))
	password := req.Password
	workspaceName := strings.TrimSpace(req.WorkspaceName)
	if name == "" || email == "" || password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name, email and password are required"})
		return
	}
	if !registrationEmailPattern.MatchString(email) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email is invalid"})
		return
	}
	if len([]rune(password)) < registrationPasswordMinLength {
		c.JSON(http.StatusBadRequest, gin.H{"error": "password must be at least 8 characters"})
		return
	}
	if workspaceName == "" {
		workspaceName = fmt.Sprintf("%s 的个人工作区", name)
	}

	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		_, exists, err := h.db.UserCredentialsByEmail(dbCtx, email)
		cancel()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "user lookup failed"})
			return
		}
		if exists {
			c.JSON(http.StatusConflict, gin.H{"error": "email is already registered"})
			return
		}
	}

	userID, err := secureRandomID("usr")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "user id was not created"})
		return
	}
	workspaceID, err := secureRandomID("wks")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "workspace id was not created"})
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "password was not processed"})
		return
	}

	now := time.Now().UTC()
	user := model.User{
		ID:                        userID,
		Name:                      name,
		Email:                     email,
		IsPlatformAdmin:           false,
		SubscriptionTier:          model.SubscriptionTierFree,
		SubscriptionPlanID:        model.SubscriptionPlanFree,
		SubscriptionStatus:        model.SubscriptionStatusActive,
		SubscriptionCurrentPeriod: now.Format("2006-01"),
		OnboardingCompleted:       false,
		CreatedAt:                 now,
	}
	workspace := model.Workspace{
		ID:        workspaceID,
		Name:      workspaceName,
		Type:      model.WorkspacePersonal,
		Plan:      "Personal",
		Status:    "active",
		Industry:  "",
		Language:  "zh-CN",
		Tone:      "专业、清晰",
		CreatedAt: now,
	}
	member := model.WorkspaceMember{
		UserID:      user.ID,
		WorkspaceID: workspace.ID,
		Role:        "owner",
	}

	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		err = h.db.CreateRegisteredUser(dbCtx, user, string(passwordHash), workspace, member)
		cancel()
		if err != nil {
			log.Printf("user registration was not persisted: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "user was not registered"})
			return
		}
	} else {
		h.mu.Lock()
		if h.emailExistsLocked(email) {
			h.mu.Unlock()
			c.JSON(http.StatusConflict, gin.H{"error": "email is already registered"})
			return
		}
		h.users = append(h.users, user)
		h.workspaces = append(h.workspaces, workspace)
		h.members = append(h.members, member)
		h.mu.Unlock()
	}

	token, err := h.createLoginSession(c.Request.Context(), user.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "login session was not created"})
		return
	}
	if !h.loadDatabaseSnapshot(c.Request.Context()) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database snapshot load failed"})
		return
	}

	h.mu.RLock()
	responseUser, ok := h.userByID(user.ID)
	workspaces := h.workspacesForUser(user.ID)
	h.mu.RUnlock()
	if !ok {
		responseUser = user
		workspaces = []model.Workspace{workspace}
	}

	c.JSON(http.StatusCreated, gin.H{
		"token":      token,
		"user":       responseUser,
		"workspaces": workspaces,
	})
}

func (h *WorkspaceHandler) Me(c *gin.Context) {
	userID := middleware.CurrentUserID(c)

	h.mu.RLock()
	user, ok := h.userByID(userID)
	workspaces := h.workspacesForUser(userID)
	h.mu.RUnlock()

	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"user": user, "workspaces": workspaces})
}

func (h *WorkspaceHandler) ListWorkspaces(c *gin.Context) {
	userID := middleware.CurrentUserID(c)

	h.mu.RLock()
	workspaces := h.workspacesForUser(userID)
	h.mu.RUnlock()

	c.JSON(http.StatusOK, gin.H{"items": workspaces})
}

func (h *WorkspaceHandler) ListSubscriptionPlans(c *gin.Context) {
	h.mu.RLock()
	items := make([]model.SubscriptionPlan, 0, len(h.subscriptionPlans))
	for _, plan := range h.subscriptionPlans {
		if plan.Enabled {
			items = append(items, plan)
		}
	}
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) CompleteOnboarding(c *gin.Context) {
	userID := middleware.CurrentUserID(c)

	var req completeOnboardingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	workspaceID := strings.TrimSpace(req.WorkspaceID)
	if workspaceID == "" {
		workspaceID = middleware.CurrentWorkspaceID(c)
	}
	industry := strings.TrimSpace(req.Industry)
	tones := uniqueStrings(cleanKeywords(req.Tones))
	if industry == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "industry is required"})
		return
	}
	if len(tones) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one tone is required"})
		return
	}
	if len(tones) > 5 {
		tones = tones[:5]
	}

	planID := model.SubscriptionPlanID(strings.TrimSpace(req.SubscriptionPlanID))
	if req.SkipSubscription || planID == "" {
		planID = model.SubscriptionPlanFree
	}

	now := time.Now().UTC()
	h.mu.RLock()
	if !h.userCanAccessWorkspace(userID, workspaceID) {
		h.mu.RUnlock()
		c.JSON(http.StatusForbidden, gin.H{"error": "workspace access denied"})
		return
	}
	plan, planOK := h.subscriptionPlanByID(planID)
	user, userOK := h.userByID(userID)
	workspace, workspaceOK := h.workspaceByID(workspaceID)
	h.mu.RUnlock()
	if !userOK {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}
	if !workspaceOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "workspace not found"})
		return
	}
	if !planOK || !plan.Enabled {
		c.JSON(http.StatusBadRequest, gin.H{"error": "subscription plan is invalid"})
		return
	}

	workspace.Industry = industry
	workspace.Tone = strings.Join(tones, "、")
	user.SubscriptionTier = plan.Tier
	user.SubscriptionPlanID = plan.ID
	user.SubscriptionStatus = model.SubscriptionStatusActive
	user.MonthlyTokenBudgetCents = plan.MonthlyTokenBudgetCents
	user.SubscriptionCurrentPeriod = now.Format("2006-01")
	user.OnboardingCompleted = true
	user.OnboardingCompletedAt = &now
	if plan.ID == model.SubscriptionPlanVIP && user.SubscriptionExpiresAt == nil {
		expiresAt := now.AddDate(0, 1, 0)
		user.SubscriptionExpiresAt = &expiresAt
	}
	if plan.ID == model.SubscriptionPlanFree {
		user.SubscriptionExpiresAt = nil
	}

	if err := h.completeUserOnboarding(c.Request.Context(), user, workspace); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "onboarding was not persisted"})
		return
	}

	h.mu.Lock()
	for index := range h.users {
		if h.users[index].ID == user.ID {
			h.users[index] = user
			break
		}
	}
	for index := range h.workspaces {
		if h.workspaces[index].ID == workspace.ID {
			h.workspaces[index] = workspace
			break
		}
	}
	h.mu.Unlock()

	c.JSON(http.StatusOK, gin.H{
		"user":      user,
		"workspace": workspace,
	})
}

func (h *WorkspaceHandler) Overview(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	h.mu.RLock()
	knowledgeBases := filterByWorkspace(h.knowledgeBases, workspaceID, func(item model.KnowledgeBase) string { return item.WorkspaceID })
	knowledgeBases = filterActiveKnowledgeBases(knowledgeBases)
	accounts := filterByWorkspace(h.accounts, workspaceID, func(item model.MediaAccount) string { return item.WorkspaceID })
	contents := filterByWorkspace(h.contents, workspaceID, func(item model.Content) string { return item.WorkspaceID })
	schedules := filterByWorkspace(h.schedules, workspaceID, func(item model.PublishSchedule) string { return item.WorkspaceID })
	jobs := filterByWorkspace(h.jobs, workspaceID, func(item model.PublishJob) string { return item.WorkspaceID })
	h.mu.RUnlock()

	c.JSON(http.StatusOK, gin.H{
		"workspaceId":        workspaceID,
		"knowledgeBaseCount": len(knowledgeBases),
		"mediaAccountCount":  len(accounts),
		"contentCount":       len(contents),
		"scheduleCount":      len(schedules),
		"publishJobCount":    len(jobs),
		"draftCount":         countContents(contents, model.ContentDraft),
		"queuedJobs":         countJobs(jobs, model.PublishJobQueued),
		"failedJobs":         countJobs(jobs, model.PublishJobFailed),
	})
}

func (h *WorkspaceHandler) ListKnowledgeBases(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	h.mu.RLock()
	items := filterByWorkspace(h.knowledgeBases, workspaceID, func(item model.KnowledgeBase) string { return item.WorkspaceID })
	items = filterActiveKnowledgeBases(items)
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) CreateKnowledgeBase(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	var req createKnowledgeBaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	now := time.Now().UTC()
	item := model.KnowledgeBase{
		ID:          fmt.Sprintf("kb_%d", now.UnixNano()),
		WorkspaceID: workspaceID,
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		Status:      "active",
		ItemCount:   0,
		UpdatedAt:   now,
	}

	if err := h.saveKnowledgeBase(c.Request.Context(), item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "knowledge base was not persisted"})
		return
	}

	h.mu.Lock()
	h.knowledgeBases = append([]model.KnowledgeBase{item}, h.knowledgeBases...)
	h.mu.Unlock()
	c.JSON(http.StatusCreated, item)
}

func (h *WorkspaceHandler) TrashKnowledgeBase(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	baseID := strings.TrimSpace(c.Param("baseId"))
	if baseID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "baseId is required"})
		return
	}

	now := time.Now().UTC()
	expiresAt := now.Add(30 * 24 * time.Hour)
	h.mu.RLock()
	base, found := h.knowledgeBaseByIDLocked(workspaceID, baseID)
	h.mu.RUnlock()
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "knowledge base not found"})
		return
	}
	if isKnowledgeBaseTrashed(base) {
		c.JSON(http.StatusOK, base)
		return
	}

	if err := h.trashKnowledgeBase(c.Request.Context(), workspaceID, baseID, now, expiresAt); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "knowledge base was not moved to trash"})
		return
	}

	base.Status = "trashed"
	base.DeletedAt = &now
	base.DeleteExpiresAt = &expiresAt
	base.UpdatedAt = now
	h.mu.Lock()
	h.replaceKnowledgeBaseLocked(base)
	h.mu.Unlock()
	c.JSON(http.StatusOK, base)
}

func (h *WorkspaceHandler) RestoreKnowledgeBase(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	baseID := strings.TrimSpace(c.Param("baseId"))
	if baseID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "baseId is required"})
		return
	}

	now := time.Now().UTC()
	h.mu.RLock()
	base, found := h.knowledgeBaseByIDLocked(workspaceID, baseID)
	h.mu.RUnlock()
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "knowledge base not found"})
		return
	}

	if err := h.restoreKnowledgeBase(c.Request.Context(), workspaceID, baseID, now); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "knowledge base was not restored"})
		return
	}

	base.Status = "active"
	base.DeletedAt = nil
	base.DeleteExpiresAt = nil
	base.UpdatedAt = now
	h.mu.Lock()
	h.replaceKnowledgeBaseLocked(base)
	h.mu.Unlock()
	c.JSON(http.StatusOK, base)
}

func (h *WorkspaceHandler) DeleteKnowledgeBase(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	baseID := strings.TrimSpace(c.Param("baseId"))
	if baseID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "baseId is required"})
		return
	}

	h.mu.RLock()
	_, found := h.knowledgeBaseByIDLocked(workspaceID, baseID)
	h.mu.RUnlock()
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "knowledge base not found"})
		return
	}
	if err := h.deleteKnowledgeBase(c.Request.Context(), workspaceID, baseID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "knowledge base was not deleted"})
		return
	}

	h.mu.Lock()
	h.removeKnowledgeBaseLocked(workspaceID, baseID)
	for index := range h.knowledgeAssets {
		if h.knowledgeAssets[index].WorkspaceID == workspaceID {
			h.knowledgeAssets[index].KnowledgeBaseIDs = removeString(h.knowledgeAssets[index].KnowledgeBaseIDs, baseID)
		}
	}
	for index := range h.knowledgeChunks {
		if h.knowledgeChunks[index].WorkspaceID == workspaceID {
			h.knowledgeChunks[index].KnowledgeBaseIDs = removeString(h.knowledgeChunks[index].KnowledgeBaseIDs, baseID)
		}
	}
	h.recountKnowledgeBaseItemsLocked(workspaceID)
	h.mu.Unlock()

	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (h *WorkspaceHandler) ListKnowledgeTrash(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	h.purgeExpiredKnowledgeTrash(c.Request.Context())

	h.mu.RLock()
	bases := filterByWorkspace(h.knowledgeBases, workspaceID, func(item model.KnowledgeBase) string { return item.WorkspaceID })
	bases = filterTrashedKnowledgeBases(bases)
	assets := filterByWorkspace(h.knowledgeAssets, workspaceID, func(item model.KnowledgeAsset) string { return item.WorkspaceID })
	assets = filterTrashedKnowledgeAssets(assets)
	h.mu.RUnlock()

	c.JSON(http.StatusOK, gin.H{
		"knowledgeBases":  bases,
		"knowledgeAssets": assets,
	})
}

func (h *WorkspaceHandler) PurgeKnowledgeTrash(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	baseCount, assetCount := h.purgeExpiredKnowledgeTrash(c.Request.Context())

	h.mu.Lock()
	h.removeExpiredKnowledgeTrashLocked(workspaceID, time.Now().UTC())
	h.recountKnowledgeBaseItemsLocked(workspaceID)
	h.mu.Unlock()

	c.JSON(http.StatusOK, gin.H{
		"knowledgeBaseCount":  baseCount,
		"knowledgeAssetCount": assetCount,
	})
}

func (h *WorkspaceHandler) ListMediaPlatforms(c *gin.Context) {
	h.mu.RLock()
	items := append([]model.MediaPlatform(nil), h.platforms...)
	h.mu.RUnlock()
	for index := range items {
		items[index].EnsureCapabilities()
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) ListMediaAccounts(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	h.mu.RLock()
	items := filterByWorkspace(h.accounts, workspaceID, func(item model.MediaAccount) string { return item.WorkspaceID })
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) CreateMediaAccount(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	var req createMediaAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	name := strings.TrimSpace(req.Name)
	platformID := strings.TrimSpace(req.PlatformID)
	if name == "" || platformID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name and platformId are required"})
		return
	}

	now := time.Now().UTC()
	h.mu.RLock()
	platform, platformOK := h.mediaPlatformByID(platformID)
	h.mu.RUnlock()
	if !platformOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "media platform not found"})
		return
	}
	if !platform.Enabled {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media platform is not enabled"})
		return
	}
	platform.EnsureCapabilities()

	phoneNumber, phoneOK := cleanPhoneNumber(req.PhoneNumber)
	if !phoneOK {
		c.JSON(http.StatusBadRequest, gin.H{"error": "phoneNumber is invalid"})
		return
	}

	connectMethodID := strings.TrimSpace(req.ConnectMethodID)
	if connectMethodID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "connectMethodId is required"})
		return
	}
	connectMethod, methodOK := domain.ConnectMethodByID(platform.Capabilities.ConnectMethods, connectMethodID)
	if !methodOK {
		c.JSON(http.StatusBadRequest, gin.H{"error": "connect method is not supported by this media platform"})
		return
	}
	loginMethod := domain.LoginMethodForConnectMethod(connectMethod)
	for _, field := range connectMethod.RequiredFields {
		if field == "phoneNumber" && phoneNumber == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "phoneNumber is required for this connect method"})
			return
		}
	}
	if loginMethod == "phone" && phoneNumber == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "phoneNumber is required for phone login"})
		return
	}

	credentialMeta := map[string]string{
		"connectMethodId":   connectMethod.ID,
		"connectMethodType": string(connectMethod.Type),
		"connectMethodMode": string(connectMethod.Mode),
	}
	if loginMethod == "phone" && phoneNumber != "" {
		credentialMeta["phoneNumber"] = phoneNumber
	}
	status := "connected"
	if loginMethod == "phone" || loginMethod == "qr" || loginMethod == "api" {
		status = "pending_login"
	}

	account := model.MediaAccount{
		ID:                  fmt.Sprintf("acc_%d", now.UnixNano()),
		WorkspaceID:         workspaceID,
		PlatformID:          platformID,
		Name:                name,
		ExternalID:          strings.TrimSpace(req.ExternalID),
		ConnectMethodID:     connectMethod.ID,
		LoginMethod:         loginMethod,
		CredentialMeta:      credentialMeta,
		Status:              status,
		AccountGroup:        strings.TrimSpace(req.AccountGroup),
		OwnershipType:       defaultString(strings.TrimSpace(req.OwnershipType), "owned"),
		OperatingRole:       defaultString(strings.TrimSpace(req.OperatingRole), "primary"),
		Persona:             strings.TrimSpace(req.Persona),
		Positioning:         strings.TrimSpace(req.Positioning),
		TargetAudience:      strings.TrimSpace(req.TargetAudience),
		ContentCategories:   uniqueStrings(cleanKeywords(req.ContentCategories)),
		HealthStatus:        mediaAccountHealthFromStatus(status),
		HealthNotes:         strings.TrimSpace(req.HealthNotes),
		AuthorizationScopes: uniqueStrings(cleanKeywords(req.AuthorizationScopes)),
		SyncEnabled:         req.SyncEnabled,
		LastSyncStatus:      "never_synced",
		MatrixMetadata:      nonNilMap(req.MatrixMetadata),
		LastCheckedAt:       now,
	}

	if err := h.saveMediaAccount(c.Request.Context(), account); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media account was not persisted"})
		return
	}

	h.mu.Lock()
	h.accounts = append([]model.MediaAccount{account}, h.accounts...)
	h.mu.Unlock()
	c.JSON(http.StatusCreated, account)
}

func (h *WorkspaceHandler) DeleteMediaAccount(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	accountID := strings.TrimSpace(c.Param("accountId"))
	if accountID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "accountId is required"})
		return
	}

	h.mu.RLock()
	_, accountOK := h.mediaAccountByID(workspaceID, accountID)
	h.mu.RUnlock()
	if !accountOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}

	blockers, err := h.mediaAccountDeleteBlockers(c.Request.Context(), workspaceID, accountID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media account delete references could not be checked"})
		return
	}
	if len(blockers) > 0 {
		c.JSON(http.StatusConflict, gin.H{
			"error":    fmt.Sprintf("media account has linked publishing records: %s", strings.Join(blockers, ", ")),
			"blockers": blockers,
		})
		return
	}

	deleted, err := h.deleteMediaAccount(c.Request.Context(), workspaceID, accountID)
	if err != nil {
		if errors.Is(err, database.ErrMediaAccountDeleteBlocked) {
			c.JSON(http.StatusConflict, gin.H{"error": "media account has linked publishing records"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media account was not deleted"})
		return
	}
	if !deleted {
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}

	h.mu.Lock()
	filtered := h.accounts[:0]
	for _, account := range h.accounts {
		if account.WorkspaceID == workspaceID && account.ID == accountID {
			continue
		}
		filtered = append(filtered, account)
	}
	h.accounts = filtered
	h.mu.Unlock()
	c.Status(http.StatusNoContent)
}

func (h *WorkspaceHandler) StartMediaAccountBrowserLogin(c *gin.Context) {
	h.startMediaAccountBrowserLogin(c)
}

func (h *WorkspaceHandler) CompleteMediaAccountBrowserLogin(c *gin.Context) {
	h.completeMediaAccountBrowserLogin(c)
}

func (h *WorkspaceHandler) startMediaAccountBrowserLogin(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	accountID := strings.TrimSpace(c.Param("accountId"))
	if accountID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "account id is required"})
		return
	}

	var req startMediaAccountBrowserLoginRequest
	_ = c.ShouldBindJSON(&req)

	unlock := h.lockInteractiveLoginStart(workspaceID, accountID)
	defer unlock()

	now := time.Now().UTC()
	profileDir := browserProfilePath(workspaceID, accountID)
	stateFile := browserplatform.BrowserLoginStateFile(profileDir)
	leaseFile := browserplatform.BrowserLoginLeaseFile(profileDir)

	h.mu.RLock()
	account, accountOK := h.mediaAccountByID(workspaceID, accountID)
	if !accountOK {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	platform, platformOK := h.mediaPlatformByID(account.PlatformID)
	h.mu.RUnlock()

	if !platformOK {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media account does not support browser login"})
		return
	}
	if account.LoginMethod != "qr" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media account login method is not qr"})
		return
	}
	authStrategy, strategyOK := h.mediaAuthStrategyRegistry().Resolve(platform, account)
	if !strategyOK || !authStrategy.SupportsBrowserLogin() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media account does not support browser login"})
		return
	}
	expiresAt := loginSessionExpiresAt(now, authStrategy)

	if session, sessionOK, err := h.latestMediaAccountLoginSession(c.Request.Context(), workspaceID, accountID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media account login session lookup failed"})
		return
	} else if sessionOK && session.Status == "active" && now.Before(session.ExpiresAt) {
		if loginResult, stateOK, err := xiaohongshu.ReadBrowserLoginStartState(session.StateFile, session.ProfileDir); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "media account login state lookup failed"})
			return
		} else if stateOK && browserLoginStartStateReusable(loginResult, now) {
			renewedSession, err := h.renewMediaAccountLoginSession(c.Request.Context(), account, session, authStrategy, now)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "media account login session renewal failed"})
				return
			}
			session = renewedSession
			if loginResult.SessionID == "" {
				loginResult.SessionID = session.ID
			}
			if loginResult.LoginURL == "" {
				loginResult.LoginURL = session.LoginURL
			}
			if loginResult.PageURL == "" {
				loginResult.PageURL = session.LoginURL
			}
			if loginResult.ProfileDir == "" {
				loginResult.ProfileDir = session.ProfileDir
			}
			if loginResult.StateFile == "" {
				loginResult.StateFile = session.StateFile
			}
			h.respondMediaAccountBrowserLoginStarted(c, account, authStrategy, session.ExpiresAt, loginResult, true, true)
			return
		}
	}

	sessionID := fmt.Sprintf("%s_login_%d", strings.ReplaceAll(platform.Type, "-", "_"), now.UnixNano())
	runtimeBinding, err := browseridentity.FromAccount(workspaceID, account)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	loginResult, err := authStrategy.StartBrowserLogin(c.Request.Context(), xiaohongshu.BrowserLoginStartRequest{
		WorkspaceID:    workspaceID,
		AccountID:      accountID,
		SessionID:      sessionID,
		ProfileDir:     profileDir,
		StateFile:      stateFile,
		LeaseFile:      leaseFile,
		RuntimeBinding: runtimeBinding,
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	var updated model.MediaAccount
	h.mu.Lock()
	for index := range h.accounts {
		if h.accounts[index].WorkspaceID != workspaceID || h.accounts[index].ID != accountID {
			continue
		}
		account := &h.accounts[index]
		if account.CredentialMeta == nil {
			account.CredentialMeta = map[string]string{}
		}

		account.CredentialMeta["qrLoginStartedAt"] = loginResult.StartedAt.Format(time.RFC3339)
		account.CredentialMeta["authorizationStrategy"] = string(authStrategy.Kind())
		account.CredentialMeta["browserSessionMode"] = "playwright_persistent_context"
		account.CredentialMeta["browserProfile"] = loginResult.ProfileDir
		account.CredentialMeta["browserLoginUrl"] = loginResult.LoginURL
		account.CredentialMeta["browserLoginStateFile"] = loginResult.StateFile
		account.CredentialMeta["browserLoginLeaseFile"] = firstNonEmptyString(loginResult.LeaseFile, browserplatform.BrowserLoginLeaseFile(loginResult.ProfileDir))
		account.CredentialMeta["loginSessionId"] = loginResult.SessionID
		account.CredentialMeta["loginSessionCreatedAt"] = now.Format(time.RFC3339)
		account.CredentialMeta["loginSessionExpiresAt"] = expiresAt.Format(time.RFC3339)
		account.Status = "qr_waiting"
		if loginResult.AlreadyLoggedIn {
			account.Status = "connected"
			account.CredentialMeta["qrLoginCompletedAt"] = loginResult.StartedAt.Format(time.RFC3339)
		}
		account.HealthStatus = mediaAccountHealthFromStatus(account.Status)
		account.LastCheckedAt = now
		updated = *account
		break
	}
	h.mu.Unlock()
	if updated.ID == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	if err := h.saveMediaAccount(c.Request.Context(), updated); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media account login state was not persisted"})
		return
	}
	if err := h.saveMediaAccountLoginSession(c.Request.Context(), model.MediaAccountLoginSession{
		ID:          loginResult.SessionID,
		WorkspaceID: workspaceID,
		AccountID:   accountID,
		Platform:    platform.Type,
		ProfileDir:  loginResult.ProfileDir,
		LoginURL:    loginResult.LoginURL,
		StateFile:   loginResult.StateFile,
		Status:      "active",
		ExpiresAt:   expiresAt,
		CreatedAt:   now,
		UpdatedAt:   now,
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media account login session was not persisted"})
		return
	}
	if err := writeMediaAccountLoginLease(firstNonEmptyString(loginResult.LeaseFile, browserplatform.BrowserLoginLeaseFile(loginResult.ProfileDir)), loginResult.SessionID, expiresAt, now); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media account login lease was not persisted"})
		return
	}

	h.respondMediaAccountBrowserLoginStarted(c, updated, authStrategy, expiresAt, loginResult, false, false)
}

func (h *WorkspaceHandler) completeMediaAccountBrowserLogin(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	accountID := strings.TrimSpace(c.Param("accountId"))
	if accountID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "account id is required"})
		return
	}

	var req completeMediaAccountBrowserLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	sessionID := strings.TrimSpace(req.SessionID)
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sessionId is required"})
		return
	}

	now := time.Now().UTC()

	h.mu.RLock()
	account, accountOK := h.mediaAccountByID(workspaceID, accountID)
	if !accountOK {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	platform, platformOK := h.mediaPlatformByID(account.PlatformID)
	h.mu.RUnlock()

	if !platformOK {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media account does not support browser login"})
		return
	}
	authStrategy, strategyOK := h.mediaAuthStrategyRegistry().Resolve(platform, account)
	if !strategyOK || !authStrategy.SupportsBrowserLogin() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media account does not support browser login"})
		return
	}

	loginSession, sessionOK, err := h.latestMediaAccountLoginSession(c.Request.Context(), workspaceID, accountID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media account login session lookup failed"})
		return
	}
	if !sessionOK {
		c.JSON(http.StatusBadRequest, gin.H{"error": "qr login session was not started"})
		return
	}
	if now.After(loginSession.ExpiresAt) {
		_ = h.expireMediaAccountLoginSession(c.Request.Context(), loginSession.ID)
		c.JSON(http.StatusBadRequest, gin.H{"error": "qr login session expired"})
		return
	}
	if loginSession.ID != sessionID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "qr login session is invalid"})
		return
	}
	runtimeBinding, err := browseridentity.FromAccount(workspaceID, account)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	loginResult, err := authStrategy.CompleteBrowserLogin(c.Request.Context(), xiaohongshu.BrowserLoginCompleteRequest{
		WorkspaceID:    workspaceID,
		AccountID:      accountID,
		SessionID:      sessionID,
		ProfileDir:     loginSession.ProfileDir,
		LoginURL:       loginSession.LoginURL,
		StateFile:      loginSession.StateFile,
		RuntimeBinding: runtimeBinding,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var updated model.MediaAccount
	h.mu.Lock()
	for index := range h.accounts {
		account := &h.accounts[index]
		if account.WorkspaceID != workspaceID || account.ID != accountID {
			continue
		}
		if account.CredentialMeta == nil {
			account.CredentialMeta = map[string]string{}
		}

		account.CredentialMeta["qrLoginCompletedAt"] = loginResult.CompletedAt.Format(time.RFC3339)
		account.CredentialMeta["authorizationStrategy"] = string(authStrategy.Kind())
		account.CredentialMeta["browserSessionMode"] = "playwright_persistent_context"
		account.CredentialMeta["browserProfile"] = loginResult.ProfileDir
		account.CredentialMeta["browserLoginUrl"] = loginSession.LoginURL
		account.CredentialMeta["browserLoginStateFile"] = loginResult.StateFile
		account.CredentialMeta["loginSessionId"] = sessionID
		account.Status = "connected"
		account.HealthStatus = mediaAccountHealthFromStatus(account.Status)
		account.LastCheckedAt = now
		updated = *account
		break
	}
	h.mu.Unlock()

	if updated.ID == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	if err := h.saveMediaAccount(c.Request.Context(), updated); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media account login state was not persisted"})
		return
	}
	if err := h.completeMediaAccountLoginSession(c.Request.Context(), loginSession.ID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media account login session was not finalized"})
		return
	}

	c.JSON(http.StatusOK, updated)
}

func (h *WorkspaceHandler) respondMediaAccountBrowserLoginStarted(c *gin.Context, account model.MediaAccount, strategy mediaAuthStrategy, expiresAt time.Time, result xiaohongshu.BrowserLoginStartResult, reused bool, renewed bool) {
	c.JSON(http.StatusOK, gin.H{
		"account":          account,
		"expiresAt":        expiresAt,
		"mode":             "playwright_persistent_context",
		"strategy":         strategy.Kind(),
		"qrScreenshotData": result.QRScreenshotData,
		"qrLoginUrl":       result.PageURL,
		"sessionId":        result.SessionID,
		"browserProfile":   result.ProfileDir,
		"stateFile":        result.StateFile,
		"reused":           reused,
		"renewed":          renewed,
	})
}

func browserLoginStartStateReusable(result xiaohongshu.BrowserLoginStartResult, now time.Time) bool {
	if result.TimedOut {
		return false
	}
	if !result.AlreadyLoggedIn && result.QRScreenshotData == "" {
		return false
	}
	if result.LastCheckedAt.IsZero() {
		return true
	}
	return now.Sub(result.LastCheckedAt) <= loginSessionHeartbeatStaleAfter
}

func (h *WorkspaceHandler) ListContents(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	h.mu.RLock()
	items := filterByWorkspace(h.contents, workspaceID, func(item model.Content) string { return item.WorkspaceID })
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) CreateContent(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	var req createContentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title is required"})
		return
	}
	attributedAccountID := strings.TrimSpace(req.AttributedMediaAccountID)
	if attributedAccountID != "" {
		h.mu.RLock()
		accountOK := hasMediaAccount(h.accounts, workspaceID, attributedAccountID)
		h.mu.RUnlock()
		if !accountOK {
			c.JSON(http.StatusNotFound, gin.H{"error": "attributed media account not found"})
			return
		}
	}

	now := time.Now().UTC()
	content := model.Content{
		ID:                       fmt.Sprintf("cnt_%d", now.UnixNano()),
		WorkspaceID:              workspaceID,
		KnowledgeBaseID:          strings.TrimSpace(req.KnowledgeBaseID),
		AttributedMediaAccountID: attributedAccountID,
		Title:                    title,
		Summary:                  strings.TrimSpace(req.Summary),
		Body:                     strings.TrimSpace(req.Body),
		Keywords:                 cleanKeywords(req.Keywords),
		Status:                   model.ContentDraft,
		Author:                   defaultString(strings.TrimSpace(req.Author), "Current User"),
		Source:                   "manual",
		AttributionMetadata:      contentAttributionMetadata(nonNilMap(req.AttributionMetadata), attributedAccountID, "manual_create", now),
		UpdatedAt:                now,
	}

	if err := h.saveContent(c.Request.Context(), content); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "content was not persisted"})
		return
	}

	h.mu.Lock()
	h.contents = append([]model.Content{content}, h.contents...)
	h.mu.Unlock()
	c.JSON(http.StatusCreated, content)
}

func (h *WorkspaceHandler) GenerateContent(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)

	var req generateContentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	result, generationErr := h.generateContentFromInput(c.Request.Context(), workspaceID, userID, contentGenerationInput{
		Keywords:                 req.Keywords,
		KeywordPrompt:            req.KeywordPrompt,
		ContentType:              req.ContentType,
		KnowledgeBaseID:          req.KnowledgeBaseID,
		KnowledgeBaseIDs:         effectiveGenerateKnowledgeBaseIDs(req),
		PublishFormatID:          req.PublishFormatID,
		PlatformID:               req.PlatformID,
		MediaAccountID:           req.MediaAccountID,
		SkillPackageVersionID:    req.SkillPackageVersionID,
		KnowledgeScopeMode:       req.KnowledgeScope.Mode,
		UsePerformanceInsights:   req.UsePerformanceInsights,
		TrackPerformanceInsights: true,
	})
	if generationErr != nil {
		c.JSON(generationErr.status, gin.H{"error": generationErr.message})
		return
	}

	c.JSON(http.StatusCreated, generateContentResponse{Content: result.Content, Trace: result.Trace})
}

func (h *WorkspaceHandler) CreateContentGenerationRun(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idempotencyKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key header is required"})
		return
	}
	if len(idempotencyKey) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key header is too long"})
		return
	}

	var req generateContentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	if len(cleanKeywords(req.Keywords)) == 0 && len(extractKeywordsFromMarkdownPrompt(strings.TrimSpace(req.KeywordPrompt))) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one keyword is required"})
		return
	}
	requestSnapshot, err := json.Marshal(req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "generation request snapshot could not be created"})
		return
	}
	requestHash := fmt.Sprintf("%x", sha256.Sum256(requestSnapshot))

	now := time.Now().UTC()
	h.mu.RLock()
	user, userOK := h.userByID(userID)
	h.mu.RUnlock()
	if !userOK {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}
	// 接收任务时冻结有效订阅等级和流水线，排队期间的订阅过期或后台配置变更不再改变本次执行语义。
	executionPlan := h.aiConfig.GenerationPlanForUser(user, now)

	runID, err := secureRandomID("cgr")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "generation run could not be created"})
		return
	}
	acceptedTrace := generationTraceForPlan(executionPlan)
	acceptedTrace.Performance = initialGenerationPerformanceInsights(req.UsePerformanceInsights, req.PlatformID, req.PublishFormatID, req.MediaAccountID, req.SkillPackageVersionID, now)
	accepted := contentGenerationRunResponse{
		RunID:     runID,
		Status:    contentGenerationRunQueued,
		Trace:     acceptedTrace,
		CreatedAt: now,
		UpdatedAt: now,
	}
	planSnapshot, err := json.Marshal(executionPlan)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "generation plan snapshot could not be created"})
		return
	}
	traceSnapshot, err := json.Marshal(accepted.Trace)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "generation trace snapshot could not be created"})
		return
	}
	persistedRun := model.ContentGenerationRun{
		ID:                    runID,
		WorkspaceID:           workspaceID,
		UserID:                userID,
		IdempotencyKey:        idempotencyKey,
		RequestHash:           requestHash,
		Status:                model.ContentGenerationRunQueued,
		RequestSnapshot:       requestSnapshot,
		ExecutionPlanSnapshot: planSnapshot,
		TraceSnapshot:         traceSnapshot,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	state := &contentGenerationRunState{
		workspaceID:    workspaceID,
		userID:         userID,
		idempotencyKey: idempotencyKey,
		requestHash:    requestHash,
		request:        req,
		executionPlan:  executionPlan,
		response:       accepted,
		events:         []contentGenerationRunEvent{},
		subscribers:    map[chan contentGenerationRunEvent]struct{}{},
	}
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()
		existing, created, conflict, err := h.db.CreateOrGetContentGenerationRun(dbCtx, persistedRun)
		if err != nil {
			log.Printf("create content generation run %s: %v", runID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "generation run could not be persisted"})
			return
		}
		if conflict {
			c.JSON(http.StatusConflict, gin.H{"error": "Idempotency-Key was already used with a different request"})
			return
		}
		if !created {
			c.Header("Idempotent-Replayed", "true")
			c.JSON(http.StatusAccepted, h.contentGenerationRunResponseFromModel(existing))
			return
		}
		h.contentGenerationRunMu.Lock()
		h.contentGenerationRuns[runID] = state
		h.contentGenerationRunMu.Unlock()
	} else {
		// 内存模式也在同一临界区完成查重和写入，测试并发语义与数据库唯一约束保持一致。
		h.contentGenerationRunMu.Lock()
		for _, existing := range h.contentGenerationRuns {
			if existing.workspaceID != workspaceID || existing.userID != userID || existing.idempotencyKey != idempotencyKey {
				continue
			}
			if existing.requestHash != requestHash {
				h.contentGenerationRunMu.Unlock()
				c.JSON(http.StatusConflict, gin.H{"error": "Idempotency-Key was already used with a different request"})
				return
			}
			response := existing.response
			h.contentGenerationRunMu.Unlock()
			c.Header("Idempotent-Replayed", "true")
			c.JSON(http.StatusAccepted, response)
			return
		}
		h.contentGenerationRuns[runID] = state
		h.contentGenerationRunMu.Unlock()
	}

	go h.executeContentGenerationRun(workspaceID, runID)

	c.JSON(http.StatusAccepted, accepted)
}

func (h *WorkspaceHandler) GetContentGenerationRun(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	runID := strings.TrimSpace(c.Param("runId"))

	response, found, err := h.contentGenerationRunSnapshot(c.Request.Context(), runID, workspaceID)
	if err != nil {
		log.Printf("load content generation run %s: %v", runID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "generation run could not be loaded"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "generation run not found"})
		return
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) StreamContentGenerationRunEvents(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	runID := strings.TrimSpace(c.Param("runId"))
	afterSequence, err := contentGenerationRunEventCursor(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	subscriber := make(chan contentGenerationRunEvent, 16)

	events, response, unsubscribe, found, err := h.subscribeContentGenerationRun(c.Request.Context(), runID, workspaceID, afterSequence, subscriber)
	if err != nil {
		log.Printf("subscribe content generation run %s: %v", runID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "generation run events could not be loaded"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "generation run not found"})
		return
	}
	defer unsubscribe()

	w := c.Writer
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)

	for _, event := range events {
		writeContentGenerationSSE(w, event)
		if flusher != nil {
			flusher.Flush()
		}
	}
	if isTerminalContentGenerationRunStatus(response.Status) {
		if response.LastEventSequence > afterSequence && (len(events) == 0 || !isTerminalContentGenerationEventType(events[len(events)-1].Type)) {
			writeContentGenerationSSE(w, terminalContentGenerationEvent(response))
		}
		if flusher != nil {
			flusher.Flush()
		}
		return
	}

	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": heartbeat\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		case event := <-subscriber:
			writeContentGenerationSSE(w, event)
			if flusher != nil {
				flusher.Flush()
			}
			if isTerminalContentGenerationEventType(event.Type) {
				return
			}
		}
	}
}

func (h *WorkspaceHandler) CancelContentGenerationRun(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	runID := strings.TrimSpace(c.Param("runId"))
	now := time.Now().UTC()
	event := contentGenerationRunEvent{
		EventID:   newContentGenerationEventID(),
		RunID:     runID,
		Type:      contentGenerationEventCanceled,
		Error:     "generation canceled by user",
		CreatedAt: now,
	}

	if h.db != nil && h.db.SQL() != nil {
		payload, err := json.Marshal(event)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "generation cancellation could not be created"})
			return
		}
		run, persistedEvent, transitioned, found, err := h.db.CancelContentGenerationRun(c.Request.Context(), workspaceID, runID, now, model.ContentGenerationRunEvent{
			ID:          event.EventID,
			WorkspaceID: workspaceID,
			RunID:       runID,
			Type:        event.Type,
			Payload:     payload,
			CreatedAt:   now,
		})
		if err != nil {
			log.Printf("cancel content generation run %s: %v", runID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "generation run could not be canceled"})
			return
		}
		if !found {
			c.JSON(http.StatusNotFound, gin.H{"error": "generation run not found"})
			return
		}
		response := h.contentGenerationRunResponseFromModel(run)
		var subscribers []chan contentGenerationRunEvent
		var cancel context.CancelFunc
		h.contentGenerationRunMu.Lock()
		if state, exists := h.contentGenerationRuns[runID]; exists && state.workspaceID == workspaceID {
			state.response = response
			if transitioned {
				event = contentGenerationRunEventFromModel(persistedEvent)
				state.events = append(state.events, event)
				subscribers = contentGenerationSubscribers(state.subscribers)
				cancel = h.contentGenerationRunCancels[runID]
			}
		}
		h.contentGenerationRunMu.Unlock()
		if transitioned {
			if cancel != nil {
				cancel()
			}
			notifyContentGenerationSubscribers(subscribers, event)
		}
		c.JSON(http.StatusOK, response)
		return
	}

	h.contentGenerationRunMu.Lock()
	state, found := h.contentGenerationRuns[runID]
	if !found || state.workspaceID != workspaceID {
		h.contentGenerationRunMu.Unlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "generation run not found"})
		return
	}
	if isTerminalContentGenerationRunStatus(state.response.Status) {
		response := state.response
		h.contentGenerationRunMu.Unlock()
		c.JSON(http.StatusOK, response)
		return
	}
	event.Sequence = nextContentGenerationEventSequence(state.events)
	state.response.Status = contentGenerationRunCanceled
	state.response.Error = event.Error
	state.response.LastEventSequence = event.Sequence
	state.response.UpdatedAt = now
	state.response.FinishedAt = &now
	state.events = append(state.events, event)
	response := state.response
	subscribers := contentGenerationSubscribers(state.subscribers)
	cancel := h.contentGenerationRunCancels[runID]
	h.contentGenerationRunMu.Unlock()
	if cancel != nil {
		cancel()
	}
	notifyContentGenerationSubscribers(subscribers, event)
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) executeContentGenerationRun(workspaceID string, runID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	h.contentGenerationRunMu.Lock()
	state, exists := h.contentGenerationRuns[runID]
	if !exists || state.workspaceID != workspaceID || isTerminalContentGenerationRunStatus(state.response.Status) {
		h.contentGenerationRunMu.Unlock()
		cancel()
		return
	}
	h.contentGenerationRunCancels[runID] = cancel
	h.contentGenerationRunMu.Unlock()
	defer func() {
		cancel()
		h.contentGenerationRunMu.Lock()
		delete(h.contentGenerationRunCancels, runID)
		h.contentGenerationRunMu.Unlock()
	}()
	defer func() {
		if recovered := recover(); recovered != nil {
			message := fmt.Sprintf("generation run panicked: %v", recovered)
			h.failContentGenerationRun(context.Background(), workspaceID, runID, message, nil)
			log.Printf("content generation run %s panicked: %v", runID, recovered)
		}
	}()

	state, ok, err := h.markContentGenerationRunRunning(ctx, workspaceID, runID)
	if err != nil {
		log.Printf("start content generation run %s: %v", runID, err)
		h.failContentGenerationRun(context.Background(), workspaceID, runID, "generation run could not be started", nil)
		return
	}
	if !ok {
		return
	}
	req := state.request
	result, generationErr := h.generateContentFromInput(ctx, state.workspaceID, state.userID, contentGenerationInput{
		Keywords:                 req.Keywords,
		KeywordPrompt:            req.KeywordPrompt,
		ContentType:              req.ContentType,
		KnowledgeBaseID:          req.KnowledgeBaseID,
		KnowledgeBaseIDs:         effectiveGenerateKnowledgeBaseIDs(req),
		PublishFormatID:          req.PublishFormatID,
		PlatformID:               req.PlatformID,
		MediaAccountID:           req.MediaAccountID,
		SkillPackageVersionID:    req.SkillPackageVersionID,
		KnowledgeScopeMode:       req.KnowledgeScope.Mode,
		UsePerformanceInsights:   req.UsePerformanceInsights,
		TrackPerformanceInsights: true,
		AttributionMetadata:      map[string]any{"generationRunId": runID},
		ExecutionPlan:            &state.executionPlan,
		TraceObserver: func(step ai.GenerationTraceStep) {
			if err := h.appendContentGenerationRunEvent(ctx, workspaceID, runID, contentGenerationRunEvent{
				EventID:   newContentGenerationEventID(),
				RunID:     runID,
				Type:      contentGenerationEventStep,
				Step:      &step,
				CreatedAt: time.Now().UTC(),
			}); err != nil {
				log.Printf("persist content generation event for run %s: %v", runID, err)
			}
		},
	})
	if generationErr != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		h.failContentGenerationRun(context.Background(), workspaceID, runID, generationErr.message, nil)
		return
	}
	if err := h.completeContentGenerationRun(context.Background(), workspaceID, runID, result); err != nil {
		log.Printf("complete content generation run %s: %v", runID, err)
		h.failContentGenerationRun(context.Background(), workspaceID, runID, "generation result could not be finalized", &result.Trace)
	}
}

func (h *WorkspaceHandler) markContentGenerationRunRunning(ctx context.Context, workspaceID string, runID string) (*contentGenerationRunState, bool, error) {
	now := time.Now().UTC()
	h.contentGenerationRunMu.Lock()
	defer h.contentGenerationRunMu.Unlock()
	state, ok := h.contentGenerationRuns[runID]
	if !ok || state.workspaceID != workspaceID || state.response.Status != contentGenerationRunQueued {
		return nil, false, nil
	}
	if h.db != nil && h.db.SQL() != nil {
		run, started, err := h.db.StartContentGenerationRun(ctx, workspaceID, runID, now)
		if err != nil || !started {
			return nil, started, err
		}
		state.response = h.contentGenerationRunResponseFromModel(run)
	} else {
		state.response.Status = contentGenerationRunRunning
		state.response.UpdatedAt = now
	}
	return state, true, nil
}

func (h *WorkspaceHandler) completeContentGenerationRun(ctx context.Context, workspaceID string, runID string, result contentGenerationResult) error {
	now := time.Now().UTC()
	h.contentGenerationRunMu.Lock()
	state, ok := h.contentGenerationRuns[runID]
	if !ok || state.workspaceID != workspaceID || isTerminalContentGenerationRunStatus(state.response.Status) {
		h.contentGenerationRunMu.Unlock()
		return nil
	}
	event := contentGenerationRunEvent{
		EventID:   newContentGenerationEventID(),
		RunID:     runID,
		Type:      contentGenerationEventDone,
		Trace:     &result.Trace,
		Content:   &result.Content,
		CreatedAt: now,
	}
	if h.db != nil && h.db.SQL() != nil {
		traceSnapshot, err := json.Marshal(result.Trace)
		if err != nil {
			h.contentGenerationRunMu.Unlock()
			return err
		}
		payload, err := json.Marshal(event)
		if err != nil {
			h.contentGenerationRunMu.Unlock()
			return err
		}
		persistedEvent, transitioned, err := h.db.FinishContentGenerationRun(ctx, model.ContentGenerationRun{
			ID:            runID,
			WorkspaceID:   workspaceID,
			Status:        model.ContentGenerationRunSucceeded,
			TraceSnapshot: traceSnapshot,
			ContentID:     result.Content.ID,
			FinishedAt:    &now,
			UpdatedAt:     now,
		}, model.ContentGenerationRunEvent{
			ID:          event.EventID,
			WorkspaceID: workspaceID,
			RunID:       runID,
			Type:        event.Type,
			Payload:     payload,
			CreatedAt:   now,
		})
		if err != nil {
			h.contentGenerationRunMu.Unlock()
			return err
		}
		if !transitioned {
			h.contentGenerationRunMu.Unlock()
			return nil
		}
		event.Sequence = persistedEvent.Sequence
	} else {
		event.Sequence = nextContentGenerationEventSequence(state.events)
	}
	state.response.Status = contentGenerationRunSucceeded
	state.response.Content = &result.Content
	state.response.Trace = result.Trace
	state.response.LastEventSequence = event.Sequence
	state.response.UpdatedAt = now
	state.response.FinishedAt = &now
	state.events = append(state.events, event)
	subscribers := contentGenerationSubscribers(state.subscribers)
	h.contentGenerationRunMu.Unlock()
	notifyContentGenerationSubscribers(subscribers, event)
	return nil
}

func (h *WorkspaceHandler) failContentGenerationRun(ctx context.Context, workspaceID string, runID string, message string, trace *ai.GenerationTrace) {
	now := time.Now().UTC()
	h.contentGenerationRunMu.Lock()
	state, ok := h.contentGenerationRuns[runID]
	if !ok || state.workspaceID != workspaceID || isTerminalContentGenerationRunStatus(state.response.Status) {
		h.contentGenerationRunMu.Unlock()
		return
	}
	nextTrace := state.response.Trace
	if trace != nil {
		nextTrace = *trace
	}
	event := contentGenerationRunEvent{
		EventID:   newContentGenerationEventID(),
		RunID:     runID,
		Type:      contentGenerationEventFailed,
		Trace:     trace,
		Error:     message,
		CreatedAt: now,
	}
	if h.db != nil && h.db.SQL() != nil {
		traceSnapshot, err := json.Marshal(nextTrace)
		if err != nil {
			h.contentGenerationRunMu.Unlock()
			log.Printf("marshal failed content generation trace %s: %v", runID, err)
			return
		}
		payload, err := json.Marshal(event)
		if err != nil {
			h.contentGenerationRunMu.Unlock()
			log.Printf("marshal failed content generation event %s: %v", runID, err)
			return
		}
		persistedEvent, transitioned, err := h.db.FinishContentGenerationRun(ctx, model.ContentGenerationRun{
			ID:            runID,
			WorkspaceID:   workspaceID,
			Status:        model.ContentGenerationRunFailed,
			TraceSnapshot: traceSnapshot,
			ErrorMessage:  message,
			FinishedAt:    &now,
			UpdatedAt:     now,
		}, model.ContentGenerationRunEvent{
			ID:          event.EventID,
			WorkspaceID: workspaceID,
			RunID:       runID,
			Type:        event.Type,
			Payload:     payload,
			CreatedAt:   now,
		})
		if err != nil || !transitioned {
			h.contentGenerationRunMu.Unlock()
			if err != nil {
				log.Printf("persist failed content generation run %s: %v", runID, err)
			}
			return
		}
		event.Sequence = persistedEvent.Sequence
	} else {
		event.Sequence = nextContentGenerationEventSequence(state.events)
	}
	state.response.Status = contentGenerationRunFailed
	state.response.Error = message
	state.response.Trace = nextTrace
	state.response.LastEventSequence = event.Sequence
	state.response.UpdatedAt = now
	state.response.FinishedAt = &now
	state.events = append(state.events, event)
	subscribers := contentGenerationSubscribers(state.subscribers)
	h.contentGenerationRunMu.Unlock()
	notifyContentGenerationSubscribers(subscribers, event)
}

func (h *WorkspaceHandler) appendContentGenerationRunEvent(ctx context.Context, workspaceID string, runID string, event contentGenerationRunEvent) error {
	h.contentGenerationRunMu.Lock()
	state, ok := h.contentGenerationRuns[runID]
	if !ok || state.workspaceID != workspaceID || isTerminalContentGenerationRunStatus(state.response.Status) {
		h.contentGenerationRunMu.Unlock()
		return nil
	}
	if event.EventID == "" {
		event.EventID = newContentGenerationEventID()
	}
	if event.RunID == "" {
		event.RunID = runID
	}
	if event.Type == "" {
		event.Type = contentGenerationEventStep
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	}
	nextTrace := state.response.Trace
	if event.Step != nil {
		nextTrace = upsertGenerationTraceStep(nextTrace, *event.Step)
		nextTrace.Warnings = collectTraceWarnings(nextTrace)
	}
	if h.db != nil && h.db.SQL() != nil {
		traceSnapshot, err := json.Marshal(nextTrace)
		if err != nil {
			h.contentGenerationRunMu.Unlock()
			return err
		}
		payload, err := json.Marshal(event)
		if err != nil {
			h.contentGenerationRunMu.Unlock()
			return err
		}
		persistedEvent, appended, err := h.db.AppendContentGenerationRunEvent(ctx, model.ContentGenerationRunEvent{
			ID:          event.EventID,
			WorkspaceID: workspaceID,
			RunID:       runID,
			Type:        event.Type,
			Payload:     payload,
			CreatedAt:   event.CreatedAt,
		}, traceSnapshot)
		if err != nil || !appended {
			h.contentGenerationRunMu.Unlock()
			return err
		}
		event.Sequence = persistedEvent.Sequence
	} else {
		event.Sequence = nextContentGenerationEventSequence(state.events)
	}
	state.response.Trace = nextTrace
	state.response.LastEventSequence = event.Sequence
	state.response.UpdatedAt = event.CreatedAt
	state.events = append(state.events, event)
	subscribers := contentGenerationSubscribers(state.subscribers)
	h.contentGenerationRunMu.Unlock()
	notifyContentGenerationSubscribers(subscribers, event)
	return nil
}

func (h *WorkspaceHandler) contentGenerationRunSnapshot(ctx context.Context, runID string, workspaceID string) (contentGenerationRunResponse, bool, error) {
	if h.db != nil && h.db.SQL() != nil {
		run, found, err := h.db.ContentGenerationRunByID(ctx, workspaceID, runID)
		if err != nil || !found {
			return contentGenerationRunResponse{}, found, err
		}
		return h.contentGenerationRunResponseFromModel(run), true, nil
	}
	h.contentGenerationRunMu.RLock()
	defer h.contentGenerationRunMu.RUnlock()
	state, ok := h.contentGenerationRuns[runID]
	if !ok || state.workspaceID != workspaceID {
		return contentGenerationRunResponse{}, false, nil
	}
	return state.response, true, nil
}

func (h *WorkspaceHandler) subscribeContentGenerationRun(ctx context.Context, runID string, workspaceID string, afterSequence int, subscriber chan contentGenerationRunEvent) ([]contentGenerationRunEvent, contentGenerationRunResponse, func(), bool, error) {
	h.contentGenerationRunMu.Lock()
	defer h.contentGenerationRunMu.Unlock()
	state, ok := h.contentGenerationRuns[runID]
	if h.db != nil && h.db.SQL() != nil {
		run, found, err := h.db.ContentGenerationRunByID(ctx, workspaceID, runID)
		if err != nil || !found {
			return nil, contentGenerationRunResponse{}, func() {}, found, err
		}
		persistedEvents, err := h.db.ContentGenerationRunEvents(ctx, workspaceID, runID, afterSequence)
		if err != nil {
			return nil, contentGenerationRunResponse{}, func() {}, false, err
		}
		response := h.contentGenerationRunResponseFromModel(run)
		events := make([]contentGenerationRunEvent, 0, len(persistedEvents))
		for _, persistedEvent := range persistedEvents {
			events = append(events, contentGenerationRunEventFromModel(persistedEvent))
		}
		if !ok {
			var req generateContentRequest
			var plan ai.GenerationExecutionPlan
			_ = json.Unmarshal(run.RequestSnapshot, &req)
			_ = json.Unmarshal(run.ExecutionPlanSnapshot, &plan)
			state = &contentGenerationRunState{
				workspaceID:    workspaceID,
				userID:         run.UserID,
				idempotencyKey: run.IdempotencyKey,
				requestHash:    run.RequestHash,
				request:        req,
				executionPlan:  plan,
				response:       response,
				events:         events,
				subscribers:    map[chan contentGenerationRunEvent]struct{}{},
			}
			h.contentGenerationRuns[runID] = state
			ok = true
		} else {
			state.response = response
			state.events = events
		}
	}
	if !ok || state.workspaceID != workspaceID {
		return nil, contentGenerationRunResponse{}, func() {}, false, nil
	}
	state.subscribers[subscriber] = struct{}{}
	events := make([]contentGenerationRunEvent, 0, len(state.events))
	for _, event := range state.events {
		if event.Sequence > afterSequence {
			events = append(events, event)
		}
	}
	response := state.response
	unsubscribe := func() {
		h.contentGenerationRunMu.Lock()
		if current, exists := h.contentGenerationRuns[runID]; exists {
			delete(current.subscribers, subscriber)
		}
		h.contentGenerationRunMu.Unlock()
	}
	return events, response, unsubscribe, true, nil
}

func (h *WorkspaceHandler) generateContentFromInput(ctx context.Context, workspaceID, userID string, input contentGenerationInput) (contentGenerationResult, *contentGenerationError) {
	keywords := cleanKeywords(input.Keywords)
	keywordPrompt := strings.TrimSpace(input.KeywordPrompt)
	if len(keywords) == 0 {
		keywords = extractKeywordsFromMarkdownPrompt(keywordPrompt)
	}
	if len(keywords) == 0 {
		return contentGenerationResult{}, &contentGenerationError{status: http.StatusBadRequest, message: "at least one keyword is required"}
	}

	now := time.Now().UTC()
	knowledgeScopeMode := normalizeKnowledgeScopeMode(input.KnowledgeScopeMode, input.KnowledgeBaseID, input.KnowledgeBaseIDs)
	knowledgeBaseIDs := generateKnowledgeBaseIDsForScope(knowledgeScopeMode, input.KnowledgeBaseID, input.KnowledgeBaseIDs)
	knowledgeRetrievalBaseIDs := knowledgeBaseIDs
	if knowledgeScopeMode == "none" {
		knowledgeRetrievalBaseIDs = nil
	}
	attributedAccountID := strings.TrimSpace(input.MediaAccountID)
	platformID := strings.TrimSpace(input.PlatformID)
	contentType, ok := ai.NormalizeContentType(publishFormatOrContentType(input.PublishFormatID, input.ContentType, ai.FormatGenericArticle))
	if !ok {
		return contentGenerationResult{}, &contentGenerationError{status: http.StatusBadRequest, message: "unsupported content type"}
	}
	skill := ai.SelectWritingSkill(contentType)
	publishFormat := ai.SelectPublishFormat(skill.ContentType)
	skillPackageVersionID := strings.TrimSpace(input.SkillPackageVersionID)
	var skillPackageContext ai.SkillPackageContext
	var selectedSkillPackage model.SkillPackage
	var selectedSkillPackageVersion model.SkillPackageVersion

	h.mu.RLock()
	user, userOK := h.userByID(userID)
	if !userOK {
		h.mu.RUnlock()
		return contentGenerationResult{}, &contentGenerationError{status: http.StatusUnauthorized, message: "user not found"}
	}
	if !h.hasKnowledgeBasesLocked(workspaceID, knowledgeBaseIDs) {
		h.mu.RUnlock()
		return contentGenerationResult{}, &contentGenerationError{status: http.StatusNotFound, message: "knowledge base not found"}
	}
	if attributedAccountID != "" {
		account, accountOK := h.mediaAccountByID(workspaceID, attributedAccountID)
		if !accountOK {
			h.mu.RUnlock()
			return contentGenerationResult{}, &contentGenerationError{status: http.StatusNotFound, message: "media account not found"}
		}
		if platformID == "" {
			platformID = account.PlatformID
		} else if platformID != account.PlatformID {
			h.mu.RUnlock()
			return contentGenerationResult{}, &contentGenerationError{status: http.StatusBadRequest, message: "media account does not belong to selected platform"}
		}
	}
	if platformID != "" {
		platform, platformOK := h.mediaPlatformByID(platformID)
		if !platformOK {
			h.mu.RUnlock()
			return contentGenerationResult{}, &contentGenerationError{status: http.StatusNotFound, message: "media platform not found"}
		}
		if !platform.Enabled {
			h.mu.RUnlock()
			return contentGenerationResult{}, &contentGenerationError{status: http.StatusBadRequest, message: "media platform is not enabled"}
		}
	}
	if skillPackageVersionID != "" {
		// 技能包会改变 AI 行为，所以只接受已发布版本且当前工作区拥有 active 权益；未授权请求直接拒绝，避免静默降级造成付费能力归因不清。
		version, versionOK := h.skillPackageVersionByIDLocked(skillPackageVersionID)
		if !versionOK || version.Status != model.SkillPackageVersionPublished {
			h.mu.RUnlock()
			return contentGenerationResult{}, &contentGenerationError{status: http.StatusForbidden, message: "skill package version is not available"}
		}
		entitlement, entitlementOK := h.activeSkillEntitlementLocked(workspaceID, skillPackageVersionID)
		if !entitlementOK {
			h.mu.RUnlock()
			return contentGenerationResult{}, &contentGenerationError{status: http.StatusForbidden, message: "skill package is not installed for this workspace"}
		}
		if entitlement.PackageID != version.PackageID {
			h.mu.RUnlock()
			return contentGenerationResult{}, &contentGenerationError{status: http.StatusForbidden, message: "skill package entitlement is invalid"}
		}
		contextValue, pkg, packageVersion, contextOK := h.skillPackageContextLocked(version.PackageID, version.ID)
		if !contextOK {
			h.mu.RUnlock()
			return contentGenerationResult{}, &contentGenerationError{status: http.StatusForbidden, message: "skill package is not available"}
		}
		skillPackageContext = contextValue
		selectedSkillPackage = pkg
		selectedSkillPackageVersion = packageVersion
	}
	workspace, _ := h.workspaceByID(workspaceID)
	h.mu.RUnlock()
	primaryKnowledgeBaseID := firstString(knowledgeBaseIDs)
	var chunks []ai.KnowledgeChunk
	var retrievalWarnings []string
	if knowledgeScopeMode == "none" {
		chunks = []ai.KnowledgeChunk{}
		retrievalWarnings = []string{"本次生成已设置为不使用知识库上下文。"}
	} else {
		chunks, retrievalWarnings = h.retrieveKnowledgeChunks(ctx, workspaceID, userID, knowledgeRetrievalBaseIDs, keywords, keywordPrompt, 8)
	}
	performanceContext := ai.PerformanceInsightContext{}
	if input.TrackPerformanceInsights {
		performanceContext = h.generationPerformanceInsights(
			ctx,
			workspaceID,
			input.UsePerformanceInsights,
			platformID,
			publishFormat.ID,
			attributedAccountID,
			skillPackageVersionID,
			knowledgeChunkIDs(chunks),
			now,
		)
	}

	// AI 行为边界：技能包只能在完成权益校验后作为系统侧补充合同注入，不能让租户请求直接覆盖发布格式、Schema 或事实边界。
	aiReq := ai.GenerateRequest{
		WorkspaceID:      workspaceID,
		UserID:           userID,
		KnowledgeBaseIDs: knowledgeRetrievalBaseIDs,
		ContentType:      skill.ContentType,
		Keywords:         keywords,
		KeywordPrompt:    keywordPrompt,
		Workspace: ai.WorkspaceContext{
			Name:     workspace.Name,
			Type:     workspace.Type,
			Industry: workspace.Industry,
			Language: workspace.Language,
			Tone:     workspace.Tone,
		},
		Skill:           skill,
		SkillPackage:    skillPackageContext,
		PublishFormat:   publishFormat,
		KnowledgeChunks: chunks,
		Campaign:        input.CampaignContext,
		Performance:     performanceContext,
	}

	provider := h.generationProvider()
	executionPlan := h.aiConfig.GenerationPlanForUser(user, now)
	if input.ExecutionPlan != nil {
		executionPlan = *input.ExecutionPlan
	}
	pipeline := executionPlan.Pipeline
	trace := ai.GenerationTrace{
		SubscriptionTier: string(executionPlan.SubscriptionTier),
		Pipeline:         pipeline,
		Steps:            []ai.GenerationTraceStep{},
		RetrievedIDs:     knowledgeChunkIDs(chunks),
		Performance:      performanceContext,
	}
	recordFailedGeneration := func(generationError error) {
		item := failedGenerationLog(now, workspaceID, userID, primaryKnowledgeBaseID, skillPackageVersionID, provider, skill, keywords, chunks, trace, generationError)
		item.AttributionMetadata = generationPerformanceAttribution(nonNilMap(input.AttributionMetadata), input.TrackPerformanceInsights, performanceContext)
		if errors.Is(ctx.Err(), context.Canceled) {
			item.Status = "canceled"
		}
		h.recordGeneration(context.WithoutCancel(ctx), item)
	}
	emitRuntimeStep := func(id, label, status, summary string, details []string, warnings []string) {
		if input.TraceObserver == nil {
			return
		}
		input.TraceObserver(generationTraceStep(id, label, status, summary, details, warnings))
	}
	emitRunningStep := func(id, label, summary string) {
		emitRuntimeStep(id, label, "running", summary, nil, nil)
	}
	addStep := func(id, label, status, summary string, details []string, warnings []string) {
		trace.AddStep(id, label, status, summary, details, warnings)
		if input.TraceObserver != nil && len(trace.Steps) > 0 {
			input.TraceObserver(trace.Steps[len(trace.Steps)-1])
		}
	}
	addStage := func(id, label string, stage ai.GenerationStageResponse) {
		addStep(id, label, "succeeded", stage.Summary, stage.Details, stage.Warnings)
	}
	var analysis ai.GenerationStageResponse
	var generationUsage ai.TokenUsage
	if pipeline.InputAnalysis {
		emitRunningStep(ai.GenerationStageInputAnalysis, "输入分析", "正在识别主题、受众、约束和输入边界。")
		stage, err := provider.AnalyzeGenerationInput(ctx, aiReq)
		if err != nil {
			addStep(ai.GenerationStageInputAnalysis, "输入分析", "failed", "输入分析失败", nil, []string{err.Error()})
			recordFailedGeneration(err)
			return contentGenerationResult{}, &contentGenerationError{status: http.StatusBadGateway, message: "content generation input analysis failed"}
		}
		analysis = stage
		generationUsage = addTokenUsage(generationUsage, stage.TokenUsage)
		addStage(ai.GenerationStageInputAnalysis, "输入分析", stage)
	} else {
		addStep(ai.GenerationStageInputAnalysis, "输入分析", "skipped", "当前订阅链路未启用独立输入分析。", nil, nil)
	}

	addStep(ai.GenerationStageRetrieval, "知识检索", "succeeded", fmt.Sprintf("已检索 %d 个知识片段。", len(chunks)), knowledgeTraceDetailsForScope(chunks, knowledgeScopeMode, knowledgeBaseIDs), append(warningsForRetrievedChunks(chunks), retrievalWarnings...))
	if input.TrackPerformanceInsights {
		step := performanceInsightTraceStep(performanceContext)
		trace.Steps = append(trace.Steps, step)
		if input.TraceObserver != nil {
			input.TraceObserver(step)
		}
	}

	if pipeline.ContentPlan {
		emitRunningStep(ai.GenerationStagePlan, "创作计划", "正在组织文章结构、发布格式和知识引用计划。")
		stage, err := provider.PlanGeneration(ctx, aiReq, analysis)
		if err != nil {
			addStep(ai.GenerationStagePlan, "创作计划", "failed", "创作计划失败", nil, []string{err.Error()})
			recordFailedGeneration(err)
			return contentGenerationResult{}, &contentGenerationError{status: http.StatusBadGateway, message: "content generation planning failed"}
		}
		generationUsage = addTokenUsage(generationUsage, stage.TokenUsage)
		addStage(ai.GenerationStagePlan, "创作计划", stage)
	} else {
		addStep(ai.GenerationStagePlan, "创作计划", "skipped", "当前订阅链路未启用独立创作计划。", nil, nil)
	}

	emitRunningStep(ai.GenerationStageDraft, "草稿生成", "正在生成可审校的结构化草稿。")
	response, err := provider.Generate(ctx, aiReq)
	if err != nil {
		addStep(ai.GenerationStageDraft, "草稿生成", "failed", "草稿生成失败", nil, []string{err.Error()})
		recordFailedGeneration(err)
		return contentGenerationResult{}, &contentGenerationError{status: http.StatusBadGateway, message: "content generation failed"}
	}
	generationUsage = addTokenUsage(generationUsage, response.TokenUsage)
	addStep(ai.GenerationStageDraft, "草稿生成", "succeeded", "已生成结构化草稿。", []string{
		"标题：" + strings.TrimSpace(response.Draft.Title),
		fmt.Sprintf("章节数：%d", len(response.Draft.Sections)),
		fmt.Sprintf("使用知识条目：%d 个", len(response.Draft.UsedKnowledgeIDs)),
	}, response.Draft.Warnings)

	if err := publishFormat.ValidateDraft(response.Draft); err != nil {
		addStep(ai.GenerationStageDraft, "草稿结构校验", "failed", "生成结果未通过结构校验。", nil, []string{err.Error()})
		recordFailedGeneration(err)
		return contentGenerationResult{}, &contentGenerationError{status: http.StatusBadGateway, message: "generated content is invalid"}
	}

	var quality ai.GenerationStageResponse
	if pipeline.QualityCheck {
		emitRunningStep(ai.GenerationStageQualityCheck, "质量检查", "正在检查事实边界、发布格式和人工复核提示。")
		stage, err := provider.CheckGeneratedDraft(ctx, aiReq, response.Draft)
		if err != nil {
			addStep(ai.GenerationStageQualityCheck, "质量检查", "failed", "质量检查失败", nil, []string{err.Error()})
			recordFailedGeneration(err)
			return contentGenerationResult{}, &contentGenerationError{status: http.StatusBadGateway, message: "content quality check failed"}
		}
		quality = stage
		generationUsage = addTokenUsage(generationUsage, stage.TokenUsage)
		addStage(ai.GenerationStageQualityCheck, "质量检查", stage)
	} else {
		addStep(ai.GenerationStageQualityCheck, "质量检查", "skipped", "当前订阅链路未启用独立质量检查。", nil, nil)
	}

	rewriteRounds := pipeline.RewriteRounds
	if !pipeline.QualityCheck {
		rewriteRounds = 0
	}
	for round := 0; round < rewriteRounds; round++ {
		emitRunningStep(ai.GenerationStageRewrite, "草稿重写", fmt.Sprintf("正在执行第 %d 轮草稿重写。", round+1))
		rewritten, err := provider.RewriteGeneratedDraft(ctx, aiReq, response.Draft, quality)
		if err != nil {
			addStep(ai.GenerationStageRewrite, "草稿重写", "failed", fmt.Sprintf("第 %d 轮重写失败。", round+1), nil, []string{err.Error()})
			recordFailedGeneration(err)
			return contentGenerationResult{}, &contentGenerationError{status: http.StatusBadGateway, message: "content rewrite failed"}
		}
		response = mergeGenerateResponses(response, rewritten)
		if err := publishFormat.ValidateDraft(response.Draft); err != nil {
			addStep(ai.GenerationStageRewrite, "草稿重写", "failed", fmt.Sprintf("第 %d 轮重写结果未通过发布格式校验。", round+1), nil, []string{err.Error()})
			recordFailedGeneration(err)
			return contentGenerationResult{}, &contentGenerationError{status: http.StatusBadGateway, message: "rewritten content is invalid"}
		}
		generationUsage = addTokenUsage(generationUsage, rewritten.TokenUsage)
		addStep(ai.GenerationStageRewrite, "草稿重写", "succeeded", fmt.Sprintf("已完成第 %d 轮草稿重写。", round+1), []string{
			"基于质量检查结果修正草稿。",
			"仍保持 draft 状态，等待人工审核。",
		}, response.Draft.Warnings)
	}
	if rewriteRounds == 0 {
		addStep(ai.GenerationStageRewrite, "草稿重写", "skipped", "当前订阅链路未启用自动重写。", nil, nil)
	}

	attributionMetadata := mergeAnyMaps(map[string]any{
		"publishFormatId":    publishFormat.ID,
		"writingSkillId":     skill.ID,
		"contentType":        skill.ContentType,
		"platformId":         platformID,
		"knowledgeScopeMode": knowledgeScopeMode,
	}, nonNilMap(input.AttributionMetadata))
	content := model.Content{
		ID:                       fmt.Sprintf("cnt_%d", now.UnixNano()),
		WorkspaceID:              workspaceID,
		KnowledgeBaseID:          primaryKnowledgeBaseID,
		AttributedMediaAccountID: attributedAccountID,
		Title:                    strings.TrimSpace(response.Draft.Title),
		Summary:                  strings.TrimSpace(response.Draft.Summary),
		Body:                     strings.TrimSpace(response.Draft.Body),
		Keywords:                 cleanKeywords(response.Draft.Keywords),
		Status:                   model.ContentDraft,
		Author:                   "AI Writer",
		Source:                   "ai_" + defaultString(response.Provider, "mock") + ":" + publishFormat.ID,
		AttributionMetadata:      contentAttributionMetadata(attributionMetadata, attributedAccountID, "ai_generation", now),
		UpdatedAt:                now,
	}

	emitRunningStep(ai.GenerationStagePersist, "保存草稿", "正在写入内容库，生成结果不会自动发布。")
	// 取消信号必须在产生持久副作用前再次确认，缩小“已取消但仍保存草稿”的竞态窗口。
	if err := ctx.Err(); err != nil {
		return contentGenerationResult{}, &contentGenerationError{status: http.StatusConflict, message: "content generation was canceled before persistence"}
	}
	if err := h.saveContent(ctx, content); err != nil {
		addStep(ai.GenerationStagePersist, "保存草稿", "failed", "AI 输出保存数据库失败。", nil, []string{err.Error()})
		recordFailedGeneration(err)
		return contentGenerationResult{}, &contentGenerationError{status: http.StatusInternalServerError, message: "generated content was not persisted"}
	}

	h.mu.Lock()
	h.contents = append([]model.Content{content}, h.contents...)
	h.mu.Unlock()

	generationID := fmt.Sprintf("gen_%d", now.UnixNano())
	addStep(ai.GenerationStagePersist, "保存草稿", "succeeded", "AI 输出已保存为草稿，未自动发布。", []string{"内容 ID：" + content.ID}, nil)
	trace.Warnings = collectTraceWarnings(trace)

	persistenceCtx := context.WithoutCancel(ctx)
	h.recordGeneration(persistenceCtx, model.GenerationRequest{
		ID:                    generationID,
		WorkspaceID:           workspaceID,
		UserID:                userID,
		KnowledgeBaseID:       primaryKnowledgeBaseID,
		ContentID:             content.ID,
		SkillPackageVersionID: skillPackageVersionID,
		Provider:              response.Provider,
		Model:                 response.Model,
		ContentType:           skill.ContentType,
		Keywords:              keywords,
		Prompt:                encodeJSON(response.Prompt),
		PromptVersion:         response.PromptVersion,
		SkillID:               response.SkillID,
		SkillVersion:          response.SkillVersion,
		RetrievedKnowledgeIDs: response.RetrievedIDs,
		RawOutput:             string(response.RawOutput),
		ParsedOutput:          encodeJSON(gin.H{"draft": response.Draft, "trace": trace}),
		InputTokens:           generationUsage.InputTokens,
		OutputTokens:          generationUsage.OutputTokens,
		TotalTokens:           generationUsage.TotalTokens,
		Status:                "succeeded",
		AttributionMetadata:   generationPerformanceAttribution(nonNilMap(input.AttributionMetadata), input.TrackPerformanceInsights, performanceContext),
		CreatedAt:             now,
	})
	if generationUsage.TotalTokens > 0 {
		response.TokenUsage = generationUsage
		h.recordAITokenUsage(persistenceCtx, h.buildAITokenUsageEvent(generationID, workspaceID, userID, response, now))
	}
	if skillPackageVersionID != "" {
		h.recordSkillPackageUsage(persistenceCtx, model.SkillPackageUsageMetric{
			ID:                  fmt.Sprintf("spu_%d", now.UnixNano()),
			WorkspaceID:         workspaceID,
			PackageID:           selectedSkillPackage.ID,
			VersionID:           selectedSkillPackageVersion.ID,
			GenerationRequestID: generationID,
			ContentID:           content.ID,
			MetricType:          model.SkillPackageUsageGeneration,
			Count:               1,
			Status:              "succeeded",
			CreatedAt:           now,
		})
	}

	return contentGenerationResult{Content: content, Trace: trace}, nil
}

func (h *WorkspaceHandler) ListPublishSchedules(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	h.mu.RLock()
	items := filterByWorkspace(h.schedules, workspaceID, func(item model.PublishSchedule) string { return item.WorkspaceID })
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) CreatePublishSchedule(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	var req createPublishScheduleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	contentID := strings.TrimSpace(req.ContentID)
	accountID := strings.TrimSpace(req.MediaAccountID)
	if contentID == "" || accountID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "contentId and mediaAccountId are required"})
		return
	}

	now := time.Now().UTC()
	nextRunAt := req.NextRunAt
	if nextRunAt.IsZero() {
		nextRunAt = now.Add(time.Hour)
	}
	frequency := req.Frequency
	if frequency == "" {
		frequency = model.PublishScheduleOnce
	}

	h.mu.RLock()
	content, contentOK := h.contentByID(workspaceID, contentID)
	account, accountOK := h.mediaAccountByID(workspaceID, accountID)
	if !contentOK {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "content not found"})
		return
	}
	if !accountOK {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	platform, _ := h.mediaPlatformByID(account.PlatformID)
	h.mu.RUnlock()

	schedule := model.PublishSchedule{
		ID:             fmt.Sprintf("sch_%d", now.UnixNano()),
		WorkspaceID:    workspaceID,
		Name:           defaultString(strings.TrimSpace(req.Name), "未命名发布计划"),
		ContentID:      contentID,
		MediaAccountID: accountID,
		Frequency:      frequency,
		NextRunAt:      nextRunAt.UTC(),
		Enabled:        true,
		CreatedAt:      now,
	}
	job := model.PublishJob{
		ID:                  fmt.Sprintf("job_%d", now.UnixNano()),
		WorkspaceID:         workspaceID,
		ScheduleID:          schedule.ID,
		ContentID:           content.ID,
		MediaAccountID:      account.ID,
		Status:              model.PublishJobQueued,
		ScheduledAt:         schedule.NextRunAt,
		LastMessage:         "Waiting for scheduled publish window.",
		AttributionMetadata: publishAttributionMetadata(content.ID, account.ID, platform.ID, schedule.ID, "publish_schedule", now),
	}

	if err := h.savePublishScheduleWithJob(c.Request.Context(), schedule, job); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "publish schedule was not persisted"})
		return
	}

	h.mu.Lock()
	h.schedules = append([]model.PublishSchedule{schedule}, h.schedules...)
	h.jobs = append([]model.PublishJob{job}, h.jobs...)
	h.mu.Unlock()
	c.JSON(http.StatusCreated, gin.H{"schedule": schedule, "job": job})
}

func (h *WorkspaceHandler) ListPublishJobs(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	h.mu.RLock()
	items := filterByWorkspace(h.jobs, workspaceID, func(item model.PublishJob) string { return item.WorkspaceID })
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) PreparePublish(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	var req preparePublishRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	contentID := strings.TrimSpace(req.ContentID)
	accountID := strings.TrimSpace(req.MediaAccountID)
	if contentID == "" || accountID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "contentId and mediaAccountId are required"})
		return
	}

	h.mu.RLock()
	workspace, workspaceOK := h.workspaceByID(workspaceID)
	content, contentOK := h.contentByID(workspaceID, contentID)
	account, accountOK := h.mediaAccountByID(workspaceID, accountID)
	platform, platformOK := h.mediaPlatformByID(account.PlatformID)
	h.mu.RUnlock()

	if !workspaceOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "workspace not found"})
		return
	}
	if !contentOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "content not found"})
		return
	}
	if !accountOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	account, err := h.refreshMediaAccountRiskState(c.Request.Context(), account)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media account risk state could not be loaded"})
		return
	}
	if !platformOK || !platform.Enabled {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media platform is not enabled"})
		return
	}

	publishFormatID := publishFormatForContent(content, req.PublishFormatID, defaultPublishFormatForPlatform(platform.Type))
	if supportsAutomatedPublishFormat(platform.Type, publishFormatID) {
		if reason := service.AutomaticPublishBlockReason(account); reason != "" {
			c.JSON(http.StatusConflict, gin.H{"error": reason})
			return
		}
	}
	publisher, supported := publishPrepareForFormat(platform.Type, publishFormatID)
	if !supported {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media platform does not support publish preparation"})
		return
	}

	prepared, err := publisher.Prepare(c.Request.Context(), publishing.PrepareRequest{
		Workspace:       workspace,
		Content:         content,
		Account:         account,
		Platform:        platform,
		PublishFormatID: publishFormatID,
		RequestedAt:     time.Now().UTC(),
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// 预览阶段没有持久化副作用；关闭发布 Dialog 即自然丢弃本次发布包。
	c.JSON(http.StatusOK, gin.H{"preparedPost": prepared})
}

func (h *WorkspaceHandler) CreatePublishJob(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	var req createPublishJobRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	contentID := strings.TrimSpace(req.ContentID)
	accountID := strings.TrimSpace(req.MediaAccountID)
	if contentID == "" || accountID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "contentId and mediaAccountId are required"})
		return
	}

	h.mu.RLock()
	content, contentOK := h.contentByID(workspaceID, contentID)
	account, accountOK := h.mediaAccountByID(workspaceID, accountID)
	platform, platformOK := h.mediaPlatformByID(account.PlatformID)
	h.mu.RUnlock()
	if !contentOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "content not found"})
		return
	}
	if !accountOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	account, err := h.refreshMediaAccountRiskState(c.Request.Context(), account)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media account risk state could not be loaded"})
		return
	}
	if !platformOK || !platform.Enabled {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media platform is not enabled"})
		return
	}

	now := time.Now().UTC()
	if req.ScheduledAt != nil && !req.ScheduledAt.UTC().After(now) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "scheduledAt must be in the future"})
		return
	}
	effectivePublishFormatID := publishFormatForContent(content, req.PreparedPost.PublishFormatID, defaultPublishFormatForPlatform(platform.Type))
	if supportsAutomatedPublishFormat(platform.Type, effectivePublishFormatID) {
		if reason := service.AutomaticPublishBlockReason(account); reason != "" {
			c.JSON(http.StatusConflict, gin.H{"error": reason})
			return
		}
	}
	if req.PreparedPost.PublishFormatID != "" && req.PreparedPost.PublishFormatID != effectivePublishFormatID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "preparedPost publish format does not match content"})
		return
	}
	prepared, normalizeErr := normalizeConfirmedPreparedPost(req.PreparedPost, platform, effectivePublishFormatID, now)
	if normalizeErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": normalizeErr.Error()})
		return
	}
	packageSnapshot := preparedPostAnyMap(prepared)
	packageDigest, err := database.PublishPackageDigest(packageSnapshot)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "preparedPost could not be normalized"})
		return
	}

	job := model.PublishJob{
		ID:             fmt.Sprintf("job_%d", now.UnixNano()),
		WorkspaceID:    workspaceID,
		ContentID:      content.ID,
		MediaAccountID: account.ID,
		Status:         model.PublishJobManual,
		ScheduledAt:    now,
		LastMessage:    "发布包已确认，等待立即执行。",
		AttributionMetadata: mergeAnyMaps(
			publishAttributionMetadata(content.ID, account.ID, platform.ID, "", "publish_package_confirm", now),
			map[string]any{"publishFormatId": prepared.PublishFormatID},
		),
		PackageSnapshot: packageSnapshot,
		PackageVersion:  model.PublishPackageVersionCurrent,
		PackageDigest:   packageDigest,
	}
	confirmedContent := content
	confirmedContent.Status = model.ContentScheduled
	confirmedContent.AttributedMediaAccountID = account.ID
	confirmedContent.AttributionMetadata = contentAttributionMetadata(confirmedContent.AttributionMetadata, account.ID, "publish_package_confirm", now)
	confirmedContent.UpdatedAt = now

	var schedule *model.PublishSchedule
	if req.ScheduledAt != nil {
		if !supportsAutomatedPublishFormat(platform.Type, prepared.PublishFormatID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "media platform does not support system-managed scheduled publishing"})
			return
		}
		scheduledAt := req.ScheduledAt.UTC()
		item := model.PublishSchedule{
			ID:             fmt.Sprintf("sch_%d", now.UnixNano()),
			WorkspaceID:    workspaceID,
			Name:           defaultString(strings.TrimSpace(content.Title), "未命名内容") + " · 定时发布",
			ContentID:      content.ID,
			MediaAccountID: account.ID,
			Frequency:      model.PublishScheduleOnce,
			NextRunAt:      scheduledAt,
			Enabled:        true,
			CreatedAt:      now,
		}
		job.ScheduleID = item.ID
		job.Status = model.PublishJobQueued
		job.ScheduledAt = scheduledAt
		job.LastMessage = "发布包已冻结，等待计划时间自动执行。"
		job.AttributionMetadata = mergeAnyMaps(
			publishAttributionMetadata(content.ID, account.ID, platform.ID, item.ID, "publish_package_schedule", now),
			map[string]any{"publishFormatId": prepared.PublishFormatID},
		)
		if err := h.savePublishScheduleWithJobAndContent(c.Request.Context(), item, job, confirmedContent); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "scheduled publish package was not persisted"})
			return
		}
		schedule = &item
	} else if err := h.savePublishJobWithContent(c.Request.Context(), job, confirmedContent); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "publish package was not persisted"})
		return
	}

	h.mu.Lock()
	h.jobs = append([]model.PublishJob{job}, h.jobs...)
	if schedule != nil {
		h.schedules = append([]model.PublishSchedule{*schedule}, h.schedules...)
	}
	h.replaceContentLocked(confirmedContent)
	h.mu.Unlock()
	c.JSON(http.StatusCreated, createPublishJobResponse{Job: job, Schedule: schedule, PreparedPost: prepared})
}

func (h *WorkspaceHandler) RunPublishJob(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	jobID := strings.TrimSpace(c.Param("jobId"))
	if jobID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job id is required"})
		return
	}

	var req runPublishJobRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	prepared, job, workspace, account, platform, validateErr := h.preparePublishRunInput(c.Request.Context(), workspaceID, jobID)
	if validateErr != nil {
		c.JSON(validateErr.status, gin.H{"error": validateErr.message})
		return
	}
	if job.Status == model.PublishJobQueued {
		c.JSON(http.StatusConflict, gin.H{"error": "scheduled publish job is owned by the scheduler"})
		return
	}
	if job.Status == model.PublishJobRunning || job.Status == model.PublishJobSucceeded {
		c.JSON(http.StatusConflict, gin.H{"error": "publish job cannot be run from its current status"})
		return
	}

	result, err := h.runPublish(c.Request.Context(), workspace, account, platform, jobID, prepared, nil)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "job": h.jobSnapshot(workspaceID, jobID), "preparedPost": prepared})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"job":           h.jobSnapshot(workspaceID, jobID),
		"preparedPost":  prepared,
		"publishResult": result,
	})
}

func (h *WorkspaceHandler) CreatePublishJobRun(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	jobID := strings.TrimSpace(c.Param("jobId"))
	if jobID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job id is required"})
		return
	}

	var req runPublishJobRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	prepared, job, _, _, _, validateErr := h.preparePublishRunInput(c.Request.Context(), workspaceID, jobID)
	if validateErr != nil {
		c.JSON(validateErr.status, gin.H{"error": validateErr.message})
		return
	}
	if job.Status == model.PublishJobSucceeded {
		c.JSON(http.StatusConflict, gin.H{"error": "publish job already succeeded"})
		return
	}
	if job.Status == model.PublishJobQueued {
		c.JSON(http.StatusConflict, gin.H{"error": "scheduled publish job is owned by the scheduler"})
		return
	}
	if job.Status == model.PublishJobRunning {
		if active, found, err := h.activePublishJobRun(c.Request.Context(), workspaceID, jobID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "active publish run could not be checked"})
			return
		} else if found {
			c.JSON(http.StatusAccepted, h.publishJobRunResponse(c.Request.Context(), workspaceID, active, preparedPostFromAnyMap(active.PreparedPost)))
			return
		}
		c.JSON(http.StatusConflict, gin.H{"error": "publish job is already running"})
		return
	}

	if active, found, err := h.activePublishJobRun(c.Request.Context(), workspaceID, jobID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "active publish run could not be checked"})
		return
	} else if found {
		c.JSON(http.StatusAccepted, h.publishJobRunResponse(c.Request.Context(), workspaceID, active, preparedPostFromAnyMap(active.PreparedPost)))
		return
	}

	run, err := h.enqueuePublishJobRun(c.Request.Context(), job, middleware.CurrentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "publish run was not persisted"})
		return
	}
	h.registerPublishRun(run)
	go h.executePublishJobRun(run.ID)

	c.JSON(http.StatusAccepted, h.publishJobRunResponse(c.Request.Context(), workspaceID, run, prepared))
}

func (h *WorkspaceHandler) GetPublishJobRun(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	runID := strings.TrimSpace(c.Param("runId"))
	run, found, err := h.publishJobRunByID(c.Request.Context(), workspaceID, runID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "publish run could not be loaded"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "publish run not found"})
		return
	}
	c.JSON(http.StatusOK, h.publishJobRunResponse(c.Request.Context(), workspaceID, run, preparedPostFromAnyMap(run.PreparedPost)))
}

func (h *WorkspaceHandler) StreamPublishJobRunEvents(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	runID := strings.TrimSpace(c.Param("runId"))
	subscriber := make(chan publishJobRunStreamEvent, 16)
	events, response, unsubscribe, found := h.subscribePublishJobRun(c.Request.Context(), workspaceID, runID, subscriber)
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "publish run not found"})
		return
	}
	defer unsubscribe()

	w := c.Writer
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)

	for _, event := range events {
		writePublishRunSSE(w, event)
		if flusher != nil {
			flusher.Flush()
		}
	}
	if isTerminalPublishRunStatus(response.Run.Status) {
		writePublishRunSSE(w, terminalPublishRunEvent(response))
		if flusher != nil {
			flusher.Flush()
		}
		return
	}

	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": heartbeat\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		case event := <-subscriber:
			writePublishRunSSE(w, event)
			if flusher != nil {
				flusher.Flush()
			}
			if event.Type == publishRunEventDone || event.Type == publishRunEventFailed {
				return
			}
		}
	}
}

func (h *WorkspaceHandler) ConfirmPublishJob(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	jobID := strings.TrimSpace(c.Param("jobId"))
	if jobID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job id is required"})
		return
	}

	var req confirmPublishRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	externalURL := strings.TrimSpace(req.ExternalURL)
	parsedURL, err := url.ParseRequestURI(externalURL)
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "valid externalUrl is required"})
		return
	}

	var updatedJob model.PublishJob
	var updatedContent model.Content
	var updatedVariant model.ContentVariant
	var platformType string
	var found bool
	var idempotentReplay bool
	var conflictCode string
	var conflictStatus model.PublishJobStatus
	now := time.Now().UTC()
	h.mu.Lock()
	for index := range h.jobs {
		job := &h.jobs[index]
		if job.WorkspaceID != workspaceID || job.ID != jobID {
			continue
		}
		found = true
		conflictStatus = job.Status
		switch job.Status {
		case model.PublishJobSucceeded:
			if job.ExternalURL == externalURL {
				updatedJob = *job
				idempotentReplay = true
			} else {
				conflictCode = "publish_confirmation_url_conflict"
			}
		case model.PublishJobManual:
			// Continue with the existing manual confirmation transaction below.
		default:
			conflictCode = "publish_confirmation_invalid_status"
		}
		if idempotentReplay || conflictCode != "" {
			break
		}

		job.Status = model.PublishJobSucceeded
		job.ExternalURL = externalURL
		job.LastMessage = defaultString(strings.TrimSpace(req.Message), "已人工确认发布完成。")
		job.AttributionMetadata = mergeAnyMaps(job.AttributionMetadata, map[string]any{
			"externalUrl":       externalURL,
			"attributionSource": "manual_publish_confirm",
			"attributedAt":      now.Format(time.RFC3339),
		})
		if account, found := h.mediaAccountByID(workspaceID, job.MediaAccountID); found {
			if platform, platformFound := h.mediaPlatformByID(account.PlatformID); platformFound {
				platformType = platform.Type
			}
		}
		observation := service.PendingPublishRiskObservation(platformType, now, nil)
		*job = service.ApplyPublishRiskToJob(*job, observation)
		h.updateContentStatusLocked(workspaceID, job.ContentID, model.ContentPublished)
		updatedVariant, _ = h.updateContentVariantStatusLocked(workspaceID, job.ContentVariantID, model.ContentVariantPublished)
		updatedJob = *job
		updatedContent, _ = h.contentByID(workspaceID, job.ContentID)
		if updatedContent.ID != "" {
			updatedContent.AttributedMediaAccountID = job.MediaAccountID
			updatedContent.AttributionMetadata = contentAttributionMetadata(updatedContent.AttributionMetadata, job.MediaAccountID, "manual_publish_confirm", now)
			h.replaceContentLocked(updatedContent)
		}
		break
	}
	h.mu.Unlock()

	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "publish job not found"})
		return
	}
	if conflictCode != "" {
		c.JSON(http.StatusConflict, gin.H{
			"code":   conflictCode,
			"error":  "publish job cannot be confirmed from its current state",
			"status": conflictStatus,
		})
		return
	}
	if idempotentReplay {
		c.JSON(http.StatusOK, updatedJob)
		return
	}
	publishResult := model.PublishResultRecord{
		ID: publishResultID(updatedJob.ID), WorkspaceID: workspaceID, JobID: updatedJob.ID, MediaAccountID: updatedJob.MediaAccountID,
		Status: "succeeded", ExternalURL: externalURL, Response: map[string]any{"source": "manual_publish_confirm", "message": updatedJob.LastMessage}, CreatedAt: now,
	}
	publishResult = service.ApplyPublishRiskToResult(publishResult, service.PendingPublishRiskObservation(platformType, now, nil))
	if err := h.savePublishCompletion(c.Request.Context(), updatedJob, updatedContent, updatedVariant, publishResult); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "publish confirmation was not persisted"})
		return
	}
	h.mu.Lock()
	h.replacePublishResultLocked(publishResult)
	h.mu.Unlock()

	c.JSON(http.StatusOK, updatedJob)
}

func (h *WorkspaceHandler) preparePublishRunInput(
	ctx context.Context,
	workspaceID string,
	jobID string,
) (publishing.PreparedPost, model.PublishJob, model.Workspace, model.MediaAccount, model.MediaPlatform, *publishRunInputError) {
	h.mu.RLock()
	job, jobOK := h.publishJobByID(workspaceID, jobID)
	content, variant, contentOK := h.publishContentForJobLocked(workspaceID, job)
	account, accountOK := h.mediaAccountByID(workspaceID, job.MediaAccountID)
	platform, platformOK := h.mediaPlatformByID(account.PlatformID)
	workspace, workspaceOK := h.workspaceByID(workspaceID)
	h.mu.RUnlock()

	if !jobOK {
		return publishing.PreparedPost{}, model.PublishJob{}, model.Workspace{}, model.MediaAccount{}, model.MediaPlatform{}, &publishRunInputError{status: http.StatusNotFound, message: "publish job not found"}
	}
	if !contentOK || !accountOK || !platformOK || !workspaceOK {
		return publishing.PreparedPost{}, model.PublishJob{}, model.Workspace{}, model.MediaAccount{}, model.MediaPlatform{}, &publishRunInputError{status: http.StatusBadRequest, message: "publish job references missing content, workspace, or account"}
	}
	refreshedAccount, err := h.refreshMediaAccountRiskState(ctx, account)
	if err != nil {
		return publishing.PreparedPost{}, model.PublishJob{}, model.Workspace{}, model.MediaAccount{}, model.MediaPlatform{}, &publishRunInputError{status: http.StatusInternalServerError, message: "media account risk state could not be loaded"}
	}
	account = refreshedAccount
	if !platform.Enabled {
		return publishing.PreparedPost{}, model.PublishJob{}, model.Workspace{}, model.MediaAccount{}, model.MediaPlatform{}, &publishRunInputError{status: http.StatusBadRequest, message: "media platform is not enabled"}
	}
	if reason := service.AutomaticPublishBlockReason(account); reason != "" {
		return publishing.PreparedPost{}, model.PublishJob{}, model.Workspace{}, model.MediaAccount{}, model.MediaPlatform{}, &publishRunInputError{status: http.StatusConflict, message: reason}
	}
	if variant.ID != "" && (variant.PlatformID != platform.ID || (variant.MediaAccountID != "" && variant.MediaAccountID != account.ID)) {
		return publishing.PreparedPost{}, model.PublishJob{}, model.Workspace{}, model.MediaAccount{}, model.MediaPlatform{}, &publishRunInputError{status: http.StatusBadRequest, message: "publish job variant does not match account platform"}
	}
	if reason := database.PublishPackageFallbackReason(job); reason != "" {
		h.downgradePublishJobPackage(ctx, job, reason)
		return publishing.PreparedPost{}, model.PublishJob{}, model.Workspace{}, model.MediaAccount{}, model.MediaPlatform{}, &publishRunInputError{status: http.StatusConflict, message: "publish job is missing a valid confirmed package; recreate it before publishing"}
	}

	prepared := preparedPostFromAnyMap(job.PackageSnapshot)
	if strings.TrimSpace(prepared.Title) == "" || strings.TrimSpace(prepared.Body) == "" {
		h.downgradePublishJobPackage(ctx, job, "invalid_prepared_post")
		return publishing.PreparedPost{}, model.PublishJob{}, model.Workspace{}, model.MediaAccount{}, model.MediaPlatform{}, &publishRunInputError{status: http.StatusConflict, message: "confirmed publish package is invalid; recreate it before publishing"}
	}
	if !strings.EqualFold(strings.TrimSpace(prepared.PlatformType), strings.TrimSpace(platform.Type)) {
		h.downgradePublishJobPackage(ctx, job, "platform_mismatch")
		return publishing.PreparedPost{}, model.PublishJob{}, model.Workspace{}, model.MediaAccount{}, model.MediaPlatform{}, &publishRunInputError{status: http.StatusConflict, message: "confirmed publish package does not match the media account platform"}
	}
	effectivePublishFormatID := publishFormatForContent(content, prepared.PublishFormatID, defaultPublishFormatForPlatform(platform.Type))
	if variant.ID != "" {
		effectivePublishFormatID = variant.PublishFormatID
	}
	if prepared.PublishFormatID != effectivePublishFormatID {
		h.downgradePublishJobPackage(ctx, job, "publish_format_mismatch")
		return publishing.PreparedPost{}, model.PublishJob{}, model.Workspace{}, model.MediaAccount{}, model.MediaPlatform{}, &publishRunInputError{status: http.StatusConflict, message: "confirmed publish package does not match the content publish format"}
	}
	if !supportsAutomatedPublishFormat(platform.Type, effectivePublishFormatID) {
		return publishing.PreparedPost{}, model.PublishJob{}, model.Workspace{}, model.MediaAccount{}, model.MediaPlatform{}, &publishRunInputError{status: http.StatusBadRequest, message: "publish format only supports manual publish confirmation"}
	}
	return prepared, job, workspace, account, platform, nil
}

func (h *WorkspaceHandler) executePublishJobRun(runID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	defer func() {
		if recovered := recover(); recovered != nil {
			message := fmt.Sprintf("publish run panicked: %v", recovered)
			h.failPublishJobRun(context.Background(), runID, message)
			log.Printf("publish run %s panicked: %v", runID, recovered)
		}
	}()

	run, found, err := h.publishJobRunByID(ctx, "", runID)
	if err != nil || !found {
		if err != nil {
			log.Printf("publish run %s load failed: %v", runID, err)
		}
		return
	}
	prepared, _, workspace, account, platform, validateErr := h.preparePublishRunInput(ctx, run.WorkspaceID, run.JobID)
	if validateErr != nil {
		h.failPublishJobRun(ctx, runID, validateErr.message)
		return
	}

	now := time.Now().UTC()
	run.Status = model.PublishJobRunRunning
	run.StartedAt = &now
	run.UpdatedAt = now
	if err := h.savePublishJobRun(ctx, run); err != nil {
		h.failPublishJobRun(context.Background(), runID, fmt.Sprintf("persist running publish run: %v", err))
		return
	}
	h.notifyPublishRunSubscribers(runID, publishJobRunStreamEvent{
		EventID:   newPublishRunStreamEventID(),
		Type:      publishRunEventNode,
		Run:       &run,
		CreatedAt: now,
	})

	observer := func(event publishing.PublishEvent) {
		h.appendPublishRunEvent(ctx, runID, event)
	}
	result, publishErr := h.runPublishWithObserver(ctx, workspace, account, platform, run.JobID, prepared, nil, observer)
	if publishErr != nil {
		h.failPublishJobRun(context.Background(), runID, publishErr.Error())
		return
	}

	finishedAt := time.Now().UTC()
	status := model.PublishJobRunManualRequired
	if publishResultSucceeded(result) {
		status = model.PublishJobRunSucceeded
	}
	run.Status = status
	run.PublishResult = publishResultAnyMap(result)
	run.FinishedAt = &finishedAt
	run.UpdatedAt = finishedAt
	if err := h.savePublishJobRun(ctx, run); err != nil {
		h.failPublishJobRun(context.Background(), runID, fmt.Sprintf("persist completed publish run: %v", err))
		return
	}
	persistCtx := context.Background()
	h.appendPublishRunEvent(persistCtx, runID, publishing.PublishEvent{
		Stage:   "persist_result",
		NodeID:  "persist_result",
		Status:  publishing.PublishEventSucceeded,
		Title:   "保存发布结果",
		Message: "发布任务状态和平台结果已保存。",
		Details: map[string]any{
			"jobStatus": string(h.jobSnapshot(run.WorkspaceID, run.JobID).Status),
			"runStatus": string(status),
		},
	})
	if strings.TrimSpace(result.ExternalID) == "" {
		h.appendPublishRunEvent(persistCtx, runID, publishing.PublishEvent{
			Stage:   "schedule_reconcile",
			NodeID:  "schedule_reconcile",
			Status:  publishing.PublishEventSucceeded,
			Title:   "等待结果回流",
			Message: "平台未返回稳定内容 ID，后续需要通过内容回流或人工确认补齐。",
		})
	} else {
		h.appendPublishRunEvent(persistCtx, runID, publishing.PublishEvent{
			Stage:   "schedule_reconcile",
			NodeID:  "schedule_reconcile",
			Status:  publishing.PublishEventSkipped,
			Title:   "等待结果回流",
			Message: "已捕捉外部内容 ID，本次无需立即人工回流。",
		})
	}

	job := h.jobSnapshot(run.WorkspaceID, run.JobID)
	eventType := publishRunEventDone
	h.notifyPublishRunSubscribers(runID, publishJobRunStreamEvent{
		EventID:       newPublishRunStreamEventID(),
		Type:          eventType,
		Run:           &run,
		Job:           &job,
		PublishResult: &result,
		CreatedAt:     finishedAt,
	})
}

func (h *WorkspaceHandler) startPublishScheduleWorker() {
	if h.db == nil || h.db.SQL() == nil {
		return
	}
	workerCtx, cancel := context.WithCancel(context.Background())
	h.publishScheduleWorkerCancel = cancel
	h.workerWG.Add(1)
	go func() {
		defer h.workerWG.Done()
		ticker := time.NewTicker(publishSchedulePollInterval)
		defer ticker.Stop()
		for {
			if _, err := h.processDuePublishJobs(workerCtx, time.Now().UTC()); err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("scheduled publish worker tick failed: %v", err)
			}
			select {
			case <-workerCtx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (h *WorkspaceHandler) processDuePublishJobs(ctx context.Context, now time.Time) (int, error) {
	if h.db == nil || h.db.SQL() == nil {
		return 0, nil
	}
	sweepCtx, sweepCancel := context.WithTimeout(ctx, 5*time.Second)
	degradedCount, err := h.db.DowngradeQueuedPublishJobsWithoutPackage(sweepCtx, now)
	sweepCancel()
	if err != nil {
		return 0, err
	}
	if degradedCount > 0 {
		log.Printf("scheduled publish jobs require package reconfirmation: count=%d", degradedCount)
	}
	processed := degradedCount
	claimed := 0
	for claimed < publishScheduleClaimBatch {
		runID, err := secureRandomID("pjr")
		if err != nil {
			return processed, err
		}
		claimCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		claim, found, err := h.db.ClaimDuePublishJobRun(claimCtx, now, runID)
		cancel()
		if err != nil {
			return processed, err
		}
		if !found {
			return processed, nil
		}
		processed++
		claimed++

		h.mu.Lock()
		h.upsertPublishJobLocked(claim.Job)
		for index := range h.schedules {
			if h.schedules[index].ID == claim.Job.ScheduleID && (claim.Degraded || h.schedules[index].Frequency == model.PublishScheduleOnce) {
				h.schedules[index].Enabled = false
			}
		}
		h.mu.Unlock()
		if claim.Degraded {
			log.Printf("scheduled publish job requires manual reconfirmation: jobId=%s", claim.Job.ID)
			continue
		}

		h.registerPublishRun(claim.Run)
		go h.executePublishJobRun(claim.Run.ID)
	}
	return processed, nil
}

func (h *WorkspaceHandler) runPublish(
	ctx context.Context,
	workspace model.Workspace,
	account model.MediaAccount,
	platform model.MediaPlatform,
	jobID string,
	prepared publishing.PreparedPost,
	assetPaths []string,
) (publishing.PublishResult, error) {
	return h.runPublishWithObserver(ctx, workspace, account, platform, jobID, prepared, assetPaths, nil)
}

func (h *WorkspaceHandler) runPublishWithObserver(
	ctx context.Context,
	workspace model.Workspace,
	account model.MediaAccount,
	platform model.MediaPlatform,
	jobID string,
	prepared publishing.PreparedPost,
	assetPaths []string,
	observer publishing.PublishEventSink,
) (publishing.PublishResult, error) {
	workspaceID := workspace.ID
	emitPublishObserverEvent(observer, publishing.PublishEvent{
		Stage:   "validate_account",
		NodeID:  "validate_account",
		Status:  publishing.PublishEventRunning,
		Title:   "校验发布账号",
		Message: "正在校验发布任务、媒体账号和平台能力。",
		Details: map[string]any{
			"accountId": account.ID,
			"platform":  platform.Type,
		},
	})
	if strings.TrimSpace(account.ID) == "" || strings.TrimSpace(platform.Type) == "" {
		emitPublishObserverEvent(observer, publishing.PublishEvent{
			Stage:        "validate_account",
			NodeID:       "validate_account",
			Status:       publishing.PublishEventFailed,
			Title:        "校验发布账号",
			Message:      "发布任务缺少媒体账号或平台信息。",
			ErrorCode:    "invalid_publish_account",
			ErrorMessage: "publish account or platform is empty",
		})
		return publishing.PublishResult{}, errors.New("publish account or platform is empty")
	}
	if reason := service.AutomaticPublishBlockReason(account); reason != "" {
		emitPublishObserverEvent(observer, publishing.PublishEvent{
			Stage: "validate_account", NodeID: "validate_account", Status: publishing.PublishEventFailed,
			Title: "校验发布账号", Message: reason, ErrorCode: "publish_account_restricted", ErrorMessage: reason,
		})
		return publishing.PublishResult{}, errors.New(reason)
	}
	emitPublishObserverEvent(observer, publishing.PublishEvent{
		Stage:   "validate_account",
		NodeID:  "validate_account",
		Status:  publishing.PublishEventSucceeded,
		Title:   "校验发布账号",
		Message: "发布账号和平台能力校验通过。",
	})
	emitPublishObserverEvent(observer, publishing.PublishEvent{
		Stage:   "prepare_post",
		NodeID:  "prepare_post",
		Status:  publishing.PublishEventSucceeded,
		Title:   "准备发布稿",
		Message: "已读取本次确认的发布标题和正文。",
		Details: map[string]any{
			"titleLength": len([]rune(prepared.Title)),
			"bodyLength":  len([]rune(prepared.Body)),
			"format":      prepared.PublishFormatID,
		},
	})

	h.mu.Lock()
	runningJob := h.updateJobStatusLocked(workspaceID, jobID, model.PublishJobRunning, "", "正在通过已登录浏览器发布小红书长文。")
	h.mu.Unlock()
	if runningJob.ID != "" {
		if err := h.savePublishJob(ctx, runningJob); err != nil {
			return publishing.PublishResult{}, fmt.Errorf("persist running publish job: %w", err)
		}
	}

	publisher, supported := automatedPublisherForPlatform(prepared.PlatformType)
	if !supported {
		return publishing.PublishResult{}, fmt.Errorf("unsupported platform type: %s", prepared.PlatformType)
	}

	profileDir, stateFile := browserProfileMetadata(account, workspaceID, platform.Type)
	emitPublishObserverEvent(observer, publishing.PublishEvent{
		Stage:   "start_publish_adapter",
		NodeID:  "start_publish_adapter",
		Status:  publishing.PublishEventRunning,
		Title:   "启动发布适配器",
		Message: "正在启动平台浏览器发布适配器。",
		Details: map[string]any{
			"profileDir": profileDir,
			"platform":   platform.Type,
		},
	})
	result, err := publisher.Publish(ctx, publishing.PublishRequest{
		Workspace:    workspace,
		Account:      account,
		Platform:     platform,
		PreparedPost: prepared,
		AssetPaths:   cleanKeywords(assetPaths),
		ProfileDir:   profileDir,
		StateFile:    stateFile,
		EventSink:    observer,
	})
	if err != nil {
		emitPublishObserverEvent(observer, publishing.PublishEvent{
			Stage:        "start_publish_adapter",
			NodeID:       "start_publish_adapter",
			Status:       publishing.PublishEventFailed,
			Title:        "启动发布适配器",
			Message:      err.Error(),
			ErrorCode:    "publish_adapter_failed",
			ErrorMessage: err.Error(),
		})
		h.mu.Lock()
		failedJob := h.updateJobStatusLocked(workspaceID, jobID, model.PublishJobFailed, "", err.Error())
		if failedJob.ID != "" {
			failedJob.AttributionMetadata = mergeAnyMaps(failedJob.AttributionMetadata, map[string]any{
				"attributionSource": "publish_run_failed",
				"platformId":        platform.ID,
				"errorMessage":      err.Error(),
				"attributedAt":      time.Now().UTC().Format(time.RFC3339),
			})
			h.replacePublishJobLocked(failedJob)
		}
		h.mu.Unlock()
		if failedJob.ID != "" {
			if saveErr := h.savePublishJob(ctx, failedJob); saveErr != nil {
				return publishing.PublishResult{}, fmt.Errorf("publish failed: %w; persist failed job: %w", err, saveErr)
			}
		}
		return publishing.PublishResult{}, err
	}
	emitPublishObserverEvent(observer, publishing.PublishEvent{
		Stage:   "start_publish_adapter",
		NodeID:  "start_publish_adapter",
		Status:  publishing.PublishEventSucceeded,
		Title:   "启动发布适配器",
		Message: "平台浏览器发布适配器执行完成。",
	})

	status := model.PublishJobManual
	message := defaultString(result.Message, "已打开浏览器并完成小红书发布准备。")
	if publishResultSucceeded(result) {
		status = model.PublishJobSucceeded
	} else if result.Status == "submitted_pending_verification" {
		status = model.PublishJobManual
		if strings.TrimSpace(message) == "" {
			message = "已尝试浏览器发布，但未检测到小红书明确成功提示，请人工核对后确认。"
		}
	}

	attributedAt := time.Now().UTC()
	var riskObservation service.PublishRiskObservation
	if publishResultSucceeded(result) {
		riskObservation = service.PendingPublishRiskObservation(platform.Type, attributedAt, service.PublishBrowserRuntime(result.RawResponse))
	}
	h.mu.Lock()
	job := h.updateJobStatusLocked(workspaceID, jobID, status, result.ExternalURL, message)
	if job.ID != "" {
		job.AttributionMetadata = mergeAnyMaps(job.AttributionMetadata, map[string]any{
			"platformId":        platform.ID,
			"externalUrl":       result.ExternalURL,
			"externalId":        result.ExternalID,
			"publishResult":     result.Status,
			"attributionSource": "publish_run",
			"attributedAt":      attributedAt.Format(time.RFC3339),
		})
		if publishResultSucceeded(result) {
			job = service.ApplyPublishRiskToJob(job, riskObservation)
		}
		h.replacePublishJobLocked(job)
	}
	var publishedContent model.Content
	var publishedVariant model.ContentVariant
	if publishResultSucceeded(result) {
		h.updateContentStatusLocked(workspaceID, job.ContentID, model.ContentPublished)
		publishedVariant, _ = h.updateContentVariantStatusLocked(workspaceID, job.ContentVariantID, model.ContentVariantPublished)
		publishedContent, _ = h.contentByID(workspaceID, job.ContentID)
		if publishedContent.ID != "" {
			publishedContent.AttributedMediaAccountID = account.ID
			publishedContent.AttributionMetadata = contentAttributionMetadata(publishedContent.AttributionMetadata, account.ID, "publish_run", attributedAt)
			h.replaceContentLocked(publishedContent)
		}
	}
	h.mu.Unlock()
	if job.ID != "" {
		if publishResultSucceeded(result) {
			publishResult := model.PublishResultRecord{
				ID: publishResultID(job.ID), WorkspaceID: workspaceID, JobID: job.ID, MediaAccountID: job.MediaAccountID,
				Status: defaultString(result.Status, "succeeded"), ExternalURL: result.ExternalURL, ExternalID: result.ExternalID,
				Response: mergeAnyMaps(result.RawResponse, map[string]any{"message": result.Message}), CreatedAt: attributedAt,
			}
			publishResult = service.ApplyPublishRiskToResult(publishResult, riskObservation)
			if err := h.savePublishCompletion(ctx, job, publishedContent, publishedVariant, publishResult); err != nil {
				return publishing.PublishResult{}, fmt.Errorf("persist publish result: %w", err)
			}
			h.mu.Lock()
			h.replacePublishResultLocked(publishResult)
			h.mu.Unlock()
		} else if publishedContent.ID != "" {
			if err := h.savePublishJobWithContentAndVariant(ctx, job, publishedContent, publishedVariant); err != nil {
				return publishing.PublishResult{}, fmt.Errorf("persist publish job: %w", err)
			}
		} else if err := h.savePublishJob(ctx, job); err != nil {
			return publishing.PublishResult{}, fmt.Errorf("persist publish job: %w", err)
		}
	}

	return result, nil
}

func (h *WorkspaceHandler) AdminOverview(c *gin.Context) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	c.JSON(http.StatusOK, gin.H{
		"userCount":                  len(h.users),
		"workspaceCount":             len(h.workspaces),
		"memberCount":                len(h.members),
		"platformKnowledgeBaseCount": len(h.platformKnowledgeBases),
		"platformKnowledgeItemCount": len(h.platformKnowledgeItems),
		"mediaPlatformCount":         len(h.platforms),
		"mediaAccountCount":          len(h.accounts),
		"contentCount":               len(h.contents),
		"publishJobCount":            len(h.jobs),
	})
}

func (h *WorkspaceHandler) AdminListUsers(c *gin.Context) {
	h.mu.RLock()
	items := append([]model.User(nil), h.users...)
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) AdminUpdateUserSubscription(c *gin.Context) {
	userID := strings.TrimSpace(c.Param("userId"))
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user id is required"})
		return
	}

	var req updateUserSubscriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	tier := req.SubscriptionTier
	if tier == "" {
		tier = model.SubscriptionTierFree
	}
	if tier != model.SubscriptionTierFree && tier != model.SubscriptionTierVIP {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported subscription tier"})
		return
	}

	status := req.SubscriptionStatus
	if status == "" {
		status = model.SubscriptionStatusActive
	}
	if !validSubscriptionStatus(status) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported subscription status"})
		return
	}

	expiresAt, ok := parseOptionalTime(req.SubscriptionExpiresAt)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subscriptionExpiresAt"})
		return
	}

	h.mu.Lock()
	var updatedUser model.User
	for index := range h.users {
		user := &h.users[index]
		if user.ID != userID {
			continue
		}
		plan, _ := h.subscriptionPlanByTierLocked(tier)
		user.SubscriptionTier = tier
		user.SubscriptionPlanID = plan.ID
		user.SubscriptionStatus = status
		user.SubscriptionExpiresAt = expiresAt
		user.MonthlyTokenBudgetCents = plan.MonthlyTokenBudgetCents
		user.SubscriptionCurrentPeriod = defaultString(user.SubscriptionCurrentPeriod, time.Now().UTC().Format("2006-01"))
		updatedUser = *user
		break
	}
	h.mu.Unlock()

	if updatedUser.ID == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}

	if err := h.updateUserSubscription(c.Request.Context(), updatedUser); err != nil {
		log.Printf("user subscription was not persisted: %v", err)
	}

	c.JSON(http.StatusOK, updatedUser)
}

func (h *WorkspaceHandler) AdminListWorkspaces(c *gin.Context) {
	h.mu.RLock()
	items := append([]model.Workspace(nil), h.workspaces...)
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) AdminListWorkspaceMembers(c *gin.Context) {
	h.mu.RLock()
	items := append([]model.WorkspaceMember(nil), h.members...)
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) AdminListPlatformKnowledgeBases(c *gin.Context) {
	h.mu.RLock()
	items := append([]model.PlatformKnowledgeBase(nil), h.platformKnowledgeBases...)
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) AdminCreatePlatformKnowledgeBase(c *gin.Context) {
	var req createPlatformKnowledgeBaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	now := time.Now().UTC()
	item := model.PlatformKnowledgeBase{
		ID:                fmt.Sprintf("pkb_%d", now.UnixNano()),
		Name:              name,
		Description:       strings.TrimSpace(req.Description),
		Category:          defaultString(strings.TrimSpace(req.Category), "general"),
		PriceCents:        req.PriceCents,
		Currency:          defaultString(strings.ToUpper(strings.TrimSpace(req.Currency)), "CNY"),
		MarketplaceListed: req.MarketplaceListed,
		ItemCount:         0,
		UpdatedAt:         now,
	}

	if err := h.savePlatformKnowledgeBase(c.Request.Context(), item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "platform knowledge base was not persisted"})
		return
	}

	h.mu.Lock()
	h.platformKnowledgeBases = append([]model.PlatformKnowledgeBase{item}, h.platformKnowledgeBases...)
	h.mu.Unlock()
	c.JSON(http.StatusCreated, item)
}

func (h *WorkspaceHandler) AdminUpdatePlatformKnowledgeBase(c *gin.Context) {
	knowledgeBaseID := strings.TrimSpace(c.Param("knowledgeBaseId"))
	if knowledgeBaseID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "knowledgeBaseId is required"})
		return
	}

	var req createPlatformKnowledgeBaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	now := time.Now().UTC()
	h.mu.Lock()
	var updated model.PlatformKnowledgeBase
	for index := range h.platformKnowledgeBases {
		item := &h.platformKnowledgeBases[index]
		if item.ID != knowledgeBaseID {
			continue
		}
		item.Name = name
		item.Description = strings.TrimSpace(req.Description)
		item.Category = defaultString(strings.TrimSpace(req.Category), "general")
		item.PriceCents = req.PriceCents
		item.Currency = defaultString(strings.ToUpper(strings.TrimSpace(req.Currency)), "CNY")
		item.MarketplaceListed = req.MarketplaceListed
		item.UpdatedAt = now
		updated = *item
		break
	}
	h.mu.Unlock()

	if updated.ID == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "platform knowledge base not found"})
		return
	}
	if err := h.savePlatformKnowledgeBase(c.Request.Context(), updated); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "platform knowledge base was not persisted"})
		return
	}

	c.JSON(http.StatusOK, updated)
}

func (h *WorkspaceHandler) AdminListPlatformKnowledgeItems(c *gin.Context) {
	h.mu.RLock()
	items := append([]model.PlatformKnowledgeItem(nil), h.platformKnowledgeItems...)
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) AdminCreatePlatformKnowledgeItem(c *gin.Context) {
	var req createPlatformKnowledgeItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	knowledgeBaseIDs := cleanKnowledgeBaseIDs(req.KnowledgeBaseID, req.KnowledgeBaseIDs)
	title := strings.TrimSpace(req.Title)
	content := strings.TrimSpace(req.Content)
	if len(knowledgeBaseIDs) == 0 || title == "" || content == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "knowledgeBaseIds, title and content are required"})
		return
	}

	now := time.Now().UTC()
	item := model.PlatformKnowledgeItem{
		ID:               fmt.Sprintf("pki_%d", now.UnixNano()),
		KnowledgeBaseIDs: knowledgeBaseIDs,
		Type:             defaultString(strings.TrimSpace(req.Type), "note"),
		Title:            title,
		Content:          content,
		Enabled:          optionalBool(req.Enabled, true),
		UpdatedAt:        now,
	}

	h.mu.RLock()
	if !h.hasPlatformKnowledgeBasesLocked(knowledgeBaseIDs) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "platform knowledge base not found"})
		return
	}
	h.mu.RUnlock()

	if err := h.savePlatformKnowledgeItem(c.Request.Context(), item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "platform knowledge item was not persisted"})
		return
	}

	h.mu.Lock()
	h.platformKnowledgeItems = append([]model.PlatformKnowledgeItem{item}, h.platformKnowledgeItems...)
	h.recountPlatformKnowledgeBaseItemsLocked()
	h.mu.Unlock()
	c.JSON(http.StatusCreated, item)
}

func (h *WorkspaceHandler) AdminUpdatePlatformKnowledgeItem(c *gin.Context) {
	knowledgeItemID := strings.TrimSpace(c.Param("knowledgeItemId"))
	if knowledgeItemID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "knowledgeItemId is required"})
		return
	}

	var req createPlatformKnowledgeItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	knowledgeBaseIDs := cleanKnowledgeBaseIDs(req.KnowledgeBaseID, req.KnowledgeBaseIDs)
	title := strings.TrimSpace(req.Title)
	content := strings.TrimSpace(req.Content)
	if len(knowledgeBaseIDs) == 0 || title == "" || content == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "knowledgeBaseIds, title and content are required"})
		return
	}

	now := time.Now().UTC()
	h.mu.RLock()
	if !h.hasPlatformKnowledgeBasesLocked(knowledgeBaseIDs) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "platform knowledge base not found"})
		return
	}
	h.mu.RUnlock()

	var updated model.PlatformKnowledgeItem
	h.mu.Lock()
	for index := range h.platformKnowledgeItems {
		item := &h.platformKnowledgeItems[index]
		if item.ID != knowledgeItemID {
			continue
		}
		item.KnowledgeBaseIDs = knowledgeBaseIDs
		item.Type = defaultString(strings.TrimSpace(req.Type), "note")
		item.Title = title
		item.Content = content
		item.Enabled = optionalBool(req.Enabled, true)
		item.UpdatedAt = now
		h.recountPlatformKnowledgeBaseItemsLocked()
		updated = *item
		break
	}
	h.mu.Unlock()

	if updated.ID == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "platform knowledge item not found"})
		return
	}
	if err := h.savePlatformKnowledgeItem(c.Request.Context(), updated); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "platform knowledge item was not persisted"})
		return
	}

	c.JSON(http.StatusOK, updated)
}

func (h *WorkspaceHandler) AdminListMediaPlatforms(c *gin.Context) {
	h.ListMediaPlatforms(c)
}

func (h *WorkspaceHandler) AdminCreateMediaPlatform(c *gin.Context) {
	var req createMediaPlatformRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	name := strings.TrimSpace(req.Name)
	platformType := strings.TrimSpace(req.Type)
	if name == "" || platformType == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name and type are required"})
		return
	}
	if !supportedMediaPlatformType(platformType) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media platform type is not supported"})
		return
	}

	h.mu.RLock()
	for _, platform := range h.platforms {
		if platform.Type == platformType {
			h.mu.RUnlock()
			c.JSON(http.StatusConflict, gin.H{"error": "media platform type already exists"})
			return
		}
	}
	h.mu.RUnlock()

	platform := model.MediaPlatform{
		ID:                 fmt.Sprintf("plt_%d", time.Now().UTC().UnixNano()),
		Name:               name,
		Type:               platformType,
		Enabled:            req.Enabled,
		SupportsArticle:    req.SupportsArticle,
		SupportsImage:      req.SupportsImage,
		SupportsScheduling: req.SupportsScheduling,
		CredentialFields:   cleanKeywords(req.CredentialFields),
		Capabilities:       req.Capabilities,
	}
	if platform.Type == xiaohongshu.PlatformType && platform.ID != "plt_xiaohongshu" {
		platform.ID = "plt_xiaohongshu"
	}
	if platform.Type == xiaohongshu.PlatformType && len(platform.CredentialFields) == 0 {
		platform.CredentialFields = []string{"qrLogin"}
	}
	platform.EnsureCapabilities()

	if err := h.saveMediaPlatform(c.Request.Context(), platform); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media platform was not persisted"})
		return
	}

	h.mu.Lock()
	h.platforms = append([]model.MediaPlatform{platform}, h.platforms...)
	h.mu.Unlock()
	c.JSON(http.StatusCreated, platform)
}

func (h *WorkspaceHandler) AdminUpdateMediaPlatform(c *gin.Context) {
	platformID := strings.TrimSpace(c.Param("platformId"))
	if platformID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "platformId is required"})
		return
	}

	var req createMediaPlatformRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	name := strings.TrimSpace(req.Name)
	platformType := strings.TrimSpace(req.Type)
	if name == "" || platformType == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name and type are required"})
		return
	}
	if !supportedMediaPlatformType(platformType) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media platform type is not supported"})
		return
	}

	h.mu.RLock()
	platformIndex := -1
	for index, platform := range h.platforms {
		if platform.ID == platformID {
			platformIndex = index
			continue
		}
		if platform.Type == platformType {
			h.mu.RUnlock()
			c.JSON(http.StatusConflict, gin.H{"error": "media platform type already exists"})
			return
		}
	}
	if platformIndex == -1 {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "media platform not found"})
		return
	}
	h.mu.RUnlock()

	updated := model.MediaPlatform{
		ID:                 platformID,
		Name:               name,
		Type:               platformType,
		Enabled:            req.Enabled,
		SupportsArticle:    req.SupportsArticle,
		SupportsImage:      req.SupportsImage,
		SupportsScheduling: req.SupportsScheduling,
		CredentialFields:   cleanKeywords(req.CredentialFields),
		Capabilities:       req.Capabilities,
	}
	if updated.Type == xiaohongshu.PlatformType && len(updated.CredentialFields) == 0 {
		updated.CredentialFields = []string{"qrLogin"}
	}
	updated.EnsureCapabilities()
	if err := h.saveMediaPlatform(c.Request.Context(), updated); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media platform was not persisted"})
		return
	}

	h.mu.Lock()
	h.platforms[platformIndex] = updated
	h.mu.Unlock()
	c.JSON(http.StatusOK, updated)
}

func (h *WorkspaceHandler) AdminListMediaAccounts(c *gin.Context) {
	h.mu.RLock()
	items := append([]model.MediaAccount(nil), h.accounts...)
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) AdminGetAIConfig(c *gin.Context) {
	c.JSON(http.StatusOK, h.aiConfig.Public())
}

func (h *WorkspaceHandler) AdminUpdateAIConfig(c *gin.Context) {
	var req updateAIConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	provider := strings.TrimSpace(strings.ToLower(req.Provider))
	if provider == "" {
		provider = ai.ProviderMock
	}
	if provider != ai.ProviderMock && provider != ai.ProviderOpenAI {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported AI provider"})
		return
	}
	embeddingProvider := strings.TrimSpace(strings.ToLower(req.EmbeddingProvider))
	if embeddingProvider == "" {
		embeddingProvider = ai.ProviderMock
	}
	if embeddingProvider != ai.ProviderMock && embeddingProvider != ai.ProviderOpenAI && embeddingProvider != ai.ProviderGemini {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported embedding provider"})
		return
	}

	next := ai.Config{
		Provider:            provider,
		OpenAIAPIKey:        strings.TrimSpace(req.OpenAIAPIKey),
		OpenAIBaseURL:       strings.TrimSpace(req.OpenAIBaseURL),
		OpenAIModel:         strings.TrimSpace(req.OpenAIModel),
		EmbeddingProvider:   embeddingProvider,
		EmbeddingModel:      strings.TrimSpace(req.EmbeddingModel),
		EmbeddingDimensions: req.EmbeddingDimensions,
		GeminiAPIKey:        strings.TrimSpace(req.EmbeddingAPIKey),
		RequestTimeout:      req.RequestTimeoutSeconds,
		GenerationPipeline:  req.GenerationPipeline,
	}
	current := h.aiConfig.Snapshot()
	if next.OpenAIAPIKey == "" && !req.ClearAPIKey {
		next.OpenAIAPIKey = current.OpenAIAPIKey
	}
	if req.ClearAPIKey {
		next.OpenAIAPIKey = ""
	}
	if next.GeminiAPIKey == "" && !req.ClearEmbeddingAPIKey {
		next.GeminiAPIKey = current.GeminiAPIKey
	}
	if req.ClearEmbeddingAPIKey {
		next.GeminiAPIKey = ""
	}
	updated := ai.NewRuntimeConfig(next).Snapshot()
	if h.db != nil && h.db.SQL() != nil {
		persistCtx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()
		if err := systemconfig.SaveAIConfig(persistCtx, h.db, updated, req.ClearAPIKey, req.ClearEmbeddingAPIKey, middleware.CurrentUserID(c)); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "AI config was not persisted"})
			return
		}
	}
	h.aiConfig.Update(updated, req.ClearAPIKey, req.ClearEmbeddingAPIKey)

	c.JSON(http.StatusOK, ai.NewRuntimeConfig(updated).Public())
}

func (h *WorkspaceHandler) requirePlatformAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := middleware.CurrentUserID(c)

		h.mu.RLock()
		user, ok := h.userByID(userID)
		h.mu.RUnlock()

		if !ok || !user.IsPlatformAdmin {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "platform admin access required"})
			return
		}

		c.Next()
	}
}

func (h *WorkspaceHandler) seedDatabase(ctx context.Context) bool {
	dbCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := h.db.SeedWorkspaceData(
		dbCtx,
		h.users,
		h.workspaces,
		h.members,
		h.knowledgeBases,
		h.knowledgeItems,
		h.platformKnowledgeBases,
		h.platformKnowledgeItems,
		h.platforms,
		h.accounts,
		h.contents,
		h.schedules,
		h.jobs,
	); err != nil {
		log.Printf("database seed failed: %v", err)
		return false
	}
	return true
}

func (h *WorkspaceHandler) databaseSnapshotMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !h.loadDatabaseSnapshot(c.Request.Context()) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "database snapshot load failed"})
			return
		}
		c.Next()
	}
}

func (h *WorkspaceHandler) loadDatabaseSnapshot(ctx context.Context) bool {
	if h.db == nil || h.db.SQL() == nil {
		return true
	}

	h.purgeExpiredKnowledgeTrash(ctx)

	dbCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	snapshot, err := h.db.LoadSnapshot(dbCtx)
	if err != nil {
		log.Printf("database snapshot load failed: %v", err)
		return false
	}
	skillSnapshot, skillErr := h.loadSkillPackageSnapshot(ctx)
	if skillErr != nil {
		log.Printf("skill package snapshot load skipped: %v", skillErr)
	}

	h.mu.Lock()
	h.users = snapshot.Users
	h.subscriptionPlans = snapshot.SubscriptionPlans
	h.workspaces = snapshot.Workspaces
	h.members = snapshot.Members
	h.knowledgeBases = snapshot.KnowledgeBases
	h.knowledgeItems = snapshot.KnowledgeItems
	h.knowledgeAssets = snapshot.KnowledgeAssets
	h.knowledgeChunks = snapshot.KnowledgeChunks
	h.knowledgeProcessingTasks = snapshot.KnowledgeProcessingTasks
	h.platformKnowledgeBases = snapshot.PlatformKnowledgeBases
	h.platformKnowledgeItems = snapshot.PlatformKnowledgeItems
	h.platforms = snapshot.Platforms
	h.accounts = snapshot.Accounts
	h.contents = snapshot.Contents
	h.contentVariants = snapshot.ContentVariants
	h.schedules = snapshot.Schedules
	h.jobs = snapshot.Jobs
	h.generations = snapshot.Generations
	h.tokenUsageEvents = snapshot.TokenUsageEvents
	h.campaigns = snapshot.Campaigns
	h.agentSessions = snapshot.AgentSessions
	h.agentMessages = snapshot.AgentMessages
	h.campaignWorkflows = snapshot.CampaignWorkflows
	h.campaignWorkflowNodes = snapshot.CampaignWorkflowNodes
	h.campaignWorkflowActions = snapshot.CampaignWorkflowActions
	h.campaignWorkflowArtifacts = snapshot.CampaignWorkflowArtifacts
	h.campaignTopics = snapshot.CampaignTopics
	h.campaignCalendarItems = snapshot.CampaignCalendarItems
	h.campaignMetrics = snapshot.CampaignMetrics
	h.campaignRollups = snapshot.CampaignRollups
	h.brandAssets = snapshot.BrandAssets
	h.brandGuardrails = snapshot.BrandGuardrails
	h.approvalWorkflows = snapshot.ApprovalWorkflows
	h.approvalTasks = snapshot.ApprovalTasks
	h.complianceChecks = snapshot.ComplianceChecks
	h.agencyClientRelations = snapshot.AgencyClientRelations
	h.reportPackages = snapshot.ReportPackages
	h.strategyRecommendations = snapshot.StrategyRecommendations
	h.skillPackages = []model.SkillPackage{}
	h.skillPackageVersions = []model.SkillPackageVersion{}
	h.skillPackageAssets = []model.SkillPackageAsset{}
	h.skillPackageExamples = []model.SkillPackageExample{}
	h.skillPackageReviews = []model.SkillPackageReview{}
	h.skillEntitlements = []model.WorkspaceSkillEntitlement{}
	h.skillUsageMetrics = []model.SkillPackageUsageMetric{}
	h.skillRevenueMetrics = []model.SkillPackageRevenueMetric{}
	if skillErr == nil {
		h.skillPackages = skillSnapshot.Packages
		h.skillPackageVersions = skillSnapshot.Versions
		h.skillPackageAssets = skillSnapshot.Assets
		h.skillPackageExamples = skillSnapshot.Examples
		h.skillPackageReviews = skillSnapshot.Reviews
		h.skillEntitlements = skillSnapshot.Entitlements
		h.skillUsageMetrics = skillSnapshot.UsageMetrics
		h.skillRevenueMetrics = skillSnapshot.RevenueMetric
	}
	h.mu.Unlock()

	return true
}

func (h *WorkspaceHandler) createLoginSession(ctx context.Context, userID string) (string, error) {
	token, err := secureRandomID("gp")
	if err != nil {
		return "", err
	}
	if h.db == nil || h.db.SQL() == nil {
		h.mu.Lock()
		h.userSessions[token] = userID
		h.mu.Unlock()
		return token, nil
	}

	expiresAt := time.Now().UTC().AddDate(0, 0, 30)
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := h.db.CreateUserSession(dbCtx, token, userID, &expiresAt); err != nil {
		return "", err
	}
	return token, nil
}

func (h *WorkspaceHandler) ResolveUserSession(_ context.Context, token string) (string, bool, error) {
	h.mu.RLock()
	userID, ok := h.userSessions[token]
	h.mu.RUnlock()
	return userID, ok, nil
}

func secureRandomID(prefix string) (string, error) {
	data := make([]byte, 24)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s_%x", prefix, data), nil
}

func (h *WorkspaceHandler) authorizedWorkspaceID(c *gin.Context) (string, bool) {
	userID := middleware.CurrentUserID(c)
	workspaceID := middleware.CurrentWorkspaceID(c)

	h.mu.RLock()
	defer h.mu.RUnlock()

	if workspaceID == "" {
		workspaces := h.workspacesForUser(userID)
		if len(workspaces) == 0 {
			c.JSON(http.StatusForbidden, gin.H{"error": "workspace access denied"})
			return "", false
		}
		return workspaces[0].ID, true
	}

	if !h.userCanAccessWorkspace(userID, workspaceID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "workspace access denied"})
		return "", false
	}

	return workspaceID, true
}

func (h *WorkspaceHandler) userByID(userID string) (model.User, bool) {
	for _, user := range h.users {
		if user.ID == userID {
			return user, true
		}
	}
	return model.User{}, false
}

func (h *WorkspaceHandler) subscriptionPlanByID(planID model.SubscriptionPlanID) (model.SubscriptionPlan, bool) {
	for _, plan := range h.subscriptionPlans {
		if plan.ID == planID {
			return plan, true
		}
	}
	return model.SubscriptionPlan{}, false
}

func (h *WorkspaceHandler) subscriptionPlanByTierLocked(tier model.SubscriptionTier) (model.SubscriptionPlan, bool) {
	for _, plan := range h.subscriptionPlans {
		if plan.Tier == tier && plan.Enabled {
			return plan, true
		}
	}
	for _, plan := range h.subscriptionPlans {
		if plan.ID == model.SubscriptionPlanFree {
			return plan, true
		}
	}
	return model.SubscriptionPlan{ID: model.SubscriptionPlanFree, Tier: model.SubscriptionTierFree, Enabled: true}, false
}

func (h *WorkspaceHandler) emailExistsLocked(email string) bool {
	for _, user := range h.users {
		if strings.EqualFold(user.Email, email) {
			return true
		}
	}
	return false
}

func (h *WorkspaceHandler) workspaceByID(workspaceID string) (model.Workspace, bool) {
	for _, workspace := range h.workspaces {
		if workspace.ID == workspaceID {
			return workspace, true
		}
	}
	return model.Workspace{}, false
}

func (h *WorkspaceHandler) contentByID(workspaceID, contentID string) (model.Content, bool) {
	for _, content := range h.contents {
		if content.WorkspaceID == workspaceID && content.ID == contentID {
			return content, true
		}
	}
	return model.Content{}, false
}

func (h *WorkspaceHandler) mediaAccountByID(workspaceID, accountID string) (model.MediaAccount, bool) {
	for _, account := range h.accounts {
		if account.WorkspaceID == workspaceID && account.ID == accountID {
			return account, true
		}
	}
	return model.MediaAccount{}, false
}

func (h *WorkspaceHandler) mediaPlatformByID(platformID string) (model.MediaPlatform, bool) {
	for _, platform := range h.platforms {
		if platform.ID == platformID {
			return platform, true
		}
	}
	return model.MediaPlatform{}, false
}

func (h *WorkspaceHandler) publishJobByID(workspaceID, jobID string) (model.PublishJob, bool) {
	for _, job := range h.jobs {
		if job.WorkspaceID == workspaceID && job.ID == jobID {
			return job, true
		}
	}
	return model.PublishJob{}, false
}

func (h *WorkspaceHandler) jobSnapshot(workspaceID, jobID string) model.PublishJob {
	h.mu.RLock()
	defer h.mu.RUnlock()
	job, _ := h.publishJobByID(workspaceID, jobID)
	return job
}

func (h *WorkspaceHandler) workspacesForUser(userID string) []model.Workspace {
	workspaceIDs := map[string]bool{}
	for _, member := range h.members {
		if member.UserID == userID {
			workspaceIDs[member.WorkspaceID] = true
		}
	}

	items := make([]model.Workspace, 0, len(workspaceIDs))
	for _, workspace := range h.workspaces {
		if workspaceIDs[workspace.ID] {
			items = append(items, workspace)
		}
	}
	return items
}

func (h *WorkspaceHandler) userCanAccessWorkspace(userID, workspaceID string) bool {
	for _, member := range h.members {
		if member.UserID == userID && member.WorkspaceID == workspaceID {
			return true
		}
	}
	return false
}

func (h *WorkspaceHandler) updateContentStatusLocked(workspaceID, contentID string, status model.ContentStatus) {
	for index := range h.contents {
		content := &h.contents[index]
		if content.WorkspaceID == workspaceID && content.ID == contentID {
			content.Status = status
			content.UpdatedAt = time.Now().UTC()
			return
		}
	}
}

func (h *WorkspaceHandler) updateJobStatusLocked(workspaceID, jobID string, status model.PublishJobStatus, externalURL string, message string) model.PublishJob {
	for index := range h.jobs {
		job := &h.jobs[index]
		if job.WorkspaceID == workspaceID && job.ID == jobID {
			job.Status = status
			if externalURL != "" {
				job.ExternalURL = externalURL
			}
			if message != "" {
				job.LastMessage = message
			}
			return *job
		}
	}
	return model.PublishJob{}
}

func (h *WorkspaceHandler) replacePublishJobLocked(updated model.PublishJob) {
	for index := range h.jobs {
		if h.jobs[index].WorkspaceID == updated.WorkspaceID && h.jobs[index].ID == updated.ID {
			h.jobs[index] = updated
			return
		}
	}
}

func (h *WorkspaceHandler) replacePublishResultLocked(updated model.PublishResultRecord) {
	for index := range h.publishResults {
		if h.publishResults[index].WorkspaceID == updated.WorkspaceID && h.publishResults[index].ID == updated.ID {
			h.publishResults[index] = updated
			return
		}
	}
	h.publishResults = append(h.publishResults, updated)
}

func (h *WorkspaceHandler) upsertPublishJobLocked(updated model.PublishJob) {
	for index := range h.jobs {
		if h.jobs[index].WorkspaceID == updated.WorkspaceID && h.jobs[index].ID == updated.ID {
			h.jobs[index] = updated
			return
		}
	}
	h.jobs = append([]model.PublishJob{updated}, h.jobs...)
}

func (h *WorkspaceHandler) replaceContentLocked(updated model.Content) {
	for index := range h.contents {
		if h.contents[index].WorkspaceID == updated.WorkspaceID && h.contents[index].ID == updated.ID {
			h.contents[index] = updated
			return
		}
	}
}

func (h *WorkspaceHandler) replaceKnowledgeBaseLocked(updated model.KnowledgeBase) {
	for index := range h.knowledgeBases {
		if h.knowledgeBases[index].WorkspaceID == updated.WorkspaceID && h.knowledgeBases[index].ID == updated.ID {
			h.knowledgeBases[index] = updated
			return
		}
	}
}

func (h *WorkspaceHandler) removeKnowledgeBaseLocked(workspaceID string, baseID string) {
	filtered := h.knowledgeBases[:0]
	for _, item := range h.knowledgeBases {
		if item.WorkspaceID == workspaceID && item.ID == baseID {
			continue
		}
		filtered = append(filtered, item)
	}
	h.knowledgeBases = filtered
}

func (h *WorkspaceHandler) removeExpiredKnowledgeTrashLocked(workspaceID string, now time.Time) {
	baseIDs := map[string]bool{}
	filteredBases := h.knowledgeBases[:0]
	for _, item := range h.knowledgeBases {
		if workspaceID != "" && item.WorkspaceID != workspaceID {
			filteredBases = append(filteredBases, item)
			continue
		}
		if knowledgeTrashExpired(item.DeletedAt, item.DeleteExpiresAt, now) {
			baseIDs[item.ID] = true
			continue
		}
		filteredBases = append(filteredBases, item)
	}
	h.knowledgeBases = filteredBases

	assetIDs := map[string]bool{}
	filteredAssets := h.knowledgeAssets[:0]
	for _, item := range h.knowledgeAssets {
		if workspaceID != "" && item.WorkspaceID != workspaceID {
			filteredAssets = append(filteredAssets, item)
			continue
		}
		if knowledgeTrashExpired(item.DeletedAt, item.DeleteExpiresAt, now) {
			assetIDs[item.ID] = true
			continue
		}
		if len(baseIDs) > 0 {
			next := item
			for baseID := range baseIDs {
				next.KnowledgeBaseIDs = removeString(next.KnowledgeBaseIDs, baseID)
			}
			filteredAssets = append(filteredAssets, next)
			continue
		}
		filteredAssets = append(filteredAssets, item)
	}
	h.knowledgeAssets = filteredAssets

	filteredChunks := h.knowledgeChunks[:0]
	for _, item := range h.knowledgeChunks {
		if workspaceID != "" && item.WorkspaceID != workspaceID {
			filteredChunks = append(filteredChunks, item)
			continue
		}
		if assetIDs[item.AssetID] {
			continue
		}
		if len(baseIDs) > 0 {
			next := item
			for baseID := range baseIDs {
				next.KnowledgeBaseIDs = removeString(next.KnowledgeBaseIDs, baseID)
			}
			filteredChunks = append(filteredChunks, next)
			continue
		}
		filteredChunks = append(filteredChunks, item)
	}
	h.knowledgeChunks = filteredChunks

	filteredTasks := h.knowledgeProcessingTasks[:0]
	for _, item := range h.knowledgeProcessingTasks {
		if workspaceID != "" && item.WorkspaceID != workspaceID {
			filteredTasks = append(filteredTasks, item)
			continue
		}
		if assetIDs[item.AssetID] {
			continue
		}
		filteredTasks = append(filteredTasks, item)
	}
	h.knowledgeProcessingTasks = filteredTasks
}

func (h *WorkspaceHandler) recountKnowledgeBaseItemsLocked(workspaceID string) {
	counts := map[string]int{}
	for _, item := range h.knowledgeAssets {
		if workspaceID != "" && item.WorkspaceID != workspaceID {
			continue
		}
		if isKnowledgeAssetTrashed(item) {
			continue
		}
		for _, knowledgeBaseID := range item.KnowledgeBaseIDs {
			counts[knowledgeBaseID]++
		}
	}

	now := time.Now().UTC()
	for index := range h.knowledgeBases {
		item := &h.knowledgeBases[index]
		if workspaceID != "" && item.WorkspaceID != workspaceID {
			continue
		}
		item.ItemCount = counts[item.ID]
		item.UpdatedAt = now
	}
}

func (h *WorkspaceHandler) ensureLegacyKnowledgeAssetsLocked(now time.Time) {
	assetIDs := make(map[string]bool, len(h.knowledgeAssets))
	chunkIDs := make(map[string]bool, len(h.knowledgeChunks))
	for _, item := range h.knowledgeAssets {
		assetIDs[item.ID] = true
	}
	for _, item := range h.knowledgeChunks {
		chunkIDs[item.ID] = true
	}

	for _, item := range h.knowledgeItems {
		assetID := legacyKnowledgeAssetID(item.ID)
		chunkID := legacyKnowledgeChunkID(item.ID)
		updatedAt := item.UpdatedAt
		if updatedAt.IsZero() {
			updatedAt = now
		}
		if !assetIDs[assetID] {
			h.knowledgeAssets = append(h.knowledgeAssets, model.KnowledgeAsset{
				ID:               assetID,
				WorkspaceID:      item.WorkspaceID,
				KnowledgeBaseIDs: append([]string(nil), item.KnowledgeBaseIDs...),
				Title:            item.Title,
				AssetType:        defaultString(item.Type, "legacy_item"),
				MimeType:         "text/markdown",
				OriginalFilename: item.Title + ".md",
				StorageKey:       "legacy:" + item.ID,
				Status:           "ready",
				Progress:         100,
				ExtractedText:    item.Content,
				Metadata: map[string]any{
					"legacyKnowledgeItemId": item.ID,
					"legacyType":            item.Type,
					"migratedFrom":          "knowledge_items",
				},
				CreatedAt: updatedAt,
				UpdatedAt: updatedAt,
			})
			assetIDs[assetID] = true
		}
		if !chunkIDs[chunkID] {
			h.knowledgeChunks = append(h.knowledgeChunks, model.KnowledgeChunk{
				ID:               chunkID,
				AssetID:          assetID,
				WorkspaceID:      item.WorkspaceID,
				KnowledgeBaseIDs: append([]string(nil), item.KnowledgeBaseIDs...),
				ChunkIndex:       0,
				Title:            item.Title,
				Content:          item.Content,
				SearchText:       strings.TrimSpace(item.Title + "\n" + item.Content),
				Metadata: map[string]any{
					"legacyKnowledgeItemId": item.ID,
					"legacyType":            item.Type,
					"migratedFrom":          "knowledge_items",
					"type":                  item.Type,
				},
				Enabled:         item.Enabled,
				EmbeddingStatus: "skipped",
				UpdatedAt:       updatedAt,
			})
			chunkIDs[chunkID] = true
		}
	}
}

func legacyKnowledgeAssetID(itemID string) string {
	return "kba_legacy_" + itemID
}

func legacyKnowledgeChunkID(itemID string) string {
	return "kbc_legacy_" + itemID + "_0000"
}

func (h *WorkspaceHandler) hasKnowledgeBasesLocked(workspaceID string, knowledgeBaseIDs []string) bool {
	for _, knowledgeBaseID := range knowledgeBaseIDs {
		found := false
		for _, item := range h.knowledgeBases {
			if item.WorkspaceID == workspaceID && item.ID == knowledgeBaseID && !isKnowledgeBaseTrashed(item) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (h *WorkspaceHandler) knowledgeBaseByIDLocked(workspaceID string, baseID string) (model.KnowledgeBase, bool) {
	for _, item := range h.knowledgeBases {
		if item.WorkspaceID == workspaceID && item.ID == baseID {
			return item, true
		}
	}
	return model.KnowledgeBase{}, false
}

func filterActiveKnowledgeBases(items []model.KnowledgeBase) []model.KnowledgeBase {
	filtered := make([]model.KnowledgeBase, 0, len(items))
	for _, item := range items {
		if !isKnowledgeBaseTrashed(item) {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func filterTrashedKnowledgeBases(items []model.KnowledgeBase) []model.KnowledgeBase {
	filtered := make([]model.KnowledgeBase, 0, len(items))
	for _, item := range items {
		if isKnowledgeBaseTrashed(item) {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func isKnowledgeBaseTrashed(item model.KnowledgeBase) bool {
	return item.DeletedAt != nil || item.Status == "trashed"
}

func isKnowledgeAssetTrashed(item model.KnowledgeAsset) bool {
	return item.DeletedAt != nil
}

func knowledgeTrashExpired(deletedAt *time.Time, expiresAt *time.Time, now time.Time) bool {
	return deletedAt != nil && expiresAt != nil && !expiresAt.After(now)
}

func restoredKnowledgeAssetStatus(item model.KnowledgeAsset) string {
	if raw, ok := item.Metadata["previousStatus"].(string); ok {
		value := strings.TrimSpace(raw)
		if value != "" && value != "archived" {
			return value
		}
	}
	if item.Progress >= 100 && strings.TrimSpace(item.ErrorMessage) == "" {
		return "ready"
	}
	return "processing"
}

func removeString(values []string, target string) []string {
	next := values[:0]
	for _, value := range values {
		if value == target {
			continue
		}
		next = append(next, value)
	}
	return next
}

func (h *WorkspaceHandler) bumpPlatformKnowledgeBaseCount(knowledgeBaseID string, delta int) {
	for index := range h.platformKnowledgeBases {
		item := &h.platformKnowledgeBases[index]
		if item.ID == knowledgeBaseID {
			item.ItemCount += delta
			if item.ItemCount < 0 {
				item.ItemCount = 0
			}
			item.UpdatedAt = time.Now().UTC()
			return
		}
	}
}

func (h *WorkspaceHandler) recountPlatformKnowledgeBaseItemsLocked() {
	counts := map[string]int{}
	for _, item := range h.platformKnowledgeItems {
		for _, knowledgeBaseID := range item.KnowledgeBaseIDs {
			counts[knowledgeBaseID]++
		}
	}

	now := time.Now().UTC()
	for index := range h.platformKnowledgeBases {
		item := &h.platformKnowledgeBases[index]
		item.ItemCount = counts[item.ID]
		item.UpdatedAt = now
	}
}

func (h *WorkspaceHandler) hasPlatformKnowledgeBasesLocked(knowledgeBaseIDs []string) bool {
	for _, knowledgeBaseID := range knowledgeBaseIDs {
		if !hasPlatformKnowledgeBase(h.platformKnowledgeBases, knowledgeBaseID) {
			return false
		}
	}
	return true
}

func (h *WorkspaceHandler) touchPlatformKnowledgeBase(knowledgeBaseID string, updatedAt time.Time) {
	for index := range h.platformKnowledgeBases {
		item := &h.platformKnowledgeBases[index]
		if item.ID == knowledgeBaseID {
			item.UpdatedAt = updatedAt
			return
		}
	}
}

func (h *WorkspaceHandler) retrieveKnowledgeChunksLocked(workspaceID string, knowledgeBaseIDs []string, keywords []string, limit int) []ai.KnowledgeChunk {
	return h.retrieveAssetKnowledgeChunksLocked(workspaceID, knowledgeBaseIDs, keywords, limit)
}

func (h *WorkspaceHandler) retrieveKnowledgeChunks(ctx context.Context, workspaceID string, userID string, knowledgeBaseIDs []string, keywords []string, keywordPrompt string, limit int) ([]ai.KnowledgeChunk, []string) {
	warnings := []string{}
	query := knowledgeRetrievalQuery(keywords, keywordPrompt)
	provider := h.aiConfig.EmbeddingProvider()
	if provider != nil && h.db != nil && h.db.SQL() != nil && strings.TrimSpace(query) != "" {
		response, err := provider.EmbedText(ctx, ai.EmbeddingRequest{
			WorkspaceID: workspaceID,
			UserID:      userID,
			Input:       query,
		})
		if err != nil {
			warnings = append(warnings, "语义检索向量生成失败，已回退到关键词检索。")
		} else if response.Dimensions > 0 {
			dbCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			items, searchErr := h.db.SearchKnowledgeChunksByEmbedding(dbCtx, workspaceID, knowledgeBaseIDs, response.Embedding, response.Provider, response.Model, response.Dimensions, limit)
			cancel()
			if searchErr != nil {
				warnings = append(warnings, "语义检索查询失败，已回退到关键词检索。")
			} else if len(items) > 0 {
				return aiKnowledgeChunksFromModel(items, limit), warnings
			} else {
				warnings = append(warnings, "语义检索未命中已向量化片段，已回退到关键词检索。")
			}
		}
	}

	h.mu.RLock()
	chunks := h.retrieveKnowledgeChunksLocked(workspaceID, knowledgeBaseIDs, keywords, limit)
	h.mu.RUnlock()
	return chunks, warnings
}

func (h *WorkspaceHandler) retrieveAssetKnowledgeChunksLocked(workspaceID string, knowledgeBaseIDs []string, keywords []string, limit int) []ai.KnowledgeChunk {
	type scoredChunk struct {
		score int
		item  model.KnowledgeChunk
	}

	readyAssets := map[string]bool{}
	for _, asset := range h.knowledgeAssets {
		if asset.WorkspaceID == workspaceID && asset.Status == "ready" && !isKnowledgeAssetTrashed(asset) {
			readyAssets[asset.ID] = true
		}
	}

	scored := []scoredChunk{}
	for _, item := range h.knowledgeChunks {
		if item.WorkspaceID != workspaceID || !item.Enabled {
			continue
		}
		if len(knowledgeBaseIDs) > 0 && !intersectsString(item.KnowledgeBaseIDs, knowledgeBaseIDs) {
			continue
		}
		if item.AssetID != "" && !readyAssets[item.AssetID] {
			continue
		}
		if strings.TrimSpace(item.Content) == "" {
			continue
		}
		score := assetKnowledgeChunkScore(item, keywords)
		if score > 0 {
			scored = append(scored, scoredChunk{score: score, item: item})
		}
	}

	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].item.UpdatedAt.After(scored[j].item.UpdatedAt)
	})

	if limit <= 0 || limit > len(scored) {
		limit = len(scored)
	}

	chunks := make([]ai.KnowledgeChunk, 0, limit)
	for _, item := range scored[:limit] {
		chunks = append(chunks, ai.KnowledgeChunk{
			ID:               item.item.ID,
			KnowledgeBaseIDs: append([]string(nil), item.item.KnowledgeBaseIDs...),
			Type:             assetKnowledgeChunkType(item.item),
			Title:            item.item.Title,
			Content:          item.item.Content,
		})
	}
	return chunks
}

func knowledgeRetrievalQuery(keywords []string, keywordPrompt string) string {
	parts := cleanKeywords(keywords)
	if strings.TrimSpace(keywordPrompt) != "" {
		parts = append(parts, strings.TrimSpace(keywordPrompt))
	}
	return strings.Join(parts, "\n")
}

func aiKnowledgeChunksFromModel(items []model.KnowledgeChunk, limit int) []ai.KnowledgeChunk {
	if limit <= 0 || limit > len(items) {
		limit = len(items)
	}
	chunks := make([]ai.KnowledgeChunk, 0, limit)
	for _, item := range items[:limit] {
		chunks = append(chunks, ai.KnowledgeChunk{
			ID:               item.ID,
			KnowledgeBaseIDs: append([]string(nil), item.KnowledgeBaseIDs...),
			Type:             assetKnowledgeChunkType(item),
			Title:            item.Title,
			Content:          item.Content,
		})
	}
	return chunks
}

func assetKnowledgeChunkScore(item model.KnowledgeChunk, keywords []string) int {
	title := strings.ToLower(item.Title)
	searchText := strings.ToLower(item.SearchText)
	content := strings.ToLower(item.Content)
	summary := strings.ToLower(item.Summary)
	tags := strings.ToLower(strings.Join(item.Tags, " "))
	score := 0
	for _, keyword := range keywords {
		keyword = strings.ToLower(strings.TrimSpace(keyword))
		if keyword == "" {
			continue
		}
		if strings.Contains(title, keyword) {
			score += 8
		}
		if strings.Contains(tags, keyword) {
			score += 6
		}
		if strings.Contains(searchText, keyword) {
			score += 5
		}
		if strings.Contains(summary, keyword) {
			score += 3
		}
		if strings.Contains(content, keyword) {
			score++
		}
	}
	return score
}

func assetKnowledgeChunkType(item model.KnowledgeChunk) string {
	if value, ok := item.Metadata["type"].(string); ok {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	if value, ok := item.Metadata["sourceType"].(string); ok {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return "asset_chunk"
}

func knowledgeChunkIDs(chunks []ai.KnowledgeChunk) []string {
	ids := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		ids = append(ids, chunk.ID)
	}
	return ids
}

func (h *WorkspaceHandler) recordGeneration(ctx context.Context, item model.GenerationRequest) {
	h.mu.Lock()
	h.generations = append([]model.GenerationRequest{item}, h.generations...)
	h.mu.Unlock()

	if h.db == nil || h.db.SQL() == nil {
		return
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := h.db.SaveGenerationRequest(dbCtx, item); err != nil {
		log.Printf("generation request log was not persisted: %v", err)
	}
}

func (h *WorkspaceHandler) recordSkillPackageUsage(ctx context.Context, item model.SkillPackageUsageMetric) {
	h.mu.Lock()
	h.skillUsageMetrics = append([]model.SkillPackageUsageMetric{item}, h.skillUsageMetrics...)
	h.mu.Unlock()

	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := h.db.RecordSkillPackageUsageMetric(dbCtx, item); err != nil {
		log.Printf("skill package usage metric was not persisted: %v", err)
	}
}

func (h *WorkspaceHandler) saveContent(ctx context.Context, item model.Content) error {
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveContent(dbCtx, item)
}

func (h *WorkspaceHandler) saveKnowledgeBase(ctx context.Context, item model.KnowledgeBase) error {
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveKnowledgeBase(dbCtx, item)
}

func (h *WorkspaceHandler) trashKnowledgeBase(ctx context.Context, workspaceID string, baseID string, deletedAt time.Time, deleteExpiresAt time.Time) error {
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.TrashKnowledgeBase(dbCtx, workspaceID, baseID, deletedAt, deleteExpiresAt)
}

func (h *WorkspaceHandler) restoreKnowledgeBase(ctx context.Context, workspaceID string, baseID string, updatedAt time.Time) error {
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.RestoreKnowledgeBase(dbCtx, workspaceID, baseID, updatedAt)
}

func (h *WorkspaceHandler) deleteKnowledgeBase(ctx context.Context, workspaceID string, baseID string) error {
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.DeleteKnowledgeBase(dbCtx, workspaceID, baseID)
}

func (h *WorkspaceHandler) purgeExpiredKnowledgeTrash(ctx context.Context) (int, int) {
	dbCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	baseCount, assetCount, err := h.db.PurgeExpiredKnowledgeTrash(dbCtx, time.Now().UTC())
	if err != nil {
		log.Printf("knowledge trash purge failed: %v", err)
		return 0, 0
	}
	return baseCount, assetCount
}

func (h *WorkspaceHandler) savePlatformKnowledgeBase(ctx context.Context, item model.PlatformKnowledgeBase) error {
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SavePlatformKnowledgeBase(dbCtx, item)
}

func (h *WorkspaceHandler) savePlatformKnowledgeItem(ctx context.Context, item model.PlatformKnowledgeItem) error {
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SavePlatformKnowledgeItem(dbCtx, item)
}

func (h *WorkspaceHandler) saveMediaPlatform(ctx context.Context, item model.MediaPlatform) error {
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveMediaPlatform(dbCtx, item)
}

func (h *WorkspaceHandler) saveMediaAccount(ctx context.Context, item model.MediaAccount) error {
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveMediaAccount(dbCtx, item)
}

func (h *WorkspaceHandler) mediaAccountDeleteBlockers(ctx context.Context, workspaceID string, accountID string) ([]string, error) {
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return h.db.MediaAccountDeleteBlockers(dbCtx, workspaceID, accountID)
	}

	h.mu.RLock()
	defer h.mu.RUnlock()
	blockers := []string{}
	if count := countPublishSchedulesForMediaAccount(h.schedules, workspaceID, accountID); count > 0 {
		blockers = append(blockers, fmt.Sprintf("publish_schedules=%d", count))
	}
	if count := countPublishJobsForMediaAccount(h.jobs, workspaceID, accountID); count > 0 {
		blockers = append(blockers, fmt.Sprintf("publish_jobs=%d", count))
	}
	variantCount := 0
	for _, item := range h.contentVariants {
		if item.WorkspaceID == workspaceID && item.MediaAccountID == accountID {
			variantCount++
		}
	}
	if variantCount > 0 {
		blockers = append(blockers, fmt.Sprintf("content_variants=%d", variantCount))
	}
	return blockers, nil
}

func (h *WorkspaceHandler) deleteMediaAccount(ctx context.Context, workspaceID string, accountID string) (bool, error) {
	if h.db == nil || h.db.SQL() == nil {
		return true, nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.DeleteMediaAccount(dbCtx, workspaceID, accountID)
}

func (h *WorkspaceHandler) saveMediaAccountLoginSession(ctx context.Context, item model.MediaAccountLoginSession) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveMediaAccountLoginSession(dbCtx, item)
}

func (h *WorkspaceHandler) renewMediaAccountLoginSession(ctx context.Context, account model.MediaAccount, session model.MediaAccountLoginSession, strategy mediaAuthStrategy, now time.Time) (model.MediaAccountLoginSession, error) {
	if session.CreatedAt.IsZero() {
		session.CreatedAt = now
	}
	expiresAt := loginSessionRenewedExpiresAt(now, session, strategy)
	session.ExpiresAt = expiresAt
	session.UpdatedAt = now

	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if err := h.db.RenewMediaAccountLoginSession(dbCtx, session.ID, expiresAt); err != nil {
			return model.MediaAccountLoginSession{}, err
		}
	}

	updated, ok := h.updateMediaAccountLoginMetadata(session.WorkspaceID, session.AccountID, func(item *model.MediaAccount) {
		item.CredentialMeta["loginSessionExpiresAt"] = expiresAt.Format(time.RFC3339)
		item.CredentialMeta["loginSessionRenewedAt"] = now.Format(time.RFC3339)
		item.CredentialMeta["browserLoginLeaseFile"] = loginSessionLeaseFile(session, account)
		item.LastCheckedAt = now
	})
	if ok {
		account = updated
		if err := h.saveMediaAccount(ctx, updated); err != nil {
			return model.MediaAccountLoginSession{}, err
		}
	}

	// Node watcher 的 deadline 在进程内维护；只更新 DB 会再次造成后端与浏览器进程口径不一致。
	if err := writeMediaAccountLoginLease(loginSessionLeaseFile(session, account), session.ID, expiresAt, now); err != nil {
		return model.MediaAccountLoginSession{}, err
	}
	return session, nil
}

func (h *WorkspaceHandler) latestMediaAccountLoginSession(ctx context.Context, workspaceID string, accountID string) (model.MediaAccountLoginSession, bool, error) {
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return h.db.LatestMediaAccountLoginSession(dbCtx, workspaceID, accountID)
	}

	h.mu.RLock()
	account, ok := h.mediaAccountByID(workspaceID, accountID)
	h.mu.RUnlock()
	if !ok {
		return model.MediaAccountLoginSession{}, false, nil
	}
	return mediaAccountLoginSessionFromMetadata(account)
}

func (h *WorkspaceHandler) completeMediaAccountLoginSession(ctx context.Context, sessionID string) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.CompleteMediaAccountLoginSession(dbCtx, sessionID)
}

func (h *WorkspaceHandler) expireMediaAccountLoginSession(ctx context.Context, sessionID string) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.ExpireMediaAccountLoginSession(dbCtx, sessionID)
}

func loginSessionLeaseFile(session model.MediaAccountLoginSession, account model.MediaAccount) string {
	if account.CredentialMeta != nil {
		if value := strings.TrimSpace(account.CredentialMeta["browserLoginLeaseFile"]); value != "" {
			return value
		}
	}
	if session.ProfileDir != "" {
		return browserplatform.BrowserLoginLeaseFile(session.ProfileDir)
	}
	return ""
}

func writeMediaAccountLoginLease(leaseFile string, sessionID string, expiresAt time.Time, renewedAt time.Time) error {
	leaseFile = strings.TrimSpace(leaseFile)
	if leaseFile == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(leaseFile), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(map[string]string{
		"sessionId": sessionID,
		"expiresAt": expiresAt.Format(time.RFC3339),
		"renewedAt": renewedAt.Format(time.RFC3339),
	})
	if err != nil {
		return err
	}
	return os.WriteFile(leaseFile, data, 0o600)
}

func loginStateRecentlyChecked(raw string, now time.Time) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	lastCheckedAt, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return true
	}
	return now.Sub(lastCheckedAt) <= loginSessionHeartbeatStaleAfter
}

func (h *WorkspaceHandler) savePublishScheduleWithJob(ctx context.Context, schedule model.PublishSchedule, job model.PublishJob) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SavePublishScheduleWithJob(dbCtx, schedule, job)
}

func (h *WorkspaceHandler) savePublishScheduleWithJobAndContent(ctx context.Context, schedule model.PublishSchedule, job model.PublishJob, content model.Content) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SavePublishScheduleWithJobAndContent(dbCtx, schedule, job, content)
}

func (h *WorkspaceHandler) savePublishScheduleJobAndCampaignCalendarItem(ctx context.Context, schedule model.PublishSchedule, job model.PublishJob, item model.CampaignCalendarItem) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SavePublishScheduleJobAndCampaignCalendarItem(dbCtx, schedule, job, item)
}

func (h *WorkspaceHandler) savePublishJob(ctx context.Context, item model.PublishJob) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SavePublishJob(dbCtx, item)
}

func (h *WorkspaceHandler) savePublishJobWithContent(ctx context.Context, job model.PublishJob, content model.Content) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SavePublishJobWithContent(dbCtx, job, content)
}

func (h *WorkspaceHandler) savePublishJobWithContentAndVariant(ctx context.Context, job model.PublishJob, content model.Content, variant model.ContentVariant) error {
	if variant.ID == "" {
		return h.savePublishJobWithContent(ctx, job, content)
	}
	if h.db == nil {
		return nil
	}
	persistCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return h.db.SavePublishJobWithContentAndVariant(persistCtx, job, content, variant)
}

func (h *WorkspaceHandler) savePublishCompletion(ctx context.Context, job model.PublishJob, content model.Content, variant model.ContentVariant, result model.PublishResultRecord) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	persistCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return h.db.SavePublishCompletion(persistCtx, job, content, variant, result)
}

func (h *WorkspaceHandler) enqueuePublishJobRun(ctx context.Context, job model.PublishJob, createdBy string) (model.PublishJobRun, error) {
	runID, err := secureRandomID("pjr")
	if err != nil {
		return model.PublishJobRun{}, err
	}
	attempt, err := h.nextPublishJobRunAttempt(ctx, job.WorkspaceID, job.ID)
	if err != nil {
		return model.PublishJobRun{}, err
	}
	now := time.Now().UTC()
	preparedSnapshot := cloneAnyMap(job.PackageSnapshot)
	run := model.PublishJobRun{
		ID:            runID,
		WorkspaceID:   job.WorkspaceID,
		JobID:         job.ID,
		Attempt:       attempt,
		Status:        model.PublishJobRunQueued,
		PreparedPost:  preparedSnapshot,
		PublishResult: map[string]any{},
		CreatedBy:     strings.TrimSpace(createdBy),
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := h.savePublishJobRun(ctx, run); err != nil {
		return model.PublishJobRun{}, err
	}
	return run, nil
}

func (h *WorkspaceHandler) savePublishJobRun(ctx context.Context, run model.PublishJobRun) error {
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return h.db.SavePublishJobRun(dbCtx, run)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for index := range h.publishJobRuns {
		if h.publishJobRuns[index].ID == run.ID {
			h.publishJobRuns[index] = run
			return nil
		}
	}
	h.publishJobRuns = append(h.publishJobRuns, run)
	return nil
}

func (h *WorkspaceHandler) appendPublishJobRunEvent(ctx context.Context, event model.PublishJobRunEvent) error {
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return h.db.AppendPublishJobRunEvent(dbCtx, event)
	}
	h.mu.Lock()
	h.publishJobRunEvents = append(h.publishJobRunEvents, event)
	h.mu.Unlock()
	return nil
}

func (h *WorkspaceHandler) publishJobRunByID(ctx context.Context, workspaceID string, runID string) (model.PublishJobRun, bool, error) {
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if workspaceID == "" {
			h.publishRunMu.RLock()
			if state, ok := h.publishRuns[runID]; ok {
				workspaceID = state.workspaceID
			}
			h.publishRunMu.RUnlock()
		}
		if workspaceID == "" {
			return model.PublishJobRun{}, false, nil
		}
		return h.db.PublishJobRunByID(dbCtx, workspaceID, runID)
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, run := range h.publishJobRuns {
		if run.ID == runID && (workspaceID == "" || run.WorkspaceID == workspaceID) {
			return run, true, nil
		}
	}
	return model.PublishJobRun{}, false, nil
}

func (h *WorkspaceHandler) activePublishJobRun(ctx context.Context, workspaceID string, jobID string) (model.PublishJobRun, bool, error) {
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return h.db.ActivePublishJobRun(dbCtx, workspaceID, jobID)
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, run := range h.publishJobRuns {
		if run.WorkspaceID == workspaceID && run.JobID == jobID && (run.Status == model.PublishJobRunQueued || run.Status == model.PublishJobRunRunning) {
			return run, true, nil
		}
	}
	return model.PublishJobRun{}, false, nil
}

func (h *WorkspaceHandler) nextPublishJobRunAttempt(ctx context.Context, workspaceID string, jobID string) (int, error) {
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return h.db.NextPublishJobRunAttempt(dbCtx, workspaceID, jobID)
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	maxAttempt := 0
	for _, run := range h.publishJobRuns {
		if run.WorkspaceID == workspaceID && run.JobID == jobID && run.Attempt > maxAttempt {
			maxAttempt = run.Attempt
		}
	}
	return maxAttempt + 1, nil
}

func (h *WorkspaceHandler) loadPublishJobRunEvents(ctx context.Context, workspaceID string, runID string) ([]model.PublishJobRunEvent, error) {
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return h.db.PublishJobRunEvents(dbCtx, workspaceID, runID)
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	items := []model.PublishJobRunEvent{}
	for _, event := range h.publishJobRunEvents {
		if event.WorkspaceID == workspaceID && event.RunID == runID {
			items = append(items, event)
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Sequence == items[j].Sequence {
			return items[i].CreatedAt.Before(items[j].CreatedAt)
		}
		return items[i].Sequence < items[j].Sequence
	})
	return items, nil
}

func (h *WorkspaceHandler) saveCampaign(ctx context.Context, item model.Campaign) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaign(dbCtx, item)
}

func (h *WorkspaceHandler) saveCampaignWorkflowStart(ctx context.Context, workflow model.CampaignWorkflow, node model.CampaignWorkflowNode, userAction model.CampaignWorkflowAction, aiAction *model.CampaignWorkflowAction, artifact *model.CampaignWorkflowArtifact) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignWorkflowStart(dbCtx, workflow, node, userAction, aiAction, artifact)
}

func (h *WorkspaceHandler) saveCampaignWorkflowStartWithAgent(ctx context.Context, workflow model.CampaignWorkflow, node model.CampaignWorkflowNode, userAction model.CampaignWorkflowAction, aiAction *model.CampaignWorkflowAction, artifact *model.CampaignWorkflowArtifact, agentSession *model.AgentSession, agentMessages []model.AgentMessage) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignWorkflowStartWithAgent(dbCtx, workflow, node, userAction, aiAction, artifact, agentSession, agentMessages)
}

func (h *WorkspaceHandler) saveCampaignWorkflowRegeneration(ctx context.Context, workflow model.CampaignWorkflow, node model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifact model.CampaignWorkflowArtifact) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignWorkflowRegeneration(dbCtx, workflow, node, action, artifact)
}

func (h *WorkspaceHandler) saveCampaignWorkflowConfirmation(ctx context.Context, workflow model.CampaignWorkflow, node model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifact model.CampaignWorkflowArtifact) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignWorkflowConfirmation(dbCtx, workflow, node, action, artifact)
}

func (h *WorkspaceHandler) saveCampaignWorkflowState(ctx context.Context, workflow model.CampaignWorkflow, node model.CampaignWorkflowNode) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignWorkflowState(dbCtx, workflow, node)
}

func (h *WorkspaceHandler) saveCampaignWorkflowKnowledgeContextContinuation(ctx context.Context, workflow model.CampaignWorkflow, completedNode model.CampaignWorkflowNode, nextNode model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifact model.CampaignWorkflowArtifact) error {
	return h.saveCampaignWorkflowNodeContinuation(ctx, workflow, completedNode, nextNode, action, artifact)
}

func (h *WorkspaceHandler) saveCampaignWorkflowNodeContinuation(ctx context.Context, workflow model.CampaignWorkflow, completedNode model.CampaignWorkflowNode, nextNode model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifact model.CampaignWorkflowArtifact) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignWorkflowNodeContinuation(dbCtx, workflow, completedNode, nextNode, action, artifact)
}

func (h *WorkspaceHandler) saveCampaignWorkflowTerminalContinuation(ctx context.Context, workflow model.CampaignWorkflow, completedNode model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifact model.CampaignWorkflowArtifact) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignWorkflowTerminalContinuation(dbCtx, workflow, completedNode, action, artifact)
}

func (h *WorkspaceHandler) saveCampaignWorkflowContentMaterialization(ctx context.Context, workflow model.CampaignWorkflow, completedNode model.CampaignWorkflowNode, nextNode *model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifact model.CampaignWorkflowArtifact, campaign model.Campaign, topics []model.CampaignTopic, items []model.CampaignCalendarItem, agentSession *model.AgentSession, agentMessages []model.AgentMessage) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignWorkflowContentMaterialization(dbCtx, workflow, completedNode, nextNode, action, artifact, campaign, topics, items, agentSession, agentMessages)
}

func (h *WorkspaceHandler) saveCampaignWorkflowContentGenerationConfirmation(ctx context.Context, workflow model.CampaignWorkflow, completedNode model.CampaignWorkflowNode, nextNode model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifact model.CampaignWorkflowArtifact, items []model.CampaignCalendarItem, agentSession *model.AgentSession, agentMessages []model.AgentMessage) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignWorkflowContentGenerationConfirmation(dbCtx, workflow, completedNode, nextNode, action, artifact, items, agentSession, agentMessages)
}

func (h *WorkspaceHandler) saveCampaignWorkflowPublishMaterialization(ctx context.Context, workflow model.CampaignWorkflow, completedNode model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifacts []model.CampaignWorkflowArtifact, schedules []model.PublishSchedule, jobs []model.PublishJob, items []model.CampaignCalendarItem, agentSession *model.AgentSession, agentMessages []model.AgentMessage) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignWorkflowPublishMaterialization(dbCtx, workflow, completedNode, action, artifacts, schedules, jobs, items, agentSession, agentMessages)
}

func (h *WorkspaceHandler) saveCampaignWorkflowDiscard(ctx context.Context, workflow model.CampaignWorkflow, node model.CampaignWorkflowNode, action model.CampaignWorkflowAction) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignWorkflowDiscard(dbCtx, workflow, node, action)
}

func (h *WorkspaceHandler) saveCampaignWorkflowAction(ctx context.Context, action model.CampaignWorkflowAction) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignWorkflowAction(dbCtx, action)
}

func (h *WorkspaceHandler) saveCampaignTopic(ctx context.Context, item model.CampaignTopic) error {
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignTopic(dbCtx, item)
}

func (h *WorkspaceHandler) saveCampaignCalendarItem(ctx context.Context, item model.CampaignCalendarItem) error {
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignCalendarItem(dbCtx, item)
}

func (h *WorkspaceHandler) saveCampaignPlanConfirmation(ctx context.Context, topics []model.CampaignTopic, items []model.CampaignCalendarItem) error {
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignPlanConfirmation(dbCtx, topics, items)
}

func (h *WorkspaceHandler) saveCampaignCopy(ctx context.Context, campaign model.Campaign, topics []model.CampaignTopic, items []model.CampaignCalendarItem) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignCopy(dbCtx, campaign, topics, items)
}

func (h *WorkspaceHandler) saveCampaignOptimizationChanges(ctx context.Context, createdTopics []model.CampaignTopic, updatedTopics []model.CampaignTopic, createdItems []model.CampaignCalendarItem, updatedItems []model.CampaignCalendarItem) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.SaveCampaignOptimizationChanges(dbCtx, createdTopics, updatedTopics, createdItems, updatedItems)
}

func (h *WorkspaceHandler) updateUserSubscription(ctx context.Context, user model.User) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.UpdateUserSubscription(dbCtx, user)
}

func (h *WorkspaceHandler) completeUserOnboarding(ctx context.Context, user model.User, workspace model.Workspace) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.db.CompleteUserOnboarding(dbCtx, user, workspace)
}

func (h *WorkspaceHandler) recordAITokenUsage(ctx context.Context, event model.AITokenUsageEvent) {
	if event.ID == "" || event.UserID == "" || event.WorkspaceID == "" {
		return
	}

	h.mu.Lock()
	h.tokenUsageEvents = append([]model.AITokenUsageEvent{event}, h.tokenUsageEvents...)
	for index := range h.users {
		if h.users[index].ID != event.UserID {
			continue
		}
		h.users[index].MonthlyTokenUsedCents += event.TotalCostCents
		h.users[index].MonthlyTokenInputUsed += event.InputTokens
		h.users[index].MonthlyTokenOutputUsed += event.OutputTokens
		h.users[index].SubscriptionCurrentPeriod = event.BillingPeriod
		break
	}
	h.mu.Unlock()

	if h.db == nil || h.db.SQL() == nil {
		return
	}
	dbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := h.db.RecordAITokenUsageEvent(dbCtx, event); err != nil {
		log.Printf("ai token usage event was not persisted: %v", err)
	}
}

func (h *WorkspaceHandler) buildAITokenUsageEvent(generationID, workspaceID, userID string, response ai.GenerateResponse, now time.Time) model.AITokenUsageEvent {
	h.mu.RLock()
	user, _ := h.userByID(userID)
	plan, planOK := h.subscriptionPlanByID(user.SubscriptionPlanID)
	h.mu.RUnlock()
	if !planOK {
		plan, _ = h.subscriptionPlanByID(model.SubscriptionPlanFree)
	}
	inputCost := billableTokenCostCents(response.TokenUsage.InputTokens, plan.InputTokenPricePer1K)
	outputCost := billableTokenCostCents(response.TokenUsage.OutputTokens, plan.OutputTokenPricePer1K)
	return model.AITokenUsageEvent{
		ID:                  fmt.Sprintf("aiu_%d", now.UnixNano()),
		UserID:              userID,
		WorkspaceID:         workspaceID,
		GenerationRequestID: generationID,
		Provider:            response.Provider,
		Model:               response.Model,
		SubscriptionPlanID:  plan.ID,
		InputTokens:         response.TokenUsage.InputTokens,
		OutputTokens:        response.TokenUsage.OutputTokens,
		TotalTokens:         response.TokenUsage.TotalTokens,
		InputCostCents:      inputCost,
		OutputCostCents:     outputCost,
		TotalCostCents:      inputCost + outputCost,
		BillingPeriod:       defaultString(user.SubscriptionCurrentPeriod, now.Format("2006-01")),
		CreatedAt:           now,
	}
}

func (h *WorkspaceHandler) buildAITokenUsageEventFromUsage(generationID, workspaceID, userID string, provider string, modelName string, usage ai.TokenUsage, user model.User, now time.Time) model.AITokenUsageEvent {
	h.mu.RLock()
	plan, planOK := h.subscriptionPlanByID(user.SubscriptionPlanID)
	h.mu.RUnlock()
	if !planOK {
		plan, _ = h.subscriptionPlanByID(model.SubscriptionPlanFree)
	}
	inputCost := billableTokenCostCents(usage.InputTokens, plan.InputTokenPricePer1K)
	outputCost := billableTokenCostCents(usage.OutputTokens, plan.OutputTokenPricePer1K)
	return model.AITokenUsageEvent{
		ID:                  fmt.Sprintf("aiu_%d", now.UnixNano()),
		UserID:              userID,
		WorkspaceID:         workspaceID,
		GenerationRequestID: generationID,
		Provider:            provider,
		Model:               modelName,
		SubscriptionPlanID:  plan.ID,
		InputTokens:         usage.InputTokens,
		OutputTokens:        usage.OutputTokens,
		TotalTokens:         usage.TotalTokens,
		InputCostCents:      inputCost,
		OutputCostCents:     outputCost,
		TotalCostCents:      inputCost + outputCost,
		BillingPeriod:       defaultString(user.SubscriptionCurrentPeriod, now.Format("2006-01")),
		CreatedAt:           now,
	}
}

func encodeJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func filterByWorkspace[T any](items []T, workspaceID string, getWorkspaceID func(T) string) []T {
	filtered := make([]T, 0, len(items))
	for _, item := range items {
		if getWorkspaceID(item) == workspaceID {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func cleanPhoneNumber(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", true
	}

	digits := 0
	for _, char := range value {
		switch {
		case unicode.IsDigit(char):
			digits++
		case char == '+' || char == '-' || char == ' ' || char == '(' || char == ')':
		default:
			return "", false
		}
	}
	if digits < 7 || digits > 20 {
		return "", false
	}
	return value, true
}

func platformRequiresCredential(platform model.MediaPlatform, field string) bool {
	for _, item := range platform.CredentialFields {
		if item == field {
			return true
		}
	}
	return false
}

func mediaAccountLoginSessionFromMetadata(account model.MediaAccount) (model.MediaAccountLoginSession, bool, error) {
	meta := account.CredentialMeta
	if meta == nil {
		return model.MediaAccountLoginSession{}, false, nil
	}
	sessionID := strings.TrimSpace(meta["loginSessionId"])
	if sessionID == "" {
		return model.MediaAccountLoginSession{}, false, nil
	}
	expiresAt := time.Now().UTC().Add(loginSessionTTLForStoredAccount(account))
	createdAt := time.Now().UTC()
	if rawExpiresAt := strings.TrimSpace(meta["loginSessionExpiresAt"]); rawExpiresAt != "" {
		parsed, err := time.Parse(time.RFC3339, rawExpiresAt)
		if err != nil {
			return model.MediaAccountLoginSession{}, false, err
		}
		expiresAt = parsed
	}
	if rawCreatedAt := strings.TrimSpace(meta["loginSessionCreatedAt"]); rawCreatedAt != "" {
		parsed, err := time.Parse(time.RFC3339, rawCreatedAt)
		if err != nil {
			return model.MediaAccountLoginSession{}, false, err
		}
		createdAt = parsed
	}
	return model.MediaAccountLoginSession{
		ID:          sessionID,
		WorkspaceID: account.WorkspaceID,
		AccountID:   account.ID,
		ProfileDir:  strings.TrimSpace(meta["browserProfile"]),
		LoginURL:    firstNonEmptyString(strings.TrimSpace(meta["browserLoginUrl"]), xiaohongshu.DefaultLoginURL),
		StateFile:   strings.TrimSpace(meta["browserLoginStateFile"]),
		Status:      "active",
		ExpiresAt:   expiresAt,
		CreatedAt:   createdAt,
		UpdatedAt:   createdAt,
	}, true, nil
}

func (h *WorkspaceHandler) lockInteractiveLoginStart(workspaceID string, accountID string) func() {
	key := workspaceID + "/" + accountID
	h.mu.Lock()
	if h.interactiveLoginStartLocks == nil {
		h.interactiveLoginStartLocks = map[string]*sync.Mutex{}
	}
	lock := h.interactiveLoginStartLocks[key]
	if lock == nil {
		lock = &sync.Mutex{}
		h.interactiveLoginStartLocks[key] = lock
	}
	h.mu.Unlock()

	lock.Lock()
	return lock.Unlock
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func publishResultSucceeded(result publishing.PublishResult) bool {
	if result.Status == "published" {
		return true
	}
	if result.Status != "submitted_pending_verification" {
		return false
	}
	rawStatus, ok := result.RawResponse["rawStatus"].(map[string]any)
	if !ok {
		return false
	}
	publishOutcome, ok := rawStatus["publishOutcome"].(map[string]any)
	if !ok {
		return false
	}
	leftEditor, ok := publishOutcome["leftEditor"].(bool)
	return ok && leftEditor
}

func browserProfilePath(workspaceID, accountID string) string {
	return browserplatform.RuntimeBrowserProfilePath(workspaceID, accountID)
}

func browserProfileMetadata(account model.MediaAccount, workspaceID string, platformType string) (string, string) {
	if platformType == xiaohongshu.PlatformType {
		return xiaohongshu.BrowserProfileMetadata(account, workspaceID)
	}
	return browserplatform.BrowserProfileMetadata(account, workspaceID)
}

func countContents(contents []model.Content, status model.ContentStatus) int {
	total := 0
	for _, content := range contents {
		if content.Status == status {
			total++
		}
	}
	return total
}

func countJobs(jobs []model.PublishJob, status model.PublishJobStatus) int {
	total := 0
	for _, job := range jobs {
		if job.Status == status {
			total++
		}
	}
	return total
}

func hasContent(contents []model.Content, workspaceID, contentID string) bool {
	for _, content := range contents {
		if content.WorkspaceID == workspaceID && content.ID == contentID {
			return true
		}
	}
	return false
}

func hasMediaAccount(accounts []model.MediaAccount, workspaceID, accountID string) bool {
	for _, account := range accounts {
		if account.WorkspaceID == workspaceID && account.ID == accountID {
			return true
		}
	}
	return false
}

func countPublishSchedulesForMediaAccount(items []model.PublishSchedule, workspaceID, accountID string) int {
	count := 0
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.MediaAccountID == accountID {
			count++
		}
	}
	return count
}

func countPublishJobsForMediaAccount(items []model.PublishJob, workspaceID, accountID string) int {
	count := 0
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.MediaAccountID == accountID {
			count++
		}
	}
	return count
}

func hasPlatformKnowledgeBase(items []model.PlatformKnowledgeBase, knowledgeBaseID string) bool {
	for _, item := range items {
		if item.ID == knowledgeBaseID {
			return true
		}
	}
	return false
}

func cleanKnowledgeBaseIDs(single string, values []string) []string {
	items := make([]string, 0, len(values)+1)
	if single = strings.TrimSpace(single); single != "" {
		items = append(items, single)
	}
	items = append(items, values...)
	return uniqueStrings(cleanKeywords(items))
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func mergeStringSet(current []string, additions []string) []string {
	merged := make([]string, 0, len(current)+len(additions))
	merged = append(merged, current...)
	merged = append(merged, additions...)
	return uniqueStrings(cleanKeywords(merged))
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func intersectsString(left []string, right []string) bool {
	for _, value := range left {
		if containsString(right, value) {
			return true
		}
	}
	return false
}

func firstString(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func cleanKeywords(values []string) []string {
	keywords := make([]string, 0, len(values))
	for _, value := range values {
		keyword := strings.TrimSpace(value)
		if keyword != "" {
			keywords = append(keywords, keyword)
		}
	}
	return keywords
}

func nonNilMap(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	return value
}

func mergeAnyMaps(base map[string]any, overrides map[string]any) map[string]any {
	merged := map[string]any{}
	for key, value := range base {
		merged[key] = value
	}
	for key, value := range overrides {
		if value == nil {
			continue
		}
		if text, ok := value.(string); ok && text == "" {
			continue
		}
		merged[key] = value
	}
	return merged
}

func contentAttributionMetadata(base map[string]any, mediaAccountID string, source string, now time.Time) map[string]any {
	metadata := mergeAnyMaps(base, map[string]any{
		"mediaAccountId":    mediaAccountID,
		"attributionSource": source,
		"attributedAt":      now.UTC().Format(time.RFC3339),
	})
	if mediaAccountID == "" {
		delete(metadata, "mediaAccountId")
	}
	return metadata
}

func publishAttributionMetadata(contentID string, accountID string, platformID string, scheduleID string, source string, now time.Time) map[string]any {
	// 内容表现回流依赖这些稳定键做最小归因，不绑定具体平台抓取实现。
	return mergeAnyMaps(map[string]any{}, map[string]any{
		"contentId":         contentID,
		"mediaAccountId":    accountID,
		"platformId":        platformID,
		"scheduleId":        scheduleID,
		"attributionSource": source,
		"attributedAt":      now.UTC().Format(time.RFC3339),
	})
}

func publishResultID(jobID string) string {
	digest := sha256.Sum256([]byte(jobID))
	return fmt.Sprintf("pres_%x", digest[:12])
}

func mediaAccountHealthFromStatus(status string) string {
	switch status {
	case "connected":
		return "healthy"
	case "pending_login", "qr_waiting":
		return "needs_authorization"
	case "expired":
		return "expired"
	default:
		return "unknown"
	}
}

func extractKeywordsFromMarkdownPrompt(value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}

	lines := strings.Split(value, "\n")
	inCoreThemes := false
	keywords := []string{}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "## ") {
			inCoreThemes = strings.Contains(line, "核心主题")
			continue
		}
		if !inCoreThemes {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "-"), "*"))
		if line != "" {
			keywords = append(keywords, line)
		}
	}
	if len(keywords) > 0 {
		return cleanKeywords(keywords)
	}

	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == '，' || r == ';' || r == '；' || r == '、'
	})
	return cleanKeywords(parts)
}

func defaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func validSubscriptionStatus(value model.SubscriptionStatus) bool {
	switch value {
	case model.SubscriptionStatusActive, model.SubscriptionStatusInactive, model.SubscriptionStatusExpired, model.SubscriptionStatusCanceled:
		return true
	default:
		return false
	}
}

func parseOptionalTime(value string) (*time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, true
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02"} {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			utc := parsed.UTC()
			return &utc, true
		}
	}
	return nil, false
}

func optionalBool(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

func publishFormatOrContentType(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ai.FormatGenericArticle
}

func publishPreparationMessage(platform model.MediaPlatform, publishFormatID string) string {
	if publishFormatID == ai.FormatXiaohongshuImageNote {
		return "小红书图文笔记发布包已生成，等待补齐并核对图片后人工发布。"
	}
	if platform.Type == xiaohongshu.PlatformType {
		return "小红书长文发布内容已生成，等待确认后通过浏览器发布。"
	}
	return fmt.Sprintf("%s发布包已生成，等待人工复制发布并确认外部链接。", defaultString(platform.Name, "媒体平台"))
}

func defaultPublishFormatForPlatform(platformType string) string {
	if platformType == xiaohongshu.PlatformType {
		return ai.FormatXiaohongshuLongArticle
	}
	return ai.FormatGenericArticle
}

func defaultPublishModeForPlatform(platformType string) string {
	if platformType == xiaohongshu.PlatformType {
		return "long_article"
	}
	return "article"
}

func supportedMediaPlatformType(platformType string) bool {
	switch platformType {
	case xiaohongshu.PlatformType, platformTypeNetease, platformTypeToutiao, platformTypeSohu:
		return true
	default:
		return false
	}
}

func supportsAutomatedPublish(platformType string) bool {
	switch platformType {
	case xiaohongshu.PlatformType, platformTypeNetease, platformTypeToutiao, platformTypeSohu:
		return true
	default:
		return false
	}
}

func supportsAutomatedPublishFormat(platformType string, publishFormatID string) bool {
	if !supportsAutomatedPublish(platformType) {
		return false
	}
	switch platformType {
	case xiaohongshu.PlatformType:
		return publishFormatID == ai.FormatXiaohongshuLongArticle
	case platformTypeNetease, platformTypeToutiao, platformTypeSohu:
		return publishFormatID == ai.FormatGenericArticle
	default:
		return false
	}
}

func publishPrepareForFormat(platformType string, publishFormatID string) (publishing.Publisher, bool) {
	if !supportedMediaPlatformType(platformType) {
		return nil, false
	}
	if !supportsAutomatedPublishFormat(platformType, publishFormatID) {
		// 浏览器适配器只执行已声明支持的格式；图文稿等其他格式统一降为人工交接，不能静默改写成 article/long_article。
		format := ai.SelectPublishFormat(publishFormatID)
		return manual.NewPublisher(manual.PlatformConfig{
			Type:            platformType,
			DefaultName:     defaultPlatformName(platformType),
			TitleMaxRunes:   format.TitleMaxRunes,
			HashtagMaxCount: 5,
		}), true
	}
	switch platformType {
	case xiaohongshu.PlatformType:
		return xiaohongshu.NewBrowserLongArticlePublisher(), true
	case platformTypeNetease:
		return browserplatform.NewPublisher(browserPublisherConfig(platformTypeNetease)), true
	case platformTypeToutiao:
		return browserplatform.NewPublisher(browserPublisherConfig(platformTypeToutiao)), true
	case platformTypeSohu:
		return browserplatform.NewPublisher(browserPublisherConfig(platformTypeSohu)), true
	default:
		return nil, false
	}
}

func defaultPlatformName(platformType string) string {
	switch platformType {
	case xiaohongshu.PlatformType:
		return "小红书"
	case platformTypeNetease:
		return "网易号"
	case platformTypeToutiao:
		return "头条号"
	case platformTypeSohu:
		return "搜狐号"
	default:
		return "媒体平台"
	}
}

func publishFormatForContent(content model.Content, requested string, fallback string) string {
	attributed := stringFromAny(content.AttributionMetadata["publishFormatId"])
	return publishFormatOrContentType(attributed, requested, fallback)
}

func browserPublisherConfig(platformType string) browserplatform.Config {
	config := browserPlatformConfig(platformType)
	return browserplatform.Config{
		PlatformType:    config.PlatformType,
		PlatformName:    config.PlatformName,
		PublishFormatID: config.PublishFormatID,
		PublishMode:     config.PublishMode,
		PublishScript:   config.PublishScript,
		PublishURL:      config.PublishURL,
		TitleMaxRunes:   64,
	}
}

func (h *WorkspaceHandler) browserLoginServiceForPlatform(platformType string) (xiaohongshu.BrowserLoginService, string) {
	if platformType == xiaohongshu.PlatformType {
		return h.browserLogin, xiaohongshu.DefaultLoginURL
	}
	config := browserPlatformConfig(platformType)
	return xiaohongshu.PlaywrightBrowserLoginService{
		NodeBin:             defaultNodeBinForBrowserPlatform(),
		ScriptPath:          config.LoginScript,
		LoginURL:            config.LoginURL,
		QRSelector:          "canvas,img,svg,[class*=\"qrcode\"],[class*=\"qr-code\"],[class*=\"scan\"]",
		PlatformName:        config.PlatformName,
		ActionTimeout:       60 * time.Second,
		InitialStateTimeout: 90 * time.Second,
	}, config.LoginURL
}

func (h *WorkspaceHandler) interactiveLoginServiceForPlatform(platformType string) (interactiveLoginService, bool) {
	config := browserPlatformConfig(platformType)
	if config.PlatformType == "" || config.LoginScript == "" || config.LoginURL == "" {
		return browserplatform.InteractiveLoginService{}, false
	}
	if platformType != platformTypeSohu {
		return browserplatform.InteractiveLoginService{}, false
	}
	return browserplatform.InteractiveLoginService{
		PlatformType:        config.PlatformType,
		PlatformName:        config.PlatformName,
		LoginURL:            config.LoginURL,
		ScriptPath:          config.LoginScript,
		NodeBin:             defaultNodeBinForBrowserPlatform(),
		InitialStateTimeout: 90 * time.Second,
	}, true
}

type browserArticlePlatformConfig struct {
	PlatformType    string
	PlatformName    string
	LoginURL        string
	LoginScript     string
	PublishURL      string
	PublishScript   string
	PublishFormatID string
	PublishMode     string
}

func browserPlatformConfig(platformType string) browserArticlePlatformConfig {
	switch platformType {
	case platformTypeNetease:
		return browserArticlePlatformConfig{
			PlatformType:    platformTypeNetease,
			PlatformName:    "网易号",
			LoginURL:        browserPlatformEnv("GEOPRESS_NETEASE_LOGIN_URL", "https://mp.163.com/"),
			LoginScript:     browserPlatformScript("GEOPRESS_NETEASE_BROWSER_LOGIN_SCRIPT", "netease-browser-login.mjs"),
			PublishURL:      browserPlatformEnv("GEOPRESS_NETEASE_PUBLISH_URL", "https://mp.163.com/"),
			PublishScript:   browserPlatformScript("GEOPRESS_NETEASE_BROWSER_PUBLISH_SCRIPT", "netease-browser-publish.mjs"),
			PublishFormatID: ai.FormatGenericArticle,
			PublishMode:     "article",
		}
	case platformTypeToutiao:
		return browserArticlePlatformConfig{
			PlatformType:    platformTypeToutiao,
			PlatformName:    "头条号",
			LoginURL:        browserPlatformEnv("GEOPRESS_TOUTIAO_LOGIN_URL", "https://mp.toutiao.com/auth/page/login/"),
			LoginScript:     browserPlatformScript("GEOPRESS_TOUTIAO_BROWSER_LOGIN_SCRIPT", "toutiao-browser-login.mjs"),
			PublishURL:      browserPlatformEnv("GEOPRESS_TOUTIAO_PUBLISH_URL", "https://mp.toutiao.com/profile_v4/"),
			PublishScript:   browserPlatformScript("GEOPRESS_TOUTIAO_BROWSER_PUBLISH_SCRIPT", "toutiao-browser-publish.mjs"),
			PublishFormatID: ai.FormatGenericArticle,
			PublishMode:     "article",
		}
	case platformTypeSohu:
		return browserArticlePlatformConfig{
			PlatformType:    platformTypeSohu,
			PlatformName:    "搜狐号",
			LoginURL:        browserPlatformEnv("GEOPRESS_SOHU_LOGIN_URL", "https://mp.sohu.com/mpfe/v4/login"),
			LoginScript:     browserPlatformScript("GEOPRESS_SOHU_BROWSER_LOGIN_SCRIPT", "sohu-browser-phone-login.mjs"),
			PublishURL:      browserPlatformEnv("GEOPRESS_SOHU_PUBLISH_URL", "https://mp.sohu.com/mpfe/v4/"),
			PublishScript:   browserPlatformScript("GEOPRESS_SOHU_BROWSER_PUBLISH_SCRIPT", "sohu-browser-publish.mjs"),
			PublishFormatID: ai.FormatGenericArticle,
			PublishMode:     "article",
		}
	default:
		return browserArticlePlatformConfig{}
	}
}

func browserPlatformEnv(key string, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func browserPlatformScript(envKey string, filename string) string {
	if value := strings.TrimSpace(os.Getenv(envKey)); value != "" {
		return value
	}
	return filepath.Join(browserPlatformInstallRoot(), "scripts", filename)
}

func browserPlatformInstallRoot() string {
	if value := strings.TrimSpace(os.Getenv("GEOPRESS_INSTALL_ROOT")); value != "" {
		return value
	}
	if value := strings.TrimSpace(os.Getenv("GEOPRESS_PROJECT_ROOT")); value != "" {
		return value
	}
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	for current := wd; current != "." && current != string(filepath.Separator); current = filepath.Dir(current) {
		if _, err := os.Stat(filepath.Join(current, "scripts")); err == nil {
			return current
		}
	}
	return wd
}

func defaultNodeBinForBrowserPlatform() string {
	if value := strings.TrimSpace(os.Getenv("GEOPRESS_NODE_BIN")); value != "" {
		return value
	}
	if value := strings.TrimSpace(os.Getenv("NODE_BIN")); value != "" {
		return value
	}
	return "node"
}

func billableTokenCostCents(tokens int, pricePer1K int) int {
	if tokens <= 0 || pricePer1K <= 0 {
		return 0
	}
	return (tokens*pricePer1K + 999) / 1000
}

func knowledgeTraceDetails(chunks []ai.KnowledgeChunk, knowledgeBaseIDs []string) []string {
	return knowledgeTraceDetailsForScope(chunks, "auto", knowledgeBaseIDs)
}

func knowledgeTraceDetailsForScope(chunks []ai.KnowledgeChunk, scopeMode string, knowledgeBaseIDs []string) []string {
	details := []string{}
	switch scopeMode {
	case "none":
		details = append(details, "检索范围：本次不使用知识库。")
	case "selected":
		details = append(details, fmt.Sprintf("检索范围：%d 个已选择知识库包。", len(knowledgeBaseIDs)))
	default:
		details = append(details, "检索范围：自动选择工作区相关知识。")
	}
	if len(chunks) == 0 {
		details = append(details, "未检索到可用知识片段。")
		return details
	}
	for _, chunk := range chunks {
		details = append(details, fmt.Sprintf("%s（%s）", chunk.Title, chunk.Type))
		if len(details) >= 6 {
			break
		}
	}
	return details
}

func effectiveGenerateKnowledgeBaseIDs(req generateContentRequest) []string {
	if req.KnowledgeScope.Mode != "" || len(req.KnowledgeScope.KnowledgeBaseIDs) > 0 {
		return req.KnowledgeScope.KnowledgeBaseIDs
	}
	return req.KnowledgeBaseIDs
}

func normalizeKnowledgeScopeMode(mode string, knowledgeBaseID string, knowledgeBaseIDs []string) string {
	switch strings.TrimSpace(mode) {
	case "auto", "selected", "none":
		return strings.TrimSpace(mode)
	case "":
		if len(cleanKnowledgeBaseIDs(knowledgeBaseID, knowledgeBaseIDs)) > 0 {
			return "selected"
		}
		return "auto"
	default:
		return "auto"
	}
}

func generateKnowledgeBaseIDsForScope(scopeMode string, knowledgeBaseID string, knowledgeBaseIDs []string) []string {
	if scopeMode == "selected" {
		return cleanKnowledgeBaseIDs(knowledgeBaseID, knowledgeBaseIDs)
	}
	return []string{}
}

func warningsForRetrievedChunks(chunks []ai.KnowledgeChunk) []string {
	if len(chunks) == 0 {
		return []string{"没有检索到知识片段，草稿需要人工补充事实依据。"}
	}
	return nil
}

func collectTraceWarnings(trace ai.GenerationTrace) []string {
	warnings := []string{}
	for _, step := range trace.Steps {
		warnings = append(warnings, step.Warnings...)
	}
	return uniqueStrings(cleanKeywords(warnings))
}

func generationTraceForPlan(plan ai.GenerationExecutionPlan) ai.GenerationTrace {
	return ai.GenerationTrace{
		SubscriptionTier: string(plan.SubscriptionTier),
		Steps:            []ai.GenerationTraceStep{},
		Warnings:         []string{},
		RetrievedIDs:     []string{},
		Pipeline:         plan.Pipeline,
	}
}

func (h *WorkspaceHandler) contentGenerationRunResponseFromModel(run model.ContentGenerationRun) contentGenerationRunResponse {
	trace := ai.GenerationTrace{Steps: []ai.GenerationTraceStep{}, Warnings: []string{}, RetrievedIDs: []string{}}
	if len(run.TraceSnapshot) > 0 {
		_ = json.Unmarshal(run.TraceSnapshot, &trace)
	}
	response := contentGenerationRunResponse{
		RunID:             run.ID,
		Status:            string(run.Status),
		Trace:             trace,
		Error:             run.ErrorMessage,
		LastEventSequence: run.LastEventSequence,
		CreatedAt:         run.CreatedAt,
		UpdatedAt:         run.UpdatedAt,
		FinishedAt:        run.FinishedAt,
	}
	if run.ContentID != "" {
		h.mu.RLock()
		content, found := h.contentByID(run.WorkspaceID, run.ContentID)
		h.mu.RUnlock()
		if found {
			response.Content = &content
		}
	}
	return response
}

func contentGenerationRunEventFromModel(item model.ContentGenerationRunEvent) contentGenerationRunEvent {
	event := contentGenerationRunEvent{}
	if len(item.Payload) > 0 {
		_ = json.Unmarshal(item.Payload, &event)
	}
	event.EventID = item.ID
	event.RunID = item.RunID
	event.Type = item.Type
	event.Sequence = item.Sequence
	event.CreatedAt = item.CreatedAt
	return event
}

func nextContentGenerationEventSequence(events []contentGenerationRunEvent) int {
	sequence := 0
	for _, event := range events {
		if event.Sequence > sequence {
			sequence = event.Sequence
		}
	}
	return sequence + 1
}

func generationTraceStep(id, label, status, summary string, details []string, warnings []string) ai.GenerationTraceStep {
	trace := ai.GenerationTrace{Steps: []ai.GenerationTraceStep{}}
	trace.AddStep(id, label, status, summary, details, warnings)
	if len(trace.Steps) == 0 {
		return ai.GenerationTraceStep{ID: id, Label: label, Status: status, Summary: summary, Details: []string{}, Warnings: []string{}}
	}
	return trace.Steps[0]
}

func upsertGenerationTraceStep(trace ai.GenerationTrace, step ai.GenerationTraceStep) ai.GenerationTrace {
	if trace.Steps == nil {
		trace.Steps = []ai.GenerationTraceStep{}
	}
	if trace.Warnings == nil {
		trace.Warnings = []string{}
	}
	if trace.RetrievedIDs == nil {
		trace.RetrievedIDs = []string{}
	}
	if step.PerformanceInsights != nil {
		trace.Performance = *step.PerformanceInsights
	}
	for index, current := range trace.Steps {
		if current.ID == step.ID {
			trace.Steps[index] = step
			return trace
		}
	}
	trace.Steps = append(trace.Steps, step)
	return trace
}

func contentGenerationSubscribers(subscribers map[chan contentGenerationRunEvent]struct{}) []chan contentGenerationRunEvent {
	items := make([]chan contentGenerationRunEvent, 0, len(subscribers))
	for subscriber := range subscribers {
		items = append(items, subscriber)
	}
	return items
}

func notifyContentGenerationSubscribers(subscribers []chan contentGenerationRunEvent, event contentGenerationRunEvent) {
	for _, subscriber := range subscribers {
		select {
		case subscriber <- event:
		default:
		}
	}
}

func contentGenerationRunEventCursor(c *gin.Context) (int, error) {
	cursor := 0
	parse := func(raw string, source string) error {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return nil
		}
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			return fmt.Errorf("%s must be a non-negative event sequence", source)
		}
		if value > cursor {
			cursor = value
		}
		return nil
	}
	if err := parse(c.Query("afterSequence"), "afterSequence"); err != nil {
		return 0, err
	}
	if err := parse(c.GetHeader("Last-Event-ID"), "Last-Event-ID"); err != nil {
		return 0, err
	}
	return cursor, nil
}

func isTerminalContentGenerationRunStatus(status string) bool {
	return status == contentGenerationRunSucceeded || status == contentGenerationRunFailed || status == contentGenerationRunCanceled
}

func isTerminalContentGenerationEventType(eventType string) bool {
	return eventType == contentGenerationEventDone || eventType == contentGenerationEventFailed || eventType == contentGenerationEventCanceled
}

func terminalContentGenerationEvent(response contentGenerationRunResponse) contentGenerationRunEvent {
	eventType := contentGenerationEventDone
	if response.Status == contentGenerationRunFailed {
		eventType = contentGenerationEventFailed
	} else if response.Status == contentGenerationRunCanceled {
		eventType = contentGenerationEventCanceled
	}
	event := contentGenerationRunEvent{
		EventID:   newContentGenerationEventID(),
		RunID:     response.RunID,
		Type:      eventType,
		Sequence:  response.LastEventSequence,
		Trace:     &response.Trace,
		Content:   response.Content,
		Error:     response.Error,
		CreatedAt: response.UpdatedAt,
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	}
	return event
}

func newContentGenerationEventID() string {
	return fmt.Sprintf("cge_%d", time.Now().UTC().UnixNano())
}

func writeContentGenerationSSE(w http.ResponseWriter, event contentGenerationRunEvent) {
	payload, err := json.Marshal(event)
	if err != nil {
		return
	}
	eventName := event.Type
	if eventName == "" {
		eventName = "message"
	}
	_, _ = fmt.Fprintf(w, "event: %s\n", eventName)
	_, _ = fmt.Fprintf(w, "id: %d\n", event.Sequence)
	_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
}

func (h *WorkspaceHandler) registerPublishRun(run model.PublishJobRun) {
	h.publishRunMu.Lock()
	if h.publishRuns == nil {
		h.publishRuns = map[string]*publishJobRunState{}
	}
	h.publishRuns[run.ID] = &publishJobRunState{
		workspaceID: run.WorkspaceID,
		jobID:       run.JobID,
		runID:       run.ID,
		subscribers: map[chan publishJobRunStreamEvent]struct{}{},
	}
	h.publishRunMu.Unlock()
}

func (h *WorkspaceHandler) subscribePublishJobRun(ctx context.Context, workspaceID string, runID string, subscriber chan publishJobRunStreamEvent) ([]publishJobRunStreamEvent, publishJobRunResponse, func(), bool) {
	run, found, err := h.publishJobRunByID(ctx, workspaceID, runID)
	if err != nil || !found {
		return nil, publishJobRunResponse{}, func() {}, false
	}
	h.registerPublishRun(run)
	events, _ := h.loadPublishJobRunEvents(ctx, workspaceID, runID)
	response := h.publishJobRunResponse(ctx, workspaceID, run, preparedPostFromAnyMap(run.PreparedPost))
	streamEvents := make([]publishJobRunStreamEvent, 0, len(events))
	for _, event := range events {
		current := event
		streamEvents = append(streamEvents, publishJobRunStreamEvent{
			EventID:   current.ID,
			Type:      publishRunEventNode,
			Event:     &current,
			CreatedAt: current.CreatedAt,
		})
	}

	h.publishRunMu.Lock()
	state, ok := h.publishRuns[runID]
	if !ok || state.workspaceID != workspaceID {
		h.publishRunMu.Unlock()
		return nil, publishJobRunResponse{}, func() {}, false
	}
	state.subscribers[subscriber] = struct{}{}
	h.publishRunMu.Unlock()

	unsubscribe := func() {
		h.publishRunMu.Lock()
		if current, exists := h.publishRuns[runID]; exists {
			delete(current.subscribers, subscriber)
		}
		h.publishRunMu.Unlock()
	}
	return streamEvents, response, unsubscribe, true
}

func (h *WorkspaceHandler) notifyPublishRunSubscribers(runID string, event publishJobRunStreamEvent) {
	h.publishRunMu.RLock()
	state, ok := h.publishRuns[runID]
	if !ok {
		h.publishRunMu.RUnlock()
		return
	}
	subscribers := make([]chan publishJobRunStreamEvent, 0, len(state.subscribers))
	for subscriber := range state.subscribers {
		subscribers = append(subscribers, subscriber)
	}
	h.publishRunMu.RUnlock()
	for _, subscriber := range subscribers {
		select {
		case subscriber <- event:
		default:
		}
	}
}

func (h *WorkspaceHandler) appendPublishRunEvent(ctx context.Context, runID string, event publishing.PublishEvent) {
	run, found, err := h.publishJobRunByID(ctx, "", runID)
	if err != nil || !found {
		return
	}
	sequence := h.nextPublishRunEventSequence(ctx, run.WorkspaceID, runID)
	now := time.Now().UTC()
	status := model.PublishJobRunEventStatus(event.Status)
	if status == "" {
		status = model.PublishJobRunEventRunning
	}
	nodeID := strings.TrimSpace(event.NodeID)
	if nodeID == "" {
		nodeID = strings.TrimSpace(event.Stage)
	}
	if nodeID == "" {
		nodeID = "publish_event"
	}
	stage := strings.TrimSpace(event.Stage)
	if stage == "" {
		stage = nodeID
	}
	startedAt := event.StartedAt
	finishedAt := event.FinishedAt
	if status == model.PublishJobRunEventRunning && startedAt == nil {
		startedAt = &now
	}
	if status != model.PublishJobRunEventRunning && finishedAt == nil {
		finishedAt = &now
	}
	item := model.PublishJobRunEvent{
		ID:           newPublishRunEventID(),
		WorkspaceID:  run.WorkspaceID,
		JobID:        run.JobID,
		RunID:        run.ID,
		Stage:        stage,
		NodeID:       nodeID,
		Status:       status,
		Title:        defaultString(strings.TrimSpace(event.Title), publishRunStageTitle(stage)),
		Message:      strings.TrimSpace(event.Message),
		Details:      nonNilAnyMap(event.Details),
		Evidence:     sanitizePublishEventEvidence(event.Evidence),
		ErrorCode:    strings.TrimSpace(event.ErrorCode),
		ErrorMessage: strings.TrimSpace(event.ErrorMessage),
		Sequence:     sequence,
		StartedAt:    startedAt,
		FinishedAt:   finishedAt,
		CreatedAt:    now,
	}
	if err := h.appendPublishJobRunEvent(ctx, item); err != nil {
		log.Printf("publish run event was not persisted: %v", err)
		return
	}
	h.notifyPublishRunSubscribers(runID, publishJobRunStreamEvent{
		EventID:   item.ID,
		Type:      publishRunEventNode,
		Event:     &item,
		CreatedAt: item.CreatedAt,
	})
}

func (h *WorkspaceHandler) nextPublishRunEventSequence(ctx context.Context, workspaceID string, runID string) int {
	events, err := h.loadPublishJobRunEvents(ctx, workspaceID, runID)
	if err != nil {
		return int(time.Now().UTC().UnixNano())
	}
	return len(events) + 1
}

func (h *WorkspaceHandler) failPublishJobRun(ctx context.Context, runID string, message string) {
	run, found, err := h.publishJobRunByID(ctx, "", runID)
	if err != nil || !found {
		return
	}
	now := time.Now().UTC()
	run.Status = model.PublishJobRunFailed
	run.ErrorMessage = message
	run.FinishedAt = &now
	run.UpdatedAt = now
	_ = h.savePublishJobRun(ctx, run)
	// worker 在外部适配器启动前失败时，也必须结束 job 的 running 状态，避免队列永久卡住。
	var failedJob model.PublishJob
	h.mu.Lock()
	currentJob, jobFound := h.publishJobByID(run.WorkspaceID, run.JobID)
	if jobFound && currentJob.Status == model.PublishJobRunning {
		failedJob = h.updateJobStatusLocked(run.WorkspaceID, run.JobID, model.PublishJobFailed, "", message)
		failedJob.AttributionMetadata = mergeAnyMaps(failedJob.AttributionMetadata, map[string]any{
			"executionFallback": "publish_run_failed",
			"fallbackAt":        now.Format(time.RFC3339),
		})
		h.replacePublishJobLocked(failedJob)
	}
	h.mu.Unlock()
	if failedJob.ID != "" {
		if err := h.savePublishJob(ctx, failedJob); err != nil {
			log.Printf("failed publish job state was not persisted: jobId=%s error=%v", failedJob.ID, err)
		}
	}
	h.appendPublishRunEvent(ctx, runID, publishing.PublishEvent{
		Stage:        "publish_failed",
		NodeID:       "publish_failed",
		Status:       publishing.PublishEventFailed,
		Title:        "发布执行失败",
		Message:      message,
		ErrorCode:    "publish_run_failed",
		ErrorMessage: message,
	})
	job := h.jobSnapshot(run.WorkspaceID, run.JobID)
	h.notifyPublishRunSubscribers(runID, publishJobRunStreamEvent{
		EventID:   newPublishRunStreamEventID(),
		Type:      publishRunEventFailed,
		Run:       &run,
		Job:       &job,
		Error:     message,
		CreatedAt: now,
	})
}

func (h *WorkspaceHandler) publishJobRunResponse(ctx context.Context, workspaceID string, run model.PublishJobRun, prepared publishing.PreparedPost) publishJobRunResponse {
	job := h.jobSnapshot(workspaceID, run.JobID)
	events, _ := h.loadPublishJobRunEvents(ctx, workspaceID, run.ID)
	response := publishJobRunResponse{
		Run:          run,
		Job:          job,
		PreparedPost: prepared,
		Events:       events,
	}
	if len(run.PublishResult) > 0 {
		result := publishResultFromAnyMap(run.PublishResult)
		response.PublishResult = &result
	}
	return response
}

func terminalPublishRunEvent(response publishJobRunResponse) publishJobRunStreamEvent {
	eventType := publishRunEventDone
	if response.Run.Status == model.PublishJobRunFailed || response.Run.Status == model.PublishJobRunTimeout || response.Run.Status == model.PublishJobRunCanceled {
		eventType = publishRunEventFailed
	}
	event := publishJobRunStreamEvent{
		EventID:       newPublishRunStreamEventID(),
		Type:          eventType,
		Run:           &response.Run,
		Job:           &response.Job,
		PublishResult: response.PublishResult,
		Error:         response.Run.ErrorMessage,
		CreatedAt:     response.Run.UpdatedAt,
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	}
	return event
}

func isTerminalPublishRunStatus(status model.PublishJobRunStatus) bool {
	switch status {
	case model.PublishJobRunSucceeded, model.PublishJobRunManualRequired, model.PublishJobRunFailed, model.PublishJobRunTimeout, model.PublishJobRunCanceled:
		return true
	default:
		return false
	}
}

func writePublishRunSSE(w http.ResponseWriter, event publishJobRunStreamEvent) {
	payload, err := json.Marshal(event)
	if err != nil {
		return
	}
	eventName := event.Type
	if eventName == "" {
		eventName = "message"
	}
	_, _ = fmt.Fprintf(w, "event: %s\n", eventName)
	_, _ = fmt.Fprintf(w, "id: %s\n", event.EventID)
	_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
}

func emitPublishObserverEvent(observer publishing.PublishEventSink, event publishing.PublishEvent) {
	if observer != nil {
		observer(event)
	}
}

func newPublishRunEventID() string {
	return fmt.Sprintf("pjre_%d", time.Now().UTC().UnixNano())
}

func newPublishRunStreamEventID() string {
	return fmt.Sprintf("pjrs_%d", time.Now().UTC().UnixNano())
}

func publishRunStageTitle(stage string) string {
	switch stage {
	case "prepare_post":
		return "准备发布稿"
	case "validate_account":
		return "校验发布账号"
	case "load_browser_profile":
		return "加载浏览器登录态"
	case "check_login_state":
		return "检查账号登录态"
	case "open_editor":
		return "打开发布编辑器"
	case "fill_content":
		return "填写发布内容"
	case "platform_precheck":
		return "平台发布前校验"
	case "submit_publish":
		return "提交发布"
	case "capture_result":
		return "捕捉发布结果"
	case "persist_result":
		return "保存发布结果"
	case "schedule_reconcile":
		return "等待结果回流"
	case "start_publish_adapter":
		return "启动发布适配器"
	default:
		return stage
	}
}

func normalizeConfirmedPreparedPost(post publishing.PreparedPost, platform model.MediaPlatform, expectedFormat string, now time.Time) (publishing.PreparedPost, error) {
	if strings.TrimSpace(post.Title) == "" {
		return publishing.PreparedPost{}, errors.New("preparedPost.title is required")
	}
	if strings.TrimSpace(post.Body) == "" {
		return publishing.PreparedPost{}, errors.New("preparedPost.body is required")
	}
	platformType := strings.TrimSpace(platform.Type)
	if strings.TrimSpace(post.PlatformType) != "" && !strings.EqualFold(strings.TrimSpace(post.PlatformType), platformType) {
		return publishing.PreparedPost{}, errors.New("preparedPost platform does not match mediaAccountId")
	}
	expectedFormat = defaultString(strings.TrimSpace(expectedFormat), defaultPublishFormatForPlatform(platformType))
	if strings.TrimSpace(post.PublishFormatID) != "" && strings.TrimSpace(post.PublishFormatID) != expectedFormat {
		return publishing.PreparedPost{}, fmt.Errorf("unsupported publish format: %s", post.PublishFormatID)
	}
	if _, supported := publishPrepareForFormat(platformType, expectedFormat); !supported {
		return publishing.PreparedPost{}, fmt.Errorf("unsupported publish format: %s", expectedFormat)
	}
	if len(post.PlatformPayload) > 0 && !json.Valid(post.PlatformPayload) {
		return publishing.PreparedPost{}, errors.New("preparedPost.platformPayload must be valid JSON")
	}
	if platformType == xiaohongshu.PlatformType && expectedFormat == ai.FormatXiaohongshuLongArticle {
		normalizedPayload, err := xiaohongshu.NormalizeLongArticlePlatformPayload(post)
		if err != nil {
			return publishing.PreparedPost{}, fmt.Errorf("invalid Xiaohongshu publish options: %w", err)
		}
		post.PlatformPayload = normalizedPayload
	}

	post.PlatformType = platformType
	post.PlatformName = platform.Name
	post.PublishFormatID = defaultString(strings.TrimSpace(post.PublishFormatID), expectedFormat)
	defaultPublishMode := "manual"
	if supportsAutomatedPublishFormat(platformType, expectedFormat) {
		defaultPublishMode = defaultPublishModeForPlatform(platformType)
	}
	post.PublishMode = defaultString(strings.TrimSpace(post.PublishMode), defaultPublishMode)
	if supportsAutomatedPublishFormat(platformType, expectedFormat) {
		post.Mode = publishing.ModeBrowserAutomation
	} else {
		post.Mode = publishing.ModeManualAssist
	}
	if post.PreparedAt.IsZero() {
		post.PreparedAt = now.UTC()
	}
	if post.Hashtags == nil {
		post.Hashtags = []string{}
	}
	if post.CopyBlocks == nil {
		post.CopyBlocks = []publishing.CopyBlock{}
	}
	if post.Checklist == nil {
		post.Checklist = []string{}
	}
	if post.Warnings == nil {
		post.Warnings = []string{}
	}
	return post, nil
}

func (h *WorkspaceHandler) downgradePublishJobPackage(ctx context.Context, job model.PublishJob, reason string) {
	if job.ID == "" || job.Status == model.PublishJobSucceeded {
		return
	}
	job.Status = model.PublishJobManual
	job.LastMessage = "缺少已确认发布包，请重新确认后发布。"
	job.AttributionMetadata = mergeAnyMaps(job.AttributionMetadata, map[string]any{
		"packageFallback": strings.TrimSpace(reason),
		"fallbackAt":      time.Now().UTC().Format(time.RFC3339),
	})
	h.mu.Lock()
	h.replacePublishJobLocked(job)
	h.mu.Unlock()
	if err := h.savePublishJob(ctx, job); err != nil {
		log.Printf("publish job package downgrade was not persisted: jobId=%s error=%v", job.ID, err)
	}
}

func preparedPostAnyMap(post publishing.PreparedPost) map[string]any {
	data, err := json.Marshal(post)
	if err != nil {
		return map[string]any{}
	}
	var result map[string]any
	if err := json.Unmarshal(data, &result); err != nil {
		return map[string]any{}
	}
	return nonNilAnyMap(result)
}

func preparedPostFromAnyMap(value map[string]any) publishing.PreparedPost {
	data, err := json.Marshal(nonNilAnyMap(value))
	if err != nil {
		return publishing.PreparedPost{}
	}
	var result publishing.PreparedPost
	_ = json.Unmarshal(data, &result)
	return result
}

func publishResultAnyMap(result publishing.PublishResult) map[string]any {
	data, err := json.Marshal(result)
	if err != nil {
		return map[string]any{}
	}
	var value map[string]any
	if err := json.Unmarshal(data, &value); err != nil {
		return map[string]any{}
	}
	return nonNilAnyMap(value)
}

func publishResultFromAnyMap(value map[string]any) publishing.PublishResult {
	data, err := json.Marshal(nonNilAnyMap(value))
	if err != nil {
		return publishing.PublishResult{}
	}
	var result publishing.PublishResult
	_ = json.Unmarshal(data, &result)
	return result
}

func sanitizePublishEventEvidence(value map[string]any) map[string]any {
	source := nonNilAnyMap(value)
	if len(source) == 0 {
		return map[string]any{}
	}
	sanitized := make(map[string]any, len(source))
	for key, raw := range source {
		if sensitivePublishEvidenceKey(key) {
			continue
		}
		sanitized[key] = raw
	}
	return sanitized
}

func sensitivePublishEvidenceKey(key string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
	return strings.Contains(normalized, "cookie") ||
		strings.Contains(normalized, "token") ||
		strings.Contains(normalized, "authorization") ||
		strings.Contains(normalized, "csrf") ||
		strings.Contains(normalized, "signature") ||
		strings.Contains(normalized, "secret")
}

func failedGenerationLog(
	now time.Time,
	workspaceID string,
	userID string,
	knowledgeBaseID string,
	skillPackageVersionID string,
	provider ai.Provider,
	skill ai.WritingSkill,
	keywords []string,
	chunks []ai.KnowledgeChunk,
	trace ai.GenerationTrace,
	err error,
) model.GenerationRequest {
	return model.GenerationRequest{
		ID:                    fmt.Sprintf("gen_%d", now.UnixNano()),
		WorkspaceID:           workspaceID,
		UserID:                userID,
		KnowledgeBaseID:       knowledgeBaseID,
		SkillPackageVersionID: skillPackageVersionID,
		Provider:              provider.Name(),
		Model:                 provider.Model(),
		ContentType:           skill.ContentType,
		Keywords:              keywords,
		Prompt:                encodeJSON(gin.H{"trace": trace}),
		PromptVersion:         ai.PromptVersion,
		SkillID:               skill.ID,
		SkillVersion:          skill.Version,
		RetrievedKnowledgeIDs: knowledgeChunkIDs(chunks),
		ParsedOutput:          encodeJSON(trace),
		Status:                "failed",
		ErrorMessage:          err.Error(),
		CreatedAt:             now,
	}
}

func mergeGenerateResponses(current ai.GenerateResponse, next ai.GenerateResponse) ai.GenerateResponse {
	if next.Prompt.System == "" && next.Prompt.User == "" {
		next.Prompt = current.Prompt
	}
	if next.Provider == "" {
		next.Provider = current.Provider
	}
	if next.Model == "" {
		next.Model = current.Model
	}
	if next.PromptVersion == "" {
		next.PromptVersion = current.PromptVersion
	}
	if next.SkillID == "" {
		next.SkillID = current.SkillID
	}
	if next.SkillVersion == "" {
		next.SkillVersion = current.SkillVersion
	}
	if len(next.RetrievedIDs) == 0 {
		next.RetrievedIDs = current.RetrievedIDs
	}
	next.TokenUsage.InputTokens += current.TokenUsage.InputTokens
	next.TokenUsage.OutputTokens += current.TokenUsage.OutputTokens
	next.TokenUsage.TotalTokens += current.TokenUsage.TotalTokens
	return next
}

func addTokenUsage(current ai.TokenUsage, next ai.TokenUsage) ai.TokenUsage {
	current.InputTokens += next.InputTokens
	current.OutputTokens += next.OutputTokens
	current.TotalTokens += next.TotalTokens
	return current
}

func automatedPublisherForPlatform(platformType string) (publishing.Publisher, bool) {
	switch platformType {
	case xiaohongshu.PlatformType:
		return xiaohongshu.NewBrowserLongArticlePublisher(), true
	case platformTypeNetease:
		return browserplatform.NewPublisher(browserPublisherConfig(platformTypeNetease)), true
	case platformTypeToutiao:
		return browserplatform.NewPublisher(browserPublisherConfig(platformTypeToutiao)), true
	case platformTypeSohu:
		return browserplatform.NewPublisher(browserPublisherConfig(platformTypeSohu)), true
	default:
		return nil, false
	}
}

func nonNilAnyMap(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	return value
}
