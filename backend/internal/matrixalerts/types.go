package matrixalerts

import (
	"context"
	"errors"
	"time"

	"geopress/backend/internal/model"
)

type Status string
type Severity string
type RuleType string
type DecisionState string

const (
	StatusOpen         Status = "open"
	StatusAcknowledged Status = "acknowledged"
	StatusResolved     Status = "resolved"

	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityCritical Severity = "critical"

	RuleAuthorizationExpired RuleType = "authorization_expired"
	RuleHealthChanged        RuleType = "health_changed"
	RuleMetricsStale         RuleType = "metrics_stale"
	RuleSyncExhausted        RuleType = "sync_exhausted"
	RuleFollowerAnomaly      RuleType = "follower_anomaly"
	RulePublishFailed        RuleType = "publish_failed"

	DecisionActive        DecisionState = "active"
	DecisionInactive      DecisionState = "inactive"
	DecisionIndeterminate DecisionState = "indeterminate"
)

var (
	ErrAlertNotFound     = errors.New("matrix alert not found")
	ErrVersionConflict   = errors.New("matrix alert version is stale")
	ErrInvalidTransition = errors.New("matrix alert transition is invalid")
	ErrAssigneeNotFound  = errors.New("matrix alert assignee is not a workspace member")
	ErrInvalidCursor     = errors.New("matrix alert cursor is invalid or does not match filters")
)

type Alert struct {
	ID                    string         `json:"id"`
	WorkspaceID           string         `json:"workspaceId"`
	MediaAccountID        string         `json:"mediaAccountId"`
	RuleType              RuleType       `json:"ruleType"`
	ResourceType          string         `json:"resourceType"`
	ResourceID            string         `json:"resourceId"`
	Status                Status         `json:"status"`
	Severity              Severity       `json:"severity"`
	Title                 string         `json:"title"`
	Message               string         `json:"message"`
	DedupeKey             string         `json:"dedupeKey"`
	Fingerprint           string         `json:"fingerprint"`
	Evidence              map[string]any `json:"evidence"`
	FirstObservedAt       time.Time      `json:"firstObservedAt"`
	LastObservedAt        time.Time      `json:"lastObservedAt"`
	CurrentCycleStartedAt time.Time      `json:"currentCycleStartedAt"`
	EvaluatedAt           time.Time      `json:"evaluatedAt"`
	OccurrenceCount       int            `json:"occurrenceCount"`
	RecurrenceCount       int            `json:"recurrenceCount"`
	AssigneeUserID        string         `json:"assigneeUserId"`
	AcknowledgedByUserID  string         `json:"acknowledgedByUserId"`
	AcknowledgedAt        *time.Time     `json:"acknowledgedAt,omitempty"`
	ResolvedByUserID      string         `json:"resolvedByUserId"`
	ResolvedAt            *time.Time     `json:"resolvedAt,omitempty"`
	Version               int64          `json:"version"`
	CreatedAt             time.Time      `json:"createdAt"`
	UpdatedAt             time.Time      `json:"updatedAt"`
}

type Event struct {
	ID          string         `json:"id"`
	WorkspaceID string         `json:"workspaceId"`
	AlertID     string         `json:"alertId"`
	EventType   string         `json:"eventType"`
	FromStatus  Status         `json:"fromStatus,omitempty"`
	ToStatus    Status         `json:"toStatus,omitempty"`
	ActorUserID string         `json:"actorUserId"`
	Evidence    map[string]any `json:"evidence"`
	CreatedAt   time.Time      `json:"createdAt"`
}

type RuleState struct {
	WorkspaceID         string         `json:"workspaceId"`
	RuleType            RuleType       `json:"ruleType"`
	ResourceType        string         `json:"resourceType"`
	ResourceID          string         `json:"resourceId"`
	BaselineFingerprint string         `json:"baselineFingerprint"`
	LastFingerprint     string         `json:"lastFingerprint"`
	LastDecision        DecisionState  `json:"lastDecision"`
	StateData           map[string]any `json:"stateData"`
	EvaluatedAt         time.Time      `json:"evaluatedAt"`
	Version             int64          `json:"version"`
}

type Decision struct {
	WorkspaceID    string
	MediaAccountID string
	RuleType       RuleType
	ResourceType   string
	ResourceID     string
	State          DecisionState
	Severity       Severity
	Title          string
	Message        string
	DedupeKey      string
	Fingerprint    string
	Evidence       map[string]any
	RuleState      RuleState
}

type PlatformEvidence struct {
	ID                     string
	MetricIngestionEnabled bool
}

type EvaluationInput struct {
	Accounts    []model.MediaAccount
	Platforms   map[string]PlatformEvidence
	Snapshots   map[string][]model.MediaAccountMetricSnapshot
	SyncJobs    map[string][]model.MediaAccountSyncJob
	PublishJobs []model.PublishJob
	PublishRuns map[string][]model.PublishJobRun
	RuleStates  map[string]RuleState
}

type Filter struct {
	Status         Status
	Severity       Severity
	RuleType       RuleType
	MediaAccountID string
	AssigneeUserID string
	Limit          int
	Cursor         string
}

type Summary struct {
	Total        int `json:"total"`
	Open         int `json:"open"`
	Acknowledged int `json:"acknowledged"`
	Resolved     int `json:"resolved"`
	Critical     int `json:"critical"`
}

type Page struct {
	Items      []Alert `json:"items"`
	Summary    Summary `json:"summary"`
	HasMore    bool    `json:"hasMore"`
	NextCursor string  `json:"nextCursor,omitempty"`
}

type Mutation struct {
	Action          string
	WorkspaceID     string
	AlertID         string
	ActorUserID     string
	AssigneeUserID  string
	ExpectedVersion int64
	Note            string
}

type OperatorStore interface {
	List(context.Context, string, Filter) (Page, error)
	Get(context.Context, string, string) (Alert, error)
	Events(context.Context, string, string) ([]Event, error)
	Mutate(context.Context, Mutation, time.Time) (Alert, error)
}

type EvaluationStore interface {
	LoadEvaluationInput(context.Context) (EvaluationInput, error)
	ApplyDecisions(context.Context, []Decision, time.Time) error
}

type Store interface {
	OperatorStore
	EvaluationStore
}

func RuleStateKey(workspaceID string, ruleType RuleType, resourceType, resourceID string) string {
	return workspaceID + ":" + string(ruleType) + ":" + resourceType + ":" + resourceID
}
