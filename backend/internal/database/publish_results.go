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

// SavePublishRiskObservation updates delayed risk evidence without changing the
// transport result. A restricted account update is committed in the same transaction.
func (db *DB) SavePublishRiskObservation(
	ctx context.Context,
	workspaceID string,
	jobID string,
	restrictedAccount *model.MediaAccount,
	observation map[string]any,
) error {
	if db == nil || db.conn == nil {
		return nil
	}
	if workspaceID == "" || observation["status"] == nil {
		return fmt.Errorf("publish risk observation requires workspace and status")
	}
	encoded, err := json.Marshal(nonNilAnyMap(observation))
	if err != nil {
		return fmt.Errorf("marshal publish risk observation: %w", err)
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin publish risk observation transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if jobID != "" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE publish_jobs
			SET attribution_metadata = jsonb_set(attribution_metadata, '{riskObservation}', $3::jsonb, true)
			WHERE workspace_id = $1 AND id = $2
		`, workspaceID, jobID, string(encoded)); err != nil {
			return fmt.Errorf("update publish job risk observation: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE publish_results
			SET response = jsonb_set(response, '{riskObservation}', $3::jsonb, true)
			WHERE workspace_id = $1 AND job_id = $2
		`, workspaceID, jobID, string(encoded)); err != nil {
			return fmt.Errorf("update publish result risk observation: %w", err)
		}
	}
	if restrictedAccount != nil {
		if restrictedAccount.WorkspaceID != workspaceID || restrictedAccount.ID == "" {
			return fmt.Errorf("restricted account lineage must match risk observation workspace")
		}
		riskCredentials := map[string]string{
			"publishRiskStatus":     restrictedAccount.CredentialMeta["publishRiskStatus"],
			"publishRiskObservedAt": restrictedAccount.CredentialMeta["publishRiskObservedAt"],
			"publishRiskJobId":      restrictedAccount.CredentialMeta["publishRiskJobId"],
		}
		credentialsJSON, err := json.Marshal(riskCredentials)
		if err != nil {
			return fmt.Errorf("marshal restricted account risk metadata: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE media_accounts
			SET health_status = $3,
			    health_notes = $4,
			    credentials = credentials || $5::jsonb,
			    updated_at = $6
			WHERE workspace_id = $1 AND id = $2
		`, workspaceID, restrictedAccount.ID, restrictedAccount.HealthStatus, restrictedAccount.HealthNotes, string(credentialsJSON), time.Now().UTC()); err != nil {
			return fmt.Errorf("update restricted media account: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit publish risk observation: %w", err)
	}
	return nil
}
