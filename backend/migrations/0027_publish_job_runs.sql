BEGIN;

CREATE TABLE IF NOT EXISTS publish_job_runs (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    job_id TEXT NOT NULL REFERENCES publish_jobs(id) ON DELETE CASCADE,
    attempt INT NOT NULL DEFAULT 1,
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'manual_required', 'failed', 'timeout', 'canceled')),
    prepared_post JSONB NOT NULL DEFAULT '{}'::jsonb,
    publish_result JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_message TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (job_id, attempt)
);

CREATE TABLE IF NOT EXISTS publish_job_run_events (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    job_id TEXT NOT NULL REFERENCES publish_jobs(id) ON DELETE CASCADE,
    run_id TEXT NOT NULL REFERENCES publish_job_runs(id) ON DELETE CASCADE,
    stage TEXT NOT NULL,
    node_id TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending', 'running', 'succeeded', 'failed', 'skipped', 'manual_required', 'timeout', 'canceled')),
    title TEXT NOT NULL,
    message TEXT NOT NULL DEFAULT '',
    details JSONB NOT NULL DEFAULT '{}'::jsonb,
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_code TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    sequence INT NOT NULL,
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_publish_job_runs_workspace_job
    ON publish_job_runs(workspace_id, job_id);

CREATE INDEX IF NOT EXISTS idx_publish_job_runs_status
    ON publish_job_runs(workspace_id, status);

CREATE INDEX IF NOT EXISTS idx_publish_job_run_events_run_seq
    ON publish_job_run_events(run_id, sequence, created_at);

CREATE INDEX IF NOT EXISTS idx_publish_job_run_events_workspace_job
    ON publish_job_run_events(workspace_id, job_id);

COMMIT;
