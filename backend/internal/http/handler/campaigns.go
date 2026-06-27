package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/http/middleware"
	"geopress/backend/internal/model"

	"github.com/gin-gonic/gin"
)

type createCampaignRequest struct {
	Name            string               `json:"name"`
	Description     string               `json:"description"`
	Status          model.CampaignStatus `json:"status"`
	Goal            string               `json:"goal"`
	Products        []string             `json:"products"`
	TargetAudiences []string             `json:"targetAudiences"`
	Channels        []string             `json:"channels"`
	MediaAccountIDs []string             `json:"mediaAccountIds"`
	StartAt         *time.Time           `json:"startAt"`
	EndAt           *time.Time           `json:"endAt"`
	BudgetCents     int                  `json:"budgetCents"`
	Currency        string               `json:"currency"`
	ContentQuota    int                  `json:"contentQuota"`
	ApprovalPolicy  string               `json:"approvalPolicy"`
	SuccessMetrics  []string             `json:"successMetrics"`
	Metadata        map[string]any       `json:"metadata"`
}

type updateCampaignRequest struct {
	Name            *string               `json:"name"`
	Description     *string               `json:"description"`
	Status          *model.CampaignStatus `json:"status"`
	Goal            *string               `json:"goal"`
	Products        []string              `json:"products"`
	TargetAudiences []string              `json:"targetAudiences"`
	Channels        []string              `json:"channels"`
	MediaAccountIDs []string              `json:"mediaAccountIds"`
	StartAt         optionalCampaignTime  `json:"startAt"`
	EndAt           optionalCampaignTime  `json:"endAt"`
	BudgetCents     *int                  `json:"budgetCents"`
	Currency        *string               `json:"currency"`
	ContentQuota    *int                  `json:"contentQuota"`
	ApprovalPolicy  *string               `json:"approvalPolicy"`
	SuccessMetrics  []string              `json:"successMetrics"`
	Metadata        map[string]any        `json:"metadata"`
}

type optionalCampaignTime struct {
	set   bool
	value *time.Time
}

func (value *optionalCampaignTime) UnmarshalJSON(data []byte) error {
	value.set = true
	if strings.TrimSpace(string(data)) == "null" {
		value.value = nil
		return nil
	}
	var parsed time.Time
	if err := json.Unmarshal(data, &parsed); err != nil {
		return err
	}
	utc := parsed.UTC()
	value.value = &utc
	return nil
}

type createCampaignCalendarItemRequest struct {
	TopicID              string                           `json:"topicId"`
	ContentID            string                           `json:"contentId"`
	PublishScheduleID    string                           `json:"publishScheduleId"`
	PublishJobID         string                           `json:"publishJobId"`
	MediaAccountID       string                           `json:"mediaAccountId"`
	AssignedUserID       string                           `json:"assignedUserId"`
	Title                string                           `json:"title"`
	Brief                string                           `json:"brief"`
	ContentType          string                           `json:"contentType"`
	Channel              string                           `json:"channel"`
	PublishWindowStartAt *time.Time                       `json:"publishWindowStartAt"`
	PublishWindowEndAt   *time.Time                       `json:"publishWindowEndAt"`
	Status               model.CampaignCalendarItemStatus `json:"status"`
	DependencyItemIDs    []string                         `json:"dependencyItemIds"`
	ApprovalRequired     bool                             `json:"approvalRequired"`
	ApprovalStatus       string                           `json:"approvalStatus"`
	Metadata             map[string]any                   `json:"metadata"`
}

type createCampaignTopicRequest struct {
	Title          string                    `json:"title"`
	Brief          string                    `json:"brief"`
	ContentType    string                    `json:"contentType"`
	TargetAudience string                    `json:"targetAudience"`
	FunnelStage    string                    `json:"funnelStage"`
	Keywords       []string                  `json:"keywords"`
	Status         model.CampaignTopicStatus `json:"status"`
	ContentID      string                    `json:"contentId"`
	Metadata       map[string]any            `json:"metadata"`
}

type campaignAttributionRequest struct {
	Source                string   `json:"source"`
	EntryPoint            string   `json:"entryPoint"`
	RequestID             string   `json:"requestId"`
	SkillPackageVersionID string   `json:"skillPackageVersionId"`
	KnowledgeBaseIDs      []string `json:"knowledgeBaseIds"`
	OperatorNotes         string   `json:"operatorNotes"`
}

type campaignAccountScopeRequest struct {
	MediaAccountIDs []string `json:"mediaAccountIds"`
	Channels        []string `json:"channels"`
}

type campaignPlanDraftRequest struct {
	CampaignID      string                      `json:"campaignId"`
	Theme           string                      `json:"theme"`
	Constraints     []string                    `json:"constraints"`
	TargetAudiences []string                    `json:"targetAudiences"`
	Products        []string                    `json:"products"`
	Channels        []string                    `json:"channels"`
	ContentTypes    []string                    `json:"contentTypes"`
	SuccessMetrics  []string                    `json:"successMetrics"`
	AccountScope    campaignAccountScopeRequest `json:"accountScope"`
	PlanningWindow  struct {
		StartAt *time.Time `json:"startAt"`
		EndAt   *time.Time `json:"endAt"`
	} `json:"planningWindow"`
	Metadata    map[string]any             `json:"metadata"`
	Attribution campaignAttributionRequest `json:"attribution"`
}

type enrollCampaignContentRequest struct {
	TopicID              string                     `json:"topicId"`
	ContentID            string                     `json:"contentId"`
	MediaAccountID       string                     `json:"mediaAccountId"`
	AssignedUserID       string                     `json:"assignedUserId"`
	Title                string                     `json:"title"`
	Brief                string                     `json:"brief"`
	ContentType          string                     `json:"contentType"`
	Channel              string                     `json:"channel"`
	PublishWindowStartAt *time.Time                 `json:"publishWindowStartAt"`
	PublishWindowEndAt   *time.Time                 `json:"publishWindowEndAt"`
	DependencyItemIDs    []string                   `json:"dependencyItemIds"`
	ApprovalRequired     bool                       `json:"approvalRequired"`
	ApprovalStatus       string                     `json:"approvalStatus"`
	Metadata             map[string]any             `json:"metadata"`
	Attribution          campaignAttributionRequest `json:"attribution"`
}

