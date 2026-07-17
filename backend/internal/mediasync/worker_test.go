package mediasync

import (
	"context"
	"sync"
	"testing"
	"time"

	"geopress/backend/internal/database"
	"geopress/backend/internal/model"
)

type fakeWorkerStore struct {
	mu        sync.Mutex
	claimed   bool
	renewed   bool
	job       model.MediaAccountSyncJob
	finished  chan database.MediaAccountSyncOutcome
	retryable bool
}

func (s *fakeWorkerStore) ClaimMediaAccountSyncJob(context.Context, string, time.Time, time.Duration) (model.MediaAccountSyncJob, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.claimed {
		return model.MediaAccountSyncJob{}, false, nil
	}
	s.claimed = true
	return s.job, true, nil
}
func (s *fakeWorkerStore) RenewMediaAccountSyncJobLease(context.Context, string, string, time.Time, time.Duration) error {
	s.mu.Lock()
	s.renewed = true
	s.mu.Unlock()
	return nil
}
func (s *fakeWorkerStore) FinishMediaAccountSyncJob(_ context.Context, _ model.MediaAccountSyncJob, outcome database.MediaAccountSyncOutcome, retryable bool, _ time.Time) error {
	s.retryable = retryable
	if s.finished != nil {
		s.finished <- outcome
	}
	return nil
}

type cancelingExecutor struct{ cancel context.CancelFunc }

func (e cancelingExecutor) Execute(context.Context, model.MediaAccountSyncJob) error {
	e.cancel()
	return nil
}

func TestWorkerClaimsAndStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	store := &fakeWorkerStore{job: model.MediaAccountSyncJob{ID: "job", LeaseToken: "token"}}
	worker := NewWorker(store, cancelingExecutor{cancel: cancel}, "test-worker")
	worker.pollInterval = time.Millisecond
	worker.heartbeatInterval = time.Millisecond
	done := make(chan struct{})
	go func() {
		worker.Run(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after context cancellation")
	}
	store.mu.Lock()
	claimed := store.claimed
	store.mu.Unlock()
	if !claimed {
		t.Fatal("worker did not claim a job")
	}
}

type panicExecutor struct{ cancel context.CancelFunc }

func (e panicExecutor) Execute(context.Context, model.MediaAccountSyncJob) error {
	e.cancel()
	panic("connector exploded")
}

func TestWorkerContainsExecutorPanicAndSchedulesRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan database.MediaAccountSyncOutcome, 1)
	store := &fakeWorkerStore{
		job:      model.MediaAccountSyncJob{ID: "panic-job", LeaseToken: "token", AttemptCount: 1, MaxAttempts: 3},
		finished: finished,
	}
	worker := NewWorker(store, panicExecutor{cancel: cancel}, "panic-worker")
	worker.pollInterval = time.Millisecond
	done := make(chan struct{})
	go func() {
		worker.Run(ctx)
		close(done)
	}()
	select {
	case outcome := <-finished:
		if outcome.ErrorCode != "executor_panic" {
			t.Fatalf("panic outcome code=%q", outcome.ErrorCode)
		}
		if !store.retryable {
			t.Fatal("panic outcome was not marked retryable")
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not persist panic retry outcome")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not survive executor panic")
	}
}
