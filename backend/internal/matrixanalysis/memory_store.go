package matrixanalysis

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"sync"
	"time"
)

type MemoryStore struct {
	mu          sync.Mutex
	input       Input
	definitions map[string]ReportDefinition
	snapshots   map[string]ReportSnapshot
	requests    map[string]string
}

func NewMemoryStore(input Input) *MemoryStore {
	return &MemoryStore{input: input, definitions: map[string]ReportDefinition{}, snapshots: map[string]ReportSnapshot{}, requests: map[string]string{}}
}

func (s *MemoryStore) SetInput(input Input) { s.mu.Lock(); s.input = input; s.mu.Unlock() }

func (s *MemoryStore) Analyze(_ context.Context, query Query) (Result, error) {
	if err := ValidateQuery(query); err != nil {
		return Result{}, err
	}
	s.mu.Lock()
	input := s.input
	s.mu.Unlock()
	if err := validateInputFilters(input, query); err != nil {
		return Result{}, err
	}
	return Build(input, query), nil
}

func (s *MemoryStore) ListDefinitions(_ context.Context, workspaceID string) ([]ReportDefinition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := []ReportDefinition{}
	for _, item := range s.definitions {
		if item.WorkspaceID == workspaceID {
			items = append(items, cloneDefinition(item))
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].UpdatedAt.After(items[j].UpdatedAt) })
	return items, nil
}

