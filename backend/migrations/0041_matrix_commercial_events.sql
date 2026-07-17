BEGIN;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'campaigns_workspace_id_id_key' AND conrelid = 'campaigns'::regclass) THEN
        ALTER TABLE campaigns ADD CONSTRAINT campaigns_workspace_id_id_key UNIQUE (workspace_id, id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'publish_jobs_workspace_id_id_key' AND conrelid = 'publish_jobs'::regclass) THEN
        ALTER TABLE publish_jobs ADD CONSTRAINT publish_jobs_workspace_id_id_key UNIQUE (workspace_id, id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'publish_results_workspace_id_id_key' AND conrelid = 'publish_results'::regclass) THEN
        ALTER TABLE publish_results ADD CONSTRAINT publish_results_workspace_id_id_key UNIQUE (workspace_id, id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'creator_orders_workspace_id_id_key' AND conrelid = 'creator_orders'::regclass) THEN
        ALTER TABLE creator_orders ADD CONSTRAINT creator_orders_workspace_id_id_key UNIQUE (workspace_id, id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'creator_deliverables_workspace_id_id_key' AND conrelid = 'creator_deliverables'::regclass) THEN
        ALTER TABLE creator_deliverables ADD CONSTRAINT creator_deliverables_workspace_id_id_key UNIQUE (workspace_id, id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'creator_settlements_workspace_id_id_key' AND conrelid = 'creator_settlements'::regclass) THEN
        ALTER TABLE creator_settlements ADD CONSTRAINT creator_settlements_workspace_id_id_key UNIQUE (workspace_id, id);
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS matrix_commercial_commands (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    command_type TEXT NOT NULL CHECK (command_type IN ('operator_event', 'import', 'reversal')),
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed')),
    result_event_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ,
    UNIQUE (workspace_id, user_id, idempotency_key),
    UNIQUE (workspace_id, id)
);

