package model

import "time"

const (
	CreationPerformanceDefaultWindowDays   = 90
	CreationPerformanceMaximumWindowDays   = 365
	CreationPerformanceFreshnessDays       = 7
	CreationPerformanceMinimumFreshSamples = 3
)

type CreationPerformanceQuery struct {
	VariantID string
	From      time.Time
	To        time.Time
}

type CreationPerformanceWindow struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

type CreationPerformanceMetrics struct {
	FreshSampleCount       int     `json:"freshSampleCount"`
	AverageViewCount       float64 `json:"averageViewCount"`
	AverageImpressionCount float64 `json:"averageImpressionCount"`
	AverageEngagementCount float64 `json:"averageEngagementCount"`
	EngagementPerView      float64 `json:"engagementPerView"`
	AverageEngagementRate  float64 `json:"averageEngagementRate"`
}

type CreationPerformanceLineageIDs struct {
	PublishJobIDs                 []string `json:"publishJobIds"`
	PublishResultIDs              []string `json:"publishResultIds"`
	ContentIDs                    []string `json:"contentIds"`
	ContentVariantIDs             []string `json:"contentVariantIds"`
	SourceGenerationRequestIDs    []string `json:"sourceGenerationRequestIds"`
	VariantGenerationRequestIDs   []string `json:"variantGenerationRequestIds"`
	GenerationRunIDs              []string `json:"generationRunIds"`
	SkillPackageVersionIDs        []string `json:"skillPackageVersionIds"`
	RetrievedKnowledgeEvidenceIDs []string `json:"retrievedKnowledgeEvidenceIds"`
	MediaAccountIDs               []string `json:"mediaAccountIds"`
	PlatformIDs                   []string `json:"platformIds"`
	PublishFormatIDs              []string `json:"publishFormatIds"`
	MetricIDs                     []string `json:"metricIds"`
}

type CreationPerformanceAggregate struct {
	Dimension          string                        `json:"dimension"`
	Key                string                        `json:"key"`
	Label              string                        `json:"label"`
	SampleCount        int                           `json:"sampleCount"`
	MeasuredCount      int                           `json:"measuredCount"`
	MissingCount       int                           `json:"missingCount"`
	StaleCount         int                           `json:"staleCount"`
	FreshMeasuredCount int                           `json:"freshMeasuredCount"`
	LatestCapturedAt   *time.Time                    `json:"latestCapturedAt,omitempty"`
	FreshnessStatus    string                        `json:"freshnessStatus"`
	Confidence         string                        `json:"confidence"`
	ComparisonEligible bool                          `json:"comparisonEligible"`
	EligibilityReason  string                        `json:"eligibilityReason"`
	Metrics            CreationPerformanceMetrics    `json:"metrics"`
	Diagnostics        []string                      `json:"diagnostics"`
	LineageIDs         CreationPerformanceLineageIDs `json:"lineageIds"`
}

type CreationPerformanceLineage struct {
	PublishJobID               string                             `json:"publishJobId"`
	PublishResultID            string                             `json:"publishResultId"`
	PublishedAt                time.Time                          `json:"publishedAt"`
	ContentID                  string                             `json:"contentId"`
	ContentVariantID           string                             `json:"contentVariantId"`
	VariantGenerationRequestID string                             `json:"variantGenerationRequestId"`
	SourceGenerationRequestID  string                             `json:"sourceGenerationRequestId"`
	GenerationRunID            string                             `json:"generationRunId"`
	SkillPackageVersionID      string                             `json:"skillPackageVersionId"`
	SkillID                    string                             `json:"skillId"`
	SkillVersion               string                             `json:"skillVersion"`
	PromptVersion              string                             `json:"promptVersion"`
	RetrievedKnowledgeIDs      []string                           `json:"retrievedKnowledgeIds"`
	MediaAccountID             string                             `json:"mediaAccountId"`
	MediaAccountLabel          string                             `json:"mediaAccountLabel"`
	PlatformID                 string                             `json:"platformId"`
	PlatformLabel              string                             `json:"platformLabel"`
	PublishFormatID            string                             `json:"publishFormatId"`
	MetricID                   string                             `json:"metricId"`
	MetricCapturedAt           *time.Time                         `json:"metricCapturedAt,omitempty"`
	MetricFreshness            string                             `json:"metricFreshness"`
	MetricSnapshot             *CreationPerformanceMetricSnapshot `json:"metricSnapshot,omitempty"`
}

type CreationPerformanceMetricSnapshot struct {
	ImpressionCount int     `json:"impressionCount"`
	ViewCount       int     `json:"viewCount"`
	LikeCount       int     `json:"likeCount"`
	CommentCount    int     `json:"commentCount"`
	ShareCount      int     `json:"shareCount"`
	FavoriteCount   int     `json:"favoriteCount"`
	ClickCount      int     `json:"clickCount"`
	EngagementRate  float64 `json:"engagementRate"`
}

type CreationPerformanceResponse struct {
	GeneratedAt             time.Time                      `json:"generatedAt"`
	Window                  CreationPerformanceWindow      `json:"window"`
	MinimumFreshSampleCount int                            `json:"minimumFreshSampleCount"`
	FreshnessThresholdDays  int                            `json:"freshnessThresholdDays"`
	Summary                 CreationPerformanceAggregate   `json:"summary"`
	ByVariant               []CreationPerformanceAggregate `json:"byVariant"`
	ByAccount               []CreationPerformanceAggregate `json:"byAccount"`
	ByPlatform              []CreationPerformanceAggregate `json:"byPlatform"`
	ByPublishFormat         []CreationPerformanceAggregate `json:"byPublishFormat"`
	BySkillPackage          []CreationPerformanceAggregate `json:"bySkillPackage"`
	ByKnowledgeEvidence     []CreationPerformanceAggregate `json:"byKnowledgeEvidence"`
	Lineage                 []CreationPerformanceLineage   `json:"lineage"`
}

// CreationPerformanceEvidence is one succeeded publication with its latest metric snapshot.
type CreationPerformanceEvidence struct {
	WorkspaceID  string
	Lineage      CreationPerformanceLineage
	Metric       *ContentMetric
	VariantLabel string
}

type PublishResultRecord struct {
	ID             string         `json:"id"`
	WorkspaceID    string         `json:"workspaceId"`
	JobID          string         `json:"jobId"`
	MediaAccountID string         `json:"mediaAccountId"`
	Status         string         `json:"status"`
	ExternalURL    string         `json:"externalUrl"`
	ExternalID     string         `json:"externalId"`
	Response       map[string]any `json:"response"`
	ErrorMessage   string         `json:"errorMessage"`
	CreatedAt      time.Time      `json:"createdAt"`
}
