package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/database"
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

type campaignPlanTopicLinkRequest struct {
	ClientID string `json:"clientId"`
	TopicID  string `json:"topicId"`
}

type campaignPlanConfirmationSourceDraftRequest struct {
	CampaignID string         `json:"campaignId"`
	Theme      string         `json:"theme"`
	Provenance map[string]any `json:"provenance"`
}

type campaignPlanConfirmationRequest struct {
	DraftTopics        []model.CampaignPlanDraftTopic             `json:"draftTopics"`
	DraftCalendarItems []model.CampaignPlanDraftCalendarItem      `json:"draftCalendarItems"`
	TopicLinks         []campaignPlanTopicLinkRequest             `json:"topicLinks"`
	Attribution        campaignAttributionRequest                 `json:"attribution"`
	Metadata           map[string]any                             `json:"metadata"`
	SourceDraft        campaignPlanConfirmationSourceDraftRequest `json:"sourceDraft"`
}

type campaignPlanConfirmationBuildResult struct {
	topics                   []model.CampaignTopic
	calendarItems            []model.CampaignCalendarItem
	topicIDByClientID        map[string]string
	calendarItemIDByClientID map[string]string
	linkedTopicCount         int
	attribution              model.CampaignAttributionMetadata
	metadata                 map[string]any
}

type campaignPlanConfirmationLimits struct {
	maxDraftTopics        int
	maxDraftCalendarItems int
}

type campaignCopyRequest struct {
	Name                          *string                    `json:"name"`
	Description                   *string                    `json:"description"`
	Goal                          *string                    `json:"goal"`
	Status                        model.CampaignStatus       `json:"status"`
	CopyTopics                    *bool                      `json:"copyTopics"`
	CopyCalendarItems             *bool                      `json:"copyCalendarItems"`
	CopyAccountScope              *bool                      `json:"copyAccountScope"`
	CopyCampaignWindow            *bool                      `json:"copyCampaignWindow"`
	CopyCalendarWindows           *bool                      `json:"copyCalendarWindows"`
	IncludeCanceledOrSkippedItems *bool                      `json:"includeCanceledOrSkippedItems"`
	ApprovalStrategy              string                     `json:"approvalStrategy"`
	Metadata                      map[string]any             `json:"metadata"`
	Attribution                   campaignAttributionRequest `json:"attribution"`
}

type campaignCopyBuildResult struct {
	response model.CampaignCopyResponse
}

type campaignCopyBuildError struct {
	status  int
	message string
}

func (err campaignCopyBuildError) Error() string {
	return err.message
}

type campaignPlanConfirmationBuildError struct {
	status  int
	message string
}

func (err campaignPlanConfirmationBuildError) Error() string {
	return err.message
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

type generateCampaignCalendarItemContentRequest struct {
	Keywords              []string                   `json:"keywords"`
	KeywordPrompt         string                     `json:"keywordPrompt"`
	ContentType           string                     `json:"contentType"`
	KnowledgeBaseID       string                     `json:"knowledgeBaseId"`
	KnowledgeBaseIDs      []string                   `json:"knowledgeBaseIds"`
	PublishFormatID       string                     `json:"publishFormatId"`
	MediaAccountID        string                     `json:"mediaAccountId"`
	SkillPackageVersionID string                     `json:"skillPackageVersionId"`
	Attribution           campaignAttributionRequest `json:"attribution"`
}

type generateCampaignCalendarItemContentResponse struct {
	Content      model.Content                     `json:"content"`
	Trace        ai.GenerationTrace                `json:"trace"`
	CalendarItem model.CampaignCalendarItem        `json:"calendarItem"`
	Attribution  model.CampaignAttributionMetadata `json:"attribution"`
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

func (h *WorkspaceHandler) CopyCampaign(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	campaignID := strings.TrimSpace(c.Param("campaignId"))
	if campaignID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "campaignId is required"})
		return
	}

	var req campaignCopyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	h.mu.RLock()
	source, found := h.campaignByID(workspaceID, campaignID)
	if !found {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
		return
	}
	topicsSnapshot := filterCampaignTopics(h.campaignTopics, workspaceID, campaignID)
	itemsSnapshot := filterCampaignCalendarItems(h.campaignCalendarItems, workspaceID, campaignID)
	accountsSnapshot := append([]model.MediaAccount(nil), h.accounts...)
	h.mu.RUnlock()

	now := time.Now().UTC()
	result, buildErr := buildCampaignCopy(workspaceID, userID, source, topicsSnapshot, itemsSnapshot, accountsSnapshot, req, now)
	if buildErr != nil {
		c.JSON(buildErr.status, gin.H{"error": buildErr.message})
		return
	}

	// 复制战役会一次性创建多个规划资源；DB 模式必须先事务落库，再刷新内存快照，避免出现只在内存里成功的半成品。
	if err := h.saveCampaignCopy(c.Request.Context(), result.response.Campaign, result.response.Topics, result.response.CalendarItems); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign copy was not persisted"})
		return
	}

	h.mu.Lock()
	h.campaigns = append([]model.Campaign{result.response.Campaign}, h.campaigns...)
	h.campaignTopics = append(h.campaignTopics, result.response.Topics...)
	h.campaignCalendarItems = append(h.campaignCalendarItems, result.response.CalendarItems...)
	h.mu.Unlock()

	c.JSON(http.StatusCreated, result.response)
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

func (h *WorkspaceHandler) CreateCampaignPlanConfirmation(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	campaignID := strings.TrimSpace(c.Param("campaignId"))
	if campaignID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "campaignId is required"})
		return
	}

	var req campaignPlanConfirmationRequest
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
	topicsSnapshot := append([]model.CampaignTopic(nil), h.campaignTopics...)
	accountsSnapshot := append([]model.MediaAccount(nil), h.accounts...)
	h.mu.RUnlock()

	now := time.Now().UTC()
	result, buildErr := buildCampaignPlanConfirmation(workspaceID, userID, campaign, topicsSnapshot, accountsSnapshot, req, now)
	if buildErr != nil {
		c.JSON(buildErr.status, gin.H{"error": buildErr.message})
		return
	}

	// 确认阶段只落地选题和日历骨架；内容、发布计划、任务和计费日志必须由后续显式流程创建。
	if err := h.saveCampaignPlanConfirmation(c.Request.Context(), result.topics, result.calendarItems); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign plan confirmation was not persisted"})
		return
	}

	h.mu.Lock()
	h.campaignTopics = append(h.campaignTopics, result.topics...)
	h.campaignCalendarItems = append(h.campaignCalendarItems, result.calendarItems...)
	h.mu.Unlock()

	c.JSON(http.StatusCreated, model.CampaignPlanConfirmationResponse{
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
	})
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
	campaign, found := h.campaignByID(workspaceID, campaignID)
	if !found {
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
	if accountID != "" && len(campaign.MediaAccountIDs) > 0 && !containsString(campaign.MediaAccountIDs, accountID) {
		h.mu.RUnlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "mediaAccountId is outside campaign scope"})
		return
	}
	channel := strings.TrimSpace(req.Channel)
	if channel != "" && len(campaign.Channels) > 0 && !containsString(campaign.Channels, channel) {
		h.mu.RUnlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "channel is outside campaign scope"})
		return
	}
	publishWindowStartAt := utcTimePtr(req.PublishWindowStartAt)
	publishWindowEndAt := utcTimePtr(req.PublishWindowEndAt)
	// 既有内容加入战役时只校验用户明确给出的投放意图，未填写的窗口字段继续保持 API 兼容。
	if campaign.StartAt != nil && publishWindowStartAt != nil && publishWindowStartAt.Before(campaign.StartAt.UTC()) {
		h.mu.RUnlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "publishWindowStartAt is outside campaign window"})
		return
	}
	if campaign.EndAt != nil && publishWindowEndAt != nil && publishWindowEndAt.After(campaign.EndAt.UTC()) {
		h.mu.RUnlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "publishWindowEndAt is outside campaign window"})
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
		Channel:              channel,
		PublishWindowStartAt: publishWindowStartAt,
		PublishWindowEndAt:   publishWindowEndAt,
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

