package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/http/middleware"
	"geopress/backend/internal/model"

	"github.com/gin-gonic/gin"
)

const (
	campaignWorkflowNodeGoalBrief              = "goal_brief"
	campaignWorkflowNodeKnowledgeContext       = "knowledge_context_selection"
	campaignWorkflowNodeAccountResource        = "account_resource_selection"
	campaignWorkflowNodeContentPlan            = "content_plan"
	campaignWorkflowNodeContentMaterialization = "content_materialization"
	campaignWorkflowNodeContentGeneration      = "content_generation"
	campaignWorkflowNodePublishPlan            = "publish_plan"
	campaignWorkflowNodePublishMaterialization = "publish_materialization"

	campaignWorkflowActionUserGoalInput              = "user_goal_input"
	campaignWorkflowActionBriefGenerated             = "brief_generated"
	campaignWorkflowActionBriefRegenerate            = "brief_regenerate"
	campaignWorkflowActionBriefConfirm               = "brief_confirm"
	campaignWorkflowActionKnowledgeContextGenerated  = "knowledge_context_generated"
	campaignWorkflowActionKnowledgeContextContinue   = "knowledge_context_continue"
	campaignWorkflowActionAccountResourceGenerated   = "account_resource_generated"
	campaignWorkflowActionAccountResourceContinue    = "account_resource_continue"
	campaignWorkflowActionContentPlanGenerated       = "content_plan_generated"
	campaignWorkflowActionContentPlanContinue        = "content_plan_continue"
	campaignWorkflowActionContentMaterialized        = "content_materialized"
	campaignWorkflowActionContentGenerationGenerated = "content_generation_generated"
	campaignWorkflowActionContentGenerationConfirm   = "content_generation_confirm"
	campaignWorkflowActionPublishPlanGenerated       = "publish_plan_generated"
	campaignWorkflowActionPublishPlanConfirm         = "publish_plan_confirm"
	campaignWorkflowActionDiscard                    = "discard"

	campaignWorkflowArtifactGoalBrief              = "campaign_goal_brief"
	campaignWorkflowArtifactKnowledgeContext       = "campaign_knowledge_context"
	campaignWorkflowArtifactAccountResource        = "campaign_account_resource"
	campaignWorkflowArtifactContentPlan            = "campaign_content_plan"
	campaignWorkflowArtifactContentMaterialization = "campaign_content_materialization"
	campaignWorkflowArtifactContentGeneration      = "campaign_content_generation"
	campaignWorkflowArtifactPublishPlan            = "campaign_publish_plan"
	campaignWorkflowArtifactPublishMaterialization = "campaign_publish_materialization"
)

type createCampaignGoalBriefWorkflowRequest struct {
	GoalInput      string         `json:"goalInput"`
	AutomationMode string         `json:"automationMode"`
	ApprovalPolicy string         `json:"approvalPolicy"`
	AgentSessionID string         `json:"agentSessionId"`
	Metadata       map[string]any `json:"metadata"`
}

type regenerateCampaignGoalBriefRequest struct {
	Instruction    string         `json:"instruction"`
	AgentSessionID string         `json:"agentSessionId"`
	Metadata       map[string]any `json:"metadata"`
}

type confirmCampaignGoalBriefRequest struct {
	Brief          model.CampaignGoalBrief `json:"brief"`
	AgentSessionID string                  `json:"agentSessionId"`
	Metadata       map[string]any          `json:"metadata"`
}

type createCampaignKnowledgeContextRequest struct {
	AgentSessionID string         `json:"agentSessionId"`
	Metadata       map[string]any `json:"metadata"`
}

type continueCampaignKnowledgeContextRequest struct {
	AgentSessionID string         `json:"agentSessionId"`
	Metadata       map[string]any `json:"metadata"`
}

type createCampaignAccountResourceRequest struct {
	AgentSessionID string         `json:"agentSessionId"`
	Metadata       map[string]any `json:"metadata"`
}

type continueCampaignAccountResourceRequest struct {
	SelectedAccountIDs []string       `json:"selectedAccountIds"`
	AgentSessionID     string         `json:"agentSessionId"`
	Metadata           map[string]any `json:"metadata"`
}

type createCampaignContentPlanRequest struct {
	AgentSessionID string         `json:"agentSessionId"`
	Metadata       map[string]any `json:"metadata"`
}

type continueCampaignContentPlanRequest struct {
	AgentSessionID string         `json:"agentSessionId"`
	Metadata       map[string]any `json:"metadata"`
}

type materializeCampaignContentRequest struct {
	AgentSessionID string         `json:"agentSessionId"`
	Metadata       map[string]any `json:"metadata"`
}

type createCampaignContentGenerationRequest struct {
	KnowledgeBaseIDs      []string       `json:"knowledgeBaseIds"`
	SkillPackageVersionID string         `json:"skillPackageVersionId"`
	AgentSessionID        string         `json:"agentSessionId"`
	Metadata              map[string]any `json:"metadata"`
}

type confirmCampaignContentGenerationRequest struct {
	AgentSessionID string         `json:"agentSessionId"`
	Metadata       map[string]any `json:"metadata"`
}

type createCampaignPublishPlanRequest struct {
	AgentSessionID string         `json:"agentSessionId"`
	Metadata       map[string]any `json:"metadata"`
}

type confirmCampaignPublishPlanRequest struct {
	AgentSessionID string         `json:"agentSessionId"`
	Metadata       map[string]any `json:"metadata"`
}

type campaignKnowledgeScanAssessment struct {
	Status            string   `json:"status"`
	Confidence        float64  `json:"confidence"`
	RecommendedAction string   `json:"recommendedAction"`
	Reasons           []string `json:"reasons"`
	Blocking          bool     `json:"blocking"`
}

type campaignKnowledgeContextWorkflowResponse struct {
	Workflow                    model.CampaignWorkflow               `json:"workflow"`
	Node                        model.CampaignWorkflowNode           `json:"node"`
	Action                      model.CampaignWorkflowAction         `json:"action"`
	Artifact                    model.CampaignWorkflowArtifact       `json:"artifact"`
	Plan                        ai.CampaignKnowledgeRetrievalPlan    `json:"plan"`
	Candidates                  []ai.CampaignKnowledgeCandidate      `json:"candidates"`
	ScanAssessment              campaignKnowledgeScanAssessment      `json:"scanAssessment"`
	Recommendations             []ai.CampaignKnowledgeRecommendation `json:"recommendations"`
	RecommendedKnowledgeBaseIDs []string                             `json:"recommendedKnowledgeBaseIds"`
	Summary                     string                               `json:"summary"`
	Warnings                    []string                             `json:"warnings"`
	AgentSession                *model.AgentSession                  `json:"agentSession,omitempty"`
	AgentMessages               []model.AgentMessage                 `json:"agentMessages,omitempty"`
}

type campaignAccountResourceWorkflowResponse struct {
	Workflow              model.CampaignWorkflow             `json:"workflow"`
	Node                  model.CampaignWorkflowNode         `json:"node"`
	Action                model.CampaignWorkflowAction       `json:"action"`
	Artifact              model.CampaignWorkflowArtifact     `json:"artifact"`
	AvailableAccounts     []campaignAccountResourceCandidate `json:"availableAccounts"`
	RecommendedAccountIDs []string                           `json:"recommendedAccountIds"`
	BlockedAccounts       []campaignAccountResourceCandidate `json:"blockedAccounts"`
	Readiness             campaignAccountReadinessAssessment `json:"readiness"`
	Summary               string                             `json:"summary"`
	Warnings              []string                           `json:"warnings"`
	AgentSession          *model.AgentSession                `json:"agentSession,omitempty"`
	AgentMessages         []model.AgentMessage               `json:"agentMessages,omitempty"`
}

type campaignContentPlanWorkflowResponse struct {
	Workflow      model.CampaignWorkflow         `json:"workflow"`
	Node          model.CampaignWorkflowNode     `json:"node"`
	Action        model.CampaignWorkflowAction   `json:"action"`
	Artifact      model.CampaignWorkflowArtifact `json:"artifact"`
	Plan          ai.CampaignContentPlan         `json:"plan"`
	Summary       string                         `json:"summary"`
	Warnings      []string                       `json:"warnings"`
	AgentSession  *model.AgentSession            `json:"agentSession,omitempty"`
	AgentMessages []model.AgentMessage           `json:"agentMessages,omitempty"`
}

type campaignContentMaterializationWorkflowResponse struct {
	Workflow      model.CampaignWorkflow                 `json:"workflow"`
	Node          model.CampaignWorkflowNode             `json:"node"`
	Action        model.CampaignWorkflowAction           `json:"action"`
	Artifact      model.CampaignWorkflowArtifact         `json:"artifact"`
	Campaign      model.Campaign                         `json:"campaign"`
	Result        model.CampaignPlanConfirmationResponse `json:"result"`
	Summary       string                                 `json:"summary"`
	Warnings      []string                               `json:"warnings"`
	AgentSession  *model.AgentSession                    `json:"agentSession,omitempty"`
	AgentMessages []model.AgentMessage                   `json:"agentMessages,omitempty"`
}

type campaignGeneratedContentItem struct {
	CalendarItem model.CampaignCalendarItem `json:"calendarItem"`
	Content      model.Content              `json:"content"`
	Trace        ai.GenerationTrace         `json:"trace"`
}

type campaignContentGenerationWorkflowResponse struct {
	Workflow          model.CampaignWorkflow         `json:"workflow"`
	Node              model.CampaignWorkflowNode     `json:"node"`
	Action            model.CampaignWorkflowAction   `json:"action"`
	Artifact          model.CampaignWorkflowArtifact `json:"artifact"`
	GeneratedItems    []campaignGeneratedContentItem `json:"generatedItems"`
	CalendarItemCount int                            `json:"calendarItemCount"`
	Summary           string                         `json:"summary"`
	Warnings          []string                       `json:"warnings"`
	AgentSession      *model.AgentSession            `json:"agentSession,omitempty"`
	AgentMessages     []model.AgentMessage           `json:"agentMessages,omitempty"`
}

type campaignPublishPlanDraftItem struct {
	CalendarItemID string                         `json:"calendarItemId"`
	ContentID      string                         `json:"contentId"`
	MediaAccountID string                         `json:"mediaAccountId"`
	Channel        string                         `json:"channel"`
	Title          string                         `json:"title"`
	Frequency      model.PublishScheduleFrequency `json:"frequency"`
	NextRunAt      time.Time                      `json:"nextRunAt"`
	Ready          bool                           `json:"ready"`
	Blockers       []string                       `json:"blockers"`
}

type campaignPublishMaterializedItem struct {
	CalendarItem model.CampaignCalendarItem `json:"calendarItem"`
	Schedule     model.PublishSchedule      `json:"schedule"`
	Job          model.PublishJob           `json:"job"`
}

type campaignPublishPlanWorkflowResponse struct {
	Workflow      model.CampaignWorkflow         `json:"workflow"`
	Node          model.CampaignWorkflowNode     `json:"node"`
	Action        model.CampaignWorkflowAction   `json:"action"`
	Artifact      model.CampaignWorkflowArtifact `json:"artifact"`
	PlanItems     []campaignPublishPlanDraftItem `json:"planItems"`
	Summary       string                         `json:"summary"`
	Warnings      []string                       `json:"warnings"`
	AgentSession  *model.AgentSession            `json:"agentSession,omitempty"`
	AgentMessages []model.AgentMessage           `json:"agentMessages,omitempty"`
}

type campaignPublishMaterializationWorkflowResponse struct {
	Workflow      model.CampaignWorkflow            `json:"workflow"`
	Node          model.CampaignWorkflowNode        `json:"node"`
	Action        model.CampaignWorkflowAction      `json:"action"`
	Artifact      model.CampaignWorkflowArtifact    `json:"artifact"`
	Result        []campaignPublishMaterializedItem `json:"result"`
	Summary       string                            `json:"summary"`
	Warnings      []string                          `json:"warnings"`
	AgentSession  *model.AgentSession               `json:"agentSession,omitempty"`
	AgentMessages []model.AgentMessage              `json:"agentMessages,omitempty"`
}

type campaignGoalBriefWorkflowResponse struct {
	Workflow      model.CampaignWorkflow         `json:"workflow"`
	Node          model.CampaignWorkflowNode     `json:"node"`
	Action        model.CampaignWorkflowAction   `json:"action"`
	Artifact      model.CampaignWorkflowArtifact `json:"artifact"`
	Warnings      []string                       `json:"warnings"`
	Issues        []string                       `json:"issues"`
	Generated     bool                           `json:"generated"`
	Validated     bool                           `json:"validated"`
	AgentSession  *model.AgentSession            `json:"agentSession,omitempty"`
	AgentMessages []model.AgentMessage           `json:"agentMessages,omitempty"`
}

func (h *WorkspaceHandler) CreateCampaignGoalBriefWorkflow(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)

	var req createCampaignGoalBriefWorkflowRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	goalInput := strings.TrimSpace(req.GoalInput)
	if goalInput == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "goalInput is required"})
		return
	}
	agentSessionID := strings.TrimSpace(req.AgentSessionID)

	h.mu.RLock()
	workspace, workspaceOK := h.workspaceByID(workspaceID)
	user, userOK := h.userByID(userID)
	var agentSession model.AgentSession
	agentSessionOK := false
	if agentSessionID != "" {
		agentSession, agentSessionOK = h.agentSessionByIDLocked(workspaceID, userID, agentSessionID)
	}
	h.mu.RUnlock()
	if !userOK {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}
	if !workspaceOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "workspace not found"})
		return
	}
	if agentSessionID != "" {
		if !agentSessionOK {
			c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
			return
		}
		if agentSession.Status != model.AgentSessionActive ||
			agentSession.AgentKey != agentKeyCampaign ||
			agentSession.EntryIntent != agentEntryIntentCampaignCreate ||
			agentSession.CurrentNodeKey != agentNodeGoalIntake ||
			!containsString(agentSession.AllowedActions, agentActionSubmitGoal) {
			c.JSON(http.StatusConflict, gin.H{"error": "agent session does not accept campaign goal input in current node"})
			return
		}
	}

	now := time.Now().UTC()
	workflowID := fmt.Sprintf("cw_%d", now.UnixNano())
	nodeID := fmt.Sprintf("cwn_%d", now.UnixNano())
	sourceMessageID := ""
	agentMessages := []model.AgentMessage{}
	var updatedAgentSession *model.AgentSession
	if agentSessionID != "" {
		messageID, err := secureRandomID("agm")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		sourceMessageID = messageID
		agentMessages = append(agentMessages, model.AgentMessage{
			ID:          messageID,
			WorkspaceID: workspaceID,
			SessionID:   agentSession.ID,
			WorkflowID:  workflowID,
			NodeID:      nodeID,
			ActorType:   model.AgentMessageActorUser,
			MessageType: model.AgentMessageText,
			ContentText: goalInput,
			Content: map[string]any{
				"nodeKey": agentNodeGoalIntake,
			},
			ActionType: agentActionSubmitGoal,
			CreatedAt:  now,
		})
	}
	automationMode := defaultString(strings.TrimSpace(req.AutomationMode), "semi_auto")
	approvalPolicy := defaultString(strings.TrimSpace(req.ApprovalPolicy), "review_before_publish")
	metadata := mergeAnyMaps(nonNilMap(req.Metadata), map[string]any{
		"source":         "campaign_agent_goal_brief",
		"agentSessionId": agentSessionID,
	})
	workflow := model.CampaignWorkflow{
		ID:                        workflowID,
		WorkspaceID:               workspaceID,
		UserID:                    userID,
		AgentSessionID:            agentSessionID,
		WorkflowDefinitionKey:     defaultString(agentSession.WorkflowDefinitionKey, agentWorkflowCampaignCreate),
		WorkflowDefinitionVersion: defaultString(agentSession.WorkflowDefinitionVersion, agentWorkflowVersionV1),
		SourceMessageID:           sourceMessageID,
		TriggerIntent:             defaultString(agentSession.EntryIntent, agentEntryIntentCampaignCreate),
		Title:                     "战役目标 Brief",
		Objective:                 goalInput,
		AutomationMode:            automationMode,
		ApprovalPolicy:            approvalPolicy,
		Status:                    model.CampaignWorkflowWaitingUser,
		CurrentNodeKey:            campaignWorkflowNodeGoalBrief,
		Brief:                     model.CampaignGoalBrief{},
		ContextSnapshot: map[string]any{
			"workspaceName": workspace.Name,
			"workspaceType": workspace.Type,
			"industry":      workspace.Industry,
			"language":      workspace.Language,
			"tone":          workspace.Tone,
		},
		Metadata:  metadata,
		CreatedAt: now,
		UpdatedAt: now,
	}
	node := model.CampaignWorkflowNode{
		ID:                 nodeID,
		WorkspaceID:        workspaceID,
		WorkflowID:         workflowID,
		NodeKey:            campaignWorkflowNodeGoalBrief,
		NodeType:           "ai_goal_brief",
		Title:              "目标理解",
		Status:             model.CampaignWorkflowNodeRunning,
		Input:              map[string]any{"goalInput": goalInput},
		Output:             map[string]any{},
		RequiresUserAction: false,
		StartedAt:          &now,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	userAction := model.CampaignWorkflowAction{
		ID:          fmt.Sprintf("cwa_%d", now.UnixNano()),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeID:      nodeID,
		ActorType:   model.CampaignWorkflowActorUser,
		ActorUserID: userID,
		ActionType:  campaignWorkflowActionUserGoalInput,
		Input:       map[string]any{"goalInput": goalInput},
		Output:      map[string]any{},
		CreatedAt:   now,
	}

	result, generationID, err := h.generateCampaignGoalBrief(c.Request.Context(), workspaceID, userID, workspace, goalInput, user, now)
	if err != nil {
		failedAt := time.Now().UTC()
		workflow.Status = model.CampaignWorkflowFailed
		workflow.UpdatedAt = failedAt
		node.Status = model.CampaignWorkflowNodeFailed
		node.ErrorMessage = "campaign goal brief generation failed"
		node.CompletedAt = &failedAt
		node.UpdatedAt = failedAt
		if agentSessionID != "" {
			agentSession.ActiveWorkflowID = workflowID
			agentSession.CurrentNodeKey = campaignWorkflowNodeGoalBrief
			agentSession.Status = model.AgentSessionFailed
			agentSession.WindowState = model.AgentSessionWindowOpen
			agentSession.AllowedActions = campaignAgentTerminalAllowedActions()
			agentSession.UpdatedAt = failedAt
			updatedAgentSession = &agentSession
		}
		if persistErr := h.saveCampaignWorkflowStartWithAgent(c.Request.Context(), workflow, node, userAction, nil, nil, updatedAgentSession, agentMessages); persistErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign workflow was not persisted"})
			return
		}
		h.mu.Lock()
		h.campaignWorkflows = append([]model.CampaignWorkflow{workflow}, h.campaignWorkflows...)
		h.campaignWorkflowNodes = append(h.campaignWorkflowNodes, node)
		h.campaignWorkflowActions = append(h.campaignWorkflowActions, userAction)
		if updatedAgentSession != nil {
			h.replaceAgentSessionLocked(*updatedAgentSession)
			h.agentMessages = append(h.agentMessages, agentMessages...)
		}
		h.mu.Unlock()
		c.JSON(http.StatusBadGateway, gin.H{"error": "campaign goal brief generation failed"})
		return
	}

	completedAt := time.Now().UTC()
	workflow.Brief = mapAICampaignGoalBrief(result.Brief)
	workflow.UpdatedAt = completedAt
	node.Status = model.CampaignWorkflowNodeWaitingUser
	node.Output = map[string]any{
		"brief":    workflow.Brief,
		"warnings": result.Warnings,
	}
	node.RequiresUserAction = true
	node.UpdatedAt = completedAt
	aiAction := model.CampaignWorkflowAction{
		ID:                  fmt.Sprintf("cwa_%d", completedAt.UnixNano()),
		WorkspaceID:         workspaceID,
		WorkflowID:          workflowID,
		NodeID:              nodeID,
		ActorType:           model.CampaignWorkflowActorAI,
		ActionType:          campaignWorkflowActionBriefGenerated,
		Input:               map[string]any{"goalInput": goalInput},
		Output:              node.Output,
		TargetType:          campaignWorkflowArtifactGoalBrief,
		GenerationRequestID: generationID,
		CreatedAt:           completedAt,
	}
	artifact := model.CampaignWorkflowArtifact{
		ID:                  fmt.Sprintf("cwf_%d", completedAt.UnixNano()),
		WorkspaceID:         workspaceID,
		WorkflowID:          workflowID,
		NodeID:              nodeID,
		ArtifactType:        campaignWorkflowArtifactGoalBrief,
		Version:             1,
		Status:              model.CampaignWorkflowArtifactActive,
		Content:             map[string]any{"brief": workflow.Brief, "warnings": result.Warnings},
		SourceActionID:      aiAction.ID,
		GenerationRequestID: generationID,
		CreatedByType:       model.CampaignWorkflowActorAI,
		CreatedAt:           completedAt,
	}
	if agentSessionID != "" {
		messageID, err := secureRandomID("agm")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, model.AgentMessage{
			ID:          messageID,
			WorkspaceID: workspaceID,
			SessionID:   agentSession.ID,
			WorkflowID:  workflowID,
			NodeID:      nodeID,
			ActorType:   model.AgentMessageActorAI,
			MessageType: model.AgentMessageArtifact,
			ContentText: "已生成结构化战役 Brief。你可以编辑字段、重新生成、AI 校验并确认，或丢弃当前流程。",
			Content: map[string]any{
				"brief":          workflow.Brief,
				"warnings":       result.Warnings,
				"artifactId":     artifact.ID,
				"allowedActions": campaignAgentBriefReviewAllowedActions(),
			},
			ActionType: campaignWorkflowActionBriefGenerated,
			CreatedAt:  completedAt,
		})
		agentSession.ActiveWorkflowID = workflowID
		agentSession.CurrentNodeKey = campaignWorkflowNodeGoalBrief
		agentSession.Status = model.AgentSessionActive
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.AllowedActions = campaignAgentBriefReviewAllowedActions()
		agentSession.UpdatedAt = completedAt
		updatedAgentSession = &agentSession
	}

	if err := h.saveCampaignWorkflowStartWithAgent(c.Request.Context(), workflow, node, userAction, &aiAction, &artifact, updatedAgentSession, agentMessages); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign workflow was not persisted"})
		return
	}

	h.mu.Lock()
	h.campaignWorkflows = append([]model.CampaignWorkflow{workflow}, h.campaignWorkflows...)
	h.campaignWorkflowNodes = append(h.campaignWorkflowNodes, node)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, userAction, aiAction)
	h.campaignWorkflowArtifacts = append(h.campaignWorkflowArtifacts, artifact)
	if updatedAgentSession != nil {
		h.replaceAgentSessionLocked(*updatedAgentSession)
		h.agentMessages = append(h.agentMessages, agentMessages...)
	}
	h.mu.Unlock()

	response := campaignGoalBriefWorkflowResponse{
		Workflow:  workflow,
		Node:      node,
		Action:    aiAction,
		Artifact:  artifact,
		Warnings:  result.Warnings,
		Generated: true,
	}
	if updatedAgentSession != nil {
		response.AgentSession = updatedAgentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusCreated, response)
}

