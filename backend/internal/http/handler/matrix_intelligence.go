package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"geopress/backend/internal/http/middleware"
	"geopress/backend/internal/matrixintelligence"
	"geopress/backend/internal/mediaaccountops"

	"github.com/gin-gonic/gin"
)

type matrixIntelligenceWatchlistRequest struct {
	Name      string                       `json:"name"`
	WatchType matrixintelligence.WatchType `json:"watchType"`
}

type matrixIntelligenceTargetRequest struct {
	TargetType        matrixintelligence.WatchType `json:"targetType"`
	PlatformID        string                       `json:"platformId"`
	Label             string                       `json:"label"`
	ExternalReference string                       `json:"externalReference"`
}

type matrixIntelligenceComparisonRequest struct {
	LeftObservationID  string `json:"leftObservationId"`
	RightObservationID string `json:"rightObservationId"`
}

func (h *WorkspaceHandler) ListMatrixIntelligenceWatchlists(c *gin.Context) {
	workspaceID, _, ok := h.matrixIntelligenceAccess(c, false)
	if !ok {
		return
	}
	limit, ok := matrixIntelligenceLimit(c)
	if !ok {
		return
	}
	items, err := h.matrixIntelligenceService.ListWatchlists(c.Request.Context(), workspaceID, matrixintelligence.WatchlistFilter{WatchType: matrixintelligence.WatchType(strings.TrimSpace(c.Query("watchType"))), Status: strings.TrimSpace(c.Query("status")), Limit: limit})
	if err != nil {
		writeMatrixIntelligenceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) CreateMatrixIntelligenceWatchlist(c *gin.Context) {
	workspaceID, userID, ok := h.matrixIntelligenceAccess(c, true)
	if !ok {
		return
	}
	var request matrixIntelligenceWatchlistRequest
	if c.ShouldBindJSON(&request) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_intelligence_input_invalid", "error": "invalid watchlist request"})
		return
	}
	item, err := h.matrixIntelligenceService.CreateWatchlist(c.Request.Context(), workspaceID, userID, request.Name, request.WatchType)
	if err != nil {
		writeMatrixIntelligenceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (h *WorkspaceHandler) CreateMatrixIntelligenceTarget(c *gin.Context) {
	workspaceID, _, ok := h.matrixIntelligenceAccess(c, true)
	if !ok {
		return
	}
	var request matrixIntelligenceTargetRequest
	if c.ShouldBindJSON(&request) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_intelligence_input_invalid", "error": "invalid target request"})
		return
	}
	item, err := h.matrixIntelligenceService.CreateTarget(c.Request.Context(), workspaceID, c.Param("watchlistId"), matrixintelligence.Target{TargetType: request.TargetType, PlatformID: strings.TrimSpace(request.PlatformID), Label: request.Label, ExternalReference: request.ExternalReference})
	if err != nil {
		writeMatrixIntelligenceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (h *WorkspaceHandler) ListMatrixIntelligenceTargets(c *gin.Context) {
	workspaceID, _, ok := h.matrixIntelligenceAccess(c, false)
	if !ok {
		return
	}
	limit, ok := matrixIntelligenceLimit(c)
	if !ok {
		return
	}
	items, err := h.matrixIntelligenceService.ListTargets(c.Request.Context(), workspaceID, matrixintelligence.TargetFilter{WatchlistID: strings.TrimSpace(c.Query("watchlistId")), PlatformID: strings.TrimSpace(c.Query("platformId")), Status: strings.TrimSpace(c.Query("status")), Limit: limit})
	if err != nil {
		writeMatrixIntelligenceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) ImportMatrixIntelligenceObservations(c *gin.Context) {
	workspaceID, userID, ok := h.matrixIntelligenceAccess(c, true)
	if !ok {
		return
	}
	var command matrixintelligence.ImportCommand
	if c.ShouldBindJSON(&command) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_intelligence_input_invalid", "error": "invalid intelligence import"})
		return
	}
	command.WorkspaceID, command.RequestedByUserID, command.IdempotencyKey = workspaceID, userID, strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	result, err := h.matrixIntelligenceService.Import(c.Request.Context(), command)
	if err != nil {
		writeMatrixIntelligenceError(c, err)
		return
	}
	if result.Replayed {
		c.Header("Idempotent-Replayed", "true")
		c.JSON(http.StatusOK, result)
		return
	}
	c.JSON(http.StatusCreated, result)
}

func (h *WorkspaceHandler) ListMatrixIntelligenceObservations(c *gin.Context) {
	workspaceID, _, ok := h.matrixIntelligenceAccess(c, false)
	if !ok {
		return
	}
	limit, ok := matrixIntelligenceLimit(c)
	if !ok {
		return
	}
	from, valid := optionalRFC3339(c, "from")
	if !valid {
		return
	}
	to, valid := optionalRFC3339(c, "to")
	if !valid {
		return
	}
	items, err := h.matrixIntelligenceService.ListObservations(c.Request.Context(), workspaceID, matrixintelligence.ObservationFilter{WatchlistID: strings.TrimSpace(c.Query("watchlistId")), TargetID: strings.TrimSpace(c.Query("targetId")), PlatformID: strings.TrimSpace(c.Query("platformId")), MetricKey: strings.TrimSpace(c.Query("metricKey")), From: from, To: to, Limit: limit})
	if err != nil {
		writeMatrixIntelligenceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) ListMatrixIntelligenceRuns(c *gin.Context) {
	workspaceID, _, ok := h.matrixIntelligenceAccess(c, false)
	if !ok {
		return
	}
	limit, ok := matrixIntelligenceLimit(c)
	if !ok {
		return
	}
	items, err := h.matrixIntelligenceService.ListRuns(c.Request.Context(), workspaceID, matrixintelligence.RunFilter{WatchlistID: strings.TrimSpace(c.Query("watchlistId")), Source: strings.TrimSpace(c.Query("source")), Status: strings.TrimSpace(c.Query("status")), Limit: limit})
	if err != nil {
		writeMatrixIntelligenceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) CompareMatrixIntelligenceObservations(c *gin.Context) {
	workspaceID, userID, ok := h.matrixIntelligenceAccess(c, true)
	if !ok {
		return
	}
	var request matrixIntelligenceComparisonRequest
	if c.ShouldBindJSON(&request) != nil || strings.TrimSpace(request.LeftObservationID) == "" || strings.TrimSpace(request.RightObservationID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_intelligence_input_invalid", "error": "two observations are required"})
		return
	}
	item, err := h.matrixIntelligenceService.Compare(c.Request.Context(), workspaceID, userID, strings.TrimSpace(request.LeftObservationID), strings.TrimSpace(request.RightObservationID))
	if err != nil {
		writeMatrixIntelligenceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (h *WorkspaceHandler) ListMatrixIntelligenceInsights(c *gin.Context) {
	workspaceID, _, ok := h.matrixIntelligenceAccess(c, false)
	if !ok {
		return
	}
	limit, ok := matrixIntelligenceLimit(c)
	if !ok {
		return
	}
	var eligible *bool
	if raw := strings.TrimSpace(c.Query("eligible")); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_intelligence_input_invalid", "error": "eligible must be boolean"})
			return
		}
		eligible = &value
	}
	items, err := h.matrixIntelligenceService.ListInsights(c.Request.Context(), workspaceID, matrixintelligence.InsightFilter{InsightType: matrixintelligence.WatchType(strings.TrimSpace(c.Query("insightType"))), Eligible: eligible, Limit: limit})
	if err != nil {
		writeMatrixIntelligenceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) matrixIntelligenceAccess(c *gin.Context, mutate bool) (string, string, bool) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return "", "", false
	}
	userID := middleware.CurrentUserID(c)
	role := h.workspaceRole(workspaceID, userID)
	allowed := mediaaccountops.CanRead(role)
	if mutate {
		allowed = mediaaccountops.CanMutate(role)
	}
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{"code": "matrix_intelligence_forbidden", "error": "workspace role cannot perform this intelligence operation"})
		return "", "", false
	}
	return workspaceID, userID, true
}

func matrixIntelligenceLimit(c *gin.Context) (int, bool) {
	raw := strings.TrimSpace(c.Query("limit"))
	if raw == "" {
		return matrixintelligence.DefaultLimit, true
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 || value > matrixintelligence.MaxLimit {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_intelligence_input_invalid", "error": "limit must be between 1 and 200"})
		return 0, false
	}
	return value, true
}

func optionalRFC3339(c *gin.Context, key string) (*time.Time, bool) {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return nil, true
	}
	value, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_intelligence_input_invalid", "error": key + " must be RFC3339"})
		return nil, false
	}
	value = value.UTC()
	return &value, true
}

func writeMatrixIntelligenceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, matrixintelligence.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_intelligence_input_invalid", "error": err.Error()})
	case errors.Is(err, matrixintelligence.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"code": "matrix_intelligence_not_found", "error": err.Error()})
	case errors.Is(err, matrixintelligence.ErrIdempotencyConflict):
		c.JSON(http.StatusConflict, gin.H{"code": "matrix_intelligence_idempotency_conflict", "error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"code": "matrix_intelligence_failed", "error": "matrix intelligence operation failed"})
	}
}