func (h *WorkspaceHandler) GenerateCampaignCalendarItemContent(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	campaignID := strings.TrimSpace(c.Param("campaignId"))
	itemID := strings.TrimSpace(c.Param("itemId"))
	if campaignID == "" || itemID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "campaignId and itemId are required"})
		return
	}
	generationLock := h.campaignCalendarItemGenerationLock(workspaceID, campaignID, itemID)
	generationLock.Lock()
	defer generationLock.Unlock()

	var req generateCampaignCalendarItemContentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	knowledgeBaseIDs := cleanKnowledgeBaseIDs(req.KnowledgeBaseID, req.KnowledgeBaseIDs)
	skillPackageVersionID := strings.TrimSpace(req.SkillPackageVersionID)
	attribution := normalizeCampaignAttribution(req.Attribution, "workspace_campaign_workbench", "campaign_calendar_item_generation", "campaign-item-content-generation.v1")
	attribution.SkillPackageVersionID = skillPackageVersionID
	attribution.KnowledgeBaseIDs = append([]string{}, knowledgeBaseIDs...)

	var campaign model.Campaign
	var item model.CampaignCalendarItem
	var topic model.CampaignTopic
	topicFound := false
	requestedMediaAccountID := strings.TrimSpace(req.MediaAccountID)
	effectiveMediaAccountID := requestedMediaAccountID

	h.mu.RLock()
	var found bool
	campaign, found = h.campaignByID(workspaceID, campaignID)
	if !found {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
		return
	}
	item, found = h.campaignCalendarItemByID(workspaceID, campaignID, itemID)
	if !found {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign calendar item not found"})
		return
	}
	if strings.TrimSpace(item.ContentID) != "" {
		h.mu.RUnlock()
		c.JSON(http.StatusConflict, gin.H{"error": "calendar item already has content"})
		return
	}
	if strings.TrimSpace(item.PublishScheduleID) != "" || strings.TrimSpace(item.PublishJobID) != "" {
		h.mu.RUnlock()
		c.JSON(http.StatusConflict, gin.H{"error": "calendar item already has publish links"})
		return
	}
	if campaignCalendarItemGenerationBlocked(item.Status) {
		h.mu.RUnlock()
		c.JSON(http.StatusConflict, gin.H{"error": "calendar item status does not allow content generation"})
		return
	}
	if effectiveMediaAccountID == "" {
		effectiveMediaAccountID = strings.TrimSpace(item.MediaAccountID)
	} else if strings.TrimSpace(item.MediaAccountID) != "" && effectiveMediaAccountID != strings.TrimSpace(item.MediaAccountID) {
		h.mu.RUnlock()
		c.JSON(http.StatusConflict, gin.H{"error": "mediaAccountId cannot override calendar item media account"})
		return
	}
	if effectiveMediaAccountID != "" && !hasMediaAccount(h.accounts, workspaceID, effectiveMediaAccountID) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	if effectiveMediaAccountID == "" && len(campaign.MediaAccountIDs) > 0 {
		h.mu.RUnlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "mediaAccountId is required for campaign account scope"})
		return
	}
	if effectiveMediaAccountID != "" && len(campaign.MediaAccountIDs) > 0 && !containsString(campaign.MediaAccountIDs, effectiveMediaAccountID) {
		h.mu.RUnlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "mediaAccountId is outside campaign scope"})
		return
	}
	if strings.TrimSpace(item.Channel) != "" && len(campaign.Channels) > 0 && !containsString(campaign.Channels, strings.TrimSpace(item.Channel)) {
		h.mu.RUnlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "channel is outside campaign scope"})
		return
	}
	if strings.TrimSpace(item.TopicID) != "" {
		topic, topicFound = h.campaignTopicByID(workspaceID, campaignID, item.TopicID)
		if !topicFound {
			h.mu.RUnlock()
			c.JSON(http.StatusNotFound, gin.H{"error": "campaign topic not found"})
			return
		}
	}
	h.mu.RUnlock()

	keywords := campaignGenerationKeywords(req.Keywords, campaign, item, topic, topicFound)
	contentType := defaultString(strings.TrimSpace(req.ContentType), defaultString(strings.TrimSpace(item.ContentType), ai.FormatGenericArticle))
	keywordPrompt := campaignGenerationKeywordPrompt(req.KeywordPrompt, campaign, item, topic, topicFound)
	campaignContext := campaignGenerationContext(campaign, item, topic, topicFound, effectiveMediaAccountID)

	// 战役日历生成只在校验通过后复用统一生成链路，确保知识检索、权益校验、Token 计费和生成日志只有一个事实来源。
	result, generationErr := h.generateContentFromInput(c.Request.Context(), workspaceID, userID, contentGenerationInput{
		Keywords:              keywords,
		KeywordPrompt:         keywordPrompt,
		ContentType:           contentType,
		KnowledgeBaseID:       req.KnowledgeBaseID,
		KnowledgeBaseIDs:      req.KnowledgeBaseIDs,
		PublishFormatID:       req.PublishFormatID,
		MediaAccountID:        effectiveMediaAccountID,
		SkillPackageVersionID: skillPackageVersionID,
		AttributionMetadata:   campaignContentGenerationAttributionMetadata(campaign, item, topic, topicFound, attribution),
		CampaignContext:       campaignContext,
	})
	if generationErr != nil {
		c.JSON(generationErr.status, gin.H{"error": generationErr.message})
		return
	}

	h.mu.RLock()
	latestItem, latestFound := h.campaignCalendarItemByID(workspaceID, campaignID, itemID)
	if !latestFound {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign calendar item not found"})
		return
	}
	if strings.TrimSpace(latestItem.ContentID) != "" {
		h.mu.RUnlock()
		c.JSON(http.StatusConflict, gin.H{"error": "calendar item already has content"})
		return
	}
	if strings.TrimSpace(latestItem.PublishScheduleID) != "" || strings.TrimSpace(latestItem.PublishJobID) != "" {
		h.mu.RUnlock()
		c.JSON(http.StatusConflict, gin.H{"error": "calendar item already has publish links"})
		return
	}
	if campaignCalendarItemGenerationBlocked(latestItem.Status) {
		h.mu.RUnlock()
		c.JSON(http.StatusConflict, gin.H{"error": "calendar item status does not allow content generation"})
		return
	}
	h.mu.RUnlock()

	now := time.Now().UTC()
	updatedItem := latestItem
	updatedItem.ContentID = result.Content.ID
	if updatedItem.ApprovalRequired {
		updatedItem.Status = model.CampaignCalendarReview
	} else {
		updatedItem.Status = model.CampaignCalendarDrafting
	}
	updatedItem.MediaAccountID = effectiveMediaAccountID
	updatedItem.Metadata = campaignCalendarItemGenerationMetadata(latestItem.Metadata, attribution, result.Content.ID, knowledgeBaseIDs, skillPackageVersionID, result.Trace, now)
	updatedItem.UpdatedAt = now

	if err := h.saveCampaignCalendarItem(c.Request.Context(), updatedItem); err != nil {
		log.Printf("campaign calendar item generation link failed: campaignId=%s itemId=%s contentId=%s error=%v", campaign.ID, item.ID, result.Content.ID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign calendar item was not persisted"})
		return
	}

	h.mu.Lock()
	for index := range h.campaignCalendarItems {
		if h.campaignCalendarItems[index].WorkspaceID == workspaceID && h.campaignCalendarItems[index].CampaignID == campaignID && h.campaignCalendarItems[index].ID == itemID {
			h.campaignCalendarItems[index] = updatedItem
			break
		}
	}
	h.mu.Unlock()

	c.JSON(http.StatusCreated, generateCampaignCalendarItemContentResponse{
		Content:      result.Content,
		Trace:        result.Trace,
		CalendarItem: updatedItem,
		Attribution:  attribution,
	})
}

