package engagement

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"geopress/backend/internal/domain"
	"geopress/backend/internal/mediaaccountops"
)

type Service struct {
	store    Store
	registry *Registry
	now      func() time.Time
}

func NewService(store Store, registry *Registry) *Service {
	if registry == nil {
		registry = NewDefaultRegistry()
	}
	return &Service{store: store, registry: registry, now: func() time.Time { return time.Now().UTC() }}
}

func CanRead(role string) bool {
	switch domain.WorkspaceRole(role) {
	case domain.WorkspaceRoleOwner, domain.WorkspaceRoleAdmin, domain.WorkspaceRoleEditor, domain.WorkspaceRoleViewer:
		return true
	default:
		return false
	}
}

func CanMutate(role string) bool {
	return mediaaccountops.CanMutate(role)
}

func (s *Service) List(ctx context.Context, role string, query Query) (Page, error) {
	if !CanRead(role) {
		return Page{}, ErrForbidden
	}
	if query.WorkspaceID == "" || query.UserID == "" || (query.Channel != "" && !ValidChannel(query.Channel)) ||
		(query.Status != "" && !ValidStatus(query.Status)) || len(query.Cursor) > 2000 || len(query.PlatformID) > 500 ||
		len(query.AccountID) > 500 || len(query.AssigneeID) > 500 || len(query.Tag) > 40 {
		return Page{}, ErrInvalid
	}
	query.Limit = NormalizeLimit(query.Limit)
	return s.store.List(ctx, query)
}

func (s *Service) Get(ctx context.Context, role, workspaceID, userID, id string) (Detail, error) {
	if !CanRead(role) {
		return Detail{}, ErrForbidden
	}
	detail, err := s.store.Get(ctx, workspaceID, userID, id)
	if err != nil {
		return Detail{}, err
	}
	_, connected := s.registry.Resolve(detail.Conversation.PlatformType, detail.Conversation.Channel)
	if connected {
		detail.ReplyMode = "connector"
	} else {
		detail.ReplyMode = "manual"
	}
	return detail, nil
}

func (s *Service) Patch(ctx context.Context, role, workspaceID, userID, id string, patch ConversationPatch) (Conversation, error) {
	if !CanMutate(role) {
		return Conversation{}, ErrForbidden
	}
	if patch.ExpectedVersion < 1 || (patch.Status != nil && !ValidStatus(*patch.Status)) {
		return Conversation{}, ErrInvalid
	}
	if patch.AssignedUserID != nil && len(*patch.AssignedUserID) > 500 {
		return Conversation{}, ErrInvalid
	}
	if patch.Tags != nil {
		tags := NormalizeTags(*patch.Tags)
		patch.Tags = &tags
	}
	return s.store.Patch(ctx, workspaceID, userID, id, patch, s.now())
}

func (s *Service) MarkRead(ctx context.Context, role, workspaceID, userID, id string, sequence int64) (Conversation, error) {
	if !CanMutate(role) {
		return Conversation{}, ErrForbidden
	}
	return s.store.MarkRead(ctx, workspaceID, userID, id, sequence, s.now())
}

