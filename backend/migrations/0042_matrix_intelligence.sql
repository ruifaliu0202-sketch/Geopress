BEGIN;

CREATE TABLE IF NOT EXISTS matrix_intelligence_watchlists (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 120),
    watch_type TEXT NOT NULL CHECK (watch_type IN ('hotspot', 'competitor_account', 'competitor_content', 'industry_benchmark')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused')),
    created_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, id)
);

CREATE INDEX IF NOT EXISTS idx_matrix_intelligence_watchlists_workspace
    ON matrix_intelligence_watchlists(workspace_id, status, watch_type, updated_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS matrix_intelligence_targets (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    watchlist_id TEXT NOT NULL,
    target_type TEXT NOT NULL CHECK (target_type IN ('hotspot', 'competitor_account', 'competitor_content', 'industry_benchmark')),
    platform_id TEXT NOT NULL DEFAULT '',
    label TEXT NOT NULL CHECK (length(btrim(label)) BETWEEN 1 AND 160),
    external_reference TEXT NOT NULL CHECK (length(btrim(external_reference)) BETWEEN 1 AND 240),
    external_reference_hash TEXT NOT NULL CHECK (length(external_reference_hash) = 64),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, watchlist_id, id),
    UNIQUE (workspace_id, watchlist_id, external_reference_hash),
    FOREIGN KEY (workspace_id, watchlist_id)
        REFERENCES matrix_intelligence_watchlists(workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_matrix_intelligence_targets_watchlist
    ON matrix_intelligence_targets(workspace_id, watchlist_id, status, updated_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS matrix_intelligence_collection_runs (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    watchlist_id TEXT NOT NULL,
    source TEXT NOT NULL CHECK (length(btrim(source)) BETWEEN 1 AND 80),
    capture_method TEXT NOT NULL CHECK (capture_method IN ('manual_import', 'partner_api', 'public_feed')),
    status TEXT NOT NULL CHECK (status IN ('succeeded', 'partial', 'failed')),
    idempotency_key TEXT NOT NULL CHECK (length(btrim(idempotency_key)) BETWEEN 1 AND 180),
    request_hash TEXT NOT NULL CHECK (length(request_hash) = 64),
    observation_count INT NOT NULL DEFAULT 0 CHECK (observation_count >= 0),
    result_summary JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(result_summary) = 'object'),
    requested_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, watchlist_id, id),
    UNIQUE (workspace_id, source, idempotency_key),
    FOREIGN KEY (workspace_id, watchlist_id)
        REFERENCES matrix_intelligence_watchlists(workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_matrix_intelligence_runs_workspace
    ON matrix_intelligence_collection_runs(workspace_id, watchlist_id, finished_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS matrix_intelligence_observations (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    watchlist_id TEXT NOT NULL,
    target_id TEXT NOT NULL,
    collection_run_id TEXT NOT NULL,
    source TEXT NOT NULL,
    capture_method TEXT NOT NULL CHECK (capture_method IN ('manual_import', 'partner_api', 'public_feed')),
    platform_id TEXT NOT NULL DEFAULT '',
    metric_key TEXT NOT NULL CHECK (length(btrim(metric_key)) BETWEEN 1 AND 80),
    metric_unit TEXT NOT NULL CHECK (length(btrim(metric_unit)) BETWEEN 1 AND 40),
    metric_value DOUBLE PRECISION NOT NULL CHECK (metric_value NOT IN ('NaN'::double precision, 'Infinity'::double precision, '-Infinity'::double precision)),
    aggregation_semantics TEXT NOT NULL CHECK (aggregation_semantics IN ('point_in_time', 'interval', 'cumulative')),
    engagement_rate_basis TEXT NOT NULL DEFAULT '',
    window_from TIMESTAMPTZ NOT NULL,
    window_to TIMESTAMPTZ NOT NULL,
    observed_at TIMESTAMPTZ NOT NULL,
    captured_at TIMESTAMPTZ NOT NULL,
    freshness TEXT NOT NULL CHECK (freshness IN ('fresh', 'stale', 'expired')),
    confidence TEXT NOT NULL CHECK (confidence IN ('high', 'medium', 'low')),
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(evidence) = 'object'),
    dedupe_key TEXT NOT NULL CHECK (length(btrim(dedupe_key)) BETWEEN 1 AND 180),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (window_to >= window_from AND window_to - window_from <= INTERVAL '365 days'),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, target_id, dedupe_key),
    FOREIGN KEY (workspace_id, watchlist_id)
        REFERENCES matrix_intelligence_watchlists(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, watchlist_id, target_id)
        REFERENCES matrix_intelligence_targets(workspace_id, watchlist_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, watchlist_id, collection_run_id)
        REFERENCES matrix_intelligence_collection_runs(workspace_id, watchlist_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_matrix_intelligence_observations_query
    ON matrix_intelligence_observations(workspace_id, watchlist_id, observed_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_matrix_intelligence_observations_metric
    ON matrix_intelligence_observations(workspace_id, platform_id, metric_key, observed_at DESC);

CREATE TABLE IF NOT EXISTS matrix_intelligence_insights (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    insight_type TEXT NOT NULL CHECK (insight_type IN ('hotspot', 'competitor_account', 'competitor_content', 'industry_benchmark')),
    left_observation_id TEXT NOT NULL,
    right_observation_id TEXT NOT NULL,
    comparison_eligible BOOLEAN NOT NULL,
    comparison_score DOUBLE PRECISION CHECK (comparison_score IS NULL OR comparison_score NOT IN ('NaN'::double precision, 'Infinity'::double precision, '-Infinity'::double precision)),
    comparison_fingerprint TEXT NOT NULL CHECK (length(comparison_fingerprint) = 64),
    comparison_reasons JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(comparison_reasons) = 'array'),
    title TEXT NOT NULL,
    summary TEXT NOT NULL,
    evidence_ids JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(evidence_ids) = 'array'),
    evaluated_at TIMESTAMPTZ NOT NULL,
    created_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, left_observation_id, right_observation_id, comparison_fingerprint),
    FOREIGN KEY (workspace_id, left_observation_id)
        REFERENCES matrix_intelligence_observations(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, right_observation_id)
        REFERENCES matrix_intelligence_observations(workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_matrix_intelligence_insights_workspace
    ON matrix_intelligence_insights(workspace_id, comparison_eligible, created_at DESC, id DESC);

CREATE OR REPLACE FUNCTION prevent_matrix_intelligence_fact_mutation()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND pg_trigger_depth() > 1 THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'matrix intelligence facts are immutable';
END;
$$;

DROP TRIGGER IF EXISTS trg_matrix_intelligence_observations_immutable ON matrix_intelligence_observations;
CREATE TRIGGER trg_matrix_intelligence_observations_immutable
    BEFORE UPDATE OR DELETE ON matrix_intelligence_observations
    FOR EACH ROW EXECUTE FUNCTION prevent_matrix_intelligence_fact_mutation();

DROP TRIGGER IF EXISTS trg_matrix_intelligence_insights_immutable ON matrix_intelligence_insights;
CREATE TRIGGER trg_matrix_intelligence_insights_immutable
    BEFORE UPDATE OR DELETE ON matrix_intelligence_insights
    FOR EACH ROW EXECUTE FUNCTION prevent_matrix_intelligence_fact_mutation();

COMMIT;
