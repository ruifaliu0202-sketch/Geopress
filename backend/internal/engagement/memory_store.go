package engagement

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type importReplay struct {
	hash   string
	result ImportResult
}

type replyReplay struct {
	hash string
	id   string
}

type MemoryStore struct {
	mu            sync.Mutex
	conversations map[string]Conversation
	participants  map[string][]Participant
	messages      map[string][]Message
	events        map[string][]Event
	replies       map[string][]ReplyCommand
	reads         map[string]int64
	imports       map[string]importReplay
	replyKeys     map[string]replyReplay
	checkpoints   map[string]string
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		conversations: map[string]Conversation{}, participants: map[string][]Participant{}, messages: map[string][]Message{},
		events: map[string][]Event{}, replies: map[string][]ReplyCommand{}, reads: map[string]int64{}, imports: map[string]importReplay{},
		replyKeys: map[string]replyReplay{}, checkpoints: map[string]string{},
	}
}

func scoped(parts ...string) string { return strings.Join(parts, "\x1f") }

func (s *MemoryStore) List(_ context.Context, query Query) (Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	limit := NormalizeLimit(query.Limit)
	cursorAt, cursorID, err := DecodeCursor(query.Cursor)
	if err != nil {
		return Page{}, err
	}
	items := make([]Conversation, 0)
	for _, item := range s.conversations {
		if item.WorkspaceID != query.WorkspaceID || (query.PlatformID != "" && item.PlatformID != query.PlatformID) ||
			(query.AccountID != "" && item.MediaAccountID != query.AccountID) || (query.Channel != "" && item.Channel != query.Channel) ||
			(query.Status != "" && item.Status != query.Status) || (query.AssigneeID != "" && item.AssignedUserID != query.AssigneeID) ||
			(query.Tag != "" && !contains(item.Tags, query.Tag)) {
			continue
		}
		item.LastReadSequence = s.reads[scoped(item.WorkspaceID, item.ID, query.UserID)]
		item.UnreadCount = max64(0, item.LastSequence-item.LastReadSequence)
		if query.UnreadOnly && item.UnreadCount == 0 {
			continue
		}
		if !cursorAt.IsZero() && (item.LastMessageAt.After(cursorAt) || (item.LastMessageAt.Equal(cursorAt) && item.ID >= cursorID)) {
			continue
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].LastMessageAt.Equal(items[j].LastMessageAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].LastMessageAt.After(items[j].LastMessageAt)
	})
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	next := ""
	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		next = EncodeCursor(last.LastMessageAt, last.ID)
	}
	return Page{Items: items, NextCursor: next, HasMore: hasMore}, nil
}

func (s *MemoryStore) Get(_ context.Context, workspaceID, userID, id string) (Detail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	conversation, found := s.conversations[scoped(workspaceID, id)]
	if !found {
		return Detail{}, ErrNotFound
	}
	conversation.LastReadSequence = s.reads[scoped(workspaceID, id, userID)]
	conversation.UnreadCount = max64(0, conversation.LastSequence-conversation.LastReadSequence)
	return Detail{Conversation: conversation, Participants: cloneParticipants(s.participants[scoped(workspaceID, id)]),
		Messages: cloneMessages(s.messages[scoped(workspaceID, id)]), Events: append([]Event{}, s.events[scoped(workspaceID, id)]...),
		Replies: append([]ReplyCommand{}, s.replies[scoped(workspaceID, id)]...), ReplyMode: "manual"}, nil
}

