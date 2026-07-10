package database

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestVariantPublishBatchPersistenceIntegration(t *testing.T) {
	databaseURL := os.Getenv("GEOPRESS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("GEOPRESS_TEST_DATABASE_URL is not configured")
	}
	db, err := Open(databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	defer func() { _ = db.Close() }()

	ctx := context.Background()
	suffix := time.Now().UTC().Format("20060102150405.000000000")
	userID := "usr_variant_batch_" + suffix
	workspaceID := "wks_variant_batch_" + suffix
	platformID := "plt_variant_batch_" + suffix
	accountID := "acc_variant_batch_" + suffix
	contentID := "cnt_variant_batch_" + suffix
	variantID := "ctv_variant_batch_" + suffix
	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO users (id, name, email, password_hash, status) VALUES ($1, 'Batch User', $2, 'test-password-disabled', 'active')`, userID, userID+"@example.test"); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO workspaces (id, name, type) VALUES ($1, 'Batch Workspace', 'personal')`, workspaceID); err != nil {
		t.Fatalf("insert workspace: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.SQL().ExecContext(context.Background(), `DELETE FROM workspaces WHERE id = $1`, workspaceID)
		_, _ = db.SQL().ExecContext(context.Background(), `DELETE FROM media_platforms WHERE id = $1`, platformID)
		_, _ = db.SQL().ExecContext(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})
	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO media_platforms (id, name, type, supports_article) VALUES ($1, 'Batch Platform', $1, true)`, platformID); err != nil {
		t.Fatalf("insert platform: %v", err)
	}
	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO media_accounts (id, workspace_id, platform_id, name, status) VALUES ($1, $2, $3, 'Batch Account', 'connected')`, accountID, workspaceID, platformID); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO contents (id, workspace_id, title, summary, body, keywords, status, source) VALUES ($1, $2, 'Master', 'Summary', 'Body', ARRAY['batch'], 'draft', 'test')`, contentID, workspaceID); err != nil {
		t.Fatalf("insert content: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	variant := model.ContentVariant{
		ID: variantID, WorkspaceID: workspaceID, MasterContentID: contentID, PlatformID: platformID,
		PublishFormatID: "article", Title: "Variant", Summary: "Summary", Body: "Variant body", Keywords: []string{"batch"},
		Status: model.ContentVariantReady, Source: "manual_variant", CreatedAt: now, UpdatedAt: now,
	}
	if err := db.SaveContentVariant(ctx, variant); err != nil {
		t.Fatalf("save variant: %v", err)
	}

	buildFixtures := func(batchID, idempotencyKey, requestHash, scheduleID, jobID string) (model.VariantPublishBatch, model.PublishSchedule, model.PublishJob, model.ContentVariant) {
		schedule := model.PublishSchedule{
			ID: scheduleID, WorkspaceID: workspaceID, Name: "Variant schedule", ContentID: contentID,
			ContentVariantID: variantID, VariantPublishBatchID: batchID, MediaAccountID: accountID,
			Frequency: model.PublishScheduleOnce, NextRunAt: now.Add(time.Hour), Enabled: true, CreatedAt: now,
		}
		job := model.PublishJob{
			ID: jobID, WorkspaceID: workspaceID, ScheduleID: scheduleID, ContentID: contentID,
			ContentVariantID: variantID, VariantPublishBatchID: batchID, MediaAccountID: accountID,
			Status: model.PublishJobQueued, ScheduledAt: schedule.NextRunAt, AttributionMetadata: map[string]any{"contentVariantId": variantID},
		}
		outcome := model.VariantPublishBatchOutcome{
			Target: model.VariantPublishBatchTarget{VariantID: variantID, MediaAccountID: accountID, Frequency: model.PublishScheduleOnce, NextRunAt: schedule.NextRunAt},
			Status: model.VariantPublishBatchQueued, Schedule: &schedule, Job: &job,
		}
		batch := model.VariantPublishBatch{
			ID: batchID, WorkspaceID: workspaceID, UserID: userID, IdempotencyKey: idempotencyKey, RequestHash: requestHash,
			RequestSnapshot: []byte(`{"targets":[]}`), Outcomes: []model.VariantPublishBatchOutcome{outcome}, CreatedAt: now, UpdatedAt: now,
		}
		updatedVariant := variant
		updatedVariant.Status = model.ContentVariantScheduled
		updatedVariant.UpdatedAt = now
		return batch, schedule, job, updatedVariant
	}

	brokenBatch, brokenSchedule, brokenJob, brokenVariant := buildFixtures("vpb_broken_"+suffix, "key_broken_"+suffix, "hash_broken", "sch_broken_"+suffix, "job_broken_"+suffix)
	brokenSchedule.MediaAccountID = "acc_missing_" + suffix
	if _, _, _, err := db.SaveVariantPublishBatch(ctx, brokenBatch, []model.PublishSchedule{brokenSchedule}, []model.PublishJob{brokenJob}, []model.ContentVariant{brokenVariant}); err == nil {
		t.Fatal("broken batch should roll back")
	}
	if _, found, err := db.VariantPublishBatchByIdempotency(ctx, workspaceID, userID, brokenBatch.IdempotencyKey); err != nil || found {
		t.Fatalf("rolled-back batch found=%v err=%v", found, err)
	}
	var brokenScheduleCount int
	if err := db.SQL().QueryRowContext(ctx, `SELECT count(*) FROM publish_schedules WHERE id = $1`, brokenSchedule.ID).Scan(&brokenScheduleCount); err != nil || brokenScheduleCount != 0 {
		t.Fatalf("broken schedule count=%d err=%v", brokenScheduleCount, err)
	}

	batch, schedule, job, updatedVariant := buildFixtures("vpb_"+suffix, "key_"+suffix, "hash_1", "sch_"+suffix, "job_"+suffix)
	persisted, replay, conflict, err := db.SaveVariantPublishBatch(ctx, batch, []model.PublishSchedule{schedule}, []model.PublishJob{job}, []model.ContentVariant{updatedVariant})
	if err != nil || replay || conflict || persisted.ID != batch.ID {
		t.Fatalf("save batch persisted=%#v replay=%v conflict=%v err=%v", persisted, replay, conflict, err)
	}
	loaded, found, err := db.VariantPublishBatchByIdempotency(ctx, workspaceID, userID, batch.IdempotencyKey)
	if err != nil || !found || loaded.ID != batch.ID || len(loaded.Outcomes) != 1 || loaded.Outcomes[0].Job == nil || loaded.Outcomes[0].Job.ContentVariantID != variantID {
		t.Fatalf("load batch found=%v err=%v batch=%#v", found, err, loaded)
	}
	var loadedVariantID, loadedBatchID string
	if err := db.SQL().QueryRowContext(ctx, `SELECT COALESCE(content_variant_id, ''), COALESCE(variant_publish_batch_id, '') FROM publish_jobs WHERE id = $1`, job.ID).Scan(&loadedVariantID, &loadedBatchID); err != nil || loadedVariantID != variantID || loadedBatchID != batch.ID {
		t.Fatalf("job linkage variant=%q batch=%q err=%v", loadedVariantID, loadedBatchID, err)
	}
	loadedVariant, found, err := db.ContentVariantByID(ctx, workspaceID, variantID)
	if err != nil || !found || loadedVariant.Status != model.ContentVariantScheduled {
		t.Fatalf("scheduled variant found=%v err=%v variant=%#v", found, err, loadedVariant)
	}

	replayBatch, replaySchedule, replayJob, replayVariant := buildFixtures("vpb_replay_"+suffix, batch.IdempotencyKey, batch.RequestHash, "sch_replay_"+suffix, "job_replay_"+suffix)
	persisted, replay, conflict, err = db.SaveVariantPublishBatch(ctx, replayBatch, []model.PublishSchedule{replaySchedule}, []model.PublishJob{replayJob}, []model.ContentVariant{replayVariant})
	if err != nil || !replay || conflict || persisted.ID != batch.ID {
		t.Fatalf("replay persisted=%#v replay=%v conflict=%v err=%v", persisted, replay, conflict, err)
	}
	conflictBatch := replayBatch
	conflictBatch.RequestHash = "hash_2"
	_, replay, conflict, err = db.SaveVariantPublishBatch(ctx, conflictBatch, nil, nil, nil)
	if err != nil || replay || !conflict {
		t.Fatalf("conflict replay=%v conflict=%v err=%v", replay, conflict, err)
	}

	racedBatch, racedSchedule, racedJob, racedVariant := buildFixtures("vpb_raced_"+suffix, "key_raced_"+suffix, "hash_raced", "sch_raced_"+suffix, "job_raced_"+suffix)
	if _, _, _, err := db.SaveVariantPublishBatch(ctx, racedBatch, []model.PublishSchedule{racedSchedule}, []model.PublishJob{racedJob}, []model.ContentVariant{racedVariant}); !errors.Is(err, ErrVariantPublishScheduleConflict) {
		t.Fatalf("raced target error=%v, want ErrVariantPublishScheduleConflict", err)
	}
	workspaceSchedules, err := db.PublishSchedulesByWorkspace(ctx, workspaceID)
	if err != nil || len(workspaceSchedules) != 1 || workspaceSchedules[0].ID != schedule.ID || workspaceSchedules[0].ContentVariantID != variantID {
		t.Fatalf("workspace schedules err=%v items=%#v", err, workspaceSchedules)
	}
}
