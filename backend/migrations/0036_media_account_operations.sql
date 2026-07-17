BEGIN;

ALTER TABLE media_accounts
    ADD COLUMN IF NOT EXISTS parent_account_id TEXT,
    ADD COLUMN IF NOT EXISTS brand TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS business_line TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS region TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS store TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS responsible_user_id TEXT,
    ADD COLUMN IF NOT EXISTS topology_version BIGINT NOT NULL DEFAULT 1;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'media_accounts_workspace_id_id_key'
          AND conrelid = 'media_accounts'::regclass
    ) THEN
        ALTER TABLE media_accounts
            ADD CONSTRAINT media_accounts_workspace_id_id_key UNIQUE (workspace_id, id);
    END IF;
END $$;

ALTER TABLE media_accounts
    DROP CONSTRAINT IF EXISTS media_accounts_parent_account_fk,
    DROP CONSTRAINT IF EXISTS media_accounts_responsible_user_fk,
    ADD CONSTRAINT media_accounts_parent_account_fk
        FOREIGN KEY (workspace_id, parent_account_id) REFERENCES media_accounts(workspace_id, id),
    ADD CONSTRAINT media_accounts_responsible_user_fk
        FOREIGN KEY (workspace_id, responsible_user_id) REFERENCES workspace_members(workspace_id, user_id);

CREATE INDEX IF NOT EXISTS idx_media_accounts_workspace_responsible
    ON media_accounts(workspace_id, responsible_user_id);
CREATE INDEX IF NOT EXISTS idx_media_accounts_workspace_parent
    ON media_accounts(workspace_id, parent_account_id);
CREATE INDEX IF NOT EXISTS idx_media_accounts_workspace_dimensions
    ON media_accounts(workspace_id, brand, business_line, region, store);

CREATE TABLE IF NOT EXISTS media_account_assignment_history (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    media_account_id TEXT NOT NULL,
    parent_account_id TEXT,
    account_group TEXT NOT NULL DEFAULT '',
    operating_role TEXT NOT NULL DEFAULT '',
    brand TEXT NOT NULL DEFAULT '',
    business_line TEXT NOT NULL DEFAULT '',
    region TEXT NOT NULL DEFAULT '',
    store TEXT NOT NULL DEFAULT '',
    responsible_user_id TEXT,
    responsible_user_name TEXT NOT NULL DEFAULT '',
    effective_from TIMESTAMPTZ NOT NULL,
    effective_to TIMESTAMPTZ,
    version BIGINT NOT NULL,
    changed_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    bulk_operation_id TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, media_account_id)
        REFERENCES media_accounts(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, parent_account_id)
        REFERENCES media_accounts(workspace_id, id),
    FOREIGN KEY (workspace_id, responsible_user_id)
        REFERENCES workspace_members(workspace_id, user_id),
    CHECK (effective_to IS NULL OR effective_to > effective_from)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_media_account_assignment_active
    ON media_account_assignment_history(workspace_id, media_account_id)
    WHERE effective_to IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_media_account_assignment_version
    ON media_account_assignment_history(workspace_id, media_account_id, version);
CREATE INDEX IF NOT EXISTS idx_media_account_assignment_history_time
    ON media_account_assignment_history(workspace_id, effective_from DESC, effective_to DESC);
CREATE INDEX IF NOT EXISTS idx_media_account_assignment_history_dimensions
    ON media_account_assignment_history(workspace_id, account_group, responsible_user_id, brand, business_line, region, store);

CREATE TABLE IF NOT EXISTS media_account_bulk_operations (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    action TEXT NOT NULL,
    target_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    request_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    outcomes JSONB NOT NULL DEFAULT '[]'::jsonb,
    status TEXT NOT NULL DEFAULT 'completed',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, user_id, idempotency_key)
);

CREATE INDEX IF NOT EXISTS idx_media_account_bulk_operations_workspace_time
    ON media_account_bulk_operations(workspace_id, created_at DESC);

ALTER TABLE media_account_assignment_history
    DROP CONSTRAINT IF EXISTS media_account_assignment_history_bulk_operation_fk,
    ADD CONSTRAINT media_account_assignment_history_bulk_operation_fk
        FOREIGN KEY (bulk_operation_id) REFERENCES media_account_bulk_operations(id) ON DELETE SET NULL;

INSERT INTO media_account_assignment_history (
    id, workspace_id, media_account_id, parent_account_id, account_group, operating_role,
    brand, business_line, region, store, responsible_user_id, responsible_user_name,
    effective_from, effective_to, version, changed_by_user_id, bulk_operation_id, created_at
)
SELECT
    'maah_' || a.id || '_v1', a.workspace_id, a.id, a.parent_account_id, COALESCE(a.account_group, ''),
    COALESCE(a.operating_role, ''), COALESCE(a.brand, ''), COALESCE(a.business_line, ''),
    COALESCE(a.region, ''), COALESCE(a.store, ''), a.responsible_user_id,
    COALESCE(u.name, ''), COALESCE(a.created_at, now()), NULL, 1, NULL, NULL, COALESCE(a.created_at, now())
FROM media_accounts a
LEFT JOIN users u ON u.id = a.responsible_user_id
WHERE NOT EXISTS (
    SELECT 1 FROM media_account_assignment_history h
    WHERE h.workspace_id = a.workspace_id AND h.media_account_id = a.id AND h.effective_to IS NULL
);

COMMIT;