func (s *MemoryStore) Patch(_ context.Context, workspaceID, userID, id string, patch ConversationPatch, now time.Time) (Conversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := scoped(workspaceID, id)
	item, found := s.conversations[key]
	if !found {
		return Conversation{}, ErrNotFound
	}
	if item.Version != patch.ExpectedVersion {
		return Conversation{}, ErrVersionConflict
	}
	before := conversationState(item)
	if patch.Status != nil {
		if !CanTransition(item.Status, *patch.Status) {
			return Conversation{}, ErrInvalidTransition
		}
		item.Status = *patch.Status
	}
	if patch.AssignedUserID != nil {
		item.AssignedUserID = strings.TrimSpace(*patch.AssignedUserID)
	}
	if patch.Tags != nil {
		item.Tags = NormalizeTags(*patch.Tags)
	}
	item.Version++
	item.UpdatedAt = now
	s.conversations[key] = item
	s.events[key] = append(s.events[key], Event{ID: eventID(now, id), WorkspaceID: workspaceID, ConversationID: id, ActorUserID: userID,
		EventType: "conversation_updated", BeforeState: before, AfterState: conversationState(item), OccurredAt: now})
	return item, nil
}

func (s *MemoryStore) MarkRead(_ context.Context, workspaceID, userID, id string, sequence int64, now time.Time) (Conversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, found := s.conversations[scoped(workspaceID, id)]
	if !found {
		return Conversation{}, ErrNotFound
	}
	if sequence < 0 || sequence > item.LastSequence {
		return Conversation{}, ErrInvalid
	}
	key := scoped(workspaceID, id, userID)
	if sequence > s.reads[key] {
		s.reads[key] = sequence
	}
	item.LastReadSequence = s.reads[key]
	item.UnreadCount = max64(0, item.LastSequence-item.LastReadSequence)
	_ = now
	return item, nil
}

func (s *MemoryStore) Import(_ context.Context, request ImportRequest, now time.Time) (ImportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	replayKey := scoped(request.WorkspaceID, request.UserID, request.IdempotencyKey)
	if replay, found := s.imports[replayKey]; found {
		if replay.hash != request.RequestHash {
			return ImportResult{}, ErrIdempotencyConflict
		}
		result := replay.result
		result.Replayed = true
		return result, nil
	}
	result := ImportResult{BatchID: fmt.Sprintf("eib_%d", now.UnixNano())}
	for conversationIndex, input := range request.Conversations {
		addedThisConversation := 0
		conversationKey := scoped(request.WorkspaceID, request.MediaAccountID, string(input.Channel), input.SourceKey)
		var item Conversation
		var found bool
		for _, candidate := range s.conversations {
			if scoped(candidate.WorkspaceID, candidate.MediaAccountID, string(candidate.Channel), candidate.SourceKey) == conversationKey {
				item, found = candidate, true
				break
			}
		}
		if !found {
			item = Conversation{ID: fmt.Sprintf("econ_%d_%d", now.UnixNano(), conversationIndex), WorkspaceID: request.WorkspaceID,
				MediaAccountID: request.MediaAccountID, PlatformID: request.PlatformID, PlatformType: request.PlatformType, Channel: input.Channel, SourceKey: input.SourceKey,
				ExternalConversationID: input.ExternalConversationID, ContentID: input.ContentID, PublishJobID: input.PublishJobID,
				CampaignID: input.CampaignID, ExternalContentID: input.ExternalContentID, Status: ConversationOpen, Priority: "normal",
				Tags: []string{}, Metadata: SanitizeEvidence(input.Metadata), LastMessageAt: now, Version: 1, CreatedAt: now, UpdatedAt: now}
		}
		key := scoped(request.WorkspaceID, item.ID)
		participantIDs := map[string]string{}
		for participantIndex, participant := range input.Participants {
			participantKey := scoped(request.WorkspaceID, item.ID, participant.SourceKey)
			for _, existing := range s.participants[key] {
				if scoped(existing.WorkspaceID, existing.ConversationID, existing.SourceKey) == participantKey {
					participantIDs[participant.SourceKey] = existing.ID
				}
			}
			if participantIDs[participant.SourceKey] != "" {
				continue
			}
			id := fmt.Sprintf("ep_%d_%d_%d", now.UnixNano(), conversationIndex, participantIndex)
			participantIDs[participant.SourceKey] = id
			s.participants[key] = append(s.participants[key], Participant{ID: id, WorkspaceID: request.WorkspaceID, ConversationID: item.ID,
				Role: participant.Role, SourceKey: participant.SourceKey, ExternalParticipantID: participant.ExternalParticipantID,
				DisplayName: participant.DisplayName, AvatarURL: participant.AvatarURL, ProfileURL: participant.ProfileURL,
				Metadata: SanitizeEvidence(participant.Metadata), CreatedAt: now, UpdatedAt: now})
		}
		messageIDs := map[string]string{}
		for _, existing := range s.messages[key] {
			messageIDs[existing.SourceKey] = existing.ID
		}
		for messageIndex, message := range input.Messages {
			if messageIDs[message.SourceKey] != "" {
				result.DuplicateCount++
				continue
			}
			item.LastSequence++
			occurredAt := message.OccurredAt
			if occurredAt.IsZero() {
				occurredAt = now
			}
			id := fmt.Sprintf("em_%d_%d_%d", now.UnixNano(), conversationIndex, messageIndex)
			parentID := messageIDs[message.ParentSourceKey]
			s.messages[key] = append(s.messages[key], Message{ID: id, WorkspaceID: request.WorkspaceID, ConversationID: item.ID,
				ParticipantID: participantIDs[message.ParticipantKey], ParentMessageID: parentID, Sequence: item.LastSequence,
				Kind: messageKind(input.Channel), Direction: "inbound", Source: "manual_import", SourceKey: message.SourceKey,
				ExternalMessageID: message.ExternalMessageID, Body: message.Body, Attachments: sanitizeAttachments(message.Attachments),
				Evidence: SanitizeEvidence(message.Evidence), DeliveryStatus: "received", OccurredAt: occurredAt, ObservedAt: now, CreatedAt: now, UpdatedAt: now})
			messageIDs[message.SourceKey] = id
			item.LastMessageAt, item.LastInboundAt = occurredAt, &occurredAt
			result.ImportedCount++
			addedThisConversation++
		}
		if addedThisConversation > 0 && (item.Status == ConversationResolved || item.Status == ConversationArchived) {
			before := conversationState(item)
			item.Status = ConversationOpen
			s.events[key] = append(s.events[key], Event{ID: eventID(now, item.ID), WorkspaceID: request.WorkspaceID, ConversationID: item.ID,
				EventType: "reopened_by_inbound", BeforeState: before, AfterState: conversationState(item), OccurredAt: now})
		}
		item.UpdatedAt = now
		s.conversations[key] = item
		s.checkpoints[scoped(request.WorkspaceID, request.MediaAccountID, string(input.Channel))] = request.CheckpointCursor
	}
	s.imports[replayKey] = importReplay{hash: request.RequestHash, result: result}
	return result, nil
}

