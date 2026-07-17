package mediaaccountops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"geopress/backend/internal/database"
	"geopress/backend/internal/model"
)

type PostgresRepository struct {
	db *sql.DB
}

func NewPostgresRepository(db *database.DB) *PostgresRepository {
	if db == nil {
		return &PostgresRepository{}
	}
	return &PostgresRepository{db: db.SQL()}
}

func (r *PostgresRepository) ListAccounts(ctx context.Context, workspaceID string) ([]model.MediaAccount, error) {
	if r == nil || r.db == nil {
		return []model.MediaAccount{}, nil
	}
	rows, err := r.db.QueryContext(ctx, mediaAccountOperationSelect+` WHERE a.workspace_id = $1 ORDER BY a.account_group, a.name, a.id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.MediaAccount{}
	for rows.Next() {
		item, err := scanOperationAccount(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresRepository) ListMembers(ctx context.Context, workspaceID string) ([]model.WorkspaceMember, error) {
	if r == nil || r.db == nil {
		return []model.WorkspaceMember{}, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT wm.user_id, wm.workspace_id, wm.role, COALESCE(u.name, ''), COALESCE(u.email, '')
		FROM workspace_members wm
		LEFT JOIN users u ON u.id = wm.user_id
		WHERE wm.workspace_id = $1
		ORDER BY COALESCE(u.name, ''), wm.user_id
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.WorkspaceMember{}
	for rows.Next() {
		var item model.WorkspaceMember
		if err := rows.Scan(&item.UserID, &item.WorkspaceID, &item.Role, &item.Name, &item.Email); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresRepository) UpdateProfile(ctx context.Context, workspaceID, accountID, userID string, patch ProfilePatch, now time.Time) (ProfileResult, error) {
	if r == nil || r.db == nil {
		return ProfileResult{}, errors.New("media account operation database is unavailable")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return ProfileResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	// Serialize topology edits per workspace, then re-read all parent links
	// under row locks so concurrent A->B/B->A edits cannot pass stale checks.
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('media_account_topology:' || $1))`, workspaceID); err != nil {
		return ProfileResult{}, err
	}
	accounts, err := scanOperationAccountsWorkspaceTx(ctx, tx, workspaceID)
	if err != nil {
		return ProfileResult{}, err
	}
	current, found := findAccount(accounts, accountID)
	if !found {
		return ProfileResult{}, ErrAccountNotFound
	}
	if patch.Version != current.TopologyVersion {
		return ProfileResult{}, ErrVersionConflict
	}
	next := ApplyProfilePatch(current, patch)
	if err := ValidateParent(accounts, workspaceID, accountID, next.ParentAccountID); err != nil {
		return ProfileResult{}, err
	}
	beforeMemberName, err := r.memberNameTx(ctx, tx, workspaceID, current.ResponsibleUserID)
	if err != nil {
		return ProfileResult{}, err
	}
	memberName, err := r.memberNameTx(ctx, tx, workspaceID, next.ResponsibleUserID)
	if err != nil {
		return ProfileResult{}, err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE media_accounts
		SET parent_account_id = NULLIF($3, ''), account_group = $4, operating_role = $5,
			brand = $6, business_line = $7, region = $8, store = $9,
			responsible_user_id = NULLIF($10, ''), topology_version = $11, updated_at = $12
		WHERE workspace_id = $1 AND id = $2 AND topology_version = $13
	`, workspaceID, accountID, next.ParentAccountID, next.AccountGroup, next.OperatingRole,
		next.Brand, next.BusinessLine, next.Region, next.Store, next.ResponsibleUserID,
		next.TopologyVersion, now, current.TopologyVersion)
	if err != nil {
		return ProfileResult{}, err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return ProfileResult{}, ErrVersionConflict
	}
	assignment, err := closeAndInsertAssignment(ctx, tx, current, next, userID, "", beforeMemberName, memberName, now)
	if err != nil {
		return ProfileResult{}, err
	}
	metadata := map[string]any{"before": assignmentState(current), "after": assignmentState(next), "version": next.TopologyVersion}
	if err = insertAudit(ctx, tx, workspaceID, userID, "media_account.profile_updated", accountID, metadata, now); err != nil {
		return ProfileResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return ProfileResult{}, err
	}
	return ProfileResult{Account: next, Assignment: assignment}, nil
}

func (r *PostgresRepository) ExecuteBulk(ctx context.Context, workspaceID, userID, idempotencyKey, requestHash string, request BulkRequest, now time.Time) (BulkResult, error) {
	if r == nil || r.db == nil {
		return BulkResult{}, errors.New("media account operation database is unavailable")
	}
	if err := ValidateBulkRequest(request); err != nil {
		return BulkResult{}, err
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	targetIDs := make([]string, 0, len(request.Targets))
	for _, target := range request.Targets {
		targetIDs = append(targetIDs, target.AccountID)
	}
	targetJSON, _ := json.Marshal(targetIDs)
	requestJSON, _ := json.Marshal(request)
	operationID := fmt.Sprintf("maop_%d", now.UnixNano())
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return BulkResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var existing model.MediaAccountBulkOperation
	var existingTargets, existingOutcomes string
	err = tx.QueryRowContext(ctx, `
		SELECT id, workspace_id, user_id, idempotency_key, request_hash, action,
			target_ids::text, outcomes::text, status, created_at, updated_at
		FROM media_account_bulk_operations
		WHERE workspace_id = $1 AND user_id = $2 AND idempotency_key = $3
		FOR UPDATE
	`, workspaceID, userID, idempotencyKey).Scan(&existing.ID, &existing.WorkspaceID, &existing.UserID, &existing.IdempotencyKey,
		&existing.RequestHash, &existing.Action, &existingTargets, &existingOutcomes, &existing.Status, &existing.CreatedAt, &existing.UpdatedAt)
	if err == nil {
		if existing.RequestHash != requestHash {
			return BulkResult{Operation: existing, Conflict: true}, ErrIdempotencyConflict
		}
		_ = json.Unmarshal([]byte(existingTargets), &existing.TargetIDs)
		_ = json.Unmarshal([]byte(existingOutcomes), &existing.Outcomes)
		if existing.TargetIDs == nil {
			existing.TargetIDs = []string{}
		}
		if existing.Outcomes == nil {
			existing.Outcomes = []map[string]any{}
		}
		if err = tx.Commit(); err != nil {
			return BulkResult{}, err
		}
		return BulkResult{Operation: existing, Replayed: true}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return BulkResult{}, err
	}
	operation := model.MediaAccountBulkOperation{ID: operationID, WorkspaceID: workspaceID, UserID: userID,
		IdempotencyKey: idempotencyKey, RequestHash: requestHash, Action: request.Action,
		TargetIDs: targetIDs, Status: "completed", CreatedAt: now, UpdatedAt: now}
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO media_account_bulk_operations (id, workspace_id, user_id, idempotency_key, request_hash, action, target_ids, request_snapshot, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8::jsonb, 'completed', $9, $9)
	`, operation.ID, workspaceID, userID, idempotencyKey, requestHash, request.Action, string(targetJSON), string(requestJSON), now); err != nil {
		return BulkResult{}, err
	}
	accounts, err := scanOperationAccountsTx(ctx, tx, workspaceID, targetJSON)
	if err != nil {
		return BulkResult{}, err
	}
	if len(accounts) != len(request.Targets) {
		return BulkResult{}, ErrAccountNotFound
	}
	byID := make(map[string]model.MediaAccount, len(accounts))
	for _, account := range accounts {
		byID[account.ID] = account
	}
	for _, target := range request.Targets {
		if byID[target.AccountID].TopologyVersion != target.Version {
			return BulkResult{}, ErrVersionConflict
		}
	}
	if request.Action == ActionAssignResponsible {
		if _, err = r.memberNameTx(ctx, tx, workspaceID, request.ResponsibleUserID); err != nil {
			return BulkResult{}, err
		}
	}
	outcomes := make([]map[string]any, 0, len(accounts))
	jobs := []model.MediaAccountSyncJob{}
	updatedAccounts := make([]model.MediaAccount, 0, len(accounts))
	for _, target := range request.Targets {
		before := byID[target.AccountID]
		after := before
		if request.Action == ActionAssignGroup {
			after.AccountGroup = strings.TrimSpace(request.Group)
		}
		if request.Action == ActionAssignResponsible {
			after.ResponsibleUserID = strings.TrimSpace(request.ResponsibleUserID)
		}
		if request.Action == ActionSetSyncEnabled {
			after.SyncEnabled = *request.SyncEnabled
		}
		if request.Action != ActionRequestSync {
			after.TopologyVersion++
			if err = updateBulkAccount(ctx, tx, before, after, now); err != nil {
				return BulkResult{}, err
			}
			memberName := ""
			if after.ResponsibleUserID != "" {
				memberName, err = r.memberNameTx(ctx, tx, workspaceID, after.ResponsibleUserID)
				if err != nil {
					return BulkResult{}, err
				}
			}
			beforeMemberName, beforeNameErr := r.memberNameTx(ctx, tx, workspaceID, before.ResponsibleUserID)
			if beforeNameErr != nil {
				return BulkResult{}, beforeNameErr
			}
			if _, err = closeAndInsertAssignment(ctx, tx, before, after, userID, operation.ID, beforeMemberName, memberName, now); err != nil {
				return BulkResult{}, err
			}
		}
		if request.Action == ActionRequestSync {
			job, err := enqueueSyncJobTx(ctx, tx, before, userID, operation.ID, request.SyncType, now)
			if err != nil {
				return BulkResult{}, err
			}
			jobs = append(jobs, job)
		}
		updatedAccounts = append(updatedAccounts, after)
		outcomes = append(outcomes, map[string]any{"accountId": before.ID, "status": "completed", "version": after.TopologyVersion})
		metadata := map[string]any{"action": request.Action, "before": assignmentState(before), "after": assignmentState(after), "version": after.TopologyVersion, "bulkOperationId": operation.ID}
		if err = insertAudit(ctx, tx, workspaceID, userID, "media_account.bulk_"+request.Action, before.ID, metadata, now); err != nil {
			return BulkResult{}, err
		}
	}
	operation.Outcomes = outcomes
	operationJSON, _ := json.Marshal(outcomes)
	if _, err = tx.ExecContext(ctx, `UPDATE media_account_bulk_operations SET outcomes = $2::jsonb, updated_at = $3 WHERE id = $1`, operation.ID, string(operationJSON), now); err != nil {
		return BulkResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return BulkResult{}, err
	}
	return BulkResult{Operation: operation, Accounts: updatedAccounts, Jobs: jobs}, nil
}

