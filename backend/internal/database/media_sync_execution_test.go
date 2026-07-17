package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestMediaAccountSyncExecutionPostgres(t *testing.T) {
	databaseURL := os.Getenv("GEOPRESS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("GEOPRESS_TEST_DATABASE_URL is not configured")
	}
	db, err := Open(databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("sync_exec_%d", time.Now().UnixNano())
	workspaceID, platformID := "wks_"+suffix, "plt_"+suffix
	if _, err = db.SQL().ExecContext(ctx, `INSERT INTO workspaces (id, name, type) VALUES ($1, 'Sync Test', 'personal')`, workspaceID); err != nil {
		t.Fatalf("insert workspace: %v", err)
	}
	if _, err = db.SQL().ExecContext(ctx, `INSERT INTO media_platforms (id, name, type) VALUES ($1, 'Sync Test', 'xiaohongshu')`, platformID); err != nil {
		t.Fatalf("insert platform: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		var workspaceCount, platformCount int
		if cleanupErr := db.SQL().QueryRowContext(cleanupCtx, `SELECT count(*) FROM workspaces WHERE id = $1`, workspaceID).Scan(&workspaceCount); cleanupErr != nil {
			t.Errorf("check sync fixture workspace before cleanup: %v", cleanupErr)
		}
		if _, cleanupErr := db.SQL().ExecContext(cleanupCtx, `DELETE FROM workspaces WHERE id = $1`, workspaceID); cleanupErr != nil {
			t.Errorf("delete sync fixture workspace: %v", cleanupErr)
		}
		if _, cleanupErr := db.SQL().ExecContext(cleanupCtx, `DELETE FROM media_platforms WHERE id = $1`, platformID); cleanupErr != nil {
			t.Errorf("delete sync fixture platform: %v", cleanupErr)
		}
		if cleanupErr := db.SQL().QueryRowContext(cleanupCtx, `SELECT count(*) FROM media_platforms WHERE id = $1`, platformID).Scan(&platformCount); cleanupErr != nil || workspaceCount == 0 || platformCount != 0 {
			t.Errorf("sync fixture cleanup counts workspaceBefore=%d platformAfter=%d err=%v", workspaceCount, platformCount, cleanupErr)
		}
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("close sync fixture database: %v", closeErr)
		}
	})
	insertAccount := func(id string) {
		if _, insertErr := db.SQL().ExecContext(ctx, `INSERT INTO media_accounts (id, workspace_id, platform_id, name, status, credentials) VALUES ($1, $2, $3, $1, 'connected', '{"marker":"original"}'::jsonb)`, id, workspaceID, platformID); insertErr != nil {
			t.Fatalf("insert account %s: %v", id, insertErr)
		}
	}
	enqueue := func(id, accountID, key string, requestedAt time.Time, maxAttempts int) model.MediaAccountSyncJob {
		result, enqueueErr := db.EnqueueMediaAccountSyncJob(ctx, model.MediaAccountSyncJob{
			ID: id, WorkspaceID: workspaceID, MediaAccountID: accountID, PlatformID: platformID,
			SyncType: "metrics", IdempotencyKey: key, RequestPayload: map[string]any{"source": key},
			RequestedAt: requestedAt, MaxAttempts: maxAttempts,
		})
		if enqueueErr != nil {
			t.Fatalf("enqueue %s: %v", id, enqueueErr)
		}
		return result.Job
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	account1, account2 := "acc1_"+suffix, "acc2_"+suffix
	insertAccount(account1)
	insertAccount(account2)
	job1 := enqueue("job1_"+suffix, account1, "key1", now.Add(-3*time.Second), 3)
	replay, enqueueErr := db.EnqueueMediaAccountSyncJob(ctx, model.MediaAccountSyncJob{ID: "job1-replay_" + suffix, WorkspaceID: workspaceID, MediaAccountID: account1, PlatformID: platformID, SyncType: "metrics", IdempotencyKey: "key1", RequestPayload: map[string]any{"source": "key1"}, RequestedAt: now})
	if enqueueErr != nil || !replay.Reused || replay.Job.ID != job1.ID {
		t.Fatalf("same request should reuse job=%#v err=%v", replay, enqueueErr)
	}
	if _, enqueueErr = db.EnqueueMediaAccountSyncJob(ctx, model.MediaAccountSyncJob{ID: "job1-conflict_" + suffix, WorkspaceID: workspaceID, MediaAccountID: account1, PlatformID: platformID, SyncType: "metrics", IdempotencyKey: "key1", RequestPayload: map[string]any{"source": "different"}, RequestedAt: now}); !errors.Is(enqueueErr, ErrMediaAccountSyncJobConflict) {
		t.Fatalf("different request hash error=%v, want conflict", enqueueErr)
	}
	_ = enqueue("job2_"+suffix, account1, "key2", now.Add(-2*time.Second), 3)
	_ = enqueue("job3_"+suffix, account2, "key3", now.Add(-time.Second), 3)

	db2, err := Open(databaseURL)
	if err != nil {
		t.Fatalf("open second test database connection: %v", err)
	}
	t.Cleanup(func() { _ = db2.Close() })
	type claimResult struct {
		job   model.MediaAccountSyncJob
		found bool
		err   error
	}
	claims := make(chan claimResult, 2)
	go func() {
		job, found, claimErr := db.ClaimMediaAccountSyncJob(ctx, "worker-a", now, time.Minute)
		claims <- claimResult{job: job, found: found, err: claimErr}
	}()
	go func() {
		job, found, claimErr := db2.ClaimMediaAccountSyncJob(ctx, "worker-b", now, time.Minute)
		claims <- claimResult{job: job, found: found, err: claimErr}
	}()
	first, second := <-claims, <-claims
	if first.err != nil || second.err != nil || !first.found || !second.found {
		t.Fatalf("concurrent claims first=%#v second=%#v", first, second)
	}
	claim1, claim2 := first.job, second.job
	if claim1.MediaAccountID == account2 {
		claim1, claim2 = claim2, claim1
	}
	if claim1.ID != job1.ID || claim1.MediaAccountID != account1 || claim2.MediaAccountID != account2 {
		t.Fatalf("concurrent claim assignment claim1=%#v claim2=%#v", claim1, claim2)
	}
	_, found, err := db.ClaimMediaAccountSyncJob(ctx, "worker-c", now, time.Minute)
	if err != nil || found {
		t.Fatalf("same-account exclusion after concurrent claims found=%v err=%v", found, err)
	}
	if err = db.RenewMediaAccountSyncJobLease(ctx, claim1.ID, "stale-token", now, time.Minute); !errors.Is(err, ErrMediaAccountSyncLeaseLost) {
		t.Fatalf("stale renew error=%v, want lease lost", err)
	}
	if err = db.FinishMediaAccountSyncJob(ctx, claim1, MediaAccountSyncOutcome{Status: "completed", Summary: map[string]any{"ok": true}}, false, now); err != nil {
		t.Fatalf("complete first claim: %v", err)
	}

	claim3, found, err := db.ClaimMediaAccountSyncJob(ctx, "worker-c", now, time.Millisecond)
	if err != nil || !found || claim3.MediaAccountID != account1 {
		t.Fatalf("second same-account job claim found=%v err=%v job=%#v", found, err, claim3)
	}
	if _, err = db.SQL().ExecContext(ctx, `UPDATE media_account_sync_jobs SET lease_token = 'replacement-token' WHERE id = $1`, claim3.ID); err != nil {
		t.Fatal(err)
	}
	changedName := "stale write"
	err = db.CompleteMediaAccountSyncAccount(ctx, claim3, MediaAccountSyncAccountPatch{Name: &changedName}, nil, nil, now)
	if !errors.Is(err, ErrMediaAccountSyncLeaseLost) {
		t.Fatalf("stale completion error=%v, want lease lost", err)
	}
	var currentName string
	if err = db.SQL().QueryRowContext(ctx, `SELECT name FROM media_accounts WHERE id = $1`, account1).Scan(&currentName); err != nil || currentName == changedName {
		t.Fatalf("stale worker changed account name=%q err=%v", currentName, err)
	}

	account3 := "acc3_" + suffix
	insertAccount(account3)
	_ = enqueue("job4_"+suffix, account3, "key4", now.Add(2*time.Second), 1)
	claim4, found, err := db.ClaimMediaAccountSyncJob(ctx, "worker-d", now.Add(3*time.Second), time.Minute)
	if err != nil || !found || claim4.MediaAccountID != account3 {
		t.Fatalf("retry job claim found=%v err=%v job=%#v", found, err, claim4)
	}
	if err = db.FinishMediaAccountSyncJob(ctx, claim4, MediaAccountSyncOutcome{ErrorCode: "network", ErrorMessage: "temporary"}, true, now.Add(3*time.Second)); err != nil {
		t.Fatal(err)
	}
	loaded, found, err := db.GetMediaAccountSyncJob(ctx, claim4.ID)
	if err != nil || !found || loaded.Status != "failed" || len(loaded.AttemptHistory) != 1 {
		t.Fatalf("retry exhaustion job found=%v err=%v job=%#v", found, err, loaded)
	}

	account4 := "acc4_" + suffix
	insertAccount(account4)
	_ = enqueue("job5_"+suffix, account4, "key5", now.Add(4*time.Second), 3)
	claim5, found, err := db.ClaimMediaAccountSyncJob(ctx, "worker-e", now.Add(5*time.Second), time.Millisecond)
	if err != nil || !found || claim5.MediaAccountID != account4 {
		t.Fatalf("lease expiry job claim found=%v err=%v job=%#v", found, err, claim5)
	}
	reclaimed, found, err := db.ClaimMediaAccountSyncJob(ctx, "worker-f", now.Add(6*time.Second), time.Minute)
	if err != nil || !found || reclaimed.ID != claim5.ID || reclaimed.LeaseToken == claim5.LeaseToken {
		t.Fatalf("expired lease was not reclaimed found=%v err=%v job=%#v", found, err, reclaimed)
	}

	if _, err = db.SQL().ExecContext(ctx, `UPDATE media_accounts SET credentials = '{"marker":"concurrent"}'::jsonb WHERE id = $1`, account4); err != nil {
		t.Fatal(err)
	}
	newName := "collector name"
	if err = db.CompleteMediaAccountSyncAccount(ctx, reclaimed, MediaAccountSyncAccountPatch{Name: &newName}, nil, map[string]any{"ok": true}, now.Add(6*time.Second)); err != nil {
		t.Fatalf("complete reclaimed job: %v", err)
	}
	var credentials string
	if err = db.SQL().QueryRowContext(ctx, `SELECT name, credentials::text FROM media_accounts WHERE id = $1`, account4).Scan(&currentName, &credentials); err != nil || currentName != newName || credentials == "" || credentials == "{}" {
		t.Fatalf("field patch lost concurrent account edit name=%q credentials=%q err=%v", currentName, credentials, err)
	}

	// Content reconciliation persists delayed publish risk together with the
	// fenced sync completion, including the publish job/result and account lock.
	account5 := "acc5_" + suffix
	insertAccount(account5)
	contentRiskID, publishRiskJobID := "content_risk_"+suffix, "publish_risk_"+suffix
	if _, err = db.SQL().ExecContext(ctx, `
		INSERT INTO contents (id, workspace_id, title, status, author_name, source)
		VALUES ($1, $2, 'Risk content', 'published', 'sync-test', 'test')
	`, contentRiskID, workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.SQL().ExecContext(ctx, `
		INSERT INTO publish_jobs (id, workspace_id, content_id, media_account_id, status, scheduled_at, idempotency_key, attribution_metadata)
		VALUES ($1, $2, $3, $4, 'succeeded', $5, $1, '{}'::jsonb)
	`, publishRiskJobID, workspaceID, contentRiskID, account5, now); err != nil {
		t.Fatal(err)
	}
	if _, err = db.SQL().ExecContext(ctx, `
		INSERT INTO publish_results (id, workspace_id, job_id, media_account_id, status, external_id, response)
		VALUES ($1, $2, $3, $4, 'succeeded', 'external-risk', '{}'::jsonb)
	`, "result_risk_"+suffix, workspaceID, publishRiskJobID, account5); err != nil {
		t.Fatal(err)
	}
	riskJob := enqueue("job-risk_"+suffix, account5, "key-risk", now.Add(7*time.Second), 3)
	if _, err = db.SQL().ExecContext(ctx, `UPDATE media_account_sync_jobs SET sync_type = 'content_metrics', request_payload = jsonb_build_object('publishJobId', $2::text) WHERE id = $1`, riskJob.ID, publishRiskJobID); err != nil {
		t.Fatal(err)
	}
	riskJob.SyncType = "content_metrics"
	riskJob.RequestPayload = map[string]any{"publishJobId": publishRiskJobID}
	riskClaim, found, err := db.ClaimMediaAccountSyncJob(ctx, "worker-risk", now.Add(8*time.Second), time.Minute)
	if err != nil || !found || riskClaim.ID != riskJob.ID {
		t.Fatalf("risk job claim found=%v err=%v job=%#v", found, err, riskClaim)
	}
	riskClaim.RequestPayload = map[string]any{"publishJobId": publishRiskJobID}
	riskSummary := map[string]any{"riskObservation": map[string]any{
		"status": "restricted", "statusText": "限制发布", "observedAt": now.Format(time.RFC3339Nano),
	}}
	metric := model.ContentMetric{
		ID: "metric-risk_" + suffix, WorkspaceID: workspaceID, ContentID: contentRiskID,
		PublishJobID: publishRiskJobID, MediaAccountID: account5, PlatformID: platformID,
		ExternalContentID: "external-risk", MetricDate: now.Format("2006-01-02"), CapturedAt: now,
	}
	if err = db.CompleteMediaAccountSyncContent(ctx, riskClaim, metric, riskSummary, now.Add(9*time.Second)); err != nil {
		t.Fatalf("complete risk content sync: %v", err)
	}
	var jobRiskStatus, resultRiskStatus, accountHealth, accountRisk string
	if err = db.SQL().QueryRowContext(ctx, `SELECT attribution_metadata->'riskObservation'->>'status' FROM publish_jobs WHERE id = $1`, publishRiskJobID).Scan(&jobRiskStatus); err != nil {
		t.Fatal(err)
	}
	if err = db.SQL().QueryRowContext(ctx, `SELECT response->'riskObservation'->>'status' FROM publish_results WHERE job_id = $1`, publishRiskJobID).Scan(&resultRiskStatus); err != nil {
		t.Fatal(err)
	}
	if err = db.SQL().QueryRowContext(ctx, `SELECT health_status, credentials->>'publishRiskStatus' FROM media_accounts WHERE id = $1`, account5).Scan(&accountHealth, &accountRisk); err != nil {
		t.Fatal(err)
	}
	if jobRiskStatus != "restricted" || resultRiskStatus != "restricted" || accountHealth != "restricted" || accountRisk != "restricted" {
		t.Fatalf("content risk was not atomically persisted job=%q result=%q health=%q accountRisk=%q", jobRiskStatus, resultRiskStatus, accountHealth, accountRisk)
	}

	pendingPublishJobID := "publish_pending_" + suffix
	if _, err = db.SQL().ExecContext(ctx, `
		INSERT INTO publish_jobs (id, workspace_id, content_id, media_account_id, status, scheduled_at, idempotency_key, attribution_metadata)
		VALUES ($1, $2, $3, $4, 'succeeded', $5, $1, '{}'::jsonb)
	`, pendingPublishJobID, workspaceID, contentRiskID, account5, now); err != nil {
		t.Fatal(err)
	}
	if _, err = db.SQL().ExecContext(ctx, `
		INSERT INTO publish_results (id, workspace_id, job_id, media_account_id, status, response)
		VALUES ($1, $2, $3, $4, 'succeeded', '{}'::jsonb)
	`, "result_pending_"+suffix, workspaceID, pendingPublishJobID, account5); err != nil {
		t.Fatal(err)
	}
	pendingJob := enqueue("job-pending_"+suffix, account5, "key-pending", now.Add(10*time.Second), 3)
	if _, err = db.SQL().ExecContext(ctx, `UPDATE media_account_sync_jobs SET sync_type = 'content_metrics', request_payload = jsonb_build_object('publishJobId', $2::text) WHERE id = $1`, pendingJob.ID, pendingPublishJobID); err != nil {
		t.Fatal(err)
	}
	pendingClaim, found, err := db.ClaimMediaAccountSyncJob(ctx, "worker-pending", now.Add(11*time.Second), time.Minute)
	if err != nil || !found {
		t.Fatalf("pending risk job claim found=%v err=%v", found, err)
	}
	pendingSummary := map[string]any{"riskObservation": map[string]any{
		"status": "pending", "reason": "content_reconciliation_pending", "observedAt": now.Format(time.RFC3339Nano),
	}}
	if err = db.FinishMediaAccountSyncJob(ctx, pendingClaim, MediaAccountSyncOutcome{Status: "pending_reconcile", Summary: pendingSummary}, false, now.Add(12*time.Second)); err != nil {
		t.Fatalf("finish pending risk sync: %v", err)
	}
	if err = db.SQL().QueryRowContext(ctx, `SELECT attribution_metadata->'riskObservation'->>'status' FROM publish_jobs WHERE id = $1`, pendingPublishJobID).Scan(&jobRiskStatus); err != nil {
		t.Fatal(err)
	}
	if err = db.SQL().QueryRowContext(ctx, `SELECT response->'riskObservation'->>'status' FROM publish_results WHERE job_id = $1`, pendingPublishJobID).Scan(&resultRiskStatus); err != nil {
		t.Fatal(err)
	}
	if jobRiskStatus != "pending" || resultRiskStatus != "pending" {
		t.Fatalf("pending content risk was not persisted job=%q result=%q", jobRiskStatus, resultRiskStatus)
	}
}