func (h *WorkspaceHandler) CreateCampaignCalendarItemPublishLink(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	campaignID := strings.TrimSpace(c.Param("campaignId"))
	itemID := strings.TrimSpace(c.Param("itemId"))
	if campaignID == "" || itemID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "campaignId and itemId are required"})
		return
	}

	publishLinkLock := h.campaignCalendarItemPublishLinkLock(workspaceID, campaignID, itemID)
	publishLinkLock.Lock()
	defer publishLinkLock.Unlock()

	var req campaignCalendarItemPublishLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	frequency := req.Frequency
	if frequency == "" {
		frequency = model.PublishScheduleOnce
	}
	if !validPublishScheduleFrequency(frequency) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid publish schedule frequency"})
		return
	}
	attribution := normalizeCampaignAttribution(req.Attribution, "workspace_campaign_workbench", "campaign_calendar_item_publish_link", "campaign-item-publish-link.v1")
	requestedAccountID := strings.TrimSpace(req.MediaAccountID)

	h.mu.RLock()
	campaign, found := h.campaignByID(workspaceID, campaignID)
	if !found {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
		return
	}
	item, found := h.campaignCalendarItemByID(workspaceID, campaignID, itemID)
	if !found {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign calendar item not found"})
		return
	}
	if strings.TrimSpace(item.ContentID) == "" {
		h.mu.RUnlock()
		c.JSON(http.StatusConflict, gin.H{"error": "calendar item requires content before scheduling"})
		return
	}
	content, contentOK := h.contentByID(workspaceID, strings.TrimSpace(item.ContentID))
	if !contentOK {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "content not found"})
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
	effectiveAccountID := strings.TrimSpace(item.MediaAccountID)
	if requestedAccountID != "" {
		if effectiveAccountID != "" && effectiveAccountID != requestedAccountID {
			h.mu.RUnlock()
			c.JSON(http.StatusConflict, gin.H{"error": "mediaAccountId cannot override calendar item media account"})
			return
		}
		effectiveAccountID = requestedAccountID
	}
	if effectiveAccountID == "" {
		h.mu.RUnlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "mediaAccountId is required"})
		return
	}
	account, accountOK := h.mediaAccountByID(workspaceID, effectiveAccountID)
	if !accountOK {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	if len(campaign.MediaAccountIDs) > 0 && !containsString(campaign.MediaAccountIDs, effectiveAccountID) {
		h.mu.RUnlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "mediaAccountId is outside campaign scope"})
		return
	}
	if strings.TrimSpace(item.Channel) != "" && len(campaign.Channels) > 0 && !containsString(campaign.Channels, strings.TrimSpace(item.Channel)) {
		h.mu.RUnlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "channel is outside campaign scope"})
		return
	}
	topic, topicFound := model.CampaignTopic{}, false
	if strings.TrimSpace(item.TopicID) != "" {
		topic, topicFound = h.campaignTopicByID(workspaceID, campaignID, item.TopicID)
		if !topicFound {
			h.mu.RUnlock()
			c.JSON(http.StatusNotFound, gin.H{"error": "campaign topic not found"})
			return
		}
	}
	platform, _ := h.mediaPlatformByID(account.PlatformID)
	h.mu.RUnlock()

	now := time.Now().UTC()
	nextRunAt := req.NextRunAt
	if nextRunAt.IsZero() {
		if item.PublishWindowStartAt != nil {
			nextRunAt = item.PublishWindowStartAt.UTC()
		} else {
			nextRunAt = now.Add(time.Hour)
		}
	} else {
		nextRunAt = nextRunAt.UTC()
	}
	if !campaignPublishLinkTimeInBounds(nextRunAt, campaign.StartAt, campaign.EndAt) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nextRunAt is outside campaign window"})
		return
	}
	if !campaignPublishLinkTimeInBounds(nextRunAt, item.PublishWindowStartAt, item.PublishWindowEndAt) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nextRunAt is outside item publish window"})
		return
	}

	schedule := model.PublishSchedule{
		ID:             fmt.Sprintf("sch_%d", now.UnixNano()),
		WorkspaceID:    workspaceID,
		Name:           defaultString(strings.TrimSpace(req.Name), defaultString(strings.TrimSpace(item.Title), "未命名发布计划")),
		ContentID:      content.ID,
		MediaAccountID: account.ID,
		Frequency:      frequency,
		NextRunAt:      nextRunAt,
		Enabled:        true,
		CreatedAt:      now,
	}
	job := model.PublishJob{
		ID:                  fmt.Sprintf("job_%d", now.UnixNano()),
		WorkspaceID:         workspaceID,
		ScheduleID:          schedule.ID,
		ContentID:           content.ID,
		MediaAccountID:      account.ID,
		Status:              model.PublishJobQueued,
		ScheduledAt:         schedule.NextRunAt,
		LastMessage:         "Waiting for scheduled publish window.",
		AttributionMetadata: campaignPublishLinkJobAttributionMetadata(content.ID, account.ID, platform.ID, schedule.ID, campaign, item, topic, topicFound, attribution, now),
	}

	updatedItem := item
	updatedItem.PublishScheduleID = schedule.ID
	updatedItem.PublishJobID = job.ID
	updatedItem.MediaAccountID = account.ID
	updatedItem.Status = model.CampaignCalendarScheduled
	updatedItem.Metadata = campaignCalendarItemPublishLinkMetadata(item.Metadata, req.Metadata, attribution, schedule.ID, job.ID, now)
	updatedItem.UpdatedAt = now

	// 发布链接创建要么三个资源一起落库，要么全部失败，避免 Campaign 日历指向不存在的发布任务。
	if err := h.savePublishScheduleJobAndCampaignCalendarItem(c.Request.Context(), schedule, job, updatedItem); err != nil {
		if errors.Is(err, database.ErrCampaignCalendarItemPublishLinkConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "calendar item already has publish links"})
			return
		}
		if errors.Is(err, database.ErrCampaignCalendarItemPublishLinkNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "campaign calendar item not found"})
			return
		}
		log.Printf("campaign publish link persistence failed: campaignId=%s itemId=%s scheduleId=%s jobId=%s error=%v", campaign.ID, item.ID, schedule.ID, job.ID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign publish link was not persisted"})
		return
	}

	h.mu.Lock()
	h.schedules = append([]model.PublishSchedule{schedule}, h.schedules...)
	h.jobs = append([]model.PublishJob{job}, h.jobs...)
	for index := range h.campaignCalendarItems {
		if h.campaignCalendarItems[index].WorkspaceID == workspaceID && h.campaignCalendarItems[index].CampaignID == campaignID && h.campaignCalendarItems[index].ID == itemID {
			h.campaignCalendarItems[index] = updatedItem
			break
		}
	}
	h.mu.Unlock()

	c.JSON(http.StatusCreated, campaignCalendarItemPublishLinkResponse{
		CalendarItem: updatedItem,
		Schedule:     schedule,
		Job:          job,
		Attribution:  attribution,
	})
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
	input := campaignReportInput{
		Campaign:        campaign,
		CalendarItems:   filterCampaignCalendarItems(h.campaignCalendarItems, workspaceID, campaignID),
		Contents:        filterByWorkspace(h.contents, workspaceID, func(item model.Content) string { return item.WorkspaceID }),
		Schedules:       filterByWorkspace(h.schedules, workspaceID, func(item model.PublishSchedule) string { return item.WorkspaceID }),
		Jobs:            filterByWorkspace(h.jobs, workspaceID, func(item model.PublishJob) string { return item.WorkspaceID }),
		Accounts:        filterByWorkspace(h.accounts, workspaceID, func(item model.MediaAccount) string { return item.WorkspaceID }),
		Platforms:       append([]model.MediaPlatform{}, h.platforms...),
		ContentMetrics:  filterCampaignReportContentMetrics(h.contentMetrics, workspaceID),
		CampaignMetrics: filterCampaignMetrics(h.campaignMetrics, workspaceID, campaignID),
		CampaignRollups: filterCampaignRollups(h.campaignRollups, workspaceID, campaignID),
		Now:             time.Now().UTC(),
	}
	h.mu.RUnlock()

	if h.db != nil && h.db.SQL() != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		reportData, found, err := h.db.LoadCampaignReportData(ctx, workspaceID, campaignID)
		if err != nil {
			log.Printf("campaign report data load failed: workspaceId=%s campaignId=%s error=%v", workspaceID, campaignID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign report data load failed"})
			return
		}
		if !found {
			c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
			return
		}
		input = campaignReportInput{
			Campaign:        reportData.Campaign,
			CalendarItems:   reportData.CalendarItems,
			Contents:        reportData.Contents,
			Schedules:       reportData.Schedules,
			Jobs:            reportData.Jobs,
			Accounts:        reportData.Accounts,
			Platforms:       reportData.Platforms,
			ContentMetrics:  reportData.ContentMetrics,
			CampaignMetrics: reportData.CampaignMetrics,
			CampaignRollups: reportData.CampaignRollups,
			Now:             time.Now().UTC(),
		}
	}

	summary := buildCampaignReportSummary(input)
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

func (h *WorkspaceHandler) replaceCampaignLocked(item model.Campaign) {
	for index := range h.campaigns {
		if h.campaigns[index].WorkspaceID == item.WorkspaceID && h.campaigns[index].ID == item.ID {
			h.campaigns[index] = item
			return
		}
	}
	h.campaigns = append([]model.Campaign{item}, h.campaigns...)
}

func (h *WorkspaceHandler) campaignCalendarItemByID(workspaceID, campaignID, itemID string) (model.CampaignCalendarItem, bool) {
	for _, item := range h.campaignCalendarItems {
		if item.WorkspaceID == workspaceID && item.CampaignID == campaignID && item.ID == itemID {
			return item, true
		}
	}
	return model.CampaignCalendarItem{}, false
}

