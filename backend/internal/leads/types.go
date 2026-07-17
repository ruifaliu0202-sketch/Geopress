package leads

import (
	"context"
	"time"
)

type Stage string

const (
	StageNew          Stage = "new"
	StageQualified    Stage = "qualified"
	StageContacted    Stage = "contacted"
	StageOpportunity  Stage = "opportunity"
	StageConverted    Stage = "converted"
	StageClosedLost   Stage = "closed_lost"
	StageDisqualified Stage = "disqualified"
)

type Lead struct {
	ID                  string     `json:"id"`
	WorkspaceID         string     `json:"workspaceId"`
	Title               string     `json:"title"`
	DisplayName         string     `json:"displayName"`
	Company             string     `json:"company"`
	Stage               Stage      `json:"stage"`
	OwnerUserID         string     `json:"ownerUserId"`
	EstimatedValueCents int64      `json:"estimatedValueCents"`
	Currency            string     `json:"currency"`
	Contactability      string     `json:"contactability"`
	NextFollowUpAt      *time.Time `json:"nextFollowUpAt,omitempty"`
	ConvertedAt         *time.Time `json:"convertedAt,omitempty"`
	ClosedAt            *time.Time `json:"closedAt,omitempty"`
	Version             int64      `json:"version"`
	CreatedByUserID     string     `json:"createdByUserId"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
}
type Source struct {
	ID                       string         `json:"id"`
	SourceType               string         `json:"sourceType"`
	SourceKey                string         `json:"sourceKey"`
	PlatformID               string         `json:"platformId"`
	MediaAccountID           string         `json:"mediaAccountId"`
	EngagementConversationID string         `json:"engagementConversationId"`
	EngagementMessageID      string         `json:"engagementMessageId"`
	SourceEventID            string         `json:"sourceEventId"`
	ContentID                string         `json:"contentId"`
	PublishJobID             string         `json:"publishJobId"`
	CampaignID               string         `json:"campaignId"`
	OccurredAt               time.Time      `json:"occurredAt"`
	Evidence                 map[string]any `json:"evidence"`
}
type SourceEvent struct {
	ID             string         `json:"id"`
	WorkspaceID    string         `json:"workspaceId"`
	EventType      string         `json:"eventType"`
	SourceKey      string         `json:"sourceKey"`
	PlatformID     string         `json:"platformId"`
	MediaAccountID string         `json:"mediaAccountId"`
	ContentID      string         `json:"contentId"`
	PublishJobID   string         `json:"publishJobId"`
	CampaignID     string         `json:"campaignId"`
	OccurredAt     time.Time      `json:"occurredAt"`
	ConsentStatus  string         `json:"consentStatus"`
	Payload        map[string]any `json:"payload"`
	RequestHash    string         `json:"-"`
	Replayed       bool           `json:"replayed,omitempty"`
}
type SourceEventInput struct {
	EventType      string         `json:"eventType"`
	SourceKey      string         `json:"sourceKey"`
	PlatformID     string         `json:"platformId"`
	MediaAccountID string         `json:"mediaAccountId"`
	ContentID      string         `json:"contentId"`
	PublishJobID   string         `json:"publishJobId"`
	CampaignID     string         `json:"campaignId"`
	OccurredAt     time.Time      `json:"occurredAt"`
	ConsentStatus  string         `json:"consentStatus"`
	Payload        map[string]any `json:"payload"`
}
type ContactPoint struct {
	ID                string     `json:"id"`
	Kind              string     `json:"kind"`
	MaskedValue       string     `json:"maskedValue"`
	ConsentStatus     string     `json:"consentStatus"`
	ContactStatus     string     `json:"contactStatus"`
	PermittedChannels []string   `json:"permittedChannels"`
	PermittedPurposes []string   `json:"permittedPurposes"`
	ConsentEvidence   string     `json:"consentEvidence"`
	ConsentExpiresAt  *time.Time `json:"consentExpiresAt,omitempty"`
	Version           int64      `json:"version"`
}
type FollowUp struct {
	ID           string     `json:"id"`
	LeadID       string     `json:"leadId"`
	OwnerUserID  string     `json:"ownerUserId"`
	FollowUpType string     `json:"followUpType"`
	Status       string     `json:"status"`
	DueAt        time.Time  `json:"dueAt"`
	CompletedAt  *time.Time `json:"completedAt,omitempty"`
	Note         string     `json:"note"`
	Outcome      string     `json:"outcome"`
	Version      int64      `json:"version"`
	CreatedAt    time.Time  `json:"createdAt"`
}
type Event struct {
	ID          string         `json:"id"`
	LeadID      string         `json:"leadId"`
	ActorUserID string         `json:"actorUserId"`
	EventType   string         `json:"eventType"`
	BeforeState map[string]any `json:"beforeState"`
	AfterState  map[string]any `json:"afterState"`
	OccurredAt  time.Time      `json:"occurredAt"`
}
type Detail struct {
	Lead      Lead           `json:"lead"`
	Sources   []Source       `json:"sources"`
	Contacts  []ContactPoint `json:"contacts"`
	FollowUps []FollowUp     `json:"followUps"`
	Events    []Event        `json:"events"`
}
type Page struct {
	Items      []Lead `json:"items"`
	NextCursor string `json:"nextCursor"`
	HasMore    bool   `json:"hasMore"`
}
type Query struct {
	WorkspaceID string
	OwnerUserID string
	Stage       Stage
	Cursor      string
	Limit       int
}
type DeriveRequest struct {
	WorkspaceID              string
	UserID                   string
	IdempotencyKey           string
	SourceType               string
	SourceKey                string
	PlatformID               string
	MediaAccountID           string
	EngagementConversationID string
	EngagementMessageID      string
	SourceEventID            string
	ContentID                string
	PublishJobID             string
	CampaignID               string
	OccurredAt               time.Time
	Evidence                 map[string]any
	Title                    string
	DisplayName              string
	Company                  string
}
type LeadPatch struct {
	Title               *string `json:"title"`
	DisplayName         *string `json:"displayName"`
	Company             *string `json:"company"`
	OwnerUserID         *string `json:"ownerUserId"`
	EstimatedValueCents *int64  `json:"estimatedValueCents"`
	Currency            *string `json:"currency"`
	Contactability      *string `json:"contactability"`
	ExpectedVersion     int64   `json:"expectedVersion"`
}
type TransitionRequest struct {
	Stage              Stage          `json:"stage"`
	ExpectedVersion    int64          `json:"expectedVersion"`
	ConversionEvidence map[string]any `json:"conversionEvidence"`
}
type ContactInput struct {
	Kind              string     `json:"kind"`
	Value             string     `json:"value"`
	MaskedValue       string     `json:"maskedValue"`
	ConsentStatus     string     `json:"consentStatus"`
	ContactStatus     string     `json:"contactStatus"`
	PermittedChannels []string   `json:"permittedChannels"`
	PermittedPurposes []string   `json:"permittedPurposes"`
	ConsentEvidence   string     `json:"consentEvidence"`
	ConsentExpiresAt  *time.Time `json:"consentExpiresAt"`
}
type FollowUpInput struct {
	OwnerUserID    string    `json:"ownerUserId"`
	FollowUpType   string    `json:"followUpType"`
	DueAt          time.Time `json:"dueAt"`
	Note           string    `json:"note"`
	IdempotencyKey string    `json:"-"`
}
type Store interface {
	List(context.Context, Query) (Page, error)
	Get(context.Context, string, string) (Detail, error)
	Derive(context.Context, DeriveRequest, time.Time) (Lead, error)
	Patch(context.Context, string, string, string, LeadPatch, time.Time) (Lead, error)
	Transition(context.Context, string, string, string, TransitionRequest, time.Time) (Lead, error)
	AddContact(context.Context, string, string, string, ContactInput, []byte, string, time.Time) (ContactPoint, error)
	AddFollowUp(context.Context, string, string, string, FollowUpInput, time.Time) (FollowUp, error)
	CompleteFollowUp(context.Context, string, string, string, int64, string, time.Time) (FollowUp, error)
	CreateSourceEvent(context.Context, string, string, SourceEventInput, time.Time) (SourceEvent, error)
	GetSourceEvent(context.Context, string, string) (SourceEvent, error)
}