func (h *WorkspaceHandler) RegenerateCampaignGoalBrief(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	workflowID := strings.TrimSpace(c.Param("workflowId"))
	if workflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}
	var req regenerateCampaignGoalBriefRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	workflow, workflowOK := h.campaignWorkflowByID(workspaceID, workflowID)
	node, nodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodeGoalBrief)
	workspace, workspaceOK := h.workspaceByID(workspaceID)
	user, userOK := h.userByID(userID)
	nextVersion := h.nextCampaignWorkflowArtifactVersion(workspaceID, workflowID, campaignWorkflowArtifactGoalBrief)
	agentSession, agentSessionOK := h.loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, req.AgentSessionID)
	h.mu.RUnlock()
	if !userOK {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}
	if !workspaceOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "workspace not found"})
		return
	}
	if !workflowOK || !nodeOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign workflow not found"})
		return
	}
	if node.Status == model.CampaignWorkflowNodeCompleted || workflow.Status == model.CampaignWorkflowCompleted || workflow.Status == model.CampaignWorkflowCanceled {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow goal brief cannot be regenerated in current status"})
		return
	}
	if strings.TrimSpace(req.AgentSessionID) != "" && !agentSessionOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	if agentSessionOK && !containsString(agentSession.AllowedActions, agentActionRegenerate) {
		c.JSON(http.StatusConflict, gin.H{"error": "agent session does not accept regenerate in current node"})
		return
	}

	goalInput := workflow.Objective
	instruction := strings.TrimSpace(req.Instruction)
	if instruction != "" {
		goalInput += "\n\n用户重新生成要求：" + instruction
	}
	now := time.Now().UTC()
	result, generationID, err := h.generateCampaignGoalBrief(c.Request.Context(), workspaceID, userID, workspace, goalInput, user, now)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "campaign goal brief regeneration failed"})
		return
	}

	brief := mapAICampaignGoalBrief(result.Brief)
	updatedWorkflow := workflow
	updatedWorkflow.Brief = brief
	updatedWorkflow.Status = model.CampaignWorkflowWaitingUser
	updatedWorkflow.CurrentNodeKey = campaignWorkflowNodeGoalBrief
	updatedWorkflow.UpdatedAt = time.Now().UTC()
	updatedNode := node
	updatedNode.Status = model.CampaignWorkflowNodeWaitingUser
	updatedNode.Output = map[string]any{"brief": brief, "warnings": result.Warnings}
	updatedNode.ErrorMessage = ""
	updatedNode.RequiresUserAction = true
	updatedNode.UpdatedAt = updatedWorkflow.UpdatedAt

	action := model.CampaignWorkflowAction{
		ID:                  fmt.Sprintf("cwa_%d", updatedWorkflow.UpdatedAt.UnixNano()),
		WorkspaceID:         workspaceID,
		WorkflowID:          workflowID,
		NodeID:              node.ID,
		ActorType:           model.CampaignWorkflowActorAI,
		ActionType:          campaignWorkflowActionBriefRegenerate,
		Input:               map[string]any{"instruction": instruction},
		Output:              updatedNode.Output,
		TargetType:          campaignWorkflowArtifactGoalBrief,
		GenerationRequestID: generationID,
		CreatedAt:           updatedWorkflow.UpdatedAt,
	}
	artifact := model.CampaignWorkflowArtifact{
		ID:                  fmt.Sprintf("cwf_%d", updatedWorkflow.UpdatedAt.UnixNano()),
		WorkspaceID:         workspaceID,
		WorkflowID:          workflowID,
		NodeID:              node.ID,
		ArtifactType:        campaignWorkflowArtifactGoalBrief,
		Version:             nextVersion,
		Status:              model.CampaignWorkflowArtifactActive,
		Content:             map[string]any{"brief": brief, "warnings": result.Warnings},
		SourceActionID:      action.ID,
		GenerationRequestID: generationID,
		CreatedByType:       model.CampaignWorkflowActorAI,
		CreatedAt:           updatedWorkflow.UpdatedAt,
	}

	if err := h.saveCampaignWorkflowRegeneration(c.Request.Context(), updatedWorkflow, updatedNode, action, artifact); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign workflow regeneration was not persisted"})
		return
	}
	agentMessages := []model.AgentMessage{}
	if agentSessionOK {
		userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, node.ID, model.AgentMessageActorUser, model.AgentMessageAction, defaultString(instruction, "重新生成 Brief"), map[string]any{
			"instruction": instruction,
		}, campaignWorkflowActionBriefRegenerate, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		aiMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, node.ID, model.AgentMessageActorAI, model.AgentMessageArtifact, "已根据要求重新生成结构化 Brief。", map[string]any{
			"brief":          brief,
			"warnings":       result.Warnings,
			"artifactId":     artifact.ID,
			"allowedActions": campaignAgentBriefReviewAllowedActions(),
		}, campaignWorkflowActionBriefRegenerate, updatedWorkflow.UpdatedAt)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, userMessage, aiMessage)
		if err := h.applyAgentSessionWorkflowState(c.Request.Context(), agentSession, model.AgentSessionActive, campaignWorkflowNodeGoalBrief, campaignAgentBriefReviewAllowedActions(), agentMessages...); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session was not persisted"})
			return
		}
		agentSession.Status = model.AgentSessionActive
		agentSession.CurrentNodeKey = campaignWorkflowNodeGoalBrief
		agentSession.AllowedActions = campaignAgentBriefReviewAllowedActions()
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.UpdatedAt = time.Now().UTC()
	}

	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(updatedWorkflow)
	h.replaceCampaignWorkflowNodeLocked(updatedNode)
	h.supersedeCampaignWorkflowArtifactsLocked(workspaceID, workflowID, campaignWorkflowArtifactGoalBrief)
	h.campaignWorkflowArtifacts = append(h.campaignWorkflowArtifacts, artifact)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
	h.mu.Unlock()

	response := campaignGoalBriefWorkflowResponse{
		Workflow:  updatedWorkflow,
		Node:      updatedNode,
		Action:    action,
		Artifact:  artifact,
		Warnings:  result.Warnings,
		Generated: true,
	}
	if agentSessionOK {
		response.AgentSession = &agentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) ConfirmCampaignGoalBrief(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	workflowID := strings.TrimSpace(c.Param("workflowId"))
	if workflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}
	var req confirmCampaignGoalBriefRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	workflow, workflowOK := h.campaignWorkflowByID(workspaceID, workflowID)
	node, nodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodeGoalBrief)
	workspace, workspaceOK := h.workspaceByID(workspaceID)
	user, userOK := h.userByID(userID)
	nextVersion := h.nextCampaignWorkflowArtifactVersion(workspaceID, workflowID, campaignWorkflowArtifactGoalBrief)
	agentSession, agentSessionOK := h.loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, req.AgentSessionID)
	h.mu.RUnlock()
	if !userOK {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}
	if !workspaceOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "workspace not found"})
		return
	}
	if !workflowOK || !nodeOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign workflow not found"})
		return
	}
	if node.Status == model.CampaignWorkflowNodeCompleted || workflow.Status == model.CampaignWorkflowCompleted || workflow.Status == model.CampaignWorkflowCanceled {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow goal brief cannot be confirmed in current status"})
		return
	}
	if strings.TrimSpace(req.AgentSessionID) != "" && !agentSessionOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	if agentSessionOK && !containsString(agentSession.AllowedActions, agentActionConfirm) {
		c.JSON(http.StatusConflict, gin.H{"error": "agent session does not accept confirm in current node"})
		return
	}

	aiBrief := ai.CampaignGoalBrief{
		Objective:       req.Brief.Objective,
		TargetAudiences: req.Brief.TargetAudiences,
		Products:        req.Brief.Products,
		Period:          req.Brief.Period,
		SuccessMetrics:  req.Brief.SuccessMetrics,
	}
	now := time.Now().UTC()
	validation, generationID, err := h.validateCampaignGoalBrief(c.Request.Context(), workspaceID, userID, workspace, workflow.Objective, aiBrief, user, now)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "campaign goal brief validation failed"})
		return
	}
	if !validation.Valid {
		actionCreatedAt := time.Now().UTC()
		action := model.CampaignWorkflowAction{
			ID:                  fmt.Sprintf("cwa_%d", actionCreatedAt.UnixNano()),
			WorkspaceID:         workspaceID,
			WorkflowID:          workflowID,
			NodeID:              node.ID,
			ActorType:           model.CampaignWorkflowActorAI,
			ActionType:          campaignWorkflowActionBriefConfirm,
			Input:               map[string]any{"brief": req.Brief},
			Output:              map[string]any{"valid": false, "issues": validation.Issues, "warnings": validation.Warnings},
			GenerationRequestID: generationID,
			CreatedAt:           actionCreatedAt,
		}
		if err := h.saveCampaignWorkflowAction(c.Request.Context(), action); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign workflow validation was not persisted"})
			return
		}
		agentMessages := []model.AgentMessage{}
		if agentSessionOK {
			userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, node.ID, model.AgentMessageActorUser, model.AgentMessageAction, "AI 校验并确认", map[string]any{
				"brief": req.Brief,
			}, campaignWorkflowActionBriefConfirm, actionCreatedAt)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
				return
			}
			aiMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, node.ID, model.AgentMessageActorAI, model.AgentMessageValidation, "校验未通过，请根据问题修正 Brief 后再确认。", map[string]any{
				"valid":          false,
				"issues":         validation.Issues,
				"warnings":       validation.Warnings,
				"allowedActions": campaignAgentBriefReviewAllowedActions(),
			}, campaignWorkflowActionBriefConfirm, actionCreatedAt)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
				return
			}
			agentMessages = append(agentMessages, userMessage, aiMessage)
			if err := h.applyAgentSessionWorkflowState(c.Request.Context(), agentSession, model.AgentSessionActive, campaignWorkflowNodeGoalBrief, campaignAgentBriefReviewAllowedActions(), agentMessages...); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session was not persisted"})
				return
			}
			agentSession.Status = model.AgentSessionActive
			agentSession.CurrentNodeKey = campaignWorkflowNodeGoalBrief
			agentSession.AllowedActions = campaignAgentBriefReviewAllowedActions()
			agentSession.WindowState = model.AgentSessionWindowOpen
			agentSession.UpdatedAt = time.Now().UTC()
		}
		h.mu.Lock()
		h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
		h.mu.Unlock()
		response := campaignGoalBriefWorkflowResponse{
			Workflow:  workflow,
			Node:      node,
			Action:    action,
			Issues:    validation.Issues,
			Warnings:  validation.Warnings,
			Validated: true,
		}
		if agentSessionOK {
			response.AgentSession = &agentSession
			response.AgentMessages = agentMessages
		}
		c.JSON(http.StatusUnprocessableEntity, response)
		return
	}

	brief := mapAICampaignGoalBrief(validation.Brief)
	confirmedAt := time.Now().UTC()
	updatedWorkflow := workflow
	updatedWorkflow.Brief = brief
	updatedWorkflow.Status = model.CampaignWorkflowWaitingUser
	updatedWorkflow.CurrentNodeKey = campaignWorkflowNodeKnowledgeContext
	updatedWorkflow.UpdatedAt = confirmedAt
	updatedNode := node
	updatedNode.Status = model.CampaignWorkflowNodeCompleted
	updatedNode.Output = map[string]any{"brief": brief, "warnings": validation.Warnings}
	updatedNode.ErrorMessage = ""
	updatedNode.RequiresUserAction = false
	updatedNode.CompletedAt = &confirmedAt
	updatedNode.UpdatedAt = confirmedAt
	action := model.CampaignWorkflowAction{
		ID:                  fmt.Sprintf("cwa_%d", confirmedAt.UnixNano()),
		WorkspaceID:         workspaceID,
		WorkflowID:          workflowID,
		NodeID:              node.ID,
		ActorType:           model.CampaignWorkflowActorUser,
		ActorUserID:         userID,
		ActionType:          campaignWorkflowActionBriefConfirm,
		Input:               map[string]any{"brief": req.Brief},
		Output:              map[string]any{"valid": true, "brief": brief, "warnings": validation.Warnings},
		TargetType:          campaignWorkflowArtifactGoalBrief,
		GenerationRequestID: generationID,
		CreatedAt:           confirmedAt,
	}
	artifact := model.CampaignWorkflowArtifact{
		ID:                  fmt.Sprintf("cwf_%d", confirmedAt.UnixNano()),
		WorkspaceID:         workspaceID,
		WorkflowID:          workflowID,
		NodeID:              node.ID,
		ArtifactType:        campaignWorkflowArtifactGoalBrief,
		Version:             nextVersion,
		Status:              model.CampaignWorkflowArtifactAccepted,
		Content:             map[string]any{"brief": brief, "warnings": validation.Warnings},
		SourceActionID:      action.ID,
		GenerationRequestID: generationID,
		CreatedByType:       model.CampaignWorkflowActorUser,
		CreatedByUserID:     userID,
		CreatedAt:           confirmedAt,
	}

	if err := h.saveCampaignWorkflowConfirmation(c.Request.Context(), updatedWorkflow, updatedNode, action, artifact); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign workflow confirmation was not persisted"})
		return
	}
	agentMessages := []model.AgentMessage{}
	if agentSessionOK {
		userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, node.ID, model.AgentMessageActorUser, model.AgentMessageAction, "AI 校验并确认", map[string]any{
			"brief": req.Brief,
		}, campaignWorkflowActionBriefConfirm, confirmedAt)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		aiMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, node.ID, model.AgentMessageActorAI, model.AgentMessageValidation, "校验通过，战役目标 Brief 已确认。下一步可以扫描工作区知识库上下文。", map[string]any{
			"valid":          true,
			"brief":          brief,
			"warnings":       validation.Warnings,
			"artifactId":     artifact.ID,
			"nextNodeKey":    campaignWorkflowNodeKnowledgeContext,
			"allowedActions": campaignAgentKnowledgeContextAllowedActions(),
		}, campaignWorkflowActionBriefConfirm, confirmedAt)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, userMessage, aiMessage)
		if err := h.applyAgentSessionWorkflowState(c.Request.Context(), agentSession, model.AgentSessionActive, campaignWorkflowNodeKnowledgeContext, campaignAgentKnowledgeContextAllowedActions(), agentMessages...); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session was not persisted"})
			return
		}
		agentSession.Status = model.AgentSessionActive
		agentSession.CurrentNodeKey = campaignWorkflowNodeKnowledgeContext
		agentSession.AllowedActions = campaignAgentKnowledgeContextAllowedActions()
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.UpdatedAt = time.Now().UTC()
	}

	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(updatedWorkflow)
	h.replaceCampaignWorkflowNodeLocked(updatedNode)
	h.supersedeCampaignWorkflowArtifactsLocked(workspaceID, workflowID, campaignWorkflowArtifactGoalBrief)
	h.campaignWorkflowArtifacts = append(h.campaignWorkflowArtifacts, artifact)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
	h.mu.Unlock()

	response := campaignGoalBriefWorkflowResponse{
		Workflow:  updatedWorkflow,
		Node:      updatedNode,
		Action:    action,
		Artifact:  artifact,
		Warnings:  validation.Warnings,
		Validated: true,
	}
	if agentSessionOK {
		response.AgentSession = &agentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) DiscardCampaignWorkflow(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	workflowID := strings.TrimSpace(c.Param("workflowId"))
	if workflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}

	h.mu.RLock()
	workflow, workflowOK := h.campaignWorkflowByID(workspaceID, workflowID)
	node, nodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, workflow.CurrentNodeKey)
	if !nodeOK {
		node, nodeOK = h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodeGoalBrief)
	}
	agentSession, agentSessionOK := h.loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, "")
	h.mu.RUnlock()
	if !workflowOK || !nodeOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign workflow not found"})
		return
	}
	if workflow.Status == model.CampaignWorkflowCompleted {
		c.JSON(http.StatusConflict, gin.H{"error": "completed campaign workflow cannot be discarded"})
		return
	}

	now := time.Now().UTC()
	workflow.Status = model.CampaignWorkflowCanceled
	workflow.UpdatedAt = now
	node.Status = model.CampaignWorkflowNodeCanceled
	node.RequiresUserAction = false
	node.CompletedAt = &now
	node.UpdatedAt = now
	action := model.CampaignWorkflowAction{
		ID:          fmt.Sprintf("cwa_%d", now.UnixNano()),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeID:      node.ID,
		ActorType:   model.CampaignWorkflowActorUser,
		ActorUserID: userID,
		ActionType:  campaignWorkflowActionDiscard,
		Input:       map[string]any{},
		Output:      map[string]any{"status": workflow.Status},
		CreatedAt:   now,
	}

	if err := h.saveCampaignWorkflowDiscard(c.Request.Context(), workflow, node, action); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign workflow discard was not persisted"})
		return
	}
	agentMessages := []model.AgentMessage{}
	if agentSessionOK {
		userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, node.ID, model.AgentMessageActorUser, model.AgentMessageAction, "丢弃当前战役工作流", map[string]any{
			"status": workflow.Status,
		}, campaignWorkflowActionDiscard, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		systemMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, node.ID, model.AgentMessageActorSystem, model.AgentMessageSystem, "当前战役创建流程已终止。关闭窗口不会再影响该工作流。", map[string]any{
			"workflowStatus": workflow.Status,
			"nodeStatus":     node.Status,
			"allowedActions": campaignAgentTerminalAllowedActions(),
		}, campaignWorkflowActionDiscard, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, userMessage, systemMessage)
		if err := h.applyAgentSessionWorkflowState(c.Request.Context(), agentSession, model.AgentSessionCanceled, node.NodeKey, campaignAgentTerminalAllowedActions(), agentMessages...); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session was not persisted"})
			return
		}
		agentSession.Status = model.AgentSessionCanceled
		agentSession.CurrentNodeKey = node.NodeKey
		agentSession.AllowedActions = campaignAgentTerminalAllowedActions()
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.UpdatedAt = time.Now().UTC()
	}

	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(workflow)
	h.replaceCampaignWorkflowNodeLocked(node)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
	h.mu.Unlock()
	response := campaignGoalBriefWorkflowResponse{Workflow: workflow, Node: node, Action: action}
	if agentSessionOK {
		response.AgentSession = &agentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) CreateCampaignKnowledgeContext(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	workflowID := strings.TrimSpace(c.Param("workflowId"))
	if workflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}
	var req createCampaignKnowledgeContextRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	workflow, workflowOK := h.campaignWorkflowByID(workspaceID, workflowID)
	briefNode, briefNodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodeGoalBrief)
	knowledgeNode, knowledgeNodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodeKnowledgeContext)
	nextVersion := h.nextCampaignWorkflowArtifactVersion(workspaceID, workflowID, campaignWorkflowArtifactKnowledgeContext)
	workspace, workspaceOK := h.workspaceByID(workspaceID)
	user, userOK := h.userByID(userID)
	agentSession, agentSessionOK := h.loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, req.AgentSessionID)
	h.mu.RUnlock()
	if !userOK {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}
	if !workspaceOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "workspace not found"})
		return
	}
	if !workflowOK || !briefNodeOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign workflow not found"})
		return
	}
	if workflow.Status == model.CampaignWorkflowCanceled || workflow.Status == model.CampaignWorkflowFailed {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow cannot scan knowledge context in current status"})
		return
	}
	if strings.TrimSpace(workflow.Brief.Objective) == "" || briefNode.Status != model.CampaignWorkflowNodeCompleted {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign goal brief must be confirmed before knowledge context scan"})
		return
	}
	if strings.TrimSpace(req.AgentSessionID) != "" && !agentSessionOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	if agentSessionOK && !containsString(agentSession.AllowedActions, agentActionRunKnowledgeContext) {
		c.JSON(http.StatusConflict, gin.H{"error": "agent session does not accept knowledge context scan in current node"})
		return
	}

	now := time.Now().UTC()
	aiBrief := ai.CampaignGoalBrief{
		Objective:       workflow.Brief.Objective,
		TargetAudiences: workflow.Brief.TargetAudiences,
		Products:        workflow.Brief.Products,
		Period:          workflow.Brief.Period,
		SuccessMetrics:  workflow.Brief.SuccessMetrics,
	}
	plan, planGenerationID, err := h.planCampaignKnowledgeRetrieval(c.Request.Context(), workspaceID, userID, workspace, aiBrief, user, now)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "campaign knowledge retrieval plan failed"})
		return
	}

	candidates, retrievalWarnings := h.campaignKnowledgeCandidates(c.Request.Context(), workspaceID, userID, workflow.Brief, plan.Plan, user, time.Now().UTC())

	contextResult, contextGenerationID, err := h.explainCampaignKnowledgeContext(c.Request.Context(), workspaceID, userID, workspace, aiBrief, plan.Plan, candidates, user, time.Now().UTC())
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "campaign knowledge context explanation failed"})
		return
	}
	knowledgeWarnings := uniqueStrings(append(append([]string{}, plan.Warnings...), retrievalWarnings...))
	scanAssessment := assessCampaignKnowledgeScan(workflow.Brief, candidates)

	completedAt := time.Now().UTC()
	node := knowledgeNode
	if !knowledgeNodeOK {
		node = model.CampaignWorkflowNode{
			ID:          fmt.Sprintf("cwn_%d", completedAt.UnixNano()),
			WorkspaceID: workspaceID,
			WorkflowID:  workflowID,
			NodeKey:     campaignWorkflowNodeKnowledgeContext,
			NodeType:    "system_retrieval_ai_explanation",
			Title:       "知识上下文",
			CreatedAt:   completedAt,
		}
	}
	output := campaignKnowledgeContextOutput(plan.Plan, candidates, contextResult, scanAssessment, knowledgeWarnings, planGenerationID)
	node.Status = model.CampaignWorkflowNodeWaitingUser
	node.Input = map[string]any{"brief": workflow.Brief, "plan": plan.Plan}
	node.Output = output
	node.ErrorMessage = ""
	node.RequiresUserAction = true
	if node.StartedAt == nil {
		node.StartedAt = &now
	}
	node.CompletedAt = nil
	node.UpdatedAt = completedAt

	updatedWorkflow := workflow
	updatedWorkflow.Status = model.CampaignWorkflowWaitingUser
	updatedWorkflow.CurrentNodeKey = campaignWorkflowNodeKnowledgeContext
	updatedWorkflow.UpdatedAt = completedAt

	action := model.CampaignWorkflowAction{
		ID:                  fmt.Sprintf("cwa_%d", completedAt.UnixNano()),
		WorkspaceID:         workspaceID,
		WorkflowID:          workflowID,
		NodeID:              node.ID,
		ActorType:           model.CampaignWorkflowActorAI,
		ActionType:          campaignWorkflowActionKnowledgeContextGenerated,
		Input:               map[string]any{"brief": workflow.Brief, "plan": plan.Plan},
		Output:              output,
		TargetType:          campaignWorkflowArtifactKnowledgeContext,
		GenerationRequestID: contextGenerationID,
		CreatedAt:           completedAt,
	}
	artifact := model.CampaignWorkflowArtifact{
		ID:                  fmt.Sprintf("cwf_%d", completedAt.UnixNano()),
		WorkspaceID:         workspaceID,
		WorkflowID:          workflowID,
		NodeID:              node.ID,
		ArtifactType:        campaignWorkflowArtifactKnowledgeContext,
		Version:             nextVersion,
		Status:              model.CampaignWorkflowArtifactActive,
		Content:             output,
		SourceActionID:      action.ID,
		GenerationRequestID: contextGenerationID,
		CreatedByType:       model.CampaignWorkflowActorAI,
		CreatedAt:           completedAt,
	}

	if err := h.saveCampaignWorkflowRegeneration(c.Request.Context(), updatedWorkflow, node, action, artifact); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign knowledge context was not persisted"})
		return
	}

	agentMessages := []model.AgentMessage{}
	if agentSessionOK {
		userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, node.ID, model.AgentMessageActorUser, model.AgentMessageAction, "扫描工作区知识库", map[string]any{
			"nodeKey": campaignWorkflowNodeKnowledgeContext,
		}, agentActionRunKnowledgeContext, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		aiMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, node.ID, model.AgentMessageActorAI, model.AgentMessageArtifact, campaignKnowledgeContextMessageText(contextResult, candidates), map[string]any{
			"plan":                        plan.Plan,
			"candidates":                  candidates,
			"recommendedKnowledgeBaseIds": contextResult.RecommendedKnowledgeBaseIDs,
			"scanAssessment":              scanAssessment,
			"recommendations":             contextResult.Recommendations,
			"summary":                     contextResult.Summary,
			"warnings":                    uniqueStrings(append(knowledgeWarnings, contextResult.Warnings...)),
			"artifactId":                  artifact.ID,
			"allowedActions":              campaignAgentKnowledgeContextAllowedActions(),
		}, campaignWorkflowActionKnowledgeContextGenerated, completedAt)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, userMessage, aiMessage)
		if err := h.applyAgentSessionWorkflowState(c.Request.Context(), agentSession, model.AgentSessionActive, campaignWorkflowNodeKnowledgeContext, campaignAgentKnowledgeContextAllowedActions(), agentMessages...); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session was not persisted"})
			return
		}
		agentSession.Status = model.AgentSessionActive
		agentSession.CurrentNodeKey = campaignWorkflowNodeKnowledgeContext
		agentSession.AllowedActions = campaignAgentKnowledgeContextAllowedActions()
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.UpdatedAt = time.Now().UTC()
	}

	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(updatedWorkflow)
	h.replaceCampaignWorkflowNodeLocked(node)
	h.supersedeCampaignWorkflowArtifactsLocked(workspaceID, workflowID, campaignWorkflowArtifactKnowledgeContext)
	h.campaignWorkflowArtifacts = append(h.campaignWorkflowArtifacts, artifact)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
	h.mu.Unlock()

	response := campaignKnowledgeContextWorkflowResponse{
		Workflow:                    updatedWorkflow,
		Node:                        node,
		Action:                      action,
		Artifact:                    artifact,
		Plan:                        plan.Plan,
		Candidates:                  candidates,
		ScanAssessment:              scanAssessment,
		Recommendations:             contextResult.Recommendations,
		RecommendedKnowledgeBaseIDs: contextResult.RecommendedKnowledgeBaseIDs,
		Summary:                     contextResult.Summary,
		Warnings:                    uniqueStrings(append(knowledgeWarnings, contextResult.Warnings...)),
	}
	if agentSessionOK {
		response.AgentSession = &agentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) ContinueCampaignKnowledgeContext(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	workflowID := strings.TrimSpace(c.Param("workflowId"))
	if workflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}
	var req continueCampaignKnowledgeContextRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	workflow, workflowOK := h.campaignWorkflowByID(workspaceID, workflowID)
	knowledgeNode, knowledgeNodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodeKnowledgeContext)
	knowledgeArtifact, artifactOK := h.activeCampaignWorkflowArtifactLocked(workspaceID, workflowID, campaignWorkflowArtifactKnowledgeContext)
	agentSession, agentSessionOK := h.loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, req.AgentSessionID)
	h.mu.RUnlock()
	if !workflowOK || !knowledgeNodeOK || !artifactOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign knowledge context not found"})
		return
	}
	if workflow.Status == model.CampaignWorkflowCanceled || workflow.Status == model.CampaignWorkflowFailed || workflow.Status == model.CampaignWorkflowCompleted {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow cannot continue in current status"})
		return
	}
	if workflow.CurrentNodeKey != campaignWorkflowNodeKnowledgeContext || knowledgeNode.Status != model.CampaignWorkflowNodeWaitingUser {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow is not waiting for knowledge context continuation"})
		return
	}
	if strings.TrimSpace(req.AgentSessionID) != "" && !agentSessionOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	if agentSessionOK && !containsString(agentSession.AllowedActions, agentActionContinue) {
		c.JSON(http.StatusConflict, gin.H{"error": "agent session does not accept continue in current node"})
		return
	}

	now := time.Now().UTC()
	updatedKnowledgeNode := knowledgeNode
	updatedKnowledgeNode.Status = model.CampaignWorkflowNodeCompleted
	updatedKnowledgeNode.RequiresUserAction = false
	updatedKnowledgeNode.ErrorMessage = ""
	updatedKnowledgeNode.CompletedAt = &now
	updatedKnowledgeNode.UpdatedAt = now

	nextNode := model.CampaignWorkflowNode{
		ID:                 fmt.Sprintf("cwn_%d", now.UnixNano()+1),
		WorkspaceID:        workspaceID,
		WorkflowID:         workflowID,
		NodeKey:            campaignWorkflowNodeAccountResource,
		NodeType:           "system_tool_account_resource",
		Title:              "账号资源确认",
		Status:             model.CampaignWorkflowNodePending,
		Input:              map[string]any{"sourceNodeKey": campaignWorkflowNodeKnowledgeContext, "scanAssessment": knowledgeArtifact.Content["scanAssessment"]},
		Output:             map[string]any{},
		RequiresUserAction: false,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	updatedWorkflow := workflow
	updatedWorkflow.Status = model.CampaignWorkflowWaitingUser
	updatedWorkflow.CurrentNodeKey = campaignWorkflowNodeAccountResource
	updatedWorkflow.UpdatedAt = now

	acceptedArtifact := knowledgeArtifact
	acceptedArtifact.Status = model.CampaignWorkflowArtifactAccepted

	actionOutput := map[string]any{
		"accepted":       true,
		"nextNodeKey":    campaignWorkflowNodeAccountResource,
		"scanAssessment": knowledgeArtifact.Content["scanAssessment"],
	}
	action := model.CampaignWorkflowAction{
		ID:          fmt.Sprintf("cwa_%d", now.UnixNano()),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeID:      knowledgeNode.ID,
		ActorType:   model.CampaignWorkflowActorUser,
		ActorUserID: userID,
		ActionType:  campaignWorkflowActionKnowledgeContextContinue,
		Input:       map[string]any{"metadata": req.Metadata},
		Output:      actionOutput,
		TargetType:  campaignWorkflowArtifactKnowledgeContext,
		TargetID:    acceptedArtifact.ID,
		CreatedAt:   now,
	}

	if err := h.saveCampaignWorkflowKnowledgeContextContinuation(c.Request.Context(), updatedWorkflow, updatedKnowledgeNode, nextNode, action, acceptedArtifact); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign knowledge context continuation was not persisted"})
		return
	}

	agentMessages := []model.AgentMessage{}
	if agentSessionOK {
		userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, knowledgeNode.ID, model.AgentMessageActorUser, model.AgentMessageAction, campaignKnowledgeContinueLabel(knowledgeArtifact.Content["scanAssessment"]), actionOutput, agentActionContinue, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		systemMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, nextNode.ID, model.AgentMessageActorSystem, model.AgentMessageSystem, "知识上下文已确认，下一步可以扫描工作区自媒体账号资源。", map[string]any{
			"currentNodeKey": campaignWorkflowNodeAccountResource,
			"allowedActions": campaignAgentAccountResourceAllowedActions(),
		}, campaignWorkflowActionKnowledgeContextContinue, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, userMessage, systemMessage)
		if err := h.applyAgentSessionWorkflowState(c.Request.Context(), agentSession, model.AgentSessionActive, campaignWorkflowNodeAccountResource, campaignAgentAccountResourceAllowedActions(), agentMessages...); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session was not persisted"})
			return
		}
		agentSession.Status = model.AgentSessionActive
		agentSession.CurrentNodeKey = campaignWorkflowNodeAccountResource
		agentSession.AllowedActions = campaignAgentAccountResourceAllowedActions()
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.UpdatedAt = time.Now().UTC()
	}

	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(updatedWorkflow)
	h.replaceCampaignWorkflowNodeLocked(updatedKnowledgeNode)
	h.replaceCampaignWorkflowNodeLocked(nextNode)
	h.replaceCampaignWorkflowArtifactLocked(acceptedArtifact)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
	h.mu.Unlock()

	response := campaignKnowledgeContextWorkflowResponse{
		Workflow:       updatedWorkflow,
		Node:           nextNode,
		Action:         action,
		Artifact:       acceptedArtifact,
		ScanAssessment: campaignKnowledgeScanAssessmentFromAny(knowledgeArtifact.Content["scanAssessment"]),
		Summary:        "知识上下文已确认，流程已进入账号资源确认节点。",
		Warnings:       []string{},
	}
	if agentSessionOK {
		response.AgentSession = &agentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) CreateCampaignAccountResource(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	workflowID := strings.TrimSpace(c.Param("workflowId"))
	if workflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}
	var req createCampaignAccountResourceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	workflow, workflowOK := h.campaignWorkflowByID(workspaceID, workflowID)
	knowledgeNode, knowledgeNodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodeKnowledgeContext)
	accountNode, accountNodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodeAccountResource)
	knowledgeArtifact, knowledgeArtifactOK := h.acceptedCampaignWorkflowArtifactLocked(workspaceID, workflowID, campaignWorkflowArtifactKnowledgeContext)
	nextVersion := h.nextCampaignWorkflowArtifactVersion(workspaceID, workflowID, campaignWorkflowArtifactAccountResource)
	agentSession, agentSessionOK := h.loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, req.AgentSessionID)
	accounts := h.mediaAccountMatrixSnapshotLocked(workspaceID)
	h.mu.RUnlock()
	if !workflowOK || !knowledgeNodeOK || !knowledgeArtifactOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign knowledge context must be accepted before account resource scan"})
		return
	}
	if workflow.Status == model.CampaignWorkflowCanceled || workflow.Status == model.CampaignWorkflowFailed || workflow.Status == model.CampaignWorkflowCompleted {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow cannot scan account resources in current status"})
		return
	}
	if workflow.CurrentNodeKey != campaignWorkflowNodeAccountResource || knowledgeNode.Status != model.CampaignWorkflowNodeCompleted {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow is not waiting for account resource scan"})
		return
	}
	if strings.TrimSpace(req.AgentSessionID) != "" && !agentSessionOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	if agentSessionOK && !containsString(agentSession.AllowedActions, agentActionRunAccountResource) {
		c.JSON(http.StatusConflict, gin.H{"error": "agent session does not accept account resource scan in current node"})
		return
	}

	now := time.Now().UTC()
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		dbItems, err := h.db.ListMediaAccountMatrix(dbCtx, workspaceID)
		cancel()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "media account matrix lookup failed"})
			return
		}
		accounts = dbItems
	}

	// 账号是租户内系统事实，只能由后端工具扫描；AI 后续只能解释推荐，不能自行读取账号资源。
	scanResult := newCampaignAccountResourceTool(now).Scan(campaignAccountResourceScanInput{
		WorkspaceID:      workspaceID,
		Brief:            workflow.Brief,
		KnowledgeContext: knowledgeArtifact.Content,
		Accounts:         accounts,
	})

	node := accountNode
	if !accountNodeOK {
		node = model.CampaignWorkflowNode{
			ID:          fmt.Sprintf("cwn_%d", now.UnixNano()),
			WorkspaceID: workspaceID,
			WorkflowID:  workflowID,
			NodeKey:     campaignWorkflowNodeAccountResource,
			NodeType:    "system_tool_account_resource",
			Title:       "账号资源确认",
			CreatedAt:   now,
		}
	}
	output := campaignAccountResourceOutput(scanResult)
	node.Status = model.CampaignWorkflowNodeWaitingUser
	node.Input = map[string]any{
		"brief":                  workflow.Brief,
		"knowledgeContextNodeId": knowledgeNode.ID,
		"knowledgeArtifactId":    knowledgeArtifact.ID,
	}
	node.Output = output
	node.ErrorMessage = ""
	node.RequiresUserAction = true
	if node.StartedAt == nil {
		node.StartedAt = &now
	}
	node.CompletedAt = nil
	node.UpdatedAt = now

	updatedWorkflow := workflow
	updatedWorkflow.Status = model.CampaignWorkflowWaitingUser
	updatedWorkflow.CurrentNodeKey = campaignWorkflowNodeAccountResource
	updatedWorkflow.UpdatedAt = now

	action := model.CampaignWorkflowAction{
		ID:          fmt.Sprintf("cwa_%d", now.UnixNano()),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeID:      node.ID,
		ActorType:   model.CampaignWorkflowActorSystem,
		ActionType:  campaignWorkflowActionAccountResourceGenerated,
		Input:       map[string]any{"toolName": scanResult.ToolName, "brief": workflow.Brief},
		Output:      output,
		TargetType:  campaignWorkflowArtifactAccountResource,
		CreatedAt:   now,
	}
	artifact := model.CampaignWorkflowArtifact{
		ID:              fmt.Sprintf("cwf_%d", now.UnixNano()),
		WorkspaceID:     workspaceID,
		WorkflowID:      workflowID,
		NodeID:          node.ID,
		ArtifactType:    campaignWorkflowArtifactAccountResource,
		Version:         nextVersion,
		Status:          model.CampaignWorkflowArtifactActive,
		Content:         output,
		SourceActionID:  action.ID,
		CreatedByType:   model.CampaignWorkflowActorSystem,
		CreatedByUserID: userID,
		CreatedAt:       now,
	}

	if err := h.saveCampaignWorkflowRegeneration(c.Request.Context(), updatedWorkflow, node, action, artifact); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign account resource scan was not persisted"})
		return
	}

	agentMessages := []model.AgentMessage{}
	if agentSessionOK {
		userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, node.ID, model.AgentMessageActorUser, model.AgentMessageAction, "扫描账号资源", map[string]any{
			"nodeKey": campaignWorkflowNodeAccountResource,
		}, agentActionRunAccountResource, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		toolMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, node.ID, model.AgentMessageActorTool, model.AgentMessageArtifact, campaignAccountResourceMessageText(scanResult), map[string]any{
			"toolName":              scanResult.ToolName,
			"availableAccounts":     scanResult.AvailableAccounts,
			"recommendedAccountIds": scanResult.RecommendedAccountIDs,
			"blockedAccounts":       scanResult.BlockedAccounts,
			"readiness":             scanResult.Readiness,
			"summary":               scanResult.Summary,
			"warnings":              scanResult.Warnings,
			"artifactId":            artifact.ID,
			"allowedActions":        campaignAgentAccountResourceAllowedActions(),
		}, campaignWorkflowActionAccountResourceGenerated, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, userMessage, toolMessage)
		if err := h.applyAgentSessionWorkflowState(c.Request.Context(), agentSession, model.AgentSessionActive, campaignWorkflowNodeAccountResource, campaignAgentAccountResourceAllowedActions(), agentMessages...); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session was not persisted"})
			return
		}
		agentSession.Status = model.AgentSessionActive
		agentSession.CurrentNodeKey = campaignWorkflowNodeAccountResource
		agentSession.AllowedActions = campaignAgentAccountResourceAllowedActions()
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.UpdatedAt = time.Now().UTC()
	}

	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(updatedWorkflow)
	h.replaceCampaignWorkflowNodeLocked(node)
	h.supersedeCampaignWorkflowArtifactsLocked(workspaceID, workflowID, campaignWorkflowArtifactAccountResource)
	h.campaignWorkflowArtifacts = append(h.campaignWorkflowArtifacts, artifact)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
	h.mu.Unlock()

	response := campaignAccountResourceWorkflowResponse{
		Workflow:              updatedWorkflow,
		Node:                  node,
		Action:                action,
		Artifact:              artifact,
		AvailableAccounts:     scanResult.AvailableAccounts,
		RecommendedAccountIDs: scanResult.RecommendedAccountIDs,
		BlockedAccounts:       scanResult.BlockedAccounts,
		Readiness:             scanResult.Readiness,
		Summary:               scanResult.Summary,
		Warnings:              scanResult.Warnings,
	}
	if agentSessionOK {
		response.AgentSession = &agentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) ContinueCampaignAccountResource(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	workflowID := strings.TrimSpace(c.Param("workflowId"))
	if workflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}
	var req continueCampaignAccountResourceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	workflow, workflowOK := h.campaignWorkflowByID(workspaceID, workflowID)
	accountNode, accountNodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodeAccountResource)
	accountArtifact, artifactOK := h.activeCampaignWorkflowArtifactLocked(workspaceID, workflowID, campaignWorkflowArtifactAccountResource)
	agentSession, agentSessionOK := h.loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, req.AgentSessionID)
	h.mu.RUnlock()
	if !workflowOK || !accountNodeOK || !artifactOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign account resource scan not found"})
		return
	}
	if workflow.Status == model.CampaignWorkflowCanceled || workflow.Status == model.CampaignWorkflowFailed || workflow.Status == model.CampaignWorkflowCompleted {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow cannot continue in current status"})
		return
	}
	if workflow.CurrentNodeKey != campaignWorkflowNodeAccountResource || accountNode.Status != model.CampaignWorkflowNodeWaitingUser {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow is not waiting for account resource continuation"})
		return
	}
	if strings.TrimSpace(req.AgentSessionID) != "" && !agentSessionOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	if agentSessionOK && !containsString(agentSession.AllowedActions, agentActionContinue) {
		c.JSON(http.StatusConflict, gin.H{"error": "agent session does not accept continue in current node"})
		return
	}

	selectedAccountIDs := campaignAccountSelectedIDsFromRequestOrArtifact(req.SelectedAccountIDs, accountArtifact.Content)
	if err := h.validateCampaignAccountSelection(workspaceID, selectedAccountIDs); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	now := time.Now().UTC()
	updatedAccountNode := accountNode
	updatedAccountNode.Status = model.CampaignWorkflowNodeCompleted
	updatedAccountNode.RequiresUserAction = false
	updatedAccountNode.ErrorMessage = ""
	updatedAccountNode.CompletedAt = &now
	updatedAccountNode.UpdatedAt = now

	nextNode := model.CampaignWorkflowNode{
		ID:          fmt.Sprintf("cwn_%d", now.UnixNano()+1),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeKey:     campaignWorkflowNodeContentPlan,
		NodeType:    "planning_placeholder",
		Title:       "内容规划",
		Status:      model.CampaignWorkflowNodePending,
		Input: map[string]any{
			"sourceNodeKey":      campaignWorkflowNodeAccountResource,
			"selectedAccountIds": selectedAccountIDs,
			"readiness":          accountArtifact.Content["readiness"],
		},
		Output:             map[string]any{},
		RequiresUserAction: false,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	updatedWorkflow := workflow
	updatedWorkflow.Status = model.CampaignWorkflowRunning
	updatedWorkflow.CurrentNodeKey = campaignWorkflowNodeContentPlan
	updatedWorkflow.UpdatedAt = now

	acceptedArtifact := accountArtifact
	acceptedArtifact.Status = model.CampaignWorkflowArtifactAccepted
	acceptedArtifact.Content = mergeAnyMaps(acceptedArtifact.Content, map[string]any{
		"selectedAccountIds": selectedAccountIDs,
	})

	actionOutput := map[string]any{
		"accepted":           true,
		"nextNodeKey":        campaignWorkflowNodeContentPlan,
		"selectedAccountIds": selectedAccountIDs,
		"readiness":          acceptedArtifact.Content["readiness"],
	}
	action := model.CampaignWorkflowAction{
		ID:          fmt.Sprintf("cwa_%d", now.UnixNano()),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeID:      accountNode.ID,
		ActorType:   model.CampaignWorkflowActorUser,
		ActorUserID: userID,
		ActionType:  campaignWorkflowActionAccountResourceContinue,
		Input:       map[string]any{"metadata": req.Metadata, "selectedAccountIds": req.SelectedAccountIDs},
		Output:      actionOutput,
		TargetType:  campaignWorkflowArtifactAccountResource,
		TargetID:    acceptedArtifact.ID,
		CreatedAt:   now,
	}

	if err := h.saveCampaignWorkflowNodeContinuation(c.Request.Context(), updatedWorkflow, updatedAccountNode, nextNode, action, acceptedArtifact); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign account resource continuation was not persisted"})
		return
	}

	agentMessages := []model.AgentMessage{}
	if agentSessionOK {
		userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, accountNode.ID, model.AgentMessageActorUser, model.AgentMessageAction, campaignAccountContinueLabel(accountArtifact.Content["readiness"]), actionOutput, agentActionContinue, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		systemMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, nextNode.ID, model.AgentMessageActorSystem, model.AgentMessageSystem, "账号资源已确认，流程已进入内容规划节点。", map[string]any{
			"currentNodeKey": campaignWorkflowNodeContentPlan,
			"allowedActions": campaignAgentContentPlanAllowedActions(),
		}, campaignWorkflowActionAccountResourceContinue, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, userMessage, systemMessage)
		if err := h.applyAgentSessionWorkflowState(c.Request.Context(), agentSession, model.AgentSessionActive, campaignWorkflowNodeContentPlan, campaignAgentContentPlanAllowedActions(), agentMessages...); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session was not persisted"})
			return
		}
		agentSession.Status = model.AgentSessionActive
		agentSession.CurrentNodeKey = campaignWorkflowNodeContentPlan
		agentSession.AllowedActions = campaignAgentContentPlanAllowedActions()
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.UpdatedAt = time.Now().UTC()
	}

	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(updatedWorkflow)
	h.replaceCampaignWorkflowNodeLocked(updatedAccountNode)
	h.replaceCampaignWorkflowNodeLocked(nextNode)
	h.replaceCampaignWorkflowArtifactLocked(acceptedArtifact)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
	h.mu.Unlock()

	response := campaignAccountResourceWorkflowResponse{
		Workflow:              updatedWorkflow,
		Node:                  nextNode,
		Action:                action,
		Artifact:              acceptedArtifact,
		AvailableAccounts:     campaignAccountCandidatesFromAny(acceptedArtifact.Content["availableAccounts"]),
		RecommendedAccountIDs: selectedAccountIDs,
		BlockedAccounts:       campaignAccountCandidatesFromAny(acceptedArtifact.Content["blockedAccounts"]),
		Readiness:             campaignAccountReadinessFromAny(acceptedArtifact.Content["readiness"]),
		Summary:               "账号资源已确认，流程已进入内容规划节点。",
		Warnings:              []string{},
	}
	if agentSessionOK {
		response.AgentSession = &agentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) CreateCampaignContentPlan(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	workflowID := strings.TrimSpace(c.Param("workflowId"))
	if workflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}
	var req createCampaignContentPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	workflow, workflowOK := h.campaignWorkflowByID(workspaceID, workflowID)
	contentNode, contentNodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodeContentPlan)
	knowledgeArtifact, knowledgeArtifactOK := h.acceptedCampaignWorkflowArtifactLocked(workspaceID, workflowID, campaignWorkflowArtifactKnowledgeContext)
	accountArtifact, accountArtifactOK := h.acceptedCampaignWorkflowArtifactLocked(workspaceID, workflowID, campaignWorkflowArtifactAccountResource)
	nextVersion := h.nextCampaignWorkflowArtifactVersion(workspaceID, workflowID, campaignWorkflowArtifactContentPlan)
	workspace, workspaceOK := h.workspaceByID(workspaceID)
	user, userOK := h.userByID(userID)
	agentSession, agentSessionOK := h.loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, req.AgentSessionID)
	h.mu.RUnlock()
	if !userOK {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}
	if !workspaceOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "workspace not found"})
		return
	}
	if !workflowOK || !contentNodeOK || !knowledgeArtifactOK || !accountArtifactOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign content plan prerequisites not found"})
		return
	}
	if workflow.Status == model.CampaignWorkflowCanceled || workflow.Status == model.CampaignWorkflowFailed || workflow.Status == model.CampaignWorkflowCompleted {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow cannot generate content plan in current status"})
		return
	}
	if workflow.CurrentNodeKey != campaignWorkflowNodeContentPlan || contentNode.Status != model.CampaignWorkflowNodePending {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow is not waiting for content plan generation"})
		return
	}
	if strings.TrimSpace(req.AgentSessionID) != "" && !agentSessionOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	if agentSessionOK && !containsString(agentSession.AllowedActions, agentActionRunContentPlan) {
		c.JSON(http.StatusConflict, gin.H{"error": "agent session does not accept content plan generation in current node"})
		return
	}

	now := time.Now().UTC()
	aiBrief := ai.CampaignGoalBrief{
		Objective:       workflow.Brief.Objective,
		TargetAudiences: workflow.Brief.TargetAudiences,
		Products:        workflow.Brief.Products,
		Period:          workflow.Brief.Period,
		SuccessMetrics:  workflow.Brief.SuccessMetrics,
	}
	contentPlanRequest := ai.CampaignContentPlanRequest{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Workspace: ai.WorkspaceContext{
			Name:     workspace.Name,
			Type:     workspace.Type,
			Industry: workspace.Industry,
			Language: workspace.Language,
			Tone:     workspace.Tone,
		},
		Brief:            aiBrief,
		KnowledgeContext: campaignContentPlanKnowledgeContextFromArtifact(knowledgeArtifact),
		AccountResource:  campaignContentPlanAccountResourceFromArtifact(accountArtifact),
	}
	result, generationID, err := h.generateCampaignContentPlan(c.Request.Context(), workspaceID, userID, workspace, contentPlanRequest, user, now)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "campaign content plan generation failed"})
		return
	}

	completedAt := time.Now().UTC()
	node := contentNode
	output := campaignContentPlanOutput(result, generationID)
	node.Status = model.CampaignWorkflowNodeWaitingUser
	node.Input = map[string]any{
		"brief":               workflow.Brief,
		"knowledgeArtifactId": knowledgeArtifact.ID,
		"accountArtifactId":   accountArtifact.ID,
	}
	node.Output = output
	node.ErrorMessage = ""
	node.RequiresUserAction = true
	if node.StartedAt == nil {
		node.StartedAt = &now
	}
	node.CompletedAt = nil
	node.UpdatedAt = completedAt

	updatedWorkflow := workflow
	updatedWorkflow.Status = model.CampaignWorkflowWaitingUser
	updatedWorkflow.CurrentNodeKey = campaignWorkflowNodeContentPlan
	updatedWorkflow.UpdatedAt = completedAt

	action := model.CampaignWorkflowAction{
		ID:                  fmt.Sprintf("cwa_%d", completedAt.UnixNano()),
		WorkspaceID:         workspaceID,
		WorkflowID:          workflowID,
		NodeID:              node.ID,
		ActorType:           model.CampaignWorkflowActorAI,
		ActionType:          campaignWorkflowActionContentPlanGenerated,
		Input:               map[string]any{"brief": workflow.Brief, "knowledgeArtifactId": knowledgeArtifact.ID, "accountArtifactId": accountArtifact.ID},
		Output:              output,
		TargetType:          campaignWorkflowArtifactContentPlan,
		GenerationRequestID: generationID,
		CreatedAt:           completedAt,
	}
	artifact := model.CampaignWorkflowArtifact{
		ID:                  fmt.Sprintf("cwf_%d", completedAt.UnixNano()),
		WorkspaceID:         workspaceID,
		WorkflowID:          workflowID,
		NodeID:              node.ID,
		ArtifactType:        campaignWorkflowArtifactContentPlan,
		Version:             nextVersion,
		Status:              model.CampaignWorkflowArtifactActive,
		Content:             output,
		SourceActionID:      action.ID,
		GenerationRequestID: generationID,
		CreatedByType:       model.CampaignWorkflowActorAI,
		CreatedAt:           completedAt,
	}

	if err := h.saveCampaignWorkflowRegeneration(c.Request.Context(), updatedWorkflow, node, action, artifact); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign content plan was not persisted"})
		return
	}

	agentMessages := []model.AgentMessage{}
	if agentSessionOK {
		userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, node.ID, model.AgentMessageActorUser, model.AgentMessageAction, "生成内容规划", map[string]any{
			"nodeKey": campaignWorkflowNodeContentPlan,
		}, agentActionRunContentPlan, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		aiMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, node.ID, model.AgentMessageActorAI, model.AgentMessageArtifact, campaignContentPlanMessageText(result.Plan), map[string]any{
			"plan":           result.Plan,
			"summary":        result.Plan.StrategySummary,
			"warnings":       result.Warnings,
			"artifactId":     artifact.ID,
			"allowedActions": campaignAgentContentPlanAllowedActions(),
		}, campaignWorkflowActionContentPlanGenerated, completedAt)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, userMessage, aiMessage)
		if err := h.applyAgentSessionWorkflowState(c.Request.Context(), agentSession, model.AgentSessionActive, campaignWorkflowNodeContentPlan, campaignAgentContentPlanAllowedActions(), agentMessages...); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session was not persisted"})
			return
		}
		agentSession.Status = model.AgentSessionActive
		agentSession.CurrentNodeKey = campaignWorkflowNodeContentPlan
		agentSession.AllowedActions = campaignAgentContentPlanAllowedActions()
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.UpdatedAt = time.Now().UTC()
	}

	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(updatedWorkflow)
	h.replaceCampaignWorkflowNodeLocked(node)
	h.supersedeCampaignWorkflowArtifactsLocked(workspaceID, workflowID, campaignWorkflowArtifactContentPlan)
	h.campaignWorkflowArtifacts = append(h.campaignWorkflowArtifacts, artifact)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
	h.mu.Unlock()

	response := campaignContentPlanWorkflowResponse{
		Workflow: updatedWorkflow,
		Node:     node,
		Action:   action,
		Artifact: artifact,
		Plan:     result.Plan,
		Summary:  result.Plan.StrategySummary,
		Warnings: result.Warnings,
	}
	if agentSessionOK {
		response.AgentSession = &agentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) ContinueCampaignContentPlan(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	workflowID := strings.TrimSpace(c.Param("workflowId"))
	if workflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}
	var req continueCampaignContentPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	workflow, workflowOK := h.campaignWorkflowByID(workspaceID, workflowID)
	contentNode, contentNodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodeContentPlan)
	contentArtifact, artifactOK := h.activeCampaignWorkflowArtifactLocked(workspaceID, workflowID, campaignWorkflowArtifactContentPlan)
	agentSession, agentSessionOK := h.loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, req.AgentSessionID)
	h.mu.RUnlock()
	if !workflowOK || !contentNodeOK || !artifactOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign content plan not found"})
		return
	}
	if workflow.Status == model.CampaignWorkflowCanceled || workflow.Status == model.CampaignWorkflowFailed || workflow.Status == model.CampaignWorkflowCompleted {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow cannot continue in current status"})
		return
	}
	if workflow.CurrentNodeKey != campaignWorkflowNodeContentPlan || contentNode.Status != model.CampaignWorkflowNodeWaitingUser {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow is not waiting for content plan continuation"})
		return
	}
	if strings.TrimSpace(req.AgentSessionID) != "" && !agentSessionOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	if agentSessionOK && !containsString(agentSession.AllowedActions, agentActionContinue) {
		c.JSON(http.StatusConflict, gin.H{"error": "agent session does not accept continue in current node"})
		return
	}

	now := time.Now().UTC()
	updatedContentNode := contentNode
	updatedContentNode.Status = model.CampaignWorkflowNodeCompleted
	updatedContentNode.RequiresUserAction = false
	updatedContentNode.ErrorMessage = ""
	updatedContentNode.CompletedAt = &now
	updatedContentNode.UpdatedAt = now

	nextNode := model.CampaignWorkflowNode{
		ID:          fmt.Sprintf("cwn_%d", now.UnixNano()+1),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeKey:     campaignWorkflowNodeContentMaterialization,
		NodeType:    "system_content_resource_materialization",
		Title:       "创建内容任务",
		Status:      model.CampaignWorkflowNodePending,
		Input: map[string]any{
			"sourceNodeKey":         campaignWorkflowNodeContentPlan,
			"contentPlanArtifactId": contentArtifact.ID,
			"contentPlanItemCount":  len(campaignContentPlanFromAny(contentArtifact.Content["plan"]).Items),
		},
		Output:             map[string]any{},
		RequiresUserAction: false,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	updatedWorkflow := workflow
	updatedWorkflow.Status = model.CampaignWorkflowRunning
	updatedWorkflow.CurrentNodeKey = campaignWorkflowNodeContentMaterialization
	updatedWorkflow.UpdatedAt = now

	acceptedArtifact := contentArtifact
	acceptedArtifact.Status = model.CampaignWorkflowArtifactAccepted

	actionOutput := map[string]any{
		"accepted":    true,
		"nextNodeKey": campaignWorkflowNodeContentMaterialization,
		"status":      updatedWorkflow.Status,
	}
	action := model.CampaignWorkflowAction{
		ID:          fmt.Sprintf("cwa_%d", now.UnixNano()),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeID:      contentNode.ID,
		ActorType:   model.CampaignWorkflowActorUser,
		ActorUserID: userID,
		ActionType:  campaignWorkflowActionContentPlanContinue,
		Input:       map[string]any{"metadata": req.Metadata},
		Output:      actionOutput,
		TargetType:  campaignWorkflowArtifactContentPlan,
		TargetID:    acceptedArtifact.ID,
		CreatedAt:   now,
	}

	if err := h.saveCampaignWorkflowNodeContinuation(c.Request.Context(), updatedWorkflow, updatedContentNode, nextNode, action, acceptedArtifact); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign content plan continuation was not persisted"})
		return
	}

	agentMessages := []model.AgentMessage{}
	if agentSessionOK {
		userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, contentNode.ID, model.AgentMessageActorUser, model.AgentMessageAction, "确认内容规划", actionOutput, agentActionContinue, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		systemMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, nextNode.ID, model.AgentMessageActorSystem, model.AgentMessageSystem, "内容规划已确认。下一步可以把规划落地为战役内容任务。", map[string]any{
			"currentNodeKey": campaignWorkflowNodeContentMaterialization,
			"allowedActions": campaignAgentContentMaterializationAllowedActions(),
		}, campaignWorkflowActionContentPlanContinue, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, userMessage, systemMessage)
		if err := h.applyAgentSessionWorkflowState(c.Request.Context(), agentSession, model.AgentSessionActive, campaignWorkflowNodeContentMaterialization, campaignAgentContentMaterializationAllowedActions(), agentMessages...); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session was not persisted"})
			return
		}
		agentSession.Status = model.AgentSessionActive
		agentSession.CurrentNodeKey = campaignWorkflowNodeContentMaterialization
		agentSession.AllowedActions = campaignAgentContentMaterializationAllowedActions()
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.UpdatedAt = time.Now().UTC()
	}

	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(updatedWorkflow)
	h.replaceCampaignWorkflowNodeLocked(updatedContentNode)
	h.replaceCampaignWorkflowNodeLocked(nextNode)
	h.replaceCampaignWorkflowArtifactLocked(acceptedArtifact)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
	h.mu.Unlock()

	plan := campaignContentPlanFromAny(acceptedArtifact.Content["plan"])
	response := campaignContentPlanWorkflowResponse{
		Workflow: updatedWorkflow,
		Node:     nextNode,
		Action:   action,
		Artifact: acceptedArtifact,
		Plan:     plan,
		Summary:  plan.StrategySummary,
		Warnings: stringSliceFromAny(acceptedArtifact.Content["warnings"]),
	}
	if agentSessionOK {
		response.AgentSession = &agentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) MaterializeCampaignContent(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	workflowID := strings.TrimSpace(c.Param("workflowId"))
	if workflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}
	var req materializeCampaignContentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	workflow, workflowOK := h.campaignWorkflowByID(workspaceID, workflowID)
	materializationNode, nodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodeContentMaterialization)
	contentArtifact, artifactOK := h.acceptedCampaignWorkflowArtifactLocked(workspaceID, workflowID, campaignWorkflowArtifactContentPlan)
	accountArtifact, accountArtifactOK := h.acceptedCampaignWorkflowArtifactLocked(workspaceID, workflowID, campaignWorkflowArtifactAccountResource)
	agentSession, agentSessionOK := h.loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, req.AgentSessionID)
	accountsSnapshot := append([]model.MediaAccount(nil), h.accounts...)
	topicsSnapshot := append([]model.CampaignTopic(nil), h.campaignTopics...)
	h.mu.RUnlock()
	if !workflowOK || !nodeOK || !artifactOK || !accountArtifactOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign content materialization prerequisites not found"})
		return
	}
	if workflow.Status == model.CampaignWorkflowCanceled || workflow.Status == model.CampaignWorkflowFailed || workflow.Status == model.CampaignWorkflowCompleted {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow cannot materialize content in current status"})
		return
	}
	if workflow.CurrentNodeKey != campaignWorkflowNodeContentMaterialization || materializationNode.Status != model.CampaignWorkflowNodePending {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow is not waiting for content materialization"})
		return
	}
	if strings.TrimSpace(req.AgentSessionID) != "" && !agentSessionOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	if agentSessionOK && !containsString(agentSession.AllowedActions, agentActionMaterializeContent) {
		c.JSON(http.StatusConflict, gin.H{"error": "agent session does not accept content materialization in current node"})
		return
	}

	plan := campaignContentPlanFromAny(contentArtifact.Content["plan"])
	if len(plan.Items) == 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign content plan has no items to materialize"})
		return
	}
	selectedAccountIDs := stringSliceFromAny(accountArtifact.Content["selectedAccountIds"])
	if len(selectedAccountIDs) == 0 {
		selectedAccountIDs = stringSliceFromAny(accountArtifact.Content["recommendedAccountIds"])
	}
	now := time.Now().UTC()
	campaign := campaignFromWorkflowPlan(workspaceID, workflow, plan, selectedAccountIDs, now)
	confirmationReq := campaignPlanConfirmationRequestFromContentPlan(workflow, contentArtifact, plan, campaign, selectedAccountIDs, req.Metadata)
	result, buildErr := buildCampaignPlanConfirmationWithLimits(workspaceID, userID, campaign, topicsSnapshot, accountsSnapshot, confirmationReq, campaignAgentContentMaterializationConfirmationLimits(), now)
	if buildErr != nil {
		c.JSON(buildErr.status, gin.H{"error": buildErr.message})
		return
	}

	updatedNode := materializationNode
	output := campaignContentMaterializationOutput(campaign, result)
	updatedNode.Status = model.CampaignWorkflowNodeCompleted
	updatedNode.Input = map[string]any{
		"contentPlanArtifactId": contentArtifact.ID,
		"selectedAccountIds":    selectedAccountIDs,
	}
	updatedNode.Output = output
	updatedNode.ErrorMessage = ""
	updatedNode.RequiresUserAction = false
	if updatedNode.StartedAt == nil {
		updatedNode.StartedAt = &now
	}
	updatedNode.CompletedAt = &now
	updatedNode.UpdatedAt = now

	updatedWorkflow := workflow
	updatedWorkflow.CampaignID = campaign.ID
	updatedWorkflow.Status = model.CampaignWorkflowRunning
	updatedWorkflow.CurrentNodeKey = campaignWorkflowNodeContentGeneration
	updatedWorkflow.UpdatedAt = now

	nextNode := model.CampaignWorkflowNode{
		ID:          fmt.Sprintf("cwn_%d", now.UnixNano()+1),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeKey:     campaignWorkflowNodeContentGeneration,
		NodeType:    "ai_content_generation",
		Title:       "生成正文草稿",
		Status:      model.CampaignWorkflowNodePending,
		Input: map[string]any{
			"campaignId":            campaign.ID,
			"calendarItemIds":       campaignCalendarItemIDs(result.calendarItems),
			"materializationNodeId": updatedNode.ID,
		},
		Output:             map[string]any{},
		RequiresUserAction: false,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	action := model.CampaignWorkflowAction{
		ID:          fmt.Sprintf("cwa_%d", now.UnixNano()),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeID:      updatedNode.ID,
		ActorType:   model.CampaignWorkflowActorSystem,
		ActorUserID: userID,
		ActionType:  campaignWorkflowActionContentMaterialized,
		Input:       map[string]any{"metadata": req.Metadata, "contentPlanArtifactId": contentArtifact.ID},
		Output:      output,
		TargetType:  campaignWorkflowArtifactContentMaterialization,
		CreatedAt:   now,
	}
	artifact := model.CampaignWorkflowArtifact{
		ID:              fmt.Sprintf("cwf_%d", now.UnixNano()),
		WorkspaceID:     workspaceID,
		WorkflowID:      workflowID,
		NodeID:          updatedNode.ID,
		ArtifactType:    campaignWorkflowArtifactContentMaterialization,
		Version:         1,
		Status:          model.CampaignWorkflowArtifactAccepted,
		Content:         output,
		SourceActionID:  action.ID,
		CreatedByType:   model.CampaignWorkflowActorSystem,
		CreatedByUserID: userID,
		CreatedAt:       now,
	}

	agentMessages := []model.AgentMessage{}
	if agentSessionOK {
		userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, updatedNode.ID, model.AgentMessageActorUser, model.AgentMessageAction, "创建内容任务", map[string]any{
			"contentPlanItemCount": len(plan.Items),
		}, agentActionMaterializeContent, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		systemMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, updatedNode.ID, model.AgentMessageActorSystem, model.AgentMessageArtifact, campaignContentMaterializationMessageText(result), map[string]any{
			"campaign":       campaign,
			"result":         campaignPlanConfirmationResponse(campaign.ID, result),
			"artifactId":     artifact.ID,
			"allowedActions": campaignAgentContentGenerationAllowedActions(),
		}, campaignWorkflowActionContentMaterialized, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, userMessage, systemMessage)
		agentSession.Status = model.AgentSessionActive
		agentSession.CurrentNodeKey = campaignWorkflowNodeContentGeneration
		agentSession.AllowedActions = campaignAgentContentGenerationAllowedActions()
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.UpdatedAt = now
	}

	if err := h.saveCampaignWorkflowContentMaterialization(c.Request.Context(), updatedWorkflow, updatedNode, &nextNode, action, artifact, campaign, result.topics, result.calendarItems, agentSessionIfOK(agentSession, agentSessionOK), agentMessages); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign content materialization was not persisted"})
		return
	}

	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(updatedWorkflow)
	h.replaceCampaignWorkflowNodeLocked(updatedNode)
	h.replaceCampaignWorkflowNodeLocked(nextNode)
	h.replaceCampaignWorkflowArtifactLocked(artifact)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
	h.replaceCampaignLocked(campaign)
	h.campaignTopics = append(h.campaignTopics, result.topics...)
	h.campaignCalendarItems = append(h.campaignCalendarItems, result.calendarItems...)
	if agentSessionOK {
		h.replaceAgentSessionLocked(agentSession)
		h.agentMessages = append(h.agentMessages, agentMessages...)
	}
	h.mu.Unlock()

	response := campaignContentMaterializationWorkflowResponse{
		Workflow: updatedWorkflow,
		Node:     updatedNode,
		Action:   action,
		Artifact: artifact,
		Campaign: campaign,
		Result:   campaignPlanConfirmationResponse(campaign.ID, result),
		Summary:  campaignContentMaterializationMessageText(result),
		Warnings: []string{},
	}
	if agentSessionOK {
		response.AgentSession = &agentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusCreated, response)
}