func (r *PostgresRepository) ListAuditLogs(ctx context.Context, workspaceID, action string, limit int) ([]AuditLog, error) {
	if r == nil || r.db == nil {
		return []AuditLog{}, nil
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, workspace_id, COALESCE(actor_id, user_id, ''), action, resource_type, resource_id, metadata::text, created_at
		FROM audit_logs
		WHERE workspace_id = $1 AND product_line = 'media_matrix' AND ($2 = '' OR action = $2)
		ORDER BY created_at DESC, id DESC LIMIT $3
	`, workspaceID, strings.TrimSpace(action), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []AuditLog{}
	for rows.Next() {
		var item AuditLog
		var metadata string
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.ActorID, &item.Action, &item.ResourceType, &item.ResourceID, &metadata, &item.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(metadata), &item.Metadata)
		if item.Metadata == nil {
			item.Metadata = map[string]any{}
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

const mediaAccountOperationSelect = `
	SELECT a.id, a.workspace_id, a.platform_id, a.name, a.external_id, a.status,
		a.credentials::text, a.expires_at, COALESCE(a.last_checked_at, a.updated_at),
		COALESCE(a.account_group, ''), COALESCE(a.parent_account_id, ''), COALESCE(a.ownership_type, 'owned'),
		COALESCE(a.operating_role, ''), COALESCE(a.brand, ''), COALESCE(a.business_line, ''),
		COALESCE(a.region, ''), COALESCE(a.store, ''), COALESCE(a.responsible_user_id, ''), COALESCE(a.topology_version, 1),
		COALESCE(a.persona, ''), COALESCE(a.positioning, ''), COALESCE(a.target_audience, ''),
		COALESCE(to_json(a.content_categories)::text, '[]'), COALESCE(a.health_status, ''), COALESCE(a.health_notes, ''),
		COALESCE(to_json(a.authorization_scopes)::text, '[]'), a.sync_enabled, COALESCE(a.last_sync_job_id, ''),
		COALESCE(a.last_sync_status, ''), COALESCE(a.last_sync_message, ''), a.last_profile_synced_at,
		a.last_metrics_synced_at, a.next_sync_at, COALESCE(a.matrix_metadata::text, '{}')
	FROM media_accounts a`

type scanner interface{ Scan(...any) error }

func scanOperationAccount(row scanner) (model.MediaAccount, error) {
	var item model.MediaAccount
	var credentials, categories, scopes, metadata string
	var expiresAt, profileAt, metricsAt, nextAt sql.NullTime
	if err := row.Scan(&item.ID, &item.WorkspaceID, &item.PlatformID, &item.Name, &item.ExternalID, &item.Status, &credentials,
		&expiresAt, &item.LastCheckedAt, &item.AccountGroup, &item.ParentAccountID, &item.OwnershipType, &item.OperatingRole,
		&item.Brand, &item.BusinessLine, &item.Region, &item.Store, &item.ResponsibleUserID, &item.TopologyVersion,
		&item.Persona, &item.Positioning, &item.TargetAudience, &categories, &item.HealthStatus, &item.HealthNotes, &scopes,
		&item.SyncEnabled, &item.LastSyncJobID, &item.LastSyncStatus, &item.LastSyncMessage, &profileAt, &metricsAt, &nextAt, &metadata); err != nil {
		return model.MediaAccount{}, err
	}
	item.CredentialMeta = decodeStringMap(credentials)
	item.ConnectMethodID = item.CredentialMeta["connectMethodId"]
	item.LoginMethod = item.CredentialMeta["loginMethod"]
	item.ContentCategories = decodeStringSlice(categories)
	item.AuthorizationScopes = decodeStringSlice(scopes)
	item.MatrixMetadata = decodeAnyMap(metadata)
	item.ExpiresAt = nullableTime(expiresAt)
	item.LastProfileSyncedAt = nullableTime(profileAt)
	item.LastMetricsSyncedAt = nullableTime(metricsAt)
	item.NextSyncAt = nullableTime(nextAt)
	return item, nil
}

func scanOperationAccountsTx(ctx context.Context, tx *sql.Tx, workspaceID string, targetJSON []byte) ([]model.MediaAccount, error) {
	rows, err := tx.QueryContext(ctx, mediaAccountOperationSelect+` WHERE a.workspace_id = $1 AND a.id IN (SELECT jsonb_array_elements_text($2::jsonb)) ORDER BY a.id FOR UPDATE`, workspaceID, string(targetJSON))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.MediaAccount{}
	for rows.Next() {
		item, err := scanOperationAccount(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanOperationAccountsWorkspaceTx(ctx context.Context, tx *sql.Tx, workspaceID string) ([]model.MediaAccount, error) {
	rows, err := tx.QueryContext(ctx, mediaAccountOperationSelect+` WHERE a.workspace_id = $1 ORDER BY a.id FOR UPDATE`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.MediaAccount{}
	for rows.Next() {
		item, err := scanOperationAccount(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresRepository) memberName(ctx context.Context, workspaceID, userID string) (string, error) {
	return r.memberNameDB(ctx, r.db, workspaceID, userID)
}

func (r *PostgresRepository) memberNameTx(ctx context.Context, tx *sql.Tx, workspaceID, userID string) (string, error) {
	return r.memberNameDB(ctx, tx, workspaceID, userID)
}

type rowQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (r *PostgresRepository) memberNameDB(ctx context.Context, q rowQuery, workspaceID, userID string) (string, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return "", nil
	}
	var name string
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(u.name, '') FROM workspace_members wm LEFT JOIN users u ON u.id = wm.user_id WHERE wm.workspace_id = $1 AND wm.user_id = $2`, workspaceID, userID).Scan(&name); errors.Is(err, sql.ErrNoRows) {
		return "", ErrMemberNotFound
	} else if err != nil {
		return "", err
	}
	return name, nil
}

