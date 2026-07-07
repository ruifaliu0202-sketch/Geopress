BEGIN;

CREATE TABLE IF NOT EXISTS campaign_workflows (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    campaign_id TEXT REFERENCES campaigns(id) ON DELETE SET NULL,
    title TEXT NOT NULL DEFAULT '',
    objective TEXT NOT NULL DEFAULT '',
    automation_mode TEXT NOT NULL DEFAULT 'semi_auto',
    approval_policy TEXT NOT NULL DEFAULT 'review_before_publish',
    status TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'running', 'waiting_user', 'completed', 'failed', 'canceled', 'paused')),
    current_node_key TEXT NOT NULL DEFAULT '',
    brief JSONB NOT NULL DEFAULT '{}'::jsonb,
    context_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS campaign_workflow_nodes (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    workflow_id TEXT NOT NULL REFERENCES campaign_workflows(id) ON DELETE CASCADE,
    node_key TEXT NOT NULL,
    node_type TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'running', 'waiting_user', 'completed', 'failed', 'skipped', 'canceled')),
    input JSONB NOT NULL DEFAULT '{}'::jsonb,
    output JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_message TEXT NOT NULL DEFAULT '',
    requires_user_action BOOLEAN NOT NULL DEFAULT FALSE,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workflow_id, node_key)
);

CREATE TABLE IF NOT EXISTS campaign_workflow_actions (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    workflow_id TEXT NOT NULL REFERENCES campaign_workflows(id) ON DELETE CASCADE,
    node_id TEXT NOT NULL REFERENCES campaign_workflow_nodes(id) ON DELETE CASCADE,
    actor_type TEXT NOT NULL CHECK (actor_type IN ('user', 'ai', 'system')),
    actor_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    action_type TEXT NOT NULL,
    input JSONB NOT NULL DEFAULT '{}'::jsonb,
    output JSONB NOT NULL DEFAULT '{}'::jsonb,
    target_type TEXT NOT NULL DEFAULT '',
    target_id TEXT NOT NULL DEFAULT '',
    generation_request_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS campaign_workflow_artifacts (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    workflow_id TEXT NOT NULL REFERENCES campaign_workflows(id) ON DELETE CASCADE,
    node_id TEXT NOT NULL REFERENCES campaign_workflow_nodes(id) ON DELETE CASCADE,
    artifact_type TEXT NOT NULL,
    version INT NOT NULL,
    status TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'active', 'accepted', 'rejected', 'superseded')),
    content JSONB NOT NULL DEFAULT '{}'::jsonb,
    source_action_id TEXT REFERENCES campaign_workflow_actions(id) ON DELETE SET NULL,
    generation_request_id TEXT NOT NULL DEFAULT '',
    created_by_type TEXT NOT NULL CHECK (created_by_type IN ('user', 'ai', 'system')),
    created_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workflow_id, artifact_type, version)
);

CREATE INDEX IF NOT EXISTS idx_campaign_workflows_workspace_status
    ON campaign_workflows(workspace_id, status, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_campaign_workflow_nodes_workflow
    ON campaign_workflow_nodes(workflow_id, status, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_campaign_workflow_actions_workflow
    ON campaign_workflow_actions(workflow_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_campaign_workflow_actions_generation
    ON campaign_workflow_actions(generation_request_id);
CREATE INDEX IF NOT EXISTS idx_campaign_workflow_artifacts_workflow
    ON campaign_workflow_artifacts(workflow_id, artifact_type, version DESC);
CREATE INDEX IF NOT EXISTS idx_campaign_workflow_artifacts_generation
    ON campaign_workflow_artifacts(generation_request_id);

COMMIT;
