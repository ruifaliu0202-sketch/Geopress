package handler

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"geopress/backend/internal/database"
	"geopress/backend/internal/http/middleware"
	"geopress/backend/internal/model"
	"geopress/backend/internal/service"

	"github.com/gin-gonic/gin"
)

type createVariantPublishBatchRequest struct {
	Targets []model.VariantPublishBatchTarget `json:"targets"`
}

type createVariantPublishBatchResponse struct {
	BatchID          string                             `json:"batchId"`
	Outcomes         []model.VariantPublishBatchOutcome `json:"outcomes"`
	IdempotentReplay bool                               `json:"idempotentReplay"`
}

func (h *WorkspaceHandler) CreateVariantPublishBatch(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idempotencyKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key header is required"})
		return
	}
	if len(idempotencyKey) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key header is too long"})
		return
	}
	var req createVariantPublishBatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	for index := range req.Targets {
		req.Targets[index] = service.NormalizeVariantPublishBatchTarget(req.Targets[index])
	}
	requestSnapshot, err := json.Marshal(req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "publish batch request could not be normalized"})
		return
	}
	requestHash := fmt.Sprintf("%x", sha256.Sum256(requestSnapshot))
	h.variantPublishBatchMu.Lock()
	defer h.variantPublishBatchMu.Unlock()

	existing, found, err := h.variantPublishBatchByIdempotency(c.Request.Context(), workspaceID, userID, idempotencyKey)
	if err != nil {
		log.Printf("load variant publish batch: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "publish batch idempotency state could not be loaded"})
		return
	}
	if found {
		h.respondVariantPublishBatchReplay(c, existing, requestHash)
		return
	}

	batchID, err := secureRandomID("vpb")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "publish batch could not be created"})
		return
	}
	commands := make([]service.VariantPublishBatchTargetCommand, 0, len(req.Targets))
	for _, target := range req.Targets {
		scheduleID, scheduleErr := secureRandomID("sch")
		jobID, jobErr := secureRandomID("job")
		if scheduleErr != nil || jobErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "publish batch resources could not be allocated"})
			return
		}
		commands = append(commands, service.VariantPublishBatchTargetCommand{
			VariantPublishBatchTarget: target,
			ScheduleID:                scheduleID,
			JobID:                     jobID,
		})
	}

	h.mu.RLock()
	dependencies := service.VariantPublishBatchDependencies{
		Variants:  append([]model.ContentVariant(nil), h.contentVariants...),
		Contents:  append([]model.Content(nil), h.contents...),
		Platforms: append([]model.MediaPlatform(nil), h.platforms...),
		Accounts:  append([]model.MediaAccount(nil), h.accounts...),
		Schedules: append([]model.PublishSchedule(nil), h.schedules...),
	}
	h.mu.RUnlock()
	dependencies.Accounts, err = h.refreshMediaAccountRiskStates(c.Request.Context(), workspaceID, dependencies.Accounts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "media account risk state could not be loaded"})
		return
	}
	now := time.Now().UTC()
	command := service.VariantPublishBatchCommand{
		ID:              batchID,
		WorkspaceID:     workspaceID,
		UserID:          userID,
		IdempotencyKey:  idempotencyKey,
		RequestHash:     requestHash,
		RequestSnapshot: requestSnapshot,
		Targets:         commands,
		CreatedAt:       now,
	}
	build, err := h.variantPublishBatchService.Build(command, dependencies)
	if err != nil {
		respondVariantPublishBatchServiceError(c, err)
		return
	}

	persisted, replay, conflict, err := h.persistVariantPublishBatch(c.Request.Context(), build)
	for attempt := 0; errors.Is(err, database.ErrVariantPublishScheduleConflict) && attempt < 3; attempt++ {
		dbCtx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		dependencies.Schedules, err = h.db.PublishSchedulesByWorkspace(dbCtx, workspaceID)
		cancel()
		if err != nil {
			break
		}
		build, err = h.variantPublishBatchService.Build(command, dependencies)
		if err != nil {
			break
		}
		persisted, replay, conflict, err = h.persistVariantPublishBatch(c.Request.Context(), build)
	}
	if err != nil {
		log.Printf("persist variant publish batch %s: %v", batchID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "publish batch could not be persisted"})
		return
	}
	if conflict {
		c.JSON(http.StatusConflict, gin.H{"error": "Idempotency-Key was already used with a different request"})
		return
	}
	if replay {
		c.Header("Idempotent-Replayed", "true")
		c.JSON(http.StatusOK, variantPublishBatchResponse(persisted, true))
		return
	}
	c.JSON(http.StatusCreated, variantPublishBatchResponse(persisted, false))
}

func (h *WorkspaceHandler) variantPublishBatchByIdempotency(ctx context.Context, workspaceID, userID, idempotencyKey string) (model.VariantPublishBatch, bool, error) {
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		return h.db.VariantPublishBatchByIdempotency(dbCtx, workspaceID, userID, idempotencyKey)
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, item := range h.variantPublishBatches {
		if item.WorkspaceID == workspaceID && item.UserID == userID && item.IdempotencyKey == idempotencyKey {
			return item, true, nil
		}
	}
	return model.VariantPublishBatch{}, false, nil
}

