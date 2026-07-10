BEGIN;

ALTER TABLE content_generation_runs
    ADD COLUMN IF NOT EXISTS idempotency_key TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS request_hash TEXT NOT NULL DEFAULT '';

ALTER TABLE generation_requests
    ADD COLUMN IF NOT EXISTS attribution_metadata JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE content_generation_runs
    DROP CONSTRAINT IF EXISTS content_generation_runs_status_check;

ALTER TABLE content_generation_runs
    ADD CONSTRAINT content_generation_runs_status_check
    CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'canceled'));

ALTER TABLE content_generation_run_events
    DROP CONSTRAINT IF EXISTS content_generation_run_events_type_check;

ALTER TABLE content_generation_run_events
    ADD CONSTRAINT content_generation_run_events_type_check
    CHECK (type IN ('step', 'done', 'failed', 'canceled'));

CREATE UNIQUE INDEX IF NOT EXISTS uq_content_generation_runs_idempotency
    ON content_generation_runs(workspace_id, user_id, idempotency_key)
    WHERE idempotency_key <> '';

COMMIT;
