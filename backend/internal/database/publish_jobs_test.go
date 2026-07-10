package database

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestPublishPackageDigestIsCanonicalAndDetectsFallbacks(t *testing.T) {
	first := map[string]any{
		"title": "发布标题",
		"platformPayload": map[string]any{
			"templateIntent": "knowledge",
			"cover":          map[string]any{"showAuthor": true},
		},
	}
	second := map[string]any{
		"platformPayload": map[string]any{
			"cover":          map[string]any{"showAuthor": true},
			"templateIntent": "knowledge",
		},
		"title": "发布标题",
	}
	firstDigest, err := PublishPackageDigest(first)
	if err != nil {
		t.Fatalf("first digest: %v", err)
	}
	secondDigest, err := PublishPackageDigest(second)
	if err != nil {
		t.Fatalf("second digest: %v", err)
	}
	if firstDigest == "" || firstDigest != secondDigest {
		t.Fatalf("canonical digests differ: first=%s second=%s", firstDigest, secondDigest)
	}

	job := model.PublishJob{
		PackageSnapshot: first,
		PackageVersion:  model.PublishPackageVersionCurrent,
		PackageDigest:   firstDigest,
	}
	if reason := PublishPackageFallbackReason(job); reason != "" {
		t.Fatalf("valid package fallback reason = %q", reason)
	}
	job.PackageVersion = model.PublishPackageVersionCurrent + 1
	if reason := PublishPackageFallbackReason(job); reason != "unsupported_package_version" {
		t.Fatalf("future package fallback reason = %q", reason)
	}
	job.PackageVersion = model.PublishPackageVersionCurrent
	job.PackageDigest = "tampered"
	if reason := PublishPackageFallbackReason(job); reason != "package_digest_mismatch" {
		t.Fatalf("tampered package fallback reason = %q", reason)
	}
	job = model.PublishJob{PackageSnapshot: map[string]any{}}
	if reason := PublishPackageFallbackReason(job); reason != "missing_confirmed_package" {
		t.Fatalf("legacy package fallback reason = %q", reason)
	}
}