func (s *MemoryStore) CreateReply(_ context.Context, request ReplyRequest, now time.Time) (ReplyCommand, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	replayKey := scoped(request.WorkspaceID, request.UserID, request.IdempotencyKey)
	if replay, found := s.replyKeys[replayKey]; found {
		if replay.hash != request.RequestHash {
			return ReplyCommand{}, ErrIdempotencyConflict
		}
		for _, command := range s.replies[scoped(request.WorkspaceID, request.ConversationID)] {
			if command.ID == replay.id {
				command.Replayed = true
				return command, nil
			}
		}
	}
	key := scoped(request.WorkspaceID, request.ConversationID)
	item, found := s.conversations[key]
	if !found {
		return ReplyCommand{}, ErrNotFound
	}
	item.LastSequence++
	deliveryStatus, commandStatus, mode := "manual_required", "manual_required", "manual"
	if request.Mode == "connector" {
		deliveryStatus, commandStatus, mode = "queued", "queued", "connector"
	}
	message := Message{ID: fmt.Sprintf("em_reply_%d", now.UnixNano()), WorkspaceID: request.WorkspaceID, ConversationID: item.ID,
		ParentMessageID: request.ReplyToMessageID, Sequence: item.LastSequence, Kind: "reply", Direction: "outbound", Source: "operator",
		SourceKey: "reply:" + request.IdempotencyKey, Body: request.Body, Attachments: []map[string]any{}, Evidence: map[string]any{},
		DeliveryStatus: deliveryStatus, OccurredAt: now, ObservedAt: now, CreatedAt: now, UpdatedAt: now}
	command := ReplyCommand{ID: fmt.Sprintf("erc_%d", now.UnixNano()), WorkspaceID: request.WorkspaceID, ConversationID: item.ID,
		ReplyToMessageID: request.ReplyToMessageID, OutboundMessageID: message.ID, RequestedByUserID: request.UserID,
		IdempotencyKey: request.IdempotencyKey, RequestHash: request.RequestHash, Mode: mode, Status: commandStatus,
		MaxAttempts: 3, ResultSummary: map[string]any{"handoff": map[bool]string{true: "connector_queue", false: "copy_to_platform"}[mode == "connector"]}, CreatedAt: now, UpdatedAt: now}
	s.messages[key] = append(s.messages[key], message)
	s.replies[key] = append(s.replies[key], command)
	s.replyKeys[replayKey] = replyReplay{hash: request.RequestHash, id: command.ID}
	item.LastMessageAt, item.LastOutboundAt, item.UpdatedAt = now, &now, now
	s.conversations[key] = item
	s.events[key] = append(s.events[key], Event{ID: eventID(now, item.ID), WorkspaceID: request.WorkspaceID, ConversationID: item.ID,
		ActorUserID: request.UserID, EventType: map[bool]string{true: "reply_queued", false: "reply_manual_required"}[mode == "connector"], AfterState: map[string]any{"commandId": command.ID}, BeforeState: map[string]any{}, OccurredAt: now})
	return command, nil
}

