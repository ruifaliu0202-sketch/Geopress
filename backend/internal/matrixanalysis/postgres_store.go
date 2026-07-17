package matrixanalysis

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"geopress/backend/internal/database"
	"geopress/backend/internal/model"
)

type PostgresStore struct{ db *sql.DB }

func NewPostgresStore(db *database.DB) *PostgresStore {
	if db == nil {
		return &PostgresStore{}
	}
	return &PostgresStore{db: db.SQL()}
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *PostgresStore) Analyze(ctx context.Context, query Query) (Result, error) {
	if err := ValidateQuery(query); err != nil {
		return Result{}, err
	}
	input, err := loadInput(ctx, s.db, query)
	if err != nil {
		return Result{}, err
	}
	return Build(input, query), nil
}

func loadInput(ctx context.Context, db queryer, query Query) (Input, error) {
	input := Input{Accounts: []Account{}, Assignments: []model.MediaAccountAssignment{}, Snapshots: []model.MediaAccountMetricSnapshot{}, Content: []model.ContentMetric{}}
	rows, err := db.QueryContext(ctx, `
		SELECT a.id,a.workspace_id,a.platform_id,a.name,p.name
		FROM media_accounts a JOIN media_platforms p ON p.id=a.platform_id
		WHERE a.workspace_id=$1 AND ($2='' OR a.platform_id=$2) AND ($3='' OR a.id=$3)
		ORDER BY a.id
	`, query.WorkspaceID, query.PlatformID, query.MediaAccountID)
	if err != nil {
		return input, err
	}
	for rows.Next() {
		var item Account
		if err = rows.Scan(&item.ID, &item.WorkspaceID, &item.PlatformID, &item.Name, &item.PlatformName); err != nil {
			rows.Close()
			return input, err
		}
		input.Accounts = append(input.Accounts, item)
	}
	if err = rows.Close(); err != nil {
		return input, err
	}
	if (query.MediaAccountID != "" || query.PlatformID != "") && len(input.Accounts) == 0 {
		return input, ErrFilterNotFound
	}

	rows, err = db.QueryContext(ctx, `
		SELECT id,workspace_id,media_account_id,COALESCE(parent_account_id,''),account_group,operating_role,brand,business_line,region,store,
			COALESCE(responsible_user_id,''),responsible_user_name,effective_from,effective_to,version,COALESCE(changed_by_user_id,''),COALESCE(bulk_operation_id,''),created_at
		FROM media_account_assignment_history
		WHERE workspace_id=$1 AND effective_from <= $3 AND (effective_to IS NULL OR effective_to > $2)
		ORDER BY media_account_id,effective_from
	`, query.WorkspaceID, query.From, query.To)
	if err != nil {
		return input, err
	}
	for rows.Next() {
		var item model.MediaAccountAssignment
		var effectiveTo sql.NullTime
		if err = rows.Scan(&item.ID, &item.WorkspaceID, &item.MediaAccountID, &item.ParentAccountID, &item.AccountGroup, &item.OperatingRole, &item.Brand, &item.BusinessLine, &item.Region, &item.Store, &item.ResponsibleUserID, &item.ResponsibleUserName, &item.EffectiveFrom, &effectiveTo, &item.Version, &item.ChangedByUserID, &item.BulkOperationID, &item.CreatedAt); err != nil {
			rows.Close()
			return input, err
		}
		if effectiveTo.Valid {
			item.EffectiveTo = &effectiveTo.Time
		}
		input.Assignments = append(input.Assignments, item)
	}
	if err = rows.Close(); err != nil {
		return input, err
	}
	if err = validateInputFilters(input, query); err != nil {
		return input, err
	}

	rows, err = db.QueryContext(ctx, `
		SELECT s.id,s.workspace_id,s.media_account_id,s.platform_id,s.source,s.captured_at,s.follower_count,s.raw_metrics::text,s.created_at
		FROM media_account_metric_snapshots s JOIN media_accounts a ON a.workspace_id=s.workspace_id AND a.id=s.media_account_id
		WHERE s.workspace_id=$1 AND s.captured_at >= $2 AND s.captured_at <= $3 AND ($4='' OR a.platform_id=$4) AND ($5='' OR s.media_account_id=$5)
		ORDER BY s.media_account_id,s.captured_at,s.id
	`, query.WorkspaceID, query.From, query.To, query.PlatformID, query.MediaAccountID)
	if err != nil {
		return input, err
	}
	for rows.Next() {
		var item model.MediaAccountMetricSnapshot
		var raw string
		if err = rows.Scan(&item.ID, &item.WorkspaceID, &item.MediaAccountID, &item.PlatformID, &item.Source, &item.CapturedAt, &item.FollowerCount, &raw, &item.CreatedAt); err != nil {
			rows.Close()
			return input, err
		}
		item.RawMetrics = decodeMap(raw)
		input.Snapshots = append(input.Snapshots, item)
	}
	if err = rows.Close(); err != nil {
		return input, err
	}

	rows, err = db.QueryContext(ctx, `
		SELECT m.id,m.workspace_id,COALESCE(m.content_id,''),COALESCE(m.publish_job_id,''),m.media_account_id,m.platform_id,
			COALESCE(m.external_content_id,''),COALESCE(m.external_url,''),m.metric_date::text,m.captured_at,
			m.impression_count,m.view_count,m.like_count,m.comment_count,m.share_count,m.favorite_count,m.click_count,m.engagement_rate::float8,
			m.attribution_metadata::text,m.created_at
		FROM content_metrics m JOIN media_accounts a ON a.workspace_id=m.workspace_id AND a.id=m.media_account_id
		WHERE m.workspace_id=$1 AND m.captured_at >= $2 AND m.captured_at <= $3 AND ($4='' OR m.platform_id=$4) AND ($5='' OR m.media_account_id=$5)
		ORDER BY m.captured_at,m.id
	`, query.WorkspaceID, query.From, query.To, query.PlatformID, query.MediaAccountID)
	if err != nil {
		return input, err
	}
	for rows.Next() {
		var item model.ContentMetric
		var raw string
		if err = rows.Scan(&item.ID, &item.WorkspaceID, &item.ContentID, &item.PublishJobID, &item.MediaAccountID, &item.PlatformID, &item.ExternalContentID, &item.ExternalURL, &item.MetricDate, &item.CapturedAt, &item.ImpressionCount, &item.ViewCount, &item.LikeCount, &item.CommentCount, &item.ShareCount, &item.FavoriteCount, &item.ClickCount, &item.EngagementRate, &raw, &item.CreatedAt); err != nil {
			rows.Close()
			return input, err
		}
		item.AttributionMetadata = decodeMap(raw)
		input.Content = append(input.Content, item)
	}
	return input, rows.Close()
}

