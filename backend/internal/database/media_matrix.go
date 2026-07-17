package database

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"geopress/backend/internal/domain"
	"geopress/backend/internal/model"
)

var ErrMediaAccountDeleteBlocked = errors.New("media account has linked publishing records")
var ErrMediaAccountSyncJobConflict = errors.New("media account sync idempotency key conflicts with request")
var ErrMediaAccountSyncLeaseLost = errors.New("media account sync job lease was lost")

const (
	DefaultMediaAccountSyncMaxAttempts = 3
	DefaultMediaAccountSyncLease       = 120 * time.Second
)

type MediaAccountSyncCreateResult struct {
	Job    model.MediaAccountSyncJob
	Reused bool
}

type MediaAccountSyncOutcome struct {
	Status       string
	ErrorCode    string
	ErrorMessage string
	Summary      map[string]any
}

type MediaAccountSyncAccountPatch struct {
	Name                *string
	ExternalID          *string
	Status              *string
	HealthStatus        *string
	HealthNotes         *string
	SyncEnabled         *bool
	LastProfileSyncedAt *time.Time
	LastMetricsSyncedAt *time.Time
	LastCheckedAt       *time.Time
	MatrixMetadataPatch map[string]any
}

func (db *DB) ListMediaAccountMatrix(ctx context.Context, workspaceID string) ([]model.MediaAccountMatrixItem, error) {
	if db == nil || db.conn == nil {
		return []model.MediaAccountMatrixItem{}, nil
	}

	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			a.id,
			a.workspace_id,
			a.platform_id,
			a.name,
			a.external_id,
			a.status,
			a.credentials::text,
			a.expires_at,
			COALESCE(a.last_checked_at, a.updated_at),
			a.account_group,
			COALESCE(a.parent_account_id, ''),
			a.ownership_type,
			a.operating_role,
			COALESCE(a.brand, ''),
			COALESCE(a.business_line, ''),
			COALESCE(a.region, ''),
			COALESCE(a.store, ''),
			COALESCE(a.responsible_user_id, ''),
			COALESCE(a.topology_version, 1),
			a.persona,
			a.positioning,
			a.target_audience,
			to_json(a.content_categories)::text,
			a.health_status,
			a.health_notes,
			to_json(a.authorization_scopes)::text,
			a.sync_enabled,
			a.last_sync_job_id,
			a.last_sync_status,
			a.last_sync_message,
			a.last_profile_synced_at,
			a.last_metrics_synced_at,
			a.next_sync_at,
			a.matrix_metadata::text,
			p.id,
			p.name,
			p.type,
			p.enabled,
			p.supports_article,
			p.supports_image,
			p.supports_scheduling,
			p.credential_fields::text,
			COALESCE(s.id, ''),
			COALESCE(s.source, ''),
			s.captured_at,
			COALESCE(s.follower_count, 0),
			COALESCE(s.following_count, 0),
			COALESCE(s.content_count, 0),
			COALESCE(s.total_like_count, 0),
			COALESCE(s.total_favorite_count, 0),
			COALESCE(s.total_comment_count, 0),
			COALESCE(s.total_share_count, 0),
			COALESCE(s.engagement_rate, 0)::float8,
			COALESCE(s.audience_signals, '{}'::jsonb)::text,
			COALESCE(s.profile, '{}'::jsonb)::text,
			COALESCE(s.raw_metrics, '{}'::jsonb)::text,
			COALESCE(s.freshness_status, ''),
			s.created_at,
			COALESCE(j.id, ''),
			COALESCE(j.requested_by_user_id, ''),
			COALESCE(j.sync_type, ''),
			COALESCE(j.status, ''),
			j.requested_at,
			j.started_at,
			j.finished_at,
			COALESCE(j.idempotency_key, ''),
			COALESCE(j.request_payload, '{}'::jsonb)::text,
			COALESCE(j.result_summary, '{}'::jsonb)::text,
			COALESCE(j.error_message, ''),
			COALESCE(j.attempt_count, 0),
			COALESCE(j.max_attempts, 3),
			j.last_attempt_at,
			j.next_attempt_at,
			COALESCE(j.last_error_code, ''),
			COALESCE(j.attempt_history, '[]'::jsonb)::text,
			j.created_at,
			j.updated_at,
			(
				SELECT count(*)
				FROM content_metrics cm
				WHERE cm.workspace_id = a.workspace_id
				  AND cm.media_account_id = a.id
			) AS content_metric_count
		FROM media_accounts a
		JOIN media_platforms p ON p.id = a.platform_id
		LEFT JOIN LATERAL (
			SELECT *
			FROM media_account_metric_snapshots s
			WHERE s.workspace_id = a.workspace_id
			  AND s.media_account_id = a.id
			ORDER BY s.captured_at DESC, s.created_at DESC, s.id DESC
			LIMIT 1
		) s ON TRUE
		LEFT JOIN LATERAL (
			SELECT *
			FROM media_account_sync_jobs j
			WHERE j.workspace_id = a.workspace_id
			  AND j.media_account_id = a.id
			ORDER BY j.requested_at DESC, j.created_at DESC, j.id DESC
			LIMIT 1
		) j ON TRUE
		WHERE a.workspace_id = $1
		ORDER BY a.account_group ASC, a.updated_at DESC, a.id ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.MediaAccountMatrixItem{}
	for rows.Next() {
		item, err := scanMediaAccountMatrixItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) GetMediaAccountMatrixItem(ctx context.Context, workspaceID string, accountID string) (model.MediaAccountMatrixItem, bool, error) {
	items, err := db.ListMediaAccountMatrix(ctx, workspaceID)
	if err != nil {
		return model.MediaAccountMatrixItem{}, false, err
	}
	for _, item := range items {
		if item.Account.ID == accountID {
			return item, true, nil
		}
	}
	return model.MediaAccountMatrixItem{}, false, nil
}

func (db *DB) ListMediaAccountMetricSnapshots(ctx context.Context, workspaceID string, accountID string, limit int) ([]model.MediaAccountMetricSnapshot, error) {
	if db == nil || db.conn == nil {
		return []model.MediaAccountMetricSnapshot{}, nil
	}
	if limit <= 0 || limit > 365 {
		limit = 90
	}

	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id,
			workspace_id,
			media_account_id,
			platform_id,
			source,
			captured_at,
			follower_count,
			following_count,
			content_count,
			total_like_count,
			total_favorite_count,
			total_comment_count,
			total_share_count,
			engagement_rate::float8,
			audience_signals::text,
			profile::text,
			raw_metrics::text,
			freshness_status,
			created_at
		FROM media_account_metric_snapshots
		WHERE workspace_id = $1
		  AND media_account_id = $2
		ORDER BY captured_at DESC, created_at DESC, id DESC
		LIMIT $3
	`, workspaceID, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.MediaAccountMetricSnapshot{}
	for rows.Next() {
		var item model.MediaAccountMetricSnapshot
		var audienceSignals, profile, rawMetrics string
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.MediaAccountID,
			&item.PlatformID,
			&item.Source,
			&item.CapturedAt,
			&item.FollowerCount,
			&item.FollowingCount,
			&item.ContentCount,
			&item.TotalLikeCount,
			&item.TotalFavoriteCount,
			&item.TotalCommentCount,
			&item.TotalShareCount,
			&item.EngagementRate,
			&audienceSignals,
			&profile,
			&rawMetrics,
			&item.FreshnessStatus,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.AudienceSignals = decodeAnyMap(audienceSignals)
		item.Profile = decodeAnyMap(profile)
		item.RawMetrics = decodeAnyMap(rawMetrics)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) ListContentMetrics(ctx context.Context, workspaceID string, accountID string, contentID string, limit int) ([]model.ContentMetric, error) {
	if db == nil || db.conn == nil {
		return []model.ContentMetric{}, nil
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}

	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id,
			workspace_id,
			content_id,
			COALESCE(publish_job_id, ''),
			media_account_id,
			platform_id,
			external_content_id,
			external_url,
			metric_date::text,
			captured_at,
			impression_count,
			view_count,
			like_count,
			comment_count,
			share_count,
			favorite_count,
			click_count,
			engagement_rate::float8,
			attribution_metadata::text,
			raw_metrics::text,
			created_at
		FROM content_metrics
		WHERE workspace_id = $1
		  AND ($2 = '' OR media_account_id = $2)
		  AND ($3 = '' OR content_id = $3)
		ORDER BY metric_date DESC, captured_at DESC, id DESC
		LIMIT $4
	`, workspaceID, accountID, contentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.ContentMetric{}
	for rows.Next() {
		var item model.ContentMetric
		var attributionMetadata, rawMetrics string
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.ContentID,
			&item.PublishJobID,
			&item.MediaAccountID,
			&item.PlatformID,
			&item.ExternalContentID,
			&item.ExternalURL,
			&item.MetricDate,
			&item.CapturedAt,
			&item.ImpressionCount,
			&item.ViewCount,
			&item.LikeCount,
			&item.CommentCount,
			&item.ShareCount,
			&item.FavoriteCount,
			&item.ClickCount,
			&item.EngagementRate,
			&attributionMetadata,
			&rawMetrics,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.AttributionMetadata = decodeAnyMap(attributionMetadata)
		item.RawMetrics = decodeAnyMap(rawMetrics)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) GetPublishJobForMetrics(ctx context.Context, workspaceID string, jobID string) (model.PublishJob, bool, error) {
	if db == nil || db.conn == nil {
		return model.PublishJob{}, false, nil
	}

	row := db.conn.QueryRowContext(ctx, `
		SELECT
			id,
			workspace_id,
			COALESCE(schedule_id, ''),
			COALESCE(content_id, ''),
			COALESCE(content_variant_id, ''),
			COALESCE(variant_publish_batch_id, ''),
			media_account_id,
			status,
			scheduled_at,
			external_url,
			last_message,
			attribution_metadata::text,
			package_snapshot::text,
			package_version,
			package_digest
		FROM publish_jobs
		WHERE workspace_id = $1
		  AND id = $2
	`, workspaceID, jobID)

	item, err := scanPublishJob(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.PublishJob{}, false, nil
		}
		return model.PublishJob{}, false, err
	}
	return item, true, nil
}

func (db *DB) GetContentForMetrics(ctx context.Context, workspaceID string, contentID string) (model.Content, bool, error) {
	if db == nil || db.conn == nil {
		return model.Content{}, false, nil
	}

	row := db.conn.QueryRowContext(ctx, `
		SELECT
			id,
			workspace_id,
			COALESCE(knowledge_base_id, ''),
			COALESCE(attributed_media_account_id, ''),
			title,
			summary,
			body,
			to_json(keywords)::text,
			status,
			author_name,
			source,
			metadata::text,
			updated_at
		FROM contents
		WHERE workspace_id = $1
		  AND id = $2
	`, workspaceID, contentID)

	var item model.Content
	var keywords, status, metadata string
	if err := row.Scan(
		&item.ID,
		&item.WorkspaceID,
		&item.KnowledgeBaseID,
		&item.AttributedMediaAccountID,
		&item.Title,
		&item.Summary,
		&item.Body,
		&keywords,
		&status,
		&item.Author,
		&item.Source,
		&metadata,
		&item.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.Content{}, false, nil
		}
		return model.Content{}, false, err
	}
	item.Keywords = decodeStringSlice(keywords)
	item.Status = model.ContentStatus(status)
	item.AttributionMetadata = decodeAnyMap(metadata)
	return item, true, nil
}

