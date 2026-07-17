package matrixalerts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"geopress/backend/internal/database"
	"geopress/backend/internal/domain"
	"geopress/backend/internal/model"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *database.DB) *PostgresStore {
	if db == nil {
		return &PostgresStore{}
	}
	return &PostgresStore{db: db.SQL()}
}

func (s *PostgresStore) LoadEvaluationInput(ctx context.Context) (EvaluationInput, error) {
	input := EvaluationInput{Platforms: map[string]PlatformEvidence{}, Snapshots: map[string][]model.MediaAccountMetricSnapshot{},
		SyncJobs: map[string][]model.MediaAccountSyncJob{}, PublishRuns: map[string][]model.PublishJobRun{}, RuleStates: map[string]RuleState{}}
	if s == nil || s.db == nil {
		return input, nil
	}
	var err error
	if input.Accounts, err = s.loadAccounts(ctx); err != nil {
		return input, fmt.Errorf("load alert accounts: %w", err)
	}
	if input.Platforms, err = s.loadPlatforms(ctx); err != nil {
		return input, fmt.Errorf("load alert platforms: %w", err)
	}
	if input.Snapshots, err = s.loadSnapshots(ctx); err != nil {
		return input, fmt.Errorf("load alert snapshots: %w", err)
	}
	if input.SyncJobs, err = s.loadSyncJobs(ctx); err != nil {
		return input, fmt.Errorf("load alert sync jobs: %w", err)
	}
	if input.PublishJobs, err = s.loadPublishJobs(ctx); err != nil {
		return input, fmt.Errorf("load alert publish jobs: %w", err)
	}
	if input.PublishRuns, err = s.loadPublishRuns(ctx); err != nil {
		return input, fmt.Errorf("load alert publish runs: %w", err)
	}
	if input.RuleStates, err = s.loadRuleStates(ctx); err != nil {
		return input, fmt.Errorf("load alert rule states: %w", err)
	}
	return input, nil
}

