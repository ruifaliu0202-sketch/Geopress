package handler

import (
	"context"
	"net/http"
	"strings"
	"time"

	"geopress/backend/internal/http/middleware"
	"geopress/backend/internal/model"

	"github.com/gin-gonic/gin"
)

const (
	agentKeyCampaign               = "campaign_agent"
	agentEntryIntentCampaignCreate = "campaign.create"
	agentWorkflowCampaignCreate    = "campaign_creation_v1"
	agentWorkflowVersionV1         = "v1"

	agentNodeGoalIntake = "goal_intake"

	agentActionSubmitGoal          = "submit_goal"
	agentActionEditArtifact        = "edit_artifact"
	agentActionRegenerate          = "regenerate"
	agentActionConfirm             = "confirm"
	agentActionRunKnowledgeContext = "run_knowledge_context"
	agentActionRunAccountResource  = "run_account_resource"
	agentActionRunContentPlan      = "run_content_plan"
	agentActionMaterializeContent  = "materialize_content"
	agentActionGenerateContent     = "generate_content"
	agentActionConfirmContent      = "confirm_content"
	agentActionGeneratePublishPlan = "generate_publish_plan"
	agentActionConfirmPublishPlan  = "confirm_publish_plan"
	agentActionContinue            = "continue"
	agentActionDiscard             = "discard"
	agentActionHideSession         = "hide_session"
)

type createAgentSessionRequest struct {
	AgentKey    string         `json:"agentKey"`
	Surface     string         `json:"surface"`
	EntryIntent string         `json:"entryIntent"`
	Metadata    map[string]any `json:"metadata"`
}

type agentSessionResponse struct {
	Session        model.AgentSession          `json:"session"`
	Messages       []model.AgentMessage        `json:"messages"`
	ActiveWorkflow *model.CampaignWorkflow     `json:"activeWorkflow,omitempty"`
	CurrentNode    *model.CampaignWorkflowNode `json:"currentNode,omitempty"`
}

func (h *WorkspaceHandler) CreateAgentSession(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	var req createAgentSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	agentKey := strings.TrimSpace(req.AgentKey)
	if agentKey == "" {
		agentKey = agentKeyCampaign
	}
	surface := defaultString(strings.TrimSpace(req.Surface), "campaigns")
	entryIntent := strings.TrimSpace(req.EntryIntent)
	if entryIntent == "" && agentKey == agentKeyCampaign {
		entryIntent = agentEntryIntentCampaignCreate
	}
	if agentKey != agentKeyCampaign || entryIntent != agentEntryIntentCampaignCreate {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported agent entry intent"})
		return
	}

	h.mu.RLock()
	user, userOK := h.userByID(userID)
	session, found := h.findActiveAgentSessionLocked(workspaceID, userID, agentKey, surface, entryIntent)
	h.mu.RUnlock()
	if !userOK {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}

	now := time.Now().UTC()
	created := false
	var promptMessage *model.AgentMessage
	if !found {
		sessionID, err := secureRandomID("ags")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session id generation failed"})
			return
		}
		session = model.AgentSession{
			ID:                        sessionID,
			WorkspaceID:               workspaceID,
			UserID:                    user.ID,
			AgentKey:                  agentKey,
			Surface:                   surface,
			EntryIntent:               entryIntent,
			WorkflowDefinitionKey:     agentWorkflowCampaignCreate,
			WorkflowDefinitionVersion: agentWorkflowVersionV1,
			CurrentNodeKey:            agentNodeGoalIntake,
			Status:                    model.AgentSessionActive,
			WindowState:               model.AgentSessionWindowOpen,
			AllowedActions:            campaignAgentGoalIntakeAllowedActions(),
			Metadata:                  mergeAnyMaps(nonNilMap(req.Metadata), map[string]any{"controlledInput": true}),
			CreatedAt:                 now,
			UpdatedAt:                 now,
		}
		messageID, err := secureRandomID("agm")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
			return
		}
		message := model.AgentMessage{
			ID:          messageID,
			WorkspaceID: workspaceID,
			SessionID:   session.ID,
			ActorType:   model.AgentMessageActorAI,
			MessageType: model.AgentMessagePrompt,
			ContentText: "我已进入「创建战役」流程。当前节点只接收战役目标，提交后我会拆解为目标、受众、产品、周期和成功指标。",
			Content: map[string]any{
				"nodeKey":        agentNodeGoalIntake,
				"allowedActions": session.AllowedActions,
			},
			ActionType: agentActionSubmitGoal,
			CreatedAt:  now,
		}
		promptMessage = &message
		created = true
	} else {
		session.WindowState = model.AgentSessionWindowOpen
		session.UpdatedAt = now
		if len(session.AllowedActions) == 0 {
			session.AllowedActions = allowedActionsForAgentSession(session)
		}
		session.Metadata = mergeAnyMaps(session.Metadata, req.Metadata)
	}

	if promptMessage != nil {
		if err := h.saveAgentSessionWithMessages(c.Request.Context(), session, *promptMessage); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session was not persisted"})
			return
		}
	} else if err := h.saveAgentSession(c.Request.Context(), session); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session was not persisted"})
		return
	}

	h.mu.Lock()
	h.replaceAgentSessionLocked(session)
	if promptMessage != nil {
		h.agentMessages = append(h.agentMessages, *promptMessage)
	}
	messages := h.agentMessagesForSessionLocked(workspaceID, session.ID)
	activeWorkflow, activeWorkflowOK := h.campaignWorkflowByID(workspaceID, session.ActiveWorkflowID)
	currentNode, currentNodeOK := h.campaignWorkflowNodeByKey(workspaceID, session.ActiveWorkflowID, session.CurrentNodeKey)
	h.mu.Unlock()

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, buildAgentSessionResponse(session, messages, activeWorkflow, activeWorkflowOK, currentNode, currentNodeOK))
}