func (s *Service) Import(ctx context.Context, role string, request ImportRequest) (ImportResult, error) {
	if !CanMutate(role) {
		return ImportResult{}, ErrForbidden
	}
	if request.WorkspaceID == "" || request.UserID == "" || request.MediaAccountID == "" || request.PlatformID == "" ||
		strings.TrimSpace(request.IdempotencyKey) == "" || len(request.IdempotencyKey) > 200 || strings.TrimSpace(request.SourceDigest) == "" ||
		len(request.SourceDigest) > 256 || len(request.CheckpointCursor) > 2000 || len(request.Conversations) == 0 || len(request.Conversations) > 100 {
		return ImportResult{}, ErrInvalid
	}
	for conversationIndex := range request.Conversations {
		conversation := &request.Conversations[conversationIndex]
		conversation.SourceKey = strings.TrimSpace(conversation.SourceKey)
		if conversation.SourceKey == "" || len(conversation.SourceKey) > 500 || len(conversation.ExternalConversationID) > 500 ||
			len(conversation.ExternalContentID) > 500 || !ValidChannel(conversation.Channel) || len(conversation.Messages) > 500 {
			return ImportResult{}, ErrInvalid
		}
		conversation.Metadata = SanitizeEvidence(conversation.Metadata)
		for participantIndex := range conversation.Participants {
			participant := &conversation.Participants[participantIndex]
			participant.SourceKey = strings.TrimSpace(participant.SourceKey)
			participant.Metadata = SanitizeEvidence(participant.Metadata)
			if participant.SourceKey == "" || len(participant.SourceKey) > 500 || len(participant.ExternalParticipantID) > 500 ||
				len(participant.DisplayName) > 500 || len(participant.AvatarURL) > 2000 || len(participant.ProfileURL) > 2000 {
				return ImportResult{}, ErrInvalid
			}
		}
		for messageIndex := range conversation.Messages {
			message := &conversation.Messages[messageIndex]
			message.SourceKey, message.Body = strings.TrimSpace(message.SourceKey), strings.TrimSpace(message.Body)
			message.Evidence = SanitizeEvidence(message.Evidence)
			message.Attachments = sanitizeAttachments(message.Attachments)
			if message.SourceKey == "" || len(message.SourceKey) > 500 || len(message.ExternalMessageID) > 500 || len(message.Attachments) > 20 ||
				len(message.ParentSourceKey) > 500 || message.Body == "" || len([]rune(message.Body)) > 20000 {
				return ImportResult{}, ErrInvalid
			}
		}
	}
	request.RequestHash = hashPayload(struct {
		AccountID    string               `json:"accountId"`
		SourceDigest string               `json:"sourceDigest"`
		Cursor       string               `json:"cursor"`
		Items        []ImportConversation `json:"items"`
	}{request.MediaAccountID, request.SourceDigest, request.CheckpointCursor, request.Conversations})
	return s.store.Import(ctx, request, s.now())
}

func (s *Service) CreateReply(ctx context.Context, role string, capabilities domain.MediaPlatformCapabilities, request ReplyRequest) (ReplyCommand, error) {
	if !CanMutate(role) {
		return ReplyCommand{}, ErrForbidden
	}
	request.Body = strings.TrimSpace(request.Body)
	if request.WorkspaceID == "" || request.UserID == "" || request.ConversationID == "" || request.IdempotencyKey == "" || len(request.IdempotencyKey) > 200 ||
		request.Body == "" || len([]rune(request.Body)) > 5000 {
		return ReplyCommand{}, ErrInvalid
	}
	detail, err := s.store.Get(ctx, request.WorkspaceID, request.UserID, request.ConversationID)
	if err != nil {
		return ReplyCommand{}, err
	}
	capability := domain.ConnectorCapabilityDirectMessageReply
	if detail.Conversation.Channel == ChannelCommentThread {
		capability = domain.ConnectorCapabilityCommentReply
	}
	_, registered := s.registry.Resolve(detail.Conversation.PlatformType, detail.Conversation.Channel)
	if registered && capabilities.HasCapability(capability) {
		request.Mode = "connector"
	} else {
		// 没有经过观察的 connector 时只生成可审计人工交接，禁止宣称平台送达。
		request.Mode = "manual"
	}
	request.RequestHash = hashPayload(struct{ ConversationID, ReplyToMessageID, Body string }{request.ConversationID, request.ReplyToMessageID, request.Body})
	return s.store.CreateReply(ctx, request, s.now())
}

func (s *Service) ConfirmManual(ctx context.Context, role string, request ManualConfirmation) (ReplyCommand, error) {
	if !CanMutate(role) {
		return ReplyCommand{}, ErrForbidden
	}
	request.ExternalMessageID, request.EvidenceNote = strings.TrimSpace(request.ExternalMessageID), strings.TrimSpace(request.EvidenceNote)
	if request.WorkspaceID == "" || request.UserID == "" || request.CommandID == "" || request.EvidenceNote == "" ||
		len([]rune(request.EvidenceNote)) > 2000 || len(request.ExternalMessageID) > 500 {
		return ReplyCommand{}, ErrInvalid
	}
	return s.store.ConfirmManual(ctx, request, s.now())
}

func hashPayload(value any) string {
	raw, _ := json.Marshal(value)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
