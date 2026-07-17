package engagement

import (
	"context"
	"time"
)

type Channel string

const (
	ChannelCommentThread Channel = "comment_thread"
	ChannelDirectMessage Channel = "direct_message"
)

type ConversationStatus string

const (
	ConversationOpen     ConversationStatus = "open"
	ConversationPending  ConversationStatus = "pending"
	ConversationResolved ConversationStatus = "resolved"
	ConversationArchived ConversationStatus = "archived"
)

type Conversation struct {
	ID                     string             `json:"id"`
	WorkspaceID            string             `json:"workspaceId"`
	MediaAccountID         string             `json:"mediaAccountId"`
	PlatformID             string             `json:"platformId"`
	PlatformType           string             `json:"platformType"`
	Channel                Channel            `json:"channel"`
	SourceKey              string             `json:"sourceKey"`
	ExternalConversationID string             `json:"externalConversationId"`
	ContentID              string             `json:"contentId"`
	PublishJobID           string             `json:"publishJobId"`
	CampaignID             string             `json:"campaignId"`
	ExternalContentID      string             `json:"externalContentId"`
	Status                 ConversationStatus `json:"status"`
	Priority               string             `json:"priority"`
	AssignedUserID         string             `json:"assignedUserId"`
	Tags                   []string           `json:"tags"`
	LastSequence           int64              `json:"lastSequence"`
	LastReadSequence       int64              `json:"lastReadSequence"`
	UnreadCount            int64              `json:"unreadCount"`
	LastMessageAt          time.Time          `json:"lastMessageAt"`
	LastInboundAt          *time.Time         `json:"lastInboundAt,omitempty"`
	LastOutboundAt         *time.Time         `json:"lastOutboundAt,omitempty"`
	Version                int64              `json:"version"`
	Metadata               map[string]any     `json:"metadata"`
	CreatedAt              time.Time          `json:"createdAt"`
	UpdatedAt              time.Time          `json:"updatedAt"`
}

type Participant struct {
	ID                    string         `json:"id"`
	WorkspaceID           string         `json:"workspaceId"`
	ConversationID        string         `json:"conversationId"`
	Role                  string         `json:"role"`
	SourceKey             string         `json:"sourceKey"`
	ExternalParticipantID string         `json:"externalParticipantId"`
	DisplayName           string         `json:"displayName"`
	AvatarURL             string         `json:"avatarUrl"`
	ProfileURL            string         `json:"profileUrl"`
	Metadata              map[string]any `json:"metadata"`
	CreatedAt             time.Time      `json:"createdAt"`
	UpdatedAt             time.Time      `json:"updatedAt"`
}

type Message struct {
	ID                string           `json:"id"`
	WorkspaceID       string           `json:"workspaceId"`
	ConversationID    string           `json:"conversationId"`
	ParticipantID     string           `json:"participantId"`
	ParentMessageID   string           `json:"parentMessageId"`
	Sequence          int64            `json:"sequence"`
	Kind              string           `json:"kind"`
	Direction         string           `json:"direction"`
	Source            string           `json:"source"`
	SourceKey         string           `json:"sourceKey"`
	ExternalMessageID string           `json:"externalMessageId"`
	Body              string           `json:"body"`
	Attachments       []map[string]any `json:"attachments"`
	Evidence          map[string]any   `json:"evidence"`
	DeliveryStatus    string           `json:"deliveryStatus"`
	OccurredAt        time.Time        `json:"occurredAt"`
	ObservedAt        time.Time        `json:"observedAt"`
	SentAt            *time.Time       `json:"sentAt,omitempty"`
	CreatedAt         time.Time        `json:"createdAt"`
	UpdatedAt         time.Time        `json:"updatedAt"`
}

type Event struct {
	ID             string         `json:"id"`
	WorkspaceID    string         `json:"workspaceId"`
	ConversationID string         `json:"conversationId"`
	ActorUserID    string         `json:"actorUserId"`
	EventType      string         `json:"eventType"`
	BeforeState    map[string]any `json:"beforeState"`
	AfterState     map[string]any `json:"afterState"`
	OccurredAt     time.Time      `json:"occurredAt"`
}

type ReplyCommand struct {
	ID                string         `json:"id"`
	WorkspaceID       string         `json:"workspaceId"`
	ConversationID    string         `json:"conversationId"`
	ReplyToMessageID  string         `json:"replyToMessageId"`
	OutboundMessageID string         `json:"outboundMessageId"`
	RequestedByUserID string         `json:"requestedByUserId"`
	IdempotencyKey    string         `json:"idempotencyKey"`
	RequestHash       string         `json:"-"`
	Mode              string         `json:"mode"`
	Status            string         `json:"status"`
	AttemptCount      int            `json:"attemptCount"`
	MaxAttempts       int            `json:"maxAttempts"`
	ExternalMessageID string         `json:"externalMessageId"`
	ResultSummary     map[string]any `json:"resultSummary"`
	ErrorCode         string         `json:"errorCode"`
	ErrorMessage      string         `json:"errorMessage"`
	CreatedAt         time.Time      `json:"createdAt"`
	UpdatedAt         time.Time      `json:"updatedAt"`
	FinishedAt        *time.Time     `json:"finishedAt,omitempty"`
	Replayed          bool           `json:"replayed"`
}