func (s *PostgresStore) ListDefinitions(ctx context.Context, workspaceID string) ([]ReportDefinition, error) {
	rows, err := s.db.QueryContext(ctx, definitionSelect+` WHERE workspace_id=$1 ORDER BY updated_at DESC,id DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ReportDefinition{}
	for rows.Next() {
		item, err := scanDefinition(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) CreateDefinition(ctx context.Context, item ReportDefinition) (ReportDefinition, error) {
	if err := ValidateDefinition(item); err != nil {
		return ReportDefinition{}, err
	}
	raw, _ := json.Marshal(item.Filters)
	_, err := s.db.ExecContext(ctx, `INSERT INTO matrix_report_definitions(id,workspace_id,name,cadence,status,filters,version,created_by_user_id,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6::jsonb,1,NULLIF($7,''),$8,$8)`, item.ID, item.WorkspaceID, item.Name, item.Cadence, item.Status, string(raw), item.CreatedByUserID, item.CreatedAt)
	return item, err
}

func (s *PostgresStore) ArchiveDefinition(ctx context.Context, workspaceID, definitionID string, version int64, now time.Time) (ReportDefinition, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE matrix_report_definitions SET status='archived',version=version+1,updated_at=$4 WHERE workspace_id=$1 AND id=$2 AND version=$3 AND status<>'archived'`, workspaceID, definitionID, version, now)
	if err != nil {
		return ReportDefinition{}, err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		var currentVersion int64
		var status string
		err = s.db.QueryRowContext(ctx, `SELECT version,status FROM matrix_report_definitions WHERE workspace_id=$1 AND id=$2`, workspaceID, definitionID).Scan(&currentVersion, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return ReportDefinition{}, ErrDefinitionNotFound
		}
		if err != nil {
			return ReportDefinition{}, err
		}
		if currentVersion != version {
			return ReportDefinition{}, ErrVersionConflict
		}
	}
	item, err := scanDefinition(s.db.QueryRowContext(ctx, definitionSelect+` WHERE workspace_id=$1 AND id=$2`, workspaceID, definitionID))
	return item, err
}

