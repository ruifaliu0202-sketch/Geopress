package database

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"geopress/backend/internal/model"
)

const mediaAccountSyncJobColumns = `
	id, workspace_id, media_account_id, platform_id, COALESCE(requested_by_user_id, ''),
	sync_type, status, requested_at, started_at, finished_at, idempotency_key,
	request_payload::text, request_hash, result_summary::text, error_message,
	attempt_count, max_attempts, last_attempt_at, next_attempt_at,
	lease_owner, lease_token, lease_expires_at, last_error_code,
	attempt_history::text, created_at, updated_at`

type syncJobRowScanner interface {
	Scan(...any) error
}

const activePublishRiskHealthNote = "平台后续观察确认账号发布能力受限，自动发布已暂停。"

func protectActivePublishRiskHealth(account model.MediaAccount) model.MediaAccount {
	if strings.EqualFold(strings.TrimSpace(account.CredentialMeta["publishRiskStatus"]), "restricted") {
		account.HealthStatus = "restricted"
		if strings.TrimSpace(account.HealthNotes) == "" {
			account.HealthNotes = activePublishRiskHealthNote
		}
	}
	return account
}

func patchMediaAccountSyncAccountTx(ctx context.Context, tx *sql.Tx, account model.MediaAccount) error {
	account = protectActivePublishRiskHealth(account)
	metadata, err := json.Marshal(nonNilAnyMap(account.MatrixMetadata))
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE media_accounts
		SET name = $3, external_id = $4, status = $5,
			health_status = CASE WHEN LOWER(COALESCE(credentials->>'publishRiskStatus', '')) = 'restricted' THEN 'restricted' ELSE $6 END,
			health_notes = CASE
				WHEN LOWER(COALESCE(credentials->>'publishRiskStatus', '')) = 'restricted'
					THEN COALESCE(NULLIF(health_notes, ''), $14)
				ELSE $7
			END,
			sync_enabled = $8, last_profile_synced_at = $9, last_metrics_synced_at = $10,
			last_checked_at = $11, matrix_metadata = matrix_metadata || $12::jsonb, updated_at = $13
		WHERE workspace_id = $1 AND id = $2
	`, account.WorkspaceID, account.ID, account.Name, account.ExternalID, account.Status, account.HealthStatus,
		account.HealthNotes, account.SyncEnabled, account.LastProfileSyncedAt, account.LastMetricsSyncedAt,
		account.LastCheckedAt, string(metadata), time.Now().UTC(), activePublishRiskHealthNote)
	return err
}

func scanMediaAccountSyncJob(row syncJobRowScanner) (model.MediaAccountSyncJob, error) {
	var item model.MediaAccountSyncJob
	var requestPayload, resultSummary, attemptHistory string
	var startedAt, finishedAt, lastAttemptAt, nextAttemptAt, leaseExpiresAt sql.NullTime
	err := row.Scan(
		&item.ID, &item.WorkspaceID, &item.MediaAccountID, &item.PlatformID, &item.RequestedByUserID,
		&item.SyncType, &item.Status, &item.RequestedAt, &startedAt, &finishedAt, &item.IdempotencyKey,
		&requestPayload, &item.RequestHash, &resultSummary, &item.ErrorMessage,
		&item.AttemptCount, &item.MaxAttempts, &lastAttemptAt, &nextAttemptAt,
		&item.LeaseOwner, &item.LeaseToken, &leaseExpiresAt, &item.LastErrorCode,
		&attemptHistory, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return model.MediaAccountSyncJob{}, err
	}
	item.StartedAt, item.FinishedAt = nullableTimePtr(startedAt), nullableTimePtr(finishedAt)
	item.LastAttemptAt, item.NextAttemptAt, item.LeaseExpiresAt = nullableTimePtr(lastAttemptAt), nullableTimePtr(nextAttemptAt), nullableTimePtr(leaseExpiresAt)
	item.RequestPayload, item.ResultSummary = decodeAnyMap(requestPayload), decodeAnyMap(resultSummary)
	item.AttemptHistory = []model.MediaAccountSyncAttempt{}
	_ = json.Unmarshal([]byte(attemptHistory), &item.AttemptHistory)
	return item, nil
}

func decodeSyncAttemptHistory(value string) []model.MediaAccountSyncAttempt {
	items := []model.MediaAccountSyncAttempt{}
	if err := json.Unmarshal([]byte(value), &items); err != nil || items == nil {
		return []model.MediaAccountSyncAttempt{}
	}
	return items
}

func getMediaAccountSyncJobTx(ctx context.Context, tx *sql.Tx, workspaceID, accountID, idempotencyKey string) (model.MediaAccountSyncJob, error) {
	query := fmt.Sprintf(`SELECT %s FROM media_account_sync_jobs WHERE workspace_id = $1 AND media_account_id = $2 AND idempotency_key = $3 FOR UPDATE`, mediaAccountSyncJobColumns)
	return scanMediaAccountSyncJob(tx.QueryRowContext(ctx, query, workspaceID, accountID, idempotencyKey))
}

func (db *DB) GetMediaAccountSyncJob(ctx context.Context, jobID string) (model.MediaAccountSyncJob, bool, error) {
	if db == nil || db.conn == nil {
		return model.MediaAccountSyncJob{}, false, nil
	}
	query := fmt.Sprintf(`SELECT %s FROM media_account_sync_jobs WHERE id = $1`, mediaAccountSyncJobColumns)
	item, err := scanMediaAccountSyncJob(db.conn.QueryRowContext(ctx, query, jobID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.MediaAccountSyncJob{}, false, nil
	}
	return item, err == nil, err
}

func MediaAccountSyncRequestHash(syncType string, payload map[string]any) string {
	canonical, _ := json.Marshal(struct {
		SyncType string         `json:"syncType"`
		Payload  map[string]any `json:"requestPayload"`
	}{SyncType: defaultString(syncType, "metrics"), Payload: nonNilAnyMap(payload)})
	digest := sha256.Sum256(canonical)
	return hex.EncodeToString(digest[:])
}

func timePtr(value time.Time) *time.Time { return &value }

func newLeaseToken() (string, error) {
	value := make([]byte, 24)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func (db *DB) ClaimMediaAccountSyncJob(ctx context.Context, owner string, now time.Time, leaseDuration time.Duration) (model.MediaAccountSyncJob, bool, error) {
	if db == nil || db.conn == nil {
		return model.MediaAccountSyncJob{}, false, nil
	}
	if leaseDuration <= 0 {
		leaseDuration = DefaultMediaAccountSyncLease
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return model.MediaAccountSyncJob{}, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err = recoverExpiredMediaAccountSyncJobsTx(ctx, tx, now); err != nil {
		return model.MediaAccountSyncJob{}, false, err
	}
	var jobID string
	err = tx.QueryRowContext(ctx, `
		SELECT j.id
		FROM media_account_sync_jobs j
		JOIN media_accounts a ON a.id = j.media_account_id AND a.workspace_id = j.workspace_id
		WHERE j.status IN ('queued', 'retry_wait')
		  AND COALESCE(j.next_attempt_at, j.requested_at) <= $1
		  AND j.attempt_count < j.max_attempts
		  AND NOT EXISTS (
			SELECT 1 FROM media_account_sync_jobs running
			WHERE running.media_account_id = j.media_account_id AND running.status = 'running'
		  )
		ORDER BY COALESCE(j.next_attempt_at, j.requested_at), j.requested_at, j.id
		FOR UPDATE OF a, j SKIP LOCKED
		LIMIT 1
	`, now).Scan(&jobID)
	if errors.Is(err, sql.ErrNoRows) {
		if commitErr := tx.Commit(); commitErr != nil {
			return model.MediaAccountSyncJob{}, false, commitErr
		}
		return model.MediaAccountSyncJob{}, false, nil
	}
	if err != nil {
		return model.MediaAccountSyncJob{}, false, err
	}
	token, err := newLeaseToken()
	if err != nil {
		return model.MediaAccountSyncJob{}, false, err
	}
	expiresAt := now.Add(leaseDuration)
	query := fmt.Sprintf(`
		UPDATE media_account_sync_jobs
		SET status = 'running', attempt_count = attempt_count + 1, last_attempt_at = $2,
			started_at = COALESCE(started_at, $2), next_attempt_at = NULL,
			lease_owner = $3, lease_token = $4, lease_expires_at = $5,
			last_error_code = '', error_message = '', updated_at = $2
		WHERE id = $1 AND status IN ('queued', 'retry_wait')
		RETURNING %s`, mediaAccountSyncJobColumns)
	job, err := scanMediaAccountSyncJob(tx.QueryRowContext(ctx, query, jobID, now, owner, token, expiresAt))
	if err != nil {
		return model.MediaAccountSyncJob{}, false, err
	}
	if err = updateCurrentMediaAccountSyncStateTx(ctx, tx, job, "running", "media account sync is running"); err != nil {
		return model.MediaAccountSyncJob{}, false, err
	}
	if err = tx.Commit(); err != nil {
		return model.MediaAccountSyncJob{}, false, err
	}
	return job, true, nil
}

func recoverExpiredMediaAccountSyncJobsTx(ctx context.Context, tx *sql.Tx, now time.Time) error {
	_, err := tx.ExecContext(ctx, `
		WITH expired AS (
			UPDATE media_account_sync_jobs
			SET status = CASE WHEN attempt_count >= max_attempts THEN 'failed' ELSE 'retry_wait' END,
				next_attempt_at = CASE WHEN attempt_count >= max_attempts THEN NULL ELSE $1 END,
				finished_at = CASE WHEN attempt_count >= max_attempts THEN $1 ELSE NULL END,
				lease_owner = '', lease_token = '', lease_expires_at = NULL,
				last_error_code = 'lease_expired', error_message = 'worker lease expired',
				attempt_history = attempt_history || jsonb_build_array(jsonb_build_object(
					'attempt', attempt_count, 'status', CASE WHEN attempt_count >= max_attempts THEN 'failed' ELSE 'retry_wait' END,
					'startedAt', COALESCE(last_attempt_at, started_at, requested_at), 'finishedAt', $1,
					'errorCode', 'lease_expired', 'message', 'worker lease expired')),
				updated_at = $1
			WHERE status = 'running' AND lease_expires_at < $1
			RETURNING id, workspace_id, media_account_id, status
		)
		UPDATE media_accounts a
		SET last_sync_status = expired.status, last_sync_message = 'worker lease expired', updated_at = $1
		FROM expired
		WHERE a.workspace_id = expired.workspace_id AND a.id = expired.media_account_id
		  AND a.last_sync_job_id = expired.id
	`, now)
	return err
}

func (db *DB) RenewMediaAccountSyncJobLease(ctx context.Context, jobID, leaseToken string, now time.Time, leaseDuration time.Duration) error {
	if leaseDuration <= 0 {
		leaseDuration = DefaultMediaAccountSyncLease
	}
	result, err := db.conn.ExecContext(ctx, `
		UPDATE media_account_sync_jobs
		SET lease_expires_at = $3, updated_at = $2
		WHERE id = $1 AND status = 'running' AND lease_token = $4
	`, jobID, now, now.Add(leaseDuration), leaseToken)
	return fencedResult(result, err)
}

func (db *DB) FinishMediaAccountSyncJob(ctx context.Context, job model.MediaAccountSyncJob, outcome MediaAccountSyncOutcome, retryable bool, now time.Time) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	locked, err := lockMediaAccountSyncJobTx(ctx, tx, job.ID, job.LeaseToken)
	if err != nil {
		return err
	}
	status := outcome.Status
	var nextAttemptAt *time.Time
	if retryable {
		if locked.AttemptCount < locked.MaxAttempts {
			status = "retry_wait"
			next := now.Add(mediaAccountSyncBackoff(locked.AttemptCount))
			nextAttemptAt = &next
		} else {
			status = "failed"
		}
	}
	if err = finishMediaAccountSyncJobTx(ctx, tx, locked, outcome, status, nextAttemptAt, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) CompleteMediaAccountSyncAccount(ctx context.Context, job model.MediaAccountSyncJob, patch MediaAccountSyncAccountPatch, snapshot *model.MediaAccountMetricSnapshot, summary map[string]any, now time.Time) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	locked, err := lockMediaAccountSyncJobTx(ctx, tx, job.ID, job.LeaseToken)
	if err != nil {
		return err
	}
	metadata, err := json.Marshal(nonNilAnyMap(patch.MatrixMetadataPatch))
	if err != nil {
		return err
	}
	// 只更新 collector 负责的字段，避免覆盖采集期间变更的凭据、登录方式或账号配置。
	_, err = tx.ExecContext(ctx, `
		UPDATE media_accounts
		SET name = COALESCE($3, name), external_id = COALESCE($4, external_id), status = COALESCE($5, status),
			health_status = CASE
				WHEN LOWER(COALESCE(credentials->>'publishRiskStatus', '')) = 'restricted' THEN 'restricted'
				ELSE COALESCE($6, health_status)
			END,
			health_notes = CASE
				WHEN LOWER(COALESCE(credentials->>'publishRiskStatus', '')) = 'restricted'
					THEN COALESCE(NULLIF(health_notes, ''), $14)
				ELSE COALESCE($7, health_notes)
			END,
			sync_enabled = COALESCE($8, sync_enabled), last_profile_synced_at = COALESCE($9, last_profile_synced_at),
			last_metrics_synced_at = COALESCE($10, last_metrics_synced_at), last_checked_at = COALESCE($11, last_checked_at),
			matrix_metadata = matrix_metadata || $12::jsonb, updated_at = $13
		WHERE workspace_id = $1 AND id = $2
	`, locked.WorkspaceID, locked.MediaAccountID, patch.Name, patch.ExternalID, patch.Status, patch.HealthStatus,
		patch.HealthNotes, patch.SyncEnabled, patch.LastProfileSyncedAt, patch.LastMetricsSyncedAt, patch.LastCheckedAt,
		string(metadata), now, activePublishRiskHealthNote)
	if err != nil {
		return err
	}
	if snapshot != nil {
		if err = saveMediaAccountMetricSnapshotTx(ctx, tx, *snapshot); err != nil {
			return err
		}
	}
	if err = finishMediaAccountSyncJobTx(ctx, tx, locked, MediaAccountSyncOutcome{Status: "completed", Summary: summary}, "completed", nil, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) CompleteMediaAccountSyncContent(ctx context.Context, job model.MediaAccountSyncJob, metric model.ContentMetric, summary map[string]any, now time.Time) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	locked, err := lockMediaAccountSyncJobTx(ctx, tx, job.ID, job.LeaseToken)
	if err != nil {
		return err
	}
	if err = saveContentMetricTx(ctx, tx, metric); err != nil {
		return err
	}
	if err = updateMediaAccountMetricsSyncedAtTx(ctx, tx, locked.WorkspaceID, locked.MediaAccountID, metric.CapturedAt); err != nil {
		return err
	}
	if err = finishMediaAccountSyncJobTx(ctx, tx, locked, MediaAccountSyncOutcome{Status: "completed", Summary: summary}, "completed", nil, now); err != nil {
		return err
	}
	return tx.Commit()
}

func lockMediaAccountSyncJobTx(ctx context.Context, tx *sql.Tx, jobID, leaseToken string) (model.MediaAccountSyncJob, error) {
	query := fmt.Sprintf(`SELECT %s FROM media_account_sync_jobs WHERE id = $1 AND status = 'running' AND lease_token = $2 FOR UPDATE`, mediaAccountSyncJobColumns)
	item, err := scanMediaAccountSyncJob(tx.QueryRowContext(ctx, query, jobID, leaseToken))
	if errors.Is(err, sql.ErrNoRows) {
		return model.MediaAccountSyncJob{}, ErrMediaAccountSyncLeaseLost
	}
	return item, err
}

func finishMediaAccountSyncJobTx(ctx context.Context, tx *sql.Tx, job model.MediaAccountSyncJob, outcome MediaAccountSyncOutcome, status string, nextAttemptAt *time.Time, now time.Time) error {
	if err := applyMediaAccountSyncContentRiskTx(ctx, tx, job, outcome.Summary, now); err != nil {
		return err
	}
	summary, err := json.Marshal(nonNilAnyMap(outcome.Summary))
	if err != nil {
		return err
	}
	history := append([]model.MediaAccountSyncAttempt{}, job.AttemptHistory...)
	history = append(history, model.MediaAccountSyncAttempt{
		Attempt: job.AttemptCount, Status: status, StartedAt: valueOr(job.LastAttemptAt, job.RequestedAt),
		FinishedAt: now, ErrorCode: outcome.ErrorCode, Message: outcome.ErrorMessage,
	})
	historyJSON, err := json.Marshal(history)
	if err != nil {
		return err
	}
	var finishedAt *time.Time
	if status != "retry_wait" {
		finishedAt = &now
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE media_account_sync_jobs
		SET status = $3, finished_at = $4, next_attempt_at = $5, result_summary = $6::jsonb,
			error_message = $7, last_error_code = $8, attempt_history = $9::jsonb,
			lease_owner = '', lease_token = '', lease_expires_at = NULL, updated_at = $10
		WHERE id = $1 AND status = 'running' AND lease_token = $2
	`, job.ID, job.LeaseToken, status, finishedAt, nextAttemptAt, string(summary), outcome.ErrorMessage,
		outcome.ErrorCode, string(historyJSON), now)
	if err = fencedResult(result, err); err != nil {
		return err
	}
	return updateCurrentMediaAccountSyncStateTx(ctx, tx, job, status, defaultString(outcome.ErrorMessage, fmt.Sprintf("%s sync %s", job.SyncType, status)))
}

