package handler

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"geopress/backend/internal/http/middleware"
	"geopress/backend/internal/matrixcommercial"
	"geopress/backend/internal/mediaaccountops"
	"geopress/backend/internal/model"

	"github.com/gin-gonic/gin"
)

type commercialImportRequest struct {
	Events []matrixcommercial.EventInput `json:"events"`
}

type commercialReversalRequest struct {
	AmountMinor    int64   `json:"amountMinor"`
	Reason         string  `json:"reason"`
	FactConfidence float64 `json:"factConfidence"`
}

func (h *WorkspaceHandler) ListMatrixCommercialEvents(c *gin.Context) {
	workspaceID, _, ok := h.matrixCommercialAccess(c, false)
	if !ok {
		return
	}
	query, err := parseCommercialQuery(c, workspaceID, 100)
	if err != nil {
		writeCommercialError(c, err)
		return
	}
	items, err := h.currentMatrixCommercialStore().List(c.Request.Context(), query)
	if err != nil {
		writeCommercialError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) GetMatrixCommercialSummary(c *gin.Context) {
	workspaceID, _, ok := h.matrixCommercialAccess(c, false)
	if !ok {
		return
	}
	query, err := parseCommercialQuery(c, workspaceID, -1)
	if err != nil {
		writeCommercialError(c, err)
		return
	}
	result, err := matrixcommercial.NewService(h.currentMatrixCommercialStore()).Summary(c.Request.Context(), query)
	if err != nil {
		writeCommercialError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *WorkspaceHandler) ListMatrixCreatorCommercialEvidence(c *gin.Context) {
	workspaceID, _, ok := h.matrixCommercialAccess(c, false)
	if !ok {
		return
	}
	items, err := h.currentMatrixCommercialStore().CreatorEvidence(c.Request.Context(), workspaceID, strings.TrimSpace(c.Query("orderId")))
	if err != nil {
		writeCommercialError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) CreateMatrixCommercialEvent(c *gin.Context) {
	workspaceID, userID, ok := h.matrixCommercialAccess(c, true)
	if !ok {
		return
	}
	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	var input matrixcommercial.EventInput
	if idempotencyKey == "" || c.ShouldBindJSON(&input) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_commercial_command_invalid", "error": "Idempotency-Key and a valid event are required"})
		return
	}
	applyCommercialInputDefaults(&input, time.Now().UTC())
	items, replayed, err := matrixcommercial.NewService(h.currentMatrixCommercialStore()).Create(c.Request.Context(), matrixcommercial.CreateCommand{
		WorkspaceID: workspaceID, UserID: userID, IdempotencyKey: idempotencyKey, CommandType: "operator_event", SourceType: "operator", Events: []matrixcommercial.EventInput{input},
	})
	writeCommercialCommandResult(c, items, replayed, err)
}

func (h *WorkspaceHandler) ImportMatrixCommercialEvents(c *gin.Context) {
	workspaceID, userID, ok := h.matrixCommercialAccess(c, true)
	if !ok {
		return
	}
	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	var request commercialImportRequest
	if idempotencyKey == "" || c.ShouldBindJSON(&request) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_commercial_command_invalid", "error": "Idempotency-Key and valid import events are required"})
		return
	}
	now := time.Now().UTC()
	for index := range request.Events {
		applyCommercialInputDefaults(&request.Events[index], now)
	}
	items, replayed, err := matrixcommercial.NewService(h.currentMatrixCommercialStore()).Create(c.Request.Context(), matrixcommercial.CreateCommand{
		WorkspaceID: workspaceID, UserID: userID, IdempotencyKey: idempotencyKey, CommandType: "import", SourceType: "import", Events: request.Events,
	})
	writeCommercialCommandResult(c, items, replayed, err)
}

func (h *WorkspaceHandler) ReverseMatrixCommercialEvent(c *gin.Context) {
	workspaceID, userID, ok := h.matrixCommercialAccess(c, true)
	if !ok {
		return
	}
	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	var request commercialReversalRequest
	if idempotencyKey == "" || c.ShouldBindJSON(&request) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_commercial_command_invalid", "error": "Idempotency-Key and a valid reversal are required"})
		return
	}
	items, replayed, err := matrixcommercial.NewService(h.currentMatrixCommercialStore()).Reverse(c.Request.Context(), matrixcommercial.ReverseCommand{
		WorkspaceID: workspaceID, UserID: userID, IdempotencyKey: idempotencyKey, EventID: c.Param("eventId"), AmountMinor: request.AmountMinor,
		Reason: request.Reason, FactConfidence: request.FactConfidence,
	})
	writeCommercialCommandResult(c, items, replayed, err)
}

func applyCommercialInputDefaults(input *matrixcommercial.EventInput, now time.Time) {
	if input.Effect == "" {
		input.Effect = matrixcommercial.EffectIncrease
	}
	if input.OccurredAt.IsZero() {
		input.OccurredAt = now
	}
	if input.FactStatus == "" {
		input.FactStatus = "confirmed"
	}
}

