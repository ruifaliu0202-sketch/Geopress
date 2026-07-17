BEGIN;

CREATE TABLE IF NOT EXISTS matrix_leads (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    title TEXT NOT NULL DEFAULT '',
    display_name TEXT NOT NULL DEFAULT '',
    company TEXT NOT NULL DEFAULT '',
    stage TEXT NOT NULL DEFAULT 'new' CHECK (stage IN ('new','qualified','contacted','opportunity','converted','closed_lost','disqualified')),
    owner_user_id TEXT,
    estimated_value_cents BIGINT NOT NULL DEFAULT 0 CHECK (estimated_value_cents >= 0),
    currency TEXT NOT NULL DEFAULT 'CNY',
    contactability TEXT NOT NULL DEFAULT 'unknown' CHECK (contactability IN ('unknown','contactable','restricted','do_not_contact')),
    next_follow_up_at TIMESTAMPTZ,
    converted_at TIMESTAMPTZ,
    closed_at TIMESTAMPTZ,
    version BIGINT NOT NULL DEFAULT 1 CHECK (version > 0),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by_user_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT matrix_leads_workspace_id_id_key UNIQUE (workspace_id,id),
    CONSTRAINT fk_matrix_lead_owner FOREIGN KEY (workspace_id,owner_user_id) REFERENCES workspace_members(workspace_id,user_id) ON DELETE SET NULL,
    CONSTRAINT fk_matrix_lead_creator FOREIGN KEY (workspace_id,created_by_user_id) REFERENCES workspace_members(workspace_id,user_id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS matrix_lead_source_events (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL CHECK (event_type IN ('form_submission','link_click')),
    source_key TEXT NOT NULL,
    platform_id TEXT REFERENCES media_platforms(id) ON DELETE RESTRICT,
    media_account_id TEXT,
    content_id TEXT,
    publish_job_id TEXT,
    campaign_id TEXT,
    occurred_at TIMESTAMPTZ NOT NULL,
    consent_status TEXT NOT NULL DEFAULT 'unknown' CHECK (consent_status IN ('unknown','granted','denied','withdrawn')),
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    request_hash TEXT NOT NULL DEFAULT '',
    imported_by_user_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT matrix_lead_source_events_workspace_id_id_key UNIQUE (workspace_id,id),
    CONSTRAINT matrix_lead_source_events_source_key UNIQUE (workspace_id,event_type,source_key),
    CONSTRAINT fk_matrix_source_event_member FOREIGN KEY (workspace_id,imported_by_user_id) REFERENCES workspace_members(workspace_id,user_id) ON DELETE RESTRICT,
    CONSTRAINT fk_matrix_source_event_account FOREIGN KEY (workspace_id,media_account_id) REFERENCES media_accounts(workspace_id,id) ON DELETE RESTRICT,
    CONSTRAINT fk_matrix_source_event_content FOREIGN KEY (workspace_id,content_id) REFERENCES contents(workspace_id,id) ON DELETE RESTRICT,
    CONSTRAINT fk_matrix_source_event_job FOREIGN KEY (workspace_id,publish_job_id) REFERENCES publish_jobs(workspace_id,id) ON DELETE RESTRICT,
    CONSTRAINT fk_matrix_source_event_campaign FOREIGN KEY (workspace_id,campaign_id) REFERENCES campaigns(workspace_id,id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS matrix_lead_sources (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    lead_id TEXT NOT NULL,
    source_type TEXT NOT NULL CHECK (source_type IN ('engagement_message','engagement_conversation','form_submission','link_click','manual')),
    source_key TEXT NOT NULL,
    platform_id TEXT REFERENCES media_platforms(id) ON DELETE RESTRICT,
    media_account_id TEXT,
    engagement_conversation_id TEXT,
    engagement_message_id TEXT,
    source_event_id TEXT,
    content_id TEXT,
    publish_job_id TEXT,
    campaign_id TEXT,
    occurred_at TIMESTAMPTZ NOT NULL,
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by_user_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT matrix_lead_sources_workspace_id_id_key UNIQUE (workspace_id,id),
    CONSTRAINT matrix_lead_sources_source_key UNIQUE (workspace_id,source_type,source_key),
    CONSTRAINT fk_matrix_lead_source_lead FOREIGN KEY (workspace_id,lead_id) REFERENCES matrix_leads(workspace_id,id) ON DELETE CASCADE,
    CONSTRAINT fk_matrix_lead_source_member FOREIGN KEY (workspace_id,created_by_user_id) REFERENCES workspace_members(workspace_id,user_id) ON DELETE RESTRICT,
    CONSTRAINT fk_matrix_lead_source_account FOREIGN KEY (workspace_id,media_account_id) REFERENCES media_accounts(workspace_id,id) ON DELETE RESTRICT,
    CONSTRAINT fk_matrix_lead_source_content FOREIGN KEY (workspace_id,content_id) REFERENCES contents(workspace_id,id) ON DELETE RESTRICT,
    CONSTRAINT fk_matrix_lead_source_job FOREIGN KEY (workspace_id,publish_job_id) REFERENCES publish_jobs(workspace_id,id) ON DELETE RESTRICT,
    CONSTRAINT fk_matrix_lead_source_campaign FOREIGN KEY (workspace_id,campaign_id) REFERENCES campaigns(workspace_id,id) ON DELETE RESTRICT,
    CONSTRAINT fk_matrix_lead_source_event FOREIGN KEY (workspace_id,source_event_id) REFERENCES matrix_lead_source_events(workspace_id,id) ON DELETE RESTRICT
);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='fk_matrix_lead_source_engagement_conversation' AND conrelid='matrix_lead_sources'::regclass) THEN
        ALTER TABLE matrix_lead_sources ADD CONSTRAINT fk_matrix_lead_source_engagement_conversation FOREIGN KEY (workspace_id,engagement_conversation_id) REFERENCES engagement_conversations(workspace_id,id) ON DELETE RESTRICT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='fk_matrix_lead_source_engagement_message' AND conrelid='matrix_lead_sources'::regclass) THEN
        ALTER TABLE matrix_lead_sources ADD CONSTRAINT fk_matrix_lead_source_engagement_message FOREIGN KEY (workspace_id,engagement_message_id) REFERENCES engagement_messages(workspace_id,id) ON DELETE RESTRICT;
    END IF;
END $$;
ALTER TABLE matrix_lead_sources DROP CONSTRAINT IF EXISTS matrix_lead_sources_shape_check;
ALTER TABLE matrix_lead_sources ADD CONSTRAINT matrix_lead_sources_shape_check CHECK (
    (source_type='engagement_message' AND engagement_conversation_id IS NOT NULL AND engagement_message_id IS NOT NULL AND source_event_id IS NULL) OR
    (source_type='engagement_conversation' AND engagement_conversation_id IS NOT NULL AND engagement_message_id IS NULL AND source_event_id IS NULL) OR
    (source_type IN ('form_submission','link_click') AND source_event_id IS NOT NULL AND engagement_conversation_id IS NULL AND engagement_message_id IS NULL) OR
    (source_type='manual')
);

CREATE TABLE IF NOT EXISTS matrix_lead_contact_points (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    lead_id TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('platform_identity','email','phone','other')),
    value_ciphertext BYTEA,
    value_hash TEXT NOT NULL DEFAULT '',
    masked_value TEXT NOT NULL DEFAULT '',
    consent_status TEXT NOT NULL DEFAULT 'unknown' CHECK (consent_status IN ('unknown','granted','denied','withdrawn')),
    contact_status TEXT NOT NULL DEFAULT 'active' CHECK (contact_status IN ('active','invalid','restricted')),
    permitted_channels TEXT[] NOT NULL DEFAULT '{}',
    permitted_purposes TEXT[] NOT NULL DEFAULT '{}',
    consent_evidence TEXT NOT NULL DEFAULT '',
    consent_expires_at TIMESTAMPTZ,
    last_contacted_at TIMESTAMPTZ,
    version BIGINT NOT NULL DEFAULT 1,
    created_by_user_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT matrix_lead_contact_points_workspace_id_id_key UNIQUE (workspace_id,id),
    CONSTRAINT matrix_lead_contact_points_unique_hash UNIQUE (workspace_id,lead_id,kind,value_hash),
    CONSTRAINT fk_matrix_lead_contact_lead FOREIGN KEY (workspace_id,lead_id) REFERENCES matrix_leads(workspace_id,id) ON DELETE CASCADE,
    CONSTRAINT fk_matrix_lead_contact_member FOREIGN KEY (workspace_id,created_by_user_id) REFERENCES workspace_members(workspace_id,user_id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS matrix_lead_follow_ups (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    lead_id TEXT NOT NULL,
    owner_user_id TEXT,
    follow_up_type TEXT NOT NULL CHECK (follow_up_type IN ('call','message','email','task','other')),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','completed','canceled')),
    due_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ,
    note TEXT NOT NULL DEFAULT '',
    outcome TEXT NOT NULL DEFAULT '',
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_by_user_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT matrix_lead_follow_ups_workspace_id_id_key UNIQUE (workspace_id,id),
    CONSTRAINT matrix_lead_follow_ups_idempotency UNIQUE (workspace_id,created_by_user_id,idempotency_key),
    CONSTRAINT fk_matrix_followup_lead FOREIGN KEY (workspace_id,lead_id) REFERENCES matrix_leads(workspace_id,id) ON DELETE CASCADE,
    CONSTRAINT fk_matrix_followup_owner FOREIGN KEY (workspace_id,owner_user_id) REFERENCES workspace_members(workspace_id,user_id) ON DELETE SET NULL,
    CONSTRAINT fk_matrix_followup_member FOREIGN KEY (workspace_id,created_by_user_id) REFERENCES workspace_members(workspace_id,user_id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS matrix_lead_events (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    lead_id TEXT NOT NULL,
    actor_user_id TEXT,
    event_type TEXT NOT NULL,
    before_state JSONB NOT NULL DEFAULT '{}'::jsonb,
    after_state JSONB NOT NULL DEFAULT '{}'::jsonb,
    occurred_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT fk_matrix_lead_event_lead FOREIGN KEY (workspace_id,lead_id) REFERENCES matrix_leads(workspace_id,id) ON DELETE CASCADE,
    CONSTRAINT fk_matrix_lead_event_actor FOREIGN KEY (workspace_id,actor_user_id) REFERENCES workspace_members(workspace_id,user_id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS matrix_lead_derivation_commands (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    source_type TEXT NOT NULL,
    source_key TEXT NOT NULL,
    lead_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT matrix_lead_derivation_commands_unique UNIQUE (workspace_id,user_id,idempotency_key),
    CONSTRAINT fk_matrix_derive_member FOREIGN KEY (workspace_id,user_id) REFERENCES workspace_members(workspace_id,user_id) ON DELETE RESTRICT,
    CONSTRAINT fk_matrix_derive_lead FOREIGN KEY (workspace_id,lead_id) REFERENCES matrix_leads(workspace_id,id) ON DELETE CASCADE
);
ALTER TABLE matrix_lead_derivation_commands DROP CONSTRAINT IF EXISTS matrix_lead_derivation_commands_source_type_check;
ALTER TABLE matrix_lead_derivation_commands ADD CONSTRAINT matrix_lead_derivation_commands_source_type_check CHECK (source_type IN ('engagement_message','engagement_conversation','form_submission','link_click','manual'));

CREATE OR REPLACE FUNCTION prevent_matrix_lead_evidence_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP='DELETE' AND NOT EXISTS (SELECT 1 FROM workspaces WHERE id=OLD.workspace_id) THEN RETURN OLD; END IF;
    RAISE EXCEPTION 'matrix lead evidence is immutable';
END;
$$;

CREATE OR REPLACE FUNCTION validate_matrix_lead_source_event_type() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    matched_type TEXT;
BEGIN
    IF NEW.source_type IN ('form_submission','link_click') THEN
        SELECT event_type INTO matched_type
          FROM matrix_lead_source_events
         WHERE workspace_id=NEW.workspace_id AND id=NEW.source_event_id;
        IF matched_type IS NULL OR matched_type <> NEW.source_type THEN
            RAISE EXCEPTION 'lead source event type does not match source type';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS matrix_lead_source_event_type_check ON matrix_lead_sources;
CREATE TRIGGER matrix_lead_source_event_type_check
    BEFORE INSERT ON matrix_lead_sources
    FOR EACH ROW EXECUTE FUNCTION validate_matrix_lead_source_event_type();

DROP TRIGGER IF EXISTS matrix_lead_source_events_immutable ON matrix_lead_source_events;
CREATE TRIGGER matrix_lead_source_events_immutable BEFORE UPDATE OR DELETE ON matrix_lead_source_events FOR EACH ROW EXECUTE FUNCTION prevent_matrix_lead_evidence_mutation();
DROP TRIGGER IF EXISTS matrix_lead_sources_immutable ON matrix_lead_sources;
CREATE TRIGGER matrix_lead_sources_immutable BEFORE UPDATE OR DELETE ON matrix_lead_sources FOR EACH ROW EXECUTE FUNCTION prevent_matrix_lead_evidence_mutation();
DROP TRIGGER IF EXISTS matrix_lead_events_immutable ON matrix_lead_events;
CREATE TRIGGER matrix_lead_events_immutable BEFORE UPDATE OR DELETE ON matrix_lead_events FOR EACH ROW EXECUTE FUNCTION prevent_matrix_lead_evidence_mutation();

CREATE INDEX IF NOT EXISTS idx_matrix_leads_stage ON matrix_leads(workspace_id,stage,updated_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS idx_matrix_leads_owner ON matrix_leads(workspace_id,owner_user_id,stage);
CREATE INDEX IF NOT EXISTS idx_matrix_lead_followups_due ON matrix_lead_follow_ups(workspace_id,due_at) WHERE status='pending';
CREATE INDEX IF NOT EXISTS idx_matrix_lead_sources_lead ON matrix_lead_sources(workspace_id,lead_id,occurred_at);
CREATE INDEX IF NOT EXISTS idx_matrix_lead_events_lead ON matrix_lead_events(workspace_id,lead_id,occurred_at,id);

COMMIT;
