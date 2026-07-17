package handler

import (
	"errors"
	"geopress/backend/internal/http/middleware"
	"geopress/backend/internal/leads"
	"github.com/gin-gonic/gin"
	"net/http"
	"strings"
	"time"
)

func (h *WorkspaceHandler) registerLeadRoutes(r gin.IRouter) {
	r.GET("/media-account-matrix/leads", h.ListMatrixLeads)
	r.GET("/media-account-matrix/leads/:leadId", h.GetMatrixLead)
	r.POST("/media-account-matrix/leads/derive", h.DeriveMatrixLead)
	r.POST("/media-account-matrix/lead-source-events", h.CreateLeadSourceEvent)
	r.GET("/media-account-matrix/lead-source-events/:eventId", h.GetLeadSourceEvent)
	r.PATCH("/media-account-matrix/leads/:leadId", h.PatchMatrixLead)
	r.POST("/media-account-matrix/leads/:leadId/transitions", h.TransitionMatrixLead)
	r.POST("/media-account-matrix/leads/:leadId/follow-ups", h.CreateLeadFollowUp)
	r.POST("/media-account-matrix/leads/follow-ups/:followUpId/complete", h.CompleteLeadFollowUp)
	r.POST("/media-account-matrix/leads/:leadId/contact-points", h.AddLeadContact)
}
func (h *WorkspaceHandler) leadActor(c *gin.Context) (string, string, string, bool) {
	w, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return "", "", "", false
	}
	u := middleware.CurrentUserID(c)
	return w, u, h.workspaceRole(w, u), true
}
func (h *WorkspaceHandler) ListMatrixLeads(c *gin.Context) {
	w, u, role, ok := h.leadActor(c)
	if !ok {
		return
	}
	limit := 20
	stage := leads.Stage(strings.TrimSpace(c.Query("stage")))
	page, err := h.leadsService.List(c.Request.Context(), role, leads.Query{WorkspaceID: w, OwnerUserID: strings.TrimSpace(c.Query("ownerId")), Stage: stage, Cursor: strings.TrimSpace(c.Query("cursor")), Limit: limit})
	_ = u
	if err != nil {
		writeLeadError(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}
func (h *WorkspaceHandler) GetMatrixLead(c *gin.Context) {
	w, _, role, ok := h.leadActor(c)
	if !ok {
		return
	}
	item, err := h.leadsService.Get(c.Request.Context(), role, w, strings.TrimSpace(c.Param("leadId")))
	if err != nil {
		writeLeadError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

type deriveLeadRequest struct {
	SourceType     string `json:"sourceType"`
	SourceKey      string `json:"sourceKey"`
	ConversationID string `json:"conversationId"`
	MessageID      string `json:"messageId"`
	SourceEventID  string `json:"sourceEventId"`
	Title          string `json:"title"`
	DisplayName    string `json:"displayName"`
	Company        string `json:"company"`
}

func (h *WorkspaceHandler) DeriveMatrixLead(c *gin.Context) {
	w, u, role, ok := h.leadActor(c)
	if !ok {
		return
	}
	key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if key == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key header is required"})
		return
	}
	var req deriveLeadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead source"})
		return
	}
	if req.SourceType == "engagement_message" || req.SourceType == "engagement_conversation" {
		if req.ConversationID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "conversationId is required"})
			return
		}
		detail, err := h.engagementService.Get(c.Request.Context(), role, w, u, req.ConversationID)
		if err != nil {
			writeEngagementError(c, err)
			return
		}
		if req.SourceType == "engagement_message" && req.MessageID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "messageId is required"})
			return
		}
		sourceKey := req.SourceKey
		occurred := time.Now().UTC()
		if req.SourceType == "engagement_message" {
			matched := false
			for _, message := range detail.Messages {
				if message.ID == req.MessageID {
					sourceKey = message.ID
					occurred = message.OccurredAt
					matched = true
					break
				}
			}
			if !matched {
				c.JSON(http.StatusBadRequest, gin.H{"error": "messageId does not belong to conversation"})
				return
			}
		} else {
			sourceKey = detail.Conversation.ID
			occurred = detail.Conversation.LastMessageAt
		}
		if sourceKey == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "sourceKey is required"})
			return
		}
		result, err := h.leadsService.Derive(c.Request.Context(), role, leads.DeriveRequest{WorkspaceID: w, UserID: u, IdempotencyKey: key, SourceType: req.SourceType, SourceKey: sourceKey, PlatformID: detail.Conversation.PlatformID, MediaAccountID: detail.Conversation.MediaAccountID, EngagementConversationID: detail.Conversation.ID, EngagementMessageID: req.MessageID, ContentID: detail.Conversation.ContentID, PublishJobID: detail.Conversation.PublishJobID, CampaignID: detail.Conversation.CampaignID, OccurredAt: occurred, Title: req.Title, DisplayName: req.DisplayName, Company: req.Company})
		if err != nil {
			writeLeadError(c, err)
			return
		}
		c.JSON(http.StatusCreated, result)
		return
	}
	if req.SourceType == "form_submission" || req.SourceType == "link_click" {
		event, err := h.leadsService.GetSourceEvent(c.Request.Context(), role, w, req.SourceEventID)
		if err != nil {
			writeLeadError(c, err)
			return
		}
		if event.EventType != req.SourceType {
			c.JSON(http.StatusBadRequest, gin.H{"error": "source event type mismatch"})
			return
		}
		result, err := h.leadsService.Derive(c.Request.Context(), role, leads.DeriveRequest{WorkspaceID: w, UserID: u, IdempotencyKey: key, SourceType: req.SourceType, SourceKey: event.SourceKey, SourceEventID: event.ID, PlatformID: event.PlatformID, MediaAccountID: event.MediaAccountID, ContentID: event.ContentID, PublishJobID: event.PublishJobID, CampaignID: event.CampaignID, OccurredAt: event.OccurredAt, Evidence: event.Payload, Title: req.Title, DisplayName: req.DisplayName, Company: req.Company})
		if err != nil {
			writeLeadError(c, err)
			return
		}
		c.JSON(http.StatusCreated, result)
		return
	}
	if req.SourceType == "manual" {
		result, err := h.leadsService.Derive(c.Request.Context(), role, leads.DeriveRequest{WorkspaceID: w, UserID: u, IdempotencyKey: key, SourceType: "manual", SourceKey: defaultString(req.SourceKey, key), OccurredAt: time.Now().UTC(), Title: req.Title, DisplayName: req.DisplayName, Company: req.Company})
		if err != nil {
			writeLeadError(c, err)
			return
		}
		c.JSON(http.StatusCreated, result)
		return
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported lead source"})
}
func (h *WorkspaceHandler) CreateLeadSourceEvent(c *gin.Context) {
	w, u, role, ok := h.leadActor(c)
	if !ok {
		return
	}
	var req leads.SourceEventInput
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead source event"})
		return
	}
	h.mu.RLock()
	platformFound := req.PlatformID == ""
	accountFound := req.MediaAccountID == ""
	contentFound := req.ContentID == ""
	jobFound := req.PublishJobID == ""
	campaignFound := req.CampaignID == ""
	for _, platform := range h.platforms {
		if platform.ID == req.PlatformID {
			platformFound = true
		}
	}
	for _, account := range h.accounts {
		if account.WorkspaceID == w && account.ID == req.MediaAccountID {
			accountFound = true
		}
	}
	for _, content := range h.contents {
		if content.WorkspaceID == w && content.ID == req.ContentID {
			contentFound = true
		}
	}
	for _, job := range h.jobs {
		if job.WorkspaceID == w && job.ID == req.PublishJobID {
			jobFound = true
		}
	}
	for _, campaign := range h.campaigns {
		if campaign.WorkspaceID == w && campaign.ID == req.CampaignID {
			campaignFound = true
		}
	}
	h.mu.RUnlock()
	if !platformFound {
		c.JSON(http.StatusBadRequest, gin.H{"error": "platform does not belong to workspace"})
		return
	}
	if !accountFound {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media account does not belong to workspace"})
		return
	}
	if !contentFound {
		c.JSON(http.StatusBadRequest, gin.H{"error": "content does not belong to workspace"})
		return
	}
	if !jobFound {
		c.JSON(http.StatusBadRequest, gin.H{"error": "publish job does not belong to workspace"})
		return
	}
	if !campaignFound {
		c.JSON(http.StatusBadRequest, gin.H{"error": "campaign does not belong to workspace"})
		return
	}
	item, err := h.leadsService.CreateSourceEvent(c.Request.Context(), role, w, u, req)
	if err != nil {
		writeLeadError(c, err)
		return
	}
	if item.Replayed {
		c.Header("Idempotent-Replayed", "true")
		c.JSON(http.StatusOK, item)
		return
	}
	c.JSON(http.StatusCreated, item)
}
func (h *WorkspaceHandler) GetLeadSourceEvent(c *gin.Context) {
	w, _, role, ok := h.leadActor(c)
	if !ok {
		return
	}
	item, err := h.leadsService.GetSourceEvent(c.Request.Context(), role, w, strings.TrimSpace(c.Param("eventId")))
	if err != nil {
		writeLeadError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}
func (h *WorkspaceHandler) PatchMatrixLead(c *gin.Context) {
	w, u, role, ok := h.leadActor(c)
	if !ok {
		return
	}
	var req leads.LeadPatch
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead patch"})
		return
	}
	ownerFound := true
	if req.OwnerUserID != nil {
		h.mu.RLock()
		ownerFound = workspaceMemberExists(h.members, w, strings.TrimSpace(*req.OwnerUserID))
		h.mu.RUnlock()
	}
	if !ownerFound {
		c.JSON(http.StatusBadRequest, gin.H{"error": "owner is not a workspace member"})
		return
	}
	item, err := h.leadsService.Patch(c.Request.Context(), role, w, u, strings.TrimSpace(c.Param("leadId")), req)
	if err != nil {
		writeLeadError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}
func (h *WorkspaceHandler) TransitionMatrixLead(c *gin.Context) {
	w, u, role, ok := h.leadActor(c)
	if !ok {
		return
	}
	var req leads.TransitionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lead transition"})
		return
	}
	item, err := h.leadsService.Transition(c.Request.Context(), role, w, u, strings.TrimSpace(c.Param("leadId")), req)
	if err != nil {
		writeLeadError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}
func (h *WorkspaceHandler) CreateLeadFollowUp(c *gin.Context) {
	w, u, role, ok := h.leadActor(c)
	if !ok {
		return
	}
	var req leads.FollowUpInput
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid follow-up"})
		return
	}
	req.IdempotencyKey = strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	item, err := h.leadsService.AddFollowUp(c.Request.Context(), role, w, u, strings.TrimSpace(c.Param("leadId")), req)
	if err != nil {
		writeLeadError(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}
func (h *WorkspaceHandler) CompleteLeadFollowUp(c *gin.Context) {
	w, u, role, ok := h.leadActor(c)
	if !ok {
		return
	}
	var req struct {
		Version int64  `json:"version"`
		Outcome string `json:"outcome"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid follow-up completion"})
		return
	}
	item, err := h.leadsService.CompleteFollowUp(c.Request.Context(), role, w, u, strings.TrimSpace(c.Param("followUpId")), req.Version, req.Outcome)
	if err != nil {
		writeLeadError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}
func (h *WorkspaceHandler) AddLeadContact(c *gin.Context) {
	w, u, role, ok := h.leadActor(c)
	if !ok {
		return
	}
	var req leads.ContactInput
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid contact point"})
		return
	}
	item, err := h.leadsService.AddContact(c.Request.Context(), role, w, u, strings.TrimSpace(c.Param("leadId")), req)
	if err != nil {
		writeLeadError(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}
func writeLeadError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, leads.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, leads.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, leads.ErrVersionConflict), errors.Is(err, leads.ErrIdempotencyConflict), errors.Is(err, leads.ErrInvalidTransition), errors.Is(err, leads.ErrSourceConflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, leads.ErrContactKeyRequired):
		c.JSON(http.StatusPreconditionRequired, gin.H{"error": err.Error()})
	case errors.Is(err, leads.ErrInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lead operation failed"})
	}
}