func (h *WorkspaceHandler) ListCampaigns(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	h.mu.RLock()
	items := filterByWorkspace(h.campaigns, workspaceID, func(item model.Campaign) string { return item.WorkspaceID })
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) CreateCampaign(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	var req createCampaignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	status := req.Status
	if status == "" {
		status = model.CampaignDraft
	}
	if !validCampaignStatus(status) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid campaign status"})
		return
	}
	// 新建战役只能从 draft/planned/active 进入，归档和完成态必须来自真实运营过程，避免前端直接制造终态数据。
	if status == model.CampaignPaused || status == model.CampaignCompleted || status == model.CampaignArchived {
		c.JSON(http.StatusConflict, gin.H{"error": "campaign cannot be created in this status"})
		return
	}
	if !validCampaignTimeline(req.StartAt, req.EndAt) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "endAt must be after startAt"})
		return
	}
	if req.BudgetCents < 0 || req.ContentQuota < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "budgetCents and contentQuota cannot be negative"})
		return
	}
	mediaAccountIDs := uniqueStrings(cleanKeywords(req.MediaAccountIDs))

	h.mu.RLock()
	if !hasMediaAccounts(h.accounts, workspaceID, mediaAccountIDs) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	h.mu.RUnlock()

	now := time.Now().UTC()
	campaign := model.Campaign{
		ID:              fmt.Sprintf("cmp_%d", now.UnixNano()),
		WorkspaceID:     workspaceID,
		Name:            name,
		Description:     strings.TrimSpace(req.Description),
		Status:          status,
		Goal:            strings.TrimSpace(req.Goal),
		Products:        uniqueStrings(cleanKeywords(req.Products)),
		TargetAudiences: uniqueStrings(cleanKeywords(req.TargetAudiences)),
		Channels:        uniqueStrings(cleanKeywords(req.Channels)),
		MediaAccountIDs: mediaAccountIDs,
		StartAt:         utcTimePtr(req.StartAt),
		EndAt:           utcTimePtr(req.EndAt),
		BudgetCents:     req.BudgetCents,
		Currency:        defaultString(strings.ToUpper(strings.TrimSpace(req.Currency)), "CNY"),
		ContentQuota:    req.ContentQuota,
		ApprovalPolicy:  defaultString(strings.TrimSpace(req.ApprovalPolicy), "manual"),
		SuccessMetrics:  uniqueStrings(cleanKeywords(req.SuccessMetrics)),
		Metadata:        defaultAnyMap(req.Metadata),
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	if err := h.saveCampaign(c.Request.Context(), campaign); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign was not persisted"})
		return
	}

	h.mu.Lock()
	h.campaigns = append([]model.Campaign{campaign}, h.campaigns...)
	h.mu.Unlock()
	c.JSON(http.StatusCreated, campaign)
}

func (h *WorkspaceHandler) UpdateCampaign(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	campaignID := strings.TrimSpace(c.Param("campaignId"))
	if campaignID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "campaignId is required"})
		return
	}

	var req updateCampaignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	campaign, found := h.campaignByID(workspaceID, campaignID)
	if !found {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
		return
	}
	if req.Status != nil && !canTransitionCampaignStatus(campaign.Status, *req.Status) {
		h.mu.RUnlock()
		c.JSON(http.StatusConflict, gin.H{"error": "invalid campaign status transition"})
		return
	}
	mediaAccountIDs := campaign.MediaAccountIDs
	if req.MediaAccountIDs != nil {
		mediaAccountIDs = uniqueStrings(cleanKeywords(req.MediaAccountIDs))
	}
	if !hasMediaAccounts(h.accounts, workspaceID, mediaAccountIDs) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	h.mu.RUnlock()

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
			return
		}
		campaign.Name = name
	}
	if req.Description != nil {
		campaign.Description = strings.TrimSpace(*req.Description)
	}
	if req.Status != nil {
		// 状态机由后端兜底，确保归档/完成后的战役不能被普通更新重新投入执行。
		campaign.Status = *req.Status
	}
	if req.Goal != nil {
		campaign.Goal = strings.TrimSpace(*req.Goal)
	}
	if req.Products != nil {
		campaign.Products = uniqueStrings(cleanKeywords(req.Products))
	}
	if req.TargetAudiences != nil {
		campaign.TargetAudiences = uniqueStrings(cleanKeywords(req.TargetAudiences))
	}
	if req.Channels != nil {
		campaign.Channels = uniqueStrings(cleanKeywords(req.Channels))
	}
	campaign.MediaAccountIDs = mediaAccountIDs
	if req.StartAt.set {
		campaign.StartAt = req.StartAt.value
	}
	if req.EndAt.set {
		campaign.EndAt = req.EndAt.value
	}
	if !validCampaignTimeline(campaign.StartAt, campaign.EndAt) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "endAt must be after startAt"})
		return
	}
	if req.BudgetCents != nil {
		if *req.BudgetCents < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "budgetCents cannot be negative"})
			return
		}
		campaign.BudgetCents = *req.BudgetCents
	}
	if req.Currency != nil {
		campaign.Currency = defaultString(strings.ToUpper(strings.TrimSpace(*req.Currency)), "CNY")
	}
	if req.ContentQuota != nil {
		if *req.ContentQuota < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "contentQuota cannot be negative"})
			return
		}
		campaign.ContentQuota = *req.ContentQuota
	}
	if req.ApprovalPolicy != nil {
		campaign.ApprovalPolicy = defaultString(strings.TrimSpace(*req.ApprovalPolicy), "manual")
	}
	if req.SuccessMetrics != nil {
		campaign.SuccessMetrics = uniqueStrings(cleanKeywords(req.SuccessMetrics))
	}
	if req.Metadata != nil {
		campaign.Metadata = defaultAnyMap(req.Metadata)
	}
	campaign.UpdatedAt = time.Now().UTC()

	if err := h.saveCampaign(c.Request.Context(), campaign); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign was not persisted"})
		return
	}

	h.mu.Lock()
	for index := range h.campaigns {
		if h.campaigns[index].WorkspaceID == workspaceID && h.campaigns[index].ID == campaignID {
			h.campaigns[index] = campaign
			break
		}
	}
	h.mu.Unlock()
	c.JSON(http.StatusOK, campaign)
}