func (s *MemoryStore) ConfirmManual(_ context.Context, request ManualConfirmation, now time.Time) (ReplyCommand, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, commands := range s.replies {
		for index := range commands {
			command := commands[index]
			if command.WorkspaceID != request.WorkspaceID || command.ID != request.CommandID {
				continue
			}
			if command.Status == "succeeded" {
				command.Replayed = true
				return command, nil
			}
			if command.Status != "manual_required" {
				return ReplyCommand{}, ErrInvalidTransition
			}
			command.Status, command.ExternalMessageID, command.UpdatedAt, command.FinishedAt = "succeeded", request.ExternalMessageID, now, &now
			command.ResultSummary = SanitizeEvidence(map[string]any{"evidenceNote": request.EvidenceNote, "delivery": "operator_confirmed_sent"})
			s.replies[key][index] = command
			for messageIndex := range s.messages[key] {
				if s.messages[key][messageIndex].ID == command.OutboundMessageID {
					s.messages[key][messageIndex].DeliveryStatus = "sent"
					s.messages[key][messageIndex].ExternalMessageID = request.ExternalMessageID
					s.messages[key][messageIndex].SentAt = &now
					s.messages[key][messageIndex].UpdatedAt = now
				}
			}
			s.events[key] = append(s.events[key], Event{ID: eventID(now, command.ConversationID), WorkspaceID: request.WorkspaceID,
				ConversationID: command.ConversationID, ActorUserID: request.UserID, EventType: "reply_manual_confirmed",
				BeforeState: map[string]any{"status": "manual_required"}, AfterState: map[string]any{"status": "sent", "commandId": command.ID}, OccurredAt: now})
			return command, nil
		}
	}
	return ReplyCommand{}, ErrNotFound
}

func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}
func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
func messageKind(channel Channel) string {
	if channel == ChannelCommentThread {
		return "comment"
	}
	return "direct_message"
}
func eventID(now time.Time, suffix string) string {
	return fmt.Sprintf("ee_%d_%s", now.UnixNano(), suffix)
}
func conversationState(item Conversation) map[string]any {
	return map[string]any{"status": item.Status, "assignedUserId": item.AssignedUserID, "tags": append([]string{}, item.Tags...), "version": item.Version}
}
func cloneParticipants(items []Participant) []Participant { return append([]Participant{}, items...) }
func cloneMessages(items []Message) []Message             { return append([]Message{}, items...) }
func sanitizeAttachments(items []map[string]any) []map[string]any {
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		result = append(result, SanitizeEvidence(item))
	}
	return result
}
