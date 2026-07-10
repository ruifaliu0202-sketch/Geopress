package handler

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/database"
	"geopress/backend/internal/http/middleware"
	"geopress/backend/internal/model"
	"geopress/backend/internal/service"

	"github.com/gin-gonic/gin"
)

type generateContentVariantsRequest struct {
	Targets []service.ContentVariantGenerationTarget `json:"targets"`
}

type contentVariantGenerationOutcome struct {
	Target  service.ContentVariantGenerationTarget `json:"target"`
	Status  string                                 `json:"status"`
	Variant *model.ContentVariant                  `json:"variant,omitempty"`
	Error   string                                 `json:"error,omitempty"`
}

type contentVariantGenerationResponse struct {
	MasterContentID string                            `json:"masterContentId"`
	Outcomes        []contentVariantGenerationOutcome `json:"outcomes"`
}

func (h *WorkspaceHandler) GenerateContentVariants(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	var req generateContentVariantsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	command := service.ContentVariantGenerationCommand{
		WorkspaceID:     workspaceID,
		UserID:          middleware.CurrentUserID(c),
		MasterContentID: strings.TrimSpace(c.Param("contentId")),
		Targets:         req.Targets,
	}
	dependencies := h.contentVariantGenerationDependencies(command)
	resolutions, err := h.variantGenerationService.ResolveTargets(command, dependencies)
	if err != nil {
		respondContentVariantServiceError(c, err)
		return
	}

	outcomes := make([]contentVariantGenerationOutcome, 0, len(resolutions))
	provider := h.generationProvider()
	for _, resolution := range resolutions {
		outcome := contentVariantGenerationOutcome{Target: resolution.Target}
		if resolution.Error != nil {
			outcome.Status = "failed"
			outcome.Error = service.SafeMessage(resolution.Error)
			outcomes = append(outcomes, outcome)
			continue
		}
		if resolution.ExistingVariant != nil {
			outcome.Status = "reused"
			outcome.Variant = resolution.ExistingVariant
			outcomes = append(outcomes, outcome)
			continue
		}

		aiRequest, buildErr := h.variantGenerationService.BuildAIRequest(command, dependencies, resolution)
		if buildErr != nil {
			outcome.Status = "failed"
			outcome.Error = service.SafeMessage(buildErr)
			outcomes = append(outcomes, outcome)
			continue
		}
		generated, generateErr := provider.Generate(c.Request.Context(), aiRequest)
		if generateErr != nil {
			log.Printf("generate content variant for %s/%s: %v", resolution.Target.PlatformID, resolution.Target.PublishFormatID, generateErr)
			outcome.Status = "failed"
			outcome.Error = "channel variant generation failed"
			outcomes = append(outcomes, outcome)
			continue
		}
		generationID, generationIDErr := secureRandomID("gen")
		variantID, variantIDErr := secureRandomID("ctv")
		if generationIDErr != nil || variantIDErr != nil {
			outcome.Status = "failed"
			outcome.Error = "channel variant identifiers could not be created"
			outcomes = append(outcomes, outcome)
			continue
		}
		now := time.Now().UTC()
		records, recordsErr := h.variantGenerationService.BuildRecords(command, dependencies, resolution, generationID, variantID, generated, now)
		if recordsErr != nil {
			outcome.Status = "failed"
			outcome.Error = service.SafeMessage(recordsErr)
			outcomes = append(outcomes, outcome)
			continue
		}
		variant, persistStatus, persistErr := h.persistGeneratedContentVariant(c.Request.Context(), records, generated, now)
		if persistErr != nil {
			log.Printf("persist generated content variant %s: %v", records.Variant.ID, persistErr)
			outcome.Status = "failed"
			outcome.Error = "channel variant was not persisted"
			outcomes = append(outcomes, outcome)
			continue
		}
		outcome.Status = persistStatus
		outcome.Variant = &variant
		outcomes = append(outcomes, outcome)
	}
	c.JSON(http.StatusOK, contentVariantGenerationResponse{MasterContentID: command.MasterContentID, Outcomes: outcomes})
}