func (h *WorkspaceHandler) ListCampaignTopics(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	campaignID := strings.TrimSpace(c.Param("campaignId"))

	h.mu.RLock()
	if _, found := h.campaignByID(workspaceID, campaignID); !found {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
		return
	}
	items := filterCampaignTopics(h.campaignTopics, workspaceID, campaignID)
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) CreateCampaignTopic(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	campaignID := strings.TrimSpace(c.Param("campaignId"))

	var req createCampaignTopicRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title is required"})
		return
	}
	status := req.Status
	if status == "" {
		status = model.CampaignTopicIdea
	}
	if !validCampaignTopicStatus(status) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid campaign topic status"})
		return
	}
	contentID := strings.TrimSpace(req.ContentID)

	h.mu.RLock()
	if _, found := h.campaignByID(workspaceID, campaignID); !found {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
		return
	}
	if contentID != "" && !hasContent(h.contents, workspaceID, contentID) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "content not found"})
		return
	}
	h.mu.RUnlock()

	now := time.Now().UTC()
	topic := model.CampaignTopic{
		ID:             fmt.Sprintf("ct_%d", now.UnixNano()),
		WorkspaceID:    workspaceID,
		CampaignID:     campaignID,
		Title:          title,
		Brief:          strings.TrimSpace(req.Brief),
		ContentType:    defaultString(strings.TrimSpace(req.ContentType), "article"),
		TargetAudience: strings.TrimSpace(req.TargetAudience),
		FunnelStage:    strings.TrimSpace(req.FunnelStage),
		Keywords:       uniqueStrings(cleanKeywords(req.Keywords)),
		Status:         status,
		ContentID:      contentID,
		Metadata:       defaultAnyMap(req.Metadata),
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := h.saveCampaignTopic(c.Request.Context(), topic); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign topic was not persisted"})
		return
	}

	h.mu.Lock()
	h.campaignTopics = append(h.campaignTopics, topic)
	h.mu.Unlock()
	c.JSON(http.StatusCreated, topic)
}