func (h *WorkspaceHandler) CreateCampaignContentGeneration(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	workflowID := strings.TrimSpace(c.Param("workflowId"))
	if workflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}
	var req createCampaignContentGenerationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	workflow, workflowOK := h.campaignWorkflowByID(workspaceID, workflowID)
	node, nodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodeContentGeneration)
	campaign, campaignOK := h.campaignByID(workspaceID, workflow.CampaignID)
	itemsSnapshot := filterCampaignCalendarItems(h.campaignCalendarItems, workspaceID, workflow.CampaignID)
	topicsSnapshot := filterCampaignTopics(h.campaignTopics, workspaceID, workflow.CampaignID)
	nextVersion := h.nextCampaignWorkflowArtifactVersion(workspaceID, workflowID, campaignWorkflowArtifactContentGeneration)
	agentSession, agentSessionOK := h.loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, req.AgentSessionID)
	h.mu.RUnlock()
	if !workflowOK || !nodeOK || !campaignOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign content generation prerequisites not found"})
		return
	}
	if workflow.Status == model.CampaignWorkflowCanceled || workflow.Status == model.CampaignWorkflowFailed || workflow.Status == model.CampaignWorkflowCompleted {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow cannot generate content in current status"})
		return
	}
	if workflow.CurrentNodeKey != campaignWorkflowNodeContentGeneration || node.Status != model.CampaignWorkflowNodePending {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow is not waiting for content generation"})
		return
	}
	if strings.TrimSpace(req.AgentSessionID) != "" && !agentSessionOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	if agentSessionOK && !containsString(agentSession.AllowedActions, agentActionGenerateContent) {
		c.JSON(http.StatusConflict, gin.H{"error": "agent session does not accept content generation in current node"})
		return
	}

	startedAt := time.Now().UTC()
	runningWorkflow := workflow
	runningWorkflow.Status = model.CampaignWorkflowRunning
	runningWorkflow.CurrentNodeKey = campaignWorkflowNodeContentGeneration
	runningWorkflow.UpdatedAt = startedAt
	runningNode := node
	runningNode.Status = model.CampaignWorkflowNodeRunning
	runningNode.Input = map[string]any{
		"campaignId":            campaign.ID,
		"calendarItemIds":       campaignCalendarItemIDs(itemsSnapshot),
		"knowledgeBaseIds":      uniqueStrings(cleanKeywords(req.KnowledgeBaseIDs)),
		"skillPackageVersionId": strings.TrimSpace(req.SkillPackageVersionID),
	}
	runningNode.Output = map[string]any{}
	runningNode.ErrorMessage = ""
	runningNode.RequiresUserAction = false
	if runningNode.StartedAt == nil {
		runningNode.StartedAt = &startedAt
	}
	runningNode.CompletedAt = nil
	runningNode.UpdatedAt = startedAt
	if err := h.saveCampaignWorkflowState(c.Request.Context(), runningWorkflow, runningNode); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign content generation state was not persisted"})
		return
	}
	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(runningWorkflow)
	h.replaceCampaignWorkflowNodeLocked(runningNode)
	h.mu.Unlock()
	workflow = runningWorkflow
	node = runningNode

	knowledgeBaseIDs := uniqueStrings(cleanKeywords(req.KnowledgeBaseIDs))
	generatedItems := []campaignGeneratedContentItem{}
	warnings := []string{}
	topicByID := map[string]model.CampaignTopic{}
	for _, topic := range topicsSnapshot {
		topicByID[topic.ID] = topic
	}
	for _, item := range itemsSnapshot {
		if strings.TrimSpace(item.ContentID) != "" {
			continue
		}
		if campaignCalendarItemGenerationBlocked(item.Status) {
			warnings = append(warnings, fmt.Sprintf("calendar_item_blocked:%s", item.ID))
			continue
		}
		topic, topicFound := topicByID[item.TopicID]
		keywords := campaignGenerationKeywords(nil, campaign, item, topic, topicFound)
		if len(keywords) == 0 {
			keywords = cleanKeywords([]string{item.Title, item.Brief, campaign.Goal})
		}
		result, generationErr := h.generateContentFromInput(c.Request.Context(), workspaceID, userID, contentGenerationInput{
			Keywords:              keywords,
			KeywordPrompt:         campaignGenerationKeywordPrompt("", campaign, item, topic, topicFound),
			ContentType:           defaultString(strings.TrimSpace(item.ContentType), ai.FormatGenericArticle),
			KnowledgeBaseIDs:      knowledgeBaseIDs,
			PublishFormatID:       item.ContentType,
			MediaAccountID:        item.MediaAccountID,
			SkillPackageVersionID: strings.TrimSpace(req.SkillPackageVersionID),
			AttributionMetadata: campaignContentGenerationAttributionMetadata(campaign, item, topic, topicFound, model.CampaignAttributionMetadata{
				Source:                "campaign_agent",
				EntryPoint:            "content_generation",
				RequestID:             "campaign-agent-content-generation.v1",
				SkillPackageVersionID: strings.TrimSpace(req.SkillPackageVersionID),
				KnowledgeBaseIDs:      knowledgeBaseIDs,
			}),
			CampaignContext: campaignGenerationContext(campaign, item, topic, topicFound, item.MediaAccountID),
		})
		if generationErr != nil {
			if stateErr := h.markCampaignContentGenerationRetryable(c.Request.Context(), workflow, node, generationErr.message); stateErr != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign content generation retry state was not persisted"})
				return
			}
			c.JSON(generationErr.status, gin.H{"error": generationErr.message})
			return
		}
		generatedItems = append(generatedItems, campaignGeneratedContentItem{CalendarItem: item, Content: result.Content, Trace: result.Trace})
	}
	if len(generatedItems) == 0 {
		if stateErr := h.markCampaignContentGenerationRetryable(c.Request.Context(), workflow, node, "no campaign calendar items require content generation"); stateErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign content generation retry state was not persisted"})
			return
		}
		c.JSON(http.StatusConflict, gin.H{"error": "no campaign calendar items require content generation"})
		return
	}

	now := time.Now().UTC()
	output := campaignContentGenerationOutput(generatedItems, warnings)
	updatedNode := node
	updatedNode.Status = model.CampaignWorkflowNodeWaitingUser
	updatedNode.Input = map[string]any{
		"campaignId":            campaign.ID,
		"calendarItemIds":       campaignCalendarItemIDs(itemsSnapshot),
		"knowledgeBaseIds":      knowledgeBaseIDs,
		"skillPackageVersionId": strings.TrimSpace(req.SkillPackageVersionID),
	}
	updatedNode.Output = output
	updatedNode.ErrorMessage = ""
	updatedNode.RequiresUserAction = true
	if updatedNode.StartedAt == nil {
		updatedNode.StartedAt = &now
	}
	updatedNode.CompletedAt = nil
	updatedNode.UpdatedAt = now

	updatedWorkflow := workflow
	updatedWorkflow.Status = model.CampaignWorkflowWaitingUser
	updatedWorkflow.CurrentNodeKey = campaignWorkflowNodeContentGeneration
	updatedWorkflow.UpdatedAt = now
	action := model.CampaignWorkflowAction{
		ID:          fmt.Sprintf("cwa_%d", now.UnixNano()),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeID:      updatedNode.ID,
		ActorType:   model.CampaignWorkflowActorAI,
		ActionType:  campaignWorkflowActionContentGenerationGenerated,
		Input:       updatedNode.Input,
		Output:      output,
		TargetType:  campaignWorkflowArtifactContentGeneration,
		CreatedAt:   now,
	}
	artifact := model.CampaignWorkflowArtifact{
		ID:             fmt.Sprintf("cwf_%d", now.UnixNano()),
		WorkspaceID:    workspaceID,
		WorkflowID:     workflowID,
		NodeID:         updatedNode.ID,
		ArtifactType:   campaignWorkflowArtifactContentGeneration,
		Version:        nextVersion,
		Status:         model.CampaignWorkflowArtifactActive,
		Content:        output,
		SourceActionID: action.ID,
		CreatedByType:  model.CampaignWorkflowActorAI,
		CreatedAt:      now,
	}

	agentMessages := []model.AgentMessage{}
	if agentSessionOK {
		userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, updatedNode.ID, model.AgentMessageActorUser, model.AgentMessageAction, "生成正文草稿", map[string]any{"calendarItemCount": len(generatedItems)}, agentActionGenerateContent, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		aiMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, updatedNode.ID, model.AgentMessageActorAI, model.AgentMessageArtifact, campaignContentGenerationMessageText(generatedItems), map[string]any{
			"generatedItems": generatedItems,
			"artifactId":     artifact.ID,
			"allowedActions": campaignAgentContentGenerationAllowedActions(),
		}, campaignWorkflowActionContentGenerationGenerated, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, userMessage, aiMessage)
		if err := h.applyAgentSessionWorkflowState(c.Request.Context(), agentSession, model.AgentSessionActive, campaignWorkflowNodeContentGeneration, campaignAgentContentGenerationAllowedActions(), agentMessages...); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session was not persisted"})
			return
		}
		agentSession.Status = model.AgentSessionActive
		agentSession.CurrentNodeKey = campaignWorkflowNodeContentGeneration
		agentSession.AllowedActions = campaignAgentContentGenerationAllowedActions()
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.UpdatedAt = time.Now().UTC()
	}
	if err := h.saveCampaignWorkflowRegeneration(c.Request.Context(), updatedWorkflow, updatedNode, action, artifact); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign content generation was not persisted"})
		return
	}
	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(updatedWorkflow)
	h.replaceCampaignWorkflowNodeLocked(updatedNode)
	h.supersedeCampaignWorkflowArtifactsLocked(workspaceID, workflowID, campaignWorkflowArtifactContentGeneration)
	h.campaignWorkflowArtifacts = append(h.campaignWorkflowArtifacts, artifact)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
	h.mu.Unlock()

	response := campaignContentGenerationWorkflowResponse{
		Workflow:          updatedWorkflow,
		Node:              updatedNode,
		Action:            action,
		Artifact:          artifact,
		GeneratedItems:    generatedItems,
		CalendarItemCount: len(generatedItems),
		Summary:           campaignContentGenerationMessageText(generatedItems),
		Warnings:          warnings,
	}
	if agentSessionOK {
		response.AgentSession = &agentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) markCampaignContentGenerationRetryable(ctx context.Context, workflow model.CampaignWorkflow, node model.CampaignWorkflowNode, message string) error {
	now := time.Now().UTC()
	updatedWorkflow := workflow
	updatedWorkflow.Status = model.CampaignWorkflowRunning
	updatedWorkflow.CurrentNodeKey = campaignWorkflowNodeContentGeneration
	updatedWorkflow.UpdatedAt = now

	updatedNode := node
	updatedNode.Status = model.CampaignWorkflowNodePending
	updatedNode.Output = map[string]any{}
	updatedNode.ErrorMessage = strings.TrimSpace(message)
	updatedNode.RequiresUserAction = false
	updatedNode.StartedAt = nil
	updatedNode.CompletedAt = nil
	updatedNode.UpdatedAt = now

	if err := h.saveCampaignWorkflowState(context.WithoutCancel(ctx), updatedWorkflow, updatedNode); err != nil {
		return err
	}
	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(updatedWorkflow)
	h.replaceCampaignWorkflowNodeLocked(updatedNode)
	h.mu.Unlock()
	return nil
}

