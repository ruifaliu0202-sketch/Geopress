BEGIN;

CREATE TABLE IF NOT EXISTS variant_publish_batches (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    request_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    outcomes JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_variant_publish_batches_idempotency
        UNIQUE (workspace_id, user_id, idempotency_key),
    CONSTRAINT variant_publish_batches_workspace_id_id_key
        UNIQUE (workspace_id, id)
);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'content_variants_workspace_id_id_key' AND conrelid = 'content_variants'::regclass) THEN
        ALTER TABLE content_variants
            ADD CONSTRAINT content_variants_workspace_id_id_key UNIQUE (workspace_id, id);
    END IF;
END $$;

ALTER TABLE publish_schedules
    ADD COLUMN IF NOT EXISTS content_variant_id TEXT,
    ADD COLUMN IF NOT EXISTS variant_publish_batch_id TEXT;

ALTER TABLE publish_jobs
    ADD COLUMN IF NOT EXISTS content_variant_id TEXT,
    ADD COLUMN IF NOT EXISTS variant_publish_batch_id TEXT;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_publish_schedules_variant' AND conrelid = 'publish_schedules'::regclass) THEN
        ALTER TABLE publish_schedules
            ADD CONSTRAINT fk_publish_schedules_variant
            FOREIGN KEY (workspace_id, content_variant_id)
            REFERENCES content_variants(workspace_id, id)
            ON DELETE RESTRICT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_publish_schedules_variant_batch' AND conrelid = 'publish_schedules'::regclass) THEN
        ALTER TABLE publish_schedules
            ADD CONSTRAINT fk_publish_schedules_variant_batch
            FOREIGN KEY (workspace_id, variant_publish_batch_id)
            REFERENCES variant_publish_batches(workspace_id, id)
            ON DELETE RESTRICT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_publish_jobs_variant' AND conrelid = 'publish_jobs'::regclass) THEN
        ALTER TABLE publish_jobs
            ADD CONSTRAINT fk_publish_jobs_variant
            FOREIGN KEY (workspace_id, content_variant_id)
            REFERENCES content_variants(workspace_id, id)
            ON DELETE RESTRICT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_publish_jobs_variant_batch' AND conrelid = 'publish_jobs'::regclass) THEN
        ALTER TABLE publish_jobs
            ADD CONSTRAINT fk_publish_jobs_variant_batch
            FOREIGN KEY (workspace_id, variant_publish_batch_id)
            REFERENCES variant_publish_batches(workspace_id, id)
            ON DELETE RESTRICT;
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS uq_publish_schedules_variant_target_time
    ON publish_schedules(workspace_id, content_variant_id, media_account_id, next_run_at)
    WHERE content_variant_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_publish_jobs_workspace_variant
    ON publish_jobs(workspace_id, content_variant_id, scheduled_at DESC)
    WHERE content_variant_id IS NOT NULL;

COMMIT;
