BEGIN;

CREATE TABLE IF NOT EXISTS matrix_alerts (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    media_account_id TEXT,
    rule_type TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('open', 'acknowledged', 'resolved')),
    severity TEXT NOT NULL CHECK (severity IN ('info', 'warning', 'critical')),
    title TEXT NOT NULL,
    message TEXT NOT NULL DEFAULT '',
    dedupe_key TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    first_observed_at TIMESTAMPTZ NOT NULL,
    last_observed_at TIMESTAMPTZ NOT NULL,
    current_cycle_started_at TIMESTAMPTZ NOT NULL,
    evaluated_at TIMESTAMPTZ NOT NULL,
    occurrence_count INT NOT NULL DEFAULT 1 CHECK (occurrence_count >= 1),
    recurrence_count INT NOT NULL DEFAULT 0 CHECK (recurrence_count >= 0),
    assignee_user_id TEXT,
    acknowledged_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    acknowledged_at TIMESTAMPTZ,
    resolved_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    resolved_at TIMESTAMPTZ,
    version BIGINT NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, dedupe_key),
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, media_account_id)
        REFERENCES media_accounts(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, assignee_user_id)
        REFERENCES workspace_members(workspace_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_matrix_alerts_workspace_inbox
    ON matrix_alerts(workspace_id, status, severity, last_observed_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_matrix_alerts_workspace_account
    ON matrix_alerts(workspace_id, media_account_id, last_observed_at DESC);
CREATE INDEX IF NOT EXISTS idx_matrix_alerts_workspace_assignee
    ON matrix_alerts(workspace_id, assignee_user_id, status, last_observed_at DESC);

CREATE TABLE IF NOT EXISTS matrix_alert_events (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    alert_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    from_status TEXT NOT NULL DEFAULT '',
    to_status TEXT NOT NULL DEFAULT '',
    actor_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, alert_id)
        REFERENCES matrix_alerts(workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_matrix_alert_events_alert_time
    ON matrix_alert_events(workspace_id, alert_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS matrix_alert_rule_states (
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    rule_type TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id TEXT NOT NULL,
    baseline_fingerprint TEXT NOT NULL DEFAULT '',
    last_fingerprint TEXT NOT NULL DEFAULT '',
    last_decision TEXT NOT NULL DEFAULT 'indeterminate'
        CHECK (last_decision IN ('active', 'inactive', 'indeterminate')),
    state_data JSONB NOT NULL DEFAULT '{}'::jsonb,
    evaluated_at TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, rule_type, resource_type, resource_id)
);

CREATE INDEX IF NOT EXISTS idx_matrix_alert_rule_states_evaluated
    ON matrix_alert_rule_states(evaluated_at, workspace_id);

COMMIT;