func (h *WorkspaceHandler) ConfirmCampaignContentGeneration(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	workflowID := strings.TrimSpace(c.Param("workflowId"))
	if workflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}
	var req confirmCampaignContentGenerationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	workflow, workflowOK := h.campaignWorkflowByID(workspaceID, workflowID)
	node, nodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodeContentGeneration)
	artifact, artifactOK := h.activeCampaignWorkflowArtifactLocked(workspaceID, workflowID, campaignWorkflowArtifactContentGeneration)
	agentSession, agentSessionOK := h.loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, req.AgentSessionID)
	h.mu.RUnlock()
	if !workflowOK || !nodeOK || !artifactOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign content generation not found"})
		return
	}
	if workflow.Status == model.CampaignWorkflowCanceled || workflow.Status == model.CampaignWorkflowFailed || workflow.Status == model.CampaignWorkflowCompleted {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow cannot confirm content in current status"})
		return
	}
	if workflow.CurrentNodeKey != campaignWorkflowNodeContentGeneration || node.Status != model.CampaignWorkflowNodeWaitingUser {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow is not waiting for content confirmation"})
		return
	}
	if strings.TrimSpace(req.AgentSessionID) != "" && !agentSessionOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	if agentSessionOK && !containsString(agentSession.AllowedActions, agentActionConfirmContent) {
		c.JSON(http.StatusConflict, gin.H{"error": "agent session does not accept content confirmation in current node"})
		return
	}

	generatedItems := campaignGeneratedContentItemsFromAny(artifact.Content["generatedItems"])
	if len(generatedItems) == 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign content generation artifact has no generated items"})
		return
	}
	now := time.Now().UTC()
	updatedItems := make([]model.CampaignCalendarItem, 0, len(generatedItems))
	h.mu.RLock()
	for _, generated := range generatedItems {
		latest, found := h.campaignCalendarItemByID(workspaceID, workflow.CampaignID, generated.CalendarItem.ID)
		if !found {
			h.mu.RUnlock()
			c.JSON(http.StatusNotFound, gin.H{"error": "campaign calendar item not found"})
			return
		}
		if strings.TrimSpace(latest.ContentID) != "" {
			h.mu.RUnlock()
			c.JSON(http.StatusConflict, gin.H{"error": "calendar item already has content"})
			return
		}
		if strings.TrimSpace(latest.PublishScheduleID) != "" || strings.TrimSpace(latest.PublishJobID) != "" {
			h.mu.RUnlock()
			c.JSON(http.StatusConflict, gin.H{"error": "calendar item already has publish links"})
			return
		}
		if campaignCalendarItemGenerationBlocked(latest.Status) {
			h.mu.RUnlock()
			c.JSON(http.StatusConflict, gin.H{"error": "calendar item status does not allow content confirmation"})
			return
		}
		if !hasContent(h.contents, workspaceID, generated.Content.ID) {
			h.mu.RUnlock()
			c.JSON(http.StatusNotFound, gin.H{"error": "generated content not found"})
			return
		}
		updated := latest
		updated.ContentID = generated.Content.ID
		if updated.ApprovalRequired {
			updated.Status = model.CampaignCalendarReview
			updated.ApprovalStatus = "approved"
		} else {
			updated.Status = model.CampaignCalendarDrafting
			updated.ApprovalStatus = "not_required"
		}
		updated.Metadata = mergeAnyMaps(nonNilMap(updated.Metadata), map[string]any{
			"contentGenerationWorkflowId": workflowID,
			"contentGenerationArtifactId": artifact.ID,
			"contentId":                   generated.Content.ID,
			"contentConfirmedAt":          now.Format(time.RFC3339),
		})
		updated.UpdatedAt = now
		updatedItems = append(updatedItems, updated)
	}
	h.mu.RUnlock()

	updatedNode := node
	updatedNode.Status = model.CampaignWorkflowNodeCompleted
	updatedNode.RequiresUserAction = false
	updatedNode.ErrorMessage = ""
	updatedNode.CompletedAt = &now
	updatedNode.UpdatedAt = now
	acceptedArtifact := artifact
	acceptedArtifact.Status = model.CampaignWorkflowArtifactAccepted

	nextNode := model.CampaignWorkflowNode{
		ID:          fmt.Sprintf("cwn_%d", now.UnixNano()+1),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeKey:     campaignWorkflowNodePublishPlan,
		NodeType:    "system_publish_plan_generation",
		Title:       "生成发布计划",
		Status:      model.CampaignWorkflowNodePending,
		Input: map[string]any{
			"campaignId":      workflow.CampaignID,
			"calendarItemIds": campaignCalendarItemIDs(updatedItems),
		},
		Output:             map[string]any{},
		RequiresUserAction: false,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	updatedWorkflow := workflow
	updatedWorkflow.Status = model.CampaignWorkflowRunning
	updatedWorkflow.CurrentNodeKey = campaignWorkflowNodePublishPlan
	updatedWorkflow.UpdatedAt = now
	output := campaignContentGenerationConfirmedOutput(updatedItems)
	action := model.CampaignWorkflowAction{
		ID:          fmt.Sprintf("cwa_%d", now.UnixNano()),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeID:      updatedNode.ID,
		ActorType:   model.CampaignWorkflowActorUser,
		ActorUserID: userID,
		ActionType:  campaignWorkflowActionContentGenerationConfirm,
		Input:       map[string]any{"metadata": req.Metadata},
		Output:      output,
		TargetType:  campaignWorkflowArtifactContentGeneration,
		TargetID:    acceptedArtifact.ID,
		CreatedAt:   now,
	}

	agentMessages := []model.AgentMessage{}
	if agentSessionOK {
		userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, updatedNode.ID, model.AgentMessageActorUser, model.AgentMessageAction, "确认正文草稿", output, agentActionConfirmContent, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		systemMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, nextNode.ID, model.AgentMessageActorSystem, model.AgentMessageSystem, "正文草稿已绑定到内容任务。下一步可以生成发布计划。", map[string]any{
			"allowedActions": campaignAgentPublishPlanAllowedActions(),
		}, campaignWorkflowActionContentGenerationConfirm, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, userMessage, systemMessage)
		agentSession.Status = model.AgentSessionActive
		agentSession.CurrentNodeKey = campaignWorkflowNodePublishPlan
		agentSession.AllowedActions = campaignAgentPublishPlanAllowedActions()
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.UpdatedAt = now
	}
	if err := h.saveCampaignWorkflowContentGenerationConfirmation(c.Request.Context(), updatedWorkflow, updatedNode, nextNode, action, acceptedArtifact, updatedItems, agentSessionIfOK(agentSession, agentSessionOK), agentMessages); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign content generation confirmation was not persisted"})
		return
	}
	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(updatedWorkflow)
	h.replaceCampaignWorkflowNodeLocked(updatedNode)
	h.replaceCampaignWorkflowNodeLocked(nextNode)
	h.replaceCampaignWorkflowArtifactLocked(acceptedArtifact)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
	for _, updated := range updatedItems {
		for index := range h.campaignCalendarItems {
			if h.campaignCalendarItems[index].WorkspaceID == workspaceID && h.campaignCalendarItems[index].CampaignID == workflow.CampaignID && h.campaignCalendarItems[index].ID == updated.ID {
				h.campaignCalendarItems[index] = updated
				break
			}
		}
	}
	if agentSessionOK {
		h.replaceAgentSessionLocked(agentSession)
		h.agentMessages = append(h.agentMessages, agentMessages...)
	}
	h.mu.Unlock()

	response := campaignContentGenerationWorkflowResponse{
		Workflow:          updatedWorkflow,
		Node:              nextNode,
		Action:            action,
		Artifact:          acceptedArtifact,
		GeneratedItems:    generatedItems,
		CalendarItemCount: len(updatedItems),
		Summary:           campaignContentGenerationConfirmedMessageText(updatedItems),
		Warnings:          []string{},
	}
	if agentSessionOK {
		response.AgentSession = &agentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) CreateCampaignPublishPlan(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	workflowID := strings.TrimSpace(c.Param("workflowId"))
	if workflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}
	var req createCampaignPublishPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	workflow, workflowOK := h.campaignWorkflowByID(workspaceID, workflowID)
	node, nodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodePublishPlan)
	campaign, campaignOK := h.campaignByID(workspaceID, workflow.CampaignID)
	itemsSnapshot := filterCampaignCalendarItems(h.campaignCalendarItems, workspaceID, workflow.CampaignID)
	nextVersion := h.nextCampaignWorkflowArtifactVersion(workspaceID, workflowID, campaignWorkflowArtifactPublishPlan)
	agentSession, agentSessionOK := h.loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, req.AgentSessionID)
	h.mu.RUnlock()
	if !workflowOK || !nodeOK || !campaignOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign publish plan prerequisites not found"})
		return
	}
	if workflow.Status == model.CampaignWorkflowCanceled || workflow.Status == model.CampaignWorkflowFailed || workflow.Status == model.CampaignWorkflowCompleted {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow cannot generate publish plan in current status"})
		return
	}
	if workflow.CurrentNodeKey != campaignWorkflowNodePublishPlan || node.Status != model.CampaignWorkflowNodePending {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow is not waiting for publish plan generation"})
		return
	}
	if strings.TrimSpace(req.AgentSessionID) != "" && !agentSessionOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	if agentSessionOK && !containsString(agentSession.AllowedActions, agentActionGeneratePublishPlan) {
		c.JSON(http.StatusConflict, gin.H{"error": "agent session does not accept publish plan generation in current node"})
		return
	}

	now := time.Now().UTC()
	planItems := campaignPublishPlanDraftItems(campaign, itemsSnapshot, now)
	readyCount := 0
	warnings := []string{}
	for _, item := range planItems {
		if item.Ready {
			readyCount++
		} else {
			warnings = append(warnings, fmt.Sprintf("publish_plan_blocked:%s", item.CalendarItemID))
		}
	}
	output := campaignPublishPlanOutput(planItems, warnings)
	updatedNode := node
	updatedNode.Status = model.CampaignWorkflowNodeWaitingUser
	updatedNode.Input = map[string]any{"campaignId": campaign.ID, "calendarItemIds": campaignCalendarItemIDs(itemsSnapshot)}
	updatedNode.Output = output
	updatedNode.ErrorMessage = ""
	updatedNode.RequiresUserAction = true
	if updatedNode.StartedAt == nil {
		updatedNode.StartedAt = &now
	}
	updatedNode.CompletedAt = nil
	updatedNode.UpdatedAt = now
	updatedWorkflow := workflow
	updatedWorkflow.Status = model.CampaignWorkflowWaitingUser
	updatedWorkflow.CurrentNodeKey = campaignWorkflowNodePublishPlan
	updatedWorkflow.UpdatedAt = now
	action := model.CampaignWorkflowAction{
		ID:          fmt.Sprintf("cwa_%d", now.UnixNano()),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeID:      updatedNode.ID,
		ActorType:   model.CampaignWorkflowActorSystem,
		ActionType:  campaignWorkflowActionPublishPlanGenerated,
		Input:       updatedNode.Input,
		Output:      output,
		TargetType:  campaignWorkflowArtifactPublishPlan,
		CreatedAt:   now,
	}
	artifact := model.CampaignWorkflowArtifact{
		ID:             fmt.Sprintf("cwf_%d", now.UnixNano()),
		WorkspaceID:    workspaceID,
		WorkflowID:     workflowID,
		NodeID:         updatedNode.ID,
		ArtifactType:   campaignWorkflowArtifactPublishPlan,
		Version:        nextVersion,
		Status:         model.CampaignWorkflowArtifactActive,
		Content:        output,
		SourceActionID: action.ID,
		CreatedByType:  model.CampaignWorkflowActorSystem,
		CreatedAt:      now,
	}
	agentMessages := []model.AgentMessage{}
	if agentSessionOK {
		userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, updatedNode.ID, model.AgentMessageActorUser, model.AgentMessageAction, "生成发布计划", map[string]any{"readyCount": readyCount}, agentActionGeneratePublishPlan, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		systemMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, updatedNode.ID, model.AgentMessageActorSystem, model.AgentMessageArtifact, campaignPublishPlanMessageText(planItems), map[string]any{
			"planItems":      planItems,
			"artifactId":     artifact.ID,
			"allowedActions": campaignAgentPublishPlanAllowedActions(),
		}, campaignWorkflowActionPublishPlanGenerated, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, userMessage, systemMessage)
		if err := h.applyAgentSessionWorkflowState(c.Request.Context(), agentSession, model.AgentSessionActive, campaignWorkflowNodePublishPlan, campaignAgentPublishPlanAllowedActions(), agentMessages...); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session was not persisted"})
			return
		}
		agentSession.Status = model.AgentSessionActive
		agentSession.CurrentNodeKey = campaignWorkflowNodePublishPlan
		agentSession.AllowedActions = campaignAgentPublishPlanAllowedActions()
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.UpdatedAt = time.Now().UTC()
	}
	if err := h.saveCampaignWorkflowRegeneration(c.Request.Context(), updatedWorkflow, updatedNode, action, artifact); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign publish plan was not persisted"})
		return
	}
	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(updatedWorkflow)
	h.replaceCampaignWorkflowNodeLocked(updatedNode)
	h.supersedeCampaignWorkflowArtifactsLocked(workspaceID, workflowID, campaignWorkflowArtifactPublishPlan)
	h.campaignWorkflowArtifacts = append(h.campaignWorkflowArtifacts, artifact)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
	h.mu.Unlock()

	response := campaignPublishPlanWorkflowResponse{
		Workflow:  updatedWorkflow,
		Node:      updatedNode,
		Action:    action,
		Artifact:  artifact,
		PlanItems: planItems,
		Summary:   campaignPublishPlanMessageText(planItems),
		Warnings:  warnings,
	}
	if agentSessionOK {
		response.AgentSession = &agentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) ConfirmCampaignPublishPlan(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	workflowID := strings.TrimSpace(c.Param("workflowId"))
	if workflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}
	var req confirmCampaignPublishPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	workflow, workflowOK := h.campaignWorkflowByID(workspaceID, workflowID)
	node, nodeOK := h.campaignWorkflowNodeByKey(workspaceID, workflowID, campaignWorkflowNodePublishPlan)
	artifact, artifactOK := h.activeCampaignWorkflowArtifactLocked(workspaceID, workflowID, campaignWorkflowArtifactPublishPlan)
	campaign, campaignOK := h.campaignByID(workspaceID, workflow.CampaignID)
	agentSession, agentSessionOK := h.loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, req.AgentSessionID)
	h.mu.RUnlock()
	if !workflowOK || !nodeOK || !artifactOK || !campaignOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign publish plan not found"})
		return
	}
	if workflow.Status == model.CampaignWorkflowCanceled || workflow.Status == model.CampaignWorkflowFailed || workflow.Status == model.CampaignWorkflowCompleted {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow cannot confirm publish plan in current status"})
		return
	}
	if workflow.CurrentNodeKey != campaignWorkflowNodePublishPlan || node.Status != model.CampaignWorkflowNodeWaitingUser {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign workflow is not waiting for publish plan confirmation"})
		return
	}
	if strings.TrimSpace(req.AgentSessionID) != "" && !agentSessionOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	if agentSessionOK && !containsString(agentSession.AllowedActions, agentActionConfirmPublishPlan) {
		c.JSON(http.StatusConflict, gin.H{"error": "agent session does not accept publish plan confirmation in current node"})
		return
	}

	planItems := campaignPublishPlanDraftItemsFromAny(artifact.Content["planItems"])
	if len(planItems) == 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign publish plan artifact has no plan items"})
		return
	}
	now := time.Now().UTC()
	materialized := []campaignPublishMaterializedItem{}
	schedules := []model.PublishSchedule{}
	jobs := []model.PublishJob{}
	updatedItems := []model.CampaignCalendarItem{}
	h.mu.RLock()
	for index, draft := range planItems {
		if !draft.Ready {
			continue
		}
		item, found := h.campaignCalendarItemByID(workspaceID, campaign.ID, draft.CalendarItemID)
		if !found {
			h.mu.RUnlock()
			c.JSON(http.StatusNotFound, gin.H{"error": "campaign calendar item not found"})
			return
		}
		if strings.TrimSpace(item.ContentID) == "" || item.ContentID != draft.ContentID {
			h.mu.RUnlock()
			c.JSON(http.StatusConflict, gin.H{"error": "calendar item content has changed"})
			return
		}
		if strings.TrimSpace(item.PublishScheduleID) != "" || strings.TrimSpace(item.PublishJobID) != "" {
			h.mu.RUnlock()
			c.JSON(http.StatusConflict, gin.H{"error": "calendar item already has publish links"})
			return
		}
		if campaignCalendarItemPublishLinkBlocked(item.Status) {
			h.mu.RUnlock()
			c.JSON(http.StatusConflict, gin.H{"error": "calendar item status does not allow publish scheduling"})
			return
		}
		if item.ApprovalRequired && strings.TrimSpace(item.ApprovalStatus) != "approved" {
			h.mu.RUnlock()
			c.JSON(http.StatusConflict, gin.H{"error": "calendar item approval is required before scheduling"})
			return
		}
		nextRunAt := draft.NextRunAt.UTC()
		if !campaignPublishLinkTimeInBounds(nextRunAt, campaign.StartAt, campaign.EndAt) {
			h.mu.RUnlock()
			c.JSON(http.StatusBadRequest, gin.H{"error": "nextRunAt is outside campaign window"})
			return
		}
		if !campaignPublishLinkTimeInBounds(nextRunAt, item.PublishWindowStartAt, item.PublishWindowEndAt) {
			h.mu.RUnlock()
			c.JSON(http.StatusBadRequest, gin.H{"error": "nextRunAt is outside item publish window"})
			return
		}
		account, accountOK := h.mediaAccountByID(workspaceID, draft.MediaAccountID)
		if !accountOK {
			h.mu.RUnlock()
			c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
			return
		}
		if len(campaign.MediaAccountIDs) > 0 && !containsString(campaign.MediaAccountIDs, account.ID) {
			h.mu.RUnlock()
			c.JSON(http.StatusBadRequest, gin.H{"error": "mediaAccountId is outside campaign scope"})
			return
		}
		if strings.TrimSpace(item.Channel) != "" && len(campaign.Channels) > 0 && !containsString(campaign.Channels, strings.TrimSpace(item.Channel)) {
			h.mu.RUnlock()
			c.JSON(http.StatusBadRequest, gin.H{"error": "channel is outside campaign scope"})
			return
		}
		platform, _ := h.mediaPlatformByID(account.PlatformID)
		schedule := model.PublishSchedule{
			ID:             fmt.Sprintf("sch_%d_%d", now.UnixNano(), index+1),
			WorkspaceID:    workspaceID,
			Name:           defaultString(strings.TrimSpace(draft.Title), defaultString(strings.TrimSpace(item.Title), "战役发布计划")),
			ContentID:      item.ContentID,
			MediaAccountID: account.ID,
			Frequency:      draft.Frequency,
			NextRunAt:      nextRunAt,
			Enabled:        true,
			CreatedAt:      now,
		}
		job := model.PublishJob{
			ID:             fmt.Sprintf("job_%d_%d", now.UnixNano(), index+1),
			WorkspaceID:    workspaceID,
			ScheduleID:     schedule.ID,
			ContentID:      item.ContentID,
			MediaAccountID: account.ID,
			Status:         model.PublishJobQueued,
			ScheduledAt:    schedule.NextRunAt,
			LastMessage:    "Waiting for scheduled publish window.",
			AttributionMetadata: campaignPublishLinkJobAttributionMetadata(item.ContentID, account.ID, platform.ID, schedule.ID, campaign, item, model.CampaignTopic{}, false, model.CampaignAttributionMetadata{
				Source:     "campaign_agent",
				EntryPoint: "publish_plan_confirmation",
				RequestID:  "campaign-agent-publish-plan.v1",
			}, now),
		}
		updated := item
		updated.PublishScheduleID = schedule.ID
		updated.PublishJobID = job.ID
		updated.MediaAccountID = account.ID
		updated.Status = model.CampaignCalendarScheduled
		updated.Metadata = campaignCalendarItemPublishLinkMetadata(item.Metadata, req.Metadata, model.CampaignAttributionMetadata{
			Source:     "campaign_agent",
			EntryPoint: "publish_plan_confirmation",
			RequestID:  "campaign-agent-publish-plan.v1",
		}, schedule.ID, job.ID, now)
		updated.UpdatedAt = now
		schedules = append(schedules, schedule)
		jobs = append(jobs, job)
		updatedItems = append(updatedItems, updated)
		materialized = append(materialized, campaignPublishMaterializedItem{CalendarItem: updated, Schedule: schedule, Job: job})
	}
	h.mu.RUnlock()
	if len(materialized) == 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign publish plan has no ready items"})
		return
	}
	updatedNode := node
	updatedNode.Status = model.CampaignWorkflowNodeCompleted
	updatedNode.RequiresUserAction = false
	updatedNode.ErrorMessage = ""
	updatedNode.CompletedAt = &now
	updatedNode.UpdatedAt = now
	acceptedArtifact := artifact
	acceptedArtifact.Status = model.CampaignWorkflowArtifactAccepted
	output := campaignPublishMaterializationOutput(materialized)
	updatedNode.Output = output
	updatedWorkflow := workflow
	updatedWorkflow.Status = model.CampaignWorkflowCompleted
	updatedWorkflow.CurrentNodeKey = campaignWorkflowNodePublishPlan
	updatedWorkflow.UpdatedAt = now
	action := model.CampaignWorkflowAction{
		ID:          fmt.Sprintf("cwa_%d", now.UnixNano()),
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		NodeID:      updatedNode.ID,
		ActorType:   model.CampaignWorkflowActorUser,
		ActorUserID: userID,
		ActionType:  campaignWorkflowActionPublishPlanConfirm,
		Input:       map[string]any{"metadata": req.Metadata},
		Output:      output,
		TargetType:  campaignWorkflowArtifactPublishPlan,
		TargetID:    acceptedArtifact.ID,
		CreatedAt:   now,
	}
	resultArtifact := model.CampaignWorkflowArtifact{
		ID:              fmt.Sprintf("cwf_%d", now.UnixNano()+1),
		WorkspaceID:     workspaceID,
		WorkflowID:      workflowID,
		NodeID:          updatedNode.ID,
		ArtifactType:    campaignWorkflowArtifactPublishMaterialization,
		Version:         1,
		Status:          model.CampaignWorkflowArtifactAccepted,
		Content:         output,
		SourceActionID:  action.ID,
		CreatedByType:   model.CampaignWorkflowActorSystem,
		CreatedByUserID: userID,
		CreatedAt:       now,
	}
	agentMessages := []model.AgentMessage{}
	if agentSessionOK {
		userMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, updatedNode.ID, model.AgentMessageActorUser, model.AgentMessageAction, "确认发布计划", output, agentActionConfirmPublishPlan, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		systemMessage, err := newAgentMessage(workspaceID, agentSession.ID, workflowID, updatedNode.ID, model.AgentMessageActorSystem, model.AgentMessageArtifact, campaignPublishMaterializationMessageText(materialized), map[string]any{
			"result":         materialized,
			"artifactId":     resultArtifact.ID,
			"allowedActions": campaignAgentTerminalAllowedActions(),
		}, campaignWorkflowActionPublishPlanConfirm, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		agentMessages = append(agentMessages, userMessage, systemMessage)
		agentSession.Status = model.AgentSessionCompleted
		agentSession.CurrentNodeKey = campaignWorkflowNodePublishPlan
		agentSession.AllowedActions = campaignAgentTerminalAllowedActions()
		agentSession.WindowState = model.AgentSessionWindowOpen
		agentSession.UpdatedAt = now
	}
	if err := h.saveCampaignWorkflowPublishMaterialization(c.Request.Context(), updatedWorkflow, updatedNode, action, []model.CampaignWorkflowArtifact{acceptedArtifact, resultArtifact}, schedules, jobs, updatedItems, agentSessionIfOK(agentSession, agentSessionOK), agentMessages); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign publish plan confirmation was not persisted"})
		return
	}
	h.mu.Lock()
	h.replaceCampaignWorkflowLocked(updatedWorkflow)
	h.replaceCampaignWorkflowNodeLocked(updatedNode)
	h.replaceCampaignWorkflowArtifactLocked(acceptedArtifact)
	h.replaceCampaignWorkflowArtifactLocked(resultArtifact)
	h.campaignWorkflowActions = append(h.campaignWorkflowActions, action)
	h.schedules = append(schedules, h.schedules...)
	h.jobs = append(jobs, h.jobs...)
	for _, updated := range updatedItems {
		for index := range h.campaignCalendarItems {
			if h.campaignCalendarItems[index].WorkspaceID == workspaceID && h.campaignCalendarItems[index].CampaignID == campaign.ID && h.campaignCalendarItems[index].ID == updated.ID {
				h.campaignCalendarItems[index] = updated
				break
			}
		}
	}
	if agentSessionOK {
		h.replaceAgentSessionLocked(agentSession)
		h.agentMessages = append(h.agentMessages, agentMessages...)
	}
	h.mu.Unlock()

	response := campaignPublishMaterializationWorkflowResponse{
		Workflow: updatedWorkflow,
		Node:     updatedNode,
		Action:   action,
		Artifact: resultArtifact,
		Result:   materialized,
		Summary:  campaignPublishMaterializationMessageText(materialized),
		Warnings: []string{},
	}
	if agentSessionOK {
		response.AgentSession = &agentSession
		response.AgentMessages = agentMessages
	}
	c.JSON(http.StatusCreated, response)
}

