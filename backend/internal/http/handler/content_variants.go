package handler

import (
	"context"
	"errors"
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

type createContentVariantRequest struct {
	PlatformID          string                     `json:"platformId"`
	PublishFormatID     string                     `json:"publishFormatId"`
	MediaAccountID      string                     `json:"mediaAccountId"`
	Title               string                     `json:"title"`
	Summary             string                     `json:"summary"`
	Body                string                     `json:"body"`
	Keywords            []string                   `json:"keywords"`
	Status              model.ContentVariantStatus `json:"status"`
	GenerationRequestID string                     `json:"generationRequestId"`
	GenerationRunID     string                     `json:"generationRunId"`
	Provenance          map[string]any             `json:"provenance"`
}

func (h *WorkspaceHandler) ListContentVariants(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	masterContentID := strings.TrimSpace(c.Param("contentId"))
	h.mu.RLock()
	_, masterFound := h.contentByID(workspaceID, masterContentID)
	items := []model.ContentVariant{}
	if masterFound {
		for _, item := range h.contentVariants {
			if item.WorkspaceID == workspaceID && item.MasterContentID == masterContentID {
				items = append(items, item)
			}
		}
	}
	h.mu.RUnlock()
	if !masterFound {
		c.JSON(http.StatusNotFound, gin.H{"error": "master content not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) GetContentVariant(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	variantID := strings.TrimSpace(c.Param("variantId"))
	h.mu.RLock()
	item, found := contentVariantByID(h.contentVariants, workspaceID, variantID)
	h.mu.RUnlock()
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "content variant not found"})
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *WorkspaceHandler) CreateContentVariant(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	masterContentID := strings.TrimSpace(c.Param("contentId"))
	var req createContentVariantRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	variantID, err := secureRandomID("ctv")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "content variant could not be created"})
		return
	}
	now := time.Now().UTC()
	provenance := nonNilMap(req.Provenance)
	provenance["masterContentId"] = masterContentID
	provenance["platformId"] = strings.TrimSpace(req.PlatformID)
	provenance["publishFormatId"] = strings.TrimSpace(req.PublishFormatID)
	provenance["mediaAccountId"] = strings.TrimSpace(req.MediaAccountID)
	provenance["createdByUserId"] = middleware.CurrentUserID(c)
	command := service.CreateContentVariantCommand{
		ID:                  variantID,
		WorkspaceID:         workspaceID,
		MasterContentID:     masterContentID,
		PlatformID:          req.PlatformID,
		PublishFormatID:     req.PublishFormatID,
		MediaAccountID:      req.MediaAccountID,
		Title:               req.Title,
		Summary:             req.Summary,
		Body:                req.Body,
		Keywords:            req.Keywords,
		Status:              req.Status,
		Source:              contentVariantSource(req.GenerationRequestID, req.GenerationRunID),
		GenerationRequestID: req.GenerationRequestID,
		GenerationRunID:     req.GenerationRunID,
		Provenance:          provenance,
		CreatedAt:           now,
	}
	generationRun, err := h.contentGenerationRunForVariant(c.Request.Context(), workspaceID, strings.TrimSpace(req.GenerationRunID))
	if err != nil {
		log.Printf("load generation run for content variant: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "content variant provenance could not be loaded"})
		return
	}

	if h.db == nil || h.db.SQL() == nil {
		// 内存模式在同一临界区完成依赖读取、重复校验和写入，保持与数据库唯一索引相同的并发语义。
		h.mu.Lock()
		item, buildErr := h.contentVariantService.Build(command, h.contentVariantDependenciesLocked(command, generationRun))
		if buildErr == nil {
			h.contentVariants = append(h.contentVariants, item)
		}
		h.mu.Unlock()
		if buildErr != nil {
			respondContentVariantServiceError(c, buildErr)
			return
		}
		c.JSON(http.StatusCreated, item)
		return
	}

	h.mu.RLock()
	dependencies := h.contentVariantDependenciesLocked(command, generationRun)
	h.mu.RUnlock()
	item, buildErr := h.contentVariantService.Build(command, dependencies)
	if buildErr != nil {
		respondContentVariantServiceError(c, buildErr)
		return
	}
	if err := h.db.SaveContentVariant(c.Request.Context(), item); err != nil {
		if errors.Is(err, database.ErrContentVariantTargetExists) {
			c.JSON(http.StatusConflict, gin.H{"error": "content variant target already exists"})
			return
		}
		log.Printf("save content variant %s: %v", item.ID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "content variant was not persisted"})
		return
	}
	h.mu.Lock()
	h.contentVariants = append(h.contentVariants, item)
	h.mu.Unlock()
	c.JSON(http.StatusCreated, item)
}

