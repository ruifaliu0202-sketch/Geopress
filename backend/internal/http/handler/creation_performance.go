package handler

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"geopress/backend/internal/model"
	"geopress/backend/internal/service"

	"github.com/gin-gonic/gin"
)

func (h *WorkspaceHandler) GetCreationPerformance(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	query, err := parseCreationPerformanceQuery(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if query.VariantID != "" {
		h.mu.RLock()
		variantExists := false
		for _, item := range h.contentVariants {
			if item.WorkspaceID == workspaceID && item.ID == query.VariantID {
				variantExists = true
				break
			}
		}
		h.mu.RUnlock()
		if !variantExists {
			c.JSON(http.StatusNotFound, gin.H{"error": "content variant not found"})
			return
		}
	}

	now := time.Now().UTC()
	performanceService := service.CreationPerformanceService{}
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		evidence, queryErr := h.db.CreationPerformanceEvidence(dbCtx, workspaceID, query)
		if queryErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "creation performance lookup failed"})
			return
		}
		c.JSON(http.StatusOK, performanceService.Build(query, evidence, now))
		return
	}

	h.mu.RLock()
	snapshot := service.CreationPerformanceSnapshot{
		Jobs:        append([]model.PublishJob(nil), h.jobs...),
		Results:     append([]model.PublishResultRecord(nil), h.publishResults...),
		Metrics:     append([]model.ContentMetric(nil), h.contentMetrics...),
		Variants:    append([]model.ContentVariant(nil), h.contentVariants...),
		Generations: append([]model.GenerationRequest(nil), h.generations...),
		Accounts:    append([]model.MediaAccount(nil), h.accounts...),
		Platforms:   append([]model.MediaPlatform(nil), h.platforms...),
	}
	h.mu.RUnlock()
	evidence := performanceService.EvidenceFromSnapshot(workspaceID, query, snapshot)
	c.JSON(http.StatusOK, performanceService.Build(query, evidence, now))
}

func parseCreationPerformanceQuery(c *gin.Context) (model.CreationPerformanceQuery, error) {
	now := time.Now().UTC()
	query := model.CreationPerformanceQuery{
		VariantID: strings.TrimSpace(c.Query("variantId")),
		To:        now,
	}
	var err error
	if rawTo := strings.TrimSpace(c.Query("to")); rawTo != "" {
		query.To, err = parseCreationPerformanceBoundary(rawTo, true)
		if err != nil {
			return model.CreationPerformanceQuery{}, fmt.Errorf("invalid to: use RFC3339 or YYYY-MM-DD")
		}
	}
	query.From = query.To.AddDate(0, 0, -model.CreationPerformanceDefaultWindowDays)
	if rawFrom := strings.TrimSpace(c.Query("from")); rawFrom != "" {
		query.From, err = parseCreationPerformanceBoundary(rawFrom, false)
		if err != nil {
			return model.CreationPerformanceQuery{}, fmt.Errorf("invalid from: use RFC3339 or YYYY-MM-DD")
		}
	}
	if query.From.After(query.To) {
		return model.CreationPerformanceQuery{}, fmt.Errorf("from must be before or equal to to")
	}
	if query.To.Sub(query.From) > model.CreationPerformanceMaximumWindowDays*24*time.Hour {
		return model.CreationPerformanceQuery{}, fmt.Errorf("creation performance window cannot exceed %d days", model.CreationPerformanceMaximumWindowDays)
	}
	return query, nil
}

func parseCreationPerformanceBoundary(value string, endOfDay bool) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.UTC(), nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, err
	}
	if endOfDay {
		return parsed.Add(24*time.Hour - time.Nanosecond), nil
	}
	return parsed, nil
}