func (h *WorkspaceHandler) persistVariantPublishBatch(ctx context.Context, build service.VariantPublishBatchBuild) (model.VariantPublishBatch, bool, bool, error) {
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		persisted, replay, conflict, err := h.db.SaveVariantPublishBatch(dbCtx, build.Batch, build.Schedules, build.Jobs, build.Variants)
		if err != nil || replay || conflict {
			return persisted, replay, conflict, err
		}
		h.applyVariantPublishBatchBuild(build)
		return persisted, false, false, nil
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	for _, existing := range h.variantPublishBatches {
		if existing.WorkspaceID == build.Batch.WorkspaceID && existing.UserID == build.Batch.UserID && existing.IdempotencyKey == build.Batch.IdempotencyKey {
			return existing, existing.RequestHash == build.Batch.RequestHash, existing.RequestHash != build.Batch.RequestHash, nil
		}
	}
	h.variantPublishBatches = append([]model.VariantPublishBatch{build.Batch}, h.variantPublishBatches...)
	h.schedules = append(append([]model.PublishSchedule{}, build.Schedules...), h.schedules...)
	h.jobs = append(append([]model.PublishJob{}, build.Jobs...), h.jobs...)
	applyScheduledVariantUpdates(h.contentVariants, build.Variants)
	return build.Batch, false, false, nil
}

func (h *WorkspaceHandler) applyVariantPublishBatchBuild(build service.VariantPublishBatchBuild) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.variantPublishBatches = append([]model.VariantPublishBatch{build.Batch}, h.variantPublishBatches...)
	h.schedules = append(append([]model.PublishSchedule{}, build.Schedules...), h.schedules...)
	h.jobs = append(append([]model.PublishJob{}, build.Jobs...), h.jobs...)
	applyScheduledVariantUpdates(h.contentVariants, build.Variants)
}

func applyScheduledVariantUpdates(items []model.ContentVariant, updates []model.ContentVariant) {
	for _, update := range updates {
		for index := range items {
			if items[index].WorkspaceID == update.WorkspaceID && items[index].ID == update.ID {
				items[index].Status = update.Status
				items[index].UpdatedAt = update.UpdatedAt
				break
			}
		}
	}
}

func (h *WorkspaceHandler) publishContentForJobLocked(workspaceID string, job model.PublishJob) (model.Content, model.ContentVariant, bool) {
	master, found := h.contentByID(workspaceID, job.ContentID)
	if !found {
		return model.Content{}, model.ContentVariant{}, false
	}
	if job.ContentVariantID == "" {
		return master, model.ContentVariant{}, true
	}
	variant, found := contentVariantByID(h.contentVariants, workspaceID, job.ContentVariantID)
	if !found || variant.MasterContentID != master.ID {
		return model.Content{}, model.ContentVariant{}, false
	}
	master.Title = variant.Title
	master.Summary = variant.Summary
	master.Body = variant.Body
	master.Keywords = append([]string(nil), variant.Keywords...)
	master.AttributionMetadata = mergeAnyMaps(master.AttributionMetadata, map[string]any{
		"contentVariantId": variant.ID,
		"publishFormatId":  variant.PublishFormatID,
	})
	return master, variant, true
}

func (h *WorkspaceHandler) updateContentVariantStatusLocked(workspaceID, variantID string, status model.ContentVariantStatus) (model.ContentVariant, bool) {
	if variantID == "" {
		return model.ContentVariant{}, false
	}
	for index := range h.contentVariants {
		if h.contentVariants[index].WorkspaceID == workspaceID && h.contentVariants[index].ID == variantID {
			h.contentVariants[index].Status = status
			h.contentVariants[index].UpdatedAt = time.Now().UTC()
			return h.contentVariants[index], true
		}
	}
	return model.ContentVariant{}, false
}

func (h *WorkspaceHandler) respondVariantPublishBatchReplay(c *gin.Context, existing model.VariantPublishBatch, requestHash string) {
	if existing.RequestHash != requestHash {
		c.JSON(http.StatusConflict, gin.H{"error": "Idempotency-Key was already used with a different request"})
		return
	}
	c.Header("Idempotent-Replayed", "true")
	c.JSON(http.StatusOK, variantPublishBatchResponse(existing, true))
}

func variantPublishBatchResponse(batch model.VariantPublishBatch, replay bool) createVariantPublishBatchResponse {
	outcomes := batch.Outcomes
	if outcomes == nil {
		outcomes = []model.VariantPublishBatchOutcome{}
	}
	return createVariantPublishBatchResponse{BatchID: batch.ID, Outcomes: outcomes, IdempotentReplay: replay}
}

func respondVariantPublishBatchServiceError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	switch service.Code(err) {
	case service.ErrorCodeValidation:
		status = http.StatusBadRequest
	case service.ErrorCodeNotFound:
		status = http.StatusNotFound
	case service.ErrorCodeForbidden:
		status = http.StatusForbidden
	case service.ErrorCodeConflict:
		status = http.StatusConflict
	}
	c.JSON(status, gin.H{"error": service.SafeMessage(err)})
}
