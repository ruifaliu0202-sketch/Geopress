package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestSavePublishScheduleJobAndCampaignCalendarItemClaimsOnlyUnlinkedDBRow(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not set; skipping PostgreSQL-backed campaign publish-link claim test")
	}

	db, err := Open(databaseURL)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer func() {
		_ = db.Close()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	runID := fmt.Sprintf("claim_%d", time.Now().UnixNano())
	workspaceID := "wks_" + runID
	userID := "usr_" + runID
	platformID := "plt_" + runID
	accountID := "acc_" + runID
	contentID := "cnt_" + runID
	campaignID := "cmp_" + runID
	itemID := "cci_" + runID

	cleanupCampaignClaimTestRows(t, db.SQL(), ctx, workspaceID, userID, platformID)
	defer cleanupCampaignClaimTestRows(t, db.SQL(), context.Background(), workspaceID, userID, platformID)
	insertCampaignClaimTestFixture(t, db.SQL(), ctx, workspaceID, userID, platformID, accountID, contentID, campaignID, itemID)

	now := time.Now().UTC().Truncate(time.Second)
	firstSchedule := model.PublishSchedule{
		ID:             "sch_" + runID + "_1",
		WorkspaceID:    workspaceID,
		Name:           "first claim",
		ContentID:      contentID,
		MediaAccountID: accountID,
		Frequency:      model.PublishScheduleOnce,
		NextRunAt:      now.Add(time.Hour),
		Enabled:        true,
		CreatedAt:      now,
	}
	firstJob := model.PublishJob{
		ID:                  "job_" + runID + "_1",
		WorkspaceID:         workspaceID,
		ScheduleID:          firstSchedule.ID,
		ContentID:           contentID,
		MediaAccountID:      accountID,
		Status:              model.PublishJobQueued,
		ScheduledAt:         firstSchedule.NextRunAt,
		LastMessage:         "first claim",
		AttributionMetadata: map[string]any{"source": "test"},
	}
	firstItem := model.CampaignCalendarItem{
		ID:                itemID,
		WorkspaceID:       workspaceID,
		CampaignID:        campaignID,
		PublishScheduleID: firstSchedule.ID,
		PublishJobID:      firstJob.ID,
		MediaAccountID:    accountID,
		Status:            model.CampaignCalendarScheduled,
		Metadata:          map[string]any{"publishLink": "first"},
		UpdatedAt:         now,
	}

	if err := db.SavePublishScheduleJobAndCampaignCalendarItem(ctx, firstSchedule, firstJob, firstItem); err != nil {
		t.Fatalf("first claim: %v", err)
	}

	secondSchedule := firstSchedule
	secondSchedule.ID = "sch_" + runID + "_2"
	secondSchedule.Name = "second stale claim"
	secondJob := firstJob
	secondJob.ID = "job_" + runID + "_2"
	secondJob.ScheduleID = secondSchedule.ID
	secondJob.LastMessage = "second stale claim"
	secondItem := firstItem
	secondItem.PublishScheduleID = secondSchedule.ID
	secondItem.PublishJobID = secondJob.ID
	secondItem.Metadata = map[string]any{"publishLink": "second"}

	err = db.SavePublishScheduleJobAndCampaignCalendarItem(ctx, secondSchedule, secondJob, secondItem)
	if !errors.Is(err, ErrCampaignCalendarItemPublishLinkConflict) {
		t.Fatalf("second claim error = %v, want conflict", err)
	}

	var scheduleCount, jobCount int
	if err := db.SQL().QueryRowContext(ctx, `SELECT count(*) FROM publish_schedules WHERE workspace_id = $1`, workspaceID).Scan(&scheduleCount); err != nil {
		t.Fatalf("count schedules: %v", err)
	}
	if err := db.SQL().QueryRowContext(ctx, `SELECT count(*) FROM publish_jobs WHERE workspace_id = $1`, workspaceID).Scan(&jobCount); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if scheduleCount != 1 || jobCount != 1 {
		t.Fatalf("stale claim created extra rows: schedules=%d jobs=%d", scheduleCount, jobCount)
	}

	var linkedScheduleID, linkedJobID, status string
	if err := db.SQL().QueryRowContext(ctx, `
		SELECT coalesce(publish_schedule_id, ''), coalesce(publish_job_id, ''), status
		FROM campaign_calendar_items
		WHERE id = $1
	`, itemID).Scan(&linkedScheduleID, &linkedJobID, &status); err != nil {
		t.Fatalf("read calendar item: %v", err)
	}
	if linkedScheduleID != firstSchedule.ID || linkedJobID != firstJob.ID || status != string(model.CampaignCalendarScheduled) {
		t.Fatalf("calendar item claim = schedule:%s job:%s status:%s", linkedScheduleID, linkedJobID, status)
	}
}