func (h *WorkspaceHandler) GetAgentSession(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	sessionID := strings.TrimSpace(c.Param("sessionId"))
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sessionId is required"})
		return
	}

	h.mu.RLock()
	session, found := h.agentSessionByIDLocked(workspaceID, userID, sessionID)
	if !found {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	messages := h.agentMessagesForSessionLocked(workspaceID, session.ID)
	activeWorkflow, activeWorkflowOK := h.campaignWorkflowByID(workspaceID, session.ActiveWorkflowID)
	currentNode, currentNodeOK := h.campaignWorkflowNodeByKey(workspaceID, session.ActiveWorkflowID, session.CurrentNodeKey)
	h.mu.RUnlock()

	c.JSON(http.StatusOK, buildAgentSessionResponse(session, messages, activeWorkflow, activeWorkflowOK, currentNode, currentNodeOK))
}

func (h *WorkspaceHandler) HideAgentSession(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	sessionID := strings.TrimSpace(c.Param("sessionId"))
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sessionId is required"})
		return
	}

	h.mu.RLock()
	session, found := h.agentSessionByIDLocked(workspaceID, userID, sessionID)
	h.mu.RUnlock()
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	now := time.Now().UTC()
	session.WindowState = model.AgentSessionWindowHidden
	session.UpdatedAt = now
	if err := h.saveAgentSession(c.Request.Context(), session); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session hide was not persisted"})
		return
	}
	h.mu.Lock()
	h.replaceAgentSessionLocked(session)
	messages := h.agentMessagesForSessionLocked(workspaceID, session.ID)
	activeWorkflow, activeWorkflowOK := h.campaignWorkflowByID(workspaceID, session.ActiveWorkflowID)
	currentNode, currentNodeOK := h.campaignWorkflowNodeByKey(workspaceID, session.ActiveWorkflowID, session.CurrentNodeKey)
	h.mu.Unlock()
	c.JSON(http.StatusOK, buildAgentSessionResponse(session, messages, activeWorkflow, activeWorkflowOK, currentNode, currentNodeOK))
}

func (h *WorkspaceHandler) CancelAgentSession(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	sessionID := strings.TrimSpace(c.Param("sessionId"))
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sessionId is required"})
		return
	}

	h.mu.RLock()
	session, found := h.agentSessionByIDLocked(workspaceID, userID, sessionID)
	h.mu.RUnlock()
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent session not found"})
		return
	}
	if session.Status != model.AgentSessionActive {
		c.JSON(http.StatusConflict, gin.H{"error": "agent session cannot be canceled in current status"})
		return
	}
	now := time.Now().UTC()
	userMessage, err := newAgentMessage(workspaceID, session.ID, session.ActiveWorkflowID, "", model.AgentMessageActorUser, model.AgentMessageAction, "退出当前 Agent 流程", map[string]any{
		"nodeKey": session.CurrentNodeKey,
	}, agentActionDiscard, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
		return
	}
	systemMessage, err := newAgentMessage(workspaceID, session.ID, session.ActiveWorkflowID, "", model.AgentMessageActorSystem, model.AgentMessageSystem, "当前 Agent 会话已终止。隐藏窗口不会再影响任何工作流。", map[string]any{
		"allowedActions": campaignAgentTerminalAllowedActions(),
	}, agentActionDiscard, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "agent message id generation failed"})
		return
	}
	// 退出会话是流程状态，不等同于 UI 隐藏；它会收窄后续动作，防止继续接收当前节点输入。
	session.Status = model.AgentSessionCanceled
	session.WindowState = model.AgentSessionWindowOpen
	session.AllowedActions = campaignAgentTerminalAllowedActions()
	session.UpdatedAt = now
	if err := h.saveAgentSessionWithMessages(c.Request.Context(), session, userMessage, systemMessage); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "agent session cancel was not persisted"})
		return
	}
	h.mu.Lock()
	h.replaceAgentSessionLocked(session)
	h.agentMessages = append(h.agentMessages, userMessage, systemMessage)
	messages := h.agentMessagesForSessionLocked(workspaceID, session.ID)
	activeWorkflow, activeWorkflowOK := h.campaignWorkflowByID(workspaceID, session.ActiveWorkflowID)
	currentNode, currentNodeOK := h.campaignWorkflowNodeByKey(workspaceID, session.ActiveWorkflowID, session.CurrentNodeKey)
	h.mu.Unlock()
	c.JSON(http.StatusOK, buildAgentSessionResponse(session, messages, activeWorkflow, activeWorkflowOK, currentNode, currentNodeOK))
}

