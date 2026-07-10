package database

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestNormalizeJSONSnapshot(t *testing.T) {
	if got := normalizeJSONSnapshot(nil); got != "{}" {
		t.Fatalf("nil snapshot = %q, want {}", got)
	}
	if got := normalizeJSONSnapshot(json.RawMessage(`not-json`)); got != "{}" {
		t.Fatalf("invalid snapshot = %q, want {}", got)
	}
	if got := normalizeJSONSnapshot(json.RawMessage(`{"tier":"vip"}`)); got != `{"tier":"vip"}` {
		t.Fatalf("valid snapshot = %q", got)
	}
}

func TestContentGenerationRunPersistenceAndRecovery(t *testing.T) {
	databaseURL := os.Getenv("GEOPRESS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("GEOPRESS_TEST_DATABASE_URL is not configured")
	}
	db, err := Open(databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	defer func() { _ = db.Close() }()

	ctx := context.Background()
	suffix := time.Now().UTC().Format("20060102150405.000000000")
	userID := "usr_cgr_" + suffix
	workspaceID := "wks_cgr_" + suffix
	otherWorkspaceID := "wks_cgr_other_" + suffix
	if _, err := db.SQL().ExecContext(ctx, `
		INSERT INTO users (id, name, email, password_hash)
		VALUES ($1, 'Generation Run Test', $2, 'disabled')
	`, userID, userID+"@example.invalid"); err != nil {
		t.Fatalf("insert user fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.SQL().ExecContext(context.Background(), `DELETE FROM workspaces WHERE id IN ($1, $2)`, workspaceID, otherWorkspaceID)
		_, _ = db.SQL().ExecContext(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})
	if _, err := db.SQL().ExecContext(ctx, `
		INSERT INTO workspaces (id, name, type) VALUES ($1, 'Generation Run Test', 'personal'), ($2, 'Other', 'personal')
	`, workspaceID, otherWorkspaceID); err != nil {
		t.Fatalf("insert workspace fixtures: %v", err)
	}
	now := time.Now().UTC()
	requestSnapshot := json.RawMessage(`{"keywords":["durable run"],"knowledgeScope":{"mode":"none"}}`)
	planSnapshot := json.RawMessage(`{"subscriptionTier":"vip","pipeline":{"qualityCheck":true,"rewriteRounds":1}}`)
	traceSnapshot := json.RawMessage(`{"subscriptionTier":"vip","pipeline":{"qualityCheck":true,"rewriteRounds":1},"steps":[],"warnings":[],"retrievedKnowledgeIds":[]}`)
	run := model.ContentGenerationRun{
		ID:                    "cgr_success_" + suffix,
		WorkspaceID:           workspaceID,
		UserID:                userID,
		Status:                model.ContentGenerationRunQueued,
		RequestSnapshot:       requestSnapshot,
		ExecutionPlanSnapshot: planSnapshot,
		TraceSnapshot:         traceSnapshot,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if err := db.CreateContentGenerationRun(ctx, run); err != nil {
		t.Fatalf("create generation run: %v", err)
	}
	if _, found, err := db.ContentGenerationRunByID(ctx, otherWorkspaceID, run.ID); err != nil || found {
		t.Fatalf("cross-workspace run lookup found=%v err=%v", found, err)
	}
	started, transitioned, err := db.StartContentGenerationRun(ctx, workspaceID, run.ID, now.Add(time.Second))
	if err != nil || !transitioned || started.Status != model.ContentGenerationRunRunning {
		t.Fatalf("start run transitioned=%v err=%v run=%#v", transitioned, err, started)
	}
	firstEvent, appended, err := db.AppendContentGenerationRunEvent(ctx, model.ContentGenerationRunEvent{
		ID:          "cge_step_" + suffix,
		WorkspaceID: workspaceID,
		RunID:       run.ID,
		Type:        "step",
		Payload:     json.RawMessage(`{"step":{"id":"draft_generation","status":"running"}}`),
		CreatedAt:   now.Add(2 * time.Second),
	}, traceSnapshot)
	if err != nil || !appended || firstEvent.Sequence != 1 {
		t.Fatalf("append event appended=%v err=%v event=%#v", appended, err, firstEvent)
	}
	contentID := "cnt_cgr_" + suffix
	if _, err := db.SQL().ExecContext(ctx, `
		INSERT INTO contents (id, workspace_id, title, body, status, source)
		VALUES ($1, $2, 'Durable draft', 'Persisted body', 'draft', 'test')
	`, contentID, workspaceID); err != nil {
		t.Fatalf("insert content fixture: %v", err)
	}
	finishedAt := now.Add(3 * time.Second)
	terminalEvent, transitioned, err := db.FinishContentGenerationRun(ctx, model.ContentGenerationRun{
		ID:            run.ID,
		WorkspaceID:   workspaceID,
		Status:        model.ContentGenerationRunSucceeded,
		TraceSnapshot: traceSnapshot,
		ContentID:     contentID,
		FinishedAt:    &finishedAt,
		UpdatedAt:     finishedAt,
	}, model.ContentGenerationRunEvent{
		ID:        "cge_done_" + suffix,
		Type:      "done",
		Payload:   json.RawMessage(`{"content":{"id":"` + contentID + `"}}`),
		CreatedAt: finishedAt,
	})
	if err != nil || !transitioned || terminalEvent.Sequence != 2 {
		t.Fatalf("finish run transitioned=%v err=%v event=%#v", transitioned, err, terminalEvent)
	}
	loaded, found, err := db.ContentGenerationRunByID(ctx, workspaceID, run.ID)
	if err != nil || !found {
		t.Fatalf("load run found=%v err=%v", found, err)
	}
	if loaded.Status != model.ContentGenerationRunSucceeded || loaded.ContentID != contentID || loaded.LastEventSequence != 2 {
		t.Fatalf("unexpected terminal run: %#v", loaded)
	}
	assertJSONEqual(t, loaded.RequestSnapshot, requestSnapshot)
	assertJSONEqual(t, loaded.ExecutionPlanSnapshot, planSnapshot)
	events, err := db.ContentGenerationRunEvents(ctx, workspaceID, run.ID)
	if err != nil || len(events) != 2 || events[0].Sequence != 1 || events[1].Sequence != 2 || events[1].Type != "done" {
		t.Fatalf("unexpected event replay err=%v events=%#v", err, events)
	}
	if crossWorkspaceEvents, err := db.ContentGenerationRunEvents(ctx, otherWorkspaceID, run.ID); err != nil || len(crossWorkspaceEvents) != 0 {
		t.Fatalf("cross-workspace events err=%v events=%#v", err, crossWorkspaceEvents)
	}

	interruptedIDs := []string{"cgr_queued_" + suffix, "cgr_running_" + suffix}
	for _, runID := range interruptedIDs {
		if err := db.CreateContentGenerationRun(ctx, model.ContentGenerationRun{
			ID: runID, WorkspaceID: workspaceID, UserID: userID, Status: model.ContentGenerationRunQueued,
			RequestSnapshot: requestSnapshot, ExecutionPlanSnapshot: planSnapshot, TraceSnapshot: traceSnapshot,
			CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("create interrupted run %s: %v", runID, err)
		}
	}
	if _, transitioned, err := db.StartContentGenerationRun(ctx, workspaceID, interruptedIDs[1], now.Add(time.Second)); err != nil || !transitioned {
		t.Fatalf("start interrupted run transitioned=%v err=%v", transitioned, err)
	}
	recoveredAt := now.Add(4 * time.Second)
	recovered, err := db.RecoverInterruptedContentGenerationRuns(ctx, recoveredAt)
	if err != nil || recovered != 2 {
		t.Fatalf("recover interrupted runs count=%d err=%v", recovered, err)
	}
	for _, runID := range interruptedIDs {
		loaded, found, err := db.ContentGenerationRunByID(ctx, workspaceID, runID)
		if err != nil || !found || loaded.Status != model.ContentGenerationRunFailed || loaded.ErrorMessage != interruptedContentGenerationRunMessage {
			t.Fatalf("recovered run %s found=%v err=%v run=%#v", runID, found, err, loaded)
		}
		events, err := db.ContentGenerationRunEvents(ctx, workspaceID, runID)
		if err != nil || len(events) != 1 || events[0].Type != "failed" || events[0].Sequence != 1 {
			t.Fatalf("recovery events for %s err=%v events=%#v", runID, err, events)
		}
	}
}

func assertJSONEqual(t *testing.T, actual json.RawMessage, expected json.RawMessage) {
	t.Helper()
	var actualValue any
	var expectedValue any
	if err := json.Unmarshal(actual, &actualValue); err != nil {
		t.Fatalf("unmarshal actual JSON: %v", err)
	}
	if err := json.Unmarshal(expected, &expectedValue); err != nil {
		t.Fatalf("unmarshal expected JSON: %v", err)
	}
	if !reflect.DeepEqual(actualValue, expectedValue) {
		t.Fatalf("JSON mismatch: actual=%s expected=%s", actual, expected)
	}
}
