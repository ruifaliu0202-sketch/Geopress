package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"geopress/backend/internal/model"

	"github.com/jackc/pgx/v5/pgconn"
)

var ErrVariantPublishScheduleConflict = errors.New("content variant publish schedule target already exists")

func (db *DB) VariantPublishBatchByIdempotency(ctx context.Context, workspaceID, userID, idempotencyKey string) (model.VariantPublishBatch, bool, error) {
	if db == nil || db.conn == nil {
		return model.VariantPublishBatch{}, false, nil
	}
	return variantPublishBatchByIdempotency(ctx, db.conn, workspaceID, userID, idempotencyKey)
}

// SaveVariantPublishBatch commits every accepted schedule/job pair and its replay snapshot together.
func (db *DB) SaveVariantPublishBatch(
	ctx context.Context,
	batch model.VariantPublishBatch,
	schedules []model.PublishSchedule,
	jobs []model.PublishJob,
	variants []model.ContentVariant,
) (model.VariantPublishBatch, bool, bool, error) {
	if db == nil || db.conn == nil {
		return batch, false, false, nil
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return model.VariantPublishBatch{}, false, false, fmt.Errorf("begin variant publish batch transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	requestSnapshot := batch.RequestSnapshot
	if len(requestSnapshot) == 0 {
		requestSnapshot = []byte("{}")
	}
	outcomes, err := json.Marshal(batch.Outcomes)
	if err != nil {
		return model.VariantPublishBatch{}, false, false, fmt.Errorf("marshal variant publish batch outcomes: %w", err)
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO variant_publish_batches (
			id, workspace_id, user_id, idempotency_key, request_hash,
			request_snapshot, outcomes, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7::jsonb, $8, $9)
		ON CONFLICT (workspace_id, user_id, idempotency_key) DO NOTHING
	`, batch.ID, batch.WorkspaceID, batch.UserID, batch.IdempotencyKey, batch.RequestHash,
		string(requestSnapshot), string(outcomes), batch.CreatedAt, batch.UpdatedAt)
	if err != nil {
		return model.VariantPublishBatch{}, false, false, fmt.Errorf("insert variant publish batch: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return model.VariantPublishBatch{}, false, false, fmt.Errorf("inspect variant publish batch insert: %w", err)
	}
	if rows == 0 {
		existing, found, loadErr := variantPublishBatchByIdempotency(ctx, tx, batch.WorkspaceID, batch.UserID, batch.IdempotencyKey)
		if loadErr != nil {
			return model.VariantPublishBatch{}, false, false, loadErr
		}
		if !found {
			return model.VariantPublishBatch{}, false, false, errors.New("variant publish batch conflict could not be loaded")
		}
		return existing, existing.RequestHash == batch.RequestHash, existing.RequestHash != batch.RequestHash, nil
	}
	for _, schedule := range schedules {
		if err := savePublishScheduleTx(ctx, tx, schedule); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.ConstraintName == "uq_publish_schedules_variant_target_time" {
				return model.VariantPublishBatch{}, false, false, ErrVariantPublishScheduleConflict
			}
			return model.VariantPublishBatch{}, false, false, fmt.Errorf("save variant publish schedule: %w", err)
		}
	}
	for _, job := range jobs {
		if err := savePublishJobTx(ctx, tx, job); err != nil {
			return model.VariantPublishBatch{}, false, false, fmt.Errorf("save variant publish job: %w", err)
		}
	}
	for _, variant := range variants {
		if _, err := tx.ExecContext(ctx, `
			UPDATE content_variants
			SET status = $3, updated_at = $4
			WHERE workspace_id = $1 AND id = $2
		`, variant.WorkspaceID, variant.ID, variant.Status, variant.UpdatedAt); err != nil {
			return model.VariantPublishBatch{}, false, false, fmt.Errorf("mark content variant scheduled: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return model.VariantPublishBatch{}, false, false, fmt.Errorf("commit variant publish batch: %w", err)
	}
	return batch, false, false, nil
}

func (db *DB) PublishSchedulesByWorkspace(ctx context.Context, workspaceID string) ([]model.PublishSchedule, error) {
	if db == nil || db.conn == nil {
		return []model.PublishSchedule{}, nil
	}
	rows, err := db.conn.QueryContext(ctx, `
		SELECT id, workspace_id, name, COALESCE(content_id, ''), COALESCE(content_variant_id, ''),
		       COALESCE(variant_publish_batch_id, ''), media_account_id, frequency, next_run_at, enabled, created_at
		FROM publish_schedules
		WHERE workspace_id = $1
		ORDER BY next_run_at ASC, id ASC
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list workspace publish schedules: %w", err)
	}
	defer rows.Close()
	items := []model.PublishSchedule{}
	for rows.Next() {
		var item model.PublishSchedule
		var frequency string
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.ContentID, &item.ContentVariantID, &item.VariantPublishBatchID, &item.MediaAccountID, &frequency, &item.NextRunAt, &item.Enabled, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan workspace publish schedule: %w", err)
		}
		item.Frequency = model.PublishScheduleFrequency(frequency)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list workspace publish schedules: %w", err)
	}
	return items, nil
}

func (db *DB) SavePublishJobWithContentAndVariant(ctx context.Context, job model.PublishJob, content model.Content, variant model.ContentVariant) error {
	if db == nil || db.conn == nil {
		return nil
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin publish attribution transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := savePublishJobTx(ctx, tx, job); err != nil {
		return err
	}
	if err := saveContentTx(ctx, tx, content); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE content_variants
		SET status = $3, updated_at = $4
		WHERE workspace_id = $1 AND id = $2
	`, variant.WorkspaceID, variant.ID, variant.Status, variant.UpdatedAt); err != nil {
		return fmt.Errorf("update published content variant: %w", err)
	}
	return tx.Commit()
}

type variantPublishBatchQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func variantPublishBatchByIdempotency(ctx context.Context, queryer variantPublishBatchQueryer, workspaceID, userID, idempotencyKey string) (model.VariantPublishBatch, bool, error) {
	var batch model.VariantPublishBatch
	var requestSnapshot string
	var outcomes string
	err := queryer.QueryRowContext(ctx, `
		SELECT id, workspace_id, user_id, idempotency_key, request_hash,
		       request_snapshot::text, outcomes::text, created_at, updated_at
		FROM variant_publish_batches
		WHERE workspace_id = $1 AND user_id = $2 AND idempotency_key = $3
	`, workspaceID, userID, idempotencyKey).Scan(
		&batch.ID, &batch.WorkspaceID, &batch.UserID, &batch.IdempotencyKey, &batch.RequestHash,
		&requestSnapshot, &outcomes, &batch.CreatedAt, &batch.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.VariantPublishBatch{}, false, nil
	}
	if err != nil {
		return model.VariantPublishBatch{}, false, fmt.Errorf("load variant publish batch: %w", err)
	}
	batch.RequestSnapshot = json.RawMessage(requestSnapshot)
	if err := json.Unmarshal([]byte(outcomes), &batch.Outcomes); err != nil {
		return model.VariantPublishBatch{}, false, fmt.Errorf("decode variant publish batch outcomes: %w", err)
	}
	if batch.Outcomes == nil {
		batch.Outcomes = []model.VariantPublishBatchOutcome{}
	}
	return batch, true, nil
}
