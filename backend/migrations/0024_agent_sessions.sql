BEGIN;

CREATE TABLE IF NOT EXISTS agent_sessions (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    agent_key TEXT NOT NULL,
    surface TEXT NOT NULL DEFAULT '',
    entry_intent TEXT NOT NULL DEFAULT '',
    workflow_definition_key TEXT NOT NULL DEFAULT '',
    workflow_definition_version TEXT NOT NULL DEFAULT '',
    active_workflow_id TEXT NOT NULL DEFAULT '',
    current_node_key TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'completed', 'canceled', 'failed')),
    window_state TEXT NOT NULL DEFAULT 'open'
        CHECK (window_state IN ('open', 'hidden')),
    allowed_actions JSONB NOT NULL DEFAULT '[]'::jsonb,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS agent_messages (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    session_id TEXT NOT NULL REFERENCES agent_sessions(id) ON DELETE CASCADE,
    workflow_id TEXT NOT NULL DEFAULT '',
    node_id TEXT NOT NULL DEFAULT '',
    actor_type TEXT NOT NULL CHECK (actor_type IN ('user', 'ai', 'system', 'tool')),
    message_type TEXT NOT NULL CHECK (message_type IN ('text', 'prompt', 'artifact', 'action', 'validation', 'system')),
    content_text TEXT NOT NULL DEFAULT '',
    content JSONB NOT NULL DEFAULT '{}'::jsonb,
    action_type TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_agent_sessions_workspace_user
    ON agent_sessions(workspace_id, user_id, status, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_agent_sessions_workflow
    ON agent_sessions(workspace_id, active_workflow_id);
CREATE INDEX IF NOT EXISTS idx_agent_messages_session
    ON agent_messages(session_id, created_at ASC, id ASC);
CREATE INDEX IF NOT EXISTS idx_agent_messages_workflow
    ON agent_messages(workspace_id, workflow_id, created_at ASC);

ALTER TABLE campaign_workflows
    ADD COLUMN IF NOT EXISTS agent_session_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS workflow_definition_key TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS workflow_definition_version TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS source_message_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS trigger_intent TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_campaign_workflows_agent_session
    ON campaign_workflows(workspace_id, agent_session_id, updated_at DESC);

COMMIT;