func (s *PostgresStore) loadAccounts(ctx context.Context) ([]model.MediaAccount, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, workspace_id, platform_id, status, expires_at,
			COALESCE(health_status, ''), COALESCE(health_notes, ''),
			COALESCE(last_sync_status, ''), last_metrics_synced_at
		FROM media_accounts
		ORDER BY workspace_id, id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.MediaAccount{}
	for rows.Next() {
		var item model.MediaAccount
		var expiresAt, lastMetrics sql.NullTime
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.PlatformID, &item.Status, &expiresAt,
			&item.HealthStatus, &item.HealthNotes, &item.LastSyncStatus, &lastMetrics); err != nil {
			return nil, err
		}
		if expiresAt.Valid {
			item.ExpiresAt = &expiresAt.Time
		}
		if lastMetrics.Valid {
			item.LastMetricsSyncedAt = &lastMetrics.Time
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) loadPlatforms(ctx context.Context) (map[string]PlatformEvidence, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, type, capabilities::text FROM media_platforms WHERE enabled = TRUE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := map[string]PlatformEvidence{}
	for rows.Next() {
		var id, platformType, raw string
		if err := rows.Scan(&id, &platformType, &raw); err != nil {
			return nil, err
		}
		var capabilities domain.MediaPlatformCapabilities
		_ = json.Unmarshal([]byte(raw), &capabilities)
		capabilities = domain.EnsureMediaSyncCapabilities(platformType, capabilities)
		items[id] = PlatformEvidence{ID: id, MetricIngestionEnabled: capabilities.HasCapability(domain.ConnectorCapabilityMetricIngestion)}
	}
	return items, rows.Err()
}

func (s *PostgresStore) loadSnapshots(ctx context.Context) (map[string][]model.MediaAccountMetricSnapshot, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, workspace_id, media_account_id, platform_id, captured_at, follower_count, raw_metrics::text
		FROM (
			SELECT s.*, ROW_NUMBER() OVER (PARTITION BY workspace_id, media_account_id ORDER BY captured_at DESC, created_at DESC, id DESC) AS rn
			FROM media_account_metric_snapshots s
		) ranked
		WHERE rn <= 24
		ORDER BY workspace_id, media_account_id, captured_at
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := map[string][]model.MediaAccountMetricSnapshot{}
	for rows.Next() {
		var item model.MediaAccountMetricSnapshot
		var raw string
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.MediaAccountID, &item.PlatformID, &item.CapturedAt, &item.FollowerCount, &raw); err != nil {
			return nil, err
		}
		item.RawMetrics = decodeMap(raw)
		items[item.MediaAccountID] = append(items[item.MediaAccountID], item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) loadSyncJobs(ctx context.Context) (map[string][]model.MediaAccountSyncJob, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT ON (workspace_id, media_account_id)
			id, workspace_id, media_account_id, platform_id, status, requested_at,
			attempt_count, max_attempts, COALESCE(last_error_code, ''), COALESCE(error_message, '')
		FROM media_account_sync_jobs
		ORDER BY workspace_id, media_account_id, requested_at DESC, created_at DESC, id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := map[string][]model.MediaAccountSyncJob{}
	for rows.Next() {
		var item model.MediaAccountSyncJob
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.MediaAccountID, &item.PlatformID, &item.Status, &item.RequestedAt,
			&item.AttemptCount, &item.MaxAttempts, &item.LastErrorCode, &item.ErrorMessage); err != nil {
			return nil, err
		}
		items[item.MediaAccountID] = []model.MediaAccountSyncJob{item}
	}
	return items, rows.Err()
}

func (s *PostgresStore) loadPublishJobs(ctx context.Context) ([]model.PublishJob, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, workspace_id, COALESCE(content_id, ''), media_account_id, status, scheduled_at, COALESCE(last_message, '')
		FROM publish_jobs
		WHERE status IN ('failed', 'succeeded')
		   OR EXISTS (SELECT 1 FROM matrix_alerts a WHERE a.workspace_id = publish_jobs.workspace_id AND a.rule_type = 'publish_failed' AND a.resource_id = publish_jobs.id)
		ORDER BY workspace_id, id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.PublishJob{}
	for rows.Next() {
		var item model.PublishJob
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.ContentID, &item.MediaAccountID, &item.Status, &item.ScheduledAt, &item.LastMessage); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) loadPublishRuns(ctx context.Context) (map[string][]model.PublishJobRun, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT ON (workspace_id, job_id) id, workspace_id, job_id, attempt, status, COALESCE(error_message, ''), created_at, updated_at
		FROM publish_job_runs
		ORDER BY workspace_id, job_id, attempt DESC, created_at DESC, id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := map[string][]model.PublishJobRun{}
	for rows.Next() {
		var item model.PublishJobRun
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.JobID, &item.Attempt, &item.Status, &item.ErrorMessage, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items[item.JobID] = []model.PublishJobRun{item}
	}
	return items, rows.Err()
}

func (s *PostgresStore) loadRuleStates(ctx context.Context) (map[string]RuleState, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT workspace_id, rule_type, resource_type, resource_id, baseline_fingerprint, last_fingerprint,
			last_decision, state_data::text, evaluated_at, version
		FROM matrix_alert_rule_states
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := map[string]RuleState{}
	for rows.Next() {
		var item RuleState
		var raw string
		if err := rows.Scan(&item.WorkspaceID, &item.RuleType, &item.ResourceType, &item.ResourceID, &item.BaselineFingerprint,
			&item.LastFingerprint, &item.LastDecision, &raw, &item.EvaluatedAt, &item.Version); err != nil {
			return nil, err
		}
		item.StateData = decodeMap(raw)
		items[RuleStateKey(item.WorkspaceID, item.RuleType, item.ResourceType, item.ResourceID)] = item
	}
	return items, rows.Err()
}

func (s *PostgresStore) ApplyDecisions(ctx context.Context, decisions []Decision, now time.Time) error {
	if s == nil || s.db == nil {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// 多副本 evaluator 串行化同一周期，避免同一 dedupe_key 被重复计为 occurrence。
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('matrix_alert_evaluator'))`); err != nil {
		return err
	}
	for _, decision := range decisions {
		if err = upsertRuleState(ctx, tx, decision.RuleState, now); err != nil {
			return err
		}
		existing, found, err := alertByDedupeTx(ctx, tx, decision.WorkspaceID, decision.DedupeKey)
		if err != nil {
			return err
		}
		var existingPtr *Alert
		if found {
			existingPtr = &existing
		}
		result := ApplyDecision(existingPtr, decision, now)
		if result.Alert.ID == "" {
			continue
		}
		if result.CreateAlert {
			if err = insertAlertTx(ctx, tx, result.Alert); err != nil {
				return err
			}
		} else if result.Changed {
			if err = updateAlertTx(ctx, tx, result.Alert); err != nil {
				return err
			}
		} else if found {
			if _, err = tx.ExecContext(ctx, `UPDATE matrix_alerts SET evaluated_at = $3, last_observed_at = $4 WHERE workspace_id = $1 AND id = $2`, result.Alert.WorkspaceID, result.Alert.ID, now, result.Alert.LastObservedAt); err != nil {
				return err
			}
		}
		if result.Changed {
			if err = insertEventTx(ctx, tx, EventForLifecycle(result.Alert, result, now)); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *PostgresStore) List(ctx context.Context, workspaceID string, filter Filter) (Page, error) {
	if s == nil || s.db == nil {
		return Page{Items: []Alert{}}, nil
	}
	rows, err := s.db.QueryContext(ctx, alertSelect+` WHERE workspace_id = $1 ORDER BY last_observed_at DESC, id DESC`, workspaceID)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := []Alert{}
	for rows.Next() {
		item, err := scanAlert(rows)
		if err != nil {
			return Page{}, err
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return Page{}, err
	}
	return Paginate(items, filter)
}

func (s *PostgresStore) Get(ctx context.Context, workspaceID, alertID string) (Alert, error) {
	if s == nil || s.db == nil {
		return Alert{}, ErrAlertNotFound
	}
	item, err := scanAlert(s.db.QueryRowContext(ctx, alertSelect+` WHERE workspace_id = $1 AND id = $2`, workspaceID, alertID))
	if errors.Is(err, sql.ErrNoRows) {
		return Alert{}, ErrAlertNotFound
	}
	return item, err
}

func (s *PostgresStore) Events(ctx context.Context, workspaceID, alertID string) ([]Event, error) {
	if _, err := s.Get(ctx, workspaceID, alertID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, workspace_id, alert_id, event_type, from_status, to_status, COALESCE(actor_user_id, ''), evidence::text, created_at
		FROM matrix_alert_events WHERE workspace_id = $1 AND alert_id = $2 ORDER BY created_at DESC, id DESC
	`, workspaceID, alertID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Event{}
	for rows.Next() {
		var item Event
		var raw string
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.AlertID, &item.EventType, &item.FromStatus, &item.ToStatus, &item.ActorUserID, &raw, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.Evidence = decodeMap(raw)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) Mutate(ctx context.Context, command Mutation, now time.Time) (Alert, error) {
	if s == nil || s.db == nil {
		return Alert{}, ErrAlertNotFound
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Alert{}, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := scanAlert(tx.QueryRowContext(ctx, alertSelect+` WHERE workspace_id = $1 AND id = $2 FOR UPDATE`, command.WorkspaceID, command.AlertID))
	if errors.Is(err, sql.ErrNoRows) {
		return Alert{}, ErrAlertNotFound
	}
	if err != nil {
		return Alert{}, err
	}
	if command.ExpectedVersion != current.Version {
		return Alert{}, ErrVersionConflict
	}
	if command.Action == "assign" && command.AssigneeUserID != "" {
		var exists bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM workspace_members WHERE workspace_id = $1 AND user_id = $2)`, command.WorkspaceID, command.AssigneeUserID).Scan(&exists); err != nil {
			return Alert{}, err
		}
		if !exists {
			return Alert{}, ErrAssigneeNotFound
		}
	}
	next, eventType, err := ApplyOperatorMutation(current, command, now)
	if err != nil {
		return Alert{}, err
	}
	if eventType == "" {
		if err = tx.Commit(); err != nil {
			return Alert{}, err
		}
		return next, nil
	}
	if err = updateAlertTx(ctx, tx, next); err != nil {
		return Alert{}, err
	}
	event := Event{ID: newID("maev"), WorkspaceID: next.WorkspaceID, AlertID: next.ID, EventType: eventType,
		FromStatus: current.Status, ToStatus: next.Status, ActorUserID: command.ActorUserID,
		Evidence: map[string]any{"assigneeUserId": next.AssigneeUserID, "note": strings.TrimSpace(command.Note)}, CreatedAt: now}
	if err = insertEventTx(ctx, tx, event); err != nil {
		return Alert{}, err
	}
	if err = tx.Commit(); err != nil {
		return Alert{}, err
	}
	return next, nil
}

const alertSelect = `SELECT id, workspace_id, COALESCE(media_account_id, ''), rule_type, resource_type, resource_id,
	status, severity, title, message, dedupe_key, fingerprint, evidence::text,
	first_observed_at, last_observed_at, current_cycle_started_at, evaluated_at,
	occurrence_count, recurrence_count, COALESCE(assignee_user_id, ''),
	COALESCE(acknowledged_by_user_id, ''), acknowledged_at, COALESCE(resolved_by_user_id, ''), resolved_at,
	version, created_at, updated_at FROM matrix_alerts`

type rowScanner interface{ Scan(...any) error }

func scanAlert(row rowScanner) (Alert, error) {
	var item Alert
	var raw string
	var acknowledgedAt, resolvedAt sql.NullTime
	err := row.Scan(&item.ID, &item.WorkspaceID, &item.MediaAccountID, &item.RuleType, &item.ResourceType, &item.ResourceID,
		&item.Status, &item.Severity, &item.Title, &item.Message, &item.DedupeKey, &item.Fingerprint, &raw,
		&item.FirstObservedAt, &item.LastObservedAt, &item.CurrentCycleStartedAt, &item.EvaluatedAt,
		&item.OccurrenceCount, &item.RecurrenceCount, &item.AssigneeUserID,
		&item.AcknowledgedByUserID, &acknowledgedAt, &item.ResolvedByUserID, &resolvedAt,
		&item.Version, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		return Alert{}, err
	}
	item.Evidence = decodeMap(raw)
	if acknowledgedAt.Valid {
		item.AcknowledgedAt = &acknowledgedAt.Time
	}
	if resolvedAt.Valid {
		item.ResolvedAt = &resolvedAt.Time
	}
	return item, nil
}

func alertByDedupeTx(ctx context.Context, tx *sql.Tx, workspaceID, dedupeKey string) (Alert, bool, error) {
	item, err := scanAlert(tx.QueryRowContext(ctx, alertSelect+` WHERE workspace_id = $1 AND dedupe_key = $2 FOR UPDATE`, workspaceID, dedupeKey))
	if errors.Is(err, sql.ErrNoRows) {
		return Alert{}, false, nil
	}
	return item, err == nil, err
}

func insertAlertTx(ctx context.Context, tx *sql.Tx, item Alert) error {
	evidence, _ := json.Marshal(item.Evidence)
	_, err := tx.ExecContext(ctx, `
		INSERT INTO matrix_alerts (id, workspace_id, media_account_id, rule_type, resource_type, resource_id, status, severity,
			title, message, dedupe_key, fingerprint, evidence, first_observed_at, last_observed_at, current_cycle_started_at,
			evaluated_at, occurrence_count, recurrence_count, version, created_at, updated_at)
		VALUES ($1,$2,NULLIF($3,''),$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14,$15,$16,$17,$18,$19,$20,$21,$22)
	`, item.ID, item.WorkspaceID, item.MediaAccountID, item.RuleType, item.ResourceType, item.ResourceID, item.Status, item.Severity,
		item.Title, item.Message, item.DedupeKey, item.Fingerprint, string(evidence), item.FirstObservedAt, item.LastObservedAt,
		item.CurrentCycleStartedAt, item.EvaluatedAt, item.OccurrenceCount, item.RecurrenceCount, item.Version, item.CreatedAt, item.UpdatedAt)
	return err
}

func updateAlertTx(ctx context.Context, tx *sql.Tx, item Alert) error {
	evidence, _ := json.Marshal(item.Evidence)
	_, err := tx.ExecContext(ctx, `
		UPDATE matrix_alerts SET status=$3,severity=$4,title=$5,message=$6,fingerprint=$7,evidence=$8::jsonb,
			last_observed_at=$9,current_cycle_started_at=$10,evaluated_at=$11,occurrence_count=$12,recurrence_count=$13,
			assignee_user_id=NULLIF($14,''),acknowledged_by_user_id=NULLIF($15,''),acknowledged_at=$16,
			resolved_by_user_id=NULLIF($17,''),resolved_at=$18,version=$19,updated_at=$20
		WHERE workspace_id=$1 AND id=$2
	`, item.WorkspaceID, item.ID, item.Status, item.Severity, item.Title, item.Message, item.Fingerprint, string(evidence),
		item.LastObservedAt, item.CurrentCycleStartedAt, item.EvaluatedAt, item.OccurrenceCount, item.RecurrenceCount,
		item.AssigneeUserID, item.AcknowledgedByUserID, item.AcknowledgedAt, item.ResolvedByUserID, item.ResolvedAt, item.Version, item.UpdatedAt)
	return err
}

func upsertRuleState(ctx context.Context, tx *sql.Tx, item RuleState, now time.Time) error {
	data, _ := json.Marshal(item.StateData)
	_, err := tx.ExecContext(ctx, `
		INSERT INTO matrix_alert_rule_states (workspace_id,rule_type,resource_type,resource_id,baseline_fingerprint,last_fingerprint,last_decision,state_data,evaluated_at,version,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9,1,$10,$10)
		ON CONFLICT (workspace_id,rule_type,resource_type,resource_id) DO UPDATE SET
			baseline_fingerprint=EXCLUDED.baseline_fingerprint,last_fingerprint=EXCLUDED.last_fingerprint,
			last_decision=EXCLUDED.last_decision,state_data=EXCLUDED.state_data,evaluated_at=EXCLUDED.evaluated_at,
			version=matrix_alert_rule_states.version+1,updated_at=EXCLUDED.updated_at
	`, item.WorkspaceID, item.RuleType, item.ResourceType, item.ResourceID, item.BaselineFingerprint, item.LastFingerprint,
		item.LastDecision, string(data), item.EvaluatedAt, now)
	return err
}

func insertEventTx(ctx context.Context, tx *sql.Tx, item Event) error {
	evidence, _ := json.Marshal(item.Evidence)
	_, err := tx.ExecContext(ctx, `
		INSERT INTO matrix_alert_events (id,workspace_id,alert_id,event_type,from_status,to_status,actor_user_id,evidence,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,''),$8::jsonb,$9)
	`, item.ID, item.WorkspaceID, item.AlertID, item.EventType, item.FromStatus, item.ToStatus, item.ActorUserID, string(evidence), item.CreatedAt)
	return err
}

func decodeMap(raw string) map[string]any {
	result := map[string]any{}
	_ = json.Unmarshal([]byte(raw), &result)
	return result
}
