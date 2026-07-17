package app

import (
	"context"
	"testing"
	"time"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/database"
	"geopress/backend/internal/http/handler"
	"geopress/backend/internal/matrixalerts"
	"geopress/backend/internal/mediasync"
	"geopress/backend/internal/model"

	"github.com/gin-gonic/gin"
)

type noWorkSyncStore struct{}

func (noWorkSyncStore) ClaimMediaAccountSyncJob(context.Context, string, time.Time, time.Duration) (model.MediaAccountSyncJob, bool, error) {
	return model.MediaAccountSyncJob{}, false, nil
}
func (noWorkSyncStore) RenewMediaAccountSyncJobLease(context.Context, string, string, time.Time, time.Duration) error {
	return nil
}
func (noWorkSyncStore) FinishMediaAccountSyncJob(context.Context, model.MediaAccountSyncJob, database.MediaAccountSyncOutcome, bool, time.Time) error {
	return nil
}

type noWorkSyncExecutor struct{}

func (noWorkSyncExecutor) Execute(context.Context, model.MediaAccountSyncJob) error { return nil }

func TestRuntimeShutdownCancelsProcessWorkers(t *testing.T) {
	workspaceHandler := handler.NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{Provider: ai.ProviderMock}))
	runtime := &Runtime{
		router:      gin.New(),
		worker:      mediasync.NewWorker(noWorkSyncStore{}, noWorkSyncExecutor{}, "runtime-test"),
		alertWorker: matrixalerts.NewWorker(matrixalerts.NewMemoryStore()),
		handler:     workspaceHandler,
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runtime.Run(ctx, "127.0.0.1:0") }()
	time.Sleep(10 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runtime shutdown: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("runtime did not stop after API context cancellation")
	}
}