CREATE TABLE IF NOT EXISTS matrix_commercial_events (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    command_id TEXT NOT NULL,
    event_kind TEXT NOT NULL CHECK (event_kind IN ('revenue', 'cost', 'proxy')),
    category TEXT NOT NULL CHECK (category IN (
        'advertising_revenue', 'commerce_revenue', 'lead_value', 'campaign_spend',
        'creator_cost', 'service_fee', 'operator_adjustment'
    )),
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    effect TEXT NOT NULL DEFAULT 'increase' CHECK (effect IN ('increase', 'decrease')),
    currency TEXT NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    recognition TEXT NOT NULL CHECK (recognition IN ('planned', 'accrued', 'realized', 'proxy')),
    occurred_at TIMESTAMPTZ NOT NULL,
    source_type TEXT NOT NULL CHECK (source_type IN ('operator', 'import', 'adapter', 'correction')),
    source_external_id TEXT NOT NULL DEFAULT '',
    fact_status TEXT NOT NULL CHECK (fact_status IN ('observed', 'confirmed', 'estimated')),
    fact_confidence NUMERIC(5,4) NOT NULL CHECK (fact_confidence >= 0 AND fact_confidence <= 1),
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    reverses_event_id TEXT,
    created_by_user_id TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, id),
    CONSTRAINT matrix_commercial_event_command_fk FOREIGN KEY (workspace_id, command_id)
        REFERENCES matrix_commercial_commands(workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT matrix_commercial_event_reversal_fk FOREIGN KEY (workspace_id, reverses_event_id)
        REFERENCES matrix_commercial_events(workspace_id, id) ON DELETE CASCADE,
    CHECK ((event_kind = 'proxy') = (recognition = 'proxy')),
    CHECK (reverses_event_id IS NULL OR source_type = 'correction')
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_matrix_commercial_source_event
    ON matrix_commercial_events(workspace_id, source_type, source_external_id, category)
    WHERE source_external_id <> '' AND source_type IN ('import', 'adapter');

CREATE TABLE IF NOT EXISTS matrix_commercial_event_links (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    event_id TEXT NOT NULL,
    link_role TEXT NOT NULL CHECK (link_role IN ('lineage', 'allocation')),
    relationship TEXT NOT NULL CHECK (relationship IN ('direct', 'operator_asserted', 'external_id_match', 'allocated')),
    allocation_bps INT NOT NULL DEFAULT 0 CHECK (allocation_bps >= 0 AND allocation_bps <= 10000),
    attribution_confidence NUMERIC(5,4) NOT NULL CHECK (attribution_confidence >= 0 AND attribution_confidence <= 1),
    campaign_id TEXT,
    media_account_id TEXT,
    content_id TEXT,
    publish_job_id TEXT,
    publish_result_id TEXT,
    creator_order_id TEXT,
    creator_deliverable_id TEXT,
    creator_settlement_id TEXT,
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, id),
    CONSTRAINT matrix_commercial_link_event_fk FOREIGN KEY (workspace_id, event_id)
        REFERENCES matrix_commercial_events(workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT matrix_commercial_link_campaign_fk FOREIGN KEY (workspace_id, campaign_id)
        REFERENCES campaigns(workspace_id, id) ON DELETE RESTRICT,
    CONSTRAINT matrix_commercial_link_account_fk FOREIGN KEY (workspace_id, media_account_id)
        REFERENCES media_accounts(workspace_id, id) ON DELETE RESTRICT,
    CONSTRAINT matrix_commercial_link_content_fk FOREIGN KEY (workspace_id, content_id)
        REFERENCES contents(workspace_id, id) ON DELETE RESTRICT,
    CONSTRAINT matrix_commercial_link_publish_job_fk FOREIGN KEY (workspace_id, publish_job_id)
        REFERENCES publish_jobs(workspace_id, id) ON DELETE RESTRICT,
    CONSTRAINT matrix_commercial_link_publish_result_fk FOREIGN KEY (workspace_id, publish_result_id)
        REFERENCES publish_results(workspace_id, id) ON DELETE RESTRICT,
    CONSTRAINT matrix_commercial_link_creator_order_fk FOREIGN KEY (workspace_id, creator_order_id)
        REFERENCES creator_orders(workspace_id, id) ON DELETE RESTRICT,
    CONSTRAINT matrix_commercial_link_creator_deliverable_fk FOREIGN KEY (workspace_id, creator_deliverable_id)
        REFERENCES creator_deliverables(workspace_id, id) ON DELETE RESTRICT,
    CONSTRAINT matrix_commercial_link_creator_settlement_fk FOREIGN KEY (workspace_id, creator_settlement_id)
        REFERENCES creator_settlements(workspace_id, id) ON DELETE RESTRICT,
    CHECK (num_nonnulls(campaign_id, media_account_id, content_id, publish_job_id, publish_result_id,
        creator_order_id, creator_deliverable_id, creator_settlement_id) = 1),
    CHECK ((link_role = 'lineage' AND allocation_bps = 0) OR
           (link_role = 'allocation' AND relationship = 'allocated' AND allocation_bps > 0))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_matrix_commercial_event_target
    ON matrix_commercial_event_links (
        workspace_id, event_id, link_role,
        COALESCE(campaign_id, ''), COALESCE(media_account_id, ''), COALESCE(content_id, ''),
        COALESCE(publish_job_id, ''), COALESCE(publish_result_id, ''), COALESCE(creator_order_id, ''),
        COALESCE(creator_deliverable_id, ''), COALESCE(creator_settlement_id, '')
    );
CREATE INDEX IF NOT EXISTS idx_matrix_commercial_events_window
    ON matrix_commercial_events(workspace_id, occurred_at DESC, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_matrix_commercial_links_account
    ON matrix_commercial_event_links(workspace_id, media_account_id, event_id) WHERE media_account_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_matrix_commercial_links_campaign
    ON matrix_commercial_event_links(workspace_id, campaign_id, event_id) WHERE campaign_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_matrix_commercial_links_content
    ON matrix_commercial_event_links(workspace_id, content_id, event_id) WHERE content_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_matrix_commercial_links_creator_order
    ON matrix_commercial_event_links(workspace_id, creator_order_id, event_id) WHERE creator_order_id IS NOT NULL;

CREATE OR REPLACE FUNCTION reject_matrix_commercial_mutation() RETURNS trigger AS $$
BEGIN
    IF pg_trigger_depth() > 1 THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'matrix commercial ledger is append-only' USING ERRCODE = '55000';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS matrix_commercial_events_append_only ON matrix_commercial_events;
CREATE TRIGGER matrix_commercial_events_append_only
    BEFORE UPDATE OR DELETE ON matrix_commercial_events
    FOR EACH ROW EXECUTE FUNCTION reject_matrix_commercial_mutation();

DROP TRIGGER IF EXISTS matrix_commercial_links_append_only ON matrix_commercial_event_links;
CREATE TRIGGER matrix_commercial_links_append_only
    BEFORE UPDATE OR DELETE ON matrix_commercial_event_links
    FOR EACH ROW EXECUTE FUNCTION reject_matrix_commercial_mutation();

DROP TRIGGER IF EXISTS matrix_commercial_commands_delete_guard ON matrix_commercial_commands;
CREATE TRIGGER matrix_commercial_commands_delete_guard
    BEFORE DELETE ON matrix_commercial_commands
    FOR EACH ROW EXECUTE FUNCTION reject_matrix_commercial_mutation();

COMMIT;
