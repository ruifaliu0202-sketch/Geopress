package database

import (
	"bytes"
	"context"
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

const legacyPublishPackageMessage = "缺少已确认发布包，请重新确认后发布。"

type DuePublishJobClaim struct {
	Job      model.PublishJob
	Run      model.PublishJobRun
	Degraded bool
}

func PublishPackageDigest(snapshot map[string]any) (string, error) {
	raw, err := json.Marshal(nonNilAnyMap(snapshot))
	if err != nil {
		return "", fmt.Errorf("marshal publish package snapshot: %w", err)
	}
	var normalized any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&normalized); err != nil {
		return "", fmt.Errorf("normalize publish package snapshot: %w", err)
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return "", fmt.Errorf("marshal normalized publish package snapshot: %w", err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func PublishPackageFallbackReason(job model.PublishJob) string {
	if len(job.PackageSnapshot) == 0 || job.PackageVersion == 0 || strings.TrimSpace(job.PackageDigest) == "" {
		return "missing_confirmed_package"
	}
	if job.PackageVersion != model.PublishPackageVersionCurrent {
		return "unsupported_package_version"
	}
	digest, err := PublishPackageDigest(job.PackageSnapshot)
	if err != nil {
		return "invalid_package_snapshot"
	}
	if !strings.EqualFold(digest, strings.TrimSpace(job.PackageDigest)) {
		return "package_digest_mismatch"
	}
	return ""
}

func (db *DB) DowngradeQueuedPublishJobsWithoutPackage(ctx context.Context, now time.Time) (int, error) {
	if db == nil || db.conn == nil {
		return 0, nil
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var count int
	err := db.conn.QueryRowContext(ctx, `
		WITH downgraded_jobs AS (
			UPDATE publish_jobs
			SET status = 'manual_pending',
			    last_message = $1,
			    attribution_metadata = attribution_metadata || jsonb_build_object(
				    'packageFallback', 'missing_confirmed_package',
				    'fallbackAt', $2::text
			    ),
			    updated_at = $3
			WHERE status = 'queued'
			  AND (
				  package_version = 0
				  OR package_version <> $4
				  OR package_digest = ''
				  OR package_snapshot = '{}'::jsonb
			  )
			RETURNING schedule_id
		), disabled_schedules AS (
			UPDATE publish_schedules
			SET enabled = FALSE, updated_at = $3
			WHERE id IN (
				  SELECT schedule_id
				  FROM downgraded_jobs
				  WHERE schedule_id IS NOT NULL
			  )
			RETURNING id
		)
		SELECT count(*) FROM downgraded_jobs
	`, legacyPublishPackageMessage, now.UTC().Format(time.RFC3339), now.UTC(), model.PublishPackageVersionCurrent).Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}

func (db *DB) ClaimDuePublishJobRun(ctx context.Context, now time.Time, runID string) (DuePublishJobClaim, bool, error) {
	if db == nil || db.conn == nil {
		return DuePublishJobClaim{}, false, nil
	}
	if strings.TrimSpace(runID) == "" {
		return DuePublishJobClaim{}, false, errors.New("publish run id is required")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return DuePublishJobClaim{}, false, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	row := tx.QueryRowContext(ctx, `
		SELECT id, workspace_id, COALESCE(schedule_id, ''), COALESCE(content_id, ''), COALESCE(content_variant_id, ''),
		       COALESCE(variant_publish_batch_id, ''), media_account_id, status, scheduled_at, external_url, last_message,
		       attribution_metadata::text, package_snapshot::text, package_version, package_digest
		FROM publish_jobs AS due_job
		WHERE due_job.status = 'queued'
		  AND due_job.scheduled_at <= $1
		  AND NOT EXISTS (
			  SELECT 1
			  FROM media_accounts AS restricted_account
			  WHERE restricted_account.id = due_job.media_account_id
			    AND restricted_account.workspace_id = due_job.workspace_id
			    AND (
				  restricted_account.health_status = 'restricted'
				  OR (
					  restricted_account.health_status = ''
					  AND restricted_account.credentials->>'publishRiskStatus' = 'restricted'
				  )
			    )
		  )
		  AND NOT EXISTS (
			  SELECT 1
			  FROM publish_jobs AS running_job
			  WHERE running_job.media_account_id = due_job.media_account_id
			    AND running_job.status = 'running'
		  )
		ORDER BY due_job.scheduled_at ASC, due_job.id ASC
		FOR UPDATE SKIP LOCKED
		LIMIT 1
	`, now.UTC())
	job, err := scanPublishJob(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return DuePublishJobClaim{}, false, nil
		}
		return DuePublishJobClaim{}, false, err
	}
	// 同一浏览器 profile 不能并行启动；事务级 advisory lock 处理多实例同时领取同账号任务。
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, job.MediaAccountID); err != nil {
		return DuePublishJobClaim{}, false, err
	}
	var accountBusy bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM publish_jobs
			WHERE media_account_id = $1
			  AND id <> $2
			  AND status = 'running'
		)
	`, job.MediaAccountID, job.ID).Scan(&accountBusy); err != nil {
		return DuePublishJobClaim{}, false, err
	}
	if accountBusy {
		return DuePublishJobClaim{}, false, nil
	}

	if reason := PublishPackageFallbackReason(job); reason != "" {
		job.Status = model.PublishJobManual
		job.LastMessage = legacyPublishPackageMessage
		job.AttributionMetadata = mergePublishJobMetadata(job.AttributionMetadata, map[string]any{
			"packageFallback": reason,
			"fallbackAt":      now.UTC().Format(time.RFC3339),
		})
		if err := savePublishJobTx(ctx, tx, job); err != nil {
			return DuePublishJobClaim{}, false, err
		}
		if err := disablePublishSchedule(ctx, tx, job.ScheduleID, now); err != nil {
			return DuePublishJobClaim{}, false, err
		}
		if err := tx.Commit(); err != nil {
			return DuePublishJobClaim{}, false, err
		}
		return DuePublishJobClaim{Job: job, Degraded: true}, true, nil
	}

	var attempt int
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(attempt), 0) + 1
		FROM publish_job_runs
		WHERE workspace_id = $1 AND job_id = $2
	`, job.WorkspaceID, job.ID).Scan(&attempt); err != nil {
		return DuePublishJobClaim{}, false, err
	}
	if attempt <= 0 {
		attempt = 1
	}

	job.Status = model.PublishJobRunning
	job.LastMessage = "已到达计划时间，正在启动发布。"
	job.AttributionMetadata = mergePublishJobMetadata(job.AttributionMetadata, map[string]any{
		"scheduledRunClaimedAt": now.UTC().Format(time.RFC3339),
	})
	run := model.PublishJobRun{
		ID:            runID,
		WorkspaceID:   job.WorkspaceID,
		JobID:         job.ID,
		Attempt:       attempt,
		Status:        model.PublishJobRunQueued,
		PreparedPost:  clonePublishPackageSnapshot(job.PackageSnapshot),
		PublishResult: map[string]any{},
		CreatedBy:     "publish_scheduler",
		CreatedAt:     now.UTC(),
		UpdatedAt:     now.UTC(),
	}
	// 领取任务、写入运行记录和关闭一次性计划同属一个事务，避免多实例重复执行。
	if err := savePublishJobTx(ctx, tx, job); err != nil {
		return DuePublishJobClaim{}, false, err
	}
	if err := savePublishJobRunTx(ctx, tx, run); err != nil {
		return DuePublishJobClaim{}, false, err
	}
	if err := disableOncePublishSchedule(ctx, tx, job.ScheduleID, now); err != nil {
		return DuePublishJobClaim{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return DuePublishJobClaim{}, false, err
	}
	return DuePublishJobClaim{Job: job, Run: run}, true, nil
}

func disableOncePublishSchedule(ctx context.Context, execer publishRunSQLExecer, scheduleID string, now time.Time) error {
	if strings.TrimSpace(scheduleID) == "" {
		return nil
	}
	_, err := execer.ExecContext(ctx, `
		UPDATE publish_schedules
		SET enabled = FALSE, updated_at = $2
		WHERE id = $1 AND frequency = 'once'
	`, scheduleID, now.UTC())
	return err
}

func disablePublishSchedule(ctx context.Context, execer publishRunSQLExecer, scheduleID string, now time.Time) error {
	if strings.TrimSpace(scheduleID) == "" {
		return nil
	}
	_, err := execer.ExecContext(ctx, `
		UPDATE publish_schedules
		SET enabled = FALSE, updated_at = $2
		WHERE id = $1
	`, scheduleID, now.UTC())
	return err
}

func clonePublishPackageSnapshot(snapshot map[string]any) map[string]any {
	data, err := json.Marshal(nonNilAnyMap(snapshot))
	if err != nil {
		return map[string]any{}
	}
	return decodeAnyMap(string(data))
}

func mergePublishJobMetadata(base map[string]any, additions map[string]any) map[string]any {
	result := make(map[string]any, len(base)+len(additions))
	for key, value := range base {
		result[key] = value
	}
	for key, value := range additions {
		result[key] = value
	}
	return result
}
