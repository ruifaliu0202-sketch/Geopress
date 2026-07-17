package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"geopress/backend/internal/model"
	"geopress/backend/internal/service"

	"github.com/gin-gonic/gin"
)

// ListMediaAccountPublishWorkload exposes the matrix's account-scoped publish
// read model. Mutations remain on the canonical publish-job endpoints.
func (h *WorkspaceHandler) ListMediaAccountPublishWorkload(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	accountID := strings.TrimSpace(c.Param("accountId"))
	if accountID == "" {
		accountID = strings.TrimSpace(c.Query("accountId"))
	}
	status := strings.TrimSpace(c.Query("status"))
	if !service.ValidatePublishWorkloadStatus(status) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status is invalid"})
		return
	}
	limit := service.DefaultPublishWorkloadLimit
	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be a positive integer"})
			return
		}
		limit = parsed
	}

	h.mu.RLock()
	if accountID != "" {
		if _, found := h.mediaAccountByID(workspaceID, accountID); !found {
			h.mu.RUnlock()
			c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
			return
		}
	}
	input := service.PublishWorkloadInput{
		Jobs:      append([]model.PublishJob(nil), h.jobs...),
		Schedules: append([]model.PublishSchedule(nil), h.schedules...),
		Contents:  append([]model.Content(nil), h.contents...),
		Variants:  append([]model.ContentVariant(nil), h.contentVariants...),
		Results:   append([]model.PublishResultRecord(nil), h.publishResults...),
		Runs:      append([]model.PublishJobRun(nil), h.publishJobRuns...),
	}
	h.mu.RUnlock()
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		results, runs, err := h.db.LoadMediaPublishWorkloadAssociations(dbCtx, workspaceID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "publish workload associations could not be loaded"})
			return
		}
		input.Results = results
		input.Runs = runs
	}

	page, err := service.BuildMediaAccountPublishWorkload(input, service.PublishWorkloadQuery{
		WorkspaceID: workspaceID,
		AccountID:   accountID,
		Status:      status,
		Limit:       limit,
		Cursor:      strings.TrimSpace(c.Query("cursor")),
	})
	if err != nil {
		if errors.Is(err, service.ErrPublishWorkloadCursor) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "cursor is invalid or does not match filters"})
			return
		}
		if strings.Contains(err.Error(), "limit must not exceed") {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, page)
}
