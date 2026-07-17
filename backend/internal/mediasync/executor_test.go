package mediasync

import (
	"context"
	"errors"
	"testing"
	"time"

	"geopress/backend/internal/database"
	"geopress/backend/internal/model"
)

type fakeExecutionStore struct {
	item        model.MediaAccountMatrixItem
	finish      database.MediaAccountSyncOutcome
	retryable   bool
	completed   bool
	contentDone bool
}

func (s *fakeExecutionStore) GetMediaAccountMatrixItem(context.Context, string, string) (model.MediaAccountMatrixItem, bool, error) {
	return s.item, true, nil
}
func (s *fakeExecutionStore) GetPublishJobForMetrics(context.Context, string, string) (model.PublishJob, bool, error) {
	return model.PublishJob{}, false, nil
}
func (s *fakeExecutionStore) GetContentForMetrics(context.Context, string, string) (model.Content, bool, error) {
	return model.Content{}, false, nil
}
func (s *fakeExecutionStore) CompleteMediaAccountSyncAccount(context.Context, model.MediaAccountSyncJob, database.MediaAccountSyncAccountPatch, *model.MediaAccountMetricSnapshot, map[string]any, time.Time) error {
	s.completed = true
	return nil
}
func (s *fakeExecutionStore) CompleteMediaAccountSyncContent(context.Context, model.MediaAccountSyncJob, model.ContentMetric, map[string]any, time.Time) error {
	s.contentDone = true
	return nil
}
func (s *fakeExecutionStore) FinishMediaAccountSyncJob(_ context.Context, _ model.MediaAccountSyncJob, outcome database.MediaAccountSyncOutcome, retryable bool, _ time.Time) error {
	s.finish, s.retryable = outcome, retryable
	return nil
}

type fakeConnector struct {
	platform string
	cap      Capability
	err      error
}

func (c fakeConnector) PlatformType() string     { return c.platform }
func (c fakeConnector) Capabilities() Capability { return c.cap }
func (c fakeConnector) CollectAccount(context.Context, CollectRequest) (AccountObservation, error) {
	return AccountObservation{Patch: AccountPatch{Status: stringPtr("connected")}}, c.err
}
func (c fakeConnector) CollectContent(context.Context, CollectRequest) (ContentObservation, error) {
	return ContentObservation{}, c.err
}

func testSyncJob() model.MediaAccountSyncJob {
	return model.MediaAccountSyncJob{ID: "job", WorkspaceID: "wks", MediaAccountID: "acc", PlatformID: "plt", SyncType: "metrics", Status: "running", RequestedAt: time.Now().UTC(), LeaseToken: "token", AttemptCount: 1, MaxAttempts: 3}
}

func TestExecutorSuccessRetryAndUnsupported(t *testing.T) {
	account := model.MediaAccount{ID: "acc", WorkspaceID: "wks", PlatformID: "plt", Name: "account"}
	platform := model.MediaPlatform{ID: "plt", Type: "test"}
	for _, test := range []struct {
		name      string
		connector Connector
		wantDone  bool
		wantCode  string
		wantRetry bool
	}{
		{name: "success", connector: fakeConnector{platform: "test", cap: Capability{Metrics: true}}, wantDone: true},
		{name: "retry", connector: fakeConnector{platform: "test", cap: Capability{Metrics: true}, err: errors.New("network timeout")}, wantCode: "collector_transient", wantRetry: true},
		{name: "unsupported", connector: fakeConnector{platform: "other", cap: Capability{}}, wantCode: "sync_unsupported"},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &fakeExecutionStore{item: model.MediaAccountMatrixItem{Account: account, Platform: platform}}
			if test.name == "unsupported" {
				store.item.Platform.Type = "other"
			}
			executor := NewExecutor(store, NewRegistry(test.connector))
			err := executor.Execute(context.Background(), testSyncJob())
			if err != nil {
				t.Fatalf("execute returned error: %v", err)
			}
			if store.completed != test.wantDone || store.retryable != test.wantRetry || (test.wantCode != "" && store.finish.ErrorCode != test.wantCode) {
				t.Fatalf("unexpected outcome: done=%v retry=%v finish=%#v", store.completed, store.retryable, store.finish)
			}
		})
	}
}
