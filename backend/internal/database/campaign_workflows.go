package database

import (
	"context"
	"database/sql"
	"encoding/json"

	"geopress/backend/internal/model"
)

func (db *DB) SaveCampaignWorkflowStart(ctx context.Context, workflow model.CampaignWorkflow, node model.CampaignWorkflowNode, userAction model.CampaignWorkflowAction, aiAction *model.CampaignWorkflowAction, artifact *model.CampaignWorkflowArtifact) error {
	return db.SaveCampaignWorkflowStartWithAgent(ctx, workflow, node, userAction, aiAction, artifact, nil, nil)
}

func (db *DB) SaveCampaignWorkflowStartWithAgent(ctx context.Context, workflow model.CampaignWorkflow, node model.CampaignWorkflowNode, userAction model.CampaignWorkflowAction, aiAction *model.CampaignWorkflowAction, artifact *model.CampaignWorkflowArtifact, agentSession *model.AgentSession, agentMessages []model.AgentMessage) error {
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
	if err := saveCampaignWorkflowExec(ctx, tx, workflow); err != nil {
		return err
	}
	if err := saveCampaignWorkflowNodeExec(ctx, tx, node); err != nil {
		return err
	}
	if err := saveCampaignWorkflowActionExec(ctx, tx, userAction); err != nil {
		return err
	}
	if aiAction != nil {
		if err := saveCampaignWorkflowActionExec(ctx, tx, *aiAction); err != nil {
			return err
		}
	}
	if artifact != nil {
		if err := supersedeCampaignWorkflowArtifactsExec(ctx, tx, artifact.WorkspaceID, artifact.WorkflowID, artifact.ArtifactType); err != nil {
			return err
		}
		if err := saveCampaignWorkflowArtifactExec(ctx, tx, *artifact); err != nil {
			return err
		}
	}
	if agentSession != nil {
		if err := saveAgentSessionExec(ctx, tx, *agentSession); err != nil {
			return err
		}
	}
	for _, message := range agentMessages {
		if err := saveAgentMessageExec(ctx, tx, message); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

func (db *DB) SaveCampaignWorkflowRegeneration(ctx context.Context, workflow model.CampaignWorkflow, node model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifact model.CampaignWorkflowArtifact) error {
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
	if err := saveCampaignWorkflowExec(ctx, tx, workflow); err != nil {
		return err
	}
	if err := saveCampaignWorkflowNodeExec(ctx, tx, node); err != nil {
		return err
	}
	if err := saveCampaignWorkflowActionExec(ctx, tx, action); err != nil {
		return err
	}
	if err := supersedeCampaignWorkflowArtifactsExec(ctx, tx, artifact.WorkspaceID, artifact.WorkflowID, artifact.ArtifactType); err != nil {
		return err
	}
	if err := saveCampaignWorkflowArtifactExec(ctx, tx, artifact); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

func (db *DB) SaveCampaignWorkflowConfirmation(ctx context.Context, workflow model.CampaignWorkflow, node model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifact model.CampaignWorkflowArtifact) error {
	return db.SaveCampaignWorkflowRegeneration(ctx, workflow, node, action, artifact)
}

func (db *DB) SaveCampaignWorkflowState(ctx context.Context, workflow model.CampaignWorkflow, node model.CampaignWorkflowNode) error {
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
	if err := saveCampaignWorkflowExec(ctx, tx, workflow); err != nil {
		return err
	}
	if err := saveCampaignWorkflowNodeExec(ctx, tx, node); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) SaveCampaignWorkflowKnowledgeContextContinuation(ctx context.Context, workflow model.CampaignWorkflow, completedNode model.CampaignWorkflowNode, nextNode model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifact model.CampaignWorkflowArtifact) error {
	return db.SaveCampaignWorkflowNodeContinuation(ctx, workflow, completedNode, nextNode, action, artifact)
}

func (db *DB) SaveCampaignWorkflowNodeContinuation(ctx context.Context, workflow model.CampaignWorkflow, completedNode model.CampaignWorkflowNode, nextNode model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifact model.CampaignWorkflowArtifact) error {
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
	if err := saveCampaignWorkflowExec(ctx, tx, workflow); err != nil {
		return err
	}
	if err := saveCampaignWorkflowNodeExec(ctx, tx, completedNode); err != nil {
		return err
	}
	if err := saveCampaignWorkflowNodeExec(ctx, tx, nextNode); err != nil {
		return err
	}
	if err := saveCampaignWorkflowActionExec(ctx, tx, action); err != nil {
		return err
	}
	if err := saveCampaignWorkflowArtifactExec(ctx, tx, artifact); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) SaveCampaignWorkflowTerminalContinuation(ctx context.Context, workflow model.CampaignWorkflow, completedNode model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifact model.CampaignWorkflowArtifact) error {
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
	if err := saveCampaignWorkflowExec(ctx, tx, workflow); err != nil {
		return err
	}
	if err := saveCampaignWorkflowNodeExec(ctx, tx, completedNode); err != nil {
		return err
	}
	if err := saveCampaignWorkflowActionExec(ctx, tx, action); err != nil {
		return err
	}
	if err := saveCampaignWorkflowArtifactExec(ctx, tx, artifact); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) SaveCampaignWorkflowContentMaterialization(ctx context.Context, workflow model.CampaignWorkflow, completedNode model.CampaignWorkflowNode, nextNode *model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifact model.CampaignWorkflowArtifact, campaign model.Campaign, topics []model.CampaignTopic, items []model.CampaignCalendarItem, agentSession *model.AgentSession, agentMessages []model.AgentMessage) error {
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
	if err := saveCampaignExec(ctx, tx, campaign); err != nil {
		return err
	}
	for _, topic := range topics {
		if err := saveCampaignTopicTx(ctx, tx, topic); err != nil {
			return err
		}
	}
	for _, item := range items {
		if err := saveCampaignCalendarItemTx(ctx, tx, item); err != nil {
			return err
		}
	}
	if err := saveCampaignWorkflowExec(ctx, tx, workflow); err != nil {
		return err
	}
	if err := saveCampaignWorkflowNodeExec(ctx, tx, completedNode); err != nil {
		return err
	}
	if nextNode != nil {
		if err := saveCampaignWorkflowNodeExec(ctx, tx, *nextNode); err != nil {
			return err
		}
	}
	if err := saveCampaignWorkflowActionExec(ctx, tx, action); err != nil {
		return err
	}
	if err := saveCampaignWorkflowArtifactExec(ctx, tx, artifact); err != nil {
		return err
	}
	if agentSession != nil {
		if err := saveAgentSessionExec(ctx, tx, *agentSession); err != nil {
			return err
		}
	}
	for _, message := range agentMessages {
		if err := saveAgentMessageExec(ctx, tx, message); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (db *DB) SaveCampaignWorkflowContentGenerationConfirmation(ctx context.Context, workflow model.CampaignWorkflow, completedNode model.CampaignWorkflowNode, nextNode model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifact model.CampaignWorkflowArtifact, items []model.CampaignCalendarItem, agentSession *model.AgentSession, agentMessages []model.AgentMessage) error {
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
	for _, item := range items {
		if err := saveCampaignCalendarItemTx(ctx, tx, item); err != nil {
			return err
		}
	}
	if err := saveCampaignWorkflowExec(ctx, tx, workflow); err != nil {
		return err
	}
	if err := saveCampaignWorkflowNodeExec(ctx, tx, completedNode); err != nil {
		return err
	}
	if err := saveCampaignWorkflowNodeExec(ctx, tx, nextNode); err != nil {
		return err
	}
	if err := saveCampaignWorkflowActionExec(ctx, tx, action); err != nil {
		return err
	}
	if err := saveCampaignWorkflowArtifactExec(ctx, tx, artifact); err != nil {
		return err
	}
	if agentSession != nil {
		if err := saveAgentSessionExec(ctx, tx, *agentSession); err != nil {
			return err
		}
	}
	for _, message := range agentMessages {
		if err := saveAgentMessageExec(ctx, tx, message); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (db *DB) SaveCampaignWorkflowPublishMaterialization(ctx context.Context, workflow model.CampaignWorkflow, completedNode model.CampaignWorkflowNode, action model.CampaignWorkflowAction, artifacts []model.CampaignWorkflowArtifact, schedules []model.PublishSchedule, jobs []model.PublishJob, items []model.CampaignCalendarItem, agentSession *model.AgentSession, agentMessages []model.AgentMessage) error {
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
	for _, schedule := range schedules {
		if err := savePublishScheduleTx(ctx, tx, schedule); err != nil {
			return err
		}
	}
	for _, job := range jobs {
		if err := savePublishJobTx(ctx, tx, job); err != nil {
			return err
		}
	}
	for _, item := range items {
		if err := saveCampaignCalendarItemTx(ctx, tx, item); err != nil {
			return err
		}
	}
	if err := saveCampaignWorkflowExec(ctx, tx, workflow); err != nil {
		return err
	}
	if err := saveCampaignWorkflowNodeExec(ctx, tx, completedNode); err != nil {
		return err
	}
	if err := saveCampaignWorkflowActionExec(ctx, tx, action); err != nil {
		return err
	}
	for _, artifact := range artifacts {
		if err := saveCampaignWorkflowArtifactExec(ctx, tx, artifact); err != nil {
			return err
		}
	}
	if agentSession != nil {
		if err := saveAgentSessionExec(ctx, tx, *agentSession); err != nil {
			return err
		}
	}
	for _, message := range agentMessages {
		if err := saveAgentMessageExec(ctx, tx, message); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (db *DB) SaveCampaignWorkflowDiscard(ctx context.Context, workflow model.CampaignWorkflow, node model.CampaignWorkflowNode, action model.CampaignWorkflowAction) error {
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
	if err := saveCampaignWorkflowExec(ctx, tx, workflow); err != nil {
		return err
	}
	if err := saveCampaignWorkflowNodeExec(ctx, tx, node); err != nil {
		return err
	}
	if err := saveCampaignWorkflowActionExec(ctx, tx, action); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

func (db *DB) SaveCampaignWorkflowAction(ctx context.Context, action model.CampaignWorkflowAction) error {
	if db == nil || db.conn == nil {
		return nil
	}
	return saveCampaignWorkflowActionExec(ctx, db.conn, action)
}

func saveCampaignWorkflowExec(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, item model.CampaignWorkflow) error {
	brief, err := json.Marshal(item.Brief)
	if err != nil {
		return err
	}
	contextSnapshot, err := json.Marshal(defaultJSONMap(item.ContextSnapshot))
	if err != nil {
		return err
	}
	metadata, err := json.Marshal(defaultJSONMap(item.Metadata))
	if err != nil {
		return err
	}
	_, err = exec.ExecContext(ctx, `
		INSERT INTO campaign_workflows (
			id, workspace_id, user_id, campaign_id, title, objective,
			agent_session_id, workflow_definition_key, workflow_definition_version, source_message_id, trigger_intent,
			automation_mode, approval_policy, status, current_node_key,
			brief, context_snapshot, metadata, created_at, updated_at
		)
		VALUES ($1, $2, nullif($3, ''), nullif($4, ''), $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16::jsonb, $17::jsonb, $18::jsonb, $19, $20)
		ON CONFLICT (id) DO UPDATE SET
			campaign_id = EXCLUDED.campaign_id,
			agent_session_id = EXCLUDED.agent_session_id,
			workflow_definition_key = EXCLUDED.workflow_definition_key,
			workflow_definition_version = EXCLUDED.workflow_definition_version,
			source_message_id = EXCLUDED.source_message_id,
			trigger_intent = EXCLUDED.trigger_intent,
			title = EXCLUDED.title,
			objective = EXCLUDED.objective,
			automation_mode = EXCLUDED.automation_mode,
			approval_policy = EXCLUDED.approval_policy,
			status = EXCLUDED.status,
			current_node_key = EXCLUDED.current_node_key,
			brief = EXCLUDED.brief,
			context_snapshot = EXCLUDED.context_snapshot,
			metadata = EXCLUDED.metadata,
			updated_at = EXCLUDED.updated_at
	`, item.ID, item.WorkspaceID, item.UserID, item.CampaignID, item.Title, item.Objective,
		item.AgentSessionID, item.WorkflowDefinitionKey, item.WorkflowDefinitionVersion, item.SourceMessageID, item.TriggerIntent,
		item.AutomationMode, item.ApprovalPolicy, item.Status, item.CurrentNodeKey,
		string(brief), string(contextSnapshot), string(metadata), item.CreatedAt, item.UpdatedAt)
	return err
}

func saveCampaignWorkflowNodeExec(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, item model.CampaignWorkflowNode) error {
	input, err := json.Marshal(defaultJSONMap(item.Input))
	if err != nil {
		return err
	}
	output, err := json.Marshal(defaultJSONMap(item.Output))
	if err != nil {
		return err
	}
	_, err = exec.ExecContext(ctx, `
		INSERT INTO campaign_workflow_nodes (
			id, workspace_id, workflow_id, node_key, node_type, title, status,
			input, output, error_message, requires_user_action,
			started_at, completed_at, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9::jsonb, $10, $11, $12, $13, $14, $15)
		ON CONFLICT (id) DO UPDATE SET
			title = EXCLUDED.title,
			status = EXCLUDED.status,
			input = EXCLUDED.input,
			output = EXCLUDED.output,
			error_message = EXCLUDED.error_message,
			requires_user_action = EXCLUDED.requires_user_action,
			started_at = EXCLUDED.started_at,
			completed_at = EXCLUDED.completed_at,
			updated_at = EXCLUDED.updated_at
	`, item.ID, item.WorkspaceID, item.WorkflowID, item.NodeKey, item.NodeType, item.Title, item.Status,
		string(input), string(output), item.ErrorMessage, item.RequiresUserAction,
		timePtrSQLValue(item.StartedAt), timePtrSQLValue(item.CompletedAt), item.CreatedAt, item.UpdatedAt)
	return err
}

func saveCampaignWorkflowActionExec(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, item model.CampaignWorkflowAction) error {
	input, err := json.Marshal(defaultJSONMap(item.Input))
	if err != nil {
		return err
	}
	output, err := json.Marshal(defaultJSONMap(item.Output))
	if err != nil {
		return err
	}
	_, err = exec.ExecContext(ctx, `
		INSERT INTO campaign_workflow_actions (
			id, workspace_id, workflow_id, node_id, actor_type, actor_user_id,
			action_type, input, output, target_type, target_id, generation_request_id, created_at
		)
		VALUES ($1, $2, $3, $4, $5, nullif($6, ''), $7, $8::jsonb, $9::jsonb, $10, $11, $12, $13)
		ON CONFLICT (id) DO NOTHING
	`, item.ID, item.WorkspaceID, item.WorkflowID, item.NodeID, item.ActorType, item.ActorUserID,
		item.ActionType, string(input), string(output), item.TargetType, item.TargetID, item.GenerationRequestID, item.CreatedAt)
	return err
}

func saveCampaignWorkflowArtifactExec(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, item model.CampaignWorkflowArtifact) error {
	content, err := json.Marshal(defaultJSONMap(item.Content))
	if err != nil {
		return err
	}
	_, err = exec.ExecContext(ctx, `
		INSERT INTO campaign_workflow_artifacts (
			id, workspace_id, workflow_id, node_id, artifact_type, version, status,
			content, source_action_id, generation_request_id, created_by_type, created_by_user_id, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, nullif($9, ''), $10, $11, nullif($12, ''), $13)
		ON CONFLICT (id) DO UPDATE SET
			status = EXCLUDED.status,
			content = EXCLUDED.content
	`, item.ID, item.WorkspaceID, item.WorkflowID, item.NodeID, item.ArtifactType, item.Version, item.Status,
		string(content), item.SourceActionID, item.GenerationRequestID, item.CreatedByType, item.CreatedByUserID, item.CreatedAt)
	return err
}

func supersedeCampaignWorkflowArtifactsExec(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, workspaceID string, workflowID string, artifactType string) error {
	_, err := exec.ExecContext(ctx, `
		UPDATE campaign_workflow_artifacts
		SET status = 'superseded'
		WHERE workspace_id = $1
		  AND workflow_id = $2
		  AND artifact_type = $3
		  AND status = 'active'
	`, workspaceID, workflowID, artifactType)
	return err
}