func (h *WorkspaceHandler) contentVariantDependenciesLocked(command service.CreateContentVariantCommand, generationRun *model.ContentGenerationRun) service.ContentVariantDependencies {
	master, _ := h.contentByID(command.WorkspaceID, command.MasterContentID)
	platform, _ := h.mediaPlatformByID(command.PlatformID)
	var account *model.MediaAccount
	if accountItem, found := h.mediaAccountByID(command.WorkspaceID, strings.TrimSpace(command.MediaAccountID)); found && command.MediaAccountID != "" {
		account = &accountItem
	}
	var generationRequest *model.GenerationRequest
	for _, item := range h.generations {
		if item.WorkspaceID == command.WorkspaceID && item.ID == strings.TrimSpace(command.GenerationRequestID) && command.GenerationRequestID != "" {
			copy := item
			generationRequest = &copy
			break
		}
	}
	existing := []model.ContentVariant{}
	for _, item := range h.contentVariants {
		if item.WorkspaceID == command.WorkspaceID && item.MasterContentID == command.MasterContentID {
			existing = append(existing, item)
		}
	}
	return service.ContentVariantDependencies{
		MasterContent:     master,
		Platform:          platform,
		MediaAccount:      account,
		GenerationRequest: generationRequest,
		GenerationRun:     generationRun,
		ExistingVariants:  existing,
	}
}

func (h *WorkspaceHandler) contentGenerationRunForVariant(ctx context.Context, workspaceID string, runID string) (*model.ContentGenerationRun, error) {
	if runID == "" {
		return nil, nil
	}
	if h.db != nil && h.db.SQL() != nil {
		item, found, err := h.db.ContentGenerationRunByID(ctx, workspaceID, runID)
		if err != nil || !found {
			return nil, err
		}
		return &item, nil
	}
	h.contentGenerationRunMu.RLock()
	defer h.contentGenerationRunMu.RUnlock()
	state, found := h.contentGenerationRuns[runID]
	if !found || state.workspaceID != workspaceID {
		return nil, nil
	}
	item := model.ContentGenerationRun{
		ID:          runID,
		WorkspaceID: workspaceID,
		UserID:      state.userID,
		Status:      model.ContentGenerationRunStatus(state.response.Status),
		CreatedAt:   state.response.CreatedAt,
		UpdatedAt:   state.response.UpdatedAt,
		FinishedAt:  state.response.FinishedAt,
	}
	if state.response.Content != nil {
		item.ContentID = state.response.Content.ID
	}
	return &item, nil
}

func contentVariantByID(items []model.ContentVariant, workspaceID string, variantID string) (model.ContentVariant, bool) {
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.ID == variantID {
			return item, true
		}
	}
	return model.ContentVariant{}, false
}

func contentVariantSource(generationRequestID string, generationRunID string) string {
	if strings.TrimSpace(generationRequestID) != "" || strings.TrimSpace(generationRunID) != "" {
		return "generated_variant"
	}
	return "manual_variant"
}

func respondContentVariantServiceError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	switch service.Code(err) {
	case service.ErrorCodeValidation:
		status = http.StatusBadRequest
	case service.ErrorCodeNotFound:
		status = http.StatusNotFound
	case service.ErrorCodeConflict:
		status = http.StatusConflict
	case service.ErrorCodeForbidden:
		status = http.StatusForbidden
	}
	c.JSON(status, gin.H{"error": service.SafeMessage(err)})
}
