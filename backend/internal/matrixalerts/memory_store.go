package matrixalerts

import (
	"context"
	"sort"
	"sync"
	"time"

	"geopress/backend/internal/model"
)

type MemoryStore struct {
	mu       sync.Mutex
	alerts   map[string]Alert
	states   map[string]RuleState
	events   []Event
	members  map[string]struct{}
	evidence EvaluationInput
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{alerts: map[string]Alert{}, states: map[string]RuleState{}, events: []Event{}, members: map[string]struct{}{},
		evidence: EvaluationInput{Platforms: map[string]PlatformEvidence{}, Snapshots: map[string][]model.MediaAccountMetricSnapshot{}, SyncJobs: map[string][]model.MediaAccountSyncJob{}, PublishRuns: map[string][]model.PublishJobRun{}, RuleStates: map[string]RuleState{}}}
}

func (s *MemoryStore) SetEvaluationInput(input EvaluationInput) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evidence = input
}

func (s *MemoryStore) AddMember(workspaceID, userID string) {
	s.mu.Lock()
	s.members[workspaceID+":"+userID] = struct{}{}
	s.mu.Unlock()
}

func (s *MemoryStore) LoadEvaluationInput(context.Context) (EvaluationInput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	input := s.evidence
	input.RuleStates = make(map[string]RuleState, len(s.states))
	for key, state := range s.states {
		input.RuleStates[key] = state
	}
	return input, nil
}

func (s *MemoryStore) ApplyDecisions(_ context.Context, decisions []Decision, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, decision := range decisions {
		state := decision.RuleState
		key := RuleStateKey(state.WorkspaceID, state.RuleType, state.ResourceType, state.ResourceID)
		if current, ok := s.states[key]; ok {
			state.Version = current.Version + 1
		} else if state.Version < 1 {
			state.Version = 1
		}
		s.states[key] = state

		var existing *Alert
		var alertKey string
		for key, alert := range s.alerts {
			if alert.WorkspaceID == decision.WorkspaceID && alert.DedupeKey == decision.DedupeKey {
				copy := alert
				existing, alertKey = &copy, key
				break
			}
		}
		result := ApplyDecision(existing, decision, now)
		if result.Alert.ID == "" {
			continue
		}
		if result.CreateAlert {
			alertKey = result.Alert.ID
		}
		s.alerts[alertKey] = result.Alert
		if result.Changed {
			s.events = append(s.events, EventForLifecycle(result.Alert, result, now))
		}
	}
	return nil
}

func (s *MemoryStore) List(_ context.Context, workspaceID string, filter Filter) (Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := []Alert{}
	for _, alert := range s.alerts {
		if alert.WorkspaceID == workspaceID {
			items = append(items, alert)
		}
	}
	return Paginate(items, filter)
}

func (s *MemoryStore) Get(_ context.Context, workspaceID, alertID string) (Alert, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.alerts[alertID]
	if !ok || item.WorkspaceID != workspaceID {
		return Alert{}, ErrAlertNotFound
	}
	return item, nil
}

func (s *MemoryStore) Events(_ context.Context, workspaceID, alertID string) ([]Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if item, ok := s.alerts[alertID]; !ok || item.WorkspaceID != workspaceID {
		return nil, ErrAlertNotFound
	}
	items := []Event{}
	for _, event := range s.events {
		if event.WorkspaceID == workspaceID && event.AlertID == alertID {
			items = append(items, event)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	return items, nil
}

func (s *MemoryStore) Mutate(_ context.Context, command Mutation, now time.Time) (Alert, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.alerts[command.AlertID]
	if !ok || current.WorkspaceID != command.WorkspaceID {
		return Alert{}, ErrAlertNotFound
	}
	if command.ExpectedVersion != current.Version {
		return Alert{}, ErrVersionConflict
	}
	if command.Action == "assign" && command.AssigneeUserID != "" {
		if _, ok := s.members[command.WorkspaceID+":"+command.AssigneeUserID]; !ok {
			return Alert{}, ErrAssigneeNotFound
		}
	}
	next, eventType, err := ApplyOperatorMutation(current, command, now)
	if err != nil {
		return Alert{}, err
	}
	if eventType == "" {
		return next, nil
	}
	s.alerts[next.ID] = next
	s.events = append(s.events, Event{ID: newID("maev"), WorkspaceID: next.WorkspaceID, AlertID: next.ID, EventType: eventType,
		FromStatus: current.Status, ToStatus: next.Status, ActorUserID: command.ActorUserID,
		Evidence: map[string]any{"assigneeUserId": next.AssigneeUserID, "note": command.Note}, CreatedAt: now})
	return next, nil
}