func (s *MemoryStore) CreateDefinition(_ context.Context, item ReportDefinition) (ReportDefinition, error) {
	if err := ValidateDefinition(item); err != nil {
		return ReportDefinition{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	item = cloneDefinition(item)
	s.definitions[item.ID] = item
	return cloneDefinition(item), nil
}

func (s *MemoryStore) ArchiveDefinition(_ context.Context, workspaceID, definitionID string, version int64, now time.Time) (ReportDefinition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.definitions[definitionID]
	if !ok || item.WorkspaceID != workspaceID {
		return ReportDefinition{}, ErrDefinitionNotFound
	}
	if item.Version != version {
		return ReportDefinition{}, ErrVersionConflict
	}
	if item.Status == "archived" {
		return cloneDefinition(item), nil
	}
	item.Status, item.Version, item.UpdatedAt = "archived", item.Version+1, now
	s.definitions[item.ID] = item
	return cloneDefinition(item), nil
}

func (s *MemoryStore) ListSnapshots(_ context.Context, workspaceID, definitionID string) ([]ReportSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := []ReportSnapshot{}
	for _, item := range s.snapshots {
		if item.WorkspaceID == workspaceID && (definitionID == "" || item.DefinitionID == definitionID) {
			items = append(items, cloneSnapshot(item))
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	return items, nil
}

func (s *MemoryStore) GenerateSnapshot(_ context.Context, command SnapshotCommand) (ReportSnapshot, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	definition, ok := s.definitions[command.DefinitionID]
	if !ok || definition.WorkspaceID != command.WorkspaceID {
		return ReportSnapshot{}, false, ErrDefinitionNotFound
	}
	hash := snapshotHash(definition, command)
	requestKey := command.WorkspaceID + ":" + command.DefinitionID + ":" + command.IdempotencyKey
	if existingHash, found := s.requests[requestKey]; found {
		if existingHash != hash {
			return ReportSnapshot{}, false, ErrIdempotencyConflict
		}
		for _, snapshot := range s.snapshots {
			if snapshot.WorkspaceID == command.WorkspaceID && snapshot.DefinitionID == command.DefinitionID && snapshot.IdempotencyKey == command.IdempotencyKey {
				return cloneSnapshot(snapshot), true, nil
			}
		}
	}
	query := queryFromDefinition(definition, command)
	if err := ValidateQuery(query); err != nil {
		return ReportSnapshot{}, false, err
	}
	if err := validateInputFilters(s.input, query); err != nil {
		return ReportSnapshot{}, false, err
	}
	analysis := Build(s.input, query)
	snapshot := ReportSnapshot{ID: newID("mrs"), WorkspaceID: command.WorkspaceID, DefinitionID: definition.ID, DefinitionVersion: definition.Version,
		IdempotencyKey: command.IdempotencyKey, RequestHash: hash, From: command.From, To: command.To, EvaluatedAt: command.EvaluatedAt,
		SchemaVersion: SchemaVersion, DefinitionSnapshot: definition, AnalysisSnapshot: analysis, EvidenceIDs: append([]string{}, analysis.EvidenceIDs...), CreatedByUserID: command.UserID, CreatedAt: command.EvaluatedAt}
	s.snapshots[snapshot.ID], s.requests[requestKey] = cloneSnapshot(snapshot), hash
	return cloneSnapshot(snapshot), false, nil
}

func queryFromDefinition(definition ReportDefinition, command SnapshotCommand) Query {
	return Query{WorkspaceID: command.WorkspaceID, From: command.From, To: command.To, EvaluatedAt: command.EvaluatedAt,
		PlatformID: stringFilter(definition.Filters, "platformId"), MediaAccountID: stringFilter(definition.Filters, "accountId"),
		Group: stringFilter(definition.Filters, "group"), Role: stringFilter(definition.Filters, "role"), Region: stringFilter(definition.Filters, "region"), OwnerID: stringFilter(definition.Filters, "ownerId")}
}

func snapshotHash(definition ReportDefinition, command SnapshotCommand) string {
	payload, _ := json.Marshal(struct {
		DefinitionID string
		Version      int64
		From, To     time.Time
		Filters      map[string]any
	}{definition.ID, definition.Version, command.From.UTC(), command.To.UTC(), definition.Filters})
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}

func stringFilter(filters map[string]any, key string) string {
	value, _ := filters[key].(string)
	return value
}

func cloneDefinition(item ReportDefinition) ReportDefinition {
	raw, _ := json.Marshal(item)
	var cloned ReportDefinition
	_ = json.Unmarshal(raw, &cloned)
	return cloned
}

func cloneSnapshot(item ReportSnapshot) ReportSnapshot {
	raw, _ := json.Marshal(item)
	var cloned ReportSnapshot
	_ = json.Unmarshal(raw, &cloned)
	return cloned
}

func newID(prefix string) string {
	var suffix [12]byte
	if _, err := rand.Read(suffix[:]); err == nil {
		return prefix + "_" + hex.EncodeToString(suffix[:])
	}
	return prefix + "_" + time.Now().UTC().Format("20060102150405.000000000")
}

func validateInputFilters(input Input, query Query) error {
	accountFound, platformFound := query.MediaAccountID == "", query.PlatformID == ""
	selectedAccounts := map[string]struct{}{}
	for _, account := range input.Accounts {
		if account.WorkspaceID != query.WorkspaceID {
			continue
		}
		if account.ID == query.MediaAccountID {
			accountFound = true
		}
		if account.PlatformID == query.PlatformID {
			platformFound = true
		}
		if (query.MediaAccountID == "" || account.ID == query.MediaAccountID) && (query.PlatformID == "" || account.PlatformID == query.PlatformID) {
			selectedAccounts[account.ID] = struct{}{}
		}
	}
	if !accountFound || !platformFound {
		return ErrFilterNotFound
	}
	if query.Group == "" && query.Role == "" && query.Region == "" && query.OwnerID == "" {
		return nil
	}
	for _, assignment := range input.Assignments {
		if assignment.WorkspaceID != query.WorkspaceID {
			continue
		}
		if _, ok := selectedAccounts[assignment.MediaAccountID]; !ok {
			continue
		}
		if assignment.EffectiveFrom.After(query.To) || assignment.EffectiveTo != nil && !assignment.EffectiveTo.After(query.From) {
			continue
		}
		if matchesAssignmentFilter(query, assignment) {
			return nil
		}
	}
	return ErrFilterNotFound
}
