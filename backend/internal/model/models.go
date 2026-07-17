package model

import (
	"encoding/json"
	"time"

	"geopress/backend/internal/domain"
)

type SubscriptionTier string

const (
	SubscriptionTierFree SubscriptionTier = "free"
	SubscriptionTierVIP  SubscriptionTier = "vip"
)

type SubscriptionStatus string

const (
	SubscriptionStatusActive   SubscriptionStatus = "active"
	SubscriptionStatusInactive SubscriptionStatus = "inactive"
	SubscriptionStatusExpired  SubscriptionStatus = "expired"
	SubscriptionStatusCanceled SubscriptionStatus = "canceled"
)

type SubscriptionPlanID string

const (
	SubscriptionPlanFree SubscriptionPlanID = "free"
	SubscriptionPlanVIP  SubscriptionPlanID = "vip"
)

type User struct {
	ID                        string             `json:"id"`
	Name                      string             `json:"name"`
	Email                     string             `json:"email"`
	IsPlatformAdmin           bool               `json:"isPlatformAdmin"`
	SubscriptionTier          SubscriptionTier   `json:"subscriptionTier"`
	SubscriptionPlanID        SubscriptionPlanID `json:"subscriptionPlanId"`
	SubscriptionStatus        SubscriptionStatus `json:"subscriptionStatus"`
	SubscriptionExpiresAt     *time.Time         `json:"subscriptionExpiresAt,omitempty"`
	MonthlyTokenBudgetCents   int                `json:"monthlyTokenBudgetCents"`
	MonthlyTokenUsedCents     int                `json:"monthlyTokenUsedCents"`
	MonthlyTokenInputUsed     int                `json:"monthlyTokenInputUsed"`
	MonthlyTokenOutputUsed    int                `json:"monthlyTokenOutputUsed"`
	SubscriptionCurrentPeriod string             `json:"subscriptionCurrentPeriod"`
	OnboardingCompleted       bool               `json:"onboardingCompleted"`
	OnboardingCompletedAt     *time.Time         `json:"onboardingCompletedAt,omitempty"`
	CreatedAt                 time.Time          `json:"createdAt"`
}

func (user User) HasActiveVIP(now time.Time) bool {
	if user.SubscriptionTier != SubscriptionTierVIP || user.SubscriptionStatus != SubscriptionStatusActive {
		return false
	}
	if user.SubscriptionExpiresAt != nil && !user.SubscriptionExpiresAt.After(now) {
		return false
	}
	return true
}

func (user User) TokenBudgetRemainingCents() int {
	remaining := user.MonthlyTokenBudgetCents - user.MonthlyTokenUsedCents
	if remaining < 0 {
		return 0
	}
	return remaining
}

type SubscriptionPlan struct {
	ID                      SubscriptionPlanID `json:"id"`
	Name                    string             `json:"name"`
	Tier                    SubscriptionTier   `json:"tier"`
	PriceCents              int                `json:"priceCents"`
	Currency                string             `json:"currency"`
	MonthlyTokenBudgetCents int                `json:"monthlyTokenBudgetCents"`
	InputTokenPricePer1K    int                `json:"inputTokenPricePer1k"`
	OutputTokenPricePer1K   int                `json:"outputTokenPricePer1k"`
	Enabled                 bool               `json:"enabled"`
}

type AITokenUsageEvent struct {
	ID                  string             `json:"id"`
	UserID              string             `json:"userId"`
	WorkspaceID         string             `json:"workspaceId"`
	GenerationRequestID string             `json:"generationRequestId"`
	Provider            string             `json:"provider"`
	Model               string             `json:"model"`
	SubscriptionPlanID  SubscriptionPlanID `json:"subscriptionPlanId"`
	InputTokens         int                `json:"inputTokens"`
	OutputTokens        int                `json:"outputTokens"`
	TotalTokens         int                `json:"totalTokens"`
	InputCostCents      int                `json:"inputCostCents"`
	OutputCostCents     int                `json:"outputCostCents"`
	TotalCostCents      int                `json:"totalCostCents"`
	BillingPeriod       string             `json:"billingPeriod"`
	CreatedAt           time.Time          `json:"createdAt"`
}

type WorkspaceType string

const (
	WorkspacePersonal WorkspaceType = "personal"
	WorkspaceCompany  WorkspaceType = "company"
)

type Workspace struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Type      WorkspaceType `json:"type"`
	Plan      string        `json:"plan"`
	Status    string        `json:"status"`
	Industry  string        `json:"industry"`
	Language  string        `json:"language"`
	Tone      string        `json:"tone"`
	CreatedAt time.Time     `json:"createdAt"`
}

type WorkspaceMember struct {
	UserID      string `json:"userId"`
	WorkspaceID string `json:"workspaceId"`
	Role        string `json:"role"`
	Name        string `json:"name,omitempty"`
	Email       string `json:"email,omitempty"`
}

