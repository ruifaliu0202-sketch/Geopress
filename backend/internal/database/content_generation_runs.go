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
			id, workspace_id, user_id, idempotency_key, request_hash, status, request_snapshot, execution_plan_snapshot,
			trace_snapshot, content_id, error_message, last_event_sequence,
			started_at, finished_at, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8::jsonb, $9::jsonb, nullif($10, ''), $11, $12, $13, $14, $15, $16)
	`, run.ID, run.WorkspaceID, run.UserID, run.IdempotencyKey, run.RequestHash, run.Status,
		normalizeJSONSnapshot(run.RequestSnapshot), normalizeJSONSnapshot(run.ExecutionPlanSnapshot), normalizeJSONSnapshot(run.TraceSnapshot),
		run.ContentID, run.ErrorMessage, run.LastEventSequence, run.StartedAt, run.FinishedAt, run.CreatedAt, run.UpdatedAt)
	return err
}

// 同一用户在同一工作区内重试相同请求时复用原任务；唯一索引负责串行化并发接收。
func (db *DB) CreateOrGetContentGenerationRun(ctx context.Context, run model.ContentGenerationRun) (model.ContentGenerationRun, bool, bool, error) {
	if db == nil || db.conn == nil {
		return run, false, false, nil
	}
	if run.IdempotencyKey == "" {
		return model.ContentGenerationRun{}, false, false, errors.New("content generation idempotency key is required")
	}
	now := time.Now().UTC()
	if run.CreatedAt.IsZero() {
		run.CreatedAt = now
	}
	if run.UpdatedAt.IsZero() {
		run.UpdatedAt = run.CreatedAt
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return model.ContentGenerationRun{}, false, false, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO content_generation_runs (
			id, workspace_id, user_id, idempotency_key, request_hash, status,
			request_snapshot, execution_plan_snapshot, trace_snapshot, content_id,
			error_message, last_event_sequence, started_at, finished_at, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8::jsonb, $9::jsonb, nullif($10, ''), $11, $12, $13, $14, $15, $16)
		ON CONFLICT (workspace_id, user_id, idempotency_key) WHERE idempotency_key <> '' DO NOTHING
	`, run.ID, run.WorkspaceID, run.UserID, run.IdempotencyKey, run.RequestHash, run.Status,
		normalizeJSONSnapshot(run.RequestSnapshot), normalizeJSONSnapshot(run.ExecutionPlanSnapshot), normalizeJSONSnapshot(run.TraceSnapshot),
		run.ContentID, run.ErrorMessage, run.LastEventSequence, run.StartedAt, run.FinishedAt, run.CreatedAt, run.UpdatedAt)
	if err != nil {
		return model.ContentGenerationRun{}, false, false, err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return model.ContentGenerationRun{}, false, false, err
	}
	if rowsAffected == 1 {
		if err := tx.Commit(); err != nil {
			return model.ContentGenerationRun{}, false, false, err
		}
		return run, true, false, nil
	}
	existing, err := scanContentGenerationRun(tx.QueryRowContext(ctx, `
		SELECT id, workspace_id, user_id, idempotency_key, request_hash, status,
		       request_snapshot::text, execution_plan_snapshot::text, trace_snapshot::text,
		       COALESCE(content_id, ''), error_message, last_event_sequence,
		       started_at, finished_at, created_at, updated_at
		FROM content_generation_runs
		WHERE workspace_id = $1 AND user_id = $2 AND idempotency_key = $3
	`, run.WorkspaceID, run.UserID, run.IdempotencyKey))
	if err != nil {
		return model.ContentGenerationRun{}, false, false, err
	}
	if err := tx.Commit(); err != nil {
		return model.ContentGenerationRun{}, false, false, err
	}
	return existing, false, existing.RequestHash != run.RequestHash, nil
}

