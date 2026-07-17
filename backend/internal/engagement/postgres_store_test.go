package engagement

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"geopress/backend/internal/database"
)

func TestPostgresStoreEngagementTenantReplayAndManualReply(t *testing.T) {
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
	suffix := fmt.Sprintf("eng_%d", time.Now().UnixNano())
	w1, w2 := "w1_"+suffix, "w2_"+suffix
	u1, u2 := "u1_"+suffix, "u2_"+suffix
	p1, a1 := "p1_"+suffix, "a1_"+suffix
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users(id,name,email,password_hash) VALUES($1,'Eng 1',$2,'x'),($3,'Eng 2',$4,'x')`, []any{u1, u1 + "@test.local", u2, u2 + "@test.local"}},
		{`INSERT INTO workspaces(id,name,type) VALUES($1,'Eng W1','company'),($2,'Eng W2','company')`, []any{w1, w2}},
		{`INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,'admin'),($3,$4,'admin')`, []any{w1, u1, w2, u2}},
		{`INSERT INTO media_platforms(id,name,type) VALUES($1,'Eng Platform',$2)`, []any{p1, "eng_" + suffix}},
		{`INSERT INTO media_accounts(id,workspace_id,platform_id,name,credentials) VALUES($1,$2,$3,'Eng Account','{}'::jsonb)`, []any{a1, w1, p1}},
	} {
		if _, err = db.SQL().ExecContext(ctx, statement.query, statement.args...); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = db.SQL().ExecContext(cleanup, `DELETE FROM workspaces WHERE id IN($1,$2)`, w1, w2)
		_, _ = db.SQL().ExecContext(cleanup, `DELETE FROM media_platforms WHERE id=$1`, p1)
		_, _ = db.SQL().ExecContext(cleanup, `DELETE FROM users WHERE id IN($1,$2)`, u1, u2)
	})
	store := NewPostgresStore(db.SQL())
	request := validImport("pg-import")
	request.WorkspaceID, request.UserID, request.MediaAccountID, request.PlatformID, request.PlatformType = w1, u1, a1, p1, "eng_"+suffix
	request.RequestHash = "hash-pg-import"
	result, err := store.Import(ctx, request, time.Now().UTC())
	if err != nil || result.ImportedCount != 1 {
		t.Fatalf("import=%#v err=%v", result, err)
	}
	replay, err := store.Import(ctx, request, time.Now().UTC())
	if err != nil || !replay.Replayed {
		t.Fatalf("replay=%#v err=%v", replay, err)
	}
	page, err := store.List(ctx, Query{WorkspaceID: w1, UserID: u1, UnreadOnly: true, Limit: 20})
	if err != nil || len(page.Items) != 1 || page.Items[0].UnreadCount != 1 {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	if cross, crossErr := store.Get(ctx, w2, u2, page.Items[0].ID); !errors.Is(crossErr, ErrNotFound) || cross.Conversation.ID != "" {
		t.Fatalf("cross tenant detail=%#v err=%v", cross, crossErr)
	}
	command, err := store.CreateReply(ctx, ReplyRequest{WorkspaceID: w1, UserID: u1, ConversationID: page.Items[0].ID, Body: "人工回复", IdempotencyKey: "reply-pg", RequestHash: "hash-pg", Mode: "manual"}, time.Now().UTC())
	if err != nil || command.Status != "manual_required" {
		t.Fatalf("reply=%#v err=%v", command, err)
	}
	confirmed, err := store.ConfirmManual(ctx, ManualConfirmation{WorkspaceID: w1, UserID: u1, CommandID: command.ID, ExternalMessageID: "external-pg", EvidenceNote: "后台已确认"}, time.Now().UTC())
	if err != nil || confirmed.Status != "succeeded" {
		t.Fatalf("confirmed=%#v err=%v", confirmed, err)
	}
	var conversations, messages, checkpoints int
	if err = db.SQL().QueryRowContext(ctx, `SELECT (SELECT count(*) FROM engagement_conversations WHERE workspace_id=$1),(SELECT count(*) FROM engagement_messages WHERE workspace_id=$1),(SELECT count(*) FROM engagement_connector_checkpoints WHERE workspace_id=$1)`, w1).Scan(&conversations, &messages, &checkpoints); err != nil {
		t.Fatal(err)
	}
	if conversations != 1 || messages != 2 || checkpoints != 1 {
		t.Fatalf("durable counts conversations=%d messages=%d checkpoints=%d", conversations, messages, checkpoints)
	}
}