func (h *WorkspaceHandler) CreateCampaignPlanDraft(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)

	var req campaignPlanDraftRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	theme := strings.TrimSpace(req.Theme)
	if theme == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "theme is required"})
		return
	}
	if !validCampaignCalendarWindow(req.PlanningWindow.StartAt, req.PlanningWindow.EndAt) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "planningWindow.endAt must be after planningWindow.startAt"})
		return
	}
	campaignID := strings.TrimSpace(req.CampaignID)
	accountScope := normalizeCampaignAccountScope(req.AccountScope)
	requestChannels := uniqueStrings(cleanKeywords(req.Channels))

	h.mu.RLock()
	var campaign model.Campaign
	workspace, _ := h.workspaceByID(workspaceID)
	if campaignID != "" {
		var found bool
		campaign, found = h.campaignByID(workspaceID, campaignID)
		if !found {
			h.mu.RUnlock()
			c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
			return
		}
		if len(accountScope.MediaAccountIDs) == 0 {
			accountScope.MediaAccountIDs = append([]string{}, campaign.MediaAccountIDs...)
		}
	}
	if !hasMediaAccounts(h.accounts, workspaceID, accountScope.MediaAccountIDs) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	h.mu.RUnlock()

	const contractVersion = "campaign-plan-draft.v1"
	now := time.Now().UTC()
	constraints := uniqueStrings(cleanKeywords(req.Constraints))
	targetAudiences := uniqueStrings(cleanKeywords(req.TargetAudiences))
	products := uniqueStrings(cleanKeywords(req.Products))
	channels := requestChannels
	contentTypes := uniqueStrings(cleanKeywords(req.ContentTypes))
	successMetrics := uniqueStrings(cleanKeywords(req.SuccessMetrics))
	if len(channels) == 0 {
		channels = accountScope.Channels
	}
	if len(contentTypes) == 0 {
		contentTypes = []string{"article"}
	}
	if len(targetAudiences) == 0 && len(campaign.TargetAudiences) > 0 {
		targetAudiences = campaign.TargetAudiences
	}
	if len(products) == 0 && len(campaign.Products) > 0 {
		products = campaign.Products
	}
	if len(successMetrics) == 0 && len(campaign.SuccessMetrics) > 0 {
		successMetrics = campaign.SuccessMetrics
	}
	if len(channels) == 0 && len(campaign.Channels) > 0 {
		channels = campaign.Channels
	}
	if len(accountScope.Channels) == 0 {
		accountScope.Channels = append([]string{}, channels...)
	}

	warnings := []string{
		"preview_only: no campaign topics, calendar items, contents, publish schedules, publish jobs, generation request logs, token usage events, skill usage metrics, or user monthly token counters were created or updated",
	}
	if len(accountScope.MediaAccountIDs) == 0 {
		warnings = append(warnings, "account_scope_empty: draft rows are not bound to a specific media account")
	}

	attribution := normalizeCampaignAttribution(req.Attribution, "campaign_plan_draft", "plan_draft", contractVersion)
	metadata := campaignMetadataWithAttribution(req.Metadata, attribution)
	planningWindow := model.CampaignPublishWindowIntent{
		StartAt: utcTimePtr(req.PlanningWindow.StartAt),
		EndAt:   utcTimePtr(req.PlanningWindow.EndAt),
	}
	provider := h.aiConfig.CampaignPlanDraftProvider()
	aiReq := ai.CampaignPlanDraftRequest{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Workspace: ai.WorkspaceContext{
			Name:     workspace.Name,
			Type:     workspace.Type,
			Industry: workspace.Industry,
			Language: workspace.Language,
			Tone:     workspace.Tone,
		},
		CampaignID:      campaignID,
		CampaignName:    campaign.Name,
		CampaignGoal:    campaign.Goal,
		CampaignStatus:  campaign.Status,
		Theme:           theme,
		Constraints:     constraints,
		TargetAudiences: targetAudiences,
		Products:        products,
		Channels:        channels,
		ContentTypes:    contentTypes,
		SuccessMetrics:  successMetrics,
		AccountScope:    accountScope,
		PlanningWindow:  planningWindow,
		Attribution:     attribution,
		Metadata:        metadata,
	}
	// 草案生成是预览能力：调用 AI 前已释放 handler 锁，且后续只做响应映射，不写入任何持久资源。
	providerResult, err := provider.DraftCampaignPlan(c.Request.Context(), aiReq)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "campaign plan draft generation failed"})
		return
	}
	providerResult, err = ai.ValidateCampaignPlanDraftResult(providerResult, ai.CampaignPlanDraftValidationScope{
		AccountScope:   accountScope,
		Channels:       channels,
		ContentTypes:   contentTypes,
		PlanningWindow: planningWindow,
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "campaign plan draft generation failed"})
		return
	}
	providerResult.Provider = defaultString(strings.TrimSpace(providerResult.Provider), provider.Name())
	providerResult.Model = defaultString(strings.TrimSpace(providerResult.Model), provider.Model())
	providerResult.PromptVersion = defaultString(strings.TrimSpace(providerResult.PromptVersion), ai.CampaignPlanDraftPromptVersion)
	draftTopics, draftCalendarItems := mapCampaignPlanDraftRows(providerResult, accountScope, attribution, metadata)
	warnings = uniqueStrings(append(warnings, providerResult.Warnings...))
	metadata = campaignPlanDraftResponseMetadata(metadata, attribution, providerResult)

	response := model.CampaignPlanDraftResponse{
		WorkspaceID:        workspaceID,
		CampaignID:         campaignID,
		Theme:              theme,
		Constraints:        constraints,
		TargetAudiences:    targetAudiences,
		Products:           products,
		Channels:           channels,
		ContentTypes:       contentTypes,
		SuccessMetrics:     successMetrics,
		AccountScope:       accountScope,
		PlanningWindow:     planningWindow,
		DraftTopics:        draftTopics,
		DraftCalendarItems: draftCalendarItems,
		Warnings:           warnings,
		Provenance: model.CampaignPlanDraftProvenance{
			Mode:            "preview",
			Provider:        defaultString(strings.TrimSpace(providerResult.Provider), provider.Name()),
			GeneratedBy:     "campaign-ai-plan-draft",
			PreviewOnly:     true,
			SideEffects:     []string{},
			CreatedAt:       now,
			ContractVersion: contractVersion,
		},
		Attribution: attribution,
		Metadata:    metadata,
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) EnrollCampaignContent(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	campaignID := strings.TrimSpace(c.Param("campaignId"))

	var req enrollCampaignContentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	contentID := strings.TrimSpace(req.ContentID)
	if contentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "contentId is required"})
		return
	}
	if !validCampaignCalendarWindow(req.PublishWindowStartAt, req.PublishWindowEndAt) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "publishWindowEndAt must be after publishWindowStartAt"})
		return
	}
	topicID := strings.TrimSpace(req.TopicID)
	accountID := strings.TrimSpace(req.MediaAccountID)
	assignedUserID := strings.TrimSpace(req.AssignedUserID)
	dependencyItemIDs := uniqueStrings(cleanKeywords(req.DependencyItemIDs))

	h.mu.RLock()
	if _, found := h.campaignByID(workspaceID, campaignID); !found {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
		return
	}
	content, found := h.contentByID(workspaceID, contentID)
	if !found {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "content not found"})
		return
	}
	if topicID != "" && !h.campaignTopicExists(workspaceID, campaignID, topicID) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign topic not found"})
		return
	}
	if accountID != "" && !hasMediaAccount(h.accounts, workspaceID, accountID) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	if assignedUserID != "" && !workspaceMemberExists(h.members, workspaceID, assignedUserID) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "assigned user not found"})
		return
	}
	if !campaignCalendarDependenciesExist(h.campaignCalendarItems, workspaceID, campaignID, dependencyItemIDs) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "dependency calendar item not found"})
		return
	}
	h.mu.RUnlock()

	now := time.Now().UTC()
	attribution := normalizeCampaignAttribution(req.Attribution, "existing_content_enrollment", "content_enrollment", "campaign-content-enrollment.v1")
	metadata := campaignMetadataWithAttribution(req.Metadata, attribution)
	item := model.CampaignCalendarItem{
		ID:                   fmt.Sprintf("cci_%d", now.UnixNano()),
		WorkspaceID:          workspaceID,
		CampaignID:           campaignID,
		TopicID:              topicID,
		ContentID:            contentID,
		MediaAccountID:       accountID,
		AssignedUserID:       assignedUserID,
		Title:                defaultString(strings.TrimSpace(req.Title), content.Title),
		Brief:                defaultString(strings.TrimSpace(req.Brief), content.Summary),
		ContentType:          defaultString(strings.TrimSpace(req.ContentType), "article"),
		Channel:              strings.TrimSpace(req.Channel),
		PublishWindowStartAt: utcTimePtr(req.PublishWindowStartAt),
		PublishWindowEndAt:   utcTimePtr(req.PublishWindowEndAt),
		Status:               model.CampaignCalendarPlanned,
		DependencyItemIDs:    dependencyItemIDs,
		ApprovalRequired:     req.ApprovalRequired,
		ApprovalStatus:       defaultApprovalStatus(req.ApprovalRequired, req.ApprovalStatus),
		Metadata:             metadata,
		CreatedAt:            now,
		UpdatedAt:            now,
	}

	// 录入既有内容只建立 Campaign 日历归因边界，发布计划/任务仍由后续编排显式创建。
	if err := h.saveCampaignCalendarItem(c.Request.Context(), item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign content enrollment was not persisted"})
		return
	}

	h.mu.Lock()
	h.campaignCalendarItems = append(h.campaignCalendarItems, item)
	h.mu.Unlock()
	c.JSON(http.StatusCreated, model.CampaignContentEnrollmentResponse{
		CalendarItem: item,
		Attribution:  attribution,
	})
}

