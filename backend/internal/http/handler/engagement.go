package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"geopress/backend/internal/engagement"
	"geopress/backend/internal/http/middleware"

	"github.com/gin-gonic/gin"
)

func (h *WorkspaceHandler) registerEngagementRoutes(router gin.IRouter) {
	router.GET("/media-account-matrix/engagement/conversations", h.ListEngagementConversations)
	router.GET("/media-account-matrix/engagement/conversations/:conversationId", h.GetEngagementConversation)
	router.PATCH("/media-account-matrix/engagement/conversations/:conversationId", h.PatchEngagementConversation)
	router.POST("/media-account-matrix/engagement/conversations/:conversationId/read", h.MarkEngagementConversationRead)
	router.POST("/media-account-matrix/engagement/conversations/:conversationId/replies", h.CreateEngagementReply)
	router.POST("/media-account-matrix/engagement/replies/:commandId/manual-confirm", h.ConfirmManualEngagementReply)
	router.POST("/media-account-matrix/engagement/imports", h.ImportEngagementEvidence)
}

func (h *WorkspaceHandler) engagementActor(c *gin.Context) (string, string, string, bool) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return "", "", "", false
	}
	userID := middleware.CurrentUserID(c)
	return workspaceID, userID, h.workspaceRole(workspaceID, userID), true
}

func (h *WorkspaceHandler) ListEngagementConversations(c *gin.Context) {
	workspaceID, userID, role, ok := h.engagementActor(c)
	if !ok {
		return
	}
	limit, err := strconv.Atoi(defaultString(strings.TrimSpace(c.Query("limit")), "20"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be an integer"})
		return
	}
	unreadOnly := false
	if raw := strings.TrimSpace(c.Query("unread")); raw != "" {
		unreadOnly, err = strconv.ParseBool(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "unread must be true or false"})
			return
		}
	}
	page, err := h.engagementService.List(c.Request.Context(), role, engagement.Query{WorkspaceID: workspaceID, UserID: userID,
		PlatformID: strings.TrimSpace(c.Query("platformId")), AccountID: strings.TrimSpace(c.Query("accountId")),
		Channel: engagement.Channel(strings.TrimSpace(c.Query("channel"))), Status: engagement.ConversationStatus(strings.TrimSpace(c.Query("status"))),
		AssigneeID: strings.TrimSpace(c.Query("assigneeId")), Tag: strings.TrimSpace(c.Query("tag")), UnreadOnly: unreadOnly,
		Cursor: strings.TrimSpace(c.Query("cursor")), Limit: limit})
	if err != nil {
		writeEngagementError(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}

func (h *WorkspaceHandler) GetEngagementConversation(c *gin.Context) {
	workspaceID, userID, role, ok := h.engagementActor(c)
	if !ok {
		return
	}
	detail, err := h.engagementService.Get(c.Request.Context(), role, workspaceID, userID, strings.TrimSpace(c.Param("conversationId")))
	if err != nil {
		writeEngagementError(c, err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

func (h *WorkspaceHandler) PatchEngagementConversation(c *gin.Context) {
	workspaceID, userID, role, ok := h.engagementActor(c)
	if !ok {
		return
	}
	var request engagement.ConversationPatch
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid engagement conversation patch"})
		return
	}
	if request.AssignedUserID != nil && strings.TrimSpace(*request.AssignedUserID) != "" && !workspaceMemberExists(h.members, workspaceID, strings.TrimSpace(*request.AssignedUserID)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "assigned user is not a workspace member"})
		return
	}
	item, err := h.engagementService.Patch(c.Request.Context(), role, workspaceID, userID, strings.TrimSpace(c.Param("conversationId")), request)
	if err != nil {
		writeEngagementError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *WorkspaceHandler) MarkEngagementConversationRead(c *gin.Context) {
	workspaceID, userID, role, ok := h.engagementActor(c)
	if !ok {
		return
	}
	var request struct {
		LastReadSequence int64 `json:"lastReadSequence"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "lastReadSequence is required"})
		return
	}
	item, err := h.engagementService.MarkRead(c.Request.Context(), role, workspaceID, userID, strings.TrimSpace(c.Param("conversationId")), request.LastReadSequence)
	if err != nil {
		writeEngagementError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *WorkspaceHandler) ImportEngagementEvidence(c *gin.Context) {
	workspaceID, userID, role, ok := h.engagementActor(c)
	if !ok {
		return
	}
	key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if key == "" || len(key) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key header is required and must be <= 200 characters"})
		return
	}
	var request engagement.ImportRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid engagement import"})
		return
	}
	h.mu.RLock()
	account, accountOK := h.mediaAccountByID(workspaceID, strings.TrimSpace(request.MediaAccountID))
	platform, platformOK := h.mediaPlatformByID(account.PlatformID)
	h.mu.RUnlock()
	if !accountOK || !platformOK || !platform.Enabled {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media account or platform is unavailable"})
		return
	}
	request.WorkspaceID, request.UserID, request.PlatformID, request.PlatformType, request.IdempotencyKey = workspaceID, userID, platform.ID, platform.Type, key
	result, err := h.engagementService.Import(c.Request.Context(), role, request)
	if err != nil {
		writeEngagementError(c, err)
		return
	}
	if result.Replayed {
		c.Header("Idempotent-Replayed", "true")
		c.JSON(http.StatusOK, result)
		return
	}
	c.JSON(http.StatusCreated, result)
}

func (h *WorkspaceHandler) CreateEngagementReply(c *gin.Context) {
	workspaceID, userID, role, ok := h.engagementActor(c)
	if !ok {
		return
	}
	key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if key == "" || len(key) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key header is required and must be <= 200 characters"})
		return
	}
	var request engagement.ReplyRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid engagement reply"})
		return
	}
	conversationID := strings.TrimSpace(c.Param("conversationId"))
	detail, err := h.engagementService.Get(c.Request.Context(), role, workspaceID, userID, conversationID)
	if err != nil {
		writeEngagementError(c, err)
		return
	}
	h.mu.RLock()
	platform, found := h.mediaPlatformByID(detail.Conversation.PlatformID)
	h.mu.RUnlock()
	if !found {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media platform is unavailable"})
		return
	}
	request.WorkspaceID, request.UserID, request.ConversationID, request.IdempotencyKey = workspaceID, userID, conversationID, key
	command, err := h.engagementService.CreateReply(c.Request.Context(), role, platform.Capabilities, request)
	if err != nil {
		writeEngagementError(c, err)
		return
	}
	if command.Replayed {
		c.Header("Idempotent-Replayed", "true")
		c.JSON(http.StatusOK, command)
		return
	}
	c.JSON(http.StatusCreated, command)
}

func (h *WorkspaceHandler) ConfirmManualEngagementReply(c *gin.Context) {
	workspaceID, userID, role, ok := h.engagementActor(c)
	if !ok {
		return
	}
	var request engagement.ManualConfirmation
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid manual reply confirmation"})
		return
	}
	request.WorkspaceID, request.UserID, request.CommandID = workspaceID, userID, strings.TrimSpace(c.Param("commandId"))
	command, err := h.engagementService.ConfirmManual(c.Request.Context(), role, request)
	if err != nil {
		writeEngagementError(c, err)
		return
	}
	if command.Replayed {
		c.Header("Idempotent-Replayed", "true")
	}
	c.JSON(http.StatusOK, command)
}

func writeEngagementError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, engagement.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, engagement.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, engagement.ErrVersionConflict), errors.Is(err, engagement.ErrIdempotencyConflict), errors.Is(err, engagement.ErrInvalidTransition):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, engagement.ErrInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "engagement operation failed"})
	}
}