func (h *WorkspaceHandler) generateCampaignGoalBrief(ctx context.Context, workspaceID, userID string, workspace model.Workspace, goalInput string, user model.User, now time.Time) (ai.CampaignGoalBriefResult, string, error) {
	provider := h.aiConfig.CampaignGoalBriefProvider()
	result, err := provider.GenerateCampaignGoalBrief(ctx, ai.CampaignGoalBriefRequest{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Workspace: ai.WorkspaceContext{
			Name:     workspace.Name,
			Type:     workspace.Type,
			Industry: workspace.Industry,
			Language: workspace.Language,
			Tone:     workspace.Tone,
		},
		GoalInput: goalInput,
	})
	if err != nil {
		return ai.CampaignGoalBriefResult{}, "", err
	}
	generationID := fmt.Sprintf("gen_%d", now.UnixNano())
	h.recordGeneration(ctx, model.GenerationRequest{
		ID:            generationID,
		WorkspaceID:   workspaceID,
		UserID:        userID,
		Provider:      defaultString(strings.TrimSpace(result.Provider), provider.Name()),
		Model:         defaultString(strings.TrimSpace(result.Model), provider.Model()),
		ContentType:   "campaign_goal_brief",
		Keywords:      []string{goalInput},
		Prompt:        encodeJSON(result.Prompt),
		PromptVersion: defaultString(strings.TrimSpace(result.PromptVersion), ai.CampaignGoalBriefPromptVersion),
		RawOutput:     string(result.RawOutput),
		ParsedOutput:  encodeJSON(result.Brief),
		InputTokens:   result.TokenUsage.InputTokens,
		OutputTokens:  result.TokenUsage.OutputTokens,
		TotalTokens:   result.TokenUsage.TotalTokens,
		Status:        "succeeded",
		CreatedAt:     now,
	})
	h.recordAITokenUsage(ctx, h.buildAITokenUsageEventFromUsage(generationID, workspaceID, userID, provider.Name(), provider.Model(), result.TokenUsage, user, now))
	return result, generationID, nil
}