func updateBulkAccount(ctx context.Context, tx *sql.Tx, before, after model.MediaAccount, now time.Time) error {
	result, err := tx.ExecContext(ctx, `
		UPDATE media_accounts SET account_group = $3, responsible_user_id = NULLIF($4, ''), sync_enabled = $5,
			topology_version = $6, updated_at = $7
		WHERE workspace_id = $1 AND id = $2 AND topology_version = $8
	`, before.WorkspaceID, before.ID, after.AccountGroup, after.ResponsibleUserID, after.SyncEnabled, after.TopologyVersion, now, before.TopologyVersion)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return ErrVersionConflict
	}
	return nil
}

func closeAndInsertAssignment(ctx context.Context, tx *sql.Tx, before, after model.MediaAccount, userID, bulkOperationID, beforeResponsibleName, afterResponsibleName string, now time.Time) (model.MediaAccountAssignment, error) {
	closed, err := tx.ExecContext(ctx, `UPDATE media_account_assignment_history SET effective_to = $3 WHERE workspace_id = $1 AND media_account_id = $2 AND effective_to IS NULL`, before.WorkspaceID, before.ID, now)
	if err != nil {
		return model.MediaAccountAssignment{}, err
	}
	if affected, _ := closed.RowsAffected(); affected == 0 {
		initialFrom := now.Add(-time.Nanosecond)
		if _, err = tx.ExecContext(ctx, `
			INSERT INTO media_account_assignment_history (id, workspace_id, media_account_id, parent_account_id, account_group, operating_role, brand, business_line, region, store, responsible_user_id, responsible_user_name, effective_from, effective_to, version, created_at)
			VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8, $9, $10, NULLIF($11, ''), $12, $13, $14, $15, $13)
		`, "maa_initial_"+before.ID, before.WorkspaceID, before.ID, before.ParentAccountID, before.AccountGroup, before.OperatingRole,
			before.Brand, before.BusinessLine, before.Region, before.Store, before.ResponsibleUserID, beforeResponsibleName, initialFrom, now, before.TopologyVersion); err != nil {
			return model.MediaAccountAssignment{}, err
		}
	}
	assignment := model.MediaAccountAssignment{ID: fmt.Sprintf("maa_%d", now.UnixNano()), WorkspaceID: after.WorkspaceID, MediaAccountID: after.ID,
		ParentAccountID: after.ParentAccountID, AccountGroup: after.AccountGroup, OperatingRole: after.OperatingRole, Brand: after.Brand,
		BusinessLine: after.BusinessLine, Region: after.Region, Store: after.Store, ResponsibleUserID: after.ResponsibleUserID,
		ResponsibleUserName: afterResponsibleName, EffectiveFrom: now, Version: after.TopologyVersion, ChangedByUserID: userID, BulkOperationID: bulkOperationID, CreatedAt: now}
	if afterResponsibleName == "" && after.ResponsibleUserID != "" {
		afterResponsibleName = after.ResponsibleUserID
		assignment.ResponsibleUserName = afterResponsibleName
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO media_account_assignment_history (id, workspace_id, media_account_id, parent_account_id, account_group, operating_role, brand, business_line, region, store, responsible_user_id, responsible_user_name, effective_from, version, changed_by_user_id, bulk_operation_id, created_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8, $9, $10, NULLIF($11, ''), $12, $13, $14, NULLIF($15, ''), NULLIF($16, ''), $13)
	`, assignment.ID, assignment.WorkspaceID, assignment.MediaAccountID, assignment.ParentAccountID, assignment.AccountGroup, assignment.OperatingRole,
		assignment.Brand, assignment.BusinessLine, assignment.Region, assignment.Store, assignment.ResponsibleUserID, afterResponsibleName, assignment.EffectiveFrom,
		assignment.Version, assignment.ChangedByUserID, bulkOperationID); err != nil {
		return model.MediaAccountAssignment{}, err
	}
	assignment.ResponsibleUserID = after.ResponsibleUserID
	assignment.ResponsibleUserID = strings.TrimSpace(assignment.ResponsibleUserID)
	assignment.EffectiveTo = nil
	return assignment, nil
}

func enqueueSyncJobTx(ctx context.Context, tx *sql.Tx, account model.MediaAccount, userID, bulkID, syncType string, now time.Time) (model.MediaAccountSyncJob, error) {
	if strings.TrimSpace(syncType) == "" {
		syncType = "full"
	}
	idempotencyKey := fmt.Sprintf("bulk:%s:%s", bulkID, account.ID)
	payload := map[string]any{"requestedVia": "media_matrix_bulk_operation", "bulkOperationId": bulkID}
	requestHash := database.MediaAccountSyncRequestHash(syncType, payload)
	job := model.MediaAccountSyncJob{ID: fmt.Sprintf("masj_%d_%s", now.UnixNano(), account.ID), WorkspaceID: account.WorkspaceID, MediaAccountID: account.ID,
		PlatformID: account.PlatformID, RequestedByUserID: userID, SyncType: syncType, Status: "queued", RequestedAt: now, IdempotencyKey: idempotencyKey,
		RequestPayload: payload, RequestHash: requestHash, ResultSummary: map[string]any{"message": "sync job queued by bulk operation"}, MaxAttempts: database.DefaultMediaAccountSyncMaxAttempts,
		NextAttemptAt: &now, CreatedAt: now, UpdatedAt: now, AttemptHistory: []model.MediaAccountSyncAttempt{}}
	payloadJSON, _ := json.Marshal(payload)
	summaryJSON, _ := json.Marshal(job.ResultSummary)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO media_account_sync_jobs (id, workspace_id, media_account_id, platform_id, requested_by_user_id, sync_type, status, requested_at, idempotency_key, request_payload, request_hash, result_summary, attempt_count, max_attempts, next_attempt_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, 'queued', $7, $8, $9::jsonb, $10, $11::jsonb, 0, $12, $7, $7, $7)
		ON CONFLICT (workspace_id, media_account_id, idempotency_key) DO NOTHING
	`, job.ID, job.WorkspaceID, job.MediaAccountID, job.PlatformID, job.RequestedByUserID, job.SyncType, now, idempotencyKey, string(payloadJSON), requestHash, string(summaryJSON), job.MaxAttempts); err != nil {
		return model.MediaAccountSyncJob{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE media_accounts SET last_sync_job_id = $3, last_sync_status = 'queued', last_sync_message = 'sync job queued by bulk operation', updated_at = $4 WHERE workspace_id = $1 AND id = $2`, account.WorkspaceID, account.ID, job.ID, now); err != nil {
		return model.MediaAccountSyncJob{}, err
	}
	return job, nil
}

func insertAudit(ctx context.Context, tx *sql.Tx, workspaceID, actorID, action, resourceID string, metadata map[string]any, now time.Time) error {
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	id := fmt.Sprintf("audit_matrix_%d_%s_%s", now.UnixNano(), resourceID, strings.ReplaceAll(action, ".", "_"))
	_, err = tx.ExecContext(ctx, `
		INSERT INTO audit_logs (id, workspace_id, user_id, product_line, actor_type, actor_id, action, resource_type, resource_id, metadata, created_at)
		VALUES ($1, $2, NULLIF($3, ''), 'media_matrix', 'user', $3, $4, 'media_account', $5, $6::jsonb, $7)
	`, id, workspaceID, actorID, action, resourceID, string(encoded), now)
	return err
}

func assignmentState(account model.MediaAccount) map[string]any {
	return map[string]any{"parentAccountId": account.ParentAccountID, "accountGroup": account.AccountGroup, "operatingRole": account.OperatingRole,
		"brand": account.Brand, "businessLine": account.BusinessLine, "region": account.Region, "store": account.Store, "responsibleUserId": account.ResponsibleUserID,
		"syncEnabled": account.SyncEnabled, "topologyVersion": account.TopologyVersion}
}

func findAccount(accounts []model.MediaAccount, id string) (model.MediaAccount, bool) {
	for _, account := range accounts {
		if account.ID == id {
			return account, true
		}
	}
	return model.MediaAccount{}, false
}

func decodeStringMap(value string) map[string]string {
	result := map[string]string{}
	_ = json.Unmarshal([]byte(value), &result)
	return result
}

func decodeStringSlice(value string) []string {
	result := []string{}
	_ = json.Unmarshal([]byte(value), &result)
	return result
}

func decodeAnyMap(value string) map[string]any {
	result := map[string]any{}
	_ = json.Unmarshal([]byte(value), &result)
	return result
}

func nullableTime(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	result := value.Time
	return &result
}
