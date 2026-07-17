package matrixanalysis

import (
	"context"
	"errors"
	"time"

	"geopress/backend/internal/model"
)

const SchemaVersion = 1

var (
	ErrInvalidWindow       = errors.New("matrix analysis window is invalid")
	ErrDefinitionNotFound  = errors.New("matrix report definition not found")
	ErrFilterNotFound      = errors.New("matrix analysis filter was not found in workspace")
	ErrVersionConflict     = errors.New("matrix report definition version is stale")
	ErrIdempotencyConflict = errors.New("matrix report snapshot idempotency key conflicts with request")
)

type Query struct {
	WorkspaceID    string
	From           time.Time
	To             time.Time
	EvaluatedAt    time.Time
	PlatformID     string
	MediaAccountID string
	Group          string
	Role           string
	Region         string
	OwnerID        string
}

type Account struct {
	ID           string
	WorkspaceID  string
	PlatformID   string
	Name         string
	PlatformName string
}

type Input struct {
	Accounts    []Account
	Assignments []model.MediaAccountAssignment
	Snapshots   []model.MediaAccountMetricSnapshot
	Content     []model.ContentMetric
}

type Coverage struct {
	SampleCount int `json:"sampleCount"`
	Fresh       int `json:"fresh"`
	Stale       int `json:"stale"`
	Expired     int `json:"expired"`
	Missing     int `json:"missing"`
}

type RateAggregate struct {
	Basis       string   `json:"basis"`
	Value       *float64 `json:"value,omitempty"`
	SampleCount int      `json:"sampleCount"`
}

type Aggregate struct {
	Key                   string          `json:"key"`
	Label                 string          `json:"label"`
	Rank                  int             `json:"rank,omitempty"`
	AccountCount          int             `json:"accountCount"`
	PublicationCount      int             `json:"publicationCount"`
	FollowerStart         *float64        `json:"followerStart,omitempty"`
	FollowerEnd           *float64        `json:"followerEnd,omitempty"`
	FollowerDelta         *float64        `json:"followerDelta,omitempty"`
	FollowerSampleCount   int             `json:"followerSampleCount"`
	FollowerAggregation   string          `json:"followerAggregation"`
	ImpressionCount       *float64        `json:"impressionCount,omitempty"`
	ViewCount             *float64        `json:"viewCount,omitempty"`
	LikeCount             *float64        `json:"likeCount,omitempty"`
	CommentCount          *float64        `json:"commentCount,omitempty"`
	ShareCount            *float64        `json:"shareCount,omitempty"`
	FavoriteCount         *float64        `json:"favoriteCount,omitempty"`
	ClickCount            *float64        `json:"clickCount,omitempty"`
	EngagementRates       []RateAggregate `json:"engagementRates"`
	UnifiedEngagementRate *float64        `json:"unifiedEngagementRate,omitempty"`
	Coverage              Coverage        `json:"coverage"`
	Confidence            string          `json:"confidence"`
	ComparisonEligible    bool            `json:"comparisonEligible"`
	ComparisonReasons     []string        `json:"comparisonReasons"`
	RankingEligible       bool            `json:"rankingEligible"`
	RankingReasons        []string        `json:"rankingReasons"`
}

// ExcludedEvidence is a bounded audit record for an excluded scalar. Full
// platform responses, headers, URLs, and credentials are never retained here.
type ExcludedEvidence struct {
	EvidenceID      string   `json:"evidenceId"`
	PlatformID      string   `json:"platformId"`
	MediaAccountID  string   `json:"mediaAccountId"`
	Metric          string   `json:"metric"`
	ObservedValue   *float64 `json:"observedValue,omitempty"`
	SourceKey       string   `json:"sourceKey,omitempty"`
	AggregationMode string   `json:"aggregationMode,omitempty"`
	Basis           string   `json:"basis,omitempty"`
	Reason          string   `json:"reason"`
}

type Result struct {
	WorkspaceID      string             `json:"workspaceId"`
	From             time.Time          `json:"from"`
	To               time.Time          `json:"to"`
	EvaluatedAt      time.Time          `json:"evaluatedAt"`
	SchemaVersion    int                `json:"schemaVersion"`
	DimensionBasis   string             `json:"dimensionBasis"`
	Summary          Aggregate          `json:"summary"`
	ByPlatform       []Aggregate        `json:"byPlatform"`
	ByAccount        []Aggregate        `json:"byAccount"`
	ByGroup          []Aggregate        `json:"byGroup"`
	ByRole           []Aggregate        `json:"byRole"`
	ByRegion         []Aggregate        `json:"byRegion"`
	ByOwner          []Aggregate        `json:"byOwner"`
	EvidenceIDs      []string           `json:"evidenceIds"`
	ExcludedEvidence []ExcludedEvidence `json:"excludedEvidence"`
}

type ReportDefinition struct {
	ID              string         `json:"id"`
	WorkspaceID     string         `json:"workspaceId"`
	Name            string         `json:"name"`
	Cadence         string         `json:"cadence"`
	Status          string         `json:"status"`
	Filters         map[string]any `json:"filters"`
	Version         int64          `json:"version"`
	CreatedByUserID string         `json:"createdByUserId"`
	CreatedAt       time.Time      `json:"createdAt"`
	UpdatedAt       time.Time      `json:"updatedAt"`
}

type ReportSnapshot struct {
	ID                 string           `json:"id"`
	WorkspaceID        string           `json:"workspaceId"`
	DefinitionID       string           `json:"definitionId"`
	DefinitionVersion  int64            `json:"definitionVersion"`
	IdempotencyKey     string           `json:"idempotencyKey"`
	RequestHash        string           `json:"requestHash"`
	From               time.Time        `json:"from"`
	To                 time.Time        `json:"to"`
	EvaluatedAt        time.Time        `json:"evaluatedAt"`
	SchemaVersion      int              `json:"schemaVersion"`
	DefinitionSnapshot ReportDefinition `json:"definitionSnapshot"`
	AnalysisSnapshot   Result           `json:"analysisSnapshot"`
	EvidenceIDs        []string         `json:"evidenceIds"`
	CreatedByUserID    string           `json:"createdByUserId"`
	CreatedAt          time.Time        `json:"createdAt"`
}

type SnapshotCommand struct {
	WorkspaceID    string
	DefinitionID   string
	UserID         string
	IdempotencyKey string
	From           time.Time
	To             time.Time
	EvaluatedAt    time.Time
}

type Store interface {
	Analyze(context.Context, Query) (Result, error)
	ListDefinitions(context.Context, string) ([]ReportDefinition, error)
	CreateDefinition(context.Context, ReportDefinition) (ReportDefinition, error)
	ArchiveDefinition(context.Context, string, string, int64, time.Time) (ReportDefinition, error)
	ListSnapshots(context.Context, string, string) ([]ReportSnapshot, error)
	GenerateSnapshot(context.Context, SnapshotCommand) (ReportSnapshot, bool, error)
}
