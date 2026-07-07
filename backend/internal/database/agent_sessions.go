package database

import (
	"context"
	"database/sql"
	"encoding/json"

	"geopress/backend/internal/model"
)

func (db *DB) SaveAgentSessionWithMessages(ctx context.Context, session model.AgentSession, messages ...model.AgentMessage) error {
	if db == nil || db.conn == nil {
		return nil
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()
	if err := saveAgentSessionExec(ctx, tx, session); err != nil {
		return err
	}
	for _, message := range messages {
		if err := saveAgentMessageExec(ctx, tx, message); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (db *DB) SaveAgentSession(ctx context.Context, session model.AgentSession) error {
	if db == nil || db.conn == nil {
		return nil
	}
	return saveAgentSessionExec(ctx, db.conn, session)
}

func (db *DB) SaveAgentMessage(ctx context.Context, message model.AgentMessage) error {
	if db == nil || db.conn == nil {
		return nil
	}
	return saveAgentMessageExec(ctx, db.conn, message)
}

func saveAgentSessionExec(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, item model.AgentSession) error {
	allowedActions, err := json.Marshal(defaultJSONStringSlice(item.AllowedActions))
	if err != nil {
		return err
	}
	metadata, err := json.Marshal(defaultJSONMap(item.Metadata))
	if err != nil {
		return err
	}
	_, err = exec.ExecContext(ctx, `
		INSERT INTO agent_sessions (
			id, workspace_id, user_id, agent_key, surface, entry_intent,
			workflow_definition_key, workflow_definition_version,
			active_workflow_id, current_node_key, status, window_state,
			allowed_actions, metadata, created_at, updated_at
		)
		VALUES ($1, $2, nullif($3, ''), $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::jsonb, $14::jsonb, $15, $16)
		ON CONFLICT (id) DO UPDATE SET
			active_workflow_id = EXCLUDED.active_workflow_id,
			current_node_key = EXCLUDED.current_node_key,
			status = EXCLUDED.status,
			window_state = EXCLUDED.window_state,
			allowed_actions = EXCLUDED.allowed_actions,
			metadata = EXCLUDED.metadata,
			updated_at = EXCLUDED.updated_at
	`, item.ID, item.WorkspaceID, item.UserID, item.AgentKey, item.Surface, item.EntryIntent,
		item.WorkflowDefinitionKey, item.WorkflowDefinitionVersion, item.ActiveWorkflowID, item.CurrentNodeKey,
		item.Status, item.WindowState, string(allowedActions), string(metadata), item.CreatedAt, item.UpdatedAt)
	return err
}

func saveAgentMessageExec(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, item model.AgentMessage) error {
	content, err := json.Marshal(defaultJSONMap(item.Content))
	if err != nil {
		return err
	}
	_, err = exec.ExecContext(ctx, `
		INSERT INTO agent_messages (
			id, workspace_id, session_id, workflow_id, node_id, actor_type,
			message_type, content_text, content, action_type, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10, $11)
		ON CONFLICT (id) DO NOTHING
	`, item.ID, item.WorkspaceID, item.SessionID, item.WorkflowID, item.NodeID, item.ActorType,
		item.MessageType, item.ContentText, string(content), item.ActionType, item.CreatedAt)
	return err
}

func defaultJSONStringSlice(value []string) []string {
	if value == nil {
		return []string{}
	}
	return value
}