func (h *WorkspaceHandler) validateCampaignGoalBrief(ctx context.Context, workspaceID, userID string, workspace model.Workspace, originalGoalInput string, brief ai.CampaignGoalBrief, user model.User, now time.Time) (ai.CampaignGoalBriefValidationResult, string, error) {
	provider := h.aiConfig.CampaignGoalBriefProvider()
	result, err := provider.ValidateCampaignGoalBrief(ctx, ai.CampaignGoalBriefValidationRequest{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Workspace: ai.WorkspaceContext{
			Name:     workspace.Name,
			Type:     workspace.Type,
			Industry: workspace.Industry,
			Language: workspace.Language,
			Tone:     workspace.Tone,
		},
		OriginalGoalInput: originalGoalInput,
		Brief:             brief,
	})
	if err != nil {
		return ai.CampaignGoalBriefValidationResult{}, "", err
	}
	generationID := fmt.Sprintf("gen_%d", now.UnixNano())
	status := "succeeded"
	if !result.Valid {
		status = "failed"
	}
	h.recordGeneration(ctx, model.GenerationRequest{
		ID:            generationID,
		WorkspaceID:   workspaceID,
		UserID:        userID,
		Provider:      defaultString(strings.TrimSpace(result.Provider), provider.Name()),
		Model:         defaultString(strings.TrimSpace(result.Model), provider.Model()),
		ContentType:   "campaign_goal_brief_validation",
		Keywords:      []string{originalGoalInput},
		Prompt:        encodeJSON(result.Prompt),
		PromptVersion: defaultString(strings.TrimSpace(result.PromptVersion), ai.CampaignGoalBriefValidationPromptVersion),
		RawOutput:     string(result.RawOutput),
		ParsedOutput:  encodeJSON(result),
		InputTokens:   result.TokenUsage.InputTokens,
		OutputTokens:  result.TokenUsage.OutputTokens,
		TotalTokens:   result.TokenUsage.TotalTokens,
		Status:        status,
		ErrorMessage:  strings.Join(result.Issues, "; "),
		CreatedAt:     now,
	})
	h.recordAITokenUsage(ctx, h.buildAITokenUsageEventFromUsage(generationID, workspaceID, userID, provider.Name(), provider.Model(), result.TokenUsage, user, now))
	return result, generationID, nil
}

func (h *WorkspaceHandler) planCampaignKnowledgeRetrieval(ctx context.Context, workspaceID, userID string, workspace model.Workspace, brief ai.CampaignGoalBrief, user model.User, now time.Time) (ai.CampaignKnowledgeRetrievalPlanResult, string, error) {
	provider := h.aiConfig.CampaignKnowledgeContextProvider()
	result, err := provider.PlanCampaignKnowledgeRetrieval(ctx, ai.CampaignKnowledgeRetrievalPlanRequest{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Workspace: ai.WorkspaceContext{
			Name:     workspace.Name,
			Type:     workspace.Type,
			Industry: workspace.Industry,
			Language: workspace.Language,
			Tone:     workspace.Tone,
		},
		Brief: brief,
	})
	if err != nil {
		return ai.CampaignKnowledgeRetrievalPlanResult{}, "", err
	}
	generationID := fmt.Sprintf("gen_%d", now.UnixNano())
	h.recordGeneration(ctx, model.GenerationRequest{
		ID:            generationID,
		WorkspaceID:   workspaceID,
		UserID:        userID,
		Provider:      defaultString(strings.TrimSpace(result.Provider), provider.Name()),
		Model:         defaultString(strings.TrimSpace(result.Model), provider.Model()),
		ContentType:   "campaign_knowledge_retrieval_plan",
		Keywords:      campaignKnowledgeSearchTerms(mapAICampaignGoalBrief(brief), result.Plan),
		Prompt:        encodeJSON(result.Prompt),
		PromptVersion: defaultString(strings.TrimSpace(result.PromptVersion), ai.CampaignKnowledgeRetrievalPlanPromptVersion),
		RawOutput:     string(result.RawOutput),
		ParsedOutput:  encodeJSON(result.Plan),
		InputTokens:   result.TokenUsage.InputTokens,
		OutputTokens:  result.TokenUsage.OutputTokens,
		TotalTokens:   result.TokenUsage.TotalTokens,
		Status:        "succeeded",
		CreatedAt:     now,
	})
	h.recordAITokenUsage(ctx, h.buildAITokenUsageEventFromUsage(generationID, workspaceID, userID, provider.Name(), provider.Model(), result.TokenUsage, user, now))
	return result, generationID, nil
}

func (h *WorkspaceHandler) explainCampaignKnowledgeContext(ctx context.Context, workspaceID, userID string, workspace model.Workspace, brief ai.CampaignGoalBrief, plan ai.CampaignKnowledgeRetrievalPlan, candidates []ai.CampaignKnowledgeCandidate, user model.User, now time.Time) (ai.CampaignKnowledgeContextResult, string, error) {
	provider := h.aiConfig.CampaignKnowledgeContextProvider()
	result, err := provider.ExplainCampaignKnowledgeContext(ctx, ai.CampaignKnowledgeContextRequest{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Workspace: ai.WorkspaceContext{
			Name:     workspace.Name,
			Type:     workspace.Type,
			Industry: workspace.Industry,
			Language: workspace.Language,
			Tone:     workspace.Tone,
		},
		Brief:      brief,
		Plan:       plan,
		Candidates: candidates,
	})
	if err != nil {
		return ai.CampaignKnowledgeContextResult{}, "", err
	}
	generationID := fmt.Sprintf("gen_%d", now.UnixNano())
	h.recordGeneration(ctx, model.GenerationRequest{
		ID:                    generationID,
		WorkspaceID:           workspaceID,
		UserID:                userID,
		Provider:              defaultString(strings.TrimSpace(result.Provider), provider.Name()),
		Model:                 defaultString(strings.TrimSpace(result.Model), provider.Model()),
		ContentType:           "campaign_knowledge_context",
		Keywords:              campaignKnowledgeSearchTerms(mapAICampaignGoalBrief(brief), plan),
		Prompt:                encodeJSON(result.Prompt),
		PromptVersion:         defaultString(strings.TrimSpace(result.PromptVersion), ai.CampaignKnowledgeContextPromptVersion),
		RetrievedKnowledgeIDs: campaignKnowledgeCandidateChunkIDs(candidates),
		RawOutput:             string(result.RawOutput),
		ParsedOutput:          encodeJSON(result),
		InputTokens:           result.TokenUsage.InputTokens,
		OutputTokens:          result.TokenUsage.OutputTokens,
		TotalTokens:           result.TokenUsage.TotalTokens,
		Status:                "succeeded",
		CreatedAt:             now,
	})
	h.recordAITokenUsage(ctx, h.buildAITokenUsageEventFromUsage(generationID, workspaceID, userID, provider.Name(), provider.Model(), result.TokenUsage, user, now))
	return result, generationID, nil
}

func (h *WorkspaceHandler) generateCampaignContentPlan(ctx context.Context, workspaceID, userID string, workspace model.Workspace, req ai.CampaignContentPlanRequest, user model.User, now time.Time) (ai.CampaignContentPlanResult, string, error) {
	provider := h.aiConfig.CampaignContentPlanProvider()
	result, err := provider.GenerateCampaignContentPlan(ctx, req)
	if err != nil {
		return ai.CampaignContentPlanResult{}, "", err
	}
	generationID := fmt.Sprintf("gen_%d", now.UnixNano())
	h.recordGeneration(ctx, model.GenerationRequest{
		ID:            generationID,
		WorkspaceID:   workspaceID,
		UserID:        userID,
		Provider:      defaultString(strings.TrimSpace(result.Provider), provider.Name()),
		Model:         defaultString(strings.TrimSpace(result.Model), provider.Model()),
		ContentType:   "campaign_content_plan",
		Keywords:      campaignContentPlanKeywords(req.Brief),
		Prompt:        encodeJSON(result.Prompt),
		PromptVersion: defaultString(strings.TrimSpace(result.PromptVersion), ai.CampaignContentPlanPromptVersion),
		RawOutput:     string(result.RawOutput),
		ParsedOutput:  encodeJSON(result.Plan),
		InputTokens:   result.TokenUsage.InputTokens,
		OutputTokens:  result.TokenUsage.OutputTokens,
		TotalTokens:   result.TokenUsage.TotalTokens,
		Status:        "succeeded",
		CreatedAt:     now,
	})
	h.recordAITokenUsage(ctx, h.buildAITokenUsageEventFromUsage(generationID, workspaceID, userID, provider.Name(), provider.Model(), result.TokenUsage, user, now))
	return result, generationID, nil
}

func mapAICampaignGoalBrief(brief ai.CampaignGoalBrief) model.CampaignGoalBrief {
	return model.CampaignGoalBrief{
		Objective:       brief.Objective,
		TargetAudiences: append([]string{}, brief.TargetAudiences...),
		Products:        append([]string{}, brief.Products...),
		Period:          brief.Period,
		SuccessMetrics:  append([]string{}, brief.SuccessMetrics...),
	}
}

type campaignKnowledgeCandidateAccumulator struct {
	candidate       ai.CampaignKnowledgeCandidate
	seenChunks      map[string]bool
	seenEvidence    map[string]bool
	vectorEvidence  bool
	keywordEvidence bool
}

type campaignKnowledgeVectorSearchResult struct {
	hits       []campaignKnowledgeVectorHit
	warnings   []string
	provider   string
	model      string
	dimensions int
}

type campaignKnowledgeVectorHit struct {
	chunk model.KnowledgeChunk
	score float64
}

const (
	campaignKnowledgeRetrievalModeVector       = "vector"
	campaignKnowledgeRetrievalModeKeyword      = "keyword"
	campaignKnowledgeRetrievalModeHybrid       = "hybrid"
	campaignKnowledgeRetrievalModeMetadataOnly = "metadata_only"

	campaignKnowledgeVectorChunkLimit = ai.MaxCampaignKnowledgeCandidates * ai.MaxCampaignKnowledgeEvidencePerBase
)

func (h *WorkspaceHandler) campaignKnowledgeCandidates(ctx context.Context, workspaceID string, userID string, brief model.CampaignGoalBrief, plan ai.CampaignKnowledgeRetrievalPlan, user model.User, now time.Time) ([]ai.CampaignKnowledgeCandidate, []string) {
	// AI 只生成检索计划；租户内向量查询、关键词降级和候选聚合都由后端执行。
	vectorResult := h.campaignKnowledgeVectorSearch(ctx, workspaceID, userID, brief, plan, user, now)

	h.mu.RLock()
	candidates := h.campaignKnowledgeCandidatesLocked(workspaceID, brief, plan, vectorResult)
	h.mu.RUnlock()
	return candidates, vectorResult.warnings
}

func (h *WorkspaceHandler) campaignKnowledgeVectorSearch(ctx context.Context, workspaceID string, userID string, brief model.CampaignGoalBrief, plan ai.CampaignKnowledgeRetrievalPlan, user model.User, now time.Time) campaignKnowledgeVectorSearchResult {
	result := campaignKnowledgeVectorSearchResult{}
	query := campaignKnowledgeVectorQuery(brief, plan)
	if strings.TrimSpace(query) == "" {
		result.warnings = append(result.warnings, "vector_query_empty: 缺少可用于语义检索的查询文本，已使用关键词检索。")
		return result
	}

	provider := h.aiConfig.EmbeddingProvider()
	if provider == nil {
		result.warnings = append(result.warnings, "vector_unavailable: 当前未配置可用的 embedding provider，已使用关键词检索。")
		return result
	}

	response, err := provider.EmbedText(ctx, ai.EmbeddingRequest{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Input:       query,
	})
	if err != nil {
		result.warnings = append(result.warnings, "vector_query_failed: query embedding 生成失败，已使用关键词检索。")
		return result
	}
	if len(response.Embedding) == 0 || response.Dimensions <= 0 {
		result.warnings = append(result.warnings, "vector_query_empty_embedding: query embedding 为空，已使用关键词检索。")
		return result
	}

	result.provider = strings.TrimSpace(response.Provider)
	result.model = strings.TrimSpace(response.Model)
	result.dimensions = response.Dimensions
	h.recordCampaignKnowledgeQueryEmbedding(ctx, workspaceID, userID, query, response, user, now)

	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		items, searchErr := h.db.SearchKnowledgeChunksByEmbedding(dbCtx, workspaceID, nil, response.Embedding, response.Provider, response.Model, response.Dimensions, campaignKnowledgeVectorChunkLimit)
		cancel()
		if searchErr != nil {
			result.warnings = append(result.warnings, "vector_search_failed: DB 向量查询失败，已使用关键词检索。")
			return result
		}
		result.hits = campaignKnowledgeVectorHitsFromDBItems(items)
	} else {
		h.mu.RLock()
		result.hits = h.campaignKnowledgeVectorHitsLocked(workspaceID, response, campaignKnowledgeVectorChunkLimit)
		h.mu.RUnlock()
	}

	if len(result.hits) == 0 {
		result.warnings = append(result.warnings, "vector_no_hits: 未命中匹配当前 provider/model/dimensions 的 ready 向量片段，已使用关键词检索。")
	}
	return result
}

func (h *WorkspaceHandler) recordCampaignKnowledgeQueryEmbedding(ctx context.Context, workspaceID string, userID string, query string, response ai.EmbeddingResponse, user model.User, now time.Time) {
	requestID := fmt.Sprintf("gen_embed_%d", now.UnixNano())
	h.recordGeneration(ctx, model.GenerationRequest{
		ID:            requestID,
		WorkspaceID:   workspaceID,
		UserID:        userID,
		Provider:      response.Provider,
		Model:         response.Model,
		ContentType:   "campaign_knowledge_query_embedding",
		Keywords:      cleanKeywords([]string{query}),
		Prompt:        encodeJSON(map[string]any{"query": query}),
		PromptVersion: "campaign-knowledge-query-embedding-v1",
		RawOutput:     string(response.RawOutput),
		ParsedOutput: encodeJSON(map[string]any{
			"provider":   response.Provider,
			"model":      response.Model,
			"dimensions": response.Dimensions,
		}),
		InputTokens:  response.TokenUsage.InputTokens,
		OutputTokens: response.TokenUsage.OutputTokens,
		TotalTokens:  response.TokenUsage.TotalTokens,
		Status:       "succeeded",
		CreatedAt:    now,
	})
	h.recordAITokenUsage(ctx, h.buildAITokenUsageEventFromUsage(requestID, workspaceID, userID, response.Provider, response.Model, response.TokenUsage, user, now))
}

func campaignKnowledgeVectorHitsFromDBItems(items []model.KnowledgeChunk) []campaignKnowledgeVectorHit {
	hits := make([]campaignKnowledgeVectorHit, 0, len(items))
	for index, item := range items {
		score := 1 - float64(index)*0.03
		if score < 0.1 {
			score = 0.1
		}
		hits = append(hits, campaignKnowledgeVectorHit{chunk: item, score: score})
	}
	return hits
}