func (db *DB) CreateMediaAccountSyncJob(ctx context.Context, item model.MediaAccountSyncJob) (model.MediaAccountSyncJob, error) {
	result, err := db.EnqueueMediaAccountSyncJob(ctx, item)
	return result.Job, err
}

// SaveMediaAccountSyncTerminalResult records a collector that already ran in
// the caller process. It is intentionally separate from the API enqueue path.
func (db *DB) SaveMediaAccountSyncTerminalResult(ctx context.Context, item model.MediaAccountSyncJob) error {
	if !isMediaAccountSyncTerminalStatus(item.Status) {
		return fmt.Errorf("media account sync terminal result has non-terminal status %q", item.Status)
	}
	if db == nil || db.conn == nil {
		return nil
	}
	now := time.Now().UTC()
	if item.FinishedAt == nil {
		item.FinishedAt = &now
	}
	if item.UpdatedAt.IsZero() {
		item.UpdatedAt = now
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = saveMediaAccountSyncJobTx(ctx, tx, item); err != nil {
		return err
	}
	if err = updateMediaAccountSyncStateTx(ctx, tx, item); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) EnqueueMediaAccountSyncJob(ctx context.Context, item model.MediaAccountSyncJob) (MediaAccountSyncCreateResult, error) {
	if db == nil || db.conn == nil {
		return MediaAccountSyncCreateResult{Job: item}, nil
	}
	requestPayload, err := json.Marshal(nonNilAnyMap(item.RequestPayload))
	if err != nil {
		return MediaAccountSyncCreateResult{}, err
	}
	resultSummary, err := json.Marshal(nonNilAnyMap(item.ResultSummary))
	if err != nil {
		return MediaAccountSyncCreateResult{}, err
	}
	requestHash := MediaAccountSyncRequestHash(item.SyncType, nonNilAnyMap(item.RequestPayload))
	now := time.Now().UTC()
	item.RequestPayload = nonNilAnyMap(item.RequestPayload)
	item.ResultSummary = nonNilAnyMap(item.ResultSummary)
	requestedAt := item.RequestedAt
	if requestedAt.IsZero() {
		requestedAt = now
	}
	createdAt, updatedAt := item.CreatedAt, item.UpdatedAt
	if createdAt.IsZero() {
		createdAt = requestedAt
	}
	if updatedAt.IsZero() {
		updatedAt = requestedAt
	}
	if item.MaxAttempts <= 0 {
		item.MaxAttempts = DefaultMediaAccountSyncMaxAttempts
	}
	if item.IdempotencyKey == "" {
		item.IdempotencyKey = fmt.Sprintf("%s:%s:%d", defaultString(item.SyncType, "metrics"), item.MediaAccountID, requestedAt.UnixNano())
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return MediaAccountSyncCreateResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result := MediaAccountSyncCreateResult{}
	var inserted bool
	insertResult, err := tx.ExecContext(ctx, `
		INSERT INTO media_account_sync_jobs (
			id, workspace_id, media_account_id, platform_id, requested_by_user_id, sync_type, status,
			requested_at, started_at, finished_at, idempotency_key, request_payload, request_hash,
			result_summary, error_message, attempt_count, max_attempts, next_attempt_at, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, nullif($5, ''), $6, 'queued', $7, NULL, NULL, $8, $9::jsonb, $10,
			$11::jsonb, $12, 0, $13, $7, $14, $15)
		ON CONFLICT (workspace_id, media_account_id, idempotency_key) DO NOTHING
	`, item.ID, item.WorkspaceID, item.MediaAccountID, item.PlatformID, item.RequestedByUserID,
		defaultString(item.SyncType, "metrics"), requestedAt, item.IdempotencyKey, string(requestPayload),
		requestHash, string(resultSummary), item.ErrorMessage, item.MaxAttempts, createdAt, updatedAt)
	if err != nil {
		return MediaAccountSyncCreateResult{}, err
	}
	if affected, affectedErr := insertResult.RowsAffected(); affectedErr == nil {
		inserted = affected == 1
	} else {
		return MediaAccountSyncCreateResult{}, affectedErr
	}
	if inserted {
		result.Job = item
		result.Job.Status = "queued"
		result.Job.RequestedAt = requestedAt
		result.Job.CreatedAt = createdAt
		result.Job.UpdatedAt = updatedAt
		result.Job.RequestHash = requestHash
		result.Job.NextAttemptAt = timePtr(requestedAt)
		result.Job.AttemptHistory = []model.MediaAccountSyncAttempt{}
		if err = updateMediaAccountSyncStateTx(ctx, tx, result.Job); err != nil {
			return MediaAccountSyncCreateResult{}, err
		}
	} else {
		result.Reused = true
		result.Job, err = getMediaAccountSyncJobTx(ctx, tx, item.WorkspaceID, item.MediaAccountID, item.IdempotencyKey)
		if err != nil {
			return MediaAccountSyncCreateResult{}, err
		}
		legacyHash := isLegacyMediaAccountSyncRequestHash(result.Job.RequestHash)
		if !mediaAccountSyncRequestMatches(result.Job, requestHash) {
			return MediaAccountSyncCreateResult{}, ErrMediaAccountSyncJobConflict
		}
		if legacyHash {
			if _, err = tx.ExecContext(ctx, `UPDATE media_account_sync_jobs SET request_hash = $2 WHERE id = $1`, result.Job.ID, requestHash); err != nil {
				return MediaAccountSyncCreateResult{}, err
			}
			result.Job.RequestHash = requestHash
		}
	}
	if err = tx.Commit(); err != nil {
		return MediaAccountSyncCreateResult{}, err
	}
	return result, nil
}

func isMediaAccountSyncTerminalStatus(status string) bool {
	switch status {
	case "completed", "failed", "unsupported", "pending_reconcile":
		return true
	default:
		return false
	}
}

func isLegacyMediaAccountSyncRequestHash(value string) bool {
	if len(value) != 32 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func mediaAccountSyncRequestMatches(item model.MediaAccountSyncJob, requestHash string) bool {
	if item.RequestHash == requestHash {
		return true
	}
	return isLegacyMediaAccountSyncRequestHash(item.RequestHash) &&
		MediaAccountSyncRequestHash(item.SyncType, item.RequestPayload) == requestHash
}

func (db *DB) SaveMediaAccountMetricsSyncResult(ctx context.Context, account model.MediaAccount, snapshot model.MediaAccountMetricSnapshot, job model.MediaAccountSyncJob) error {
	if db == nil || db.conn == nil {
		return nil
	}

	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if err = patchMediaAccountSyncAccountTx(ctx, tx, account); err != nil {
		return err
	}
	if err = saveMediaAccountMetricSnapshotTx(ctx, tx, snapshot); err != nil {
		return err
	}
	if err = saveMediaAccountSyncJobTx(ctx, tx, job); err != nil {
		return err
	}
	if err = updateMediaAccountSyncStateTx(ctx, tx, job); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) SaveContentMetricsSyncResult(ctx context.Context, item model.ContentMetric, job model.MediaAccountSyncJob) error {
	if db == nil || db.conn == nil {
		return nil
	}

	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if item.ID != "" {
		if err = saveContentMetricTx(ctx, tx, item); err != nil {
			return err
		}
	}
	if err = saveMediaAccountSyncJobTx(ctx, tx, job); err != nil {
		return err
	}
	if err = updateMediaAccountSyncStateTx(ctx, tx, job); err != nil {
		return err
	}
	if item.ID != "" && job.Status == "completed" {
		if err = updateMediaAccountMetricsSyncedAtTx(ctx, tx, job.WorkspaceID, job.MediaAccountID, item.CapturedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (db *DB) MediaAccountDeleteBlockers(ctx context.Context, workspaceID string, accountID string) ([]string, error) {
	if db == nil || db.conn == nil {
		return []string{}, nil
	}
	var publishSchedules int
	var publishJobs int
	var publishResults int
	var contentVariants int
	var commercialLinks int
	if err := db.conn.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM publish_schedules WHERE workspace_id = $1 AND media_account_id = $2),
			(SELECT COUNT(*) FROM publish_jobs WHERE workspace_id = $1 AND media_account_id = $2),
			(SELECT COUNT(*) FROM publish_results WHERE workspace_id = $1 AND media_account_id = $2),
			(SELECT COUNT(*) FROM content_variants WHERE workspace_id = $1 AND media_account_id = $2),
			(SELECT COUNT(*) FROM matrix_commercial_event_links WHERE workspace_id = $1 AND media_account_id = $2)
	`, workspaceID, accountID).Scan(&publishSchedules, &publishJobs, &publishResults, &contentVariants, &commercialLinks); err != nil {
		return nil, err
	}

	blockers := []string{}
	if publishSchedules > 0 {
		blockers = append(blockers, fmt.Sprintf("publish_schedules=%d", publishSchedules))
	}
	if publishJobs > 0 {
		blockers = append(blockers, fmt.Sprintf("publish_jobs=%d", publishJobs))
	}
	if publishResults > 0 {
		blockers = append(blockers, fmt.Sprintf("publish_results=%d", publishResults))
	}
	if contentVariants > 0 {
		blockers = append(blockers, fmt.Sprintf("content_variants=%d", contentVariants))
	}
	if commercialLinks > 0 {
		blockers = append(blockers, fmt.Sprintf("commercial_events=%d", commercialLinks))
	}
	return blockers, nil
}

func (db *DB) DeleteMediaAccount(ctx context.Context, workspaceID string, accountID string) (bool, error) {
	if db == nil || db.conn == nil {
		return true, nil
	}

	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var lockedAccountID string
	if err = tx.QueryRowContext(ctx, `
		SELECT id FROM media_accounts WHERE workspace_id = $1 AND id = $2 FOR UPDATE
	`, workspaceID, accountID).Scan(&lockedAccountID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, tx.Commit()
		}
		return false, err
	}

	var publishSchedules int
	var publishJobs int
	var publishResults int
	var contentVariants int
	var commercialLinks int
	if err = tx.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM publish_schedules WHERE workspace_id = $1 AND media_account_id = $2),
			(SELECT COUNT(*) FROM publish_jobs WHERE workspace_id = $1 AND media_account_id = $2),
			(SELECT COUNT(*) FROM publish_results WHERE workspace_id = $1 AND media_account_id = $2),
			(SELECT COUNT(*) FROM content_variants WHERE workspace_id = $1 AND media_account_id = $2),
			(SELECT COUNT(*) FROM matrix_commercial_event_links WHERE workspace_id = $1 AND media_account_id = $2)
	`, workspaceID, accountID).Scan(&publishSchedules, &publishJobs, &publishResults, &contentVariants, &commercialLinks); err != nil {
		return false, err
	}
	if publishSchedules > 0 || publishJobs > 0 || publishResults > 0 || contentVariants > 0 || commercialLinks > 0 {
		return false, ErrMediaAccountDeleteBlocked
	}

	result, err := tx.ExecContext(ctx, `DELETE FROM media_accounts WHERE workspace_id = $1 AND id = $2`, workspaceID, accountID)
	if err != nil {
		return false, err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if rowsAffected == 0 {
		return false, tx.Commit()
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func saveMediaAccountTx(ctx context.Context, execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, item model.MediaAccount) error {
	credentials := map[string]string{}
	for key, value := range item.CredentialMeta {
		credentials[key] = value
	}
	credentials["connectMethodId"] = item.ConnectMethodID
	credentials["loginMethod"] = item.LoginMethod
	credentialsJSON, err := json.Marshal(credentials)
	if err != nil {
		return err
	}
	matrixMetadata, err := jsonText(item.MatrixMetadata)
	if err != nil {
		return err
	}
	lastCheckedAt := item.LastCheckedAt
	if lastCheckedAt.IsZero() {
		lastCheckedAt = time.Now().UTC()
	}
	_, err = execer.ExecContext(ctx, `
		INSERT INTO media_accounts (
			id, workspace_id, platform_id, name, external_id, status, credentials, expires_at, last_checked_at,
			account_group, ownership_type, operating_role, persona, positioning, target_audience,
			content_categories, health_status, health_notes, authorization_scopes, sync_enabled,
			last_sync_job_id, last_sync_status, last_sync_message, last_profile_synced_at, last_metrics_synced_at,
			next_sync_at, matrix_metadata, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9, $10, $11, $12, $13, $14, $15, $16::text[], $17, $18, $19::text[], $20, $21, $22, $23, $24, $25, $26, $27::jsonb, $28, $29)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id = EXCLUDED.workspace_id,
			platform_id = EXCLUDED.platform_id,
			name = EXCLUDED.name,
			external_id = EXCLUDED.external_id,
			status = EXCLUDED.status,
			credentials = EXCLUDED.credentials,
			expires_at = EXCLUDED.expires_at,
			last_checked_at = EXCLUDED.last_checked_at,
			account_group = EXCLUDED.account_group,
			ownership_type = EXCLUDED.ownership_type,
			operating_role = EXCLUDED.operating_role,
			persona = EXCLUDED.persona,
			positioning = EXCLUDED.positioning,
			target_audience = EXCLUDED.target_audience,
			content_categories = EXCLUDED.content_categories,
			health_status = EXCLUDED.health_status,
			health_notes = EXCLUDED.health_notes,
			authorization_scopes = EXCLUDED.authorization_scopes,
			sync_enabled = EXCLUDED.sync_enabled,
			last_sync_job_id = EXCLUDED.last_sync_job_id,
			last_sync_status = EXCLUDED.last_sync_status,
			last_sync_message = EXCLUDED.last_sync_message,
			last_profile_synced_at = EXCLUDED.last_profile_synced_at,
			last_metrics_synced_at = EXCLUDED.last_metrics_synced_at,
			next_sync_at = EXCLUDED.next_sync_at,
			matrix_metadata = EXCLUDED.matrix_metadata,
			updated_at = EXCLUDED.updated_at
	`, item.ID,
		item.WorkspaceID,
		item.PlatformID,
		item.Name,
		item.ExternalID,
		item.Status,
		string(credentialsJSON),
		item.ExpiresAt,
		lastCheckedAt,
		item.AccountGroup,
		defaultString(item.OwnershipType, "owned"),
		defaultString(item.OperatingRole, "primary"),
		item.Persona,
		item.Positioning,
		item.TargetAudience,
		pgTextArray(item.ContentCategories),
		defaultString(item.HealthStatus, mediaAccountHealthFromStatus(item.Status)),
		item.HealthNotes,
		pgTextArray(item.AuthorizationScopes),
		item.SyncEnabled,
		item.LastSyncJobID,
		item.LastSyncStatus,
		item.LastSyncMessage,
		item.LastProfileSyncedAt,
		item.LastMetricsSyncedAt,
		item.NextSyncAt,
		matrixMetadata,
		lastCheckedAt,
		time.Now().UTC(),
	)
	if err != nil {
		return err
	}
	_, err = execer.ExecContext(ctx, `
		INSERT INTO media_account_assignment_history (
			id, workspace_id, media_account_id, parent_account_id, account_group, operating_role,
			brand, business_line, region, store, responsible_user_id, responsible_user_name,
			effective_from, version, created_at
		)
		SELECT 'maah_' || a.id || '_v' || a.topology_version, a.workspace_id, a.id, a.parent_account_id,
			a.account_group, a.operating_role, a.brand, a.business_line, a.region, a.store,
			a.responsible_user_id, COALESCE(u.name, ''), a.created_at, a.topology_version, a.created_at
		FROM media_accounts a
		LEFT JOIN users u ON u.id = a.responsible_user_id
		WHERE a.workspace_id = $1 AND a.id = $2
		  AND NOT EXISTS (
			SELECT 1 FROM media_account_assignment_history h
			WHERE h.workspace_id = a.workspace_id AND h.media_account_id = a.id AND h.effective_to IS NULL
		  )
	`, item.WorkspaceID, item.ID)
	return err
}

func saveMediaAccountSyncJobTx(ctx context.Context, execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, item model.MediaAccountSyncJob) error {
	requestPayload, err := json.Marshal(nonNilAnyMap(item.RequestPayload))
	if err != nil {
		return err
	}
	resultSummary, err := json.Marshal(nonNilAnyMap(item.ResultSummary))
	if err != nil {
		return err
	}
	requestedAt := item.RequestedAt
	if requestedAt.IsZero() {
		requestedAt = time.Now().UTC()
	}
	createdAt := item.CreatedAt
	if createdAt.IsZero() {
		createdAt = requestedAt
	}
	updatedAt := item.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	idempotencyKey := item.IdempotencyKey
	if idempotencyKey == "" {
		idempotencyKey = fmt.Sprintf("%s:%s:%s", defaultString(item.SyncType, "metrics"), item.MediaAccountID, requestedAt.Format("20060102150405"))
	}
	requestHash := MediaAccountSyncRequestHash(item.SyncType, nonNilAnyMap(item.RequestPayload))

	_, err = execer.ExecContext(ctx, `
		INSERT INTO media_account_sync_jobs (
			id,
			workspace_id,
			media_account_id,
			platform_id,
			requested_by_user_id,
			sync_type,
			status,
			requested_at,
			started_at,
			finished_at,
			idempotency_key,
			request_payload,
			request_hash,
			result_summary,
			error_message,
			created_at,
			updated_at
		)
		VALUES ($1, $2, $3, $4, nullif($5, ''), $6, $7, $8, $9, $10, $11, $12::jsonb, $13, $14::jsonb, $15, $16, $17)
		ON CONFLICT (workspace_id, media_account_id, idempotency_key) DO UPDATE SET
			sync_type = EXCLUDED.sync_type,
			status = EXCLUDED.status,
			started_at = EXCLUDED.started_at,
			finished_at = EXCLUDED.finished_at,
			request_payload = EXCLUDED.request_payload,
			request_hash = EXCLUDED.request_hash,
			result_summary = EXCLUDED.result_summary,
			error_message = EXCLUDED.error_message,
			updated_at = EXCLUDED.updated_at
	`, item.ID,
		item.WorkspaceID,
		item.MediaAccountID,
		item.PlatformID,
		item.RequestedByUserID,
		defaultString(item.SyncType, "metrics"),
		defaultString(item.Status, "completed"),
		requestedAt,
		item.StartedAt,
		item.FinishedAt,
		idempotencyKey,
		string(requestPayload),
		requestHash,
		string(resultSummary),
		item.ErrorMessage,
		createdAt,
		updatedAt,
	)
	return err
}

func (db *DB) SaveMediaAccountMetricSnapshot(ctx context.Context, item model.MediaAccountMetricSnapshot) error {
	if db == nil || db.conn == nil {
		return nil
	}

	return saveMediaAccountMetricSnapshotTx(ctx, db.conn, item)
}

func saveMediaAccountMetricSnapshotTx(ctx context.Context, execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, item model.MediaAccountMetricSnapshot) error {

	audienceSignals, err := json.Marshal(nonNilAnyMap(item.AudienceSignals))
	if err != nil {
		return err
	}
	profile, err := json.Marshal(nonNilAnyMap(item.Profile))
	if err != nil {
		return err
	}
	rawMetrics, err := json.Marshal(nonNilAnyMap(item.RawMetrics))
	if err != nil {
		return err
	}
	capturedAt := item.CapturedAt
	if capturedAt.IsZero() {
		capturedAt = time.Now().UTC()
	}
	createdAt := item.CreatedAt
	if createdAt.IsZero() {
		createdAt = capturedAt
	}

	_, err = execer.ExecContext(ctx, `
		INSERT INTO media_account_metric_snapshots (
			id,
			workspace_id,
			media_account_id,
			platform_id,
			source,
			captured_at,
			follower_count,
			following_count,
			content_count,
			total_like_count,
			total_favorite_count,
			total_comment_count,
			total_share_count,
			engagement_rate,
			audience_signals,
			profile,
			raw_metrics,
			freshness_status,
			created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15::jsonb, $16::jsonb, $17::jsonb, $18, $19)
		ON CONFLICT (workspace_id, media_account_id, captured_at, source) DO UPDATE SET
			follower_count = EXCLUDED.follower_count,
			following_count = EXCLUDED.following_count,
			content_count = EXCLUDED.content_count,
			total_like_count = EXCLUDED.total_like_count,
			total_favorite_count = EXCLUDED.total_favorite_count,
			total_comment_count = EXCLUDED.total_comment_count,
			total_share_count = EXCLUDED.total_share_count,
			engagement_rate = EXCLUDED.engagement_rate,
			audience_signals = EXCLUDED.audience_signals,
			profile = EXCLUDED.profile,
			raw_metrics = EXCLUDED.raw_metrics,
			freshness_status = EXCLUDED.freshness_status
	`, item.ID,
		item.WorkspaceID,
		item.MediaAccountID,
		item.PlatformID,
		defaultString(item.Source, "manual"),
		capturedAt,
		item.FollowerCount,
		item.FollowingCount,
		item.ContentCount,
		item.TotalLikeCount,
		item.TotalFavoriteCount,
		item.TotalCommentCount,
		item.TotalShareCount,
		item.EngagementRate,
		string(audienceSignals),
		string(profile),
		string(rawMetrics),
		defaultString(item.FreshnessStatus, "fresh"),
		createdAt,
	)
	return err
}

func (db *DB) SaveContentMetric(ctx context.Context, item model.ContentMetric) error {
	if db == nil || db.conn == nil {
		return nil
	}

	return saveContentMetricTx(ctx, db.conn, item)
}

func saveContentMetricTx(ctx context.Context, execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, item model.ContentMetric) error {
	attributionMetadata, err := json.Marshal(nonNilAnyMap(item.AttributionMetadata))
	if err != nil {
		return err
	}
	rawMetrics, err := json.Marshal(nonNilAnyMap(item.RawMetrics))
	if err != nil {
		return err
	}
	capturedAt := item.CapturedAt
	if capturedAt.IsZero() {
		capturedAt = time.Now().UTC()
	}
	metricDate := item.MetricDate
	if metricDate == "" {
		metricDate = capturedAt.Format("2006-01-02")
	}
	createdAt := item.CreatedAt
	if createdAt.IsZero() {
		createdAt = capturedAt
	}

	_, err = execer.ExecContext(ctx, `
		INSERT INTO content_metrics (
			id,
			workspace_id,
			content_id,
			publish_job_id,
			media_account_id,
			platform_id,
			external_content_id,
			external_url,
			metric_date,
			captured_at,
			impression_count,
			view_count,
			like_count,
			comment_count,
			share_count,
			favorite_count,
			click_count,
			engagement_rate,
			attribution_metadata,
			raw_metrics,
			created_at,
			updated_at
		)
		VALUES ($1, $2, $3, nullif($4, ''), $5, $6, $7, $8, $9::date, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19::jsonb, $20::jsonb, $21, $22)
		ON CONFLICT (id) DO UPDATE SET
			publish_job_id = EXCLUDED.publish_job_id,
			external_content_id = EXCLUDED.external_content_id,
			external_url = EXCLUDED.external_url,
			metric_date = EXCLUDED.metric_date,
			captured_at = EXCLUDED.captured_at,
			impression_count = EXCLUDED.impression_count,
			view_count = EXCLUDED.view_count,
			like_count = EXCLUDED.like_count,
			comment_count = EXCLUDED.comment_count,
			share_count = EXCLUDED.share_count,
			favorite_count = EXCLUDED.favorite_count,
			click_count = EXCLUDED.click_count,
			engagement_rate = EXCLUDED.engagement_rate,
			attribution_metadata = EXCLUDED.attribution_metadata,
			raw_metrics = EXCLUDED.raw_metrics,
			updated_at = EXCLUDED.updated_at
		WHERE
			CASE content_metrics.attribution_metadata->>'confidence'
				WHEN 'high' THEN 3
				WHEN 'medium' THEN 2
				WHEN 'low' THEN 1
				ELSE 0
			END <= CASE EXCLUDED.attribution_metadata->>'confidence'
				WHEN 'high' THEN 3
				WHEN 'medium' THEN 2
				WHEN 'low' THEN 1
				ELSE 0
			END
	`, item.ID,
		item.WorkspaceID,
		item.ContentID,
		item.PublishJobID,
		item.MediaAccountID,
		item.PlatformID,
		item.ExternalContentID,
		item.ExternalURL,
		metricDate,
		capturedAt,
		item.ImpressionCount,
		item.ViewCount,
		item.LikeCount,
		item.CommentCount,
		item.ShareCount,
		item.FavoriteCount,
		item.ClickCount,
		item.EngagementRate,
		string(attributionMetadata),
		string(rawMetrics),
		createdAt,
		time.Now().UTC(),
	)
	return err
}

func updateMediaAccountMetricsSyncedAtTx(ctx context.Context, execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, workspaceID string, accountID string, capturedAt time.Time) error {
	if capturedAt.IsZero() {
		capturedAt = time.Now().UTC()
	}
	_, err := execer.ExecContext(ctx, `
		UPDATE media_accounts
		SET
			last_metrics_synced_at = $3,
			updated_at = $4
		WHERE workspace_id = $1
		  AND id = $2
	`, workspaceID, accountID, capturedAt, time.Now().UTC())
	return err
}

func (db *DB) updateMediaAccountSyncState(ctx context.Context, item model.MediaAccountSyncJob) error {
	return updateMediaAccountSyncStateTx(ctx, db.conn, item)
}

func updateMediaAccountSyncStateTx(ctx context.Context, execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, item model.MediaAccountSyncJob) error {
	message := item.ErrorMessage
	if message == "" {
		message = fmt.Sprintf("%s sync %s", defaultString(item.SyncType, "metrics"), defaultString(item.Status, "queued"))
	}
	_, err := execer.ExecContext(ctx, `
		UPDATE media_accounts
		SET
			last_sync_job_id = $3,
			last_sync_status = $4,
			last_sync_message = $5,
			updated_at = $6
		WHERE workspace_id = $1
		  AND id = $2
	`, item.WorkspaceID,
		item.MediaAccountID,
		item.ID,
		item.Status,
		message,
		time.Now().UTC(),
	)
	return err
}

func scanMediaAccountMatrixItem(rows interface {
	Scan(dest ...any) error
}) (model.MediaAccountMatrixItem, error) {
	var item model.MediaAccountMatrixItem
	var credentials, contentCategories, authorizationScopes, matrixMetadata string
	var expiresAt, lastProfileSyncedAt, lastMetricsSyncedAt, nextSyncAt sql.NullTime
	var credentialFields string
	var snapshotID, snapshotSource, snapshotFreshness string
	var snapshotCapturedAt, snapshotCreatedAt sql.NullTime
	var snapshotFollowerCount, snapshotFollowingCount, snapshotContentCount int
	var snapshotTotalLikeCount, snapshotTotalFavoriteCount, snapshotTotalCommentCount, snapshotTotalShareCount int
	var snapshotEngagementRate float64
	var snapshotAudienceSignals, snapshotProfile, snapshotRawMetrics string
	var syncJobID, syncRequestedByUserID, syncType, syncStatus, idempotencyKey, requestPayload, resultSummary, errorMessage, syncLastErrorCode, syncAttemptHistory string
	var syncRequestedAt, syncStartedAt, syncFinishedAt, syncLastAttemptAt, syncNextAttemptAt, syncCreatedAt, syncUpdatedAt sql.NullTime
	var syncAttemptCount, syncMaxAttempts int
	var contentMetricCount int

	if err := rows.Scan(
		&item.Account.ID,
		&item.Account.WorkspaceID,
		&item.Account.PlatformID,
		&item.Account.Name,
		&item.Account.ExternalID,
		&item.Account.Status,
		&credentials,
		&expiresAt,
		&item.Account.LastCheckedAt,
		&item.Account.AccountGroup,
		&item.Account.ParentAccountID,
		&item.Account.OwnershipType,
		&item.Account.OperatingRole,
		&item.Account.Brand,
		&item.Account.BusinessLine,
		&item.Account.Region,
		&item.Account.Store,
		&item.Account.ResponsibleUserID,
		&item.Account.TopologyVersion,
		&item.Account.Persona,
		&item.Account.Positioning,
		&item.Account.TargetAudience,
		&contentCategories,
		&item.Account.HealthStatus,
		&item.Account.HealthNotes,
		&authorizationScopes,
		&item.Account.SyncEnabled,
		&item.Account.LastSyncJobID,
		&item.Account.LastSyncStatus,
		&item.Account.LastSyncMessage,
		&lastProfileSyncedAt,
		&lastMetricsSyncedAt,
		&nextSyncAt,
		&matrixMetadata,
		&item.Platform.ID,
		&item.Platform.Name,
		&item.Platform.Type,
		&item.Platform.Enabled,
		&item.Platform.SupportsArticle,
		&item.Platform.SupportsImage,
		&item.Platform.SupportsScheduling,
		&credentialFields,
		&snapshotID,
		&snapshotSource,
		&snapshotCapturedAt,
		&snapshotFollowerCount,
		&snapshotFollowingCount,
		&snapshotContentCount,
		&snapshotTotalLikeCount,
		&snapshotTotalFavoriteCount,
		&snapshotTotalCommentCount,
		&snapshotTotalShareCount,
		&snapshotEngagementRate,
		&snapshotAudienceSignals,
		&snapshotProfile,
		&snapshotRawMetrics,
		&snapshotFreshness,
		&snapshotCreatedAt,
		&syncJobID,
		&syncRequestedByUserID,
		&syncType,
		&syncStatus,
		&syncRequestedAt,
		&syncStartedAt,
		&syncFinishedAt,
		&idempotencyKey,
		&requestPayload,
		&resultSummary,
		&errorMessage,
		&syncAttemptCount,
		&syncMaxAttempts,
		&syncLastAttemptAt,
		&syncNextAttemptAt,
		&syncLastErrorCode,
		&syncAttemptHistory,
		&syncCreatedAt,
		&syncUpdatedAt,
		&contentMetricCount,
	); err != nil {
		return model.MediaAccountMatrixItem{}, err
	}

	hydrateMediaAccountFromStorage(&item.Account, credentials, contentCategories, authorizationScopes, matrixMetadata, expiresAt, lastProfileSyncedAt, lastMetricsSyncedAt, nextSyncAt)
	item.Platform.CredentialFields = decodeStringSlice(credentialFields)
	item.ContentMetricCount = contentMetricCount
	item.DataFreshness = mediaAccountDataFreshness(item.Account, snapshotCapturedAt)
	item.Warnings = mediaAccountMatrixWarnings(item.Account, item.Platform, item.DataFreshness)

	if snapshotID != "" && snapshotCapturedAt.Valid {
		item.LatestSnapshot = &model.MediaAccountMetricSnapshot{
			ID:                 snapshotID,
			WorkspaceID:        item.Account.WorkspaceID,
			MediaAccountID:     item.Account.ID,
			PlatformID:         item.Account.PlatformID,
			Source:             snapshotSource,
			CapturedAt:         snapshotCapturedAt.Time,
			FollowerCount:      snapshotFollowerCount,
			FollowingCount:     snapshotFollowingCount,
			ContentCount:       snapshotContentCount,
			TotalLikeCount:     snapshotTotalLikeCount,
			TotalFavoriteCount: snapshotTotalFavoriteCount,
			TotalCommentCount:  snapshotTotalCommentCount,
			TotalShareCount:    snapshotTotalShareCount,
			EngagementRate:     snapshotEngagementRate,
			AudienceSignals:    decodeAnyMap(snapshotAudienceSignals),
			Profile:            decodeAnyMap(snapshotProfile),
			RawMetrics:         decodeAnyMap(snapshotRawMetrics),
			FreshnessStatus:    defaultString(snapshotFreshness, "fresh"),
			CreatedAt:          nullableTimeValue(snapshotCreatedAt),
		}
	}
	if syncJobID != "" && syncRequestedAt.Valid {
		item.LatestSyncJob = &model.MediaAccountSyncJob{
			ID:                syncJobID,
			WorkspaceID:       item.Account.WorkspaceID,
			MediaAccountID:    item.Account.ID,
			PlatformID:        item.Account.PlatformID,
			RequestedByUserID: syncRequestedByUserID,
			SyncType:          syncType,
			Status:            syncStatus,
			RequestedAt:       syncRequestedAt.Time,
			StartedAt:         nullableTimePtr(syncStartedAt),
			FinishedAt:        nullableTimePtr(syncFinishedAt),
			IdempotencyKey:    idempotencyKey,
			RequestPayload:    decodeAnyMap(requestPayload),
			ResultSummary:     decodeAnyMap(resultSummary),
			ErrorMessage:      errorMessage,
			AttemptCount:      syncAttemptCount,
			MaxAttempts:       syncMaxAttempts,
			LastAttemptAt:     nullableTimePtr(syncLastAttemptAt),
			NextAttemptAt:     nullableTimePtr(syncNextAttemptAt),
			LastErrorCode:     syncLastErrorCode,
			AttemptHistory:    decodeSyncAttemptHistory(syncAttemptHistory),
			CreatedAt:         nullableTimeValue(syncCreatedAt),
			UpdatedAt:         nullableTimeValue(syncUpdatedAt),
		}
	}
	return item, nil
}

func hydrateMediaAccountFromStorage(
	item *model.MediaAccount,
	credentials string,
	contentCategories string,
	authorizationScopes string,
	matrixMetadata string,
	expiresAt sql.NullTime,
	lastProfileSyncedAt sql.NullTime,
	lastMetricsSyncedAt sql.NullTime,
	nextSyncAt sql.NullTime,
) {
	item.CredentialMeta = decodeStringMap(credentials)
	item.ConnectMethodID = item.CredentialMeta["connectMethodId"]
	item.LoginMethod = item.CredentialMeta["loginMethod"]
	if item.LoginMethod == "" {
		item.LoginMethod = domain.LoginMethodForConnectMethodID(item.ConnectMethodID)
	}
	if item.ConnectMethodID == "" {
		item.ConnectMethodID = defaultConnectMethodIDForLoginMethod(item.LoginMethod)
	}
	delete(item.CredentialMeta, "connectMethodId")
	delete(item.CredentialMeta, "loginMethod")
	item.ContentCategories = decodeStringSlice(contentCategories)
	item.AuthorizationScopes = decodeStringSlice(authorizationScopes)
	item.MatrixMetadata = decodeAnyMap(matrixMetadata)
	if item.OwnershipType == "" {
		item.OwnershipType = "owned"
	}
	if item.OperatingRole == "" {
		item.OperatingRole = "primary"
	}
	if item.HealthStatus == "" {
		item.HealthStatus = mediaAccountHealthFromStatus(item.Status)
	}
	if expiresAt.Valid {
		item.ExpiresAt = &expiresAt.Time
	}
	item.LastProfileSyncedAt = nullableTimePtr(lastProfileSyncedAt)
	item.LastMetricsSyncedAt = nullableTimePtr(lastMetricsSyncedAt)
	item.NextSyncAt = nullableTimePtr(nextSyncAt)
}

func mediaAccountHealthFromStatus(status string) string {
	switch status {
	case "connected":
		return "healthy"
	case "pending_login", "qr_waiting":
		return "needs_authorization"
	case "expired":
		return "expired"
	default:
		return "unknown"
	}
}

func mediaAccountDataFreshness(account model.MediaAccount, snapshotCapturedAt sql.NullTime) string {
	now := time.Now().UTC()
	if snapshotCapturedAt.Valid {
		age := now.Sub(snapshotCapturedAt.Time)
		switch {
		case age <= 24*time.Hour:
			return "fresh"
		case age <= 72*time.Hour:
			return "stale"
		default:
			return "expired"
		}
	}
	if account.LastMetricsSyncedAt != nil {
		age := now.Sub(*account.LastMetricsSyncedAt)
		if age <= 72*time.Hour {
			return "stale"
		}
		return "expired"
	}
	return "missing"
}

func mediaAccountMatrixWarnings(account model.MediaAccount, platform model.MediaPlatform, freshness string) []string {
	warnings := []string{}
	if !platform.Enabled {
		warnings = append(warnings, "media platform is disabled")
	}
	if account.Status != "connected" {
		warnings = append(warnings, "media account authorization is not connected")
	}
	if freshness == "missing" {
		warnings = append(warnings, "metrics have not been synced")
	} else if freshness == "expired" {
		warnings = append(warnings, "metrics are older than the freshness window")
	}
	return warnings
}

func decodeAnyMap(value string) map[string]any {
	value = defaultString(value, "{}")
	var result map[string]any
	if err := json.Unmarshal([]byte(value), &result); err != nil || result == nil {
		return map[string]any{}
	}
	return result
}

func nonNilAnyMap(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	return value
}

func nullableTimePtr(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}

func nullableTimeValue(value sql.NullTime) time.Time {
	if !value.Valid {
		return time.Time{}
	}
	return value.Time
}

func defaultString(value string, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func defaultConnectMethodIDForLoginMethod(value string) string {
	switch value {
	case "qr":
		return "qr_browser"
	case "phone":
		return "phone_sms_browser"
	case "api":
		return "api_token"
	default:
		return "manual_publish"
	}
}

func jsonText(value map[string]any) (string, error) {
	data, err := json.Marshal(nonNilAnyMap(value))
	if err != nil {
		return "", fmt.Errorf("marshal json metadata: %w", err)
	}
	return string(data), nil
}
