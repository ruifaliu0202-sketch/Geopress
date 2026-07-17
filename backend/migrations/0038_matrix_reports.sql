BEGIN;

CREATE TABLE IF NOT EXISTS matrix_report_definitions (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    cadence TEXT NOT NULL CHECK (cadence IN ('weekly', 'monthly', 'brand')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    filters JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(filters) = 'object'),
    version BIGINT NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, id)
);

CREATE INDEX IF NOT EXISTS idx_matrix_report_definitions_workspace
    ON matrix_report_definitions(workspace_id, status, updated_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS matrix_report_snapshots (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    definition_id TEXT NOT NULL,
    definition_version BIGINT NOT NULL,
    idempotency_key TEXT NOT NULL CHECK (length(btrim(idempotency_key)) > 0),
    request_hash TEXT NOT NULL CHECK (length(request_hash) = 64),
    window_from TIMESTAMPTZ NOT NULL,
    window_to TIMESTAMPTZ NOT NULL,
    evaluated_at TIMESTAMPTZ NOT NULL,
    schema_version INT NOT NULL DEFAULT 1 CHECK (schema_version >= 1),
    definition_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(definition_snapshot) = 'object'),
    analysis_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(analysis_snapshot) = 'object'),
    evidence_ids JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(evidence_ids) = 'array'),
    created_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (window_to >= window_from AND window_to - window_from <= INTERVAL '365 days'),
    UNIQUE (workspace_id, definition_id, idempotency_key),
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, definition_id)
        REFERENCES matrix_report_definitions(workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_matrix_report_snapshots_workspace
    ON matrix_report_snapshots(workspace_id, definition_id, created_at DESC, id DESC);

CREATE OR REPLACE FUNCTION prevent_matrix_report_snapshot_mutation()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND pg_trigger_depth() > 1 THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'matrix report snapshots are immutable';
END;
$$;

DROP TRIGGER IF EXISTS trg_matrix_report_snapshots_immutable ON matrix_report_snapshots;
CREATE TRIGGER trg_matrix_report_snapshots_immutable
    BEFORE UPDATE OR DELETE ON matrix_report_snapshots
    FOR EACH ROW EXECUTE FUNCTION prevent_matrix_report_snapshot_mutation();

COMMIT;