// applyMediaAccountSyncContentRiskTx persists delayed publish-risk evidence only
// after the caller has locked the running sync job with its lease token. It is
// deliberately part of the same transaction as the sync-job terminal state so
// a stale worker cannot leave risk metadata behind after losing its lease.
func applyMediaAccountSyncContentRiskTx(ctx context.Context, tx *sql.Tx, job model.MediaAccountSyncJob, summary map[string]any, now time.Time) error {
	if job.SyncType != "content_metrics" || len(summary) == 0 {
		return nil
	}
	risk, ok := summary["riskObservation"].(map[string]any)
	if !ok || risk == nil {
		return nil
	}
	status := strings.TrimSpace(stringValue(risk["status"]))
	if status == "" {
		return nil
	}
	encoded, err := json.Marshal(nonNilAnyMap(risk))
	if err != nil {
		return fmt.Errorf("marshal content risk observation: %w", err)
	}
	publishJobID := stringValue(job.RequestPayload["publishJobId"])
	if publishJobID != "" {
		if _, err = tx.ExecContext(ctx, `
			UPDATE publish_jobs
			SET attribution_metadata = jsonb_set(COALESCE(attribution_metadata, '{}'::jsonb), '{riskObservation}', $3::jsonb, true),
				updated_at = $4
			WHERE workspace_id = $1 AND id = $2 AND media_account_id = $5
		`, job.WorkspaceID, publishJobID, string(encoded), now, job.MediaAccountID); err != nil {
			return fmt.Errorf("update content risk on publish job: %w", err)
		}
		if _, err = tx.ExecContext(ctx, `
			UPDATE publish_results
			SET response = jsonb_set(COALESCE(response, '{}'::jsonb), '{riskObservation}', $3::jsonb, true)
			WHERE workspace_id = $1 AND job_id = $2 AND media_account_id = $4
		`, job.WorkspaceID, publishJobID, string(encoded), job.MediaAccountID); err != nil {
			return fmt.Errorf("update content risk on publish result: %w", err)
		}
	}
	if status != "restricted" {
		return nil
	}
	healthNotes := "平台后续观察确认账号发布能力受限，自动发布已暂停。"
	if statusText := strings.TrimSpace(stringValue(risk["statusText"])); statusText != "" {
		healthNotes += " " + statusText
	}
	observedAt := stringValue(risk["observedAt"])
	riskCredentials, err := json.Marshal(map[string]string{
		"publishRiskStatus":     status,
		"publishRiskObservedAt": observedAt,
		"publishRiskJobId":      publishJobID,
	})
	if err != nil {
		return fmt.Errorf("marshal account risk metadata: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE media_accounts
		SET health_status = 'restricted', health_notes = $3,
			credentials = COALESCE(credentials, '{}'::jsonb) || $4::jsonb, updated_at = $5
		WHERE workspace_id = $1 AND id = $2
	`, job.WorkspaceID, job.MediaAccountID, healthNotes, string(riskCredentials), now); err != nil {
		return fmt.Errorf("update restricted media account from content risk: %w", err)
	}
	return nil
}

func stringValue(value any) string {
	typed, ok := value.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(typed)
}

func updateCurrentMediaAccountSyncStateTx(ctx context.Context, tx *sql.Tx, job model.MediaAccountSyncJob, status, message string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE media_accounts SET last_sync_status = $4, last_sync_message = $5, updated_at = $6
		WHERE workspace_id = $1 AND id = $2 AND last_sync_job_id = $3
	`, job.WorkspaceID, job.MediaAccountID, job.ID, status, message, time.Now().UTC())
	return err
}

func fencedResult(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrMediaAccountSyncLeaseLost
	}
	return nil
}

func mediaAccountSyncBackoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	delay := 5 * time.Second * time.Duration(1<<(attempt-1))
	if delay > 5*time.Minute {
		return 5 * time.Minute
	}
	return delay
}

func valueOr(value *time.Time, fallback time.Time) time.Time {
	if value != nil {
		return *value
	}
	return fallback
}
