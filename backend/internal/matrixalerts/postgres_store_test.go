package matrixalerts

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"geopress/backend/internal/database"
)

func TestPostgresStoreTenantDedupeOptimisticMutationAndAtomicEvidence(t *testing.T) {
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
	suffix := fmt.Sprintf("alerts_%d", time.Now().UnixNano())
	w1, w2 := "w1_"+suffix, "w2_"+suffix
	u1, u2 := "u1_"+suffix, "u2_"+suffix
	for _, fixture := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users (id,name,email,password_hash) VALUES ($1,'Alert User 1',$2,'x'),($3,'Alert User 2',$4,'x')`, []any{u1, u1 + "@example.test", u2, u2 + "@example.test"}},
		{`INSERT INTO workspaces (id,name,type) VALUES ($1,'Alert W1','company'),($2,'Alert W2','company')`, []any{w1, w2}},
		{`INSERT INTO workspace_members (workspace_id,user_id,role) VALUES ($1,$2,'admin'),($3,$4,'admin')`, []any{w1, u1, w2, u2}},
	} {
		if _, err = db.SQL().ExecContext(ctx, fixture.query, fixture.args...); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = db.SQL().ExecContext(cleanup, `DELETE FROM workspaces WHERE id IN ($1,$2)`, w1, w2)
		_, _ = db.SQL().ExecContext(cleanup, `DELETE FROM users WHERE id IN ($1,$2)`, u1, u2)
	})

	store := NewPostgresStore(db)
	now := time.Now().UTC()
	decision := Decision{WorkspaceID: w1, RuleType: RuleSyncExhausted, ResourceType: "media_account", ResourceID: "account-fixture",
		State: DecisionActive, Severity: SeverityCritical, Title: "sync failed", DedupeKey: "sync:account-fixture", Fingerprint: "fingerprint-one", Evidence: map[string]any{"attempt": 3}}
	decision.RuleState = newRuleState(decision, now)
	decision.RuleState.LastDecision = DecisionActive
	decision.RuleState.LastFingerprint = decision.Fingerprint

	var wg sync.WaitGroup
	errorsCh := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errorsCh <- store.ApplyDecisions(context.Background(), []Decision{decision}, now)
		}()
	}
	wg.Wait()
	close(errorsCh)
	for applyErr := range errorsCh {
		if applyErr != nil {
			t.Fatalf("concurrent apply: %v", applyErr)
		}
	}
	page, err := store.List(ctx, w1, Filter{})
	if err != nil || len(page.Items) != 1 || page.Items[0].OccurrenceCount != 1 {
		t.Fatalf("dedupe page=%#v err=%v", page, err)
	}
	alert := page.Items[0]
	if _, err = store.Get(ctx, w2, alert.ID); !errors.Is(err, ErrAlertNotFound) {
		t.Fatalf("cross tenant get=%v", err)
	}
	if _, err = store.Mutate(ctx, Mutation{Action: "resolve", WorkspaceID: w2, AlertID: alert.ID, ActorUserID: u2, ExpectedVersion: 1}, now); !errors.Is(err, ErrAlertNotFound) {
		t.Fatalf("cross tenant mutate=%v", err)
	}
	if _, err = store.Mutate(ctx, Mutation{Action: "resolve", WorkspaceID: w1, AlertID: alert.ID, ActorUserID: u1, ExpectedVersion: 99}, now); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("stale mutation=%v", err)
	}
	if _, err = store.Mutate(ctx, Mutation{Action: "assign", WorkspaceID: w1, AlertID: alert.ID, ActorUserID: u1, AssigneeUserID: u2, ExpectedVersion: 1}, now); !errors.Is(err, ErrAssigneeNotFound) {
		t.Fatalf("cross workspace assignee=%v", err)
	}
	assigned, err := store.Mutate(ctx, Mutation{Action: "assign", WorkspaceID: w1, AlertID: alert.ID, ActorUserID: u1, AssigneeUserID: u1, ExpectedVersion: 1}, now)
	if err != nil || assigned.Version != 2 || assigned.AssigneeUserID != u1 {
		t.Fatalf("assigned=%#v err=%v", assigned, err)
	}
	events, err := store.Events(ctx, w1, alert.ID)
	if err != nil || len(events) != 2 {
		t.Fatalf("events=%#v err=%v", events, err)
	}
	var alertCount, eventCount, stateCount int
	if err = db.SQL().QueryRowContext(ctx, `SELECT (SELECT count(*) FROM matrix_alerts WHERE workspace_id=$1), (SELECT count(*) FROM matrix_alert_events WHERE workspace_id=$1), (SELECT count(*) FROM matrix_alert_rule_states WHERE workspace_id=$1)`, w1).Scan(&alertCount, &eventCount, &stateCount); err != nil {
		t.Fatal(err)
	}
	if alertCount != 1 || eventCount != 2 || stateCount != 1 {
		t.Fatalf("durable counts alerts=%d events=%d states=%d", alertCount, eventCount, stateCount)
	}
}