func (h *WorkspaceHandler) campaignTopicByID(workspaceID, campaignID, topicID string) (model.CampaignTopic, bool) {
	for _, topic := range h.campaignTopics {
		if topic.WorkspaceID == workspaceID && topic.CampaignID == campaignID && topic.ID == topicID {
			return topic, true
		}
	}
	return model.CampaignTopic{}, false
}

func (h *WorkspaceHandler) campaignCalendarItemGenerationLock(workspaceID, campaignID, itemID string) *sync.Mutex {
	key := strings.Join([]string{workspaceID, campaignID, itemID}, "\x00")
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.campaignGenerationLocks == nil {
		h.campaignGenerationLocks = map[string]*sync.Mutex{}
	}
	lock, ok := h.campaignGenerationLocks[key]
	if !ok {
		lock = &sync.Mutex{}
		h.campaignGenerationLocks[key] = lock
	}
	return lock
}

func (h *WorkspaceHandler) campaignCalendarItemPublishLinkLock(workspaceID, campaignID, itemID string) *sync.Mutex {
	key := strings.Join([]string{workspaceID, campaignID, itemID}, "\x00")
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.campaignPublishLinkLocks == nil {
		h.campaignPublishLinkLocks = map[string]*sync.Mutex{}
	}
	lock, ok := h.campaignPublishLinkLocks[key]
	if !ok {
		lock = &sync.Mutex{}
		h.campaignPublishLinkLocks[key] = lock
	}
	return lock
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

func validPublishScheduleFrequency(frequency model.PublishScheduleFrequency) bool {
	switch frequency {
	case model.PublishScheduleOnce, model.PublishScheduleDaily, model.PublishScheduleWeekly, model.PublishScheduleMonthly:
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

func campaignCalendarItemGenerationBlocked(status model.CampaignCalendarItemStatus) bool {
	switch status {
	case model.CampaignCalendarScheduled, model.CampaignCalendarPublished, model.CampaignCalendarSkipped, model.CampaignCalendarCanceled:
		return true
	default:
		return false
	}
}

func campaignCalendarItemPublishLinkBlocked(status model.CampaignCalendarItemStatus) bool {
	switch status {
	case model.CampaignCalendarScheduled, model.CampaignCalendarPublished, model.CampaignCalendarSkipped, model.CampaignCalendarCanceled:
		return true
	default:
		return false
	}
}

func campaignGenerationKeywords(reqKeywords []string, campaign model.Campaign, item model.CampaignCalendarItem, topic model.CampaignTopic, topicFound bool) []string {
	if keywords := cleanKeywords(reqKeywords); len(keywords) > 0 {
		return keywords
	}
	values := []string{
		item.Title,
		item.Brief,
		item.Channel,
		item.ContentType,
		campaign.Name,
		campaign.Goal,
	}
	if topicFound {
		values = append(values, topic.Title, topic.Brief, topic.TargetAudience, topic.FunnelStage)
		values = append(values, topic.Keywords...)
	}
	values = append(values, campaign.Products...)
	values = append(values, campaign.TargetAudiences...)
	values = append(values, campaign.SuccessMetrics...)
	return uniqueStrings(cleanKeywords(values))
}

func campaignGenerationKeywordPrompt(callerPrompt string, campaign model.Campaign, item model.CampaignCalendarItem, topic model.CampaignTopic, topicFound bool) string {
	blocks := []string{}
	if prompt := strings.TrimSpace(callerPrompt); prompt != "" {
		blocks = append(blocks, prompt)
	}
	lines := []string{
		"## 战役上下文",
		fmt.Sprintf("- 战役：%s", campaignPromptValue(campaign.Name, campaign.ID)),
		fmt.Sprintf("- 目标：%s", campaignPromptValue(campaign.Goal, "未设置")),
		fmt.Sprintf("- 排期项：%s", campaignPromptValue(item.Title, item.ID)),
		fmt.Sprintf("- 排期简述：%s", campaignPromptValue(item.Brief, "未设置")),
		fmt.Sprintf("- 渠道：%s", campaignPromptValue(item.Channel, "未设置")),
		fmt.Sprintf("- 内容类型：%s", campaignPromptValue(item.ContentType, ai.FormatGenericArticle)),
	}
	if len(campaign.Products) > 0 {
		lines = append(lines, "- 产品："+strings.Join(campaign.Products, "、"))
	}
	if len(campaign.TargetAudiences) > 0 {
		lines = append(lines, "- 目标受众："+strings.Join(campaign.TargetAudiences, "、"))
	}
	if len(campaign.SuccessMetrics) > 0 {
		lines = append(lines, "- 成功指标："+strings.Join(campaign.SuccessMetrics, "、"))
	}
	if topicFound {
		lines = append(lines,
			fmt.Sprintf("- 选题：%s", campaignPromptValue(topic.Title, topic.ID)),
			fmt.Sprintf("- 选题简述：%s", campaignPromptValue(topic.Brief, "未设置")),
		)
		if len(topic.Keywords) > 0 {
			lines = append(lines, "- 选题关键词："+strings.Join(topic.Keywords, "、"))
		}
	}
	blocks = append(blocks, strings.Join(lines, "\n"))
	return strings.Join(blocks, "\n\n")
}

func campaignPromptValue(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func campaignGenerationContext(campaign model.Campaign, item model.CampaignCalendarItem, topic model.CampaignTopic, topicFound bool, mediaAccountID string) *ai.CampaignGenerationContext {
	context := &ai.CampaignGenerationContext{
		CampaignID:           campaign.ID,
		CampaignName:         campaign.Name,
		CampaignGoal:         campaign.Goal,
		Products:             append([]string{}, campaign.Products...),
		TargetAudiences:      append([]string{}, campaign.TargetAudiences...),
		Channels:             append([]string{}, campaign.Channels...),
		SuccessMetrics:       append([]string{}, campaign.SuccessMetrics...),
		CalendarItemID:       item.ID,
		CalendarItemTitle:    item.Title,
		CalendarItemBrief:    item.Brief,
		CalendarItemChannel:  item.Channel,
		MediaAccountID:       mediaAccountID,
		PublishWindowStartAt: utcTimePtr(item.PublishWindowStartAt),
		PublishWindowEndAt:   utcTimePtr(item.PublishWindowEndAt),
	}
	if topicFound {
		context.TopicID = topic.ID
		context.TopicTitle = topic.Title
		context.TopicBrief = topic.Brief
		context.TopicKeywords = append([]string{}, topic.Keywords...)
	}
	return context
}

func campaignContentGenerationAttributionMetadata(campaign model.Campaign, item model.CampaignCalendarItem, topic model.CampaignTopic, topicFound bool, attribution model.CampaignAttributionMetadata) map[string]any {
	metadata := map[string]any{
		"campaignId":             campaign.ID,
		"campaignCalendarItemId": item.ID,
		"campaignEntryPoint":     attribution.EntryPoint,
	}
	if topicFound {
		metadata["campaignTopicId"] = topic.ID
	}
	return metadata
}

func campaignPublishLinkJobAttributionMetadata(contentID string, accountID string, platformID string, scheduleID string, campaign model.Campaign, item model.CampaignCalendarItem, topic model.CampaignTopic, topicFound bool, attribution model.CampaignAttributionMetadata, now time.Time) map[string]any {
	metadata := publishAttributionMetadata(contentID, accountID, platformID, scheduleID, "campaign_calendar_item_publish_link", now)
	metadata = mergeAnyMaps(metadata, map[string]any{
		"campaignId":             campaign.ID,
		"campaignCalendarItemId": item.ID,
		"campaignEntryPoint":     "campaign_calendar_item_publish_link",
		"campaignAttribution":    campaignAttributionMap(attribution),
	})
	if topicFound {
		metadata["campaignTopicId"] = topic.ID
	}
	return metadata
}

func campaignCalendarItemGenerationMetadata(metadata map[string]any, attribution model.CampaignAttributionMetadata, contentID string, knowledgeBaseIDs []string, skillPackageVersionID string, trace ai.GenerationTrace, now time.Time) map[string]any {
	result := campaignMetadataWithAttribution(metadata, attribution)
	result["generation"] = map[string]any{
		"source":                "campaign-item-content-generation.v1",
		"contentId":             contentID,
		"generatedAt":           now.UTC().Format(time.RFC3339Nano),
		"knowledgeBaseIds":      append([]string{}, knowledgeBaseIDs...),
		"skillPackageVersionId": skillPackageVersionID,
		"traceStepCount":        len(trace.Steps),
		"retrievedKnowledgeIds": append([]string{}, trace.RetrievedIDs...),
	}
	return result
}

func campaignCalendarItemPublishLinkMetadata(metadata map[string]any, requestMetadata map[string]any, attribution model.CampaignAttributionMetadata, scheduleID string, jobID string, now time.Time) map[string]any {
	result := mergeAnyMaps(nonNilMap(metadata), nonNilMap(requestMetadata))
	result = campaignMetadataWithAttribution(result, attribution)
	result["publishLink"] = map[string]any{
		"source":      "campaign-item-publish-link.v1",
		"scheduleId":  scheduleID,
		"jobId":       jobID,
		"attribution": campaignAttributionMap(attribution),
		"linkedAt":    now.UTC().Format(time.RFC3339Nano),
	}
	return result
}

func campaignAttributionMap(attribution model.CampaignAttributionMetadata) map[string]any {
	return map[string]any{
		"source":                attribution.Source,
		"entryPoint":            attribution.EntryPoint,
		"requestId":             attribution.RequestID,
		"skillPackageVersionId": attribution.SkillPackageVersionID,
		"knowledgeBaseIds":      append([]string{}, attribution.KnowledgeBaseIDs...),
		"operatorNotes":         attribution.OperatorNotes,
	}
}

func campaignPublishLinkTimeInBounds(value time.Time, startAt *time.Time, endAt *time.Time) bool {
	if startAt != nil && value.Before(startAt.UTC()) {
		return false
	}
	if endAt != nil && value.After(endAt.UTC()) {
		return false
	}
	return true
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

func buildCampaignPlanConfirmation(
	workspaceID string,
	userID string,
	campaign model.Campaign,
	existingTopics []model.CampaignTopic,
	accounts []model.MediaAccount,
	req campaignPlanConfirmationRequest,
	now time.Time,
) (campaignPlanConfirmationBuildResult, *campaignPlanConfirmationBuildError) {
	return buildCampaignPlanConfirmationWithLimits(workspaceID, userID, campaign, existingTopics, accounts, req, campaignPlanConfirmationDefaultLimits(), now)
}

func buildCampaignPlanConfirmationWithLimits(
	workspaceID string,
	userID string,
	campaign model.Campaign,
	existingTopics []model.CampaignTopic,
	accounts []model.MediaAccount,
	req campaignPlanConfirmationRequest,
	limits campaignPlanConfirmationLimits,
	now time.Time,
) (campaignPlanConfirmationBuildResult, *campaignPlanConfirmationBuildError) {
	const contractVersion = "campaign-plan-confirmation.v1"
	limits = limits.normalized()

	emptyResult := campaignPlanConfirmationBuildResult{}
	if len(req.DraftCalendarItems) == 0 {
		return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "draftCalendarItems is required")
	}
	if len(req.DraftTopics) > limits.maxDraftTopics {
		return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "draftTopics exceeds limit")
	}
	if len(req.DraftCalendarItems) > limits.maxDraftCalendarItems {
		return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "draftCalendarItems exceeds limit")
	}

	attribution := normalizeCampaignAttribution(req.Attribution, "campaign_plan_confirmation", "plan_confirmation", contractVersion)
	responseMetadata := campaignPlanConfirmationResponseMetadata(req.Metadata, attribution, req, campaign.ID, userID, now)
	result := campaignPlanConfirmationBuildResult{
		topics:                   make([]model.CampaignTopic, 0, len(req.DraftTopics)),
		calendarItems:            make([]model.CampaignCalendarItem, 0, len(req.DraftCalendarItems)),
		topicIDByClientID:        map[string]string{},
		calendarItemIDByClientID: map[string]string{},
		attribution:              attribution,
		metadata:                 responseMetadata,
	}

	draftTopicClientIDs := map[string]bool{}
	for index, draftTopic := range req.DraftTopics {
		clientID := strings.TrimSpace(draftTopic.ClientID)
		if clientID == "" {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "draftTopics.clientId is required")
		}
		if draftTopicClientIDs[clientID] {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "draftTopics.clientId must be unique")
		}
		draftTopicClientIDs[clientID] = true

		title := strings.TrimSpace(draftTopic.Title)
		if title == "" {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "draftTopics.title is required")
		}
		status := draftTopic.Status
		if status == "" {
			status = model.CampaignTopicIdea
		}
		if status != model.CampaignTopicIdea && status != model.CampaignTopicPlanned {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "draftTopics.status is invalid")
		}

		topicID := fmt.Sprintf("ct_%d_%d", now.UnixNano(), index+1)
		result.topicIDByClientID[clientID] = topicID
		result.topics = append(result.topics, model.CampaignTopic{
			ID:             topicID,
			WorkspaceID:    workspaceID,
			CampaignID:     campaign.ID,
			Title:          title,
			Brief:          strings.TrimSpace(draftTopic.Brief),
			ContentType:    defaultString(strings.TrimSpace(draftTopic.ContentType), "article"),
			TargetAudience: strings.TrimSpace(draftTopic.TargetAudience),
			FunnelStage:    strings.TrimSpace(draftTopic.FunnelStage),
			Keywords:       uniqueStrings(cleanKeywords(draftTopic.Keywords)),
			Status:         status,
			ContentID:      "",
			Metadata: campaignPlanConfirmationTopicMetadata(
				req.Metadata,
				draftTopic.Metadata,
				attribution,
				draftTopic.AccountScope,
				clientID,
				now,
			),
			CreatedAt: now,
			UpdatedAt: now,
		})
	}

	linkClientIDs := map[string]bool{}
	for _, link := range req.TopicLinks {
		clientID := strings.TrimSpace(link.ClientID)
		if clientID == "" {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "topicLinks.clientId is required")
		}
		if linkClientIDs[clientID] {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "topicLinks.clientId must be unique")
		}
		if draftTopicClientIDs[clientID] {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "topicLinks.clientId cannot duplicate draftTopics.clientId")
		}
		topicID := strings.TrimSpace(link.TopicID)
		if topicID == "" {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "topicLinks.topicId is required")
		}
		if !campaignTopicReferenceExists(existingTopics, workspaceID, campaign.ID, topicID) {
			return emptyResult, campaignPlanConfirmationError(http.StatusNotFound, "campaign topic not found")
		}
		linkClientIDs[clientID] = true
		result.topicIDByClientID[clientID] = topicID
		result.linkedTopicCount++
	}

	draftCalendarClientIDs := map[string]bool{}
	for index, draftItem := range req.DraftCalendarItems {
		clientID := strings.TrimSpace(draftItem.ClientID)
		if clientID == "" {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "draftCalendarItems.clientId is required")
		}
		if draftCalendarClientIDs[clientID] {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "draftCalendarItems.clientId must be unique")
		}
		draftCalendarClientIDs[clientID] = true

		topicClientID := strings.TrimSpace(draftItem.TopicClientID)
		if topicClientID == "" {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "draftCalendarItems.topicClientId is required")
		}
		topicID, ok := result.topicIDByClientID[topicClientID]
		if !ok {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "draftCalendarItems.topicClientId is invalid")
		}
		title := strings.TrimSpace(draftItem.Title)
		if title == "" {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "draftCalendarItems.title is required")
		}
		status := draftItem.Status
		if status == "" {
			status = model.CampaignCalendarPlanned
		}
		if status != model.CampaignCalendarPlanned {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "draftCalendarItems.status is invalid")
		}
		if !validCampaignCalendarWindow(draftItem.PublishWindowStartAt, draftItem.PublishWindowEndAt) {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "publishWindowEndAt must be after publishWindowStartAt")
		}
		publishWindowStartAt := utcTimePtr(draftItem.PublishWindowStartAt)
		publishWindowEndAt := utcTimePtr(draftItem.PublishWindowEndAt)
		if campaign.StartAt != nil && publishWindowStartAt != nil && publishWindowStartAt.Before(campaign.StartAt.UTC()) {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "publishWindowStartAt is outside campaign window")
		}
		if campaign.EndAt != nil && publishWindowEndAt != nil && publishWindowEndAt.After(campaign.EndAt.UTC()) {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "publishWindowEndAt is outside campaign window")
		}

		mediaAccountID := strings.TrimSpace(draftItem.MediaAccountID)
		if mediaAccountID != "" {
			if !hasMediaAccount(accounts, workspaceID, mediaAccountID) {
				return emptyResult, campaignPlanConfirmationError(http.StatusNotFound, "media account not found")
			}
			if len(campaign.MediaAccountIDs) > 0 && !containsString(campaign.MediaAccountIDs, mediaAccountID) {
				return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "mediaAccountId is outside campaign scope")
			}
		}
		channel := strings.TrimSpace(draftItem.Channel)
		if channel != "" && len(campaign.Channels) > 0 && !containsString(campaign.Channels, channel) {
			return emptyResult, campaignPlanConfirmationError(http.StatusBadRequest, "channel is outside campaign scope")
		}

		itemID := fmt.Sprintf("cci_%d_%d", now.UnixNano(), index+1)
		result.calendarItemIDByClientID[clientID] = itemID
		result.calendarItems = append(result.calendarItems, model.CampaignCalendarItem{
			ID:                   itemID,
			WorkspaceID:          workspaceID,
			CampaignID:           campaign.ID,
			TopicID:              topicID,
			ContentID:            "",
			PublishScheduleID:    "",
			PublishJobID:         "",
			MediaAccountID:       mediaAccountID,
			AssignedUserID:       "",
			Title:                title,
			Brief:                strings.TrimSpace(draftItem.Brief),
			ContentType:          defaultString(strings.TrimSpace(draftItem.ContentType), "article"),
			Channel:              channel,
			PublishWindowStartAt: publishWindowStartAt,
			PublishWindowEndAt:   publishWindowEndAt,
			Status:               model.CampaignCalendarPlanned,
			DependencyItemIDs:    []string{},
			ApprovalRequired:     draftItem.ApprovalRequired,
			ApprovalStatus:       defaultApprovalStatus(draftItem.ApprovalRequired, draftItem.ApprovalStatus),
			Metadata: campaignPlanConfirmationCalendarMetadata(
				req.Metadata,
				draftItem.Metadata,
				attribution,
				clientID,
				topicClientID,
				topicID,
				linkClientIDs[topicClientID],
				now,
			),
			CreatedAt: now,
			UpdatedAt: now,
		})
	}

	return result, nil
}

