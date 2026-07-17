package matrixintelligence

import (
	"context"
	"errors"
	"time"
)

const (
	DefaultLimit = 50
	MaxLimit     = 200
)

var (
	ErrInvalidInput        = errors.New("matrix intelligence input is invalid")
	ErrNotFound            = errors.New("matrix intelligence resource was not found")
	ErrIdempotencyConflict = errors.New("matrix intelligence idempotency key conflicts with request")
)

type WatchType string

const (
	WatchHotspot           WatchType = "hotspot"
	WatchCompetitorAccount WatchType = "competitor_account"
	WatchCompetitorContent WatchType = "competitor_content"
	WatchIndustryBenchmark WatchType = "industry_benchmark"
)

type Watchlist struct {
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"workspaceId"`
	Name            string    `json:"name"`
	WatchType       WatchType `json:"watchType"`
	Status          string    `json:"status"`
	CreatedByUserID string    `json:"createdByUserId,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type Target struct {
	ID                    string    `json:"id"`
	WorkspaceID           string    `json:"workspaceId"`
	WatchlistID           string    `json:"watchlistId"`
	TargetType            WatchType `json:"targetType"`
	PlatformID            string    `json:"platformId,omitempty"`
	Label                 string    `json:"label"`
	ExternalReference     string    `json:"externalReference"`
	ExternalReferenceHash string    `json:"-"`
	Status                string    `json:"status"`
	CreatedAt             time.Time `json:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt"`
}

type CollectionRun struct {
	ID                string         `json:"id"`
	WorkspaceID       string         `json:"workspaceId"`
	WatchlistID       string         `json:"watchlistId"`
	Source            string         `json:"source"`
	CaptureMethod     string         `json:"captureMethod"`
	Status            string         `json:"status"`
	IdempotencyKey    string         `json:"idempotencyKey"`
	RequestHash       string         `json:"-"`
	ObservationCount  int            `json:"observationCount"`
	ResultSummary     map[string]any `json:"resultSummary"`
	RequestedByUserID string         `json:"requestedByUserId,omitempty"`
	StartedAt         time.Time      `json:"startedAt"`
	FinishedAt        time.Time      `json:"finishedAt"`
	CreatedAt         time.Time      `json:"createdAt"`
}

type Observation struct {
	ID                   string         `json:"id"`
	WorkspaceID          string         `json:"workspaceId"`
	WatchlistID          string         `json:"watchlistId"`
	TargetID             string         `json:"targetId"`
	CollectionRunID      string         `json:"collectionRunId"`
	Source               string         `json:"source"`
	CaptureMethod        string         `json:"captureMethod"`
	PlatformID           string         `json:"platformId,omitempty"`
	MetricKey            string         `json:"metricKey"`
	MetricUnit           string         `json:"metricUnit"`
	MetricValue          float64        `json:"metricValue"`
	AggregationSemantics string         `json:"aggregationSemantics"`
	EngagementRateBasis  string         `json:"engagementRateBasis,omitempty"`
	WindowFrom           time.Time      `json:"windowFrom"`
	WindowTo             time.Time      `json:"windowTo"`
	ObservedAt           time.Time      `json:"observedAt"`
	CapturedAt           time.Time      `json:"capturedAt"`
	Freshness            string         `json:"freshness"`
	FreshnessEvaluatedAt time.Time      `json:"freshnessEvaluatedAt"`
	Confidence           string         `json:"confidence"`
	Evidence             map[string]any `json:"evidence"`
	DedupeKey            string         `json:"dedupeKey"`
	CreatedAt            time.Time      `json:"createdAt"`
}

type Insight struct {
	ID                    string           `json:"id"`
	WorkspaceID           string           `json:"workspaceId"`
	InsightType           WatchType        `json:"insightType"`
	LeftObservationID     string           `json:"leftObservationId"`
	RightObservationID    string           `json:"rightObservationId"`
	ComparisonEligible    bool             `json:"comparisonEligible"`
	ComparisonScore       *float64         `json:"comparisonScore,omitempty"`
	ComparisonFingerprint string           `json:"-"`
	ComparisonReasons     []string         `json:"comparisonReasons"`
	Title                 string           `json:"title"`
	Summary               string           `json:"summary"`
	EvidenceIDs           []string         `json:"evidenceIds"`
	EvaluatedAt           time.Time        `json:"evaluatedAt"`
	CreatedByUserID       string           `json:"createdByUserId,omitempty"`
	CreatedAt             time.Time        `json:"createdAt"`
	HandoffReference      InsightReference `json:"handoffReference"`
}

// InsightReference is the only intelligence contract consumed by Create or Campaign.
// External facts remain owned by this package and are resolved by the insight ID.
type InsightReference struct {
	InsightID string `json:"insightId"`
}

type WatchlistFilter struct {
	WatchType WatchType
	Status    string
	Limit     int
}

type TargetFilter struct {
	WatchlistID string
	PlatformID  string
	Status      string
	Limit       int
}

type RunFilter struct {
	WatchlistID string
	Source      string
	Status      string
	Limit       int
}

type ObservationFilter struct {
	WatchlistID string
	TargetID    string
	PlatformID  string
	MetricKey   string
	From        *time.Time
	To          *time.Time
	Limit       int
}

type InsightFilter struct {
	InsightType WatchType
	Eligible    *bool
	Limit       int
}

type ObservationInput struct {
	TargetID             string         `json:"targetId"`
	PlatformID           string         `json:"platformId,omitempty"`
	MetricKey            string         `json:"metricKey"`
	MetricUnit           string         `json:"metricUnit"`
	MetricValue          float64        `json:"metricValue"`
	AggregationSemantics string         `json:"aggregationSemantics"`
	EngagementRateBasis  string         `json:"engagementRateBasis,omitempty"`
	WindowFrom           time.Time      `json:"windowFrom"`
	WindowTo             time.Time      `json:"windowTo"`
	ObservedAt           time.Time      `json:"observedAt"`
	DedupeKey            string         `json:"dedupeKey"`
	Confidence           string         `json:"confidence"`
	Evidence             map[string]any `json:"evidence"`
}

type ImportCommand struct {
	WorkspaceID       string             `json:"-"`
	WatchlistID       string             `json:"watchlistId"`
	Source            string             `json:"source"`
	CaptureMethod     string             `json:"captureMethod"`
	IdempotencyKey    string             `json:"-"`
	RequestedByUserID string             `json:"-"`
	Observations      []ObservationInput `json:"observations"`
}

type ImportResult struct {
	Run          CollectionRun `json:"run"`
	Observations []Observation `json:"observations"`
	Replayed     bool          `json:"replayed"`
}

type Store interface {
	ListWatchlists(context.Context, string, WatchlistFilter) ([]Watchlist, error)
	CreateWatchlist(context.Context, Watchlist) (Watchlist, error)
	GetWatchlist(context.Context, string, string) (Watchlist, error)
	CreateTarget(context.Context, Target) (Target, error)
	GetTarget(context.Context, string, string) (Target, error)
	ListTargets(context.Context, string, TargetFilter) ([]Target, error)
	Import(context.Context, CollectionRun, []Observation) (ImportResult, error)
	ListRuns(context.Context, string, RunFilter) ([]CollectionRun, error)
	ListObservations(context.Context, string, ObservationFilter) ([]Observation, error)
	GetObservation(context.Context, string, string) (Observation, error)
	CreateInsight(context.Context, Insight) (Insight, error)
	ListInsights(context.Context, string, InsightFilter) ([]Insight, error)
}