func (h *WorkspaceHandler) campaignKnowledgeVectorHitsLocked(workspaceID string, response ai.EmbeddingResponse, limit int) []campaignKnowledgeVectorHit {
	if limit <= 0 {
		limit = campaignKnowledgeVectorChunkLimit
	}

	readyAssets := h.readyKnowledgeAssetIDsLocked(workspaceID)
	hits := []campaignKnowledgeVectorHit{}
	for _, chunk := range h.knowledgeChunks {
		if !campaignKnowledgeVectorEligible(chunk, workspaceID, readyAssets, response.Provider, response.Model, response.Dimensions) {
			continue
		}
		score := cosineSimilarity(response.Embedding, chunk.Embedding)
		if score <= 0 {
			continue
		}
		hits = append(hits, campaignKnowledgeVectorHit{chunk: chunk, score: score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].chunk.UpdatedAt.After(hits[j].chunk.UpdatedAt)
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

func (h *WorkspaceHandler) campaignKnowledgeCandidatesLocked(workspaceID string, brief model.CampaignGoalBrief, plan ai.CampaignKnowledgeRetrievalPlan, vectorResult campaignKnowledgeVectorSearchResult) []ai.CampaignKnowledgeCandidate {
	terms := campaignKnowledgeSearchTerms(brief, plan)
	baseByID := map[string]model.KnowledgeBase{}
	baseIDs := []string{}
	for _, base := range h.knowledgeBases {
		if base.WorkspaceID != workspaceID || isKnowledgeBaseTrashed(base) {
			continue
		}
		baseByID[base.ID] = base
		baseIDs = append(baseIDs, base.ID)
	}
	sort.Strings(baseIDs)

	readyAssets := h.readyKnowledgeAssetIDsLocked(workspaceID)
	coverageByBaseID := h.campaignKnowledgeIndexCoverageLocked(workspaceID, baseByID, readyAssets, vectorResult.provider, vectorResult.model, vectorResult.dimensions)

	accumulators := map[string]*campaignKnowledgeCandidateAccumulator{}

	for _, hit := range vectorResult.hits {
		if !campaignKnowledgeChunkKeywordEligible(hit.chunk, workspaceID, readyAssets) {
			continue
		}
		for _, baseID := range hit.chunk.KnowledgeBaseIDs {
			base, ok := baseByID[baseID]
			if !ok {
				continue
			}
			accumulator := campaignKnowledgeAccumulatorForBase(accumulators, base)
			accumulator.addChunk(hit.chunk, campaignKnowledgeRetrievalModeVector, hit.score)
		}
	}

	if campaignKnowledgeShouldSupplementKeywords(vectorResult, baseByID) {
		scoredKeywords := h.campaignKnowledgeKeywordHitsLocked(workspaceID, readyAssets, terms)
		for _, hit := range scoredKeywords {
			for _, baseID := range hit.chunk.KnowledgeBaseIDs {
				base, ok := baseByID[baseID]
				if !ok {
					continue
				}
				accumulator := campaignKnowledgeAccumulatorForBase(accumulators, base)
				accumulator.addChunk(hit.chunk, campaignKnowledgeRetrievalModeKeyword, float64(hit.score))
			}
		}
	}

	candidates := make([]ai.CampaignKnowledgeCandidate, 0, len(accumulators))
	for _, accumulator := range accumulators {
		accumulator.candidate.MatchedChunkIDs = uniqueStrings(accumulator.candidate.MatchedChunkIDs)
		accumulator.candidate.IndexCoverage = coverageByBaseID[accumulator.candidate.KnowledgeBaseID]
		accumulator.finalize()
		candidates = append(candidates, accumulator.candidate)
	}
	if len(candidates) == 0 {
		for _, baseID := range baseIDs {
			candidate := campaignKnowledgeCandidateFromBase(baseByID[baseID])
			candidate.RetrievalMode = campaignKnowledgeRetrievalModeMetadataOnly
			candidate.IndexCoverage = coverageByBaseID[baseID]
			candidate.Warnings = campaignKnowledgeCandidateWarnings(candidate)
			candidates = append(candidates, candidate)
		}
	}
	return ai.SortCampaignKnowledgeCandidates(candidates)
}

type campaignKnowledgeKeywordHit struct {
	chunk model.KnowledgeChunk
	score int
}

func (h *WorkspaceHandler) campaignKnowledgeKeywordHitsLocked(workspaceID string, readyAssets map[string]bool, terms []string) []campaignKnowledgeKeywordHit {
	hits := []campaignKnowledgeKeywordHit{}
	for _, chunk := range h.knowledgeChunks {
		if !campaignKnowledgeChunkKeywordEligible(chunk, workspaceID, readyAssets) {
			continue
		}
		score := assetKnowledgeChunkScore(chunk, terms)
		if score <= 0 {
			continue
		}
		hits = append(hits, campaignKnowledgeKeywordHit{chunk: chunk, score: score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].chunk.UpdatedAt.After(hits[j].chunk.UpdatedAt)
	})
	return hits
}

func campaignKnowledgeAccumulatorForBase(accumulators map[string]*campaignKnowledgeCandidateAccumulator, base model.KnowledgeBase) *campaignKnowledgeCandidateAccumulator {
	accumulator := accumulators[base.ID]
	if accumulator == nil {
		accumulator = &campaignKnowledgeCandidateAccumulator{
			candidate:    campaignKnowledgeCandidateFromBase(base),
			seenChunks:   map[string]bool{},
			seenEvidence: map[string]bool{},
		}
		accumulators[base.ID] = accumulator
	}
	return accumulator
}

func campaignKnowledgeShouldSupplementKeywords(vectorResult campaignKnowledgeVectorSearchResult, baseByID map[string]model.KnowledgeBase) bool {
	if len(vectorResult.warnings) > 0 || len(vectorResult.hits) == 0 {
		return true
	}
	vectorBaseIDs := map[string]bool{}
	for _, hit := range vectorResult.hits {
		for _, baseID := range hit.chunk.KnowledgeBaseIDs {
			if _, ok := baseByID[baseID]; ok {
				vectorBaseIDs[baseID] = true
			}
		}
	}
	return len(vectorBaseIDs) < ai.MaxCampaignKnowledgeCandidates
}

func (a *campaignKnowledgeCandidateAccumulator) addChunk(chunk model.KnowledgeChunk, mode string, score float64) {
	if a == nil {
		return
	}
	if !a.seenChunks[chunk.ID] {
		a.seenChunks[chunk.ID] = true
		a.candidate.MatchedChunkIDs = append(a.candidate.MatchedChunkIDs, chunk.ID)
	}
	switch mode {
	case campaignKnowledgeRetrievalModeVector:
		a.vectorEvidence = true
		a.candidate.VectorScore += score
	case campaignKnowledgeRetrievalModeKeyword:
		a.keywordEvidence = true
		a.candidate.KeywordScore += int(score)
	}
	if len(a.candidate.Evidence) >= ai.MaxCampaignKnowledgeEvidencePerBase || a.seenEvidence[chunk.ID] {
		return
	}
	a.seenEvidence[chunk.ID] = true
	a.candidate.Evidence = append(a.candidate.Evidence, ai.CampaignKnowledgeEvidence{
		ChunkID:       chunk.ID,
		Title:         chunk.Title,
		Snippet:       campaignKnowledgeEvidenceSnippet(chunk),
		RetrievalMode: mode,
		Score:         score,
	})
}

func (a *campaignKnowledgeCandidateAccumulator) finalize() {
	if a == nil {
		return
	}
	switch {
	case a.vectorEvidence && a.keywordEvidence:
		a.candidate.RetrievalMode = campaignKnowledgeRetrievalModeHybrid
	case a.vectorEvidence:
		a.candidate.RetrievalMode = campaignKnowledgeRetrievalModeVector
	case a.keywordEvidence:
		a.candidate.RetrievalMode = campaignKnowledgeRetrievalModeKeyword
	default:
		a.candidate.RetrievalMode = campaignKnowledgeRetrievalModeMetadataOnly
	}
	a.candidate.Score = int(math.Round(a.candidate.VectorScore*100)) + a.candidate.KeywordScore
	a.candidate.Warnings = campaignKnowledgeCandidateWarnings(a.candidate)
}

func campaignKnowledgeCandidateFromBase(base model.KnowledgeBase) ai.CampaignKnowledgeCandidate {
	return ai.CampaignKnowledgeCandidate{
		KnowledgeBaseID:          base.ID,
		KnowledgeBaseName:        base.Name,
		KnowledgeBaseDescription: base.Description,
		Status:                   defaultString(strings.TrimSpace(base.Status), "available"),
		RetrievalMode:            campaignKnowledgeRetrievalModeMetadataOnly,
		MatchedChunkIDs:          []string{},
		IndexCoverage:            ai.CampaignKnowledgeIndexCoverage{},
		Warnings:                 []string{},
		Evidence:                 []ai.CampaignKnowledgeEvidence{},
	}
}

func (h *WorkspaceHandler) readyKnowledgeAssetIDsLocked(workspaceID string) map[string]bool {
	readyAssets := map[string]bool{}
	for _, asset := range h.knowledgeAssets {
		if asset.WorkspaceID == workspaceID && asset.Status == "ready" && !isKnowledgeAssetTrashed(asset) {
			readyAssets[asset.ID] = true
		}
	}
	return readyAssets
}

func (h *WorkspaceHandler) campaignKnowledgeIndexCoverageLocked(workspaceID string, baseByID map[string]model.KnowledgeBase, readyAssets map[string]bool, provider string, modelName string, dimensions int) map[string]ai.CampaignKnowledgeIndexCoverage {
	coverageByBaseID := make(map[string]ai.CampaignKnowledgeIndexCoverage, len(baseByID))
	for baseID := range baseByID {
		coverageByBaseID[baseID] = ai.CampaignKnowledgeIndexCoverage{}
	}
	for _, chunk := range h.knowledgeChunks {
		if chunk.WorkspaceID != workspaceID || strings.TrimSpace(chunk.Content) == "" {
			continue
		}
		if chunk.AssetID != "" && !readyAssets[chunk.AssetID] {
			continue
		}
		for _, baseID := range chunk.KnowledgeBaseIDs {
			if _, ok := baseByID[baseID]; !ok {
				continue
			}
			coverage := coverageByBaseID[baseID]
			coverage.TotalChunks++
			if chunk.Enabled && campaignKnowledgeChunkVectorReadyForConfig(chunk, provider, modelName, dimensions) {
				coverage.ReadyVectorChunks++
			} else if chunkEmbeddingFailed(chunk) {
				coverage.FailedVectorChunks++
			} else {
				coverage.KeywordOnlyChunks++
			}
			coverageByBaseID[baseID] = coverage
		}
	}
	return coverageByBaseID
}

func campaignKnowledgeChunkKeywordEligible(chunk model.KnowledgeChunk, workspaceID string, readyAssets map[string]bool) bool {
	if chunk.WorkspaceID != workspaceID || strings.TrimSpace(chunk.Content) == "" {
		return false
	}
	if chunk.AssetID != "" && !readyAssets[chunk.AssetID] {
		return false
	}
	return len(chunk.KnowledgeBaseIDs) > 0
}

func campaignKnowledgeVectorEligible(chunk model.KnowledgeChunk, workspaceID string, readyAssets map[string]bool, provider string, modelName string, dimensions int) bool {
	if !campaignKnowledgeChunkKeywordEligible(chunk, workspaceID, readyAssets) {
		return false
	}
	// 禁用的基础片段仍可关键词匹配，但不能进入向量候选。
	if !chunk.Enabled {
		return false
	}
	return campaignKnowledgeChunkVectorReadyForConfig(chunk, provider, modelName, dimensions)
}

func campaignKnowledgeChunkVectorReadyForConfig(chunk model.KnowledgeChunk, provider string, modelName string, dimensions int) bool {
	return strings.EqualFold(strings.TrimSpace(chunk.EmbeddingStatus), "ready") &&
		len(chunk.Embedding) > 0 &&
		strings.TrimSpace(provider) != "" &&
		strings.TrimSpace(modelName) != "" &&
		strings.EqualFold(strings.TrimSpace(chunk.EmbeddingProvider), strings.TrimSpace(provider)) &&
		strings.TrimSpace(chunk.EmbeddingModel) == strings.TrimSpace(modelName) &&
		chunk.EmbeddingDimensions == dimensions
}

func chunkEmbeddingFailed(chunk model.KnowledgeChunk) bool {
	switch strings.TrimSpace(chunk.EmbeddingStatus) {
	case "failed":
		return true
	default:
		return false
	}
}

func campaignKnowledgeCandidateWarnings(candidate ai.CampaignKnowledgeCandidate) []string {
	warnings := []string{}
	coverage := candidate.IndexCoverage
	if coverage.TotalChunks > 0 && coverage.ReadyVectorChunks == 0 {
		warnings = append(warnings, "vector_index_empty: 当前知识库没有匹配当前 provider/model/dimensions 的 ready 向量片段。")
	}
	if coverage.FailedVectorChunks > 0 {
		warnings = append(warnings, "vector_index_partial: 部分片段向量索引失败，已保留基础文本关键词检索。")
	}
	return uniqueStrings(warnings)
}

func assessCampaignKnowledgeScan(brief model.CampaignGoalBrief, candidates []ai.CampaignKnowledgeCandidate) campaignKnowledgeScanAssessment {
	vectorQuality := campaignKnowledgeAssessmentVectorQuality(candidates)
	keywordQuality := campaignKnowledgeAssessmentKeywordQuality(candidates)
	briefCoverage := campaignKnowledgeAssessmentBriefCoverage(brief, candidates)
	evidenceDepth := campaignKnowledgeAssessmentEvidenceDepth(candidates)
	penalties, penaltyReasons := campaignKnowledgeAssessmentPenalties(candidates)

	confidence := vectorQuality*0.45 + keywordQuality*0.20 + briefCoverage*0.25 + evidenceDepth*0.10 - penalties
	confidence = clampFloat(confidence, 0, 1)

	status := "insufficient_facts"
	recommendedAction := "continue_with_warning"
	blocking := false
	switch {
	case confidence >= 0.7:
		status = "ready"
		recommendedAction = "continue"
	case confidence >= 0.4:
		status = "needs_more_facts"
		recommendedAction = "add_facts"
	default:
		status = "insufficient_facts"
		recommendedAction = "continue_with_warning"
	}

	reasons := []string{
		fmt.Sprintf("vectorQuality=%.2f keywordQuality=%.2f briefCoverage=%.2f evidenceDepth=%.2f", vectorQuality, keywordQuality, briefCoverage, evidenceDepth),
	}
	if len(penaltyReasons) > 0 {
		reasons = append(reasons, penaltyReasons...)
	}
	switch status {
	case "ready":
		reasons = append(reasons, "知识库证据对当前 Brief 的支撑较充分，可以进入下一步规划。")
	case "needs_more_facts":
		reasons = append(reasons, "已有部分可用证据，但建议先补充更多事实或案例再继续。")
	default:
		reasons = append(reasons, "事实证据不足，继续会把后续规划标记为低事实支撑。")
	}

	return campaignKnowledgeScanAssessment{
		Status:            status,
		Confidence:        roundFloat(confidence, 4),
		RecommendedAction: recommendedAction,
		Reasons:           uniqueStrings(reasons),
		Blocking:          blocking,
	}
}

func campaignKnowledgeAssessmentVectorQuality(candidates []ai.CampaignKnowledgeCandidate) float64 {
	scores := []float64{}
	for _, candidate := range candidates {
		for _, evidence := range candidate.Evidence {
			if evidence.RetrievalMode != campaignKnowledgeRetrievalModeVector && evidence.RetrievalMode != campaignKnowledgeRetrievalModeHybrid {
				continue
			}
			if evidence.Score > 0 {
				scores = append(scores, evidence.Score)
			}
		}
	}
	sort.SliceStable(scores, func(i, j int) bool { return scores[i] > scores[j] })
	weights := []float64{0.5, 0.3, 0.2}
	quality := 0.0
	for index, weight := range weights {
		if index >= len(scores) {
			break
		}
		quality += clampFloat(scores[index], 0, 1) * weight
	}
	return clampFloat(quality, 0, 1)
}

func campaignKnowledgeAssessmentKeywordQuality(candidates []ai.CampaignKnowledgeCandidate) float64 {
	score := 0
	for _, candidate := range candidates {
		score += candidate.KeywordScore
	}
	if score <= 0 {
		return 0
	}
	return clampFloat(math.Log1p(float64(score))/math.Log1p(12), 0, 1)
}

func campaignKnowledgeAssessmentBriefCoverage(brief model.CampaignGoalBrief, candidates []ai.CampaignKnowledgeCandidate) float64 {
	text := strings.ToLower(campaignKnowledgeAssessmentText(candidates))
	if strings.TrimSpace(text) == "" {
		return 0
	}
	return campaignKnowledgeFieldCoverage(text, brief.Products)*0.30 +
		campaignKnowledgeFieldCoverage(text, brief.TargetAudiences)*0.25 +
		campaignKnowledgeFieldCoverage(text, []string{brief.Objective})*0.20 +
		campaignKnowledgeFieldCoverage(text, brief.SuccessMetrics)*0.20 +
		campaignKnowledgeFieldCoverage(text, []string{brief.Period})*0.05
}

func campaignKnowledgeAssessmentEvidenceDepth(candidates []ai.CampaignKnowledgeCandidate) float64 {
	ids := map[string]bool{}
	for _, candidate := range candidates {
		for _, id := range candidate.MatchedChunkIDs {
			id = strings.TrimSpace(id)
			if id != "" {
				ids[id] = true
			}
		}
		for _, evidence := range candidate.Evidence {
			id := strings.TrimSpace(evidence.ChunkID)
			if id != "" {
				ids[id] = true
			}
		}
	}
	return clampFloat(float64(len(ids))/3, 0, 1)
}

func campaignKnowledgeAssessmentPenalties(candidates []ai.CampaignKnowledgeCandidate) (float64, []string) {
	if len(candidates) == 0 {
		return 0.3, []string{"all_candidates_metadata_only: 未检索到可用候选。"}
	}
	penalty := 0.0
	reasons := []string{}
	hasVector := false
	hasKeyword := false
	allMetadataOnly := true
	hasReadyVectorCoverage := false
	evidenceIDs := map[string]bool{}
	for _, candidate := range candidates {
		switch candidate.RetrievalMode {
		case campaignKnowledgeRetrievalModeVector:
			hasVector = true
			allMetadataOnly = false
		case campaignKnowledgeRetrievalModeHybrid:
			hasVector = true
			hasKeyword = true
			allMetadataOnly = false
		case campaignKnowledgeRetrievalModeKeyword:
			hasKeyword = true
			allMetadataOnly = false
		}
		if candidate.IndexCoverage.ReadyVectorChunks > 0 {
			hasReadyVectorCoverage = true
		}
		for _, id := range candidate.MatchedChunkIDs {
			if strings.TrimSpace(id) != "" {
				evidenceIDs[id] = true
			}
		}
	}
	if hasKeyword && !hasVector {
		penalty += 0.1
		reasons = append(reasons, "only_keyword: 当前扫描仅由关键词证据支撑。")
	}
	if !hasReadyVectorCoverage {
		penalty += 0.15
		reasons = append(reasons, "no_vector_index_coverage: 候选知识库没有可用向量索引覆盖。")
	}
	if len(evidenceIDs) < 2 {
		penalty += 0.1
		reasons = append(reasons, "evidence_depth_low: 可用证据片段少于 2 个。")
	}
	if allMetadataOnly {
		penalty += 0.3
		reasons = append(reasons, "all_candidates_metadata_only: 候选仅来自知识库元数据，没有片段证据。")
	}
	return penalty, reasons
}

func campaignKnowledgeAssessmentText(candidates []ai.CampaignKnowledgeCandidate) string {
	parts := []string{}
	for _, candidate := range candidates {
		parts = append(parts, candidate.KnowledgeBaseName, candidate.KnowledgeBaseDescription)
		for _, id := range candidate.MatchedChunkIDs {
			parts = append(parts, id)
		}
		for _, evidence := range candidate.Evidence {
			parts = append(parts, evidence.Title, evidence.Snippet)
		}
	}
	return strings.Join(parts, "\n")
}

func campaignKnowledgeFieldCoverage(haystack string, values []string) float64 {
	terms := campaignKnowledgeAssessmentTerms(values)
	if len(terms) == 0 {
		return 1
	}
	matched := 0
	for _, term := range terms {
		if strings.Contains(haystack, strings.ToLower(term)) {
			matched++
		}
	}
	return clampFloat(float64(matched)/float64(len(terms)), 0, 1)
}

func campaignKnowledgeAssessmentTerms(values []string) []string {
	terms := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		terms = append(terms, value)
		parts := strings.FieldsFunc(value, func(r rune) bool {
			return r == '\n' || r == '\r' || r == '\t' || r == ' ' || r == ',' || r == '，' || r == ';' || r == '；' || r == '、' || r == '|' || r == '/' || r == '：' || r == ':' || r == '(' || r == ')' || r == '（' || r == '）'
		})
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if len([]rune(part)) > 1 {
				terms = append(terms, part)
			}
		}
	}
	return uniqueStrings(cleanKeywords(terms))
}

func campaignKnowledgeScanAssessmentFromAny(value any) campaignKnowledgeScanAssessment {
	switch typed := value.(type) {
	case campaignKnowledgeScanAssessment:
		return typed
	case map[string]any:
		assessment := campaignKnowledgeScanAssessment{}
		if status, ok := typed["status"].(string); ok {
			assessment.Status = status
		}
		if confidence, ok := typed["confidence"].(float64); ok {
			assessment.Confidence = confidence
		}
		if recommendedAction, ok := typed["recommendedAction"].(string); ok {
			assessment.RecommendedAction = recommendedAction
		}
		if blocking, ok := typed["blocking"].(bool); ok {
			assessment.Blocking = blocking
		}
		if reasons, ok := typed["reasons"].([]any); ok {
			for _, reason := range reasons {
				if text, ok := reason.(string); ok && strings.TrimSpace(text) != "" {
					assessment.Reasons = append(assessment.Reasons, text)
				}
			}
		}
		if reasons, ok := typed["reasons"].([]string); ok {
			assessment.Reasons = append([]string{}, reasons...)
		}
		return normalizeCampaignKnowledgeScanAssessment(assessment)
	default:
		return normalizeCampaignKnowledgeScanAssessment(campaignKnowledgeScanAssessment{})
	}
}

func normalizeCampaignKnowledgeScanAssessment(value campaignKnowledgeScanAssessment) campaignKnowledgeScanAssessment {
	value.Status = strings.TrimSpace(value.Status)
	if value.Status != "ready" && value.Status != "needs_more_facts" && value.Status != "insufficient_facts" {
		value.Status = "insufficient_facts"
	}
	value.Confidence = clampFloat(value.Confidence, 0, 1)
	value.RecommendedAction = strings.TrimSpace(value.RecommendedAction)
	if value.RecommendedAction == "" {
		switch value.Status {
		case "ready":
			value.RecommendedAction = "continue"
		case "needs_more_facts":
			value.RecommendedAction = "add_facts"
		default:
			value.RecommendedAction = "continue_with_warning"
		}
	}
	value.Reasons = uniqueStrings(cleanKeywords(value.Reasons))
	return value
}

func campaignKnowledgeContinueLabel(value any) string {
	assessment := campaignKnowledgeScanAssessmentFromAny(value)
	switch assessment.Status {
	case "ready":
		return "继续"
	case "needs_more_facts":
		return "继续但建议补充事实"
	default:
		return "继续但标记事实不足"
	}
}

func clampFloat(value float64, minValue float64, maxValue float64) float64 {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

func roundFloat(value float64, places int) float64 {
	if places <= 0 {
		return math.Round(value)
	}
	multiplier := math.Pow(10, float64(places))
	return math.Round(value*multiplier) / multiplier
}

func campaignKnowledgeVectorQuery(brief model.CampaignGoalBrief, plan ai.CampaignKnowledgeRetrievalPlan) string {
	parts := []string{}
	if strings.TrimSpace(plan.Intent) != "" {
		parts = append(parts, plan.Intent)
	}
	parts = append(parts, plan.SemanticQueries...)
	if len(parts) == 0 {
		parts = append(parts, brief.Objective)
		parts = append(parts, brief.Products...)
		parts = append(parts, brief.TargetAudiences...)
		parts = append(parts, brief.SuccessMetrics...)
	}
	parts = cleanKeywords(parts)
	if len(parts) > ai.MaxCampaignKnowledgeQueries {
		parts = parts[:ai.MaxCampaignKnowledgeQueries]
	}
	return strings.Join(parts, "\n")
}

func cosineSimilarity(left []float32, right []float32) float64 {
	if len(left) == 0 || len(left) != len(right) {
		return 0
	}
	var dot float64
	var leftNorm float64
	var rightNorm float64
	for index := range left {
		l := float64(left[index])
		r := float64(right[index])
		dot += l * r
		leftNorm += l * l
		rightNorm += r * r
	}
	if leftNorm == 0 || rightNorm == 0 {
		return 0
	}
	return dot / (math.Sqrt(leftNorm) * math.Sqrt(rightNorm))
}

func campaignKnowledgeSearchTerms(brief model.CampaignGoalBrief, plan ai.CampaignKnowledgeRetrievalPlan) []string {
	values := []string{
		brief.Objective,
		brief.Period,
		plan.Intent,
	}
	values = append(values, brief.TargetAudiences...)
	values = append(values, brief.Products...)
	values = append(values, brief.SuccessMetrics...)
	values = append(values, plan.SemanticQueries...)
	values = append(values, plan.KeywordQueries...)

	terms := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		terms = append(terms, value)
		parts := strings.FieldsFunc(value, func(r rune) bool {
			return r == '\n' || r == '\r' || r == '\t' || r == ' ' || r == ',' || r == '，' || r == ';' || r == '；' || r == '、' || r == '|' || r == '/' || r == '：' || r == ':' || r == '(' || r == ')' || r == '（' || r == '）'
		})
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if len([]rune(part)) > 1 {
				terms = append(terms, part)
			}
		}
	}
	terms = uniqueStrings(cleanKeywords(terms))
	if len(terms) > 32 {
		terms = terms[:32]
	}
	return terms
}

func campaignKnowledgeEvidenceSnippet(chunk model.KnowledgeChunk) string {
	text := firstNonEmptyString(chunk.Summary, chunk.Content)
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) <= 160 {
		return text
	}
	return string(runes[:160])
}

func campaignKnowledgeCandidateChunkIDs(candidates []ai.CampaignKnowledgeCandidate) []string {
	ids := []string{}
	for _, candidate := range candidates {
		ids = append(ids, candidate.MatchedChunkIDs...)
	}
	return uniqueStrings(ids)
}

func campaignKnowledgeContextOutput(plan ai.CampaignKnowledgeRetrievalPlan, candidates []ai.CampaignKnowledgeCandidate, result ai.CampaignKnowledgeContextResult, scanAssessment campaignKnowledgeScanAssessment, planWarnings []string, planGenerationID string) map[string]any {
	return map[string]any{
		"plan":                        plan,
		"candidates":                  candidates,
		"scanAssessment":              scanAssessment,
		"recommendedKnowledgeBaseIds": result.RecommendedKnowledgeBaseIDs,
		"recommendations":             result.Recommendations,
		"summary":                     result.Summary,
		"warnings":                    uniqueStrings(append(planWarnings, result.Warnings...)),
		"planGenerationRequestId":     planGenerationID,
	}
}

func campaignKnowledgeContextMessageText(result ai.CampaignKnowledgeContextResult, candidates []ai.CampaignKnowledgeCandidate) string {
	if len(candidates) == 0 {
		return "没有检索到可用知识库候选。你仍可以继续，但后续编排会缺少工作区事实支撑。"
	}
	if len(result.RecommendedKnowledgeBaseIDs) == 0 {
		return "已扫描工作区知识库，但没有形成明确推荐。请查看候选知识库后决定是否继续。"
	}
	return fmt.Sprintf("已扫描工作区知识库，推荐 %d 个知识库作为战役上下文。", len(result.RecommendedKnowledgeBaseIDs))
}

func campaignAccountResourceMessageText(result campaignAccountResourceScanResult) string {
	switch result.Readiness.Status {
	case campaignAccountReadinessReady:
		return fmt.Sprintf("已扫描工作区自媒体账号，推荐 %d 个账号进入战役内容规划。", len(result.RecommendedAccountIDs))
	case campaignAccountReadinessNeedsSetup:
		return "已扫描工作区自媒体账号，存在可用账号，但建议先确认选择。"
	default:
		return "已扫描工作区自媒体账号，但当前没有可直接用于发布的账号。"
	}
}

func campaignContentPlanOutput(result ai.CampaignContentPlanResult, generationID string) map[string]any {
	return map[string]any{
		"plan":                 result.Plan,
		"summary":              result.Plan.StrategySummary,
		"warnings":             result.Warnings,
		"planGenerationId":     generationID,
		"provider":             result.Provider,
		"model":                result.Model,
		"promptVersion":        result.PromptVersion,
		"contentPlanItemCount": len(result.Plan.Items),
	}
}

func campaignContentPlanMessageText(plan ai.CampaignContentPlan) string {
	if len(plan.Items) == 0 {
		return "内容规划已生成，但没有可执行内容任务。"
	}
	return fmt.Sprintf("已生成 %d 条内容规划任务，请确认后再进入草稿生成或排期。", len(plan.Items))
}

func campaignContentPlanKnowledgeContextFromArtifact(artifact model.CampaignWorkflowArtifact) ai.CampaignContentPlanKnowledgeContext {
	content := artifact.Content
	return ai.CampaignContentPlanKnowledgeContext{
		Summary:                     stringFromAny(content["summary"]),
		RecommendedKnowledgeBaseIDs: stringSliceFromAny(content["recommendedKnowledgeBaseIds"]),
		Candidates:                  campaignKnowledgeCandidatesFromAny(content["candidates"]),
		Recommendations:             campaignKnowledgeRecommendationsFromAny(content["recommendations"]),
		Warnings:                    stringSliceFromAny(content["warnings"]),
	}
}

func campaignContentPlanAccountResourceFromArtifact(artifact model.CampaignWorkflowArtifact) ai.CampaignContentPlanAccountResource {
	content := artifact.Content
	return ai.CampaignContentPlanAccountResource{
		AvailableAccounts:     campaignContentPlanAccountCandidatesFromAny(content["availableAccounts"]),
		RecommendedAccountIDs: stringSliceFromAny(content["recommendedAccountIds"]),
		Summary:               stringFromAny(content["summary"]),
		Warnings:              stringSliceFromAny(content["warnings"]),
	}
}

func campaignContentPlanKeywords(brief ai.CampaignGoalBrief) []string {
	return uniqueStrings(cleanKeywords(append(append(append([]string{brief.Objective}, brief.Products...), brief.TargetAudiences...), brief.SuccessMetrics...)))
}

