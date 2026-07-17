package matrixcommercial

import (
	"context"
	"strings"
	"time"
)

type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store) Service {
	return Service{store: store, now: func() time.Time { return time.Now().UTC() }}
}

func (s Service) Create(ctx context.Context, command CreateCommand) ([]Event, bool, error) {
	command.WorkspaceID = strings.TrimSpace(command.WorkspaceID)
	command.UserID = strings.TrimSpace(command.UserID)
	command.IdempotencyKey = strings.TrimSpace(command.IdempotencyKey)
	command.CommandType = strings.TrimSpace(command.CommandType)
	command.SourceType = strings.TrimSpace(command.SourceType)
	if command.WorkspaceID == "" || command.UserID == "" || command.IdempotencyKey == "" || len(command.IdempotencyKey) > 200 || len(command.Events) == 0 || len(command.Events) > 100 {
		return nil, false, ErrInvalidCommand
	}
	if command.CommandType != "operator_event" && command.CommandType != "import" {
		return nil, false, ErrInvalidCommand
	}
	if command.SourceType != "operator" && command.SourceType != "import" && command.SourceType != "adapter" {
		return nil, false, ErrInvalidCommand
	}
	now := s.now().UTC()
	events := make([]Event, 0, len(command.Events))
	for _, input := range command.Events {
		input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
		input.Category = strings.TrimSpace(input.Category)
		input.SourceExternalID = strings.TrimSpace(input.SourceExternalID)
		input.Evidence = sanitizeEvidence(input.Evidence)
		for index := range input.Links {
			input.Links[index].TargetType = strings.TrimSpace(input.Links[index].TargetType)
			input.Links[index].TargetID = strings.TrimSpace(input.Links[index].TargetID)
			input.Links[index].Evidence = sanitizeEvidence(input.Links[index].Evidence)
		}
		if err := ValidateInput(input); err != nil {
			return nil, false, err
		}
		event := Event{ID: newID("mce"), WorkspaceID: command.WorkspaceID, Kind: input.Kind, Category: input.Category,
			AmountMinor: input.AmountMinor, Effect: input.Effect, Currency: input.Currency, Recognition: input.Recognition,
			OccurredAt: input.OccurredAt.UTC(), SourceType: command.SourceType, SourceExternalID: input.SourceExternalID,
			FactStatus: input.FactStatus, FactConfidence: input.FactConfidence, Evidence: input.Evidence,
			CreatedByUserID: command.UserID, CreatedAt: now}
		for _, inputLink := range input.Links {
			event.Links = append(event.Links, EvidenceLink{ID: newID("mcl"), WorkspaceID: command.WorkspaceID, EventID: event.ID,
				LinkRole: inputLink.LinkRole, Relationship: inputLink.Relationship, AllocationBPS: inputLink.AllocationBPS,
				AttributionConfidence: inputLink.AttributionConfidence, TargetType: inputLink.TargetType, TargetID: inputLink.TargetID,
				Evidence: inputLink.Evidence, CreatedAt: now})
		}
		events = append(events, event)
	}
	commandID := newID("mcc")
	for index := range events {
		events[index].CommandID = commandID
	}
	persist := PersistCommand{ID: commandID, WorkspaceID: command.WorkspaceID, UserID: command.UserID, CommandType: command.CommandType,
		IdempotencyKey: command.IdempotencyKey, RequestHash: commandHash(command.CommandType, command.SourceType, command.Events), Events: events, CreatedAt: now}
	return s.store.Create(ctx, persist)
}