func (s *PostgresStore) ListSnapshots(ctx context.Context, workspaceID, definitionID string) ([]ReportSnapshot, error) {
	rows, err := s.db.QueryContext(ctx, snapshotSelect+` WHERE workspace_id=$1 AND ($2='' OR definition_id=$2) ORDER BY created_at DESC,id DESC`, workspaceID, definitionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ReportSnapshot{}
	for rows.Next() {
		item, err := scanSnapshot(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) GenerateSnapshot(ctx context.Context, command SnapshotCommand) (ReportSnapshot, bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return ReportSnapshot{}, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, command.WorkspaceID+":"+command.DefinitionID+":"+command.IdempotencyKey); err != nil {
		return ReportSnapshot{}, false, err
	}
	definition, err := scanDefinition(tx.QueryRowContext(ctx, definitionSelect+` WHERE workspace_id=$1 AND id=$2 FOR SHARE`, command.WorkspaceID, command.DefinitionID))
	if errors.Is(err, sql.ErrNoRows) {
		return ReportSnapshot{}, false, ErrDefinitionNotFound
	}
	if err != nil {
		return ReportSnapshot{}, false, err
	}
	hash := snapshotHash(definition, command)
	existing, found, err := snapshotByKeyTx(ctx, tx, command.WorkspaceID, command.DefinitionID, command.IdempotencyKey)
	if err != nil {
		return ReportSnapshot{}, false, err
	}
	if found {
		if existing.RequestHash != hash {
			return ReportSnapshot{}, false, ErrIdempotencyConflict
		}
		if err = tx.Commit(); err != nil {
			return ReportSnapshot{}, false, err
		}
		return existing, true, nil
	}
	query := queryFromDefinition(definition, command)
	if err = ValidateQuery(query); err != nil {
		return ReportSnapshot{}, false, err
	}
	input, err := loadInput(ctx, tx, query)
	if err != nil {
		return ReportSnapshot{}, false, err
	}
	analysis := Build(input, query)
	snapshot := ReportSnapshot{ID: newID("mrs"), WorkspaceID: command.WorkspaceID, DefinitionID: definition.ID, DefinitionVersion: definition.Version, IdempotencyKey: command.IdempotencyKey, RequestHash: hash, From: command.From, To: command.To, EvaluatedAt: command.EvaluatedAt, SchemaVersion: SchemaVersion, DefinitionSnapshot: definition, AnalysisSnapshot: analysis, EvidenceIDs: append([]string{}, analysis.EvidenceIDs...), CreatedByUserID: command.UserID, CreatedAt: command.EvaluatedAt}
	definitionRaw, _ := json.Marshal(definition)
	analysisRaw, _ := json.Marshal(analysis)
	evidenceRaw, _ := json.Marshal(snapshot.EvidenceIDs)
	_, err = tx.ExecContext(ctx, `INSERT INTO matrix_report_snapshots(id,workspace_id,definition_id,definition_version,idempotency_key,request_hash,window_from,window_to,evaluated_at,schema_version,definition_snapshot,analysis_snapshot,evidence_ids,created_by_user_id,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb,$12::jsonb,$13::jsonb,NULLIF($14,''),$15)`, snapshot.ID, snapshot.WorkspaceID, snapshot.DefinitionID, snapshot.DefinitionVersion, snapshot.IdempotencyKey, snapshot.RequestHash, snapshot.From, snapshot.To, snapshot.EvaluatedAt, snapshot.SchemaVersion, string(definitionRaw), string(analysisRaw), string(evidenceRaw), snapshot.CreatedByUserID, snapshot.CreatedAt)
	if err != nil {
		return ReportSnapshot{}, false, err
	}
	if err = tx.Commit(); err != nil {
		return ReportSnapshot{}, false, err
	}
	return snapshot, false, nil
}

const definitionSelect = `SELECT id,workspace_id,name,cadence,status,filters::text,version,COALESCE(created_by_user_id,''),created_at,updated_at FROM matrix_report_definitions`
const snapshotSelect = `SELECT id,workspace_id,definition_id,definition_version,idempotency_key,request_hash,window_from,window_to,evaluated_at,schema_version,definition_snapshot::text,analysis_snapshot::text,evidence_ids::text,COALESCE(created_by_user_id,''),created_at FROM matrix_report_snapshots`

type rowScanner interface{ Scan(...any) error }

func scanDefinition(row rowScanner) (ReportDefinition, error) {
	var item ReportDefinition
	var raw string
	err := row.Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.Cadence, &item.Status, &raw, &item.Version, &item.CreatedByUserID, &item.CreatedAt, &item.UpdatedAt)
	item.Filters = decodeMap(raw)
	return item, err
}
func scanSnapshot(row rowScanner) (ReportSnapshot, error) {
	var item ReportSnapshot
	var definitionRaw, analysisRaw, evidenceRaw string
	err := row.Scan(&item.ID, &item.WorkspaceID, &item.DefinitionID, &item.DefinitionVersion, &item.IdempotencyKey, &item.RequestHash, &item.From, &item.To, &item.EvaluatedAt, &item.SchemaVersion, &definitionRaw, &analysisRaw, &evidenceRaw, &item.CreatedByUserID, &item.CreatedAt)
	if err != nil {
		return item, err
	}
	_ = json.Unmarshal([]byte(definitionRaw), &item.DefinitionSnapshot)
	_ = json.Unmarshal([]byte(analysisRaw), &item.AnalysisSnapshot)
	_ = json.Unmarshal([]byte(evidenceRaw), &item.EvidenceIDs)
	if item.EvidenceIDs == nil {
		item.EvidenceIDs = []string{}
	}
	return item, nil
}
func snapshotByKeyTx(ctx context.Context, tx *sql.Tx, workspaceID, definitionID, key string) (ReportSnapshot, bool, error) {
	item, err := scanSnapshot(tx.QueryRowContext(ctx, snapshotSelect+` WHERE workspace_id=$1 AND definition_id=$2 AND idempotency_key=$3`, workspaceID, definitionID, key))
	if errors.Is(err, sql.ErrNoRows) {
		return ReportSnapshot{}, false, nil
	}
	return item, err == nil, err
}
func decodeMap(raw string) map[string]any {
	result := map[string]any{}
	_ = json.Unmarshal([]byte(raw), &result)
	return result
}

func EnsureStore(db *database.DB, input Input) Store {
	if db != nil && db.SQL() != nil {
		return NewPostgresStore(db)
	}
	return NewMemoryStore(input)
}

func ValidateDefinition(item ReportDefinition) error {
	if item.Name == "" || item.Version != 1 || item.Status != "active" || (item.Cadence != "weekly" && item.Cadence != "monthly" && item.Cadence != "brand") {
		return fmt.Errorf("invalid matrix report definition")
	}
	return nil
}
