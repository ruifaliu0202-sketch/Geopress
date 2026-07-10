BEGIN;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'contents_workspace_id_id_key' AND conrelid = 'contents'::regclass) THEN
        ALTER TABLE contents ADD CONSTRAINT contents_workspace_id_id_key UNIQUE (workspace_id, id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'media_accounts_workspace_id_id_key' AND conrelid = 'media_accounts'::regclass) THEN
        ALTER TABLE media_accounts ADD CONSTRAINT media_accounts_workspace_id_id_key UNIQUE (workspace_id, id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'generation_requests_workspace_id_id_key' AND conrelid = 'generation_requests'::regclass) THEN
        ALTER TABLE generation_requests ADD CONSTRAINT generation_requests_workspace_id_id_key UNIQUE (workspace_id, id);
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS content_variants (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    master_content_id TEXT NOT NULL,
    platform_id TEXT NOT NULL REFERENCES media_platforms(id) ON DELETE RESTRICT,
    publish_format_id TEXT NOT NULL,
    media_account_id TEXT,
    title TEXT NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    body TEXT NOT NULL,
    keywords TEXT[] NOT NULL DEFAULT '{}',
    status TEXT NOT NULL CHECK (status IN ('draft', 'review', 'ready', 'scheduled', 'published', 'failed', 'archived')),
    source TEXT NOT NULL DEFAULT 'manual_variant',
    generation_request_id TEXT,
    generation_run_id TEXT,
    provenance JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT fk_content_variants_master
        FOREIGN KEY (workspace_id, master_content_id)
        REFERENCES contents(workspace_id, id)
        ON DELETE CASCADE,
    CONSTRAINT fk_content_variants_account
        FOREIGN KEY (workspace_id, media_account_id)
        REFERENCES media_accounts(workspace_id, id)
        ON DELETE NO ACTION,
    CONSTRAINT fk_content_variants_generation_request
        FOREIGN KEY (workspace_id, generation_request_id)
        REFERENCES generation_requests(workspace_id, id)
        ON DELETE NO ACTION,
    CONSTRAINT fk_content_variants_generation_run
        FOREIGN KEY (workspace_id, generation_run_id)
        REFERENCES content_generation_runs(workspace_id, id)
        ON DELETE NO ACTION
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_content_variants_target
    ON content_variants(workspace_id, master_content_id, platform_id, publish_format_id, COALESCE(media_account_id, ''));

CREATE INDEX IF NOT EXISTS idx_content_variants_workspace_master
    ON content_variants(workspace_id, master_content_id, created_at ASC);

CREATE INDEX IF NOT EXISTS idx_content_variants_workspace_platform
    ON content_variants(workspace_id, platform_id, status);

COMMIT;