func (s Service) Reverse(ctx context.Context, command ReverseCommand) ([]Event, bool, error) {
	command.WorkspaceID = strings.TrimSpace(command.WorkspaceID)
	command.UserID = strings.TrimSpace(command.UserID)
	command.IdempotencyKey = strings.TrimSpace(command.IdempotencyKey)
	command.EventID = strings.TrimSpace(command.EventID)
	command.Reason = strings.TrimSpace(command.Reason)
	if command.WorkspaceID == "" || command.UserID == "" || command.IdempotencyKey == "" || command.EventID == "" || command.AmountMinor < 0 || command.Reason == "" || command.FactConfidence < 0 || command.FactConfidence > 1 {
		return nil, false, ErrInvalidCommand
	}
	requestHash := reversalHash(command.EventID, command.AmountMinor, command.Reason, command.FactConfidence)
	if items, found, conflict, err := s.store.CommandResult(ctx, command.WorkspaceID, command.UserID, command.IdempotencyKey, requestHash); err != nil {
		return nil, false, err
	} else if conflict {
		return nil, false, ErrIdempotencyConflict
	} else if found {
		return items, true, nil
	}
	original, found, err := s.store.Get(ctx, command.WorkspaceID, command.EventID)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return nil, false, ErrEventNotFound
	}
	corrected, err := s.store.CorrectionTotal(ctx, command.WorkspaceID, original.ID)
	if err != nil {
		return nil, false, err
	}
	remaining := original.AmountMinor - corrected
	amount := command.AmountMinor
	if amount == 0 {
		amount = remaining
	}
	if amount <= 0 || amount > remaining {
		return nil, false, ErrCorrectionExceeded
	}
	now := s.now().UTC()
	effect := EffectDecrease
	if original.Effect == EffectDecrease {
		effect = EffectIncrease
	}
	event := Event{ID: newID("mce"), WorkspaceID: command.WorkspaceID, Kind: original.Kind, Category: original.Category,
		AmountMinor: amount, Effect: effect, Currency: original.Currency, Recognition: original.Recognition, OccurredAt: now,
		SourceType: "correction", FactStatus: "confirmed", FactConfidence: command.FactConfidence,
		Evidence: map[string]any{"reason": command.Reason}, ReversesEventID: original.ID, CreatedByUserID: command.UserID, CreatedAt: now}
	for _, originalLink := range original.Links {
		event.Links = append(event.Links, EvidenceLink{ID: newID("mcl"), WorkspaceID: command.WorkspaceID, EventID: event.ID,
			LinkRole: originalLink.LinkRole, Relationship: originalLink.Relationship, AllocationBPS: originalLink.AllocationBPS,
			AttributionConfidence: originalLink.AttributionConfidence, TargetType: originalLink.TargetType, TargetID: originalLink.TargetID,
			Evidence: map[string]any{"copiedFromLinkId": originalLink.ID}, CreatedAt: now})
	}
	commandID := newID("mcc")
	event.CommandID = commandID
	persist := PersistCommand{ID: commandID, WorkspaceID: command.WorkspaceID, UserID: command.UserID, CommandType: "reversal",
		IdempotencyKey: command.IdempotencyKey, RequestHash: requestHash, Events: []Event{event}, CreatedAt: now}
	return s.store.Create(ctx, persist)
}

func (s Service) Summary(ctx context.Context, query Query) (Summary, error) {
	filters := 0
	for _, value := range []string{query.CampaignID, query.MediaAccountID, query.ContentID, query.CreatorOrderID} {
		if strings.TrimSpace(value) != "" {
			filters++
		}
	}
	if filters > 1 {
		return Summary{}, ErrInvalidCommand
	}
	events, err := s.store.List(ctx, query)
	if err != nil {
		return Summary{}, err
	}
	return BuildSummary(events, query, s.now().UTC()), nil
}

func sanitizeEvidence(input map[string]any) map[string]any {
	result := map[string]any{}
	count := 0
	for key, value := range input {
		if count >= 32 {
			break
		}
		normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(key))
		sensitive := false
		for _, marker := range []string{"token", "cookie", "authorization", "credential", "password", "secret", "session", "csrf", "signature", "header"} {
			if strings.Contains(normalized, marker) {
				sensitive = true
				break
			}
		}
		if sensitive || len(key) > 128 {
			continue
		}
		switch typed := value.(type) {
		case string:
			if len([]rune(typed)) > 512 {
				typed = string([]rune(typed)[:512])
			}
			result[key] = typed
		case bool, float64, float32, int, int32, int64, nil:
			result[key] = typed
		}
		count++
	}
	return result
}
