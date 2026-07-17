package matrixintelligence

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"geopress/backend/internal/database"
)

type PostgresStore struct{ db *sql.DB }

func NewPostgresStore(db *database.DB) *PostgresStore {
	if db == nil {
		return &PostgresStore{}
	}
	return &PostgresStore{db: db.SQL()}
}

func EnsureStore(db *database.DB) Store {
	if db != nil && db.SQL() != nil {
		return NewPostgresStore(db)
	}
	return NewMemoryStore()
}

func (s *PostgresStore) ListWatchlists(ctx context.Context, workspaceID string, filter WatchlistFilter) ([]Watchlist, error) {
	rows, err := s.db.QueryContext(ctx, watchlistSelect+` WHERE workspace_id=$1 AND ($2='' OR watch_type=$2) AND ($3='' OR status=$3) ORDER BY updated_at DESC,id DESC LIMIT $4`, workspaceID, filter.WatchType, filter.Status, filter.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Watchlist, 0)
	for rows.Next() {
		item, scanErr := scanWatchlist(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) CreateWatchlist(ctx context.Context, item Watchlist) (Watchlist, error) {
	err := s.db.QueryRowContext(ctx, `INSERT INTO matrix_intelligence_watchlists(id,workspace_id,name,watch_type,status,created_by_user_id,created_at,updated_at) VALUES($1,$2,$3,$4,$5,NULLIF($6,''),$7,$7) RETURNING id,workspace_id,name,watch_type,status,COALESCE(created_by_user_id,''),created_at,updated_at`, item.ID, item.WorkspaceID, item.Name, item.WatchType, item.Status, item.CreatedByUserID, item.CreatedAt).Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.WatchType, &item.Status, &item.CreatedByUserID, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func (s *PostgresStore) GetWatchlist(ctx context.Context, workspaceID, id string) (Watchlist, error) {
	item, err := scanWatchlist(s.db.QueryRowContext(ctx, watchlistSelect+` WHERE workspace_id=$1 AND id=$2`, workspaceID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Watchlist{}, ErrNotFound
	}
	return item, err
}

func (s *PostgresStore) CreateTarget(ctx context.Context, item Target) (Target, error) {
	row := s.db.QueryRowContext(ctx, `INSERT INTO matrix_intelligence_targets(id,workspace_id,watchlist_id,target_type,platform_id,label,external_reference,external_reference_hash,status,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10)
		ON CONFLICT(workspace_id,watchlist_id,external_reference_hash) DO UPDATE SET updated_at=matrix_intelligence_targets.updated_at
		RETURNING id,workspace_id,watchlist_id,target_type,platform_id,label,external_reference,external_reference_hash,status,created_at,updated_at`, item.ID, item.WorkspaceID, item.WatchlistID, item.TargetType, item.PlatformID, item.Label, item.ExternalReference, item.ExternalReferenceHash, item.Status, item.CreatedAt)
	err := row.Scan(&item.ID, &item.WorkspaceID, &item.WatchlistID, &item.TargetType, &item.PlatformID, &item.Label, &item.ExternalReference, &item.ExternalReferenceHash, &item.Status, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func (s *PostgresStore) GetTarget(ctx context.Context, workspaceID, id string) (Target, error) {
	var item Target
	err := s.db.QueryRowContext(ctx, `SELECT id,workspace_id,watchlist_id,target_type,platform_id,label,external_reference,external_reference_hash,status,created_at,updated_at FROM matrix_intelligence_targets WHERE workspace_id=$1 AND id=$2`, workspaceID, id).Scan(&item.ID, &item.WorkspaceID, &item.WatchlistID, &item.TargetType, &item.PlatformID, &item.Label, &item.ExternalReference, &item.ExternalReferenceHash, &item.Status, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Target{}, ErrNotFound
	}
	return item, err
}

func (s *PostgresStore) ListTargets(ctx context.Context, workspaceID string, filter TargetFilter) ([]Target, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,watchlist_id,target_type,platform_id,label,external_reference,external_reference_hash,status,created_at,updated_at FROM matrix_intelligence_targets WHERE workspace_id=$1 AND ($2='' OR watchlist_id=$2) AND ($3='' OR platform_id=$3) AND ($4='' OR status=$4) ORDER BY updated_at DESC,id DESC LIMIT $5`, workspaceID, filter.WatchlistID, filter.PlatformID, filter.Status, filter.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Target, 0)
	for rows.Next() {
		var item Target
		if err = rows.Scan(&item.ID, &item.WorkspaceID, &item.WatchlistID, &item.TargetType, &item.PlatformID, &item.Label, &item.ExternalReference, &item.ExternalReferenceHash, &item.Status, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) Import(ctx context.Context, run CollectionRun, observations []Observation) (ImportResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return ImportResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	lockKey := advisoryLockKey(run.WorkspaceID, run.Source, run.IdempotencyKey)
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, lockKey); err != nil {
		return ImportResult{}, err
	}
	existing, found, err := getRunByIdempotency(ctx, tx, run.WorkspaceID, run.Source, run.IdempotencyKey)
	if err != nil {
		return ImportResult{}, err
	}
	if found {
		if existing.RequestHash != run.RequestHash {
			return ImportResult{}, ErrIdempotencyConflict
		}
		items, listErr := listRunObservations(ctx, tx, run.WorkspaceID, existing.ID)
		if listErr != nil {
			return ImportResult{}, listErr
		}
		if err = tx.Commit(); err != nil {
			return ImportResult{}, err
		}
		return ImportResult{Run: existing, Observations: items, Replayed: true}, nil
	}
	observationLockKeys := make([]string, 0, len(observations))
	for _, item := range observations {
		observationLockKeys = append(observationLockKeys, advisoryLockKey(item.WorkspaceID, item.TargetID, item.DedupeKey))
	}
	sort.Strings(observationLockKeys)
	// 多批次可能包含相同目标，固定加锁顺序可避免反向导入形成死锁。
	for _, observationLockKey := range observationLockKeys {
		if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, observationLockKey); err != nil {
			return ImportResult{}, err
		}
	}
	for _, item := range observations {
		var exists bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM matrix_intelligence_observations WHERE workspace_id=$1 AND target_id=$2 AND dedupe_key=$3)`, item.WorkspaceID, item.TargetID, item.DedupeKey).Scan(&exists); err != nil {
			return ImportResult{}, err
		}
		if exists {
			return ImportResult{}, ErrIdempotencyConflict
		}
	}
	summaryRaw, _ := json.Marshal(run.ResultSummary)
	_, err = tx.ExecContext(ctx, `INSERT INTO matrix_intelligence_collection_runs(id,workspace_id,watchlist_id,source,capture_method,status,idempotency_key,request_hash,observation_count,result_summary,requested_by_user_id,started_at,finished_at,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,NULLIF($11,''),$12,$13,$14)`, run.ID, run.WorkspaceID, run.WatchlistID, run.Source, run.CaptureMethod, run.Status, run.IdempotencyKey, run.RequestHash, run.ObservationCount, string(summaryRaw), run.RequestedByUserID, run.StartedAt, run.FinishedAt, run.CreatedAt)
	if err != nil {
		return ImportResult{}, err
	}
	for _, item := range observations {
		evidenceRaw, _ := json.Marshal(item.Evidence)
		_, err = tx.ExecContext(ctx, `INSERT INTO matrix_intelligence_observations(id,workspace_id,watchlist_id,target_id,collection_run_id,source,capture_method,platform_id,metric_key,metric_unit,metric_value,aggregation_semantics,engagement_rate_basis,window_from,window_to,observed_at,captured_at,freshness,confidence,evidence,dedupe_key,created_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20::jsonb,$21,$22)`, item.ID, item.WorkspaceID, item.WatchlistID, item.TargetID, item.CollectionRunID, item.Source, item.CaptureMethod, item.PlatformID, item.MetricKey, item.MetricUnit, item.MetricValue, item.AggregationSemantics, item.EngagementRateBasis, item.WindowFrom, item.WindowTo, item.ObservedAt, item.CapturedAt, item.Freshness, item.Confidence, string(evidenceRaw), item.DedupeKey, item.CreatedAt)
		if err != nil {
			return ImportResult{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return ImportResult{}, err
	}
	return ImportResult{Run: run, Observations: observations}, nil
}

func advisoryLockKey(parts ...string) string {
	raw, _ := json.Marshal(parts)
	return string(raw)
}

func (s *PostgresStore) ListObservations(ctx context.Context, workspaceID string, filter ObservationFilter) ([]Observation, error) {
	rows, err := s.db.QueryContext(ctx, observationSelect+` WHERE workspace_id=$1 AND ($2='' OR watchlist_id=$2) AND ($3='' OR target_id=$3) AND ($4='' OR platform_id=$4) AND ($5='' OR metric_key=$5) AND ($6::timestamptz IS NULL OR observed_at >= $6) AND ($7::timestamptz IS NULL OR observed_at <= $7) ORDER BY observed_at DESC,id DESC LIMIT $8`, workspaceID, filter.WatchlistID, filter.TargetID, filter.PlatformID, filter.MetricKey, nullableTime(filter.From), nullableTime(filter.To), filter.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Observation, 0)
	for rows.Next() {
		item, scanErr := scanObservation(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) ListRuns(ctx context.Context, workspaceID string, filter RunFilter) ([]CollectionRun, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,watchlist_id,source,capture_method,status,idempotency_key,request_hash,observation_count,result_summary::text,COALESCE(requested_by_user_id,''),started_at,finished_at,created_at FROM matrix_intelligence_collection_runs WHERE workspace_id=$1 AND ($2='' OR watchlist_id=$2) AND ($3='' OR source=$3) AND ($4='' OR status=$4) ORDER BY finished_at DESC,id DESC LIMIT $5`, workspaceID, filter.WatchlistID, filter.Source, filter.Status, filter.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]CollectionRun, 0)
	for rows.Next() {
		var item CollectionRun
		var summary string
		if err = rows.Scan(&item.ID, &item.WorkspaceID, &item.WatchlistID, &item.Source, &item.CaptureMethod, &item.Status, &item.IdempotencyKey, &item.RequestHash, &item.ObservationCount, &summary, &item.RequestedByUserID, &item.StartedAt, &item.FinishedAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.ResultSummary = map[string]any{}
		if err = json.Unmarshal([]byte(summary), &item.ResultSummary); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) GetObservation(ctx context.Context, workspaceID, id string) (Observation, error) {
	item, err := scanObservation(s.db.QueryRowContext(ctx, observationSelect+` WHERE workspace_id=$1 AND id=$2`, workspaceID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Observation{}, ErrNotFound
	}
	return item, err
}

func (s *PostgresStore) CreateInsight(ctx context.Context, item Insight) (Insight, error) {
	reasonsRaw, _ := json.Marshal(item.ComparisonReasons)
	evidenceRaw, _ := json.Marshal(item.EvidenceIDs)
	_, err := s.db.ExecContext(ctx, `INSERT INTO matrix_intelligence_insights(id,workspace_id,insight_type,left_observation_id,right_observation_id,comparison_eligible,comparison_score,comparison_fingerprint,comparison_reasons,title,summary,evidence_ids,evaluated_at,created_by_user_id,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10,$11,$12::jsonb,$13,NULLIF($14,''),$15) ON CONFLICT(workspace_id,left_observation_id,right_observation_id,comparison_fingerprint) DO NOTHING`, item.ID, item.WorkspaceID, item.InsightType, item.LeftObservationID, item.RightObservationID, item.ComparisonEligible, item.ComparisonScore, item.ComparisonFingerprint, string(reasonsRaw), item.Title, item.Summary, string(evidenceRaw), item.EvaluatedAt, item.CreatedByUserID, item.CreatedAt)
	if err != nil {
		return Insight{}, err
	}
	return getInsightPair(ctx, s.db, item.WorkspaceID, item.LeftObservationID, item.RightObservationID, item.ComparisonFingerprint)
}

func (s *PostgresStore) ListInsights(ctx context.Context, workspaceID string, filter InsightFilter) ([]Insight, error) {
	var eligible any
	if filter.Eligible != nil {
		eligible = *filter.Eligible
	}
	rows, err := s.db.QueryContext(ctx, insightSelect+` WHERE workspace_id=$1 AND ($2='' OR insight_type=$2) AND ($3::boolean IS NULL OR comparison_eligible=$3) ORDER BY created_at DESC,id DESC LIMIT $4`, workspaceID, filter.InsightType, eligible, filter.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Insight, 0)
	for rows.Next() {
		item, scanErr := scanInsight(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

const watchlistSelect = `SELECT id,workspace_id,name,watch_type,status,COALESCE(created_by_user_id,''),created_at,updated_at FROM matrix_intelligence_watchlists`
const observationSelect = `SELECT id,workspace_id,watchlist_id,target_id,collection_run_id,source,capture_method,platform_id,metric_key,metric_unit,metric_value,aggregation_semantics,engagement_rate_basis,window_from,window_to,observed_at,captured_at,freshness,confidence,evidence::text,dedupe_key,created_at FROM matrix_intelligence_observations`
const insightSelect = `SELECT id,workspace_id,insight_type,left_observation_id,right_observation_id,comparison_eligible,comparison_score,comparison_fingerprint,comparison_reasons::text,title,summary,evidence_ids::text,evaluated_at,COALESCE(created_by_user_id,''),created_at FROM matrix_intelligence_insights`

type scanner interface{ Scan(...any) error }

func scanWatchlist(row scanner) (Watchlist, error) {
	var item Watchlist
	err := row.Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.WatchType, &item.Status, &item.CreatedByUserID, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}
func scanObservation(row scanner) (Observation, error) {
	var item Observation
	var evidence string
	err := row.Scan(&item.ID, &item.WorkspaceID, &item.WatchlistID, &item.TargetID, &item.CollectionRunID, &item.Source, &item.CaptureMethod, &item.PlatformID, &item.MetricKey, &item.MetricUnit, &item.MetricValue, &item.AggregationSemantics, &item.EngagementRateBasis, &item.WindowFrom, &item.WindowTo, &item.ObservedAt, &item.CapturedAt, &item.Freshness, &item.Confidence, &evidence, &item.DedupeKey, &item.CreatedAt)
	if err == nil {
		item.Evidence = map[string]any{}
		err = json.Unmarshal([]byte(evidence), &item.Evidence)
	}
	return item, err
}
func scanInsight(row scanner) (Insight, error) {
	var item Insight
	var score sql.NullFloat64
	var reasons, evidence string
	err := row.Scan(&item.ID, &item.WorkspaceID, &item.InsightType, &item.LeftObservationID, &item.RightObservationID, &item.ComparisonEligible, &score, &item.ComparisonFingerprint, &reasons, &item.Title, &item.Summary, &evidence, &item.EvaluatedAt, &item.CreatedByUserID, &item.CreatedAt)
	if err != nil {
		return item, err
	}
	if score.Valid {
		item.ComparisonScore = &score.Float64
	}
	if err = json.Unmarshal([]byte(reasons), &item.ComparisonReasons); err != nil {
		return item, err
	}
	err = json.Unmarshal([]byte(evidence), &item.EvidenceIDs)
	item.HandoffReference = InsightReference{InsightID: item.ID}
	return item, err
}

func getRunByIdempotency(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, workspaceID, source, key string) (CollectionRun, bool, error) {
	var item CollectionRun
	var summary string
	err := q.QueryRowContext(ctx, `SELECT id,workspace_id,watchlist_id,source,capture_method,status,idempotency_key,request_hash,observation_count,result_summary::text,COALESCE(requested_by_user_id,''),started_at,finished_at,created_at FROM matrix_intelligence_collection_runs WHERE workspace_id=$1 AND source=$2 AND idempotency_key=$3`, workspaceID, source, key).Scan(&item.ID, &item.WorkspaceID, &item.WatchlistID, &item.Source, &item.CaptureMethod, &item.Status, &item.IdempotencyKey, &item.RequestHash, &item.ObservationCount, &summary, &item.RequestedByUserID, &item.StartedAt, &item.FinishedAt, &item.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return item, false, nil
	}
	if err == nil {
		item.ResultSummary = map[string]any{}
		err = json.Unmarshal([]byte(summary), &item.ResultSummary)
	}
	return item, err == nil, err
}
func listRunObservations(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, workspaceID, runID string) ([]Observation, error) {
	rows, err := q.QueryContext(ctx, observationSelect+` WHERE workspace_id=$1 AND collection_run_id=$2 ORDER BY id`, workspaceID, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Observation, 0)
	for rows.Next() {
		item, e := scanObservation(rows)
		if e != nil {
			return nil, e
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
func getInsightPair(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, workspaceID, left, right, fingerprint string) (Insight, error) {
	return scanInsight(q.QueryRowContext(ctx, insightSelect+` WHERE workspace_id=$1 AND left_observation_id=$2 AND right_observation_id=$3 AND comparison_fingerprint=$4`, workspaceID, left, right, fingerprint))
}
func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return *value
}