func (h *WorkspaceHandler) ListCampaignCalendarItems(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	campaignID := strings.TrimSpace(c.Param("campaignId"))

	h.mu.RLock()
	if _, found := h.campaignByID(workspaceID, campaignID); !found {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
		return
	}
	items := filterCampaignCalendarItems(h.campaignCalendarItems, workspaceID, campaignID)
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) CreateCampaignCalendarItem(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	campaignID := strings.TrimSpace(c.Param("campaignId"))

	var req createCampaignCalendarItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title is required"})
		return
	}
	if !validCampaignCalendarWindow(req.PublishWindowStartAt, req.PublishWindowEndAt) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "publishWindowEndAt must be after publishWindowStartAt"})
		return
	}
	status := req.Status
	if status == "" {
		status = model.CampaignCalendarPlanned
	}
	if !validCampaignCalendarItemStatus(status) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid campaign calendar item status"})
		return
	}
	// 发布态必须来自真实发布结果或人工确认，不能由计划日历创建时直接伪造。
	if status == model.CampaignCalendarPublished {
		c.JSON(http.StatusConflict, gin.H{"error": "calendar item cannot be created as published"})
		return
	}

	topicID := strings.TrimSpace(req.TopicID)
	contentID := strings.TrimSpace(req.ContentID)
	scheduleID := strings.TrimSpace(req.PublishScheduleID)
	jobID := strings.TrimSpace(req.PublishJobID)
	accountID := strings.TrimSpace(req.MediaAccountID)

	h.mu.RLock()
	if _, found := h.campaignByID(workspaceID, campaignID); !found {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
		return
	}
	if topicID != "" && !h.campaignTopicExists(workspaceID, campaignID, topicID) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign topic not found"})
		return
	}
	if contentID != "" && !hasContent(h.contents, workspaceID, contentID) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "content not found"})
		return
	}
	if scheduleID != "" && !h.publishScheduleExists(workspaceID, scheduleID) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "publish schedule not found"})
		return
	}
	if jobID != "" && !h.publishJobExists(workspaceID, jobID) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "publish job not found"})
		return
	}
	if accountID != "" && !hasMediaAccount(h.accounts, workspaceID, accountID) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	assignedUserID := strings.TrimSpace(req.AssignedUserID)
	if assignedUserID != "" && !workspaceMemberExists(h.members, workspaceID, assignedUserID) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "assigned user not found"})
		return
	}
	dependencyItemIDs := uniqueStrings(cleanKeywords(req.DependencyItemIDs))
	if !campaignCalendarDependenciesExist(h.campaignCalendarItems, workspaceID, campaignID, dependencyItemIDs) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "dependency calendar item not found"})
		return
	}
	h.mu.RUnlock()

	now := time.Now().UTC()
	item := model.CampaignCalendarItem{
		ID:                   fmt.Sprintf("cci_%d", now.UnixNano()),
		WorkspaceID:          workspaceID,
		CampaignID:           campaignID,
		TopicID:              topicID,
		ContentID:            contentID,
		PublishScheduleID:    scheduleID,
		PublishJobID:         jobID,
		MediaAccountID:       accountID,
		AssignedUserID:       assignedUserID,
		Title:                title,
		Brief:                strings.TrimSpace(req.Brief),
		ContentType:          defaultString(strings.TrimSpace(req.ContentType), "article"),
		Channel:              strings.TrimSpace(req.Channel),
		PublishWindowStartAt: utcTimePtr(req.PublishWindowStartAt),
		PublishWindowEndAt:   utcTimePtr(req.PublishWindowEndAt),
		Status:               status,
		DependencyItemIDs:    dependencyItemIDs,
		ApprovalRequired:     req.ApprovalRequired,
		ApprovalStatus:       defaultApprovalStatus(req.ApprovalRequired, req.ApprovalStatus),
		Metadata:             defaultAnyMap(req.Metadata),
		CreatedAt:            now,
		UpdatedAt:            now,
	}

	// 日历项只保存与内容/排程/任务的 nullable 引用，不在这里创建发布计划；这样 Campaign 计划可以先沉淀策略，再由后续编排流程生成具体发布任务。
	if err := h.saveCampaignCalendarItem(c.Request.Context(), item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign calendar item was not persisted"})
		return
	}

	h.mu.Lock()
	h.campaignCalendarItems = append(h.campaignCalendarItems, item)
	h.mu.Unlock()
	c.JSON(http.StatusCreated, item)
}

func (h *WorkspaceHandler) CampaignReportSummary(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	campaignID := strings.TrimSpace(c.Param("campaignId"))

	h.mu.RLock()
	campaign, found := h.campaignByID(workspaceID, campaignID)
	if !found {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
		return
	}
	items := filterCampaignCalendarItems(h.campaignCalendarItems, workspaceID, campaignID)
	metrics := filterCampaignMetrics(h.campaignMetrics, workspaceID, campaignID)
	rollups := filterCampaignRollups(h.campaignRollups, workspaceID, campaignID)
	schedules := filterByWorkspace(h.schedules, workspaceID, func(item model.PublishSchedule) string { return item.WorkspaceID })
	jobs := filterByWorkspace(h.jobs, workspaceID, func(item model.PublishJob) string { return item.WorkspaceID })
	h.mu.RUnlock()

	// 第一轮报表优先做可解释的基础聚合；未来指标采集接入后，metric/rollup 表会补齐更细的趋势与推荐依据。
	summary := buildCampaignReportSummary(campaign, items, metrics, rollups, schedules, jobs)
	c.JSON(http.StatusOK, summary)
}

