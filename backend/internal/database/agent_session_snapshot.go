package database

import (
	"context"
	"encoding/json"

	"geopress/backend/internal/model"
)

func (db *DB) loadAgentSessions(ctx context.Context) ([]model.AgentSession, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id, workspace_id, COALESCE(user_id, ''), agent_key, surface, entry_intent,
			workflow_definition_key, workflow_definition_version,
			active_workflow_id, current_node_key, status, window_state,
			allowed_actions::text, metadata::text, created_at, updated_at
		FROM agent_sessions
		ORDER BY updated_at DESC, id ASC
		LIMIT 500
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.AgentSession{}
	for rows.Next() {
		var item model.AgentSession
		var status string
		var windowState string
		var allowedActions string
		var metadata string
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.UserID,
			&item.AgentKey,
			&item.Surface,
			&item.EntryIntent,
			&item.WorkflowDefinitionKey,
			&item.WorkflowDefinitionVersion,
			&item.ActiveWorkflowID,
			&item.CurrentNodeKey,
			&status,
			&windowState,
			&allowedActions,
			&metadata,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		item.Status = model.AgentSessionStatus(status)
		item.WindowState = model.AgentSessionWindowState(windowState)
		item.AllowedActions = decodeJSONStringSlice(allowedActions)
		item.Metadata = decodeJSONMap(metadata)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) loadAgentMessages(ctx context.Context) ([]model.AgentMessage, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id, workspace_id, session_id, workflow_id, node_id, actor_type,
			message_type, content_text, content::text, action_type, created_at
		FROM agent_messages
		ORDER BY created_at ASC, id ASC
		LIMIT 2000
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.AgentMessage{}
	for rows.Next() {
		var item model.AgentMessage
		var actorType string
		var messageType string
		var content string
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.SessionID,
			&item.WorkflowID,
			&item.NodeID,
			&actorType,
			&messageType,
			&item.ContentText,
			&content,
			&item.ActionType,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.ActorType = model.AgentMessageActorType(actorType)
		item.MessageType = model.AgentMessageType(messageType)
		item.Content = decodeJSONMap(content)
		items = append(items, item)
	}
	return items, rows.Err()
}

func decodeJSONStringSlice(value string) []string {
	var result []string
	if err := json.Unmarshal([]byte(value), &result); err == nil && result != nil {
		return result
	}
	return []string{}
}