func (h *WorkspaceHandler) contentVariantGenerationDependencies(command service.ContentVariantGenerationCommand) service.ContentVariantGenerationDependencies {
	h.mu.RLock()
	defer h.mu.RUnlock()
	workspace, _ := h.workspaceByID(command.WorkspaceID)
	master, _ := h.contentByID(command.WorkspaceID, command.MasterContentID)
	platforms := append([]model.MediaPlatform{}, h.platforms...)
	accounts := filterByWorkspace(h.accounts, command.WorkspaceID, func(item model.MediaAccount) string { return item.WorkspaceID })
	variants := make([]model.ContentVariant, 0)
	for _, item := range h.contentVariants {
		if item.WorkspaceID == command.WorkspaceID && item.MasterContentID == command.MasterContentID {
			variants = append(variants, item)
		}
	}
	var sourceGeneration *model.GenerationRequest
	for _, item := range h.generations {
		if item.WorkspaceID != command.WorkspaceID || item.ContentID != command.MasterContentID || item.Status != "succeeded" {
			continue
		}
		// 渠道变体日志也绑定 master content；归因时必须跳过它们，避免把派生稿链成新的事实源。
		if mode, _ := item.AttributionMetadata["generationMode"].(string); mode == "channel_variant" {
			continue
		}
		if sourceGeneration == nil || item.CreatedAt.After(sourceGeneration.CreatedAt) {
			copy := item
			sourceGeneration = &copy
		}
	}
	return service.ContentVariantGenerationDependencies{
		Workspace:               workspace,
		MasterContent:           master,
		Platforms:               platforms,
		MediaAccounts:           accounts,
		ExistingVariants:        variants,
		SourceGenerationRequest: sourceGeneration,
	}
}

func (h *WorkspaceHandler) persistGeneratedContentVariant(ctx context.Context, records service.ContentVariantGenerationRecords, generated ai.GenerateResponse, now time.Time) (model.ContentVariant, string, error) {
	if h.db == nil || h.db.SQL() == nil {
		h.mu.Lock()
		if existing, found := contentVariantByTarget(h.contentVariants, records.Variant); found {
			h.mu.Unlock()
			return existing, "reused", nil
		}
		h.generations = append([]model.GenerationRequest{records.GenerationRequest}, h.generations...)
		h.contentVariants = append(h.contentVariants, records.Variant)
		h.mu.Unlock()
		if generated.TokenUsage.TotalTokens > 0 {
			h.recordAITokenUsage(context.WithoutCancel(ctx), h.buildAITokenUsageEvent(records.GenerationRequest.ID, records.GenerationRequest.WorkspaceID, records.GenerationRequest.UserID, generated, now))
		}
		return records.Variant, "created", nil
	}

	if err := h.db.SaveGeneratedContentVariant(ctx, records.GenerationRequest, records.Variant); err != nil {
		if !errors.Is(err, database.ErrContentVariantTargetExists) {
			return model.ContentVariant{}, "", err
		}
		existing, found, loadErr := h.db.ContentVariantByTarget(ctx, records.Variant.WorkspaceID, records.Variant.MasterContentID, records.Variant.PlatformID, records.Variant.PublishFormatID, records.Variant.MediaAccountID)
		if loadErr != nil {
			return model.ContentVariant{}, "", loadErr
		}
		if !found {
			return model.ContentVariant{}, "", database.ErrContentVariantTargetExists
		}
		h.mu.Lock()
		if _, snapshotFound := contentVariantByTarget(h.contentVariants, existing); !snapshotFound {
			h.contentVariants = append(h.contentVariants, existing)
		}
		h.mu.Unlock()
		return existing, "reused", nil
	}

	h.mu.Lock()
	h.generations = append([]model.GenerationRequest{records.GenerationRequest}, h.generations...)
	h.contentVariants = append(h.contentVariants, records.Variant)
	h.mu.Unlock()
	if generated.TokenUsage.TotalTokens > 0 {
		h.recordAITokenUsage(context.WithoutCancel(ctx), h.buildAITokenUsageEvent(records.GenerationRequest.ID, records.GenerationRequest.WorkspaceID, records.GenerationRequest.UserID, generated, now))
	}
	return records.Variant, "created", nil
}

func contentVariantByTarget(items []model.ContentVariant, target model.ContentVariant) (model.ContentVariant, bool) {
	for _, item := range items {
		if item.WorkspaceID == target.WorkspaceID && item.MasterContentID == target.MasterContentID && item.PlatformID == target.PlatformID && item.PublishFormatID == target.PublishFormatID && item.MediaAccountID == target.MediaAccountID {
			return item, true
		}
	}
	return model.ContentVariant{}, false
}