func insertCampaignClaimTestFixture(t *testing.T, sqlDB *sql.DB, ctx context.Context, workspaceID, userID, platformID, accountID, contentID, campaignID, itemID string) {
	t.Helper()
	now := time.Now().UTC()
	statements := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users (id, name, email, password_hash, status, is_platform_admin, subscription_tier, subscription_status, created_at, updated_at) VALUES ($1, 'Claim User', $2, 'disabled', 'active', false, 'free', 'active', $3, $3)`, []any{userID, userID + "@example.test", now}},
		{`INSERT INTO workspaces (id, name, type, plan, status, created_at, updated_at) VALUES ($1, 'Claim Workspace', 'personal', 'Personal', 'active', $2, $2)`, []any{workspaceID, now}},
		{`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`, []any{workspaceID, userID, now}},
		{`INSERT INTO media_platforms (id, name, type, enabled, supports_article, supports_image, supports_scheduling, credential_fields, created_at, updated_at) VALUES ($1, 'Claim Platform', $2, true, true, false, true, '[]'::jsonb, $3, $3)`, []any{platformID, platformID, now}},
		{`INSERT INTO media_accounts (id, workspace_id, platform_id, name, external_id, status, credentials, default_options, created_at, updated_at) VALUES ($1, $2, $3, 'Claim Account', 'claim', 'connected', '{}'::jsonb, '{}'::jsonb, $4, $4)`, []any{accountID, workspaceID, platformID, now}},
		{`INSERT INTO contents (id, workspace_id, title, summary, body, keywords, status, author_name, source, metadata, created_at, updated_at) VALUES ($1, $2, 'Claim Content', '', 'body', '{}'::text[], 'draft', 'tester', 'manual', '{}'::jsonb, $3, $3)`, []any{contentID, workspaceID, now}},
		{`INSERT INTO campaigns (id, workspace_id, name, description, status, goal, products, target_audiences, channels, media_account_ids, budget_cents, currency, content_quota, approval_policy, success_metrics, metadata, created_at, updated_at) VALUES ($1, $2, 'Claim Campaign', '', 'planned', '', '{}'::text[], '{}'::text[], '{}'::text[], '{}'::text[], 0, 'CNY', 0, 'manual', '{}'::text[], '{}'::jsonb, $3, $3)`, []any{campaignID, workspaceID, now}},
		{`INSERT INTO campaign_calendar_items (id, workspace_id, campaign_id, content_id, media_account_id, title, brief, content_type, channel, status, dependency_item_ids, approval_required, approval_status, metadata, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, 'Claim Item', '', 'article', 'xiaohongshu', 'planned', '{}'::text[], false, 'not_required', '{}'::jsonb, $6, $6)`, []any{itemID, workspaceID, campaignID, contentID, accountID, now}},
	}
	for _, statement := range statements {
		if _, err := sqlDB.ExecContext(ctx, statement.query, statement.args...); err != nil {
			t.Fatalf("insert fixture: %v\nquery: %s", err, statement.query)
		}
	}
}

func cleanupCampaignClaimTestRows(t *testing.T, sqlDB *sql.DB, ctx context.Context, workspaceID, userID, platformID string) {
	t.Helper()
	if sqlDB == nil {
		return
	}
	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM workspaces WHERE id = $1`, workspaceID); err != nil {
		t.Fatalf("cleanup workspace %s: %v", workspaceID, err)
	}
	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM media_platforms WHERE id = $1`, platformID); err != nil {
		t.Fatalf("cleanup media platform %s: %v", platformID, err)
	}
	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatalf("cleanup user %s: %v", userID, err)
	}
}