type KnowledgeBase struct {
	ID              string     `json:"id"`
	WorkspaceID     string     `json:"workspaceId"`
	Name            string     `json:"name"`
	Description     string     `json:"description"`
	Status          string     `json:"status"`
	ItemCount       int        `json:"itemCount"`
	DeletedAt       *time.Time `json:"deletedAt,omitempty"`
	DeleteExpiresAt *time.Time `json:"deleteExpiresAt,omitempty"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

type KnowledgeItem struct {
	ID               string    `json:"id"`
	KnowledgeBaseIDs []string  `json:"knowledgeBaseIds"`
	WorkspaceID      string    `json:"workspaceId"`
	Type             string    `json:"type"`
	Title            string    `json:"title"`
	Content          string    `json:"content"`
	Enabled          bool      `json:"enabled"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type KnowledgeAsset struct {
	ID                   string         `json:"id"`
	WorkspaceID          string         `json:"workspaceId"`
	KnowledgeBaseIDs     []string       `json:"knowledgeBaseIds"`
	Title                string         `json:"title"`
	AssetType            string         `json:"assetType"`
	MimeType             string         `json:"mimeType"`
	OriginalFilename     string         `json:"originalFilename"`
	StorageKey           string         `json:"storageKey"`
	Checksum             string         `json:"checksum"`
	SourceData           []byte         `json:"-"`
	Status               string         `json:"status"`
	ErrorMessage         string         `json:"errorMessage"`
	Progress             int            `json:"progress"`
	ExtractedText        string         `json:"extractedText"`
	AIEnhancementEnabled bool           `json:"aiEnhancementEnabled"`
	AIEnhancementStatus  string         `json:"aiEnhancementStatus"`
	Metadata             map[string]any `json:"metadata"`
	DeletedAt            *time.Time     `json:"deletedAt,omitempty"`
	DeleteExpiresAt      *time.Time     `json:"deleteExpiresAt,omitempty"`
	CreatedAt            time.Time      `json:"createdAt"`
	UpdatedAt            time.Time      `json:"updatedAt"`
}

type KnowledgeChunk struct {
	ID                  string         `json:"id"`
	AssetID             string         `json:"assetId"`
	WorkspaceID         string         `json:"workspaceId"`
	KnowledgeBaseIDs    []string       `json:"knowledgeBaseIds"`
	ChunkIndex          int            `json:"chunkIndex"`
	Title               string         `json:"title"`
	Content             string         `json:"content"`
	SearchText          string         `json:"searchText"`
	Summary             string         `json:"summary"`
	Tags                []string       `json:"tags"`
	Metadata            map[string]any `json:"metadata"`
	Enabled             bool           `json:"enabled"`
	Embedding           []float32      `json:"-"`
	EmbeddingStatus     string         `json:"embeddingStatus"`
	EmbeddingError      string         `json:"embeddingError"`
	EmbeddingProvider   string         `json:"embeddingProvider"`
	EmbeddingModel      string         `json:"embeddingModel"`
	EmbeddingDimensions int            `json:"embeddingDimensions"`
	UpdatedAt           time.Time      `json:"updatedAt"`
}

type KnowledgeProcessingTask struct {
	ID           string     `json:"id"`
	AssetID      string     `json:"assetId"`
	WorkspaceID  string     `json:"workspaceId"`
	TaskType     string     `json:"taskType"`
	Status       string     `json:"status"`
	Progress     int        `json:"progress"`
	ErrorMessage string     `json:"errorMessage"`
	CreatedAt    time.Time  `json:"createdAt"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

type PlatformKnowledgeBase struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Description       string    `json:"description"`
	Category          string    `json:"category"`
	PriceCents        int       `json:"priceCents"`
	Currency          string    `json:"currency"`
	MarketplaceListed bool      `json:"marketplaceListed"`
	ItemCount         int       `json:"itemCount"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type PlatformKnowledgeItem struct {
	ID               string    `json:"id"`
	KnowledgeBaseIDs []string  `json:"knowledgeBaseIds"`
	Type             string    `json:"type"`
	Title            string    `json:"title"`
	Content          string    `json:"content"`
	Enabled          bool      `json:"enabled"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type MediaPlatform struct {
	ID                 string                           `json:"id"`
	Name               string                           `json:"name"`
	Type               string                           `json:"type"`
	Enabled            bool                             `json:"enabled"`
	SupportsArticle    bool                             `json:"supportsArticle"`
	SupportsImage      bool                             `json:"supportsImage"`
	SupportsScheduling bool                             `json:"supportsScheduling"`
	CredentialFields   []string                         `json:"credentialFields"`
	Capabilities       domain.MediaPlatformCapabilities `json:"capabilities"`
}

func (platform *MediaPlatform) EnsureCapabilities() {
	if platform == nil {
		return
	}
	if platform.CredentialFields == nil {
		platform.CredentialFields = []string{}
	}
	if platform.Capabilities.IsZero() {
		if platform.ID == "plt_xiaohongshu" || platform.Type == "xiaohongshu" {
			// 小红书已有浏览器二维码登录和浏览器发布路径，旧管理端请求缺省时也要保留这个能力契约。
			platform.Capabilities = domain.DefaultXiaohongshuCapabilities()
		} else {
			// 外部平台能力是后续矩阵、采集、发布共用的边界；旧布尔字段只作为兼容输入。
			platform.Capabilities = domain.LegacyCapabilities(platform.SupportsArticle, platform.SupportsImage, platform.SupportsScheduling, platform.CredentialFields)
		}
	}
	platform.Capabilities = domain.EnsureMediaSyncCapabilities(platform.Type, platform.Capabilities)
}

type MediaAccount struct {
	ID                  string            `json:"id"`
	WorkspaceID         string            `json:"workspaceId"`
	PlatformID          string            `json:"platformId"`
	Name                string            `json:"name"`
	ExternalID          string            `json:"externalId"`
	ConnectMethodID     string            `json:"connectMethodId"`
	LoginMethod         string            `json:"loginMethod"`
	CredentialMeta      map[string]string `json:"credentialMeta,omitempty"`
	Status              string            `json:"status"`
	AccountGroup        string            `json:"accountGroup"`
	ParentAccountID     string            `json:"parentAccountId"`
	OwnershipType       string            `json:"ownershipType"`
	OperatingRole       string            `json:"operatingRole"`
	Brand               string            `json:"brand"`
	BusinessLine        string            `json:"businessLine"`
	Region              string            `json:"region"`
	Store               string            `json:"store"`
	ResponsibleUserID   string            `json:"responsibleUserId"`
	TopologyVersion     int64             `json:"topologyVersion"`
	Persona             string            `json:"persona"`
	Positioning         string            `json:"positioning"`
	TargetAudience      string            `json:"targetAudience"`
	ContentCategories   []string          `json:"contentCategories"`
	HealthStatus        string            `json:"healthStatus"`
	HealthNotes         string            `json:"healthNotes"`
	AuthorizationScopes []string          `json:"authorizationScopes"`
	SyncEnabled         bool              `json:"syncEnabled"`
	LastSyncJobID       string            `json:"lastSyncJobId"`
	LastSyncStatus      string            `json:"lastSyncStatus"`
	LastSyncMessage     string            `json:"lastSyncMessage"`
	LastProfileSyncedAt *time.Time        `json:"lastProfileSyncedAt,omitempty"`
	LastMetricsSyncedAt *time.Time        `json:"lastMetricsSyncedAt,omitempty"`
	NextSyncAt          *time.Time        `json:"nextSyncAt,omitempty"`
	MatrixMetadata      map[string]any    `json:"matrixMetadata"`
	ExpiresAt           *time.Time        `json:"expiresAt,omitempty"`
	LastCheckedAt       time.Time         `json:"lastCheckedAt"`
}

type MediaAccountAssignment struct {
	ID                  string     `json:"id"`
	WorkspaceID         string     `json:"workspaceId"`
	MediaAccountID      string     `json:"mediaAccountId"`
	ParentAccountID     string     `json:"parentAccountId"`
	AccountGroup        string     `json:"accountGroup"`
	OperatingRole       string     `json:"operatingRole"`
	Brand               string     `json:"brand"`
	BusinessLine        string     `json:"businessLine"`
	Region              string     `json:"region"`
	Store               string     `json:"store"`
	ResponsibleUserID   string     `json:"responsibleUserId"`
	ResponsibleUserName string     `json:"responsibleUserName"`
	EffectiveFrom       time.Time  `json:"effectiveFrom"`
	EffectiveTo         *time.Time `json:"effectiveTo,omitempty"`
	Version             int64      `json:"version"`
	ChangedByUserID     string     `json:"changedByUserId"`
	BulkOperationID     string     `json:"bulkOperationId"`
	CreatedAt           time.Time  `json:"createdAt"`
}

type MediaAccountBulkOperation struct {
	ID             string           `json:"id"`
	WorkspaceID    string           `json:"workspaceId"`
	UserID         string           `json:"userId"`
	IdempotencyKey string           `json:"idempotencyKey"`
	RequestHash    string           `json:"requestHash"`
	Action         string           `json:"action"`
	TargetIDs      []string         `json:"targetIds"`
	Outcomes       []map[string]any `json:"outcomes"`
	Status         string           `json:"status"`
	CreatedAt      time.Time        `json:"createdAt"`
	UpdatedAt      time.Time        `json:"updatedAt"`
}

type MediaAccountMetricSnapshot struct {
	ID                 string                    `json:"id"`
	WorkspaceID        string                    `json:"workspaceId"`
	MediaAccountID     string                    `json:"mediaAccountId"`
	PlatformID         string                    `json:"platformId"`
	Source             string                    `json:"source"`
	CapturedAt         time.Time                 `json:"capturedAt"`
	FollowerCount      int                       `json:"followerCount"`
	FollowingCount     int                       `json:"followingCount"`
	ContentCount       int                       `json:"contentCount"`
	TotalLikeCount     int                       `json:"totalLikeCount"`
	TotalFavoriteCount int                       `json:"totalFavoriteCount"`
	TotalCommentCount  int                       `json:"totalCommentCount"`
	TotalShareCount    int                       `json:"totalShareCount"`
	EngagementRate     float64                   `json:"engagementRate"`
	AudienceSignals    map[string]any            `json:"audienceSignals"`
	Profile            map[string]any            `json:"profile"`
	RawMetrics         map[string]any            `json:"rawMetrics"`
	FreshnessStatus    string                    `json:"freshnessStatus"`
	CreatedAt          time.Time                 `json:"createdAt"`
	NormalizedMetrics  *NormalizedAccountMetrics `json:"normalizedMetrics,omitempty"`
}

type ContentMetric struct {
	ID                  string                    `json:"id"`
	WorkspaceID         string                    `json:"workspaceId"`
	ContentID           string                    `json:"contentId"`
	PublishJobID        string                    `json:"publishJobId"`
	MediaAccountID      string                    `json:"mediaAccountId"`
	PlatformID          string                    `json:"platformId"`
	ExternalContentID   string                    `json:"externalContentId"`
	ExternalURL         string                    `json:"externalUrl"`
	MetricDate          string                    `json:"metricDate"`
	CapturedAt          time.Time                 `json:"capturedAt"`
	ImpressionCount     int                       `json:"impressionCount"`
	ViewCount           int                       `json:"viewCount"`
	LikeCount           int                       `json:"likeCount"`
	CommentCount        int                       `json:"commentCount"`
	ShareCount          int                       `json:"shareCount"`
	FavoriteCount       int                       `json:"favoriteCount"`
	ClickCount          int                       `json:"clickCount"`
	EngagementRate      float64                   `json:"engagementRate"`
	AttributionMetadata map[string]any            `json:"attributionMetadata"`
	RawMetrics          map[string]any            `json:"rawMetrics"`
	CreatedAt           time.Time                 `json:"createdAt"`
	NormalizedMetrics   *NormalizedContentMetrics `json:"normalizedMetrics,omitempty"`
}

type NormalizedMetricValue struct {
	Value           *float64 `json:"value"`
	Status          string   `json:"status"`
	Reason          string   `json:"reason,omitempty"`
	SourceKey       string   `json:"sourceKey,omitempty"`
	AggregationMode string   `json:"aggregationMode"`
	Basis           string   `json:"basis,omitempty"`
}

type NormalizedAccountMetrics struct {
	FollowerCount          NormalizedMetricValue `json:"followerCount"`
	FollowingCount         NormalizedMetricValue `json:"followingCount"`
	ContentCount           NormalizedMetricValue `json:"contentCount"`
	TotalLikeCount         NormalizedMetricValue `json:"totalLikeCount"`
	TotalFavoriteCount     NormalizedMetricValue `json:"totalFavoriteCount"`
	TotalCommentCount      NormalizedMetricValue `json:"totalCommentCount"`
	TotalShareCount        NormalizedMetricValue `json:"totalShareCount"`
	LikedAndFavoritedCount NormalizedMetricValue `json:"likedAndFavoritedCount"`
	EngagementRate         NormalizedMetricValue `json:"engagementRate"`
}

type NormalizedContentMetrics struct {
	ImpressionCount        NormalizedMetricValue `json:"impressionCount"`
	ViewCount              NormalizedMetricValue `json:"viewCount"`
	LikeCount              NormalizedMetricValue `json:"likeCount"`
	CommentCount           NormalizedMetricValue `json:"commentCount"`
	ShareCount             NormalizedMetricValue `json:"shareCount"`
	FavoriteCount          NormalizedMetricValue `json:"favoriteCount"`
	ClickCount             NormalizedMetricValue `json:"clickCount"`
	EngagementCount        NormalizedMetricValue `json:"engagementCount"`
	EngagementCompleteness string                `json:"engagementCompleteness"`
	EngagementRate         NormalizedMetricValue `json:"engagementRate"`
}

type MediaAccountSyncJob struct {
	ID                string                    `json:"id"`
	WorkspaceID       string                    `json:"workspaceId"`
	MediaAccountID    string                    `json:"mediaAccountId"`
	PlatformID        string                    `json:"platformId"`
	RequestedByUserID string                    `json:"requestedByUserId"`
	SyncType          string                    `json:"syncType"`
	Status            string                    `json:"status"`
	RequestedAt       time.Time                 `json:"requestedAt"`
	StartedAt         *time.Time                `json:"startedAt,omitempty"`
	FinishedAt        *time.Time                `json:"finishedAt,omitempty"`
	IdempotencyKey    string                    `json:"idempotencyKey"`
	RequestPayload    map[string]any            `json:"requestPayload"`
	RequestHash       string                    `json:"-"`
	ResultSummary     map[string]any            `json:"resultSummary"`
	ErrorMessage      string                    `json:"errorMessage"`
	AttemptCount      int                       `json:"attemptCount"`
	MaxAttempts       int                       `json:"maxAttempts"`
	LastAttemptAt     *time.Time                `json:"lastAttemptAt,omitempty"`
	NextAttemptAt     *time.Time                `json:"nextAttemptAt,omitempty"`
	LeaseOwner        string                    `json:"-"`
	LeaseToken        string                    `json:"-"`
	LeaseExpiresAt    *time.Time                `json:"-"`
	LastErrorCode     string                    `json:"lastErrorCode"`
	AttemptHistory    []MediaAccountSyncAttempt `json:"attemptHistory"`
	CreatedAt         time.Time                 `json:"createdAt"`
	UpdatedAt         time.Time                 `json:"updatedAt"`
}

type MediaAccountSyncAttempt struct {
	Attempt    int       `json:"attempt"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt"`
	ErrorCode  string    `json:"errorCode,omitempty"`
	Message    string    `json:"message,omitempty"`
}

type MediaAccountMatrixItem struct {
	Account            MediaAccount                `json:"account"`
	Platform           MediaPlatform               `json:"platform"`
	LatestSnapshot     *MediaAccountMetricSnapshot `json:"latestSnapshot,omitempty"`
	LatestSyncJob      *MediaAccountSyncJob        `json:"latestSyncJob,omitempty"`
	ContentMetricCount int                         `json:"contentMetricCount"`
	DataFreshness      string                      `json:"dataFreshness"`
	Warnings           []string                    `json:"warnings"`
}

type MediaAccountLoginSession struct {
	ID          string
	WorkspaceID string
	AccountID   string
	Platform    string
	ProfileDir  string
	LoginURL    string
	StateFile   string
	Status      string
	ExpiresAt   time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type CreatorVerificationState string

const (
	CreatorVerificationUnverified CreatorVerificationState = "unverified"
	CreatorVerificationPending    CreatorVerificationState = "pending"
	CreatorVerificationVerified   CreatorVerificationState = "verified"
	CreatorVerificationRejected   CreatorVerificationState = "rejected"
)

type CreatorAvailabilityStatus string

const (
	CreatorAvailabilityAvailable   CreatorAvailabilityStatus = "available"
	CreatorAvailabilityLimited     CreatorAvailabilityStatus = "limited"
	CreatorAvailabilityUnavailable CreatorAvailabilityStatus = "unavailable"
)

type Creator struct {
	ID                  string                    `json:"id"`
	DisplayName         string                    `json:"displayName"`
	LegalName           string                    `json:"legalName,omitempty"`
	Bio                 string                    `json:"bio"`
	AvatarURL           string                    `json:"avatarUrl"`
	ContactEmail        string                    `json:"contactEmail,omitempty"`
	Verticals           []string                  `json:"verticals"`
	AudienceAttributes  map[string]string         `json:"audienceAttributes"`
	BasePriceCents      int                       `json:"basePriceCents"`
	Currency            string                    `json:"currency"`
	AvailabilityStatus  CreatorAvailabilityStatus `json:"availabilityStatus"`
	CollaborationPolicy string                    `json:"collaborationPolicy"`
	VerificationState   CreatorVerificationState  `json:"verificationState"`
	BrandSafetyLevel    string                    `json:"brandSafetyLevel"`
	CreatedAt           time.Time                 `json:"createdAt"`
	UpdatedAt           time.Time                 `json:"updatedAt"`
}

type CreatorMediaAccount struct {
	ID                    string            `json:"id"`
	CreatorID             string            `json:"creatorId"`
	PlatformID            string            `json:"platformId"`
	PlatformName          string            `json:"platformName"`
	Handle                string            `json:"handle"`
	ProfileURL            string            `json:"profileUrl"`
	FollowerCount         int               `json:"followerCount"`
	AverageEngagementRate float64           `json:"averageEngagementRate"`
	Verticals             []string          `json:"verticals"`
	AudienceAttributes    map[string]string `json:"audienceAttributes"`
	AccountAccessMode     string            `json:"accountAccessMode"`
	Verified              bool              `json:"verified"`
	CreatedAt             time.Time         `json:"createdAt"`
	UpdatedAt             time.Time         `json:"updatedAt"`
}

type CreatorShortlist struct {
	ID                  string    `json:"id"`
	WorkspaceID         string    `json:"workspaceId"`
	CreatorID           string    `json:"creatorId"`
	Name                string    `json:"name"`
	FitScore            int       `json:"fitScore"`
	QualificationStatus string    `json:"qualificationStatus"`
	BrandSafetyLevel    string    `json:"brandSafetyLevel"`
	BrandSafetyNotes    string    `json:"brandSafetyNotes"`
	OperatorNotes       string    `json:"operatorNotes"`
	CreatedByUserID     string    `json:"createdByUserId"`
	CreatedAt           time.Time `json:"createdAt"`
	UpdatedAt           time.Time `json:"updatedAt"`
}

type CreatorCampaignBriefStatus string

const (
	CreatorCampaignBriefDraft    CreatorCampaignBriefStatus = "draft"
	CreatorCampaignBriefActive   CreatorCampaignBriefStatus = "active"
	CreatorCampaignBriefArchived CreatorCampaignBriefStatus = "archived"
)

type CreatorCampaignBrief struct {
	ID                      string                     `json:"id"`
	WorkspaceID             string                     `json:"workspaceId"`
	Title                   string                     `json:"title"`
	Objective               string                     `json:"objective"`
	ProductName             string                     `json:"productName"`
	TargetAudience          string                     `json:"targetAudience"`
	PlatformTargets         []string                   `json:"platformTargets"`
	DeliverableRequirements []string                   `json:"deliverableRequirements"`
	DisclosureRequirements  []string                   `json:"disclosureRequirements"`
	ProhibitedClaims        []string                   `json:"prohibitedClaims"`
	AuthorizationScope      string                     `json:"authorizationScope"`
	ContentUsageRights      string                     `json:"contentUsageRights"`
	ReviewWindowHours       int                        `json:"reviewWindowHours"`
	DeadlineAt              *time.Time                 `json:"deadlineAt,omitempty"`
	BudgetCents             int                        `json:"budgetCents"`
	Currency                string                     `json:"currency"`
	Status                  CreatorCampaignBriefStatus `json:"status"`
	CreatedByUserID         string                     `json:"createdByUserId"`
	CreatedAt               time.Time                  `json:"createdAt"`
	UpdatedAt               time.Time                  `json:"updatedAt"`
}

type CreatorOrderStatus string

const (
	CreatorOrderProposed   CreatorOrderStatus = "proposed"
	CreatorOrderAccepted   CreatorOrderStatus = "accepted"
	CreatorOrderInProgress CreatorOrderStatus = "in_progress"
	CreatorOrderSubmitted  CreatorOrderStatus = "submitted"
	CreatorOrderApproved   CreatorOrderStatus = "approved"
	CreatorOrderPublished  CreatorOrderStatus = "published"
	CreatorOrderCompleted  CreatorOrderStatus = "completed"
	CreatorOrderCanceled   CreatorOrderStatus = "canceled"
	CreatorOrderDisputed   CreatorOrderStatus = "disputed"
)

type CreatorOrder struct {
	ID                      string             `json:"id"`
	WorkspaceID             string             `json:"workspaceId"`
	BriefID                 string             `json:"briefId"`
	CreatorID               string             `json:"creatorId"`
	Status                  CreatorOrderStatus `json:"status"`
	PriceCents              int                `json:"priceCents"`
	DepositCents            int                `json:"depositCents"`
	ServiceFeeCents         int                `json:"serviceFeeCents"`
	Currency                string             `json:"currency"`
	DisclosureRequirements  []string           `json:"disclosureRequirements"`
	DeliverableRequirements []string           `json:"deliverableRequirements"`
	AuthorizationScope      string             `json:"authorizationScope"`
	ContentUsageRights      string             `json:"contentUsageRights"`
	DueAt                   *time.Time         `json:"dueAt,omitempty"`
	AcceptedAt              *time.Time         `json:"acceptedAt,omitempty"`
	CompletedAt             *time.Time         `json:"completedAt,omitempty"`
	LastMessage             string             `json:"lastMessage"`
	CreatedByUserID         string             `json:"createdByUserId"`
	CreatedAt               time.Time          `json:"createdAt"`
	UpdatedAt               time.Time          `json:"updatedAt"`
}

type CreatorDeliverableStatus string

const (
	CreatorDeliverableSubmitted         CreatorDeliverableStatus = "submitted"
	CreatorDeliverableRevisionRequested CreatorDeliverableStatus = "revision_requested"
	CreatorDeliverableApproved          CreatorDeliverableStatus = "approved"
	CreatorDeliverableRejected          CreatorDeliverableStatus = "rejected"
	CreatorDeliverablePublished         CreatorDeliverableStatus = "published"
)

type CreatorDeliverable struct {
	ID                   string                   `json:"id"`
	WorkspaceID          string                   `json:"workspaceId"`
	OrderID              string                   `json:"orderId"`
	CreatorID            string                   `json:"creatorId"`
	Type                 string                   `json:"type"`
	Title                string                   `json:"title"`
	Content              string                   `json:"content"`
	AssetURLs            []string                 `json:"assetUrls"`
	Status               CreatorDeliverableStatus `json:"status"`
	ExternalURL          string                   `json:"externalUrl"`
	PublicationProofURL  string                   `json:"publicationProofUrl"`
	PublicationProofNote string                   `json:"publicationProofNote"`
	ReviewFeedback       string                   `json:"reviewFeedback"`
	Revision             int                      `json:"revision"`
	SubmittedAt          time.Time                `json:"submittedAt"`
	ReviewedAt           *time.Time               `json:"reviewedAt,omitempty"`
	PublishedAt          *time.Time               `json:"publishedAt,omitempty"`
	CreatedAt            time.Time                `json:"createdAt"`
	UpdatedAt            time.Time                `json:"updatedAt"`
}

type CreatorSettlementStatus string

const (
	CreatorSettlementPending  CreatorSettlementStatus = "pending"
	CreatorSettlementInvoiced CreatorSettlementStatus = "invoiced"
	CreatorSettlementPayable  CreatorSettlementStatus = "payable"
	CreatorSettlementPaid     CreatorSettlementStatus = "paid"
	CreatorSettlementRefunded CreatorSettlementStatus = "refunded"
	CreatorSettlementDisputed CreatorSettlementStatus = "disputed"
	CreatorSettlementCanceled CreatorSettlementStatus = "canceled"
)

type CreatorSettlement struct {
	ID                 string                  `json:"id"`
	WorkspaceID        string                  `json:"workspaceId"`
	OrderID            string                  `json:"orderId"`
	CreatorID          string                  `json:"creatorId"`
	Status             CreatorSettlementStatus `json:"status"`
	PriceCents         int                     `json:"priceCents"`
	DepositCents       int                     `json:"depositCents"`
	ServiceFeeCents    int                     `json:"serviceFeeCents"`
	CreatorPayoutCents int                     `json:"creatorPayoutCents"`
	Currency           string                  `json:"currency"`
	InvoiceID          string                  `json:"invoiceId"`
	DueAt              *time.Time              `json:"dueAt,omitempty"`
	PaidAt             *time.Time              `json:"paidAt,omitempty"`
	CreatedAt          time.Time               `json:"createdAt"`
	UpdatedAt          time.Time               `json:"updatedAt"`
}

type CreatorComplianceEvidenceType string

const (
	CreatorEvidenceAdDisclosure     CreatorComplianceEvidenceType = "ad_disclosure"
	CreatorEvidenceAuthorization    CreatorComplianceEvidenceType = "authorization_record"
	CreatorEvidenceUsageRights      CreatorComplianceEvidenceType = "usage_rights"
	CreatorEvidenceReviewLog        CreatorComplianceEvidenceType = "review_log"
	CreatorEvidencePublicationProof CreatorComplianceEvidenceType = "publication_proof"
	CreatorEvidenceDisputeRecord    CreatorComplianceEvidenceType = "dispute_record"
)

type CreatorComplianceEvidence struct {
	ID                 string                        `json:"id"`
	WorkspaceID        string                        `json:"workspaceId"`
	OrderID            string                        `json:"orderId"`
	DeliverableID      string                        `json:"deliverableId"`
	CreatorID          string                        `json:"creatorId"`
	EvidenceType       CreatorComplianceEvidenceType `json:"evidenceType"`
	DisclosureText     string                        `json:"disclosureText"`
	AuthorizationScope string                        `json:"authorizationScope"`
	ContentUsageRights string                        `json:"contentUsageRights"`
	ExternalURL        string                        `json:"externalUrl"`
	FileURL            string                        `json:"fileUrl"`
	Notes              string                        `json:"notes"`
	CreatedByUserID    string                        `json:"createdByUserId"`
	CreatedAt          time.Time                     `json:"createdAt"`
}

type ContentStatus string

const (
	ContentDraft     ContentStatus = "draft"
	ContentReview    ContentStatus = "review"
	ContentApproved  ContentStatus = "approved"
	ContentScheduled ContentStatus = "scheduled"
	ContentPublished ContentStatus = "published"
	ContentFailed    ContentStatus = "failed"
	ContentArchived  ContentStatus = "archived"
)

type Content struct {
	ID                       string         `json:"id"`
	WorkspaceID              string         `json:"workspaceId"`
	KnowledgeBaseID          string         `json:"knowledgeBaseId"`
	AttributedMediaAccountID string         `json:"attributedMediaAccountId"`
	Title                    string         `json:"title"`
	Summary                  string         `json:"summary"`
	Body                     string         `json:"body"`
	Keywords                 []string       `json:"keywords"`
	Status                   ContentStatus  `json:"status"`
	Author                   string         `json:"author"`
	Source                   string         `json:"source"`
	AttributionMetadata      map[string]any `json:"attributionMetadata"`
	UpdatedAt                time.Time      `json:"updatedAt"`
}

type ContentVariantStatus string

const (
	ContentVariantDraft     ContentVariantStatus = "draft"
	ContentVariantReview    ContentVariantStatus = "review"
	ContentVariantReady     ContentVariantStatus = "ready"
	ContentVariantScheduled ContentVariantStatus = "scheduled"
	ContentVariantPublished ContentVariantStatus = "published"
	ContentVariantFailed    ContentVariantStatus = "failed"
	ContentVariantArchived  ContentVariantStatus = "archived"
)

type ContentVariant struct {
	ID                  string               `json:"id"`
	WorkspaceID         string               `json:"workspaceId"`
	MasterContentID     string               `json:"masterContentId"`
	PlatformID          string               `json:"platformId"`
	PublishFormatID     string               `json:"publishFormatId"`
	MediaAccountID      string               `json:"mediaAccountId"`
	Title               string               `json:"title"`
	Summary             string               `json:"summary"`
	Body                string               `json:"body"`
	Keywords            []string             `json:"keywords"`
	Status              ContentVariantStatus `json:"status"`
	Source              string               `json:"source"`
	GenerationRequestID string               `json:"generationRequestId"`
	GenerationRunID     string               `json:"generationRunId"`
	Provenance          map[string]any       `json:"provenance"`
	CreatedAt           time.Time            `json:"createdAt"`
	UpdatedAt           time.Time            `json:"updatedAt"`
}

type GenerationRequest struct {
	ID                    string         `json:"id"`
	WorkspaceID           string         `json:"workspaceId"`
	UserID                string         `json:"userId"`
	KnowledgeBaseID       string         `json:"knowledgeBaseId"`
	ContentID             string         `json:"contentId"`
	SkillPackageVersionID string         `json:"skillPackageVersionId"`
	Provider              string         `json:"provider"`
	Model                 string         `json:"model"`
	ContentType           string         `json:"contentType"`
	Keywords              []string       `json:"keywords"`
	Prompt                string         `json:"prompt"`
	PromptVersion         string         `json:"promptVersion"`
	SkillID               string         `json:"skillId"`
	SkillVersion          string         `json:"skillVersion"`
	RetrievedKnowledgeIDs []string       `json:"retrievedKnowledgeIds"`
	RawOutput             string         `json:"rawOutput"`
	ParsedOutput          string         `json:"parsedOutput"`
	InputTokens           int            `json:"inputTokens"`
	OutputTokens          int            `json:"outputTokens"`
	TotalTokens           int            `json:"totalTokens"`
	Status                string         `json:"status"`
	ErrorMessage          string         `json:"errorMessage"`
	AttributionMetadata   map[string]any `json:"attributionMetadata"`
	CreatedAt             time.Time      `json:"createdAt"`
}

type CampaignStatus string

const (
	CampaignDraft     CampaignStatus = "draft"
	CampaignPlanned   CampaignStatus = "planned"
	CampaignActive    CampaignStatus = "active"
	CampaignPaused    CampaignStatus = "paused"
	CampaignCompleted CampaignStatus = "completed"
	CampaignArchived  CampaignStatus = "archived"
)

type Campaign struct {
	ID              string         `json:"id"`
	WorkspaceID     string         `json:"workspaceId"`
	Name            string         `json:"name"`
	Description     string         `json:"description"`
	Status          CampaignStatus `json:"status"`
	Goal            string         `json:"goal"`
	Products        []string       `json:"products"`
	TargetAudiences []string       `json:"targetAudiences"`
	Channels        []string       `json:"channels"`
	MediaAccountIDs []string       `json:"mediaAccountIds"`
	StartAt         *time.Time     `json:"startAt,omitempty"`
	EndAt           *time.Time     `json:"endAt,omitempty"`
	BudgetCents     int            `json:"budgetCents"`
	Currency        string         `json:"currency"`
	ContentQuota    int            `json:"contentQuota"`
	ApprovalPolicy  string         `json:"approvalPolicy"`
	SuccessMetrics  []string       `json:"successMetrics"`
	Metadata        map[string]any `json:"metadata"`
	CreatedAt       time.Time      `json:"createdAt"`
	UpdatedAt       time.Time      `json:"updatedAt"`
}

type CampaignWorkflowStatus string

const (
	CampaignWorkflowDraft       CampaignWorkflowStatus = "draft"
	CampaignWorkflowRunning     CampaignWorkflowStatus = "running"
	CampaignWorkflowWaitingUser CampaignWorkflowStatus = "waiting_user"
	CampaignWorkflowCompleted   CampaignWorkflowStatus = "completed"
	CampaignWorkflowFailed      CampaignWorkflowStatus = "failed"
	CampaignWorkflowCanceled    CampaignWorkflowStatus = "canceled"
	CampaignWorkflowPaused      CampaignWorkflowStatus = "paused"
)

type CampaignWorkflowNodeStatus string

const (
	CampaignWorkflowNodePending     CampaignWorkflowNodeStatus = "pending"
	CampaignWorkflowNodeRunning     CampaignWorkflowNodeStatus = "running"
	CampaignWorkflowNodeWaitingUser CampaignWorkflowNodeStatus = "waiting_user"
	CampaignWorkflowNodeCompleted   CampaignWorkflowNodeStatus = "completed"
	CampaignWorkflowNodeFailed      CampaignWorkflowNodeStatus = "failed"
	CampaignWorkflowNodeSkipped     CampaignWorkflowNodeStatus = "skipped"
	CampaignWorkflowNodeCanceled    CampaignWorkflowNodeStatus = "canceled"
)

type CampaignWorkflowActorType string

const (
	CampaignWorkflowActorUser   CampaignWorkflowActorType = "user"
	CampaignWorkflowActorAI     CampaignWorkflowActorType = "ai"
	CampaignWorkflowActorSystem CampaignWorkflowActorType = "system"
)

type CampaignWorkflowArtifactStatus string

const (
	CampaignWorkflowArtifactDraft      CampaignWorkflowArtifactStatus = "draft"
	CampaignWorkflowArtifactActive     CampaignWorkflowArtifactStatus = "active"
	CampaignWorkflowArtifactAccepted   CampaignWorkflowArtifactStatus = "accepted"
	CampaignWorkflowArtifactRejected   CampaignWorkflowArtifactStatus = "rejected"
	CampaignWorkflowArtifactSuperseded CampaignWorkflowArtifactStatus = "superseded"
)

type CampaignGoalBrief struct {
	Objective       string   `json:"objective"`
	TargetAudiences []string `json:"targetAudiences"`
	Products        []string `json:"products"`
	Period          string   `json:"period"`
	SuccessMetrics  []string `json:"successMetrics"`
}

type AgentSessionStatus string

const (
	AgentSessionActive    AgentSessionStatus = "active"
	AgentSessionCompleted AgentSessionStatus = "completed"
	AgentSessionCanceled  AgentSessionStatus = "canceled"
	AgentSessionFailed    AgentSessionStatus = "failed"
)

type AgentSessionWindowState string

const (
	AgentSessionWindowOpen   AgentSessionWindowState = "open"
	AgentSessionWindowHidden AgentSessionWindowState = "hidden"
)

type AgentMessageActorType string

const (
	AgentMessageActorUser   AgentMessageActorType = "user"
	AgentMessageActorAI     AgentMessageActorType = "ai"
	AgentMessageActorSystem AgentMessageActorType = "system"
	AgentMessageActorTool   AgentMessageActorType = "tool"
)

type AgentMessageType string

const (
	AgentMessageText       AgentMessageType = "text"
	AgentMessagePrompt     AgentMessageType = "prompt"
	AgentMessageArtifact   AgentMessageType = "artifact"
	AgentMessageAction     AgentMessageType = "action"
	AgentMessageValidation AgentMessageType = "validation"
	AgentMessageSystem     AgentMessageType = "system"
)

type AgentSession struct {
	ID                        string                  `json:"id"`
	WorkspaceID               string                  `json:"workspaceId"`
	UserID                    string                  `json:"userId"`
	AgentKey                  string                  `json:"agentKey"`
	Surface                   string                  `json:"surface"`
	EntryIntent               string                  `json:"entryIntent"`
	WorkflowDefinitionKey     string                  `json:"workflowDefinitionKey"`
	WorkflowDefinitionVersion string                  `json:"workflowDefinitionVersion"`
	ActiveWorkflowID          string                  `json:"activeWorkflowId"`
	CurrentNodeKey            string                  `json:"currentNodeKey"`
	Status                    AgentSessionStatus      `json:"status"`
	WindowState               AgentSessionWindowState `json:"windowState"`
	AllowedActions            []string                `json:"allowedActions"`
	Metadata                  map[string]any          `json:"metadata"`
	CreatedAt                 time.Time               `json:"createdAt"`
	UpdatedAt                 time.Time               `json:"updatedAt"`
}

type AgentMessage struct {
	ID          string                `json:"id"`
	WorkspaceID string                `json:"workspaceId"`
	SessionID   string                `json:"sessionId"`
	WorkflowID  string                `json:"workflowId"`
	NodeID      string                `json:"nodeId"`
	ActorType   AgentMessageActorType `json:"actorType"`
	MessageType AgentMessageType      `json:"messageType"`
	ContentText string                `json:"contentText"`
	Content     map[string]any        `json:"content"`
	ActionType  string                `json:"actionType"`
	CreatedAt   time.Time             `json:"createdAt"`
}

type CampaignWorkflow struct {
	ID                        string                 `json:"id"`
	WorkspaceID               string                 `json:"workspaceId"`
	UserID                    string                 `json:"userId"`
	CampaignID                string                 `json:"campaignId"`
	AgentSessionID            string                 `json:"agentSessionId"`
	WorkflowDefinitionKey     string                 `json:"workflowDefinitionKey"`
	WorkflowDefinitionVersion string                 `json:"workflowDefinitionVersion"`
	SourceMessageID           string                 `json:"sourceMessageId"`
	TriggerIntent             string                 `json:"triggerIntent"`
	Title                     string                 `json:"title"`
	Objective                 string                 `json:"objective"`
	AutomationMode            string                 `json:"automationMode"`
	ApprovalPolicy            string                 `json:"approvalPolicy"`
	Status                    CampaignWorkflowStatus `json:"status"`
	CurrentNodeKey            string                 `json:"currentNodeKey"`
	Brief                     CampaignGoalBrief      `json:"brief"`
	ContextSnapshot           map[string]any         `json:"contextSnapshot"`
	Metadata                  map[string]any         `json:"metadata"`
	CreatedAt                 time.Time              `json:"createdAt"`
	UpdatedAt                 time.Time              `json:"updatedAt"`
}

type CampaignWorkflowNode struct {
	ID                 string                     `json:"id"`
	WorkspaceID        string                     `json:"workspaceId"`
	WorkflowID         string                     `json:"workflowId"`
	NodeKey            string                     `json:"nodeKey"`
	NodeType           string                     `json:"nodeType"`
	Title              string                     `json:"title"`
	Status             CampaignWorkflowNodeStatus `json:"status"`
	Input              map[string]any             `json:"input"`
	Output             map[string]any             `json:"output"`
	ErrorMessage       string                     `json:"errorMessage"`
	RequiresUserAction bool                       `json:"requiresUserAction"`
	StartedAt          *time.Time                 `json:"startedAt,omitempty"`
	CompletedAt        *time.Time                 `json:"completedAt,omitempty"`
	CreatedAt          time.Time                  `json:"createdAt"`
	UpdatedAt          time.Time                  `json:"updatedAt"`
}

type CampaignWorkflowAction struct {
	ID                  string                    `json:"id"`
	WorkspaceID         string                    `json:"workspaceId"`
	WorkflowID          string                    `json:"workflowId"`
	NodeID              string                    `json:"nodeId"`
	ActorType           CampaignWorkflowActorType `json:"actorType"`
	ActorUserID         string                    `json:"actorUserId"`
	ActionType          string                    `json:"actionType"`
	Input               map[string]any            `json:"input"`
	Output              map[string]any            `json:"output"`
	TargetType          string                    `json:"targetType"`
	TargetID            string                    `json:"targetId"`
	GenerationRequestID string                    `json:"generationRequestId"`
	CreatedAt           time.Time                 `json:"createdAt"`
}

type CampaignWorkflowArtifact struct {
	ID                  string                         `json:"id"`
	WorkspaceID         string                         `json:"workspaceId"`
	WorkflowID          string                         `json:"workflowId"`
	NodeID              string                         `json:"nodeId"`
	ArtifactType        string                         `json:"artifactType"`
	Version             int                            `json:"version"`
	Status              CampaignWorkflowArtifactStatus `json:"status"`
	Content             map[string]any                 `json:"content"`
	SourceActionID      string                         `json:"sourceActionId"`
	GenerationRequestID string                         `json:"generationRequestId"`
	CreatedByType       CampaignWorkflowActorType      `json:"createdByType"`
	CreatedByUserID     string                         `json:"createdByUserId"`
	CreatedAt           time.Time                      `json:"createdAt"`
}

type CampaignTopicStatus string

const (
	CampaignTopicIdea      CampaignTopicStatus = "idea"
	CampaignTopicPlanned   CampaignTopicStatus = "planned"
	CampaignTopicDrafted   CampaignTopicStatus = "drafted"
	CampaignTopicApproved  CampaignTopicStatus = "approved"
	CampaignTopicScheduled CampaignTopicStatus = "scheduled"
	CampaignTopicPublished CampaignTopicStatus = "published"
	CampaignTopicCanceled  CampaignTopicStatus = "canceled"
)

type CampaignTopic struct {
	ID             string              `json:"id"`
	WorkspaceID    string              `json:"workspaceId"`
	CampaignID     string              `json:"campaignId"`
	Title          string              `json:"title"`
	Brief          string              `json:"brief"`
	ContentType    string              `json:"contentType"`
	TargetAudience string              `json:"targetAudience"`
	FunnelStage    string              `json:"funnelStage"`
	Keywords       []string            `json:"keywords"`
	Status         CampaignTopicStatus `json:"status"`
	ContentID      string              `json:"contentId"`
	Metadata       map[string]any      `json:"metadata"`
	CreatedAt      time.Time           `json:"createdAt"`
	UpdatedAt      time.Time           `json:"updatedAt"`
}

type CampaignAttributionMetadata struct {
	Source                string   `json:"source"`
	EntryPoint            string   `json:"entryPoint"`
	RequestID             string   `json:"requestId"`
	SkillPackageVersionID string   `json:"skillPackageVersionId"`
	KnowledgeBaseIDs      []string `json:"knowledgeBaseIds"`
	OperatorNotes         string   `json:"operatorNotes"`
}

type CampaignAccountScope struct {
	MediaAccountIDs []string `json:"mediaAccountIds"`
	Channels        []string `json:"channels"`
}

type CampaignPublishWindowIntent struct {
	StartAt *time.Time `json:"startAt,omitempty"`
	EndAt   *time.Time `json:"endAt,omitempty"`
}

type CampaignPlanDraftTopic struct {
	ClientID       string               `json:"clientId"`
	Title          string               `json:"title"`
	Brief          string               `json:"brief"`
	ContentType    string               `json:"contentType"`
	TargetAudience string               `json:"targetAudience"`
	FunnelStage    string               `json:"funnelStage"`
	Keywords       []string             `json:"keywords"`
	Status         CampaignTopicStatus  `json:"status"`
	AccountScope   CampaignAccountScope `json:"accountScope"`
	Metadata       map[string]any       `json:"metadata"`
}

type CampaignPlanDraftCalendarItem struct {
	ClientID             string                     `json:"clientId"`
	TopicClientID        string                     `json:"topicClientId"`
	Title                string                     `json:"title"`
	Brief                string                     `json:"brief"`
	ContentType          string                     `json:"contentType"`
	Channel              string                     `json:"channel"`
	MediaAccountID       string                     `json:"mediaAccountId"`
	PublishWindowStartAt *time.Time                 `json:"publishWindowStartAt,omitempty"`
	PublishWindowEndAt   *time.Time                 `json:"publishWindowEndAt,omitempty"`
	Status               CampaignCalendarItemStatus `json:"status"`
	ApprovalRequired     bool                       `json:"approvalRequired"`
	ApprovalStatus       string                     `json:"approvalStatus"`
	Metadata             map[string]any             `json:"metadata"`
}

type CampaignPlanDraftProvenance struct {
	Mode            string    `json:"mode"`
	Provider        string    `json:"provider"`
	GeneratedBy     string    `json:"generatedBy"`
	PreviewOnly     bool      `json:"previewOnly"`
	SideEffects     []string  `json:"sideEffects"`
	CreatedAt       time.Time `json:"createdAt"`
	ContractVersion string    `json:"contractVersion"`
}

type CampaignPlanDraftResponse struct {
	WorkspaceID        string                          `json:"workspaceId"`
	CampaignID         string                          `json:"campaignId"`
	Theme              string                          `json:"theme"`
	Constraints        []string                        `json:"constraints"`
	TargetAudiences    []string                        `json:"targetAudiences"`
	Products           []string                        `json:"products"`
	Channels           []string                        `json:"channels"`
	ContentTypes       []string                        `json:"contentTypes"`
	SuccessMetrics     []string                        `json:"successMetrics"`
	AccountScope       CampaignAccountScope            `json:"accountScope"`
	PlanningWindow     CampaignPublishWindowIntent     `json:"planningWindow"`
	DraftTopics        []CampaignPlanDraftTopic        `json:"draftTopics"`
	DraftCalendarItems []CampaignPlanDraftCalendarItem `json:"draftCalendarItems"`
	Warnings           []string                        `json:"warnings"`
	Provenance         CampaignPlanDraftProvenance     `json:"provenance"`
	Attribution        CampaignAttributionMetadata     `json:"attribution"`
	Metadata           map[string]any                  `json:"metadata"`
}

type CampaignPlanConfirmationResponse struct {
	CampaignID               string                      `json:"campaignId"`
	Topics                   []CampaignTopic             `json:"topics"`
	CalendarItems            []CampaignCalendarItem      `json:"calendarItems"`
	TopicIDByClientID        map[string]string           `json:"topicIdByClientId"`
	CalendarItemIDByClientID map[string]string           `json:"calendarItemIdByClientId"`
	CreatedTopicCount        int                         `json:"createdTopicCount"`
	LinkedTopicCount         int                         `json:"linkedTopicCount"`
	CreatedCalendarItemCount int                         `json:"createdCalendarItemCount"`
	Attribution              CampaignAttributionMetadata `json:"attribution"`
	Metadata                 map[string]any              `json:"metadata"`
}

type CampaignCopyResponse struct {
	SourceCampaignID         string                      `json:"sourceCampaignId"`
	Campaign                 Campaign                    `json:"campaign"`
	Topics                   []CampaignTopic             `json:"topics"`
	CalendarItems            []CampaignCalendarItem      `json:"calendarItems"`
	TopicIDBySourceID        map[string]string           `json:"topicIdBySourceId"`
	CalendarItemIDBySourceID map[string]string           `json:"calendarItemIdBySourceId"`
	CopiedTopicCount         int                         `json:"copiedTopicCount"`
	CopiedCalendarItemCount  int                         `json:"copiedCalendarItemCount"`
	SkippedTopicCount        int                         `json:"skippedTopicCount"`
	SkippedCalendarItemCount int                         `json:"skippedCalendarItemCount"`
	Warnings                 []string                    `json:"warnings"`
	Attribution              CampaignAttributionMetadata `json:"attribution"`
	Metadata                 map[string]any              `json:"metadata"`
}

type CampaignOptimizationAction string

const (
	CampaignOptimizationAddTopic       CampaignOptimizationAction = "add_topic"
	CampaignOptimizationPauseTopic     CampaignOptimizationAction = "pause_topic"
	CampaignOptimizationRescheduleItem CampaignOptimizationAction = "reschedule_item"
	CampaignOptimizationReuseTopic     CampaignOptimizationAction = "reuse_topic"
	CampaignOptimizationDiagnostic     CampaignOptimizationAction = "diagnostic"
)

type CampaignOptimizationTarget struct {
	TopicID        string `json:"topicId,omitempty"`
	CalendarItemID string `json:"calendarItemId,omitempty"`
	ContentID      string `json:"contentId,omitempty"`
	PublishJobID   string `json:"publishJobId,omitempty"`
	MediaAccountID string `json:"mediaAccountId,omitempty"`
	PlatformID     string `json:"platformId,omitempty"`
	WindowKey      string `json:"windowKey,omitempty"`
}

type CampaignOptimizationProposedChange struct {
	Title                string     `json:"title,omitempty"`
	Brief                string     `json:"brief,omitempty"`
	ContentType          string     `json:"contentType,omitempty"`
	Channel              string     `json:"channel,omitempty"`
	MediaAccountID       string     `json:"mediaAccountId,omitempty"`
	PublishWindowStartAt *time.Time `json:"publishWindowStartAt,omitempty"`
	PublishWindowEndAt   *time.Time `json:"publishWindowEndAt,omitempty"`
	Status               string     `json:"status,omitempty"`
	SourceTopicID        string     `json:"sourceTopicId,omitempty"`
	SourceCalendarItemID string     `json:"sourceCalendarItemId,omitempty"`
}

type CampaignOptimizationSuggestion struct {
	ID                   string                             `json:"id"`
	RuleID               string                             `json:"ruleId"`
	Action               CampaignOptimizationAction         `json:"action"`
	Severity             string                             `json:"severity"`
	Title                string                             `json:"title"`
	Reason               string                             `json:"reason"`
	Evidence             []string                           `json:"evidence"`
	Confidence           float64                            `json:"confidence"`
	Target               CampaignOptimizationTarget         `json:"target"`
	ProposedChange       CampaignOptimizationProposedChange `json:"proposedChange"`
	PreviewOnly          bool                               `json:"previewOnly"`
	RequiresConfirmation bool                               `json:"requiresConfirmation"`
	Blocked              bool                               `json:"blocked"`
	BlockedReason        string                             `json:"blockedReason"`
	Warnings             []string                           `json:"warnings"`
	Metadata             map[string]any                     `json:"metadata"`
}

type CampaignOptimizationSourceReport struct {
	MetricSource             string     `json:"metricSource"`
	MetricSnapshotCount      int        `json:"metricSnapshotCount"`
	AttributedMetricRowCount int        `json:"attributedMetricRowCount"`
	ReportingWindowFrom      *time.Time `json:"reportingWindowFrom,omitempty"`
	ReportingWindowTo        *time.Time `json:"reportingWindowTo,omitempty"`
	Warnings                 []string   `json:"warnings"`
}

type CampaignOptimizationDataReadiness struct {
	HasAttribution         bool     `json:"hasAttribution"`
	HasMetricBackedContent bool     `json:"hasMetricBackedContent"`
	HasEnoughComparisons   bool     `json:"hasEnoughComparisons"`
	Warnings               []string `json:"warnings"`
}

type CampaignOptimizationSuggestionsResponse struct {
	WorkspaceID   string                            `json:"workspaceId"`
	CampaignID    string                            `json:"campaignId"`
	GeneratedAt   time.Time                         `json:"generatedAt"`
	SourceReport  CampaignOptimizationSourceReport  `json:"sourceReport"`
	DataReadiness CampaignOptimizationDataReadiness `json:"dataReadiness"`
	Suggestions   []CampaignOptimizationSuggestion  `json:"suggestions"`
	Warnings      []string                          `json:"warnings"`
}

type ApplyCampaignOptimizationSuggestionResponse struct {
	WorkspaceID          string                         `json:"workspaceId"`
	CampaignID           string                         `json:"campaignId"`
	Suggestion           CampaignOptimizationSuggestion `json:"suggestion"`
	CreatedTopics        []CampaignTopic                `json:"createdTopics"`
	UpdatedTopics        []CampaignTopic                `json:"updatedTopics"`
	CreatedCalendarItems []CampaignCalendarItem         `json:"createdCalendarItems"`
	UpdatedCalendarItems []CampaignCalendarItem         `json:"updatedCalendarItems"`
	ReportSummary        *CampaignReportSummary         `json:"reportSummary,omitempty"`
	Warnings             []string                       `json:"warnings"`
	Attribution          CampaignAttributionMetadata    `json:"attribution"`
	Metadata             map[string]any                 `json:"metadata"`
}

type CampaignContentEnrollmentResponse struct {
	CalendarItem CampaignCalendarItem        `json:"calendarItem"`
	Attribution  CampaignAttributionMetadata `json:"attribution"`
}

type CampaignCalendarItemStatus string

const (
	CampaignCalendarPlanned   CampaignCalendarItemStatus = "planned"
	CampaignCalendarDrafting  CampaignCalendarItemStatus = "drafting"
	CampaignCalendarReview    CampaignCalendarItemStatus = "review"
	CampaignCalendarScheduled CampaignCalendarItemStatus = "scheduled"
	CampaignCalendarPublished CampaignCalendarItemStatus = "published"
	CampaignCalendarSkipped   CampaignCalendarItemStatus = "skipped"
	CampaignCalendarCanceled  CampaignCalendarItemStatus = "canceled"
)

type CampaignCalendarItem struct {
	ID                   string                     `json:"id"`
	WorkspaceID          string                     `json:"workspaceId"`
	CampaignID           string                     `json:"campaignId"`
	TopicID              string                     `json:"topicId"`
	ContentID            string                     `json:"contentId"`
	PublishScheduleID    string                     `json:"publishScheduleId"`
	PublishJobID         string                     `json:"publishJobId"`
	MediaAccountID       string                     `json:"mediaAccountId"`
	AssignedUserID       string                     `json:"assignedUserId"`
	Title                string                     `json:"title"`
	Brief                string                     `json:"brief"`
	ContentType          string                     `json:"contentType"`
	Channel              string                     `json:"channel"`
	PublishWindowStartAt *time.Time                 `json:"publishWindowStartAt,omitempty"`
	PublishWindowEndAt   *time.Time                 `json:"publishWindowEndAt,omitempty"`
	Status               CampaignCalendarItemStatus `json:"status"`
	DependencyItemIDs    []string                   `json:"dependencyItemIds"`
	ApprovalRequired     bool                       `json:"approvalRequired"`
	ApprovalStatus       string                     `json:"approvalStatus"`
	Metadata             map[string]any             `json:"metadata"`
	CreatedAt            time.Time                  `json:"createdAt"`
	UpdatedAt            time.Time                  `json:"updatedAt"`
}

type CampaignMetric struct {
	ID             string         `json:"id"`
	WorkspaceID    string         `json:"workspaceId"`
	CampaignID     string         `json:"campaignId"`
	CalendarItemID string         `json:"calendarItemId"`
	ContentID      string         `json:"contentId"`
	PublishJobID   string         `json:"publishJobId"`
	MediaAccountID string         `json:"mediaAccountId"`
	MetricName     string         `json:"metricName"`
	MetricValue    float64        `json:"metricValue"`
	MetricUnit     string         `json:"metricUnit"`
	Source         string         `json:"source"`
	CollectedAt    time.Time      `json:"collectedAt"`
	Metadata       map[string]any `json:"metadata"`
	CreatedAt      time.Time      `json:"createdAt"`
}

type CampaignRollup struct {
	ID              string         `json:"id"`
	WorkspaceID     string         `json:"workspaceId"`
	CampaignID      string         `json:"campaignId"`
	PeriodStart     time.Time      `json:"periodStart"`
	PeriodEnd       time.Time      `json:"periodEnd"`
	ContentCount    int            `json:"contentCount"`
	ScheduledCount  int            `json:"scheduledCount"`
	PublishedCount  int            `json:"publishedCount"`
	FailedCount     int            `json:"failedCount"`
	ImpressionCount int64          `json:"impressionCount"`
	EngagementCount int64          `json:"engagementCount"`
	ClickCount      int64          `json:"clickCount"`
	ConversionCount int64          `json:"conversionCount"`
	SpendCents      int            `json:"spendCents"`
	RevenueCents    int            `json:"revenueCents"`
	Metadata        map[string]any `json:"metadata"`
	CreatedAt       time.Time      `json:"createdAt"`
}

type CampaignRecommendation struct {
	Type         string         `json:"type"`
	Title        string         `json:"title"`
	Reason       string         `json:"reason"`
	Metadata     map[string]any `json:"metadata"`
	Severity     string         `json:"severity,omitempty"`
	RuleID       string         `json:"ruleId,omitempty"`
	Evidence     []string       `json:"evidence,omitempty"`
	ActionLabel  string         `json:"actionLabel,omitempty"`
	ActionTarget string         `json:"actionTarget,omitempty"`
}

type CampaignAttributionMetricTotals struct {
	CalendarItemCount  int     `json:"calendarItemCount"`
	ContentCount       int     `json:"contentCount"`
	PublishJobCount    int     `json:"publishJobCount"`
	ScheduledItemCount int     `json:"scheduledItemCount"`
	PublishedItemCount int     `json:"publishedItemCount"`
	FailedItemCount    int     `json:"failedItemCount"`
	ImpressionCount    int64   `json:"impressionCount"`
	ViewCount          int64   `json:"viewCount"`
	EngagementCount    int64   `json:"engagementCount"`
	LikeCount          int64   `json:"likeCount"`
	CommentCount       int64   `json:"commentCount"`
	ShareCount         int64   `json:"shareCount"`
	FavoriteCount      int64   `json:"favoriteCount"`
	ClickCount         int64   `json:"clickCount"`
	EngagementRate     float64 `json:"engagementRate"`
}

type CampaignAttributionTotals struct {
	CampaignAttributionMetricTotals
	MetricSnapshotCount int        `json:"metricSnapshotCount"`
	FirstMetricDate     string     `json:"firstMetricDate"`
	LastMetricDate      string     `json:"lastMetricDate"`
	LatestCapturedAt    *time.Time `json:"latestCapturedAt,omitempty"`
}

type CampaignPlatformAttributionTotal struct {
	PlatformID          string                          `json:"platformId"`
	PlatformName        string                          `json:"platformName"`
	PlatformType        string                          `json:"platformType"`
	AccountCount        int                             `json:"accountCount"`
	MetricSnapshotCount int                             `json:"metricSnapshotCount"`
	LatestCapturedAt    *time.Time                      `json:"latestCapturedAt,omitempty"`
	Totals              CampaignAttributionMetricTotals `json:"totals"`
}

type CampaignAccountAttributionTotal struct {
	MediaAccountID      string                          `json:"mediaAccountId"`
	MediaAccountName    string                          `json:"mediaAccountName"`
	PlatformID          string                          `json:"platformId"`
	PlatformName        string                          `json:"platformName"`
	PlatformType        string                          `json:"platformType"`
	HealthStatus        string                          `json:"healthStatus"`
	SyncStatus          string                          `json:"syncStatus"`
	LastMetricsSyncedAt *time.Time                      `json:"lastMetricsSyncedAt,omitempty"`
	DataFreshness       string                          `json:"dataFreshness"`
	MetricSnapshotCount int                             `json:"metricSnapshotCount"`
	LatestCapturedAt    *time.Time                      `json:"latestCapturedAt,omitempty"`
	Totals              CampaignAttributionMetricTotals `json:"totals"`
}

type CampaignContentAttributionTotal struct {
	CalendarItemID      string                          `json:"calendarItemId"`
	ContentID           string                          `json:"contentId"`
	PublishJobID        string                          `json:"publishJobId"`
	MediaAccountID      string                          `json:"mediaAccountId"`
	PlatformID          string                          `json:"platformId"`
	Title               string                          `json:"title"`
	Status              string                          `json:"status"`
	ExternalURL         string                          `json:"externalUrl"`
	MetricSnapshotCount int                             `json:"metricSnapshotCount"`
	FirstMetricDate     string                          `json:"firstMetricDate"`
	LastMetricDate      string                          `json:"lastMetricDate"`
	LatestCapturedAt    *time.Time                      `json:"latestCapturedAt,omitempty"`
	Totals              CampaignAttributionMetricTotals `json:"totals"`
}

type CampaignTimeWindowAttributionTotal struct {
	WindowKey           string                          `json:"windowKey"`
	WindowLabel         string                          `json:"windowLabel"`
	WindowStart         time.Time                       `json:"windowStart"`
	WindowEnd           time.Time                       `json:"windowEnd"`
	Granularity         string                          `json:"granularity"`
	MetricSnapshotCount int                             `json:"metricSnapshotCount"`
	Totals              CampaignAttributionMetricTotals `json:"totals"`
}

type CampaignAttributionCoverage struct {
	AttributedCalendarItemCount  int      `json:"attributedCalendarItemCount"`
	ContentBackedItemCount       int      `json:"contentBackedItemCount"`
	PublishedOrSucceededJobCount int      `json:"publishedOrSucceededJobCount"`
	MetricBackedContentCount     int      `json:"metricBackedContentCount"`
	MetricBackedAccountCount     int      `json:"metricBackedAccountCount"`
	MetricMissingContentCount    int      `json:"metricMissingContentCount"`
	MetricMissingPublishJobCount int      `json:"metricMissingPublishJobCount"`
	StaleMetricAccountCount      int      `json:"staleMetricAccountCount"`
	AmbiguousMetricMatchCount    int      `json:"ambiguousMetricMatchCount"`
	UnattributedMetricRowCount   int      `json:"unattributedMetricRowCount"`
	Warnings                     []string `json:"warnings"`
}

type CampaignAttributionReportMeta struct {
	MetricSource               string     `json:"metricSource"`
	MetricSnapshotCount        int        `json:"metricSnapshotCount"`
	AttributedMetricRowCount   int        `json:"attributedMetricRowCount"`
	UnattributedMetricRowCount int        `json:"unattributedMetricRowCount"`
	ReportingWindowFrom        *time.Time `json:"reportingWindowFrom,omitempty"`
	ReportingWindowTo          *time.Time `json:"reportingWindowTo,omitempty"`
	GeneratedAt                time.Time  `json:"generatedAt"`
	Warnings                   []string   `json:"warnings"`
}

type CampaignReportSummary struct {
	WorkspaceID         string                               `json:"workspaceId"`
	CampaignID          string                               `json:"campaignId"`
	Status              CampaignStatus                       `json:"status"`
	CalendarItemCount   int                                  `json:"calendarItemCount"`
	ContentCount        int                                  `json:"contentCount"`
	PublishJobCount     int                                  `json:"publishJobCount"`
	PlannedItemCount    int                                  `json:"plannedItemCount"`
	ScheduledItemCount  int                                  `json:"scheduledItemCount"`
	PublishedItemCount  int                                  `json:"publishedItemCount"`
	FailedItemCount     int                                  `json:"failedItemCount"`
	StatusCounts        map[string]int                       `json:"statusCounts"`
	MetricTotals        map[string]float64                   `json:"metricTotals"`
	Metrics             []CampaignMetric                     `json:"metrics"`
	Rollups             []CampaignRollup                     `json:"rollups"`
	Recommendations     []CampaignRecommendation             `json:"recommendations"`
	ReportingWindowFrom *time.Time                           `json:"reportingWindowFrom,omitempty"`
	ReportingWindowTo   *time.Time                           `json:"reportingWindowTo,omitempty"`
	UpdatedAt           time.Time                            `json:"updatedAt"`
	Totals              CampaignAttributionTotals            `json:"totals"`
	PlatformTotals      []CampaignPlatformAttributionTotal   `json:"platformTotals"`
	AccountTotals       []CampaignAccountAttributionTotal    `json:"accountTotals"`
	ContentTotals       []CampaignContentAttributionTotal    `json:"contentTotals"`
	TimeWindowTotals    []CampaignTimeWindowAttributionTotal `json:"timeWindowTotals"`
	AttributionCoverage CampaignAttributionCoverage          `json:"attributionCoverage"`
	AttributionReport   CampaignAttributionReportMeta        `json:"attributionReport"`
}

type SkillPackageStatus string

const (
	SkillPackageStatusDraft      SkillPackageStatus = "draft"
	SkillPackageStatusInReview   SkillPackageStatus = "in_review"
	SkillPackageStatusApproved   SkillPackageStatus = "approved"
	SkillPackageStatusPublished  SkillPackageStatus = "published"
	SkillPackageStatusRejected   SkillPackageStatus = "rejected"
	SkillPackageStatusDeprecated SkillPackageStatus = "deprecated"
)

type SkillPackageVersionStatus string

const (
	SkillPackageVersionDraft      SkillPackageVersionStatus = "draft"
	SkillPackageVersionSubmitted  SkillPackageVersionStatus = "submitted"
	SkillPackageVersionApproved   SkillPackageVersionStatus = "approved"
	SkillPackageVersionRejected   SkillPackageVersionStatus = "rejected"
	SkillPackageVersionPublished  SkillPackageVersionStatus = "published"
	SkillPackageVersionDeprecated SkillPackageVersionStatus = "deprecated"
)

type SkillPackageAssetType string

const (
	SkillPackageAssetPrompt  SkillPackageAssetType = "prompt"
	SkillPackageAssetSchema  SkillPackageAssetType = "schema"
	SkillPackageAssetRule    SkillPackageAssetType = "rule"
	SkillPackageAssetExample SkillPackageAssetType = "example"
	SkillPackageAssetQA      SkillPackageAssetType = "qa"
	SkillPackageAssetPublish SkillPackageAssetType = "publish"
)

type SkillPackageReviewDecision string

const (
	SkillPackageReviewSubmitted SkillPackageReviewDecision = "submitted"
	SkillPackageReviewApproved  SkillPackageReviewDecision = "approved"
	SkillPackageReviewRejected  SkillPackageReviewDecision = "rejected"
)

type WorkspaceSkillEntitlementStatus string

const (
	WorkspaceSkillEntitlementActive      WorkspaceSkillEntitlementStatus = "active"
	WorkspaceSkillEntitlementExpired     WorkspaceSkillEntitlementStatus = "expired"
	WorkspaceSkillEntitlementCanceled    WorkspaceSkillEntitlementStatus = "canceled"
	WorkspaceSkillEntitlementUninstalled WorkspaceSkillEntitlementStatus = "uninstalled"
)

type WorkspaceSkillEntitlementSource string

const (
	WorkspaceSkillEntitlementTrial        WorkspaceSkillEntitlementSource = "trial"
	WorkspaceSkillEntitlementPurchase     WorkspaceSkillEntitlementSource = "purchase"
	WorkspaceSkillEntitlementSubscription WorkspaceSkillEntitlementSource = "subscription"
	WorkspaceSkillEntitlementAdminGrant   WorkspaceSkillEntitlementSource = "admin_grant"
)

type SkillPackageUsageMetricType string

const (
	SkillPackageUsageGeneration  SkillPackageUsageMetricType = "generation"
	SkillPackageUsageFormatting  SkillPackageUsageMetricType = "formatting"
	SkillPackageUsageQA          SkillPackageUsageMetricType = "qa"
	SkillPackageUsagePublishPrep SkillPackageUsageMetricType = "publish_prep"
)

type SkillPackageRevenueMetricType string

const (
	SkillPackageRevenuePurchase     SkillPackageRevenueMetricType = "purchase"
	SkillPackageRevenueSubscription SkillPackageRevenueMetricType = "subscription"
	SkillPackageRevenueRefund       SkillPackageRevenueMetricType = "refund"
	SkillPackageRevenuePayout       SkillPackageRevenueMetricType = "payout"
)

type SkillPackage struct {
	ID                      string             `json:"id"`
	Name                    string             `json:"name"`
	Slug                    string             `json:"slug"`
	Description             string             `json:"description"`
	Category                string             `json:"category"`
	TargetPlatform          string             `json:"targetPlatform"`
	TargetIndustry          string             `json:"targetIndustry"`
	SupportedContentFormats []string           `json:"supportedContentFormats"`
	AuthorID                string             `json:"authorId"`
	AuthorName              string             `json:"authorName"`
	ListingStatus           SkillPackageStatus `json:"listingStatus"`
	PriceCents              int                `json:"priceCents"`
	Currency                string             `json:"currency"`
	RevenueShareBps         int                `json:"revenueShareBps"`
	LatestVersionID         string             `json:"latestVersionId"`
	PublishedVersionID      string             `json:"publishedVersionId"`
	CreatedAt               time.Time          `json:"createdAt"`
	UpdatedAt               time.Time          `json:"updatedAt"`
}

type SkillPackageVersion struct {
	ID               string                    `json:"id"`
	PackageID        string                    `json:"packageId"`
	Version          string                    `json:"version"`
	Status           SkillPackageVersionStatus `json:"status"`
	PromptContract   string                    `json:"promptContract"`
	OutputSchema     string                    `json:"outputSchema"`
	QualityRules     string                    `json:"qualityRules"`
	QARules          string                    `json:"qaRules"`
	PublishPrepRules string                    `json:"publishPrepRules"`
	ChangeNote       string                    `json:"changeNote"`
	SubmittedAt      *time.Time                `json:"submittedAt,omitempty"`
	ReviewedAt       *time.Time                `json:"reviewedAt,omitempty"`
	PublishedAt      *time.Time                `json:"publishedAt,omitempty"`
	CreatedAt        time.Time                 `json:"createdAt"`
	UpdatedAt        time.Time                 `json:"updatedAt"`
}

type SkillPackageAsset struct {
	ID        string                `json:"id"`
	PackageID string                `json:"packageId"`
	VersionID string                `json:"versionId"`
	Type      SkillPackageAssetType `json:"type"`
	Title     string                `json:"title"`
	Content   string                `json:"content"`
	Metadata  map[string]string     `json:"metadata"`
	CreatedAt time.Time             `json:"createdAt"`
}

type SkillPackageExample struct {
	ID             string            `json:"id"`
	PackageID      string            `json:"packageId"`
	VersionID      string            `json:"versionId"`
	Title          string            `json:"title"`
	Input          string            `json:"input"`
	ExpectedOutput string            `json:"expectedOutput"`
	Notes          string            `json:"notes"`
	Metadata       map[string]string `json:"metadata"`
	CreatedAt      time.Time         `json:"createdAt"`
}

type SkillPackageReview struct {
	ID         string                     `json:"id"`
	PackageID  string                     `json:"packageId"`
	VersionID  string                     `json:"versionId"`
	ReviewerID string                     `json:"reviewerId"`
	Decision   SkillPackageReviewDecision `json:"decision"`
	Comment    string                     `json:"comment"`
	CreatedAt  time.Time                  `json:"createdAt"`
}

type WorkspaceSkillEntitlement struct {
	ID                     string                          `json:"id"`
	WorkspaceID            string                          `json:"workspaceId"`
	PackageID              string                          `json:"packageId"`
	VersionID              string                          `json:"versionId"`
	Status                 WorkspaceSkillEntitlementStatus `json:"status"`
	Source                 WorkspaceSkillEntitlementSource `json:"source"`
	Seats                  int                             `json:"seats"`
	PriceCents             int                             `json:"priceCents"`
	Currency               string                          `json:"currency"`
	CurrentPeriod          string                          `json:"currentPeriod"`
	CurrentPeriodStartedAt *time.Time                      `json:"currentPeriodStartedAt,omitempty"`
	CurrentPeriodEndsAt    *time.Time                      `json:"currentPeriodEndsAt,omitempty"`
	InstalledAt            time.Time                       `json:"installedAt"`
	ExpiresAt              *time.Time                      `json:"expiresAt,omitempty"`
	CreatedAt              time.Time                       `json:"createdAt"`
	UpdatedAt              time.Time                       `json:"updatedAt"`
}

type SkillPackageUsageMetric struct {
	ID                  string                      `json:"id"`
	WorkspaceID         string                      `json:"workspaceId"`
	PackageID           string                      `json:"packageId"`
	VersionID           string                      `json:"versionId"`
	GenerationRequestID string                      `json:"generationRequestId"`
	ContentID           string                      `json:"contentId"`
	MetricType          SkillPackageUsageMetricType `json:"metricType"`
	Count               int                         `json:"count"`
	Status              string                      `json:"status"`
	CreatedAt           time.Time                   `json:"createdAt"`
}

type SkillPackageRevenueMetric struct {
	ID                 string                        `json:"id"`
	PackageID          string                        `json:"packageId"`
	VersionID          string                        `json:"versionId"`
	WorkspaceID        string                        `json:"workspaceId"`
	EntitlementID      string                        `json:"entitlementId"`
	MetricType         SkillPackageRevenueMetricType `json:"metricType"`
	AmountCents        int                           `json:"amountCents"`
	Currency           string                        `json:"currency"`
	AuthorRevenueCents int                           `json:"authorRevenueCents"`
	PlatformFeeCents   int                           `json:"platformFeeCents"`
	BillingPeriod      string                        `json:"billingPeriod"`
	CreatedAt          time.Time                     `json:"createdAt"`
}

type PublishScheduleFrequency string

const (
	PublishScheduleOnce    PublishScheduleFrequency = "once"
	PublishScheduleDaily   PublishScheduleFrequency = "daily"
	PublishScheduleWeekly  PublishScheduleFrequency = "weekly"
	PublishScheduleMonthly PublishScheduleFrequency = "monthly"
)

type PublishSchedule struct {
	ID                    string                   `json:"id"`
	WorkspaceID           string                   `json:"workspaceId"`
	Name                  string                   `json:"name"`
	ContentID             string                   `json:"contentId"`
	ContentVariantID      string                   `json:"contentVariantId"`
	VariantPublishBatchID string                   `json:"variantPublishBatchId"`
	MediaAccountID        string                   `json:"mediaAccountId"`
	Frequency             PublishScheduleFrequency `json:"frequency"`
	NextRunAt             time.Time                `json:"nextRunAt"`
	Enabled               bool                     `json:"enabled"`
	CreatedAt             time.Time                `json:"createdAt"`
}

type PublishJobStatus string

const (
	PublishJobQueued    PublishJobStatus = "queued"
	PublishJobRunning   PublishJobStatus = "running"
	PublishJobManual    PublishJobStatus = "manual_pending"
	PublishJobSucceeded PublishJobStatus = "succeeded"
	PublishJobFailed    PublishJobStatus = "failed"
	PublishJobRetrying  PublishJobStatus = "retrying"
)

const PublishPackageVersionCurrent = 1

type PublishJob struct {
	ID                    string           `json:"id"`
	WorkspaceID           string           `json:"workspaceId"`
	ScheduleID            string           `json:"scheduleId"`
	ContentID             string           `json:"contentId"`
	ContentVariantID      string           `json:"contentVariantId"`
	VariantPublishBatchID string           `json:"variantPublishBatchId"`
	MediaAccountID        string           `json:"mediaAccountId"`
	Status                PublishJobStatus `json:"status"`
	ScheduledAt           time.Time        `json:"scheduledAt"`
	ExternalURL           string           `json:"externalUrl"`
	LastMessage           string           `json:"lastMessage"`
	AttributionMetadata   map[string]any   `json:"attributionMetadata"`
	PackageSnapshot       map[string]any   `json:"packageSnapshot"`
	PackageVersion        int              `json:"packageVersion"`
	PackageDigest         string           `json:"packageDigest"`
}

type VariantPublishBatchOutcomeStatus string

const (
	VariantPublishBatchQueued        VariantPublishBatchOutcomeStatus = "queued"
	VariantPublishBatchManualPending VariantPublishBatchOutcomeStatus = "manual_pending"
	VariantPublishBatchFailed        VariantPublishBatchOutcomeStatus = "failed"
)

type VariantPublishBatchTarget struct {
	VariantID      string                   `json:"variantId"`
	MediaAccountID string                   `json:"mediaAccountId"`
	Name           string                   `json:"name"`
	Frequency      PublishScheduleFrequency `json:"frequency"`
	NextRunAt      time.Time                `json:"nextRunAt"`
}

type VariantPublishBatchOutcome struct {
	Target   VariantPublishBatchTarget        `json:"target"`
	Status   VariantPublishBatchOutcomeStatus `json:"status"`
	Schedule *PublishSchedule                 `json:"schedule,omitempty"`
	Job      *PublishJob                      `json:"job,omitempty"`
	Code     string                           `json:"code,omitempty"`
	Error    string                           `json:"error,omitempty"`
}

// VariantPublishBatch is the durable idempotency boundary for one reviewed queueing command.
type VariantPublishBatch struct {
	ID              string                       `json:"id"`
	WorkspaceID     string                       `json:"workspaceId"`
	UserID          string                       `json:"userId"`
	IdempotencyKey  string                       `json:"idempotencyKey"`
	RequestHash     string                       `json:"requestHash"`
	RequestSnapshot json.RawMessage              `json:"requestSnapshot"`
	Outcomes        []VariantPublishBatchOutcome `json:"outcomes"`
	CreatedAt       time.Time                    `json:"createdAt"`
	UpdatedAt       time.Time                    `json:"updatedAt"`
}

type PublishJobRunStatus string

const (
	PublishJobRunQueued         PublishJobRunStatus = "queued"
	PublishJobRunRunning        PublishJobRunStatus = "running"
	PublishJobRunSucceeded      PublishJobRunStatus = "succeeded"
	PublishJobRunManualRequired PublishJobRunStatus = "manual_required"
	PublishJobRunFailed         PublishJobRunStatus = "failed"
	PublishJobRunTimeout        PublishJobRunStatus = "timeout"
	PublishJobRunCanceled       PublishJobRunStatus = "canceled"
)

type PublishJobRunEventStatus string

const (
	PublishJobRunEventPending        PublishJobRunEventStatus = "pending"
	PublishJobRunEventRunning        PublishJobRunEventStatus = "running"
	PublishJobRunEventSucceeded      PublishJobRunEventStatus = "succeeded"
	PublishJobRunEventFailed         PublishJobRunEventStatus = "failed"
	PublishJobRunEventSkipped        PublishJobRunEventStatus = "skipped"
	PublishJobRunEventManualRequired PublishJobRunEventStatus = "manual_required"
	PublishJobRunEventTimeout        PublishJobRunEventStatus = "timeout"
	PublishJobRunEventCanceled       PublishJobRunEventStatus = "canceled"
)

type PublishJobRun struct {
	ID            string              `json:"id"`
	WorkspaceID   string              `json:"workspaceId"`
	JobID         string              `json:"jobId"`
	Attempt       int                 `json:"attempt"`
	Status        PublishJobRunStatus `json:"status"`
	PreparedPost  map[string]any      `json:"preparedPost"`
	PublishResult map[string]any      `json:"publishResult"`
	ErrorMessage  string              `json:"errorMessage"`
	CreatedBy     string              `json:"createdBy"`
	StartedAt     *time.Time          `json:"startedAt,omitempty"`
	FinishedAt    *time.Time          `json:"finishedAt,omitempty"`
	CreatedAt     time.Time           `json:"createdAt"`
	UpdatedAt     time.Time           `json:"updatedAt"`
}

type PublishJobRunEvent struct {
	ID           string                   `json:"id"`
	WorkspaceID  string                   `json:"workspaceId"`
	JobID        string                   `json:"jobId"`
	RunID        string                   `json:"runId"`
	Stage        string                   `json:"stage"`
	NodeID       string                   `json:"nodeId"`
	Status       PublishJobRunEventStatus `json:"status"`
	Title        string                   `json:"title"`
	Message      string                   `json:"message"`
	Details      map[string]any           `json:"details"`
	Evidence     map[string]any           `json:"evidence"`
	ErrorCode    string                   `json:"errorCode"`
	ErrorMessage string                   `json:"errorMessage"`
	Sequence     int                      `json:"sequence"`
	StartedAt    *time.Time               `json:"startedAt,omitempty"`
	FinishedAt   *time.Time               `json:"finishedAt,omitempty"`
	CreatedAt    time.Time                `json:"createdAt"`
}

type ContentGenerationRunStatus string

const (
	ContentGenerationRunQueued    ContentGenerationRunStatus = "queued"
	ContentGenerationRunRunning   ContentGenerationRunStatus = "running"
	ContentGenerationRunSucceeded ContentGenerationRunStatus = "succeeded"
	ContentGenerationRunFailed    ContentGenerationRunStatus = "failed"
	ContentGenerationRunCanceled  ContentGenerationRunStatus = "canceled"
)

// ContentGenerationRun 将接收时的不可变快照与可变生命周期状态分开保存。
type ContentGenerationRun struct {
	ID                    string                     `json:"id"`
	WorkspaceID           string                     `json:"workspaceId"`
	UserID                string                     `json:"userId"`
	IdempotencyKey        string                     `json:"idempotencyKey"`
	RequestHash           string                     `json:"requestHash"`
	Status                ContentGenerationRunStatus `json:"status"`
	RequestSnapshot       json.RawMessage            `json:"requestSnapshot"`
	ExecutionPlanSnapshot json.RawMessage            `json:"executionPlanSnapshot"`
	TraceSnapshot         json.RawMessage            `json:"traceSnapshot"`
	ContentID             string                     `json:"contentId"`
	ErrorMessage          string                     `json:"errorMessage"`
	LastEventSequence     int                        `json:"lastEventSequence"`
	StartedAt             *time.Time                 `json:"startedAt,omitempty"`
	FinishedAt            *time.Time                 `json:"finishedAt,omitempty"`
	CreatedAt             time.Time                  `json:"createdAt"`
	UpdatedAt             time.Time                  `json:"updatedAt"`
}

type ContentGenerationRunEvent struct {
	ID          string          `json:"id"`
	WorkspaceID string          `json:"workspaceId"`
	RunID       string          `json:"runId"`
	Type        string          `json:"type"`
	Payload     json.RawMessage `json:"payload"`
	Sequence    int             `json:"sequence"`
	CreatedAt   time.Time       `json:"createdAt"`
}

type BrandAssetStatus string

const (
	BrandAssetActive   BrandAssetStatus = "active"
	BrandAssetArchived BrandAssetStatus = "archived"
)

type BrandAsset struct {
	ID          string            `json:"id"`
	WorkspaceID string            `json:"workspaceId"`
	Type        string            `json:"type"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Content     string            `json:"content"`
	Channels    []string          `json:"channels"`
	Tags        []string          `json:"tags"`
	Source      string            `json:"source"`
	Status      BrandAssetStatus  `json:"status"`
	Metadata    map[string]string `json:"metadata"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
}

type BrandGuardrail struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	AssetID     string    `json:"assetId"`
	Name        string    `json:"name"`
	Category    string    `json:"category"`
	Channel     string    `json:"channel"`
	SourceType  string    `json:"sourceType"`
	SourceID    string    `json:"sourceId"`
	Severity    string    `json:"severity"`
	Rules       []string  `json:"rules"`
	Action      string    `json:"action"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type ApprovalWorkflowStatus string

const (
	ApprovalWorkflowDraft     ApprovalWorkflowStatus = "draft"
	ApprovalWorkflowActive    ApprovalWorkflowStatus = "active"
	ApprovalWorkflowCompleted ApprovalWorkflowStatus = "completed"
	ApprovalWorkflowCanceled  ApprovalWorkflowStatus = "canceled"
)

type ApprovalStage struct {
	Name              string `json:"name"`
	ApproverRole      string `json:"approverRole"`
	RequiredApprovals int    `json:"requiredApprovals"`
}

type ApprovalWorkflow struct {
	ID              string                 `json:"id"`
	WorkspaceID     string                 `json:"workspaceId"`
	ResourceType    string                 `json:"resourceType"`
	ResourceID      string                 `json:"resourceId"`
	Name            string                 `json:"name"`
	Status          ApprovalWorkflowStatus `json:"status"`
	Stages          []ApprovalStage        `json:"stages"`
	CreatedByUserID string                 `json:"createdByUserId"`
	CreatedAt       time.Time              `json:"createdAt"`
	UpdatedAt       time.Time              `json:"updatedAt"`
}

type ApprovalTaskStatus string

const (
	ApprovalTaskPending  ApprovalTaskStatus = "pending"
	ApprovalTaskApproved ApprovalTaskStatus = "approved"
	ApprovalTaskRejected ApprovalTaskStatus = "rejected"
	ApprovalTaskSkipped  ApprovalTaskStatus = "skipped"
	ApprovalTaskCanceled ApprovalTaskStatus = "canceled"
)

type ApprovalTask struct {
	ID                string             `json:"id"`
	WorkspaceID       string             `json:"workspaceId"`
	WorkflowID        string             `json:"workflowId"`
	ResourceType      string             `json:"resourceType"`
	ResourceID        string             `json:"resourceId"`
	StageName         string             `json:"stageName"`
	AssigneeUserID    string             `json:"assigneeUserId"`
	AssigneeRole      string             `json:"assigneeRole"`
	Status            ApprovalTaskStatus `json:"status"`
	Decision          string             `json:"decision"`
	Comment           string             `json:"comment"`
	ProcessedByUserID string             `json:"processedByUserId"`
	DueAt             *time.Time         `json:"dueAt,omitempty"`
	ProcessedAt       *time.Time         `json:"processedAt,omitempty"`
	CreatedAt         time.Time          `json:"createdAt"`
	UpdatedAt         time.Time          `json:"updatedAt"`
}

type ComplianceCheckStatus string

const (
	ComplianceCheckQueued    ComplianceCheckStatus = "queued"
	ComplianceCheckRunning   ComplianceCheckStatus = "running"
	ComplianceCheckCompleted ComplianceCheckStatus = "completed"
	ComplianceCheckFailed    ComplianceCheckStatus = "failed"
)

type ComplianceFinding struct {
	ID          string    `json:"id"`
	CheckID     string    `json:"checkId"`
	WorkspaceID string    `json:"workspaceId"`
	Severity    string    `json:"severity"`
	Category    string    `json:"category"`
	Evidence    string    `json:"evidence"`
	Finding     string    `json:"finding"`
	Action      string    `json:"action"`
	SourceType  string    `json:"sourceType"`
	SourceID    string    `json:"sourceId"`
	CreatedAt   time.Time `json:"createdAt"`
}

type ComplianceCheck struct {
	ID              string                `json:"id"`
	WorkspaceID     string                `json:"workspaceId"`
	ResourceType    string                `json:"resourceType"`
	ResourceID      string                `json:"resourceId"`
	Channel         string                `json:"channel"`
	Status          ComplianceCheckStatus `json:"status"`
	RiskLevel       string                `json:"riskLevel"`
	Summary         string                `json:"summary"`
	Findings        []ComplianceFinding   `json:"findings"`
	CreatedByUserID string                `json:"createdByUserId"`
	CreatedAt       time.Time             `json:"createdAt"`
	UpdatedAt       time.Time             `json:"updatedAt"`
}

type AgencyClientRelation struct {
	ID                string    `json:"id"`
	AgencyWorkspaceID string    `json:"agencyWorkspaceId"`
	ClientWorkspaceID string    `json:"clientWorkspaceId"`
	ClientName        string    `json:"clientName"`
	Status            string    `json:"status"`
	Scopes            []string  `json:"scopes"`
	Notes             string    `json:"notes"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type ReportPackage struct {
	ID                string         `json:"id"`
	WorkspaceID       string         `json:"workspaceId"`
	Name              string         `json:"name"`
	ReportType        string         `json:"reportType"`
	Audience          string         `json:"audience"`
	PeriodStart       time.Time      `json:"periodStart"`
	PeriodEnd         time.Time      `json:"periodEnd"`
	Status            string         `json:"status"`
	Sections          []string       `json:"sections"`
	Metrics           map[string]any `json:"metrics"`
	Summary           string         `json:"summary"`
	GeneratedByUserID string         `json:"generatedByUserId"`
	CreatedAt         time.Time      `json:"createdAt"`
	UpdatedAt         time.Time      `json:"updatedAt"`
}

type StrategyRecommendation struct {
	ID                 string    `json:"id"`
	WorkspaceID        string    `json:"workspaceId"`
	SourceType         string    `json:"sourceType"`
	RecommendationType string    `json:"recommendationType"`
	Title              string    `json:"title"`
	Rationale          string    `json:"rationale"`
	Evidence           []string  `json:"evidence"`
	Action             string    `json:"action"`
	Confidence         float64   `json:"confidence"`
	Status             string    `json:"status"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
}
