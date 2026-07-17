package matrixalerts

import (
	"context"
	"sync"
	"testing"
	"time"

	"geopress/backend/internal/model"
)

type workerTestStore struct {
	mu      sync.Mutex
	applied int
}

func (s *workerTestStore) LoadEvaluationInput(context.Context) (EvaluationInput, error) {
	return EvaluationInput{Platforms: map[string]PlatformEvidence{}, Snapshots: map[string][]model.MediaAccountMetricSnapshot{}, SyncJobs: map[string][]model.MediaAccountSyncJob{}, PublishRuns: map[string][]model.PublishJobRun{}, RuleStates: map[string]RuleState{}}, nil
}
func (s *workerTestStore) ApplyDecisions(context.Context, []Decision, time.Time) error {
	s.mu.Lock()
	s.applied++
	s.mu.Unlock()
	return nil
}

func TestWorkerHonorsCancellation(t *testing.T) {
	store := &workerTestStore{}
	worker := NewWorker(store)
	worker.pollInterval = time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { worker.Run(ctx); close(done) }()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		store.mu.Lock()
		applied := store.applied
		store.mu.Unlock()
		if applied > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
}