func campaignPlanConfirmationDefaultLimits() campaignPlanConfirmationLimits {
	return campaignPlanConfirmationLimits{
		maxDraftTopics:        ai.MaxCampaignPlanDraftTopics,
		maxDraftCalendarItems: ai.MaxCampaignPlanDraftCalendarItems,
	}
}

func campaignAgentContentMaterializationConfirmationLimits() campaignPlanConfirmationLimits {
	// Agent 内容规划是一条 plan item 落一个选题和一个日历任务；这里使用内容规划节点自己的上限。
	return campaignPlanConfirmationLimits{
		maxDraftTopics:        ai.MaxCampaignContentPlanItems,
		maxDraftCalendarItems: ai.MaxCampaignContentPlanItems,
	}
}

func (limits campaignPlanConfirmationLimits) normalized() campaignPlanConfirmationLimits {
	defaults := campaignPlanConfirmationDefaultLimits()
	if limits.maxDraftTopics <= 0 {
		limits.maxDraftTopics = defaults.maxDraftTopics
	}
	if limits.maxDraftCalendarItems <= 0 {
		limits.maxDraftCalendarItems = defaults.maxDraftCalendarItems
	}
	return limits
}

func campaignPlanConfirmationError(status int, message string) *campaignPlanConfirmationBuildError {
	return &campaignPlanConfirmationBuildError{status: status, message: message}
}

