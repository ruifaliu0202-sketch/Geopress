package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"geopress/backend/internal/model"
)

const interruptedContentGenerationRunMessage = "generation interrupted by service restart"

type contentGenerationRunRowScanner interface {
	Scan(dest ...any) error
}

func (db *DB) CreateContentGenerationRun(ctx context.Context, run model.ContentGenerationRun) error {
	if db == nil || db.conn == nil {
		return nil
	}
	now := time.Now().UTC()
	if run.CreatedAt.IsZero() {
		run.CreatedAt = now
	}
	if run.UpdatedAt.IsZero() {
		run.UpdatedAt = run.CreatedAt
	}
	_, err := db.conn.ExecContext(ctx, `
		INSERT INTO content_generation_runs (
			id, workspace_id, user_id, status, request_snapshot, execution_plan_snapshot,
			trace_snapshot, content_id, error_message, last_event_sequence,
			started_at, finished_at, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6::jsonb, $7::jsonb, nullif($8, ''), $9, $10, $11, $12, $13, $14)
	`, run.ID, run.WorkspaceID, run.UserID, run.Status,
		normalizeJSONSnapshot(run.RequestSnapshot), normalizeJSONSnapshot(run.ExecutionPlanSnapshot), normalizeJSONSnapshot(run.TraceSnapshot),
		run.ContentID, run.ErrorMessage, run.LastEventSequence, run.StartedAt, run.FinishedAt, run.CreatedAt, run.UpdatedAt)
	return err
}

func (db *DB) ContentGenerationRunByID(ctx context.Context, workspaceID string, runID string) (model.ContentGenerationRun, bool, error) {
	if db == nil || db.conn == nil {
		return model.ContentGenerationRun{}, false, nil
	}
	row := db.conn.QueryRowContext(ctx, `
		SELECT id, workspace_id, user_id, status, request_snapshot::text, execution_plan_snapshot::text,
		       trace_snapshot::text, COALESCE(content_id, ''), error_message, last_event_sequence,
		       started_at, finished_at, created_at, updated_at
		FROM content_generation_runs
		WHERE workspace_id = $1 AND id = $2
	`, workspaceID, runID)
	run, err := scanContentGenerationRun(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ContentGenerationRun{}, false, nil
		}
		return model.ContentGenerationRun{}, false, err
	}
	return run, true, nil
}

func (db *DB) StartContentGenerationRun(ctx context.Context, workspaceID string, runID string, startedAt time.Time) (model.ContentGenerationRun, bool, error) {
	if db == nil || db.conn == nil {
		return model.ContentGenerationRun{}, false, nil
	}
	row := db.conn.QueryRowContext(ctx, `
		UPDATE content_generation_runs
		SET status = 'running', started_at = $3, updated_at = $3
		WHERE workspace_id = $1 AND id = $2 AND status = 'queued'
		RETURNING id, workspace_id, user_id, status, request_snapshot::text, execution_plan_snapshot::text,
		          trace_snapshot::text, COALESCE(content_id, ''), error_message, last_event_sequence,
		          started_at, finished_at, created_at, updated_at
	`, workspaceID, runID, startedAt)
	run, err := scanContentGenerationRun(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ContentGenerationRun{}, false, nil
		}
		return model.ContentGenerationRun{}, false, err
	}
	return run, true, nil
}