func (db *DB) ContentGenerationRunByID(ctx context.Context, workspaceID string, runID string) (model.ContentGenerationRun, bool, error) {
	if db == nil || db.conn == nil {
		return model.ContentGenerationRun{}, false, nil
	}
	row := db.conn.QueryRowContext(ctx, `
		SELECT id, workspace_id, user_id, idempotency_key, request_hash, status,
		       request_snapshot::text, execution_plan_snapshot::text, trace_snapshot::text,
		       COALESCE(content_id, ''), error_message, last_event_sequence,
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
		RETURNING id, workspace_id, user_id, idempotency_key, request_hash, status,
		          request_snapshot::text, execution_plan_snapshot::text, trace_snapshot::text,
		          COALESCE(content_id, ''), error_message, last_event_sequence,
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

// 取消只允许 active -> canceled；终态重复取消返回原快照且不追加重复事件。
func (db *DB) CancelContentGenerationRun(ctx context.Context, workspaceID string, runID string, canceledAt time.Time, event model.ContentGenerationRunEvent) (model.ContentGenerationRun, model.ContentGenerationRunEvent, bool, bool, error) {
	if db == nil || db.conn == nil {
		return model.ContentGenerationRun{}, model.ContentGenerationRunEvent{}, false, false, nil
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return model.ContentGenerationRun{}, model.ContentGenerationRunEvent{}, false, false, err
	}
	defer func() { _ = tx.Rollback() }()
	run, err := scanContentGenerationRun(tx.QueryRowContext(ctx, `
		SELECT id, workspace_id, user_id, idempotency_key, request_hash, status,
		       request_snapshot::text, execution_plan_snapshot::text, trace_snapshot::text,
		       COALESCE(content_id, ''), error_message, last_event_sequence,
		       started_at, finished_at, created_at, updated_at
		FROM content_generation_runs
		WHERE workspace_id = $1 AND id = $2
		FOR UPDATE
	`, workspaceID, runID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ContentGenerationRun{}, model.ContentGenerationRunEvent{}, false, false, nil
		}
		return model.ContentGenerationRun{}, model.ContentGenerationRunEvent{}, false, false, err
	}
	if run.Status != model.ContentGenerationRunQueued && run.Status != model.ContentGenerationRunRunning {
		if err := tx.Commit(); err != nil {
			return model.ContentGenerationRun{}, model.ContentGenerationRunEvent{}, false, false, err
		}
		return run, model.ContentGenerationRunEvent{}, false, true, nil
	}
	message := "generation canceled by user"
	event.WorkspaceID = workspaceID
	event.RunID = runID
	event.Type = "canceled"
	event.Sequence = run.LastEventSequence + 1
	if event.CreatedAt.IsZero() {
		event.CreatedAt = canceledAt
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE content_generation_runs
		SET status = 'canceled', error_message = $3, finished_at = $4,
		    updated_at = $4, last_event_sequence = $5
		WHERE workspace_id = $1 AND id = $2 AND status IN ('queued', 'running')
	`, workspaceID, runID, message, canceledAt, event.Sequence); err != nil {
		return model.ContentGenerationRun{}, model.ContentGenerationRunEvent{}, false, false, err
	}
	if err := insertContentGenerationRunEvent(ctx, tx, event); err != nil {
		return model.ContentGenerationRun{}, model.ContentGenerationRunEvent{}, false, false, err
	}
	if err := tx.Commit(); err != nil {
		return model.ContentGenerationRun{}, model.ContentGenerationRunEvent{}, false, false, err
	}
	run.Status = model.ContentGenerationRunCanceled
	run.ErrorMessage = message
	run.FinishedAt = &canceledAt
	run.UpdatedAt = canceledAt
	run.LastEventSequence = event.Sequence
	return run, event, true, true, nil
}

func (db *DB) ContentGenerationRunEvents(ctx context.Context, workspaceID string, runID string, afterSequence ...int) ([]model.ContentGenerationRunEvent, error) {
	if db == nil || db.conn == nil {
		return []model.ContentGenerationRunEvent{}, nil
	}
	cursor := 0
	if len(afterSequence) > 0 && afterSequence[0] > 0 {
		cursor = afterSequence[0]
	}
	rows, err := db.conn.QueryContext(ctx, `
		SELECT id, workspace_id, run_id, type, payload::text, sequence, created_at
		FROM content_generation_run_events
		WHERE workspace_id = $1 AND run_id = $2 AND sequence > $3
		ORDER BY sequence ASC
	`, workspaceID, runID, cursor)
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
		&run.ID, &run.WorkspaceID, &run.UserID, &run.IdempotencyKey, &run.RequestHash, &status,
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