func buildCampaignCopy(
	workspaceID string,
	userID string,
	source model.Campaign,
	sourceTopics []model.CampaignTopic,
	sourceItems []model.CampaignCalendarItem,
	accounts []model.MediaAccount,
	req campaignCopyRequest,
	now time.Time,
) (campaignCopyBuildResult, *campaignCopyBuildError) {
	copyTopics := boolDefault(req.CopyTopics, true)
	copyCalendarItems := boolDefault(req.CopyCalendarItems, true)
	copyAccountScope := boolDefault(req.CopyAccountScope, true)
	copyCampaignWindow := boolDefault(req.CopyCampaignWindow, false)
	copyCalendarWindows := boolDefault(req.CopyCalendarWindows, false)
	includeCanceledOrSkipped := boolDefault(req.IncludeCanceledOrSkippedItems, false)
	status := req.Status
	if status == "" {
		status = model.CampaignDraft
	}
	if status != model.CampaignDraft && status != model.CampaignPlanned {
		return campaignCopyBuildResult{}, campaignCopyError(http.StatusBadRequest, "campaign copy status must be draft or planned")
	}
	approvalStrategy := defaultString(strings.TrimSpace(req.ApprovalStrategy), "reset_pending")
	if approvalStrategy != "reset_pending" && approvalStrategy != "not_required" {
		return campaignCopyBuildResult{}, campaignCopyError(http.StatusBadRequest, "approvalStrategy is invalid")
	}
	name := strings.TrimSpace(source.Name) + " 复制"
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" {
			return campaignCopyBuildResult{}, campaignCopyError(http.StatusBadRequest, "name cannot be blank")
		}
	}
	description := source.Description
	if req.Description != nil {
		description = strings.TrimSpace(*req.Description)
	}
	goal := source.Goal
	if req.Goal != nil {
		goal = strings.TrimSpace(*req.Goal)
	}
	if copyCampaignWindow && !validCampaignTimeline(source.StartAt, source.EndAt) {
		copyCampaignWindow = false
	}

	attribution := normalizeCampaignAttribution(req.Attribution, "campaign_copy", "campaign_copy", "campaign-copy.v1")
	metadata := campaignCopyResponseMetadata(req.Metadata, attribution, source.ID, userID, now)
	warnings := []string{}
	validAccountIDs := sameWorkspaceAccountSet(accounts, workspaceID)
	campaignAccountIDs := []string{}
	if copyAccountScope {
		for _, accountID := range uniqueStrings(cleanKeywords(source.MediaAccountIDs)) {
			if validAccountIDs[accountID] {
				campaignAccountIDs = append(campaignAccountIDs, accountID)
			} else {
				warnings = append(warnings, fmt.Sprintf("campaign_account_cleared:%s", accountID))
			}
		}
	}
	channels := uniqueStrings(cleanKeywords(source.Channels))
	channelScope := map[string]bool{}
	for _, channel := range channels {
		channelScope[channel] = true
	}
	campaign := model.Campaign{
		ID:              fmt.Sprintf("cmp_%d_copy", now.UnixNano()),
		WorkspaceID:     workspaceID,
		Name:            name,
		Description:     description,
		Status:          status,
		Goal:            goal,
		Products:        append([]string{}, source.Products...),
		TargetAudiences: append([]string{}, source.TargetAudiences...),
		Channels:        channels,
		MediaAccountIDs: campaignAccountIDs,
		BudgetCents:     source.BudgetCents,
		Currency:        defaultString(strings.TrimSpace(source.Currency), "CNY"),
		ContentQuota:    source.ContentQuota,
		ApprovalPolicy:  defaultString(strings.TrimSpace(source.ApprovalPolicy), "manual"),
		SuccessMetrics:  append([]string{}, source.SuccessMetrics...),
		Metadata:        metadata,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if copyCampaignWindow {
		campaign.StartAt = utcTimePtr(source.StartAt)
		campaign.EndAt = utcTimePtr(source.EndAt)
	} else if source.StartAt != nil || source.EndAt != nil {
		warnings = append(warnings, "campaign_window_cleared")
	}

	result := model.CampaignCopyResponse{
		SourceCampaignID:         source.ID,
		Campaign:                 campaign,
		Topics:                   []model.CampaignTopic{},
		CalendarItems:            []model.CampaignCalendarItem{},
		TopicIDBySourceID:        map[string]string{},
		CalendarItemIDBySourceID: map[string]string{},
		Warnings:                 []string{},
		Attribution:              attribution,
		Metadata:                 metadata,
	}

	topicBySourceID := map[string]model.CampaignTopic{}
	for _, topic := range sourceTopics {
		if topic.WorkspaceID == workspaceID && topic.CampaignID == source.ID {
			topicBySourceID[topic.ID] = topic
		}
	}
	neededCanceledTopicIDs := map[string]bool{}
	if copyTopics && copyCalendarItems {
		for _, item := range sourceItems {
			if item.WorkspaceID != workspaceID || item.CampaignID != source.ID {
				continue
			}
			if !includeCanceledOrSkipped && campaignCopyCalendarItemSkippable(item.Status) {
				continue
			}
			if topic, ok := topicBySourceID[item.TopicID]; ok && topic.Status == model.CampaignTopicCanceled {
				neededCanceledTopicIDs[topic.ID] = true
			}
		}
	}

	if copyTopics {
		for index, sourceTopic := range sourceTopics {
			if sourceTopic.WorkspaceID != workspaceID || sourceTopic.CampaignID != source.ID {
				continue
			}
			if sourceTopic.Status == model.CampaignTopicCanceled && !neededCanceledTopicIDs[sourceTopic.ID] {
				result.SkippedTopicCount++
				warnings = append(warnings, fmt.Sprintf("topic_skipped_canceled:%s", sourceTopic.ID))
				continue
			}
			topicStatus, downgraded := campaignCopyTopicStatus(sourceTopic.Status)
			if downgraded {
				warnings = append(warnings, fmt.Sprintf("topic_status_downgraded:%s:%s", sourceTopic.ID, sourceTopic.Status))
			}
			topicID := fmt.Sprintf("ct_%d_copy_%d", now.UnixNano(), index+1)
			result.TopicIDBySourceID[sourceTopic.ID] = topicID
			result.Topics = append(result.Topics, model.CampaignTopic{
				ID:             topicID,
				WorkspaceID:    workspaceID,
				CampaignID:     campaign.ID,
				Title:          strings.TrimSpace(sourceTopic.Title),
				Brief:          strings.TrimSpace(sourceTopic.Brief),
				ContentType:    defaultString(strings.TrimSpace(sourceTopic.ContentType), "article"),
				TargetAudience: strings.TrimSpace(sourceTopic.TargetAudience),
				FunnelStage:    strings.TrimSpace(sourceTopic.FunnelStage),
				Keywords:       uniqueStrings(cleanKeywords(sourceTopic.Keywords)),
				Status:         topicStatus,
				ContentID:      "",
				Metadata:       campaignCopyTopicMetadata(sourceTopic, attribution, now),
				CreatedAt:      now,
				UpdatedAt:      now,
			})
		}
	}

	if copyCalendarItems {
		for index, sourceItem := range sourceItems {
			if sourceItem.WorkspaceID != workspaceID || sourceItem.CampaignID != source.ID {
				continue
			}
			if campaignCopyCalendarItemSkippable(sourceItem.Status) && !includeCanceledOrSkipped {
				result.SkippedCalendarItemCount++
				warnings = append(warnings, fmt.Sprintf("calendar_item_skipped:%s:%s", sourceItem.ID, sourceItem.Status))
				continue
			}
			if sourceItem.Status != "" && sourceItem.Status != model.CampaignCalendarPlanned {
				warnings = append(warnings, fmt.Sprintf("calendar_item_status_downgraded:%s:%s", sourceItem.ID, sourceItem.Status))
			}
			topicID := ""
			if sourceItem.TopicID != "" {
				var ok bool
				topicID, ok = result.TopicIDBySourceID[sourceItem.TopicID]
				if !ok {
					warnings = append(warnings, fmt.Sprintf("calendar_item_topic_reference_dropped:%s:%s", sourceItem.ID, sourceItem.TopicID))
				}
			}
			mediaAccountID := ""
			if copyAccountScope && sourceItem.MediaAccountID != "" {
				if validAccountIDs[sourceItem.MediaAccountID] {
					mediaAccountID = sourceItem.MediaAccountID
				} else {
					warnings = append(warnings, fmt.Sprintf("calendar_item_account_cleared:%s:%s", sourceItem.ID, sourceItem.MediaAccountID))
				}
			}
			channel := strings.TrimSpace(sourceItem.Channel)
			if channel != "" && len(channelScope) > 0 && !channelScope[channel] {
				warnings = append(warnings, fmt.Sprintf("calendar_item_channel_cleared:%s:%s", sourceItem.ID, channel))
				channel = ""
			}
			itemID := fmt.Sprintf("cci_%d_copy_%d", now.UnixNano(), index+1)
			result.CalendarItemIDBySourceID[sourceItem.ID] = itemID
			approvalRequired := sourceItem.ApprovalRequired
			approvalStatus := "not_required"
			if approvalStrategy == "not_required" {
				approvalRequired = false
			} else if approvalRequired {
				approvalStatus = "pending"
			}
			item := model.CampaignCalendarItem{
				ID:                itemID,
				WorkspaceID:       workspaceID,
				CampaignID:        campaign.ID,
				TopicID:           topicID,
				ContentID:         "",
				PublishScheduleID: "",
				PublishJobID:      "",
				MediaAccountID:    mediaAccountID,
				AssignedUserID:    "",
				Title:             strings.TrimSpace(sourceItem.Title),
				Brief:             strings.TrimSpace(sourceItem.Brief),
				ContentType:       defaultString(strings.TrimSpace(sourceItem.ContentType), "article"),
				Channel:           channel,
				Status:            model.CampaignCalendarPlanned,
				DependencyItemIDs: []string{},
				ApprovalRequired:  approvalRequired,
				ApprovalStatus:    approvalStatus,
				Metadata:          campaignCopyCalendarItemMetadata(sourceItem, attribution, now),
				CreatedAt:         now,
				UpdatedAt:         now,
			}
			if copyCalendarWindows {
				if validCampaignCalendarWindow(sourceItem.PublishWindowStartAt, sourceItem.PublishWindowEndAt) {
					item.PublishWindowStartAt = utcTimePtr(sourceItem.PublishWindowStartAt)
					item.PublishWindowEndAt = utcTimePtr(sourceItem.PublishWindowEndAt)
				} else {
					warnings = append(warnings, fmt.Sprintf("calendar_item_window_cleared:%s", sourceItem.ID))
				}
			} else if sourceItem.PublishWindowStartAt != nil || sourceItem.PublishWindowEndAt != nil {
				warnings = append(warnings, fmt.Sprintf("calendar_item_window_cleared:%s", sourceItem.ID))
			}
			result.CalendarItems = append(result.CalendarItems, item)
		}

		for index := range result.CalendarItems {
			sourceID := ""
			for originalID, copiedID := range result.CalendarItemIDBySourceID {
				if copiedID == result.CalendarItems[index].ID {
					sourceID = originalID
					break
				}
			}
			if sourceID == "" {
				continue
			}
			sourceItem, ok := campaignCopySourceItemByID(sourceItems, workspaceID, source.ID, sourceID)
			if !ok {
				continue
			}
			dependencies := []string{}
			for _, dependencyID := range uniqueStrings(cleanKeywords(sourceItem.DependencyItemIDs)) {
				if copiedDependencyID, ok := result.CalendarItemIDBySourceID[dependencyID]; ok {
					dependencies = append(dependencies, copiedDependencyID)
				} else {
					warnings = append(warnings, fmt.Sprintf("calendar_item_dependency_dropped:%s:%s", sourceItem.ID, dependencyID))
				}
			}
			result.CalendarItems[index].DependencyItemIDs = dependencies
		}
	}

	result.CopiedTopicCount = len(result.Topics)
	result.CopiedCalendarItemCount = len(result.CalendarItems)
	result.Warnings = uniqueStrings(warnings)
	return campaignCopyBuildResult{response: result}, nil
}

