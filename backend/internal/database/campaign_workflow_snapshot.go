package database

import (
	"context"
	"database/sql"
	"encoding/json"

	"geopress/backend/internal/model"
)

func (db *DB) loadCampaignWorkflows(ctx context.Context) ([]model.CampaignWorkflow, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id, workspace_id, COALESCE(user_id, ''), COALESCE(campaign_id, ''),
			agent_session_id, workflow_definition_key, workflow_definition_version, source_message_id, trigger_intent,
			title, objective, automation_mode, approval_policy, status, current_node_key,
			brief::text, context_snapshot::text, metadata::text, created_at, updated_at
		FROM campaign_workflows
		ORDER BY updated_at DESC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.CampaignWorkflow{}
	for rows.Next() {
		var item model.CampaignWorkflow
		var status string
		var brief string
		var contextSnapshot string
		var metadata string
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.UserID,
			&item.CampaignID,
			&item.AgentSessionID,
			&item.WorkflowDefinitionKey,
			&item.WorkflowDefinitionVersion,
			&item.SourceMessageID,
			&item.TriggerIntent,
			&item.Title,
			&item.Objective,
			&item.AutomationMode,
			&item.ApprovalPolicy,
			&status,
			&item.CurrentNodeKey,
			&brief,
			&contextSnapshot,
			&metadata,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		item.Status = model.CampaignWorkflowStatus(status)
		item.Brief = decodeCampaignGoalBrief(brief)
		item.ContextSnapshot = decodeJSONMap(contextSnapshot)
		item.Metadata = decodeJSONMap(metadata)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) loadCampaignWorkflowNodes(ctx context.Context) ([]model.CampaignWorkflowNode, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id, workspace_id, workflow_id, node_key, node_type, title, status,
			input::text, output::text, error_message, requires_user_action,
			started_at, completed_at, created_at, updated_at
		FROM campaign_workflow_nodes
		ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.CampaignWorkflowNode{}
	for rows.Next() {
		var item model.CampaignWorkflowNode
		var status string
		var input string
		var output string
		var startedAt sql.NullTime
		var completedAt sql.NullTime
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.WorkflowID,
			&item.NodeKey,
			&item.NodeType,
			&item.Title,
			&status,
			&input,
			&output,
			&item.ErrorMessage,
			&item.RequiresUserAction,
			&startedAt,
			&completedAt,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		item.Status = model.CampaignWorkflowNodeStatus(status)
		item.Input = decodeJSONMap(input)
		item.Output = decodeJSONMap(output)
		if startedAt.Valid {
			item.StartedAt = &startedAt.Time
		}
		if completedAt.Valid {
			item.CompletedAt = &completedAt.Time
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) loadCampaignWorkflowActions(ctx context.Context) ([]model.CampaignWorkflowAction, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id, workspace_id, workflow_id, node_id, actor_type, COALESCE(actor_user_id, ''),
			action_type, input::text, output::text, target_type, target_id, generation_request_id, created_at
		FROM campaign_workflow_actions
		ORDER BY created_at DESC, id ASC
		LIMIT 1000
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.CampaignWorkflowAction{}
	for rows.Next() {
		var item model.CampaignWorkflowAction
		var actorType string
		var input string
		var output string
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.WorkflowID,
			&item.NodeID,
			&actorType,
			&item.ActorUserID,
			&item.ActionType,
			&input,
			&output,
			&item.TargetType,
			&item.TargetID,
			&item.GenerationRequestID,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.ActorType = model.CampaignWorkflowActorType(actorType)
		item.Input = decodeJSONMap(input)
		item.Output = decodeJSONMap(output)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) loadCampaignWorkflowArtifacts(ctx context.Context) ([]model.CampaignWorkflowArtifact, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id, workspace_id, workflow_id, node_id, artifact_type, version, status,
			content::text, COALESCE(source_action_id, ''), generation_request_id,
			created_by_type, COALESCE(created_by_user_id, ''), created_at
		FROM campaign_workflow_artifacts
		ORDER BY created_at DESC, id ASC
		LIMIT 1000
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.CampaignWorkflowArtifact{}
	for rows.Next() {
		var item model.CampaignWorkflowArtifact
		var status string
		var content string
		var createdByType string
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.WorkflowID,
			&item.NodeID,
			&item.ArtifactType,
			&item.Version,
			&status,
			&content,
			&item.SourceActionID,
			&item.GenerationRequestID,
			&createdByType,
			&item.CreatedByUserID,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.Status = model.CampaignWorkflowArtifactStatus(status)
		item.Content = decodeJSONMap(content)
		item.CreatedByType = model.CampaignWorkflowActorType(createdByType)
		items = append(items, item)
	}
	return items, rows.Err()
}

func decodeCampaignGoalBrief(value string) model.CampaignGoalBrief {
	var result model.CampaignGoalBrief
	if err := json.Unmarshal([]byte(value), &result); err == nil {
		if result.TargetAudiences == nil {
			result.TargetAudiences = []string{}
		}
		if result.Products == nil {
			result.Products = []string{}
		}
		if result.SuccessMetrics == nil {
			result.SuccessMetrics = []string{}
		}
		return result
	}
	return model.CampaignGoalBrief{
		TargetAudiences: []string{},
		Products:        []string{},
		SuccessMetrics:  []string{},
	}
}