type Detail struct {
	Conversation Conversation   `json:"conversation"`
	Participants []Participant  `json:"participants"`
	Messages     []Message      `json:"messages"`
	Events       []Event        `json:"events"`
	Replies      []ReplyCommand `json:"replies"`
	ReplyMode    string         `json:"replyMode"`
}

type Query struct {
	WorkspaceID string
	UserID      string
	PlatformID  string
	AccountID   string
	Channel     Channel
	Status      ConversationStatus
	AssigneeID  string
	Tag         string
	UnreadOnly  bool
	Cursor      string
	Limit       int
}

type Page struct {
	Items      []Conversation `json:"items"`
	NextCursor string         `json:"nextCursor"`
	HasMore    bool           `json:"hasMore"`
}

type ConversationPatch struct {
	Status          *ConversationStatus `json:"status"`
	AssignedUserID  *string             `json:"assignedUserId"`
	Tags            *[]string           `json:"tags"`
	ExpectedVersion int64               `json:"expectedVersion"`
}

type ImportedParticipant struct {
	SourceKey             string         `json:"sourceKey"`
	Role                  string         `json:"role"`
	ExternalParticipantID string         `json:"externalParticipantId"`
	DisplayName           string         `json:"displayName"`
	AvatarURL             string         `json:"avatarUrl"`
	ProfileURL            string         `json:"profileUrl"`
	Metadata              map[string]any `json:"metadata"`
}

type ImportedMessage struct {
	SourceKey         string           `json:"sourceKey"`
	ParticipantKey    string           `json:"participantKey"`
	ParentSourceKey   string           `json:"parentSourceKey"`
	ExternalMessageID string           `json:"externalMessageId"`
	Body              string           `json:"body"`
	Attachments       []map[string]any `json:"attachments"`
	Evidence          map[string]any   `json:"evidence"`
	OccurredAt        time.Time        `json:"occurredAt"`
}

type ImportConversation struct {
	SourceKey              string                `json:"sourceKey"`
	ExternalConversationID string                `json:"externalConversationId"`
	Channel                Channel               `json:"channel"`
	ContentID              string                `json:"contentId"`
	PublishJobID           string                `json:"publishJobId"`
	CampaignID             string                `json:"campaignId"`
	ExternalContentID      string                `json:"externalContentId"`
	Participants           []ImportedParticipant `json:"participants"`
	Messages               []ImportedMessage     `json:"messages"`
	Metadata               map[string]any        `json:"metadata"`
}

type ImportRequest struct {
	WorkspaceID      string               `json:"-"`
	UserID           string               `json:"-"`
	MediaAccountID   string               `json:"mediaAccountId"`
	PlatformID       string               `json:"-"`
	PlatformType     string               `json:"-"`
	IdempotencyKey   string               `json:"-"`
	RequestHash      string               `json:"-"`
	SourceDigest     string               `json:"sourceDigest"`
	CheckpointCursor string               `json:"checkpointCursor"`
	WatermarkAt      *time.Time           `json:"watermarkAt"`
	Conversations    []ImportConversation `json:"conversations"`
}

type ImportResult struct {
	BatchID        string `json:"batchId"`
	ImportedCount  int    `json:"importedCount"`
	DuplicateCount int    `json:"duplicateCount"`
	Replayed       bool   `json:"replayed"`
}

type ReplyRequest struct {
	WorkspaceID      string `json:"-"`
	UserID           string `json:"-"`
	ConversationID   string `json:"-"`
	ReplyToMessageID string `json:"replyToMessageId"`
	Body             string `json:"body"`
	IdempotencyKey   string `json:"-"`
	RequestHash      string `json:"-"`
	Mode             string `json:"-"`
}

type ManualConfirmation struct {
	WorkspaceID       string `json:"-"`
	UserID            string `json:"-"`
	CommandID         string `json:"-"`
	ExternalMessageID string `json:"externalMessageId"`
	EvidenceNote      string `json:"evidenceNote"`
}

type Store interface {
	List(context.Context, Query) (Page, error)
	Get(context.Context, string, string, string) (Detail, error)
	Patch(context.Context, string, string, string, ConversationPatch, time.Time) (Conversation, error)
	MarkRead(context.Context, string, string, string, int64, time.Time) (Conversation, error)
	Import(context.Context, ImportRequest, time.Time) (ImportResult, error)
	CreateReply(context.Context, ReplyRequest, time.Time) (ReplyCommand, error)
	ConfirmManual(context.Context, ManualConfirmation, time.Time) (ReplyCommand, error)
}
