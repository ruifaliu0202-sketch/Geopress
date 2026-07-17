package matrixcommercial

import (
	"context"
	"errors"
	"time"
)

const SchemaVersion = 1

var (
	ErrInvalidCommand      = errors.New("commercial command is invalid")
	ErrIdempotencyConflict = errors.New("commercial command idempotency key conflicts with request")
	ErrEventNotFound       = errors.New("commercial event was not found")
	ErrReferenceNotFound   = errors.New("commercial evidence target was not found in workspace")
	ErrCorrectionExceeded  = errors.New("commercial correction exceeds the remaining event amount")
)

type EventKind string
type Recognition string
type Effect string

const (
	EventRevenue EventKind = "revenue"
	EventCost    EventKind = "cost"
	EventProxy   EventKind = "proxy"

	RecognitionPlanned  Recognition = "planned"
	RecognitionAccrued  Recognition = "accrued"
	RecognitionRealized Recognition = "realized"
	RecognitionProxy    Recognition = "proxy"

	EffectIncrease Effect = "increase"
	EffectDecrease Effect = "decrease"
)

type Event struct {
	ID               string         `json:"id"`
	WorkspaceID      string         `json:"workspaceId"`
	CommandID        string         `json:"commandId"`
	Kind             EventKind      `json:"kind"`
	Category         string         `json:"category"`
	AmountMinor      int64          `json:"amountMinor"`
	Effect           Effect         `json:"effect"`
	Currency         string         `json:"currency"`
	Recognition      Recognition    `json:"recognition"`
	OccurredAt       time.Time      `json:"occurredAt"`
	SourceType       string         `json:"sourceType"`
	SourceExternalID string         `json:"sourceExternalId,omitempty"`
	FactStatus       string         `json:"factStatus"`
	FactConfidence   float64        `json:"factConfidence"`
	Evidence         map[string]any `json:"evidence"`
	ReversesEventID  string         `json:"reversesEventId,omitempty"`
	CreatedByUserID  string         `json:"createdByUserId"`
	CreatedAt        time.Time      `json:"createdAt"`
	Links            []EvidenceLink `json:"links"`
}

type EvidenceLink struct {
	ID                    string         `json:"id"`
	WorkspaceID           string         `json:"workspaceId"`
	EventID               string         `json:"eventId"`
	LinkRole              string         `json:"linkRole"`
	Relationship          string         `json:"relationship"`
	AllocationBPS         int            `json:"allocationBps"`
	AttributionConfidence float64        `json:"attributionConfidence"`
	TargetType            string         `json:"targetType"`
	TargetID              string         `json:"targetId"`
	Evidence              map[string]any `json:"evidence"`
	CreatedAt             time.Time      `json:"createdAt"`
}

type EventInput struct {
	Kind             EventKind      `json:"kind"`
	Category         string         `json:"category"`
	AmountMinor      int64          `json:"amountMinor"`
	Effect           Effect         `json:"effect"`
	Currency         string         `json:"currency"`
	Recognition      Recognition    `json:"recognition"`
	OccurredAt       time.Time      `json:"occurredAt"`
	SourceExternalID string         `json:"sourceExternalId,omitempty"`
	FactStatus       string         `json:"factStatus"`
	FactConfidence   float64        `json:"factConfidence"`
	Evidence         map[string]any `json:"evidence"`
	Links            []LinkInput    `json:"links"`
}

type LinkInput struct {
	LinkRole              string         `json:"linkRole"`
	Relationship          string         `json:"relationship"`
	AllocationBPS         int            `json:"allocationBps"`
	AttributionConfidence float64        `json:"attributionConfidence"`
	TargetType            string         `json:"targetType"`
	TargetID              string         `json:"targetId"`
	Evidence              map[string]any `json:"evidence"`
}

type CreateCommand struct {
	WorkspaceID    string
	UserID         string
	IdempotencyKey string
	CommandType    string
	SourceType     string
	Events         []EventInput
}

type ReverseCommand struct {
	WorkspaceID    string
	UserID         string
	IdempotencyKey string
	EventID        string
	AmountMinor    int64
	Reason         string
	FactConfidence float64
}

type PersistCommand struct {
	ID             string
	WorkspaceID    string
	UserID         string
	CommandType    string
	IdempotencyKey string
	RequestHash    string
	Events         []Event
	CreatedAt      time.Time
}

type Query struct {
	WorkspaceID    string
	From           time.Time
	To             time.Time
	Currency       string
	Category       string
	Recognition    Recognition
	CampaignID     string
	MediaAccountID string
	ContentID      string
	CreatorOrderID string
	Limit          int
}

type Store interface {
	CommandResult(context.Context, string, string, string, string) ([]Event, bool, bool, error)
	Create(context.Context, PersistCommand) ([]Event, bool, error)
	Get(context.Context, string, string) (Event, bool, error)
	CorrectionTotal(context.Context, string, string) (int64, error)
	List(context.Context, Query) ([]Event, error)
	CreatorEvidence(context.Context, string, string) ([]CreatorEvidence, error)
}

type MoneyTotals struct {
	RevenueMinor int64 `json:"revenueMinor"`
	CostMinor    int64 `json:"costMinor"`
	ProxyMinor   int64 `json:"proxyMinor"`
	NetMinor     int64 `json:"netMinor"`
}

type ROIResult struct {
	Status      string   `json:"status"`
	ROI         *float64 `json:"roi,omitempty"`
	ROAS        *float64 `json:"roas,omitempty"`
	Reasons     []string `json:"reasons"`
	EvidenceIDs []string `json:"evidenceIds"`
}

type CurrencySummary struct {
	Currency string              `json:"currency"`
	Planned  MoneyTotals         `json:"planned"`
	Accrued  MoneyTotals         `json:"accrued"`
	Realized MoneyTotals         `json:"realized"`
	Proxy    MoneyTotals         `json:"proxy"`
	ROI      ROIResult           `json:"roi"`
	Coverage AttributionCoverage `json:"attributionCoverage"`
}

type AttributionCoverage struct {
	EventCount                int `json:"eventCount"`
	ExplicitlyAttributedCount int `json:"explicitlyAttributedCount"`
	ObservedFactCount         int `json:"observedFactCount"`
	EstimatedFactCount        int `json:"estimatedFactCount"`
	ExcludedFromROICount      int `json:"excludedFromRoiCount"`
}

type Summary struct {
	WorkspaceID   string            `json:"workspaceId"`
	From          time.Time         `json:"from"`
	To            time.Time         `json:"to"`
	EvaluatedAt   time.Time         `json:"evaluatedAt"`
	SchemaVersion int               `json:"schemaVersion"`
	Currencies    []CurrencySummary `json:"currencies"`
	OverallROI    ROIResult         `json:"overallRoi"`
	EventCount    int               `json:"eventCount"`
}

type CreatorEvidence struct {
	OrderID               string      `json:"orderId"`
	CreatorID             string      `json:"creatorId"`
	OrderStatus           string      `json:"orderStatus"`
	SettlementID          string      `json:"settlementId,omitempty"`
	SettlementStatus      string      `json:"settlementStatus,omitempty"`
	Recognition           Recognition `json:"recognition"`
	AmountMinor           int64       `json:"amountMinor"`
	Currency              string      `json:"currency"`
	DeliverableCount      int         `json:"deliverableCount"`
	PublicationProofCount int         `json:"publicationProofCount"`
	LatestPublishedAt     *time.Time  `json:"latestPublishedAt,omitempty"`
	PaymentConfirmed      bool        `json:"paymentConfirmed"`
	EvidenceStatus        string      `json:"evidenceStatus"`
}