// 事件游标和事件记录必须在同一事务中提交，避免 SSE 重放出现重复或断档序号。
func (db *DB) AppendContentGenerationRunEvent(ctx context.Context, event model.ContentGenerationRunEvent, traceSnapshot json.RawMessage) (model.ContentGenerationRunEvent, bool, error) {
	if db == nil || db.conn == nil {
		return event, false, nil
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return model.ContentGenerationRunEvent{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	createdAt := event.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	if err := tx.QueryRowContext(ctx, `
		UPDATE content_generation_runs
		SET last_event_sequence = last_event_sequence + 1,
		    trace_snapshot = $3::jsonb,
		    updated_at = $4
		WHERE workspace_id = $1 AND id = $2 AND status IN ('queued', 'running')
		RETURNING last_event_sequence
	`, event.WorkspaceID, event.RunID, normalizeJSONSnapshot(traceSnapshot), createdAt).Scan(&event.Sequence); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ContentGenerationRunEvent{}, false, nil
		}
		return model.ContentGenerationRunEvent{}, false, err
	}
	event.CreatedAt = createdAt
	if err := insertContentGenerationRunEvent(ctx, tx, event); err != nil {
		return model.ContentGenerationRunEvent{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return model.ContentGenerationRunEvent{}, false, err
	}
	return event, true, nil
}

// 终态快照和终态事件原子可见，读取方不会观察到缺少结束事件的已完成任务。
func (db *DB) FinishContentGenerationRun(ctx context.Context, run model.ContentGenerationRun, event model.ContentGenerationRunEvent) (model.ContentGenerationRunEvent, bool, error) {
	if db == nil || db.conn == nil {
		return event, false, nil
	}
	if run.Status != model.ContentGenerationRunSucceeded && run.Status != model.ContentGenerationRunFailed {
		return model.ContentGenerationRunEvent{}, false, fmt.Errorf("invalid content generation terminal status %q", run.Status)
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return model.ContentGenerationRunEvent{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	finishedAt := run.UpdatedAt
	if run.FinishedAt != nil {
		finishedAt = *run.FinishedAt
	}
	if finishedAt.IsZero() {
		finishedAt = time.Now().UTC()
	}
	if err := tx.QueryRowContext(ctx, `
		UPDATE content_generation_runs
		SET status = $3,
		    trace_snapshot = $4::jsonb,
		    content_id = nullif($5, ''),
		    error_message = $6,
		    finished_at = $7,
		    updated_at = $7,
		    last_event_sequence = last_event_sequence + 1
		WHERE workspace_id = $1 AND id = $2 AND status IN ('queued', 'running')
		RETURNING last_event_sequence
	`, run.WorkspaceID, run.ID, run.Status, normalizeJSONSnapshot(run.TraceSnapshot), run.ContentID, run.ErrorMessage, finishedAt).Scan(&event.Sequence); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ContentGenerationRunEvent{}, false, nil
		}
		return model.ContentGenerationRunEvent{}, false, err
	}
	event.WorkspaceID = run.WorkspaceID
	event.RunID = run.ID
	if event.CreatedAt.IsZero() {
		event.CreatedAt = finishedAt
	}
	if err := insertContentGenerationRunEvent(ctx, tx, event); err != nil {
		return model.ContentGenerationRunEvent{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return model.ContentGenerationRunEvent{}, false, err
	}
	return event, true, nil
}

func (db *DB) ContentGenerationRunEvents(ctx context.Context, workspaceID string, runID string) ([]model.ContentGenerationRunEvent, error) {
	if db == nil || db.conn == nil {
		return []model.ContentGenerationRunEvent{}, nil
	}
	rows, err := db.conn.QueryContext(ctx, `
		SELECT id, workspace_id, run_id, type, payload::text, sequence, created_at
		FROM content_generation_run_events
		WHERE workspace_id = $1 AND run_id = $2
		ORDER BY sequence ASC
	`, workspaceID, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.ContentGenerationRunEvent{}
	for rows.Next() {
		var item model.ContentGenerationRunEvent
		var payload string
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.RunID, &item.Type, &payload, &item.Sequence, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.Payload = json.RawMessage(payload)
		items = append(items, item)
	}
	return items, rows.Err()
}

// 服务重启后不自动重放 AI 生成，避免同一请求产生重复草稿；遗留任务以失败终态收敛。
func (db *DB) RecoverInterruptedContentGenerationRuns(ctx context.Context, recoveredAt time.Time) (int, error) {
	if db == nil || db.conn == nil {
		return 0, nil
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, `
		SELECT id, workspace_id, last_event_sequence
		FROM content_generation_runs
		WHERE status IN ('queued', 'running')
		ORDER BY created_at ASC, id ASC
		FOR UPDATE
	`)
	if err != nil {
		return 0, err
	}
	type interruptedRun struct {
		id          string
		workspaceID string
		sequence    int
	}
	items := []interruptedRun{}
	for rows.Next() {
		var item interruptedRun
		if err := rows.Scan(&item.id, &item.workspaceID, &item.sequence); err != nil {
			_ = rows.Close()
			return 0, err
		}
		items = append(items, item)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	payload, err := json.Marshal(map[string]any{"error": interruptedContentGenerationRunMessage})
	if err != nil {
		return 0, err
	}
	for index, item := range items {
		sequence := item.sequence + 1
		if _, err := tx.ExecContext(ctx, `
			UPDATE content_generation_runs
			SET status = 'failed', error_message = $3, finished_at = $4, updated_at = $4, last_event_sequence = $5
			WHERE workspace_id = $1 AND id = $2 AND status IN ('queued', 'running')
		`, item.workspaceID, item.id, interruptedContentGenerationRunMessage, recoveredAt, sequence); err != nil {
			return 0, err
		}
		event := model.ContentGenerationRunEvent{
			ID:          fmt.Sprintf("cge_recovery_%d_%s", recoveredAt.UnixNano()+int64(index), item.id),
			WorkspaceID: item.workspaceID,
			RunID:       item.id,
			Type:        "failed",
			Payload:     payload,
			Sequence:    sequence,
			CreatedAt:   recoveredAt,
		}
		if err := insertContentGenerationRunEvent(ctx, tx, event); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(items), nil
}

func insertContentGenerationRunEvent(ctx context.Context, execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, event model.ContentGenerationRunEvent) error {
	_, err := execer.ExecContext(ctx, `
		INSERT INTO content_generation_run_events (id, workspace_id, run_id, type, payload, sequence, created_at)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7)
	`, event.ID, event.WorkspaceID, event.RunID, event.Type, normalizeJSONSnapshot(event.Payload), event.Sequence, event.CreatedAt)
	return err
}

func scanContentGenerationRun(row contentGenerationRunRowScanner) (model.ContentGenerationRun, error) {
	var run model.ContentGenerationRun
	var status string
	var requestSnapshot string
	var executionPlanSnapshot string
	var traceSnapshot string
	var startedAt sql.NullTime
	var finishedAt sql.NullTime
	if err := row.Scan(
		&run.ID, &run.WorkspaceID, &run.UserID, &status,
		&requestSnapshot, &executionPlanSnapshot, &traceSnapshot,
		&run.ContentID, &run.ErrorMessage, &run.LastEventSequence,
		&startedAt, &finishedAt, &run.CreatedAt, &run.UpdatedAt,
	); err != nil {
		return model.ContentGenerationRun{}, err
	}
	run.Status = model.ContentGenerationRunStatus(status)
	run.RequestSnapshot = json.RawMessage(requestSnapshot)
	run.ExecutionPlanSnapshot = json.RawMessage(executionPlanSnapshot)
	run.TraceSnapshot = json.RawMessage(traceSnapshot)
	if startedAt.Valid {
		value := startedAt.Time
		run.StartedAt = &value
	}
	if finishedAt.Valid {
		value := finishedAt.Time
		run.FinishedAt = &value
	}
	return run, nil
}

func normalizeJSONSnapshot(value json.RawMessage) string {
	if len(value) == 0 || !json.Valid(value) {
		return "{}"
	}
	return string(value)
}
