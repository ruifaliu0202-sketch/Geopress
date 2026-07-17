package mediaaccountops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"geopress/backend/internal/database"
)

func TestPostgresRepositoryTopologyBulkHistoryAndAudit(t *testing.T) {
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
	suffix := fmt.Sprintf("ops_%d", time.Now().UnixNano())
	w1, w2, userID := "w1_"+suffix, "w2_"+suffix, "user_"+suffix
	platformID, aID, bID, cID := "platform_"+suffix, "a_"+suffix, "b_"+suffix, "c_"+suffix
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users (id, name, email, password_hash) VALUES ($1, 'Operator', $2, 'x')`, []any{userID, userID + "@example.test"}},
		{`INSERT INTO workspaces (id, name, type) VALUES ($1, 'W1', 'company'), ($2, 'W2', 'company')`, []any{w1, w2}},
		{`INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $3, 'admin'), ($2, $3, 'admin')`, []any{w1, w2, userID}},
		{`INSERT INTO media_platforms (id, name, type) VALUES ($1, 'Ops', $2)`, []any{platformID, "ops_" + suffix}},
		{`INSERT INTO media_accounts (id, workspace_id, platform_id, name, credentials) VALUES ($1, $4, $5, 'A', '{"secret":"hidden"}'), ($2, $4, $5, 'B', '{}'), ($3, $6, $5, 'C', '{}')`, []any{aID, bID, cID, w1, platformID, w2}},
	} {
		if _, err = db.SQL().ExecContext(ctx, statement.query, statement.args...); err != nil {
			t.Fatalf("fixture query failed: %v", err)
		}
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = db.SQL().ExecContext(cleanupCtx, `DELETE FROM workspaces WHERE id IN ($1, $2)`, w1, w2)
		_, _ = db.SQL().ExecContext(cleanupCtx, `DELETE FROM media_platforms WHERE id = $1`, platformID)
		_, _ = db.SQL().ExecContext(cleanupCtx, `DELETE FROM users WHERE id = $1`, userID)
	})
	repository := NewPostgresRepository(db)
	accounts, err := repository.ListAccounts(ctx, w1)
	if err != nil || len(accounts) != 2 {
		t.Fatalf("tenant accounts=%d err=%v", len(accounts), err)
	}
	parentC := cID
	if _, err = repository.UpdateProfile(ctx, w1, aID, userID, ProfilePatch{ParentAccountID: &parentC, Version: 1}, time.Now().UTC()); !errors.Is(err, ErrCrossWorkspace) {
		t.Fatalf("cross workspace parent error=%v", err)
	}

	// The workspace advisory lock serializes both edits; one succeeds and the
	// second observes the newly introduced edge as a cycle.
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, pair := range []struct{ accountID, parentID string }{{aID, bID}, {bID, aID}} {
		wg.Add(1)
		go func(accountID, parentID string) {
			defer wg.Done()
			_, updateErr := repository.UpdateProfile(context.Background(), w1, accountID, userID, ProfilePatch{ParentAccountID: &parentID, Version: 1}, time.Now().UTC())
			errs <- updateErr
		}(pair.accountID, pair.parentID)
	}
	wg.Wait()
	close(errs)
	successes, cycles := 0, 0
	for updateErr := range errs {
		if updateErr == nil {
			successes++
		} else if errors.Is(updateErr, ErrParentCycle) {
			cycles++
		} else {
			t.Fatalf("unexpected concurrent topology error: %v", updateErr)
		}
	}
	if successes != 1 || cycles != 1 {
		t.Fatalf("concurrent topology successes=%d cycles=%d", successes, cycles)
	}

	accounts, err = repository.ListAccounts(ctx, w1)
	if err != nil {
		t.Fatal(err)
	}
	targets := make([]BulkTarget, 0, len(accounts))
	for _, account := range accounts {
		targets = append(targets, BulkTarget{AccountID: account.ID, Version: account.TopologyVersion})
	}
	failedTargets := append([]BulkTarget{}, targets...)
	failedTargets = append(failedTargets, BulkTarget{AccountID: "missing", Version: 1})
	failed := BulkRequest{Action: ActionAssignGroup, Group: "failed", Targets: failedTargets}
	if _, err = repository.ExecuteBulk(ctx, w1, userID, "failed", RequestHash(failed), failed, time.Now().UTC()); !errors.Is(err, ErrAccountNotFound) {
		t.Fatalf("atomic bulk error=%v", err)
	}
	var changed int
	if err = db.SQL().QueryRowContext(ctx, `SELECT count(*) FROM media_accounts WHERE workspace_id = $1 AND account_group = 'failed'`, w1).Scan(&changed); err != nil || changed != 0 {
		t.Fatalf("failed bulk changed=%d err=%v", changed, err)
	}

	request := BulkRequest{Action: ActionAssignGroup, Group: "regional", Targets: targets}
	result, err := repository.ExecuteBulk(ctx, w1, userID, "group-once", RequestHash(request), request, time.Now().UTC())
	if err != nil || result.Replayed || len(result.Accounts) != 2 {
		t.Fatalf("bulk result=%#v err=%v", result, err)
	}
	replay, err := repository.ExecuteBulk(ctx, w1, userID, "group-once", RequestHash(request), request, time.Now().UTC())
	if err != nil || !replay.Replayed {
		t.Fatalf("bulk replay=%#v err=%v", replay, err)
	}
	conflictRequest := request
	conflictRequest.Group = "other"
	if _, err = repository.ExecuteBulk(ctx, w1, userID, "group-once", RequestHash(conflictRequest), conflictRequest, time.Now().UTC()); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("idempotency conflict error=%v", err)
	}

	var activeCount, discontinuities int
	if err = db.SQL().QueryRowContext(ctx, `SELECT count(*) FROM media_account_assignment_history WHERE workspace_id = $1 AND effective_to IS NULL`, w1).Scan(&activeCount); err != nil || activeCount != 2 {
		t.Fatalf("active histories=%d err=%v", activeCount, err)
	}
	if err = db.SQL().QueryRowContext(ctx, `
		SELECT count(*) FROM (
			SELECT effective_to, lead(effective_from) OVER (PARTITION BY media_account_id ORDER BY effective_from, version) AS next_from
			FROM media_account_assignment_history WHERE workspace_id = $1
		) history WHERE effective_to IS NOT NULL AND effective_to <> next_from
	`, w1).Scan(&discontinuities); err != nil || discontinuities != 0 {
		t.Fatalf("history discontinuities=%d err=%v", discontinuities, err)
	}
	audits, err := repository.ListAuditLogs(ctx, w1, "", 50)
	if err != nil || len(audits) == 0 {
		t.Fatalf("audits=%d err=%v", len(audits), err)
	}
	for _, audit := range audits {
		encoded := fmt.Sprint(audit.Metadata)
		if strings.Contains(strings.ToLower(encoded), "credential") || strings.Contains(strings.ToLower(encoded), "hidden") {
			t.Fatalf("audit exposed credential material: %s", encoded)
		}
	}
}