func buildAgentSessionResponse(session model.AgentSession, messages []model.AgentMessage, workflow model.CampaignWorkflow, workflowOK bool, node model.CampaignWorkflowNode, nodeOK bool) agentSessionResponse {
	if messages == nil {
		messages = []model.AgentMessage{}
	}
	response := agentSessionResponse{
		Session:  session,
		Messages: messages,
	}
	if workflowOK {
		item := workflow
		response.ActiveWorkflow = &item
	}
	if nodeOK {
		item := node
		response.CurrentNode = &item
	}
	return response
}

func campaignAgentGoalIntakeAllowedActions() []string {
	return []string{agentActionSubmitGoal, agentActionHideSession, agentActionDiscard}
}

func campaignAgentBriefReviewAllowedActions() []string {
	return []string{agentActionEditArtifact, agentActionRegenerate, agentActionConfirm, agentActionDiscard, agentActionHideSession}
}

func campaignAgentKnowledgeContextAllowedActions() []string {
	return []string{agentActionRunKnowledgeContext, agentActionContinue, agentActionDiscard, agentActionHideSession}
}

func campaignAgentAccountResourceAllowedActions() []string {
	return []string{agentActionRunAccountResource, agentActionContinue, agentActionDiscard, agentActionHideSession}
}

func campaignAgentContentPlanAllowedActions() []string {
	return []string{agentActionRunContentPlan, agentActionContinue, agentActionHideSession, agentActionDiscard}
}

func campaignAgentContentMaterializationAllowedActions() []string {
	return []string{agentActionMaterializeContent, agentActionHideSession, agentActionDiscard}
}

func campaignAgentContentGenerationAllowedActions() []string {
	return []string{agentActionGenerateContent, agentActionConfirmContent, agentActionHideSession, agentActionDiscard}
}

func campaignAgentPublishPlanAllowedActions() []string {
	return []string{agentActionGeneratePublishPlan, agentActionConfirmPublishPlan, agentActionHideSession, agentActionDiscard}
}

func campaignAgentPublishMaterializationAllowedActions() []string {
	return []string{agentActionConfirmPublishPlan, agentActionHideSession, agentActionDiscard}
}

func campaignAgentTerminalAllowedActions() []string {
	return []string{agentActionHideSession}
}

func allowedActionsForAgentSession(session model.AgentSession) []string {
	if session.Status == model.AgentSessionCompleted || session.Status == model.AgentSessionCanceled || session.Status == model.AgentSessionFailed {
		return campaignAgentTerminalAllowedActions()
	}
	if session.CurrentNodeKey == campaignWorkflowNodeGoalBrief {
		return campaignAgentBriefReviewAllowedActions()
	}
	if session.CurrentNodeKey == campaignWorkflowNodeKnowledgeContext {
		return campaignAgentKnowledgeContextAllowedActions()
	}
	if session.CurrentNodeKey == campaignWorkflowNodeAccountResource {
		return campaignAgentAccountResourceAllowedActions()
	}
	if session.CurrentNodeKey == campaignWorkflowNodeContentPlan {
		return campaignAgentContentPlanAllowedActions()
	}
	if session.CurrentNodeKey == campaignWorkflowNodeContentMaterialization {
		return campaignAgentContentMaterializationAllowedActions()
	}
	if session.CurrentNodeKey == campaignWorkflowNodeContentGeneration {
		return campaignAgentContentGenerationAllowedActions()
	}
	if session.CurrentNodeKey == campaignWorkflowNodePublishPlan {
		return campaignAgentPublishPlanAllowedActions()
	}
	if session.CurrentNodeKey == campaignWorkflowNodePublishMaterialization {
		return campaignAgentPublishMaterializationAllowedActions()
	}
	return campaignAgentGoalIntakeAllowedActions()
}

