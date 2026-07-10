package database

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"geopress/backend/internal/model"
	"geopress/backend/internal/repository"
)

// SavePublishCompletion keeps the succeeded job, canonical content, optional channel
// variant and final platform result in one transaction.
func (db *DB) SavePublishCompletion(ctx context.Context, job model.PublishJob, content model.Content, variant model.ContentVariant, result model.PublishResultRecord) error {
	if db == nil || db.conn == nil {
		return nil
	}
	if job.ID == "" || job.WorkspaceID == "" || result.ID == "" || result.JobID != job.ID || result.WorkspaceID != job.WorkspaceID || result.MediaAccountID != job.MediaAccountID {
		return fmt.Errorf("publish completion job and result lineage must match")
	}
	if content.ID != "" && content.WorkspaceID != job.WorkspaceID {
		return fmt.Errorf("publish completion content workspace must match job workspace")
	}
	if variant.ID != "" && variant.WorkspaceID != job.WorkspaceID {
		return fmt.Errorf("publish completion variant workspace must match job workspace")
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin publish completion transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := savePublishJobTx(ctx, tx, job); err != nil {
		return err
	}
	if content.ID != "" {
		if err := saveContentTx(ctx, tx, content); err != nil {
			return err
		}
	}
	if variant.ID != "" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE content_variants
			SET status = $3, updated_at = $4
			WHERE workspace_id = $1 AND id = $2
		`, variant.WorkspaceID, variant.ID, variant.Status, variant.UpdatedAt); err != nil {
			return fmt.Errorf("update completed content variant: %w", err)
		}
	}
	if err := savePublishResult(ctx, tx, result); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit publish completion transaction: %w", err)
	}
	return nil
}

func savePublishResult(ctx context.Context, queryer repository.Queryer, item model.PublishResultRecord) error {
	createdAt := item.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	response, err := json.Marshal(nonNilAnyMap(item.Response))
	if err != nil {
		return fmt.Errorf("marshal publish result response: %w", err)
	}
	_, err = queryer.ExecContext(ctx, `
		INSERT INTO publish_results (
			id, workspace_id, job_id, media_account_id, status,
			external_url, external_id, response, error_message, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9, $10)
		ON CONFLICT (id) DO UPDATE SET
			status = EXCLUDED.status,
			external_url = EXCLUDED.external_url,
			external_id = EXCLUDED.external_id,
			response = EXCLUDED.response,
			error_message = EXCLUDED.error_message,
			created_at = EXCLUDED.created_at
	`, item.ID, item.WorkspaceID, item.JobID, item.MediaAccountID, item.Status,
		item.ExternalURL, item.ExternalID, string(response), item.ErrorMessage, createdAt)
	if err != nil {
		return fmt.Errorf("save publish result: %w", err)
	}
	return nil
}