func campaignFromWorkflowPlan(workspaceID string, workflow model.CampaignWorkflow, plan ai.CampaignContentPlan, selectedAccountIDs []string, now time.Time) model.Campaign {
	name := strings.TrimSpace(workflow.Brief.Objective)
	if name == "" {
		name = strings.TrimSpace(plan.Objective)
	}
	if name == "" {
		name = "AI 战役"
	}
	runes := []rune(name)
	if len(runes) > 48 {
		name = string(runes[:48])
	}
	campaignID := strings.TrimSpace(workflow.CampaignID)
	if campaignID == "" {
		campaignID = fmt.Sprintf("cmp_%d", now.UnixNano())
	}
	return model.Campaign{
		ID:              campaignID,
		WorkspaceID:     workspaceID,
		Name:            name,
		Description:     strings.TrimSpace(plan.StrategySummary),
		Status:          model.CampaignPlanned,
		Goal:            strings.TrimSpace(firstNonEmptyString(workflow.Brief.Objective, plan.Objective, workflow.Objective)),
		Products:        append([]string{}, workflow.Brief.Products...),
		TargetAudiences: append([]string{}, workflow.Brief.TargetAudiences...),
		Channels:        campaignContentPlanChannels(plan),
		MediaAccountIDs: uniqueStrings(cleanKeywords(selectedAccountIDs)),
		Currency:        "CNY",
		ContentQuota:    len(plan.Items),
		ApprovalPolicy:  defaultString(strings.TrimSpace(workflow.ApprovalPolicy), "review_before_publish"),
		SuccessMetrics:  append([]string{}, workflow.Brief.SuccessMetrics...),
		Metadata: mergeAnyMaps(nonNilMap(workflow.Metadata), map[string]any{
			"source":                 "campaign-agent-content-materialization.v1",
			"workflowId":             workflow.ID,
			"planningPeriod":         strings.TrimSpace(plan.PlanningPeriod),
			"contentPlanRisks":       append([]string{}, plan.Risks...),
			"contentPlanAssumptions": append([]string{}, plan.Assumptions...),
		}),
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func campaignPlanConfirmationRequestFromContentPlan(workflow model.CampaignWorkflow, artifact model.CampaignWorkflowArtifact, plan ai.CampaignContentPlan, campaign model.Campaign, selectedAccountIDs []string, metadata map[string]any) campaignPlanConfirmationRequest {
	draftTopics := make([]model.CampaignPlanDraftTopic, 0, len(plan.Items))
	draftCalendarItems := make([]model.CampaignPlanDraftCalendarItem, 0, len(plan.Items))
	channelByAccountID := campaignContentPlanChannelByAccount(plan)
	defaultAccountID := ""
	if len(selectedAccountIDs) > 0 {
		defaultAccountID = selectedAccountIDs[0]
	}
	for index, item := range plan.Items {
		clientID := strings.TrimSpace(item.ClientID)
		if clientID == "" {
			clientID = fmt.Sprintf("plan_item_%d", index+1)
		}
		accountID := campaignContentPlanItemAccountID(item, selectedAccountIDs)
		if accountID == "" {
			accountID = defaultAccountID
		}
		channel := channelByAccountID[accountID]
		contentType := campaignContentPlanItemContentType(item, channel)
		keywords := uniqueStrings(cleanKeywords(append([]string{item.Title, item.Angle, item.SuccessMetric}, item.KnowledgeReferences...)))
		rowMetadata := map[string]any{
			"workflowId":              workflow.ID,
			"contentPlanArtifactId":   artifact.ID,
			"contentPlanItemClientId": clientID,
			"angle":                   strings.TrimSpace(item.Angle),
			"platformFit":             strings.TrimSpace(item.PlatformFit),
			"suggestedPublishWindow":  strings.TrimSpace(item.SuggestedPublishWindow),
			"successMetric":           strings.TrimSpace(item.SuccessMetric),
			"knowledgeReferences":     append([]string{}, item.KnowledgeReferences...),
			"sourceStatus":            strings.TrimSpace(item.Status),
		}
		draftTopics = append(draftTopics, model.CampaignPlanDraftTopic{
			ClientID:       clientID,
			Title:          strings.TrimSpace(item.Title),
			Brief:          strings.TrimSpace(firstNonEmptyString(item.Angle, item.PlatformFit, item.SuccessMetric)),
			ContentType:    contentType,
			TargetAudience: strings.TrimSpace(item.TargetAudience),
			FunnelStage:    "planned",
			Keywords:       keywords,
			Status:         model.CampaignTopicPlanned,
			AccountScope: model.CampaignAccountScope{
				MediaAccountIDs: append([]string{}, selectedAccountIDs...),
				Channels:        append([]string{}, campaign.Channels...),
			},
			Metadata: rowMetadata,
		})
		draftCalendarItems = append(draftCalendarItems, model.CampaignPlanDraftCalendarItem{
			ClientID:         clientID + "_calendar",
			TopicClientID:    clientID,
			Title:            strings.TrimSpace(item.Title),
			Brief:            strings.TrimSpace(firstNonEmptyString(item.Angle, plan.StrategySummary)),
			ContentType:      contentType,
			Channel:          channel,
			MediaAccountID:   accountID,
			Status:           model.CampaignCalendarPlanned,
			ApprovalRequired: true,
			ApprovalStatus:   "pending",
			Metadata:         rowMetadata,
		})
	}
	return campaignPlanConfirmationRequest{
		DraftTopics:        draftTopics,
		DraftCalendarItems: draftCalendarItems,
		Attribution: campaignAttributionRequest{
			Source:        "campaign_agent",
			EntryPoint:    "content_materialization",
			RequestID:     "campaign-agent-content-materialization.v1",
			OperatorNotes: "Agent 内容规划确认后自动创建战役内容任务。",
		},
		Metadata: mergeAnyMaps(nonNilMap(metadata), map[string]any{
			"workflowId":            workflow.ID,
			"contentPlanArtifactId": artifact.ID,
			"source":                "campaign-agent-content-materialization.v1",
		}),
		SourceDraft: campaignPlanConfirmationSourceDraftRequest{
			CampaignID: campaign.ID,
			Theme:      strings.TrimSpace(plan.StrategySummary),
			Provenance: map[string]any{
				"workflowId":            workflow.ID,
				"contentPlanArtifactId": artifact.ID,
			},
		},
	}
}

func campaignContentPlanItemAccountID(item ai.CampaignContentPlanItem, selectedAccountIDs []string) string {
	selected := map[string]bool{}
	for _, id := range selectedAccountIDs {
		selected[strings.TrimSpace(id)] = true
	}
	for _, id := range item.AccountIDs {
		id = strings.TrimSpace(id)
		if id != "" && (len(selected) == 0 || selected[id]) {
			return id
		}
	}
	return ""
}

func campaignContentPlanItemContentType(item ai.CampaignContentPlanItem, channel string) string {
	value := strings.TrimSpace(item.ContentFormat)
	if normalized, ok := ai.NormalizeContentType(value); ok {
		return normalized
	}
	if strings.EqualFold(strings.TrimSpace(channel), "xiaohongshu") {
		return ai.FormatXiaohongshuLongArticle
	}
	return ai.FormatGenericArticle
}

func campaignContentPlanChannels(plan ai.CampaignContentPlan) []string {
	channels := []string{}
	for _, item := range plan.Items {
		channelByAccount := campaignContentPlanChannelByAccount(ai.CampaignContentPlan{Items: []ai.CampaignContentPlanItem{item}})
		for _, channel := range channelByAccount {
			channels = append(channels, channel)
		}
	}
	return uniqueStrings(cleanKeywords(channels))
}

func campaignContentPlanChannelByAccount(plan ai.CampaignContentPlan) map[string]string {
	channels := map[string]string{}
	for _, item := range plan.Items {
		channel := campaignContentPlanPlatformFitChannel(item.PlatformFit)
		for _, accountID := range item.AccountIDs {
			accountID = strings.TrimSpace(accountID)
			if accountID != "" && channel != "" {
				channels[accountID] = channel
			}
		}
	}
	return channels
}

func campaignContentPlanPlatformFitChannel(value string) string {
	text := strings.ToLower(strings.TrimSpace(value))
	switch {
	case strings.Contains(text, "xiaohongshu") || strings.Contains(value, "小红书"):
		return "xiaohongshu"
	case strings.Contains(text, "toutiao") || strings.Contains(value, "头条"):
		return "toutiao"
	case strings.Contains(text, "netease") || strings.Contains(value, "网易"):
		return "netease"
	case strings.Contains(text, "sohu") || strings.Contains(value, "搜狐"):
		return "sohu"
	default:
		return ""
	}
}

func campaignPlanConfirmationResponse(campaignID string, result campaignPlanConfirmationBuildResult) model.CampaignPlanConfirmationResponse {
	return model.CampaignPlanConfirmationResponse{
		CampaignID:               campaignID,
		Topics:                   result.topics,
		CalendarItems:            result.calendarItems,
		TopicIDByClientID:        result.topicIDByClientID,
		CalendarItemIDByClientID: result.calendarItemIDByClientID,
		CreatedTopicCount:        len(result.topics),
		LinkedTopicCount:         result.linkedTopicCount,
		CreatedCalendarItemCount: len(result.calendarItems),
		Attribution:              result.attribution,
		Metadata:                 result.metadata,
	}
}

func campaignContentMaterializationOutput(campaign model.Campaign, result campaignPlanConfirmationBuildResult) map[string]any {
	response := campaignPlanConfirmationResponse(campaign.ID, result)
	return map[string]any{
		"campaign":                 campaign,
		"result":                   response,
		"campaignId":               campaign.ID,
		"createdTopicCount":        len(result.topics),
		"createdCalendarItemCount": len(result.calendarItems),
		"topicIdByClientId":        result.topicIDByClientID,
		"calendarItemIdByClientId": result.calendarItemIDByClientID,
	}
}

func campaignContentMaterializationMessageText(result campaignPlanConfirmationBuildResult) string {
	return fmt.Sprintf("已创建 %d 个选题和 %d 个内容任务。下一步可以在战役工作台为任务生成正文草稿。", len(result.topics), len(result.calendarItems))
}

func campaignCalendarItemIDs(items []model.CampaignCalendarItem) []string {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.ID) != "" {
			ids = append(ids, strings.TrimSpace(item.ID))
		}
	}
	return ids
}

func campaignGeneratedContentItemIDs(items []campaignGeneratedContentItem) []string {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.Content.ID) != "" {
			ids = append(ids, strings.TrimSpace(item.Content.ID))
		}
	}
	return ids
}

func campaignContentGenerationOutput(items []campaignGeneratedContentItem, warnings []string) map[string]any {
	return map[string]any{
		"generatedItems":      items,
		"calendarItemCount":   len(items),
		"generatedContentIds": campaignGeneratedContentItemIDs(items),
		"warnings":            append([]string{}, warnings...),
		"summary":             campaignContentGenerationMessageText(items),
	}
}

func campaignContentGenerationMessageText(items []campaignGeneratedContentItem) string {
	return fmt.Sprintf("已生成 %d 条正文草稿。确认后会把草稿绑定到对应内容任务。", len(items))
}

func campaignContentGenerationConfirmedOutput(items []model.CampaignCalendarItem) map[string]any {
	return map[string]any{
		"calendarItems":     items,
		"calendarItemCount": len(items),
		"calendarItemIds":   campaignCalendarItemIDs(items),
		"summary":           campaignContentGenerationConfirmedMessageText(items),
	}
}

func campaignContentGenerationConfirmedMessageText(items []model.CampaignCalendarItem) string {
	return fmt.Sprintf("已确认 %d 条正文草稿并绑定到内容任务。下一步可以生成发布计划。", len(items))
}

func campaignGeneratedContentItemsFromAny(value any) []campaignGeneratedContentItem {
	switch typed := value.(type) {
	case []campaignGeneratedContentItem:
		return append([]campaignGeneratedContentItem{}, typed...)
	case []any:
		items := make([]campaignGeneratedContentItem, 0, len(typed))
		for _, raw := range typed {
			data, err := json.Marshal(raw)
			if err != nil {
				continue
			}
			var item campaignGeneratedContentItem
			if err := json.Unmarshal(data, &item); err == nil && item.CalendarItem.ID != "" && item.Content.ID != "" {
				items = append(items, item)
			}
		}
		return items
	default:
		return []campaignGeneratedContentItem{}
	}
}

func campaignPublishPlanDraftItems(campaign model.Campaign, items []model.CampaignCalendarItem, now time.Time) []campaignPublishPlanDraftItem {
	planned := []campaignPublishPlanDraftItem{}
	offset := 0
	for _, item := range items {
		draft := campaignPublishPlanDraftItem{
			CalendarItemID: item.ID,
			ContentID:      item.ContentID,
			MediaAccountID: item.MediaAccountID,
			Channel:        item.Channel,
			Title:          defaultString(strings.TrimSpace(item.Title), "战役发布计划"),
			Frequency:      model.PublishScheduleOnce,
			NextRunAt:      campaignPublishPlanDefaultRunAt(item, now, offset),
			Ready:          true,
			Blockers:       []string{},
		}
		if strings.TrimSpace(item.ContentID) == "" {
			draft.Ready = false
			draft.Blockers = append(draft.Blockers, "missing_content")
		}
		if strings.TrimSpace(item.MediaAccountID) == "" {
			draft.Ready = false
			draft.Blockers = append(draft.Blockers, "missing_media_account")
		}
		if strings.TrimSpace(item.PublishScheduleID) != "" || strings.TrimSpace(item.PublishJobID) != "" {
			draft.Ready = false
			draft.Blockers = append(draft.Blockers, "already_scheduled")
		}
		if campaignCalendarItemPublishLinkBlocked(item.Status) {
			draft.Ready = false
			draft.Blockers = append(draft.Blockers, "status_blocked")
		}
		if item.ApprovalRequired && strings.TrimSpace(item.ApprovalStatus) != "approved" {
			draft.Ready = false
			draft.Blockers = append(draft.Blockers, "approval_required")
		}
		if len(campaign.MediaAccountIDs) > 0 && !containsString(campaign.MediaAccountIDs, strings.TrimSpace(item.MediaAccountID)) {
			draft.Ready = false
			draft.Blockers = append(draft.Blockers, "account_outside_campaign_scope")
		}
		if strings.TrimSpace(item.Channel) != "" && len(campaign.Channels) > 0 && !containsString(campaign.Channels, strings.TrimSpace(item.Channel)) {
			draft.Ready = false
			draft.Blockers = append(draft.Blockers, "channel_outside_campaign_scope")
		}
		planned = append(planned, draft)
		if draft.Ready {
			offset++
		}
	}
	return planned
}

func campaignPublishPlanDefaultRunAt(item model.CampaignCalendarItem, now time.Time, offset int) time.Time {
	if item.PublishWindowStartAt != nil {
		return item.PublishWindowStartAt.UTC()
	}
	return now.Add(time.Hour + time.Duration(offset)*30*time.Minute)
}

func campaignPublishPlanOutput(items []campaignPublishPlanDraftItem, warnings []string) map[string]any {
	return map[string]any{
		"planItems": items,
		"summary":   campaignPublishPlanMessageText(items),
		"warnings":  append([]string{}, warnings...),
	}
}

func campaignPublishPlanMessageText(items []campaignPublishPlanDraftItem) string {
	ready := 0
	for _, item := range items {
		if item.Ready {
			ready++
		}
	}
	return fmt.Sprintf("已生成 %d 条发布计划草稿，其中 %d 条可确认落定时任务。", len(items), ready)
}

func campaignPublishPlanDraftItemsFromAny(value any) []campaignPublishPlanDraftItem {
	switch typed := value.(type) {
	case []campaignPublishPlanDraftItem:
		return append([]campaignPublishPlanDraftItem{}, typed...)
	case []any:
		items := make([]campaignPublishPlanDraftItem, 0, len(typed))
		for _, raw := range typed {
			data, err := json.Marshal(raw)
			if err != nil {
				continue
			}
			var item campaignPublishPlanDraftItem
			if err := json.Unmarshal(data, &item); err == nil && item.CalendarItemID != "" {
				if item.Frequency == "" {
					item.Frequency = model.PublishScheduleOnce
				}
				items = append(items, item)
			}
		}
		return items
	default:
		return []campaignPublishPlanDraftItem{}
	}
}

func campaignPublishMaterializationOutput(items []campaignPublishMaterializedItem) map[string]any {
	return map[string]any{
		"result":         items,
		"scheduledCount": len(items),
		"summary":        campaignPublishMaterializationMessageText(items),
	}
}

func campaignPublishMaterializationMessageText(items []campaignPublishMaterializedItem) string {
	return fmt.Sprintf("已创建 %d 条发布计划和定时任务。", len(items))
}

func agentSessionIfOK(session model.AgentSession, ok bool) *model.AgentSession {
	if !ok {
		return nil
	}
	return &session
}

func campaignContentPlanFromAny(value any) ai.CampaignContentPlan {
	var plan ai.CampaignContentPlan
	switch typed := value.(type) {
	case ai.CampaignContentPlan:
		plan = typed
	case map[string]any:
		raw, err := json.Marshal(typed)
		if err == nil {
			_ = json.Unmarshal(raw, &plan)
		}
	}
	return plan
}

func campaignKnowledgeCandidatesFromAny(value any) []ai.CampaignKnowledgeCandidate {
	switch typed := value.(type) {
	case []ai.CampaignKnowledgeCandidate:
		return append([]ai.CampaignKnowledgeCandidate{}, typed...)
	case []any:
		items := make([]ai.CampaignKnowledgeCandidate, 0, len(typed))
		for _, raw := range typed {
			data, err := json.Marshal(raw)
			if err != nil {
				continue
			}
			var item ai.CampaignKnowledgeCandidate
			if err := json.Unmarshal(data, &item); err == nil {
				items = append(items, item)
			}
		}
		return items
	default:
		return []ai.CampaignKnowledgeCandidate{}
	}
}

func campaignKnowledgeRecommendationsFromAny(value any) []ai.CampaignKnowledgeRecommendation {
	switch typed := value.(type) {
	case []ai.CampaignKnowledgeRecommendation:
		return append([]ai.CampaignKnowledgeRecommendation{}, typed...)
	case []any:
		items := make([]ai.CampaignKnowledgeRecommendation, 0, len(typed))
		for _, raw := range typed {
			data, err := json.Marshal(raw)
			if err != nil {
				continue
			}
			var item ai.CampaignKnowledgeRecommendation
			if err := json.Unmarshal(data, &item); err == nil {
				items = append(items, item)
			}
		}
		return items
	default:
		return []ai.CampaignKnowledgeRecommendation{}
	}
}

func campaignContentPlanAccountCandidatesFromAny(value any) []ai.CampaignContentPlanAccountCandidate {
	candidates := campaignAccountCandidatesFromAny(value)
	items := make([]ai.CampaignContentPlanAccountCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		items = append(items, ai.CampaignContentPlanAccountCandidate{
			AccountID:      candidate.Account.ID,
			AccountName:    candidate.Account.Name,
			PlatformID:     candidate.Account.PlatformID,
			PlatformName:   candidate.Platform.Name,
			PlatformType:   candidate.Platform.Type,
			Positioning:    candidate.Account.Positioning,
			TargetAudience: candidate.Account.TargetAudience,
			Categories:     append([]string{}, candidate.Account.ContentCategories...),
			Score:          candidate.Score,
			Recommended:    candidate.Recommended,
		})
	}
	return items
}

func campaignAccountSelectedIDsFromRequestOrArtifact(requestIDs []string, content map[string]any) []string {
	ids := uniqueStrings(cleanKeywords(requestIDs))
	if len(ids) > 0 {
		return ids
	}
	if values, ok := content["recommendedAccountIds"].([]string); ok {
		return uniqueStrings(cleanKeywords(values))
	}
	if values, ok := content["recommendedAccountIds"].([]any); ok {
		for _, value := range values {
			if text, ok := value.(string); ok {
				ids = append(ids, text)
			}
		}
		return uniqueStrings(cleanKeywords(ids))
	}
	return []string{}
}

func (h *WorkspaceHandler) validateCampaignAccountSelection(workspaceID string, accountIDs []string) error {
	if len(accountIDs) == 0 {
		return nil
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, accountID := range accountIDs {
		account, ok := h.mediaAccountByID(workspaceID, accountID)
		if !ok {
			return fmt.Errorf("selected media account %s was not found", accountID)
		}
		if account.Status != "connected" {
			return fmt.Errorf("selected media account %s is not connected", accountID)
		}
	}
	return nil
}

func campaignAccountCandidatesFromAny(value any) []campaignAccountResourceCandidate {
	switch typed := value.(type) {
	case []campaignAccountResourceCandidate:
		return append([]campaignAccountResourceCandidate{}, typed...)
	case []any:
		items := make([]campaignAccountResourceCandidate, 0, len(typed))
		for _, raw := range typed {
			if item, ok := campaignAccountCandidateFromAny(raw); ok {
				items = append(items, item)
			}
		}
		return items
	default:
		return []campaignAccountResourceCandidate{}
	}
}

func campaignAccountCandidateFromAny(value any) (campaignAccountResourceCandidate, bool) {
	raw, ok := value.(map[string]any)
	if !ok {
		return campaignAccountResourceCandidate{}, false
	}
	item := campaignAccountResourceCandidate{}
	if score, ok := raw["score"].(float64); ok {
		item.Score = score
	}
	if recommended, ok := raw["recommended"].(bool); ok {
		item.Recommended = recommended
	}
	if publishable, ok := raw["publishable"].(bool); ok {
		item.Publishable = publishable
	}
	if freshness, ok := raw["dataFreshness"].(string); ok {
		item.DataFreshness = freshness
	}
	if reasons, ok := raw["reasons"].([]any); ok {
		for _, reason := range reasons {
			if text, ok := reason.(string); ok {
				item.Reasons = append(item.Reasons, text)
			}
		}
	}
	if warnings, ok := raw["warnings"].([]any); ok {
		for _, warning := range warnings {
			if text, ok := warning.(string); ok {
				item.Warnings = append(item.Warnings, text)
			}
		}
	}
	if account, ok := raw["account"].(map[string]any); ok {
		item.Account = campaignMediaAccountFromAny(account)
	}
	if platform, ok := raw["platform"].(map[string]any); ok {
		item.Platform = campaignMediaPlatformFromAny(platform)
	}
	return item, item.Account.ID != ""
}

func campaignMediaAccountFromAny(raw map[string]any) model.MediaAccount {
	account := model.MediaAccount{}
	if value, ok := raw["id"].(string); ok {
		account.ID = value
	}
	if value, ok := raw["workspaceId"].(string); ok {
		account.WorkspaceID = value
	}
	if value, ok := raw["platformId"].(string); ok {
		account.PlatformID = value
	}
	if value, ok := raw["name"].(string); ok {
		account.Name = value
	}
	if value, ok := raw["status"].(string); ok {
		account.Status = value
	}
	if value, ok := raw["positioning"].(string); ok {
		account.Positioning = value
	}
	if value, ok := raw["targetAudience"].(string); ok {
		account.TargetAudience = value
	}
	account.ContentCategories = stringSliceFromAny(raw["contentCategories"])
	return account
}

func campaignMediaPlatformFromAny(raw map[string]any) model.MediaPlatform {
	platform := model.MediaPlatform{}
	if value, ok := raw["id"].(string); ok {
		platform.ID = value
	}
	if value, ok := raw["name"].(string); ok {
		platform.Name = value
	}
	if value, ok := raw["type"].(string); ok {
		platform.Type = value
	}
	if value, ok := raw["enabled"].(bool); ok {
		platform.Enabled = value
	}
	return platform
}

func stringFromAny(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	default:
		return ""
	}
}

func stringSliceFromAny(value any) []string {
	switch typed := value.(type) {
	case []string:
		return uniqueStrings(cleanKeywords(typed))
	case []any:
		values := make([]string, 0, len(typed))
		for _, item := range typed {
			if text, ok := item.(string); ok {
				values = append(values, text)
			}
		}
		return uniqueStrings(cleanKeywords(values))
	default:
		return []string{}
	}
}

func (h *WorkspaceHandler) campaignWorkflowByID(workspaceID string, workflowID string) (model.CampaignWorkflow, bool) {
	for _, item := range h.campaignWorkflows {
		if item.WorkspaceID == workspaceID && item.ID == workflowID {
			return item, true
		}
	}
	return model.CampaignWorkflow{}, false
}

func (h *WorkspaceHandler) campaignWorkflowNodeByKey(workspaceID string, workflowID string, nodeKey string) (model.CampaignWorkflowNode, bool) {
	for _, item := range h.campaignWorkflowNodes {
		if item.WorkspaceID == workspaceID && item.WorkflowID == workflowID && item.NodeKey == nodeKey {
			return item, true
		}
	}
	return model.CampaignWorkflowNode{}, false
}

func (h *WorkspaceHandler) nextCampaignWorkflowArtifactVersion(workspaceID string, workflowID string, artifactType string) int {
	version := 1
	for _, item := range h.campaignWorkflowArtifacts {
		if item.WorkspaceID == workspaceID && item.WorkflowID == workflowID && item.ArtifactType == artifactType && item.Version >= version {
			version = item.Version + 1
		}
	}
	return version
}

func (h *WorkspaceHandler) activeCampaignWorkflowArtifactLocked(workspaceID string, workflowID string, artifactType string) (model.CampaignWorkflowArtifact, bool) {
	for _, item := range h.campaignWorkflowArtifacts {
		if item.WorkspaceID == workspaceID &&
			item.WorkflowID == workflowID &&
			item.ArtifactType == artifactType &&
			item.Status == model.CampaignWorkflowArtifactActive {
			return item, true
		}
	}
	return model.CampaignWorkflowArtifact{}, false
}

func (h *WorkspaceHandler) acceptedCampaignWorkflowArtifactLocked(workspaceID string, workflowID string, artifactType string) (model.CampaignWorkflowArtifact, bool) {
	for _, item := range h.campaignWorkflowArtifacts {
		if item.WorkspaceID == workspaceID &&
			item.WorkflowID == workflowID &&
			item.ArtifactType == artifactType &&
			item.Status == model.CampaignWorkflowArtifactAccepted {
			return item, true
		}
	}
	return model.CampaignWorkflowArtifact{}, false
}

func (h *WorkspaceHandler) replaceCampaignWorkflowLocked(item model.CampaignWorkflow) {
	for index := range h.campaignWorkflows {
		if h.campaignWorkflows[index].WorkspaceID == item.WorkspaceID && h.campaignWorkflows[index].ID == item.ID {
			h.campaignWorkflows[index] = item
			return
		}
	}
	h.campaignWorkflows = append([]model.CampaignWorkflow{item}, h.campaignWorkflows...)
}

func (h *WorkspaceHandler) replaceCampaignWorkflowNodeLocked(item model.CampaignWorkflowNode) {
	for index := range h.campaignWorkflowNodes {
		if h.campaignWorkflowNodes[index].WorkspaceID == item.WorkspaceID && h.campaignWorkflowNodes[index].ID == item.ID {
			h.campaignWorkflowNodes[index] = item
			return
		}
	}
	h.campaignWorkflowNodes = append(h.campaignWorkflowNodes, item)
}

func (h *WorkspaceHandler) replaceCampaignWorkflowArtifactLocked(item model.CampaignWorkflowArtifact) {
	for index := range h.campaignWorkflowArtifacts {
		if h.campaignWorkflowArtifacts[index].WorkspaceID == item.WorkspaceID && h.campaignWorkflowArtifacts[index].ID == item.ID {
			h.campaignWorkflowArtifacts[index] = item
			return
		}
	}
	h.campaignWorkflowArtifacts = append(h.campaignWorkflowArtifacts, item)
}

func (h *WorkspaceHandler) supersedeCampaignWorkflowArtifactsLocked(workspaceID string, workflowID string, artifactType string) {
	for index := range h.campaignWorkflowArtifacts {
		if h.campaignWorkflowArtifacts[index].WorkspaceID == workspaceID &&
			h.campaignWorkflowArtifacts[index].WorkflowID == workflowID &&
			h.campaignWorkflowArtifacts[index].ArtifactType == artifactType &&
			h.campaignWorkflowArtifacts[index].Status == model.CampaignWorkflowArtifactActive {
			h.campaignWorkflowArtifacts[index].Status = model.CampaignWorkflowArtifactSuperseded
		}
	}
}
