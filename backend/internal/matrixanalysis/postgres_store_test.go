package matrixanalysis

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"geopress/backend/internal/database"
)

func TestPostgresMatrixReportsTenantIdempotencyImmutabilityAndTemporalAssignments(t *testing.T) {
	databaseURL := os.Getenv("GEOPRESS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("GEOPRESS_TEST_DATABASE_URL is not configured")
	}
	db, err := database.Open(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("matrix_reports_%d", time.Now().UnixNano())
	w1, w2, userID := "w1_"+suffix, "w2_"+suffix, "user_"+suffix
	platformID, a1, a2 := "platform_"+suffix, "a1_"+suffix, "a2_"+suffix
	now := time.Now().UTC().Truncate(time.Second)
	changedAt := now.Add(-90 * time.Minute)
	fixtures := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users(id,name,email,password_hash) VALUES($1,'Matrix User',$2,'x')`, []any{userID, userID + "@example.test"}},
		{`INSERT INTO workspaces(id,name,type) VALUES($1,'Matrix W1','company'),($2,'Matrix W2','company')`, []any{w1, w2}},
		{`INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$3,'admin'),($2,$3,'admin')`, []any{w1, w2, userID}},
		{`INSERT INTO media_platforms(id,name,type) VALUES($1,'Matrix Platform',$2)`, []any{platformID, "matrix_" + suffix}},
		{`INSERT INTO media_accounts(id,workspace_id,platform_id,name,credentials) VALUES($1,$3,$4,'A1','{}'),($2,$5,$4,'A2','{}')`, []any{a1, a2, w1, platformID, w2}},
		{`INSERT INTO media_account_assignment_history(id,workspace_id,media_account_id,account_group,operating_role,effective_from,effective_to,version,changed_by_user_id)
			VALUES($1,$2,$3,'X','primary',$4,$5,1,$6),($7,$2,$3,'Y','primary',$5,NULL,2,$6),($8,$9,$10,'foreign','primary',$4,NULL,1,$6)`,
			[]any{"as_x_" + suffix, w1, a1, now.Add(-3 * time.Hour), changedAt, userID, "as_y_" + suffix, "as_f_" + suffix, w2, a2}},
		{`INSERT INTO media_account_metric_snapshots(id,workspace_id,media_account_id,platform_id,source,captured_at,follower_count,raw_metrics)
			VALUES($1,$2,$3,$4,'fixture',$5,100,$7::jsonb),($6,$2,$3,$4,'fixture',$8,120,$7::jsonb)`,
			[]any{"snap_start_" + suffix, w1, a1, platformID, now.Add(-2 * time.Hour), "snap_end_" + suffix, `{"normalization":{"metricCoverage":{"followerCount":"observed"},"aggregationMode":{"followerCount":"point_in_time"}}}`, now.Add(-time.Hour)}},
	}
	for _, fixture := range fixtures {
		if _, err = db.SQL().ExecContext(ctx, fixture.query, fixture.args...); err != nil {
			t.Fatalf("fixture failed: %v", err)
		}
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = db.SQL().ExecContext(cleanup, `DELETE FROM workspaces WHERE id IN($1,$2)`, w1, w2)
		_, _ = db.SQL().ExecContext(cleanup, `DELETE FROM media_platforms WHERE id=$1`, platformID)
		_, _ = db.SQL().ExecContext(cleanup, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := NewPostgresStore(db)
	query := Query{WorkspaceID: w1, From: now.Add(-3 * time.Hour), To: now, EvaluatedAt: now, MediaAccountID: a2}
	if _, err = store.Analyze(ctx, query); !errors.Is(err, ErrFilterNotFound) {
		t.Fatalf("cross tenant filter error=%v", err)
	}
	definition, err := store.CreateDefinition(ctx, ReportDefinition{ID: "def_" + suffix, WorkspaceID: w1, Name: "Temporal weekly", Cadence: "weekly", Status: "active", Filters: map[string]any{"accountId": a1}, Version: 1, CreatedByUserID: userID, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	command := SnapshotCommand{WorkspaceID: w1, DefinitionID: definition.ID, UserID: userID, IdempotencyKey: "once", From: now.Add(-3 * time.Hour), To: now, EvaluatedAt: now}
	first, replayed, err := store.GenerateSnapshot(ctx, command)
	if err != nil || replayed {
		t.Fatalf("first=%#v replayed=%v err=%v", first, replayed, err)
	}
	x := aggregateByKey(t, first.AnalysisSnapshot.ByGroup, "X")
	y := aggregateByKey(t, first.AnalysisSnapshot.ByGroup, "Y")
	if x.FollowerStart == nil || x.FollowerEnd != nil || y.FollowerStart != nil || y.FollowerEnd == nil {
		t.Fatalf("temporal endpoints X=%#v Y=%#v", x, y)
	}
	second, replayed, err := store.GenerateSnapshot(ctx, command)
	if err != nil || !replayed || second.ID != first.ID {
		t.Fatalf("replay=%#v replayed=%v err=%v", second, replayed, err)
	}
	changed := command
	changed.From = now.Add(-2 * time.Hour)
	if _, _, err = store.GenerateSnapshot(ctx, changed); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("idempotency conflict=%v", err)
	}
	if _, err = db.SQL().ExecContext(ctx, `UPDATE matrix_report_snapshots SET analysis_snapshot='{}'::jsonb WHERE workspace_id=$1 AND id=$2`, w1, first.ID); err == nil {
		t.Fatal("immutable snapshot update unexpectedly succeeded")
	}
	loaded, err := store.ListSnapshots(ctx, w1, definition.ID)
	if err != nil || len(loaded) != 1 || loaded[0].AnalysisSnapshot.WorkspaceID != w1 {
		t.Fatalf("loaded=%#v err=%v", loaded, err)
	}
}