func (h *WorkspaceHandler) campaignByID(workspaceID string, campaignID string) (model.Campaign, bool) {
	for _, campaign := range h.campaigns {
		if campaign.WorkspaceID == workspaceID && campaign.ID == campaignID {
			return campaign, true
		}
	}
	return model.Campaign{}, false
}

func (h *WorkspaceHandler) campaignTopicExists(workspaceID, campaignID, topicID string) bool {
	for _, topic := range h.campaignTopics {
		if topic.WorkspaceID == workspaceID && topic.CampaignID == campaignID && topic.ID == topicID {
			return true
		}
	}
	return false
}

func (h *WorkspaceHandler) publishScheduleExists(workspaceID, scheduleID string) bool {
	for _, schedule := range h.schedules {
		if schedule.WorkspaceID == workspaceID && schedule.ID == scheduleID {
			return true
		}
	}
	return false
}

func (h *WorkspaceHandler) publishJobExists(workspaceID, jobID string) bool {
	for _, job := range h.jobs {
		if job.WorkspaceID == workspaceID && job.ID == jobID {
			return true
		}
	}
	return false
}

func workspaceMemberExists(members []model.WorkspaceMember, workspaceID, userID string) bool {
	for _, member := range members {
		if member.WorkspaceID == workspaceID && member.UserID == userID {
			return true
		}
	}
	return false
}

func validCampaignStatus(status model.CampaignStatus) bool {
	switch status {
	case model.CampaignDraft, model.CampaignPlanned, model.CampaignActive, model.CampaignPaused, model.CampaignCompleted, model.CampaignArchived:
		return true
	default:
		return false
	}
}

func canTransitionCampaignStatus(from, to model.CampaignStatus) bool {
	if from == to {
		return true
	}
	if !validCampaignStatus(to) {
		return false
	}
	// 战役状态代表运营承诺：归档态不可恢复，完成态只能归档，避免历史报表口径被后续更新改写。
	allowed := map[model.CampaignStatus][]model.CampaignStatus{
		model.CampaignDraft:     {model.CampaignPlanned, model.CampaignArchived},
		model.CampaignPlanned:   {model.CampaignDraft, model.CampaignActive, model.CampaignPaused, model.CampaignArchived},
		model.CampaignActive:    {model.CampaignPaused, model.CampaignCompleted, model.CampaignArchived},
		model.CampaignPaused:    {model.CampaignActive, model.CampaignCompleted, model.CampaignArchived},
		model.CampaignCompleted: {model.CampaignArchived},
		model.CampaignArchived:  {},
	}
	for _, next := range allowed[from] {
		if next == to {
			return true
		}
	}
	return false
}

func validCampaignCalendarItemStatus(status model.CampaignCalendarItemStatus) bool {
	switch status {
	case model.CampaignCalendarPlanned, model.CampaignCalendarDrafting, model.CampaignCalendarReview, model.CampaignCalendarScheduled, model.CampaignCalendarPublished, model.CampaignCalendarSkipped, model.CampaignCalendarCanceled:
		return true
	default:
		return false
	}
}

func validCampaignTopicStatus(status model.CampaignTopicStatus) bool {
	switch status {
	case model.CampaignTopicIdea, model.CampaignTopicPlanned, model.CampaignTopicDrafted, model.CampaignTopicApproved, model.CampaignTopicScheduled, model.CampaignTopicPublished, model.CampaignTopicCanceled:
		return true
	default:
		return false
	}
}

func validCampaignTimeline(startAt, endAt *time.Time) bool {
	if startAt == nil || endAt == nil {
		return true
	}
	return !endAt.Before(*startAt)
}

func validCampaignCalendarWindow(startAt, endAt *time.Time) bool {
	if startAt == nil || endAt == nil {
		return true
	}
	return !endAt.Before(*startAt)
}

func utcTimePtr(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	utc := value.UTC()
	return &utc
}

func defaultAnyMap(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	return value
}

func hasMediaAccounts(accounts []model.MediaAccount, workspaceID string, accountIDs []string) bool {
	for _, accountID := range accountIDs {
		if !hasMediaAccount(accounts, workspaceID, accountID) {
			return false
		}
	}
	return true
}

func normalizeCampaignAccountScope(req campaignAccountScopeRequest) model.CampaignAccountScope {
	return model.CampaignAccountScope{
		MediaAccountIDs: uniqueStrings(cleanKeywords(req.MediaAccountIDs)),
		Channels:        uniqueStrings(cleanKeywords(req.Channels)),
	}
}

func normalizeCampaignAttribution(req campaignAttributionRequest, sourceFallback, entryPointFallback, requestIDFallback string) model.CampaignAttributionMetadata {
	return model.CampaignAttributionMetadata{
		Source:                defaultString(strings.TrimSpace(req.Source), sourceFallback),
		EntryPoint:            defaultString(strings.TrimSpace(req.EntryPoint), entryPointFallback),
		RequestID:             defaultString(strings.TrimSpace(req.RequestID), requestIDFallback),
		SkillPackageVersionID: strings.TrimSpace(req.SkillPackageVersionID),
		KnowledgeBaseIDs:      uniqueStrings(cleanKeywords(req.KnowledgeBaseIDs)),
		OperatorNotes:         strings.TrimSpace(req.OperatorNotes),
	}
}

