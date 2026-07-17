package database

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"geopress/backend/internal/mediametrics"
)

func TestMediaMetricHistoryPostgresStablePaginationAndFilters(t *testing.T) {
	databaseURL := os.Getenv("GEOPRESS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("GEOPRESS_TEST_DATABASE_URL is not configured")
	}
	db, err := Open(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("metric_history_%d", time.Now().UnixNano())
	workspaceID, platformID := "wks_"+suffix, "plt_"+suffix
	accountOne, accountTwo := "acc_one_"+suffix, "acc_two_"+suffix
	contentOne, contentTwo := "content_one_"+suffix, "content_two_"+suffix
	if _, err = db.SQL().ExecContext(ctx, `INSERT INTO workspaces (id, name, type) VALUES ($1, 'Metric History', 'personal')`, workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.SQL().ExecContext(ctx, `INSERT INTO media_platforms (id, name, type) VALUES ($1, 'Metric History', $2)`, platformID, "metric_history_"+suffix); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = db.SQL().ExecContext(cleanupCtx, `DELETE FROM workspaces WHERE id = $1`, workspaceID)
		_, _ = db.SQL().ExecContext(cleanupCtx, `DELETE FROM media_platforms WHERE id = $1`, platformID)
		_ = db.Close()
	})
	for _, accountID := range []string{accountOne, accountTwo} {
		if _, err = db.SQL().ExecContext(ctx, `INSERT INTO media_accounts (id, workspace_id, platform_id, name) VALUES ($1, $2, $3, $1)`, accountID, workspaceID, platformID); err != nil {
			t.Fatal(err)
		}
	}
	for _, contentID := range []string{contentOne, contentTwo} {
		if _, err = db.SQL().ExecContext(ctx, `INSERT INTO contents (id, workspace_id, title, status, source) VALUES ($1, $2, $1, 'published', 'test')`, contentID, workspaceID); err != nil {
			t.Fatal(err)
		}
	}
	boundary := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	latest := time.Date(2026, 7, 17, 8, 0, 0, 0, time.UTC)
	for _, fixture := range []struct {
		id, accountID, source string
		capturedAt, createdAt time.Time
	}{
		{"snapshot-c", accountOne, "source-c", latest, latest},
		{"snapshot-b", accountOne, "source-b", latest, latest},
		{"snapshot-a", accountOne, "source-a", boundary, boundary},
		{"snapshot-other", accountTwo, "source-other", latest, latest},
	} {
		if _, err = db.SQL().ExecContext(ctx, `
			INSERT INTO media_account_metric_snapshots (id, workspace_id, media_account_id, platform_id, source, captured_at, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, fixture.id+suffix, workspaceID, fixture.accountID, platformID, fixture.source, fixture.capturedAt, fixture.createdAt); err != nil {
			t.Fatal(err)
		}
	}
	snapshotQuery := mediametrics.SnapshotQuery{AccountID: accountOne, From: boundary, To: latest, Limit: 2}
	firstSnapshots, err := db.QueryMediaAccountMetricSnapshotHistory(ctx, workspaceID, snapshotQuery)
	if err != nil || len(firstSnapshots.Items) != 2 || !firstSnapshots.HasMore || firstSnapshots.Items[0].ID != "snapshot-c"+suffix || firstSnapshots.Items[1].ID != "snapshot-b"+suffix {
		t.Fatalf("first snapshots=%#v err=%v", firstSnapshots, err)
	}
	snapshotQuery.After = &mediametrics.SnapshotPosition{CapturedAt: firstSnapshots.Items[1].CapturedAt, CreatedAt: firstSnapshots.Items[1].CreatedAt, ID: firstSnapshots.Items[1].ID}
	secondSnapshots, err := db.QueryMediaAccountMetricSnapshotHistory(ctx, workspaceID, snapshotQuery)
	if err != nil || len(secondSnapshots.Items) != 1 || secondSnapshots.Items[0].ID != "snapshot-a"+suffix {
		t.Fatalf("second snapshots=%#v err=%v", secondSnapshots, err)
	}

	metricDate := latest.Format("2006-01-02")
	for _, fixture := range []struct {
		id, accountID, contentID, date string
		capturedAt                     time.Time
	}{
		{"metric-c", accountOne, contentOne, metricDate, latest},
		{"metric-b", accountOne, contentOne, metricDate, latest},
		{"metric-a", accountOne, contentOne, boundary.Format("2006-01-02"), boundary},
		{"metric-other-account", accountTwo, contentTwo, metricDate, latest},
	} {
		if _, err = db.SQL().ExecContext(ctx, `
			INSERT INTO content_metrics (
				id, workspace_id, content_id, media_account_id, platform_id, external_content_id,
				metric_date, captured_at, created_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, $1, $6::date, $7, $7, $7)
		`, fixture.id+suffix, workspaceID, fixture.contentID, fixture.accountID, platformID, fixture.date, fixture.capturedAt); err != nil {
			t.Fatal(err)
		}
	}
	contentQuery := mediametrics.ContentQuery{
		PlatformID: platformID, MediaAccountID: accountOne, ContentID: contentOne,
		FromDate: boundary.Format("2006-01-02"), ToDate: metricDate, Limit: 2,
	}
	firstContent, err := db.QueryContentMetricHistory(ctx, workspaceID, contentQuery)
	if err != nil || len(firstContent.Items) != 2 || !firstContent.HasMore || firstContent.Items[0].ID != "metric-c"+suffix || firstContent.Items[1].ID != "metric-b"+suffix {
		t.Fatalf("first content=%#v err=%v", firstContent, err)
	}
	contentQuery.After = &mediametrics.ContentPosition{MetricDate: firstContent.Items[1].MetricDate, CapturedAt: firstContent.Items[1].CapturedAt, ID: firstContent.Items[1].ID}
	secondContent, err := db.QueryContentMetricHistory(ctx, workspaceID, contentQuery)
	if err != nil || len(secondContent.Items) != 1 || secondContent.Items[0].ID != "metric-a"+suffix {
		t.Fatalf("second content=%#v err=%v", secondContent, err)
	}
	contentQuery.MediaAccountID, contentQuery.ContentID, contentQuery.After = accountTwo, contentTwo, nil
	isolated, err := db.QueryContentMetricHistory(ctx, workspaceID, contentQuery)
	if err != nil || len(isolated.Items) != 1 || isolated.Items[0].ID != "metric-other-account"+suffix {
		t.Fatalf("filtered content=%#v err=%v", isolated, err)
	}
}
