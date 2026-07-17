BEGIN;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'publish_jobs_workspace_id_id_key' AND conrelid = 'publish_jobs'::regclass) THEN
        ALTER TABLE publish_jobs ADD CONSTRAINT publish_jobs_workspace_id_id_key UNIQUE (workspace_id, id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'campaigns_workspace_id_id_key' AND conrelid = 'campaigns'::regclass) THEN
        ALTER TABLE campaigns ADD CONSTRAINT campaigns_workspace_id_id_key UNIQUE (workspace_id, id);
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS engagement_conversations (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    media_account_id TEXT NOT NULL,
    platform_id TEXT NOT NULL REFERENCES media_platforms(id) ON DELETE RESTRICT,
    channel TEXT NOT NULL CHECK (channel IN ('comment_thread', 'direct_message')),
    source_key TEXT NOT NULL,
    external_conversation_id TEXT NOT NULL DEFAULT '',
    content_id TEXT,
    publish_job_id TEXT,
    campaign_id TEXT,
    external_content_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'pending', 'resolved', 'archived')),
    priority TEXT NOT NULL DEFAULT 'normal' CHECK (priority IN ('low', 'normal', 'high', 'urgent')),
    assigned_user_id TEXT,
    tags TEXT[] NOT NULL DEFAULT '{}',
    last_sequence BIGINT NOT NULL DEFAULT 0 CHECK (last_sequence >= 0),
    last_message_at TIMESTAMPTZ NOT NULL,
    last_inbound_at TIMESTAMPTZ,
    last_outbound_at TIMESTAMPTZ,
    version BIGINT NOT NULL DEFAULT 1 CHECK (version > 0),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT engagement_conversations_workspace_id_id_key UNIQUE (workspace_id, id),
    CONSTRAINT engagement_conversations_source_key_key UNIQUE (workspace_id, media_account_id, channel, source_key),
    CONSTRAINT fk_engagement_conversation_account FOREIGN KEY (workspace_id, media_account_id)
        REFERENCES media_accounts(workspace_id, id) ON DELETE RESTRICT,
    CONSTRAINT fk_engagement_conversation_content FOREIGN KEY (workspace_id, content_id)
        REFERENCES contents(workspace_id, id) ON DELETE RESTRICT,
    CONSTRAINT fk_engagement_conversation_publish_job FOREIGN KEY (workspace_id, publish_job_id)
        REFERENCES publish_jobs(workspace_id, id) ON DELETE RESTRICT,
    CONSTRAINT fk_engagement_conversation_campaign FOREIGN KEY (workspace_id, campaign_id)
        REFERENCES campaigns(workspace_id, id) ON DELETE RESTRICT,
    CONSTRAINT fk_engagement_conversation_assignee FOREIGN KEY (workspace_id, assigned_user_id)
        REFERENCES workspace_members(workspace_id, user_id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS engagement_participants (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    conversation_id TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('account', 'external', 'operator', 'unknown')),
    source_key TEXT NOT NULL,
    external_participant_id TEXT NOT NULL DEFAULT '',
    display_name TEXT NOT NULL DEFAULT '',
    avatar_url TEXT NOT NULL DEFAULT '',
    profile_url TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT engagement_participants_workspace_id_id_key UNIQUE (workspace_id, id),
    CONSTRAINT engagement_participants_source_key_key UNIQUE (workspace_id, conversation_id, source_key),
    CONSTRAINT fk_engagement_participant_conversation FOREIGN KEY (workspace_id, conversation_id)
        REFERENCES engagement_conversations(workspace_id, id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS engagement_messages (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    conversation_id TEXT NOT NULL,
    participant_id TEXT,
    parent_message_id TEXT,
    sequence BIGINT NOT NULL CHECK (sequence > 0),
    kind TEXT NOT NULL CHECK (kind IN ('comment', 'direct_message', 'reply', 'system')),
    direction TEXT NOT NULL CHECK (direction IN ('inbound', 'outbound', 'system')),
    source TEXT NOT NULL CHECK (source IN ('connector', 'manual_import', 'operator')),
    source_key TEXT NOT NULL,
    external_message_id TEXT NOT NULL DEFAULT '',
    body TEXT NOT NULL DEFAULT '',
    attachments JSONB NOT NULL DEFAULT '[]'::jsonb,
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    delivery_status TEXT NOT NULL CHECK (delivery_status IN ('received', 'draft', 'queued', 'sending', 'sent', 'delivered', 'failed', 'manual_required')),
    occurred_at TIMESTAMPTZ NOT NULL,
    observed_at TIMESTAMPTZ NOT NULL,
    sent_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT engagement_messages_workspace_id_id_key UNIQUE (workspace_id, id),
    CONSTRAINT engagement_messages_sequence_key UNIQUE (workspace_id, conversation_id, sequence),
    CONSTRAINT engagement_messages_source_key_key UNIQUE (workspace_id, conversation_id, source_key),
    CONSTRAINT fk_engagement_message_conversation FOREIGN KEY (workspace_id, conversation_id)
        REFERENCES engagement_conversations(workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT fk_engagement_message_participant FOREIGN KEY (workspace_id, participant_id)
        REFERENCES engagement_participants(workspace_id, id) ON DELETE RESTRICT,
    CONSTRAINT fk_engagement_message_parent FOREIGN KEY (workspace_id, parent_message_id)
        REFERENCES engagement_messages(workspace_id, id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS engagement_conversation_reads (
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    conversation_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    last_read_sequence BIGINT NOT NULL DEFAULT 0 CHECK (last_read_sequence >= 0),
    last_read_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, conversation_id, user_id),
    CONSTRAINT fk_engagement_read_conversation FOREIGN KEY (workspace_id, conversation_id)
        REFERENCES engagement_conversations(workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT fk_engagement_read_member FOREIGN KEY (workspace_id, user_id)
        REFERENCES workspace_members(workspace_id, user_id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS engagement_connector_checkpoints (
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    media_account_id TEXT NOT NULL,
    stream_type TEXT NOT NULL CHECK (stream_type IN ('comment_thread', 'direct_message')),
    cursor_value TEXT NOT NULL DEFAULT '',
    watermark_at TIMESTAMPTZ,
    last_success_at TIMESTAMPTZ,
    last_error_code TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 1 CHECK (version > 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, media_account_id, stream_type),
    CONSTRAINT fk_engagement_checkpoint_account FOREIGN KEY (workspace_id, media_account_id)
        REFERENCES media_accounts(workspace_id, id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS engagement_import_batches (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    requested_by_user_id TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    source_digest TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('completed', 'failed')),
    imported_count INT NOT NULL DEFAULT 0 CHECK (imported_count >= 0),
    duplicate_count INT NOT NULL DEFAULT 0 CHECK (duplicate_count >= 0),
    result_summary JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT engagement_import_batches_workspace_id_id_key UNIQUE (workspace_id, id),
    CONSTRAINT engagement_import_batches_idempotency_key UNIQUE (workspace_id, requested_by_user_id, idempotency_key),
    CONSTRAINT fk_engagement_import_member FOREIGN KEY (workspace_id, requested_by_user_id)
        REFERENCES workspace_members(workspace_id, user_id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS engagement_reply_commands (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    conversation_id TEXT NOT NULL,
    reply_to_message_id TEXT,
    outbound_message_id TEXT NOT NULL,
    requested_by_user_id TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    mode TEXT NOT NULL CHECK (mode IN ('connector', 'manual')),
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'retry_wait', 'succeeded', 'failed', 'manual_required', 'unsupported', 'canceled')),
    attempt_count INT NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
    max_attempts INT NOT NULL DEFAULT 3 CHECK (max_attempts > 0),
    next_attempt_at TIMESTAMPTZ,
    lease_owner TEXT NOT NULL DEFAULT '',
    lease_token TEXT NOT NULL DEFAULT '',
    lease_expires_at TIMESTAMPTZ,
    external_message_id TEXT NOT NULL DEFAULT '',
    result_summary JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_code TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ,
    CONSTRAINT engagement_reply_commands_workspace_id_id_key UNIQUE (workspace_id, id),
    CONSTRAINT engagement_reply_commands_idempotency_key UNIQUE (workspace_id, requested_by_user_id, idempotency_key),
    CONSTRAINT fk_engagement_reply_conversation FOREIGN KEY (workspace_id, conversation_id)
        REFERENCES engagement_conversations(workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT fk_engagement_reply_parent FOREIGN KEY (workspace_id, reply_to_message_id)
        REFERENCES engagement_messages(workspace_id, id) ON DELETE RESTRICT,
    CONSTRAINT fk_engagement_reply_outbound FOREIGN KEY (workspace_id, outbound_message_id)
        REFERENCES engagement_messages(workspace_id, id) ON DELETE RESTRICT,
    CONSTRAINT fk_engagement_reply_member FOREIGN KEY (workspace_id, requested_by_user_id)
        REFERENCES workspace_members(workspace_id, user_id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS engagement_conversation_events (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    conversation_id TEXT NOT NULL,
    actor_user_id TEXT,
    event_type TEXT NOT NULL,
    before_state JSONB NOT NULL DEFAULT '{}'::jsonb,
    after_state JSONB NOT NULL DEFAULT '{}'::jsonb,
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT fk_engagement_event_conversation FOREIGN KEY (workspace_id, conversation_id)
        REFERENCES engagement_conversations(workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT fk_engagement_event_actor FOREIGN KEY (workspace_id, actor_user_id)
        REFERENCES workspace_members(workspace_id, user_id) ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS idx_engagement_inbox_cursor ON engagement_conversations(workspace_id, last_message_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_engagement_inbox_status ON engagement_conversations(workspace_id, status, last_message_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_engagement_inbox_account_channel ON engagement_conversations(workspace_id, media_account_id, channel, last_message_at DESC);
CREATE INDEX IF NOT EXISTS idx_engagement_inbox_assignee ON engagement_conversations(workspace_id, assigned_user_id, status) WHERE assigned_user_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_engagement_inbox_tags ON engagement_conversations USING GIN(tags);
CREATE INDEX IF NOT EXISTS idx_engagement_messages_thread ON engagement_messages(workspace_id, conversation_id, sequence);
CREATE INDEX IF NOT EXISTS idx_engagement_replies_due ON engagement_reply_commands(status, next_attempt_at, created_at) WHERE status IN ('queued', 'retry_wait');
CREATE INDEX IF NOT EXISTS idx_engagement_events_thread ON engagement_conversation_events(workspace_id, conversation_id, occurred_at, id);

COMMIT;
