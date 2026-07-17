package matrixintelligence

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"geopress/backend/internal/database"
)

func TestPostgresIntelligenceTenantIdempotencyImmutabilityAndCascade(t *testing.T) {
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
	suffix := fmt.Sprintf("matrix_intelligence_%d", time.Now().UnixNano())
	w1, w2, userID := "w1_"+suffix, "w2_"+suffix, "user_"+suffix
	if _, err = db.SQL().ExecContext(ctx, `INSERT INTO users(id,name,email,password_hash) VALUES($1,'Intelligence User',$2,'x')`, userID, userID+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.SQL().ExecContext(ctx, `INSERT INTO workspaces(id,name,type) VALUES($1,'Intelligence W1','company'),($2,'Intelligence W2','company')`, w1, w2); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = db.SQL().ExecContext(cleanup, `DELETE FROM workspaces WHERE id IN($1,$2)`, w1, w2)
		_, _ = db.SQL().ExecContext(cleanup, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := NewPostgresStore(db)
	service := NewService(store)
	now := time.Now().UTC().Truncate(time.Second)
	service.now = func() time.Time { return now }
	watchlist, err := service.CreateWatchlist(ctx, w1, userID, "行业基准", WatchIndustryBenchmark)
	if err != nil {
		t.Fatal(err)
	}
	left, _ := service.CreateTarget(ctx, w1, watchlist.ID, Target{Label: "A", ExternalReference: "a"})
	right, _ := service.CreateTarget(ctx, w1, watchlist.ID, Target{Label: "B", ExternalReference: "b"})
	command := ImportCommand{WorkspaceID: w1, WatchlistID: watchlist.ID, Source: "fixture", CaptureMethod: "manual_import", IdempotencyKey: "once", RequestedByUserID: userID, Observations: []ObservationInput{
		{TargetID: left.ID, MetricKey: "views", MetricUnit: "count", MetricValue: 20, AggregationSemantics: "interval", WindowFrom: now.Add(-time.Hour), WindowTo: now, ObservedAt: now, DedupeKey: "left", Confidence: "high"},
		{TargetID: right.ID, MetricKey: "views", MetricUnit: "count", MetricValue: 10, AggregationSemantics: "interval", WindowFrom: now.Add(-time.Hour), WindowTo: now, ObservedAt: now, DedupeKey: "right", Confidence: "high"},
	}}
	first, err := service.Import(ctx, command)
	if err != nil || first.Replayed {
		t.Fatalf("first=%#v err=%v", first, err)
	}
	replay, err := service.Import(ctx, command)
	if err != nil || !replay.Replayed || replay.Run.ID != first.Run.ID {
		t.Fatalf("replay=%#v err=%v", replay, err)
	}
	changed := command
	changed.Observations = append([]ObservationInput{}, command.Observations...)
	changed.Observations[0].MetricValue = 21
	if _, err = service.Import(ctx, changed); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("conflict err=%v", err)
	}
	if _, err = store.GetObservation(ctx, w2, first.Observations[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross tenant err=%v", err)
	}
	insight, err := service.Compare(ctx, w1, userID, first.Observations[0].ID, first.Observations[1].ID)
	if err != nil || !insight.ComparisonEligible {
		t.Fatalf("insight=%#v err=%v", insight, err)
	}
	if _, err = db.SQL().ExecContext(ctx, `UPDATE matrix_intelligence_observations SET metric_value=999 WHERE workspace_id=$1 AND id=$2`, w1, first.Observations[0].ID); err == nil {
		t.Fatal("immutable observation update unexpectedly succeeded")
	}
	if _, err = db.SQL().ExecContext(ctx, `DELETE FROM matrix_intelligence_insights WHERE workspace_id=$1 AND id=$2`, w1, insight.ID); err == nil {
		t.Fatal("immutable insight delete unexpectedly succeeded")
	}
	if _, err = db.SQL().ExecContext(ctx, `DELETE FROM workspaces WHERE id=$1`, w1); err != nil {
		t.Fatalf("workspace cascade failed: %v", err)
	}
	var count int
	if err = db.SQL().QueryRowContext(ctx, `SELECT count(*) FROM matrix_intelligence_observations WHERE workspace_id=$1`, w1).Scan(&count); err != nil || count != 0 {
		t.Fatalf("cascade observations=%d err=%v", count, err)
	}
}