func TestClaimDuePublishJobRunFreezesPreparedPostAndDegradesLegacyRows(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not set; skipping PostgreSQL-backed scheduled publish claim test")
	}
	db, err := Open(databaseURL)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer func() { _ = db.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	runKey := fmt.Sprintf("package_claim_%d", time.Now().UnixNano())
	workspaceID := "wks_" + runKey
	userID := "usr_" + runKey
	platformID := "plt_" + runKey
	accountID := "acc_" + runKey
	contentID := "cnt_" + runKey
	campaignID := "cmp_" + runKey
	itemID := "cci_" + runKey
	cleanupCampaignClaimTestRows(t, db.SQL(), context.Background(), workspaceID, userID, platformID)
	defer cleanupCampaignClaimTestRows(t, db.SQL(), context.Background(), workspaceID, userID, platformID)
	insertCampaignClaimTestFixture(t, db.SQL(), ctx, workspaceID, userID, platformID, accountID, contentID, campaignID, itemID)

	now := time.Now().UTC().Truncate(time.Second)
	snapshot := map[string]any{
		"platformType":    "xiaohongshu",
		"publishFormatId": "xiaohongshu_long_article",
		"title":           "冻结标题",
		"body":            "冻结正文",
	}
	digest, err := PublishPackageDigest(snapshot)
	if err != nil {
		t.Fatalf("digest package: %v", err)
	}
	schedule := model.PublishSchedule{
		ID:             "sch_" + runKey,
		WorkspaceID:    workspaceID,
		Name:           "scheduled package claim",
		ContentID:      contentID,
		MediaAccountID: accountID,
		Frequency:      model.PublishScheduleOnce,
		NextRunAt:      now.Add(-time.Minute),
		Enabled:        true,
		CreatedAt:      now,
	}
	job := model.PublishJob{
		ID:                  "job_" + runKey,
		WorkspaceID:         workspaceID,
		ScheduleID:          schedule.ID,
		ContentID:           contentID,
		MediaAccountID:      accountID,
		Status:              model.PublishJobQueued,
		ScheduledAt:         schedule.NextRunAt,
		AttributionMetadata: map[string]any{},
		PackageSnapshot:     snapshot,
		PackageVersion:      model.PublishPackageVersionCurrent,
		PackageDigest:       digest,
	}
	if err := db.SavePublishScheduleWithJob(ctx, schedule, job); err != nil {
		t.Fatalf("save scheduled package: %v", err)
	}

	claim, found, err := db.ClaimDuePublishJobRun(ctx, now, "pjr_"+runKey)
	if err != nil {
		t.Fatalf("claim due package: %v", err)
	}
	if !found || claim.Degraded || claim.Job.Status != model.PublishJobRunning || claim.Run.Status != model.PublishJobRunQueued {
		t.Fatalf("unexpected due claim: %#v", claim)
	}
	if claim.Run.PreparedPost["title"] != "冻结标题" || claim.Run.CreatedBy != "publish_scheduler" {
		t.Fatalf("run did not copy frozen package: %#v", claim.Run)
	}
	var scheduleEnabled bool
	if err := db.SQL().QueryRowContext(ctx, `SELECT enabled FROM publish_schedules WHERE id = $1`, schedule.ID).Scan(&scheduleEnabled); err != nil {
		t.Fatalf("read claimed schedule: %v", err)
	}
	if scheduleEnabled {
		t.Fatal("claimed once schedule should be disabled")
	}
	completedJob := claim.Job
	completedJob.Status = model.PublishJobSucceeded
	if err := db.SavePublishJob(ctx, completedJob); err != nil {
		t.Fatalf("complete claimed job: %v", err)
	}
	futureLegacyJob := job
	futureLegacyJob.ID = "job_future_legacy_" + runKey
	futureLegacyJob.ScheduleID = ""
	futureLegacyJob.Status = model.PublishJobQueued
	futureLegacyJob.ScheduledAt = now.Add(time.Hour)
	futureLegacyJob.PackageSnapshot = map[string]any{}
	futureLegacyJob.PackageVersion = 0
	futureLegacyJob.PackageDigest = ""
	if err := db.SavePublishJob(ctx, futureLegacyJob); err != nil {
		t.Fatalf("save future legacy job: %v", err)
	}
	degradedCount, err := db.DowngradeQueuedPublishJobsWithoutPackage(ctx, now)
	if err != nil {
		t.Fatalf("sweep future legacy job: %v", err)
	}
	if degradedCount != 1 {
		t.Fatalf("startup legacy sweep count = %d, want 1", degradedCount)
	}
	var futureLegacyStatus string
	if err := db.SQL().QueryRowContext(ctx, `SELECT status FROM publish_jobs WHERE id = $1`, futureLegacyJob.ID).Scan(&futureLegacyStatus); err != nil {
		t.Fatalf("read swept legacy job: %v", err)
	}
	if futureLegacyStatus != string(model.PublishJobManual) {
		t.Fatalf("swept legacy job status = %s, want %s", futureLegacyStatus, model.PublishJobManual)
	}

	legacyJob := job
	legacyJob.ID = "job_legacy_" + runKey
	legacyJob.ScheduleID = ""
	legacyJob.Status = model.PublishJobQueued
	legacyJob.PackageSnapshot = map[string]any{}
	legacyJob.PackageVersion = 0
	legacyJob.PackageDigest = ""
	if err := db.SavePublishJob(ctx, legacyJob); err != nil {
		t.Fatalf("save legacy job: %v", err)
	}
	legacyClaim, found, err := db.ClaimDuePublishJobRun(ctx, now, "pjr_legacy_"+runKey)
	if err != nil {
		t.Fatalf("claim legacy package: %v", err)
	}
	if !found || !legacyClaim.Degraded || legacyClaim.Job.Status != model.PublishJobManual {
		t.Fatalf("legacy job was not downgraded: %#v", legacyClaim)
	}
	if legacyClaim.Job.AttributionMetadata["packageFallback"] != "missing_confirmed_package" {
		t.Fatalf("legacy fallback was not attributed: %#v", legacyClaim.Job.AttributionMetadata)
	}
}
