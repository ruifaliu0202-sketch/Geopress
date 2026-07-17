package leads

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"geopress/backend/internal/database"
)

func TestPostgresLeadSourceEventReplayAndImmutableLineage(t *testing.T) {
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
	suffix := fmt.Sprintf("lead_%d", time.Now().UnixNano())
	w, u := "w_"+suffix, "u_"+suffix
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users(id,name,email,password_hash) VALUES($1,'Lead test',$2,'x')`, []any{u, u + "@test.local"}},
		{`INSERT INTO workspaces(id,name,type) VALUES($1,'Lead test','company')`, []any{w}},
		{`INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,'admin')`, []any{w, u}},
	} {
		if _, err = db.SQL().ExecContext(ctx, statement.query, statement.args...); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = db.SQL().ExecContext(cleanup, `DELETE FROM workspaces WHERE id=$1`, w)
		_, _ = db.SQL().ExecContext(cleanup, `DELETE FROM users WHERE id=$1`, u)
	})
	store := NewPostgresStore(db.SQL())
	input := SourceEventInput{EventType: "form_submission", SourceKey: "form-" + suffix, OccurredAt: time.Now().UTC(), ConsentStatus: "unknown", Payload: map[string]any{"nested": map[string]any{"token": "drop"}}}
	first, err := store.CreateSourceEvent(ctx, w, u, input, time.Now().UTC())
	if err != nil || first.Replayed {
		t.Fatalf("first=%#v err=%v", first, err)
	}
	second, err := store.CreateSourceEvent(ctx, w, u, input, time.Now().UTC())
	if err != nil || !second.Replayed || first.ID != second.ID {
		t.Fatalf("replay=%#v err=%v", second, err)
	}
	input.Payload = map[string]any{"changed": true}
	if _, err = store.CreateSourceEvent(ctx, w, u, input, time.Now().UTC()); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("source conflict=%v", err)
	}
	lead, err := store.Derive(ctx, DeriveRequest{WorkspaceID: w, UserID: u, IdempotencyKey: "derive-" + suffix, SourceType: "form_submission", SourceKey: first.SourceKey, SourceEventID: first.ID, OccurredAt: first.OccurredAt}, time.Now().UTC())
	if err != nil {
		t.Fatalf("derive=%v", err)
	}
	if _, err = store.AddContact(ctx, w, u, lead.ID, ContactInput{Kind: "email", MaskedValue: "m***@example.test", ConsentStatus: "unknown", ContactStatus: "active"}, nil, HashValue("masked:m***@example.test"), time.Now().UTC()); err != nil {
		t.Fatalf("add contact=%v", err)
	}
	followUp, err := store.AddFollowUp(ctx, w, u, lead.ID, FollowUpInput{FollowUpType: "task", DueAt: time.Now().UTC().Add(time.Hour), Note: "联系", IdempotencyKey: "follow-" + suffix}, time.Now().UTC())
	if err != nil {
		t.Fatalf("add follow-up=%v", err)
	}
	if _, err = store.CompleteFollowUp(ctx, w, u, followUp.ID, followUp.Version, "完成", time.Now().UTC()); err != nil {
		t.Fatalf("complete follow-up=%v", err)
	}
	var mutationEvents int
	if err = db.SQL().QueryRowContext(ctx, `SELECT count(*) FROM matrix_lead_events WHERE workspace_id=$1 AND lead_id=$2 AND event_type IN ('contact_added','follow_up_created','follow_up_completed')`, w, lead.ID).Scan(&mutationEvents); err != nil || mutationEvents != 3 {
		t.Fatalf("mutation audit count=%d err=%v", mutationEvents, err)
	}
	if _, err = db.SQL().ExecContext(ctx, `UPDATE matrix_lead_sources SET source_key='tampered' WHERE workspace_id=$1`, w); err == nil {
		t.Fatal("immutable lead source update unexpectedly succeeded")
	}
}
