package leads

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type MemoryStore struct {
	mu           sync.Mutex
	leads        map[string]Lead
	sources      map[string][]Source
	contacts     map[string][]ContactPoint
	followups    map[string][]FollowUp
	events       map[string][]Event
	sourceLead   map[string]string
	commands     map[string]deriveReplay
	followupKeys map[string]FollowUp
	sourceEvents map[string]SourceEvent
}

type deriveReplay struct {
	Hash string
	Lead Lead
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		leads:        map[string]Lead{},
		sources:      map[string][]Source{},
		contacts:     map[string][]ContactPoint{},
		followups:    map[string][]FollowUp{},
		events:       map[string][]Event{},
		sourceLead:   map[string]string{},
		commands:     map[string]deriveReplay{},
		followupKeys: map[string]FollowUp{},
		sourceEvents: map[string]SourceEvent{},
	}
}
func (s *MemoryStore) List(_ context.Context, q Query) (Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at, cursor, err := DecodeCursor(q.Cursor)
	if err != nil {
		return Page{}, err
	}
	items := []Lead{}
	for _, item := range s.leads {
		if item.WorkspaceID != q.WorkspaceID || (q.OwnerUserID != "" && item.OwnerUserID != q.OwnerUserID) || (q.Stage != "" && item.Stage != q.Stage) {
			continue
		}
		if !at.IsZero() && (item.UpdatedAt.After(at) || (item.UpdatedAt.Equal(at) && item.ID >= cursor)) {
			continue
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].UpdatedAt.Equal(items[j].UpdatedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})
	limit := Limit(q.Limit)
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	next := ""
	if more {
		last := items[len(items)-1]
		next = EncodeCursor(last.UpdatedAt, last.ID)
	}
	return Page{Items: items, NextCursor: next, HasMore: more}, nil
}
func (s *MemoryStore) Get(_ context.Context, w, id string) (Detail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lead, ok := s.leads[key(w, id)]
	if !ok {
		return Detail{}, ErrNotFound
	}
	return Detail{Lead: lead, Sources: append([]Source{}, s.sources[key(w, id)]...), Contacts: append([]ContactPoint{}, s.contacts[key(w, id)]...), FollowUps: append([]FollowUp{}, s.followups[key(w, id)]...), Events: append([]Event{}, s.events[key(w, id)]...)}, nil
}
func (s *MemoryStore) Derive(_ context.Context, r DeriveRequest, now time.Time) (Lead, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.SourceType == "form_submission" || r.SourceType == "link_click" {
		var found bool
		for _, event := range s.sourceEvents {
			if event.WorkspaceID == r.WorkspaceID && event.ID == r.SourceEventID {
				if event.EventType != r.SourceType || event.SourceKey != r.SourceKey {
					return Lead{}, ErrInvalid
				}
				found = true
				break
			}
		}
		if !found {
			return Lead{}, ErrNotFound
		}
	}
	commandKey := key(r.WorkspaceID, r.UserID, r.IdempotencyKey)
	if replay, ok := s.commands[commandKey]; ok {
		if replay.Hash != requestHash(r) {
			return Lead{}, ErrIdempotencyConflict
		}
		return replay.Lead, nil
	}
	sourceKey := key(r.WorkspaceID, r.SourceType, r.SourceKey)
	if id, ok := s.sourceLead[sourceKey]; ok {
		return s.leads[key(r.WorkspaceID, id)], nil
	}
	id := fmt.Sprintf("lead_%d", now.UnixNano())
	lead := Lead{ID: id, WorkspaceID: r.WorkspaceID, Title: r.Title, DisplayName: r.DisplayName, Company: r.Company, Stage: StageNew, Currency: "CNY", Contactability: "unknown", Version: 1, CreatedByUserID: r.UserID, CreatedAt: now, UpdatedAt: now}
	s.leads[key(r.WorkspaceID, id)] = lead
	s.sourceLead[sourceKey] = id
	s.commands[commandKey] = deriveReplay{Hash: requestHash(r), Lead: lead}
	s.sources[key(r.WorkspaceID, id)] = []Source{{ID: fmt.Sprintf("source_%d", now.UnixNano()), SourceType: r.SourceType, SourceKey: r.SourceKey, PlatformID: r.PlatformID, MediaAccountID: r.MediaAccountID, EngagementConversationID: r.EngagementConversationID, EngagementMessageID: r.EngagementMessageID, SourceEventID: r.SourceEventID, ContentID: r.ContentID, PublishJobID: r.PublishJobID, CampaignID: r.CampaignID, OccurredAt: r.OccurredAt, Evidence: r.Evidence}}
	s.events[key(r.WorkspaceID, id)] = []Event{{ID: fmt.Sprintf("event_%d", now.UnixNano()), LeadID: id, ActorUserID: r.UserID, EventType: "lead_created", AfterState: map[string]any{"stage": "new"}, OccurredAt: now}}
	return lead, nil
}
func (s *MemoryStore) Patch(_ context.Context, w, user, id string, p LeadPatch, now time.Time) (Lead, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.leads[key(w, id)]
	if !ok {
		return Lead{}, ErrNotFound
	}
	if item.Version != p.ExpectedVersion {
		return Lead{}, ErrVersionConflict
	}
	before := leadState(item)
	if p.Title != nil {
		item.Title = *p.Title
	}
	if p.DisplayName != nil {
		item.DisplayName = *p.DisplayName
	}
	if p.Company != nil {
		item.Company = *p.Company
	}
	if p.OwnerUserID != nil {
		item.OwnerUserID = *p.OwnerUserID
	}
	if p.EstimatedValueCents != nil {
		item.EstimatedValueCents = *p.EstimatedValueCents
	}
	if p.Currency != nil {
		item.Currency = *p.Currency
	}
	if p.Contactability != nil {
		item.Contactability = *p.Contactability
	}
	item.Version++
	item.UpdatedAt = now
	s.leads[key(w, id)] = item
	s.events[key(w, id)] = append(s.events[key(w, id)], Event{ID: fmt.Sprintf("event_%d", now.UnixNano()), LeadID: id, ActorUserID: user, EventType: "lead_updated", BeforeState: before, AfterState: leadState(item), OccurredAt: now})
	return item, nil
}
func (s *MemoryStore) Transition(_ context.Context, w, user, id string, r TransitionRequest, now time.Time) (Lead, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.leads[key(w, id)]
	if !ok {
		return Lead{}, ErrNotFound
	}
	if item.Version != r.ExpectedVersion {
		return Lead{}, ErrVersionConflict
	}
	if !CanTransition(item.Stage, r.Stage) {
		return Lead{}, ErrInvalidTransition
	}
	if r.Stage == StageConverted && len(r.ConversionEvidence) == 0 {
		return Lead{}, ErrInvalid
	}
	before := leadState(item)
	item.Stage = r.Stage
	item.Version++
	if r.Stage == StageConverted {
		item.ConvertedAt = &now
	}
	if r.Stage == StageClosedLost || r.Stage == StageDisqualified {
		item.ClosedAt = &now
	}
	item.UpdatedAt = now
	s.leads[key(w, id)] = item
	s.events[key(w, id)] = append(s.events[key(w, id)], Event{ID: fmt.Sprintf("event_%d", now.UnixNano()), LeadID: id, ActorUserID: user, EventType: "stage_changed", BeforeState: before, AfterState: map[string]any{"stage": r.Stage, "conversionEvidence": r.ConversionEvidence}, OccurredAt: now})
	return item, nil
}
func (s *MemoryStore) AddContact(_ context.Context, w, user, id string, input ContactInput, _ []byte, _ string, now time.Time) (ContactPoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.leads[key(w, id)]; !ok {
		return ContactPoint{}, ErrNotFound
	}
	contact := ContactPoint{ID: fmt.Sprintf("contact_%d", now.UnixNano()), Kind: input.Kind, MaskedValue: input.MaskedValue, ConsentStatus: input.ConsentStatus, ContactStatus: input.ContactStatus, PermittedChannels: input.PermittedChannels, PermittedPurposes: input.PermittedPurposes, ConsentEvidence: input.ConsentEvidence, ConsentExpiresAt: input.ConsentExpiresAt, Version: 1}
	s.contacts[key(w, id)] = append(s.contacts[key(w, id)], contact)
	s.events[key(w, id)] = append(s.events[key(w, id)], Event{ID: fmt.Sprintf("event_%d", now.UnixNano()), LeadID: id, ActorUserID: user, EventType: "contact_added", AfterState: map[string]any{"kind": input.Kind, "maskedValue": input.MaskedValue}, OccurredAt: now})
	return contact, nil
}
func (s *MemoryStore) AddFollowUp(_ context.Context, w, user, id string, input FollowUpInput, now time.Time) (FollowUp, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.leads[key(w, id)]; !ok {
		return FollowUp{}, ErrNotFound
	}
	replayKey := key(w, user, input.IdempotencyKey)
	if item, ok := s.followupKeys[replayKey]; ok {
		return item, nil
	}
	item := FollowUp{ID: fmt.Sprintf("follow_%d", now.UnixNano()), LeadID: id, OwnerUserID: input.OwnerUserID, FollowUpType: input.FollowUpType, Status: "pending", DueAt: input.DueAt, Note: input.Note, Version: 1, CreatedAt: now}
	s.followups[key(w, id)] = append(s.followups[key(w, id)], item)
	s.followupKeys[replayKey] = item
	s.events[key(w, id)] = append(s.events[key(w, id)], Event{ID: fmt.Sprintf("event_%d", now.UnixNano()), LeadID: id, ActorUserID: user, EventType: "follow_up_created", AfterState: map[string]any{"followUpType": input.FollowUpType, "dueAt": input.DueAt}, OccurredAt: now})
	return item, nil
}
func (s *MemoryStore) CompleteFollowUp(_ context.Context, w, user, followID string, version int64, outcome string, now time.Time) (FollowUp, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for leadKey, items := range s.followups {
		if !strings.HasPrefix(leadKey, w+"\x1f") {
			continue
		}
		for i := range items {
			if items[i].ID != followID {
				continue
			}
			if items[i].Version != version {
				return FollowUp{}, ErrVersionConflict
			}
			if items[i].Status != "pending" {
				return items[i], nil
			}
			items[i].Status = "completed"
			items[i].Outcome = outcome
			items[i].CompletedAt = &now
			items[i].Version++
			s.followups[leadKey] = items
			leadID := strings.SplitN(leadKey, "\x1f", 2)[1]
			s.events[key(w, leadID)] = append(s.events[key(w, leadID)], Event{ID: fmt.Sprintf("event_%d", now.UnixNano()), LeadID: leadID, ActorUserID: user, EventType: "follow_up_completed", AfterState: map[string]any{"followUpId": followID, "outcome": outcome}, OccurredAt: now})
			return items[i], nil
		}
	}
	return FollowUp{}, ErrNotFound
}
func key(v ...string) string {
	return strings.Join(v, "\x1f")
}
func (s *MemoryStore) CreateSourceEvent(_ context.Context, w, user string, input SourceEventInput, now time.Time) (SourceEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := key(w, input.EventType, input.SourceKey)
	if item, ok := s.sourceEvents[k]; ok {
		if item.RequestHash != sourceEventRequestHash(input) {
			return SourceEvent{}, ErrIdempotencyConflict
		}
		item.Replayed = true
		return item, nil
	}
	item := SourceEvent{
		ID:             fmt.Sprintf("lse_%d", now.UnixNano()),
		WorkspaceID:    w,
		EventType:      input.EventType,
		SourceKey:      input.SourceKey,
		PlatformID:     input.PlatformID,
		MediaAccountID: input.MediaAccountID,
		ContentID:      input.ContentID,
		PublishJobID:   input.PublishJobID,
		CampaignID:     input.CampaignID,
		OccurredAt:     input.OccurredAt,
		ConsentStatus:  input.ConsentStatus,
		Payload:        sanitize(input.Payload),
		RequestHash:    sourceEventRequestHash(input),
	}
	s.sourceEvents[k] = item
	return item, nil
}
func (s *MemoryStore) GetSourceEvent(_ context.Context, w, id string) (SourceEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range s.sourceEvents {
		if item.WorkspaceID == w && item.ID == id {
			return item, nil
		}
	}
	return SourceEvent{}, ErrNotFound
}
func leadState(v Lead) map[string]any {
	return map[string]any{"stage": v.Stage, "ownerUserId": v.OwnerUserID, "version": v.Version}
}