func campaignMetadataWithAttribution(metadata map[string]any, attribution model.CampaignAttributionMetadata) map[string]any {
	result := mergeAnyMaps(nonNilMap(metadata), map[string]any{})
	result["attribution"] = map[string]any{
		"source":                attribution.Source,
		"entryPoint":            attribution.EntryPoint,
		"requestId":             attribution.RequestID,
		"skillPackageVersionId": attribution.SkillPackageVersionID,
		"knowledgeBaseIds":      attribution.KnowledgeBaseIDs,
		"operatorNotes":         attribution.OperatorNotes,
	}
	return result
}

func campaignPlanDraftResponseMetadata(metadata map[string]any, attribution model.CampaignAttributionMetadata, result ai.CampaignPlanDraftResult) map[string]any {
	responseMetadata := campaignMetadataWithAttribution(metadata, attribution)
	responseMetadata["aiDraft"] = map[string]any{
		"provider":      strings.TrimSpace(result.Provider),
		"model":         strings.TrimSpace(result.Model),
		"promptVersion": strings.TrimSpace(result.PromptVersion),
		"tokenUsage":    result.TokenUsage,
	}
	return responseMetadata
}

func campaignPlanDraftRowMetadata(baseMetadata map[string]any, attribution model.CampaignAttributionMetadata, providerMetadata map[string]any) map[string]any {
	metadata := mergeAnyMaps(nonNilMap(baseMetadata), providerMetadata)
	delete(metadata, "provenance")
	delete(metadata, "accountScope")
	delete(metadata, "aiDraft")
	return campaignMetadataWithAttribution(metadata, attribution)
}

func mapCampaignPlanDraftRows(
	result ai.CampaignPlanDraftResult,
	accountScope model.CampaignAccountScope,
	attribution model.CampaignAttributionMetadata,
	metadata map[string]any,
) ([]model.CampaignPlanDraftTopic, []model.CampaignPlanDraftCalendarItem) {
	topics := make([]model.CampaignPlanDraftTopic, 0, len(result.DraftTopics))
	for _, topic := range result.DraftTopics {
		topics = append(topics, model.CampaignPlanDraftTopic{
			ClientID:       topic.ClientID,
			Title:          topic.Title,
			Brief:          topic.Brief,
			ContentType:    topic.ContentType,
			TargetAudience: topic.TargetAudience,
			FunnelStage:    topic.FunnelStage,
			Keywords:       append([]string{}, topic.Keywords...),
			Status:         topic.Status,
			AccountScope: model.CampaignAccountScope{
				MediaAccountIDs: append([]string{}, accountScope.MediaAccountIDs...),
				Channels:        append([]string{}, accountScope.Channels...),
			},
			Metadata: campaignPlanDraftRowMetadata(metadata, attribution, topic.Metadata),
		})
	}

	calendarItems := make([]model.CampaignPlanDraftCalendarItem, 0, len(result.DraftCalendarItems))
	for _, item := range result.DraftCalendarItems {
		calendarItems = append(calendarItems, model.CampaignPlanDraftCalendarItem{
			ClientID:             item.ClientID,
			TopicClientID:        item.TopicClientID,
			Title:                item.Title,
			Brief:                item.Brief,
			ContentType:          item.ContentType,
			Channel:              item.Channel,
			MediaAccountID:       item.MediaAccountID,
			PublishWindowStartAt: item.PublishWindowStartAt,
			PublishWindowEndAt:   item.PublishWindowEndAt,
			Status:               item.Status,
			ApprovalRequired:     item.ApprovalRequired,
			ApprovalStatus:       item.ApprovalStatus,
			Metadata:             campaignPlanDraftRowMetadata(metadata, attribution, item.Metadata),
		})
	}
	return topics, calendarItems
}

func buildPreviewCampaignPlanRows(
	theme string,
	targetAudiences []string,
	products []string,
	channels []string,
	contentTypes []string,
	accountScope model.CampaignAccountScope,
	planningWindow model.CampaignPublishWindowIntent,
	attribution model.CampaignAttributionMetadata,
	metadata map[string]any,
) ([]model.CampaignPlanDraftTopic, []model.CampaignPlanDraftCalendarItem) {
	topicTitleParts := []string{theme}
	if product := firstString(products); product != "" {
		topicTitleParts = append(topicTitleParts, product)
	}
	if audience := firstString(targetAudiences); audience != "" {
		topicTitleParts = append(topicTitleParts, audience)
	}
	title := strings.Join(topicTitleParts, " - ")
	contentType := defaultString(firstString(contentTypes), "article")
	channel := firstString(channels)
	accountID := firstString(accountScope.MediaAccountIDs)
	rowMetadata := campaignMetadataWithAttribution(metadata, attribution)

	draftTopic := model.CampaignPlanDraftTopic{
		ClientID:       "preview_topic_1",
		Title:          title,
		Brief:          "Preview-only campaign topic contract row derived from request fields.",
		ContentType:    contentType,
		TargetAudience: firstString(targetAudiences),
		FunnelStage:    "awareness",
		Keywords:       uniqueStrings(cleanKeywords(append([]string{theme}, products...))),
		Status:         model.CampaignTopicIdea,
		AccountScope:   accountScope,
		Metadata:       rowMetadata,
	}
	draftItem := model.CampaignPlanDraftCalendarItem{
		ClientID:             "preview_calendar_item_1",
		TopicClientID:        draftTopic.ClientID,
		Title:                title,
		Brief:                "Preview-only calendar contract row; confirmation is intentionally out of scope.",
		ContentType:          contentType,
		Channel:              channel,
		MediaAccountID:       accountID,
		PublishWindowStartAt: planningWindow.StartAt,
		PublishWindowEndAt:   planningWindow.EndAt,
		Status:               model.CampaignCalendarPlanned,
		ApprovalRequired:     true,
		ApprovalStatus:       "pending",
		Metadata:             rowMetadata,
	}
	return []model.CampaignPlanDraftTopic{draftTopic}, []model.CampaignPlanDraftCalendarItem{draftItem}
}