func campaignCopyError(status int, message string) *campaignCopyBuildError {
	return &campaignCopyBuildError{status: status, message: message}
}

func boolDefault(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

func sameWorkspaceAccountSet(accounts []model.MediaAccount, workspaceID string) map[string]bool {
	result := map[string]bool{}
	for _, account := range accounts {
		if account.WorkspaceID == workspaceID && strings.TrimSpace(account.ID) != "" {
			result[account.ID] = true
		}
	}
	return result
}

func campaignCopyTopicStatus(status model.CampaignTopicStatus) (model.CampaignTopicStatus, bool) {
	switch status {
	case model.CampaignTopicIdea:
		return model.CampaignTopicIdea, false
	case model.CampaignTopicPlanned, "":
		return model.CampaignTopicPlanned, false
	default:
		return model.CampaignTopicPlanned, true
	}
}

func campaignCopyCalendarItemSkippable(status model.CampaignCalendarItemStatus) bool {
	return status == model.CampaignCalendarSkipped || status == model.CampaignCalendarCanceled
}

func campaignCopySourceItemByID(items []model.CampaignCalendarItem, workspaceID, campaignID, itemID string) (model.CampaignCalendarItem, bool) {
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.CampaignID == campaignID && item.ID == itemID {
			return item, true
		}
	}
	return model.CampaignCalendarItem{}, false
}