func parseCommercialQuery(c *gin.Context, workspaceID string, limit int) (matrixcommercial.Query, error) {
	now := time.Now().UTC()
	from, to := now.AddDate(0, -1, 0), now
	var err error
	if value := strings.TrimSpace(c.Query("from")); value != "" {
		from, err = time.Parse(time.RFC3339, value)
		if err != nil {
			return matrixcommercial.Query{}, matrixcommercial.ErrInvalidCommand
		}
	}
	if value := strings.TrimSpace(c.Query("to")); value != "" {
		to, err = time.Parse(time.RFC3339, value)
		if err != nil {
			return matrixcommercial.Query{}, matrixcommercial.ErrInvalidCommand
		}
	}
	if from.After(to) || to.Sub(from) > 366*24*time.Hour {
		return matrixcommercial.Query{}, matrixcommercial.ErrInvalidCommand
	}
	currency := strings.ToUpper(strings.TrimSpace(c.Query("currency")))
	if currency != "" && len(currency) != 3 {
		return matrixcommercial.Query{}, matrixcommercial.ErrInvalidCommand
	}
	recognition := matrixcommercial.Recognition(strings.TrimSpace(c.Query("recognition")))
	if recognition != "" && recognition != matrixcommercial.RecognitionPlanned && recognition != matrixcommercial.RecognitionAccrued && recognition != matrixcommercial.RecognitionRealized && recognition != matrixcommercial.RecognitionProxy {
		return matrixcommercial.Query{}, matrixcommercial.ErrInvalidCommand
	}
	targetFilters := 0
	for _, value := range []string{c.Query("campaignId"), c.Query("accountId"), c.Query("contentId"), c.Query("creatorOrderId")} {
		if strings.TrimSpace(value) != "" {
			targetFilters++
		}
	}
	if targetFilters > 1 {
		return matrixcommercial.Query{}, matrixcommercial.ErrInvalidCommand
	}
	return matrixcommercial.Query{WorkspaceID: workspaceID, From: from.UTC(), To: to.UTC(), Currency: currency,
		Category: strings.TrimSpace(c.Query("category")), Recognition: recognition, CampaignID: strings.TrimSpace(c.Query("campaignId")),
		MediaAccountID: strings.TrimSpace(c.Query("accountId")), ContentID: strings.TrimSpace(c.Query("contentId")),
		CreatorOrderID: strings.TrimSpace(c.Query("creatorOrderId")), Limit: limit}, nil
}

func (h *WorkspaceHandler) matrixCommercialAccess(c *gin.Context, mutate bool) (string, string, bool) {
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
		c.JSON(http.StatusForbidden, gin.H{"code": "matrix_commercial_forbidden", "error": "workspace role cannot perform this commercial operation"})
		return "", "", false
	}
	return workspaceID, userID, true
}

func (h *WorkspaceHandler) currentMatrixCommercialStore() matrixcommercial.Store {
	if memory, ok := h.matrixCommercialStore.(*matrixcommercial.MemoryStore); ok {
		memory.SetInput(h.matrixCommercialInput())
	}
	return h.matrixCommercialStore
}

func (h *WorkspaceHandler) matrixCommercialInput() matrixcommercial.ReferenceInput {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return matrixcommercial.ReferenceInput{Campaigns: append([]model.Campaign(nil), h.campaigns...), Accounts: append([]model.MediaAccount(nil), h.accounts...),
		Contents: append([]model.Content(nil), h.contents...), PublishJobs: append([]model.PublishJob(nil), h.jobs...), PublishResults: append([]model.PublishResultRecord(nil), h.publishResults...),
		CreatorOrders: append([]model.CreatorOrder(nil), h.creatorOrders...), CreatorDeliverables: append([]model.CreatorDeliverable(nil), h.creatorDeliverables...),
		CreatorSettlements: append([]model.CreatorSettlement(nil), h.creatorSettlements...), CreatorEvidence: append([]model.CreatorComplianceEvidence(nil), h.creatorComplianceEvidence...)}
}

func writeCommercialCommandResult(c *gin.Context, items []matrixcommercial.Event, replayed bool, err error) {
	if err != nil {
		writeCommercialError(c, err)
		return
	}
	if replayed {
		c.Header("Idempotent-Replayed", "true")
		c.JSON(http.StatusOK, gin.H{"items": items})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"items": items})
}

func writeCommercialError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, matrixcommercial.ErrInvalidCommand):
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_commercial_command_invalid", "error": err.Error()})
	case errors.Is(err, matrixcommercial.ErrEventNotFound), errors.Is(err, matrixcommercial.ErrReferenceNotFound):
		c.JSON(http.StatusNotFound, gin.H{"code": "matrix_commercial_evidence_not_found", "error": err.Error()})
	case errors.Is(err, matrixcommercial.ErrIdempotencyConflict), errors.Is(err, matrixcommercial.ErrCorrectionExceeded):
		c.JSON(http.StatusConflict, gin.H{"code": "matrix_commercial_conflict", "error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"code": "matrix_commercial_failed", "error": "commercial operation failed"})
	}
}
