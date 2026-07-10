BEGIN;

CREATE TABLE IF NOT EXISTS content_generation_runs (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),
    request_snapshot JSONB NOT NULL,
    execution_plan_snapshot JSONB NOT NULL,
    trace_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    content_id TEXT REFERENCES contents(id) ON DELETE SET NULL,
    error_message TEXT NOT NULL DEFAULT '',
    last_event_sequence INT NOT NULL DEFAULT 0 CHECK (last_event_sequence >= 0),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, id)
);

CREATE TABLE IF NOT EXISTS content_generation_run_events (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    run_id TEXT NOT NULL,
    type TEXT NOT NULL CHECK (type IN ('step', 'done', 'failed')),
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    sequence INT NOT NULL CHECK (sequence > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT fk_content_generation_event_run
        FOREIGN KEY (workspace_id, run_id)
        REFERENCES content_generation_runs(workspace_id, id)
        ON DELETE CASCADE,
    UNIQUE (run_id, sequence)
);

CREATE INDEX IF NOT EXISTS idx_content_generation_runs_workspace_status
    ON content_generation_runs(workspace_id, status, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_content_generation_run_events_workspace_run_sequence
    ON content_generation_run_events(workspace_id, run_id, sequence);

COMMIT;
