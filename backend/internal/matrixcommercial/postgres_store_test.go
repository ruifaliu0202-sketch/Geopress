package matrixcommercial

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"geopress/backend/internal/database"
)

func TestPostgresCommercialTenantIdempotencyImmutabilityAndWorkspaceCascade(t *testing.T) {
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
	suffix := fmt.Sprintf("commercial_%d", time.Now().UnixNano())
	w1, w2, userID, platformID := "w1_"+suffix, "w2_"+suffix, "user_"+suffix, "platform_"+suffix
	a1, a2 := "a1_"+suffix, "a2_"+suffix
	fixtures := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users(id,name,email,password_hash) VALUES($1,'Commercial User',$2,'x')`, []any{userID, userID + "@example.test"}},
		{`INSERT INTO workspaces(id,name,type) VALUES($1,'Commercial W1','company'),($2,'Commercial W2','company')`, []any{w1, w2}},
		{`INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$3,'admin'),($2,$3,'admin')`, []any{w1, w2, userID}},
		{`INSERT INTO media_platforms(id,name,type) VALUES($1,'Commercial Platform',$2)`, []any{platformID, "commercial_" + suffix}},
		{`INSERT INTO media_accounts(id,workspace_id,platform_id,name,credentials) VALUES($1,$3,$4,'A1','{}'),($2,$5,$4,'A2','{}')`, []any{a1, a2, w1, platformID, w2}},
	}
	for _, fixture := range fixtures {
		if _, err = db.SQL().ExecContext(ctx, fixture.query, fixture.args...); err != nil {
			t.Fatalf("fixture: %v", err)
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
	service := NewService(store)
	now := time.Now().UTC().Truncate(time.Second)
	input := commercialInput(now, EventRevenue, "commerce_revenue", 10000, "CNY", RecognitionRealized, a1)
	command := CreateCommand{WorkspaceID: w1, UserID: userID, IdempotencyKey: "once", CommandType: "operator_event", SourceType: "operator", Events: []EventInput{input}}
	first, replayed, err := service.Create(ctx, command)
	if err != nil || replayed || len(first) != 1 {
		t.Fatalf("first=%#v replayed=%v err=%v", first, replayed, err)
	}
	second, replayed, err := service.Create(ctx, command)
	if err != nil || !replayed || second[0].ID != first[0].ID {
		t.Fatalf("replay=%#v replayed=%v err=%v", second, replayed, err)
	}
	if _, err = db.SQL().ExecContext(ctx, `UPDATE matrix_commercial_events SET amount_minor=1 WHERE workspace_id=$1 AND id=$2`, w1, first[0].ID); err == nil {
		t.Fatal("immutable event update unexpectedly succeeded")
	}
	if _, err = db.SQL().ExecContext(ctx, `DELETE FROM matrix_commercial_event_links WHERE workspace_id=$1 AND id=$2`, w1, first[0].Links[0].ID); err == nil {
		t.Fatal("immutable evidence link delete unexpectedly succeeded")
	}
	if _, err = db.SQL().ExecContext(ctx, `DELETE FROM matrix_commercial_commands WHERE workspace_id=$1 AND id=$2`, w1, first[0].CommandID); err == nil {
		t.Fatal("direct command delete unexpectedly succeeded")
	}
	blockers, err := db.MediaAccountDeleteBlockers(ctx, w1, a1)
	if err != nil || len(blockers) != 1 || blockers[0] != "commercial_events=1" {
		t.Fatalf("commercial account blockers=%#v err=%v", blockers, err)
	}
	foreign, err := store.List(ctx, Query{WorkspaceID: w2, From: now.Add(-time.Hour), To: now.Add(time.Hour), Limit: -1})
	if err != nil || len(foreign) != 0 {
		t.Fatalf("foreign=%#v err=%v", foreign, err)
	}

	cross := input
	cross.Links[0].TargetID = a2
	if _, _, err = service.Create(ctx, CreateCommand{WorkspaceID: w1, UserID: userID, IdempotencyKey: "cross", CommandType: "operator_event", SourceType: "operator", Events: []EventInput{cross}}); err == nil {
		t.Fatal("cross-workspace evidence link unexpectedly succeeded")
	}
	if _, err = db.SQL().ExecContext(ctx, `DELETE FROM workspaces WHERE id=$1`, w1); err != nil {
		t.Fatalf("workspace cascade was blocked by immutable trigger: %v", err)
	}
}
