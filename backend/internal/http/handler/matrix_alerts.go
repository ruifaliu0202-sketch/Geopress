package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"geopress/backend/internal/http/middleware"
	"geopress/backend/internal/matrixalerts"
	"geopress/backend/internal/mediaaccountops"

	"github.com/gin-gonic/gin"
)

type matrixAlertMutationRequest struct {
	ExpectedVersion int64  `json:"expectedVersion"`
	AssigneeUserID  string `json:"assigneeUserId"`
	Note            string `json:"note"`
}

func (h *WorkspaceHandler) ListMatrixAlerts(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	if !mediaaccountops.CanRead(h.workspaceRole(workspaceID, middleware.CurrentUserID(c))) {
		c.JSON(http.StatusForbidden, gin.H{"error": "workspace role cannot read matrix alerts"})
		return
	}
	filter, err := parseMatrixAlertFilter(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	page, err := h.matrixAlertStore.List(ctx, workspaceID, filter)
	if err != nil {
		if errors.Is(err, matrixalerts.ErrInvalidCursor) {
			c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_alert_cursor_invalid", "error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "matrix alerts could not be loaded"})
		return
	}
	c.JSON(http.StatusOK, page)
}

func (h *WorkspaceHandler) GetMatrixAlert(c *gin.Context) {
	h.withReadableMatrixAlert(c, func(ctx context.Context, workspaceID, alertID string) {
		item, err := h.matrixAlertStore.Get(ctx, workspaceID, alertID)
		if errors.Is(err, matrixalerts.ErrAlertNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "matrix alert could not be loaded"})
			return
		}
		c.JSON(http.StatusOK, item)
	})
}

func (h *WorkspaceHandler) ListMatrixAlertEvents(c *gin.Context) {
	h.withReadableMatrixAlert(c, func(ctx context.Context, workspaceID, alertID string) {
		items, err := h.matrixAlertStore.Events(ctx, workspaceID, alertID)
		if errors.Is(err, matrixalerts.ErrAlertNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "matrix alert events could not be loaded"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	})
}

func (h *WorkspaceHandler) AcknowledgeMatrixAlert(c *gin.Context) {
	h.mutateMatrixAlert(c, "acknowledge")
}
func (h *WorkspaceHandler) AssignMatrixAlert(c *gin.Context)  { h.mutateMatrixAlert(c, "assign") }
func (h *WorkspaceHandler) ResolveMatrixAlert(c *gin.Context) { h.mutateMatrixAlert(c, "resolve") }

func (h *WorkspaceHandler) mutateMatrixAlert(c *gin.Context, action string) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	if !mediaaccountops.CanMutate(h.workspaceRole(workspaceID, userID)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "only workspace owner or admin can operate matrix alerts"})
		return
	}
	alertID := strings.TrimSpace(c.Param("alertId"))
	var request matrixAlertMutationRequest
	if alertID == "" || c.ShouldBindJSON(&request) != nil || request.ExpectedVersion < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "alert id and expectedVersion are required"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	item, err := h.matrixAlertStore.Mutate(ctx, matrixalerts.Mutation{Action: action, WorkspaceID: workspaceID, AlertID: alertID,
		ActorUserID: userID, AssigneeUserID: strings.TrimSpace(request.AssigneeUserID), ExpectedVersion: request.ExpectedVersion, Note: strings.TrimSpace(request.Note)}, time.Now().UTC())
	if err != nil {
		writeMatrixAlertError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *WorkspaceHandler) withReadableMatrixAlert(c *gin.Context, callback func(context.Context, string, string)) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	if !mediaaccountops.CanRead(h.workspaceRole(workspaceID, middleware.CurrentUserID(c))) {
		c.JSON(http.StatusForbidden, gin.H{"error": "workspace role cannot read matrix alerts"})
		return
	}
	alertID := strings.TrimSpace(c.Param("alertId"))
	if alertID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "alert id is required"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	callback(ctx, workspaceID, alertID)
}

func parseMatrixAlertFilter(c *gin.Context) (matrixalerts.Filter, error) {
	filter := matrixalerts.Filter{Status: matrixalerts.Status(strings.TrimSpace(c.Query("status"))), Severity: matrixalerts.Severity(strings.TrimSpace(c.Query("severity"))),
		RuleType: matrixalerts.RuleType(strings.TrimSpace(c.Query("ruleType"))), MediaAccountID: strings.TrimSpace(c.Query("accountId")), AssigneeUserID: strings.TrimSpace(c.Query("assigneeUserId")), Limit: matrixalerts.DefaultPageLimit, Cursor: strings.TrimSpace(c.Query("cursor"))}
	if filter.Status != "" && filter.Status != matrixalerts.StatusOpen && filter.Status != matrixalerts.StatusAcknowledged && filter.Status != matrixalerts.StatusResolved {
		return filter, errors.New("status is invalid")
	}
	if filter.Severity != "" && filter.Severity != matrixalerts.SeverityInfo && filter.Severity != matrixalerts.SeverityWarning && filter.Severity != matrixalerts.SeverityCritical {
		return filter, errors.New("severity is invalid")
	}
	if filter.RuleType != "" && !validMatrixAlertRule(filter.RuleType) {
		return filter, errors.New("ruleType is invalid")
	}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > matrixalerts.MaxPageLimit {
			return filter, errors.New("limit must be between 1 and 100")
		}
		filter.Limit = limit
	}
	return filter, nil
}

func validMatrixAlertRule(rule matrixalerts.RuleType) bool {
	switch rule {
	case matrixalerts.RuleAuthorizationExpired, matrixalerts.RuleHealthChanged, matrixalerts.RuleMetricsStale,
		matrixalerts.RuleSyncExhausted, matrixalerts.RuleFollowerAnomaly, matrixalerts.RulePublishFailed:
		return true
	default:
		return false
	}
}

func writeMatrixAlertError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, matrixalerts.ErrAlertNotFound):
		c.JSON(http.StatusNotFound, gin.H{"code": "matrix_alert_not_found", "error": err.Error()})
	case errors.Is(err, matrixalerts.ErrVersionConflict):
		c.JSON(http.StatusConflict, gin.H{"code": "matrix_alert_version_conflict", "error": err.Error()})
	case errors.Is(err, matrixalerts.ErrInvalidTransition):
		c.JSON(http.StatusConflict, gin.H{"code": "matrix_alert_transition_invalid", "error": err.Error()})
	case errors.Is(err, matrixalerts.ErrAssigneeNotFound):
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_alert_assignee_invalid", "error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "matrix alert operation failed"})
	}
}