func (h *WorkspaceHandler) saveAgentSessionWithMessages(ctx context.Context, session model.AgentSession, messages ...model.AgentMessage) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	return h.db.SaveAgentSessionWithMessages(ctx, session, messages...)
}

func (h *WorkspaceHandler) saveAgentSession(ctx context.Context, session model.AgentSession) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	return h.db.SaveAgentSession(ctx, session)
}

func (h *WorkspaceHandler) saveAgentMessage(ctx context.Context, message model.AgentMessage) error {
	if h.db == nil || h.db.SQL() == nil {
		return nil
	}
	return h.db.SaveAgentMessage(ctx, message)
}

func (h *WorkspaceHandler) loadActiveAgentSessionForWorkflowLocked(workspaceID, userID, workflowID, requestSessionID string) (model.AgentSession, bool) {
	sessionID := strings.TrimSpace(requestSessionID)
	for _, item := range h.agentSessions {
		if item.WorkspaceID != workspaceID || item.UserID != userID {
			continue
		}
		if sessionID != "" {
			if item.ID == sessionID {
				return item, true
			}
			continue
		}
		if workflowID != "" && item.ActiveWorkflowID == workflowID {
			return item, true
		}
	}
	return model.AgentSession{}, false
}

func (h *WorkspaceHandler) applyAgentSessionWorkflowState(ctx context.Context, session model.AgentSession, status model.AgentSessionStatus, nodeKey string, allowedActions []string, messages ...model.AgentMessage) error {
	if session.ID == "" {
		return nil
	}
	now := time.Now().UTC()
	session.Status = status
	session.WindowState = model.AgentSessionWindowOpen
	session.CurrentNodeKey = nodeKey
	session.AllowedActions = append([]string{}, allowedActions...)
	session.UpdatedAt = now
	if err := h.saveAgentSessionWithMessages(ctx, session, messages...); err != nil {
		return err
	}
	h.mu.Lock()
	h.replaceAgentSessionLocked(session)
	h.agentMessages = append(h.agentMessages, messages...)
	h.mu.Unlock()
	return nil
}

func newAgentMessage(workspaceID, sessionID, workflowID, nodeID string, actor model.AgentMessageActorType, messageType model.AgentMessageType, text string, content map[string]any, actionType string, now time.Time) (model.AgentMessage, error) {
	messageID, err := secureRandomID("agm")
	if err != nil {
		return model.AgentMessage{}, err
	}
	return model.AgentMessage{
		ID:          messageID,
		WorkspaceID: workspaceID,
		SessionID:   sessionID,
		WorkflowID:  workflowID,
		NodeID:      nodeID,
		ActorType:   actor,
		MessageType: messageType,
		ContentText: text,
		Content:     content,
		ActionType:  actionType,
		CreatedAt:   now,
	}, nil
}

func (h *WorkspaceHandler) findActiveAgentSessionLocked(workspaceID, userID, agentKey, surface, entryIntent string) (model.AgentSession, bool) {
	for _, item := range h.agentSessions {
		if item.WorkspaceID == workspaceID &&
			item.UserID == userID &&
			item.AgentKey == agentKey &&
			item.Surface == surface &&
			item.EntryIntent == entryIntent &&
			item.Status == model.AgentSessionActive {
			return item, true
		}
	}
	return model.AgentSession{}, false
}

func (h *WorkspaceHandler) agentSessionByIDLocked(workspaceID, userID, sessionID string) (model.AgentSession, bool) {
	for _, item := range h.agentSessions {
		if item.WorkspaceID == workspaceID && item.UserID == userID && item.ID == sessionID {
			return item, true
		}
	}
	return model.AgentSession{}, false
}

func (h *WorkspaceHandler) agentMessagesForSessionLocked(workspaceID, sessionID string) []model.AgentMessage {
	items := make([]model.AgentMessage, 0)
	for _, item := range h.agentMessages {
		if item.WorkspaceID == workspaceID && item.SessionID == sessionID {
			items = append(items, item)
		}
	}
	return items
}

func (h *WorkspaceHandler) replaceAgentSessionLocked(item model.AgentSession) {
	for index := range h.agentSessions {
		if h.agentSessions[index].WorkspaceID == item.WorkspaceID && h.agentSessions[index].ID == item.ID {
			h.agentSessions[index] = item
			return
		}
	}
	h.agentSessions = append([]model.AgentSession{item}, h.agentSessions...)
}