func campaignCalendarDependenciesExist(items []model.CampaignCalendarItem, workspaceID, campaignID string, dependencyItemIDs []string) bool {
	for _, dependencyItemID := range dependencyItemIDs {
		found := false
		for _, item := range items {
			if item.WorkspaceID == workspaceID && item.CampaignID == campaignID && item.ID == dependencyItemID {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func defaultApprovalStatus(required bool, value string) string {
	value = strings.TrimSpace(value)
	if value != "" {
		return value
	}
	if required {
		return "pending"
	}
	return "not_required"
}

func filterCampaignTopics(items []model.CampaignTopic, workspaceID string, campaignID string) []model.CampaignTopic {
	filtered := make([]model.CampaignTopic, 0, len(items))
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.CampaignID == campaignID {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func filterCampaignCalendarItems(items []model.CampaignCalendarItem, workspaceID string, campaignID string) []model.CampaignCalendarItem {
	filtered := make([]model.CampaignCalendarItem, 0, len(items))
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.CampaignID == campaignID {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func filterCampaignMetrics(items []model.CampaignMetric, workspaceID string, campaignID string) []model.CampaignMetric {
	filtered := make([]model.CampaignMetric, 0, len(items))
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.CampaignID == campaignID {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func filterCampaignRollups(items []model.CampaignRollup, workspaceID string, campaignID string) []model.CampaignRollup {
	filtered := make([]model.CampaignRollup, 0, len(items))
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.CampaignID == campaignID {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func buildCampaignReportSummary(
	campaign model.Campaign,
	calendarItems []model.CampaignCalendarItem,
	metrics []model.CampaignMetric,
	rollups []model.CampaignRollup,
	schedules []model.PublishSchedule,
	jobs []model.PublishJob,
) model.CampaignReportSummary {
	statusCounts := map[string]int{}
	metricTotals := map[string]float64{}
	contentIDs := map[string]bool{}
	jobIDs := map[string]bool{}
	scheduleIDs := map[string]bool{}
	jobStatusByID := map[string]model.PublishJobStatus{}
	scheduledItemCount := 0
	publishedItemCount := 0
	failedItemCount := 0

	for _, job := range jobs {
		jobStatusByID[job.ID] = job.Status
	}
	for _, item := range calendarItems {
		status := string(item.Status)
		statusCounts[status]++
		if item.ContentID != "" {
			contentIDs[item.ContentID] = true
		}
		if item.PublishJobID != "" {
			jobIDs[item.PublishJobID] = true
		}
		if item.PublishScheduleID != "" {
			scheduleIDs[item.PublishScheduleID] = true
		}
		switch item.Status {
		case model.CampaignCalendarScheduled:
			scheduledItemCount++
		case model.CampaignCalendarPublished:
			publishedItemCount++
		case model.CampaignCalendarSkipped, model.CampaignCalendarCanceled:
			failedItemCount++
		default:
			switch jobStatusByID[item.PublishJobID] {
			case model.PublishJobQueued, model.PublishJobRunning, model.PublishJobManual, model.PublishJobRetrying:
				scheduledItemCount++
			case model.PublishJobSucceeded:
				publishedItemCount++
			case model.PublishJobFailed:
				failedItemCount++
			}
		}
	}
	// Campaign 只引用既有发布计划/任务，不反向改旧发布表；报表在读取侧把这些 nullable 链接聚合起来。
	for _, schedule := range schedules {
		if scheduleIDs[schedule.ID] {
			if schedule.ContentID != "" {
				contentIDs[schedule.ContentID] = true
			}
			continue
		}
		if schedule.ContentID != "" && contentIDs[schedule.ContentID] {
			scheduleIDs[schedule.ID] = true
		}
	}
	for _, metric := range metrics {
		metricTotals[metric.MetricName] += metric.MetricValue
	}
	for _, job := range jobs {
		if jobIDs[job.ID] {
			continue
		}
		if job.ScheduleID != "" && scheduleIDs[job.ScheduleID] {
			jobIDs[job.ID] = true
			continue
		}
		if job.ContentID != "" && contentIDs[job.ContentID] {
			jobIDs[job.ID] = true
		}
	}

	recommendations := []model.CampaignRecommendation{}
	if len(calendarItems) == 0 {
		recommendations = append(recommendations, model.CampaignRecommendation{
			Type:   "planning",
			Title:  "补齐内容日历",
			Reason: "当前战役尚未创建日历项，后续无法做选题、发布窗口和账号投放复盘。",
			Metadata: map[string]any{
				"campaignStatus": campaign.Status,
			},
		})
	}
	if campaign.ContentQuota > 0 && len(calendarItems) < campaign.ContentQuota {
		recommendations = append(recommendations, model.CampaignRecommendation{
			Type:   "quota",
			Title:  "增加计划内容量",
			Reason: "已计划内容少于战役内容配额，建议补充选题或降低配额。",
			Metadata: map[string]any{
				"contentQuota":      campaign.ContentQuota,
				"calendarItemCount": len(calendarItems),
			},
		})
	}

	return model.CampaignReportSummary{
		WorkspaceID:         campaign.WorkspaceID,
		CampaignID:          campaign.ID,
		Status:              campaign.Status,
		CalendarItemCount:   len(calendarItems),
		ContentCount:        len(contentIDs),
		PublishJobCount:     len(jobIDs),
		PlannedItemCount:    statusCounts[string(model.CampaignCalendarPlanned)],
		ScheduledItemCount:  scheduledItemCount,
		PublishedItemCount:  publishedItemCount,
		FailedItemCount:     failedItemCount,
		StatusCounts:        statusCounts,
		MetricTotals:        metricTotals,
		Metrics:             metrics,
		Rollups:             rollups,
		Recommendations:     recommendations,
		ReportingWindowFrom: campaign.StartAt,
		ReportingWindowTo:   campaign.EndAt,
		UpdatedAt:           time.Now().UTC(),
	}
}