func campaignCopyResponseMetadata(metadata map[string]any, attribution model.CampaignAttributionMetadata, sourceCampaignID string, userID string, now time.Time) map[string]any {
	result := campaignMetadataWithAttribution(sanitizeCampaignCopyMetadata(metadata), attribution)
	result["copy"] = map[string]any{
		"source":               "campaign-copy.v1",
		"sourceCampaignId":     sourceCampaignID,
		"copiedAt":             now.Format(time.RFC3339Nano),
		"copiedByUserId":       userID,
		"executionStateCopied": false,
	}
	return result
}

func campaignCopyTopicMetadata(sourceTopic model.CampaignTopic, attribution model.CampaignAttributionMetadata, now time.Time) map[string]any {
	metadata := campaignMetadataWithAttribution(map[string]any{}, attribution)
	metadata["copy"] = map[string]any{
		"source":               "campaign-copy.v1",
		"sourceTopicId":        sourceTopic.ID,
		"sourceStatus":         sourceTopic.Status,
		"copiedAt":             now.Format(time.RFC3339Nano),
		"executionStateCopied": false,
	}
	return metadata
}

func campaignCopyCalendarItemMetadata(sourceItem model.CampaignCalendarItem, attribution model.CampaignAttributionMetadata, now time.Time) map[string]any {
	metadata := campaignMetadataWithAttribution(map[string]any{}, attribution)
	metadata["copy"] = map[string]any{
		"source":                    "campaign-copy.v1",
		"sourceCalendarItemId":      sourceItem.ID,
		"sourceTopicId":             sourceItem.TopicID,
		"sourceStatus":              sourceItem.Status,
		"copiedAt":                  now.Format(time.RFC3339Nano),
		"executionStateCopied":      false,
		"sourceHadContent":          sourceItem.ContentID != "",
		"sourceHadPublishSchedule":  sourceItem.PublishScheduleID != "",
		"sourceHadPublishJob":       sourceItem.PublishJobID != "",
		"sourceHadAssignedOperator": sourceItem.AssignedUserID != "",
	}
	return metadata
}

func sanitizeCampaignCopyMetadata(metadata map[string]any) map[string]any {
	sanitized, ok := sanitizeCampaignCopyMetadataValue(metadata).(map[string]any)
	if !ok {
		return map[string]any{}
	}
	return sanitized
}

func sanitizeCampaignCopyMetadataValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		result := map[string]any{}
		for key, nested := range typed {
			cleanKey := strings.TrimSpace(key)
			if cleanKey == "" || campaignCopyMetadataKeyBlocked(cleanKey) {
				continue
			}
			result[cleanKey] = sanitizeCampaignCopyMetadataValue(nested)
		}
		return result
	case []any:
		result := make([]any, 0, len(typed))
		for _, nested := range typed {
			result = append(result, sanitizeCampaignCopyMetadataValue(nested))
		}
		return result
	case []map[string]any:
		result := make([]any, 0, len(typed))
		for _, nested := range typed {
			result = append(result, sanitizeCampaignCopyMetadataValue(nested))
		}
		return result
	case []string:
		result := make([]any, 0, len(typed))
		for _, nested := range typed {
			result = append(result, nested)
		}
		return result
	case []int:
		result := make([]any, 0, len(typed))
		for _, nested := range typed {
			result = append(result, nested)
		}
		return result
	case []int64:
		result := make([]any, 0, len(typed))
		for _, nested := range typed {
			result = append(result, nested)
		}
		return result
	case []float64:
		result := make([]any, 0, len(typed))
		for _, nested := range typed {
			result = append(result, nested)
		}
		return result
	case []bool:
		result := make([]any, 0, len(typed))
		for _, nested := range typed {
			result = append(result, nested)
		}
		return result
	case nil, string, bool, float64, float32, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return typed
	default:
		// 复制请求 metadata 只允许 JSON 安全值，未知 Go 类型不进入响应或持久化。
		return nil
	}
}

func campaignCopyMetadataKeyBlocked(key string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
	if strings.Contains(normalized, "contentid") ||
		strings.Contains(normalized, "scheduleid") ||
		strings.Contains(normalized, "jobid") ||
		strings.Contains(normalized, "generationid") ||
		strings.Contains(normalized, "externalcontentid") ||
		strings.Contains(normalized, "metricid") {
		return true
	}
	switch normalized {
	case "copy", "attribution", "confirmation", "generation", "publishlink", "aidraft", "report", "metrics", "rollup", "publish", "browserstate", "optimizationhistory":
		return true
	default:
		return false
	}
}

func campaignTopicReferenceExists(topics []model.CampaignTopic, workspaceID, campaignID, topicID string) bool {
	for _, topic := range topics {
		if topic.WorkspaceID == workspaceID && topic.CampaignID == campaignID && topic.ID == topicID {
			return true
		}
	}
	return false
}

func campaignPlanConfirmationResponseMetadata(
	metadata map[string]any,
	attribution model.CampaignAttributionMetadata,
	req campaignPlanConfirmationRequest,
	campaignID string,
	userID string,
	now time.Time,
) map[string]any {
	result := campaignMetadataWithAttribution(metadata, attribution)
	result["confirmation"] = map[string]any{
		"source":                 "campaign-plan-confirmation.v1",
		"campaignId":             campaignID,
		"confirmedByUserId":      userID,
		"confirmedAt":            now.Format(time.RFC3339Nano),
		"draftTopicClientIds":    campaignPlanDraftTopicClientIDs(req.DraftTopics),
		"draftCalendarClientIds": campaignPlanDraftCalendarClientIDs(req.DraftCalendarItems),
		"sourceDraftCampaignId":  strings.TrimSpace(req.SourceDraft.CampaignID),
		"sourceDraftTheme":       strings.TrimSpace(req.SourceDraft.Theme),
	}
	return result
}

func campaignPlanConfirmationTopicMetadata(
	requestMetadata map[string]any,
	rowMetadata map[string]any,
	attribution model.CampaignAttributionMetadata,
	accountScope model.CampaignAccountScope,
	draftTopicClientID string,
	now time.Time,
) map[string]any {
	metadata := campaignPlanConfirmationRowMetadata(requestMetadata, rowMetadata, attribution)
	metadata["accountScope"] = map[string]any{
		"mediaAccountIds": append([]string{}, accountScope.MediaAccountIDs...),
		"channels":        append([]string{}, accountScope.Channels...),
	}
	metadata["confirmation"] = map[string]any{
		"source":             "campaign-plan-confirmation.v1",
		"confirmedAt":        now.Format(time.RFC3339Nano),
		"draftTopicClientId": draftTopicClientID,
		"createdFromDraft":   true,
	}
	return metadata
}

func campaignPlanConfirmationCalendarMetadata(
	requestMetadata map[string]any,
	rowMetadata map[string]any,
	attribution model.CampaignAttributionMetadata,
	draftCalendarClientID string,
	draftTopicClientID string,
	topicID string,
	linkedTopic bool,
	now time.Time,
) map[string]any {
	metadata := campaignPlanConfirmationRowMetadata(requestMetadata, rowMetadata, attribution)
	confirmation := map[string]any{
		"source":                "campaign-plan-confirmation.v1",
		"confirmedAt":           now.Format(time.RFC3339Nano),
		"draftTopicClientId":    draftTopicClientID,
		"draftCalendarClientId": draftCalendarClientID,
		"createdFromDraft":      !linkedTopic,
	}
	if linkedTopic {
		confirmation["linkedTopicId"] = topicID
	}
	metadata["confirmation"] = confirmation
	return metadata
}

func campaignPlanConfirmationRowMetadata(
	requestMetadata map[string]any,
	rowMetadata map[string]any,
	attribution model.CampaignAttributionMetadata,
) map[string]any {
	metadata := mergeAnyMaps(nonNilMap(requestMetadata), nonNilMap(rowMetadata))
	delete(metadata, "attribution")
	delete(metadata, "confirmation")
	return campaignMetadataWithAttribution(metadata, attribution)
}

func campaignPlanDraftTopicClientIDs(topics []model.CampaignPlanDraftTopic) []string {
	clientIDs := make([]string, 0, len(topics))
	for _, topic := range topics {
		clientID := strings.TrimSpace(topic.ClientID)
		if clientID != "" {
			clientIDs = append(clientIDs, clientID)
		}
	}
	return clientIDs
}

func campaignPlanDraftCalendarClientIDs(items []model.CampaignPlanDraftCalendarItem) []string {
	clientIDs := make([]string, 0, len(items))
	for _, item := range items {
		clientID := strings.TrimSpace(item.ClientID)
		if clientID != "" {
			clientIDs = append(clientIDs, clientID)
		}
	}
	return clientIDs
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
