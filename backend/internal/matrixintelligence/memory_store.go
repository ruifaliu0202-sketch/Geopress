package matrixintelligence

import (
	"context"
	"sort"
	"sync"
)

type MemoryStore struct {
	mu           sync.RWMutex
	watchlists   map[string]Watchlist
	targets      map[string]Target
	runs         map[string]CollectionRun
	observations map[string]Observation
	insights     map[string]Insight
	imports      map[string]string
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{watchlists: map[string]Watchlist{}, targets: map[string]Target{}, runs: map[string]CollectionRun{}, observations: map[string]Observation{}, insights: map[string]Insight{}, imports: map[string]string{}}
}

func (s *MemoryStore) ListWatchlists(_ context.Context, workspaceID string, filter WatchlistFilter) ([]Watchlist, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]Watchlist, 0)
	for _, item := range s.watchlists {
		if item.WorkspaceID == workspaceID && (filter.WatchType == "" || item.WatchType == filter.WatchType) && (filter.Status == "" || item.Status == filter.Status) {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].UpdatedAt.Equal(items[j].UpdatedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})
	if len(items) > filter.Limit {
		items = items[:filter.Limit]
	}
	return items, nil
}

func (s *MemoryStore) CreateWatchlist(_ context.Context, item Watchlist) (Watchlist, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watchlists[item.ID] = item
	return item, nil
}

func (s *MemoryStore) GetWatchlist(_ context.Context, workspaceID, id string) (Watchlist, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.watchlists[id]
	if !ok || item.WorkspaceID != workspaceID {
		return Watchlist{}, ErrNotFound
	}
	return item, nil
}

func (s *MemoryStore) CreateTarget(_ context.Context, item Target) (Target, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	watchlist, ok := s.watchlists[item.WatchlistID]
	if !ok || watchlist.WorkspaceID != item.WorkspaceID {
		return Target{}, ErrNotFound
	}
	for _, existing := range s.targets {
		if existing.WorkspaceID == item.WorkspaceID && existing.WatchlistID == item.WatchlistID && existing.ExternalReferenceHash == item.ExternalReferenceHash {
			return existing, nil
		}
	}
	s.targets[item.ID] = item
	return item, nil
}

func (s *MemoryStore) GetTarget(_ context.Context, workspaceID, id string) (Target, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.targets[id]
	if !ok || item.WorkspaceID != workspaceID {
		return Target{}, ErrNotFound
	}
	return item, nil
}

func (s *MemoryStore) ListTargets(_ context.Context, workspaceID string, filter TargetFilter) ([]Target, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]Target, 0)
	for _, item := range s.targets {
		if item.WorkspaceID == workspaceID && (filter.WatchlistID == "" || item.WatchlistID == filter.WatchlistID) && (filter.PlatformID == "" || item.PlatformID == filter.PlatformID) && (filter.Status == "" || item.Status == filter.Status) {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].UpdatedAt.Equal(items[j].UpdatedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})
	if len(items) > filter.Limit {
		items = items[:filter.Limit]
	}
	return items, nil
}

func (s *MemoryStore) Import(_ context.Context, run CollectionRun, observations []Observation) (ImportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := run.WorkspaceID + "\x00" + run.Source + "\x00" + run.IdempotencyKey
	if runID, ok := s.imports[key]; ok {
		existing := s.runs[runID]
		if existing.RequestHash != run.RequestHash {
			return ImportResult{}, ErrIdempotencyConflict
		}
		return ImportResult{Run: existing, Observations: s.runObservations(run.WorkspaceID, runID), Replayed: true}, nil
	}
	for _, item := range observations {
		target, ok := s.targets[item.TargetID]
		if !ok || target.WorkspaceID != run.WorkspaceID || target.WatchlistID != run.WatchlistID {
			return ImportResult{}, ErrNotFound
		}
		for _, existing := range s.observations {
			if existing.WorkspaceID == item.WorkspaceID && existing.TargetID == item.TargetID && existing.DedupeKey == item.DedupeKey {
				return ImportResult{}, ErrIdempotencyConflict
			}
		}
	}
	s.runs[run.ID], s.imports[key] = run, run.ID
	for _, item := range observations {
		s.observations[item.ID] = item
	}
	return ImportResult{Run: run, Observations: append([]Observation{}, observations...)}, nil
}

func (s *MemoryStore) ListRuns(_ context.Context, workspaceID string, filter RunFilter) ([]CollectionRun, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]CollectionRun, 0)
	for _, item := range s.runs {
		if item.WorkspaceID == workspaceID && (filter.WatchlistID == "" || item.WatchlistID == filter.WatchlistID) && (filter.Source == "" || item.Source == filter.Source) && (filter.Status == "" || item.Status == filter.Status) {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].FinishedAt.Equal(items[j].FinishedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].FinishedAt.After(items[j].FinishedAt)
	})
	if len(items) > filter.Limit {
		items = items[:filter.Limit]
	}
	return items, nil
}

func (s *MemoryStore) runObservations(workspaceID, runID string) []Observation {
	items := make([]Observation, 0)
	for _, item := range s.observations {
		if item.WorkspaceID == workspaceID && item.CollectionRunID == runID {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items
}

func (s *MemoryStore) ListObservations(_ context.Context, workspaceID string, filter ObservationFilter) ([]Observation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]Observation, 0)
	for _, item := range s.observations {
		if item.WorkspaceID != workspaceID || filter.WatchlistID != "" && item.WatchlistID != filter.WatchlistID || filter.TargetID != "" && item.TargetID != filter.TargetID || filter.PlatformID != "" && item.PlatformID != filter.PlatformID || filter.MetricKey != "" && item.MetricKey != filter.MetricKey {
			continue
		}
		if filter.From != nil && item.ObservedAt.Before(*filter.From) || filter.To != nil && item.ObservedAt.After(*filter.To) {
			continue
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].ObservedAt.Equal(items[j].ObservedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].ObservedAt.After(items[j].ObservedAt)
	})
	if len(items) > filter.Limit {
		items = items[:filter.Limit]
	}
	return items, nil
}

func (s *MemoryStore) GetObservation(_ context.Context, workspaceID, id string) (Observation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.observations[id]
	if !ok || item.WorkspaceID != workspaceID {
		return Observation{}, ErrNotFound
	}
	return item, nil
}

func (s *MemoryStore) CreateInsight(_ context.Context, item Insight) (Insight, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	left, leftOK := s.observations[item.LeftObservationID]
	right, rightOK := s.observations[item.RightObservationID]
	if !leftOK || !rightOK || left.WorkspaceID != item.WorkspaceID || right.WorkspaceID != item.WorkspaceID {
		return Insight{}, ErrNotFound
	}
	for _, existing := range s.insights {
		if existing.WorkspaceID == item.WorkspaceID && existing.LeftObservationID == item.LeftObservationID && existing.RightObservationID == item.RightObservationID && existing.ComparisonFingerprint == item.ComparisonFingerprint {
			return existing, nil
		}
	}
	s.insights[item.ID] = item
	return item, nil
}

func (s *MemoryStore) ListInsights(_ context.Context, workspaceID string, filter InsightFilter) ([]Insight, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]Insight, 0)
	for _, item := range s.insights {
		if item.WorkspaceID != workspaceID || filter.InsightType != "" && item.InsightType != filter.InsightType || filter.Eligible != nil && item.ComparisonEligible != *filter.Eligible {
			continue
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	if len(items) > filter.Limit {
		items = items[:filter.Limit]
	}
	return items, nil
}
