package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"geopress/backend/internal/database"
	"geopress/backend/internal/http/middleware"
	"geopress/backend/internal/mediaaccountops"
	"geopress/backend/internal/mediametrics"
	"geopress/backend/internal/model"

	"github.com/gin-gonic/gin"
)

type createMediaAccountSyncJobRequest struct {
	SyncType       string         `json:"syncType"`
	IdempotencyKey string         `json:"idempotencyKey"`
	RequestPayload map[string]any `json:"requestPayload"`
}

type metricHistoryResponse[T any] struct {
	Items                 []T                   `json:"items"`
	PageInfo              mediametrics.PageInfo `json:"pageInfo"`
	Window                mediametrics.Window   `json:"window"`
	EvaluatedAt           time.Time             `json:"evaluatedAt"`
	LatestFreshnessStatus string                `json:"latestFreshnessStatus"`
}

func (h *WorkspaceHandler) ListMediaAccountMatrix(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}

	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		items, err := h.db.ListMediaAccountMatrix(dbCtx, workspaceID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "media account matrix lookup failed"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
		return
	}

	h.mu.RLock()
	items := h.mediaAccountMatrixSnapshotLocked(workspaceID)
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) GetMediaAccountMatrixItem(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	accountID := strings.TrimSpace(c.Param("accountId"))
	if accountID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "account id is required"})
		return
	}

	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		item, found, err := h.db.GetMediaAccountMatrixItem(dbCtx, workspaceID, accountID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "media account matrix lookup failed"})
			return
		}
		if !found {
			c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
			return
		}
		c.JSON(http.StatusOK, item)
		return
	}

	h.mu.RLock()
	items := h.mediaAccountMatrixSnapshotLocked(workspaceID)
	h.mu.RUnlock()
	for _, item := range items {
		if item.Account.ID == accountID {
			c.JSON(http.StatusOK, item)
			return
		}
	}
	c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
}

func (h *WorkspaceHandler) ListMediaAccountMetricSnapshots(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	accountID := strings.TrimSpace(c.Param("accountId"))
	if accountID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "account id is required"})
		return
	}
	evaluatedAt := time.Now().UTC()
	query, err := mediametrics.ParseSnapshotQuery(c.Request.URL.Query(), accountID, evaluatedAt)
	if err != nil {
		writeMetricQueryError(c, err)
		return
	}

	h.mu.RLock()
	_, accountOK := h.mediaAccountByID(workspaceID, accountID)
	memoryItems := append([]model.MediaAccountMetricSnapshot{}, h.mediaAccountMetricSnapshots...)
	h.mu.RUnlock()
	if !accountOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}

	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		page, err := h.db.QueryMediaAccountMetricSnapshotHistory(dbCtx, workspaceID, query)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "media account metric lookup failed"})
			return
		}
		writeSnapshotHistoryResponse(c, query, page.Items, page.HasMore, page.LatestCapturedAt, evaluatedAt)
		return
	}
	page := mediametrics.PaginateSnapshots(memoryItems, workspaceID, query)
	writeSnapshotHistoryResponse(c, query, page.Items, page.HasMore, page.LatestCapturedAt, evaluatedAt)
}

func (h *WorkspaceHandler) ListContentMetrics(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	evaluatedAt := time.Now().UTC()
	query, err := mediametrics.ParseContentQuery(c.Request.URL.Query(), evaluatedAt)
	if err != nil {
		writeMetricQueryError(c, err)
		return
	}

	h.mu.RLock()
	if query.MediaAccountID != "" && !hasMediaAccount(h.accounts, workspaceID, query.MediaAccountID) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	if query.ContentID != "" && !hasContent(h.contents, workspaceID, query.ContentID) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "content not found"})
		return
	}
	if query.PlatformID != "" && !hasMediaPlatformID(h.platforms, query.PlatformID) {
		h.mu.RUnlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "media platform not found"})
		return
	}
	memoryItems := append([]model.ContentMetric{}, h.contentMetrics...)
	h.mu.RUnlock()

	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		page, err := h.db.QueryContentMetricHistory(dbCtx, workspaceID, query)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "content metric lookup failed"})
			return
		}
		writeContentHistoryResponse(c, query, page.Items, page.HasMore, page.LatestCapturedAt, evaluatedAt)
		return
	}
	page := mediametrics.PaginateContent(memoryItems, workspaceID, query)
	writeContentHistoryResponse(c, query, page.Items, page.HasMore, page.LatestCapturedAt, evaluatedAt)
}

func (h *WorkspaceHandler) CreateMediaAccountSyncJob(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	if !mediaaccountops.CanBulkAction(h.workspaceRole(workspaceID, middleware.CurrentUserID(c)), mediaaccountops.ActionRequestSync) {
		c.JSON(http.StatusForbidden, gin.H{"error": "workspace role cannot request media account sync"})
		return
	}
	accountID := strings.TrimSpace(c.Param("accountId"))
	if accountID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "account id is required"})
		return
	}

	var req createMediaAccountSyncJobRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	syncType := strings.TrimSpace(req.SyncType)
	if syncType == "" {
		syncType = "metrics"
	}
	if !validMediaAccountSyncType(syncType) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "syncType is invalid"})
		return
	}

	now := time.Now().UTC()
	jobID := fmt.Sprintf("masj_%d", now.UnixNano())
	h.mu.RLock()
	account, accountOK := h.mediaAccountByID(workspaceID, accountID)
	platform, platformOK := h.mediaPlatformByID(account.PlatformID)
	h.mu.RUnlock()
	if !accountOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "media account not found"})
		return
	}
	if !platformOK || !platform.Enabled {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media platform is not enabled"})
		return
	}

	idempotencyKey := strings.TrimSpace(req.IdempotencyKey)
	if idempotencyKey == "" {
		// 缺省键只标识本次请求；只有客户端显式提供相同键时才触发幂等复用。
		idempotencyKey = "request:" + jobID
	}
	payload := mergeAnyMaps(nonNilMap(req.RequestPayload), map[string]any{
		"requestedVia": "tenant_api",
		"platformType": platform.Type,
	})
	if syncType == "content_metrics" && strings.TrimSpace(stringFromAny(payload["publishJobId"])) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "content_metrics requires publishJobId"})
		return
	}
	requestHash := database.MediaAccountSyncRequestHash(syncType, payload)
	job := model.MediaAccountSyncJob{
		ID:                jobID,
		WorkspaceID:       workspaceID,
		MediaAccountID:    account.ID,
		PlatformID:        account.PlatformID,
		RequestedByUserID: middleware.CurrentUserID(c),
		SyncType:          syncType,
		Status:            "queued",
		RequestedAt:       now,
		IdempotencyKey:    idempotencyKey,
		RequestPayload:    payload,
		RequestHash:       requestHash,
		ResultSummary: map[string]any{
			"message": "sync job queued",
		},
		MaxAttempts:    database.DefaultMediaAccountSyncMaxAttempts,
		NextAttemptAt:  &now,
		AttemptHistory: []model.MediaAccountSyncAttempt{},
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		result, err := h.db.EnqueueMediaAccountSyncJob(dbCtx, job)
		if err != nil {
			if errors.Is(err, database.ErrMediaAccountSyncJobConflict) {
				c.JSON(http.StatusConflict, gin.H{"error": "idempotency key is already bound to a different sync request"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "media account sync job was not persisted"})
			return
		}
		c.JSON(http.StatusAccepted, result.Job)
		return
	}

	h.mu.Lock()
	for _, existing := range h.mediaAccountSyncJobs {
		if existing.WorkspaceID != workspaceID || existing.MediaAccountID != account.ID || existing.IdempotencyKey != idempotencyKey {
			continue
		}
		if existing.RequestHash != requestHash {
			h.mu.Unlock()
			c.JSON(http.StatusConflict, gin.H{"error": "idempotency key is already bound to a different sync request"})
			return
		}
		h.mu.Unlock()
		c.JSON(http.StatusAccepted, existing)
		return
	}
	h.mediaAccountSyncJobs = append(h.mediaAccountSyncJobs, job)
	h.updateAccountSyncStateLocked(workspaceID, account.ID, job)
	h.mu.Unlock()
	c.JSON(http.StatusAccepted, job)
}

func (h *WorkspaceHandler) mediaAccountMatrixSnapshotLocked(workspaceID string) []model.MediaAccountMatrixItem {
	accounts := filterByWorkspace(h.accounts, workspaceID, func(item model.MediaAccount) string { return item.WorkspaceID })
	items := make([]model.MediaAccountMatrixItem, 0, len(accounts))
	for _, account := range accounts {
		platform, _ := h.mediaPlatformByID(account.PlatformID)
		freshness := accountSnapshotFreshness(account)
		items = append(items, model.MediaAccountMatrixItem{
			Account:            account,
			Platform:           platform,
			ContentMetricCount: 0,
			DataFreshness:      freshness,
			Warnings:           mediaAccountMatrixWarnings(account, platform, freshness),
		})
	}
	return items
}

func (h *WorkspaceHandler) updateAccountSyncStateLocked(workspaceID string, accountID string, job model.MediaAccountSyncJob) {
	for index := range h.accounts {
		account := &h.accounts[index]
		if account.WorkspaceID != workspaceID || account.ID != accountID {
			continue
		}
		account.LastSyncJobID = job.ID
		account.LastSyncStatus = job.Status
		account.LastSyncMessage = job.ErrorMessage
		if account.LastSyncMessage == "" {
			account.LastSyncMessage = "sync job queued"
		}
		return
	}
}

func writeMetricQueryError(c *gin.Context, err error) {
	var queryErr *mediametrics.QueryError
	if errors.As(err, &queryErr) {
		c.JSON(http.StatusBadRequest, gin.H{"error": queryErr.Message, "code": queryErr.Code, "field": queryErr.Field})
		return
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": "metric history query is invalid", "code": "invalid_query"})
}

func writeSnapshotHistoryResponse(c *gin.Context, query mediametrics.SnapshotQuery, items []model.MediaAccountMetricSnapshot, hasMore bool, latest *time.Time, evaluatedAt time.Time) {
	items = mediametrics.PrepareSnapshotPage(items)
	c.JSON(http.StatusOK, metricHistoryResponse[model.MediaAccountMetricSnapshot]{
		Items:    items,
		PageInfo: mediametrics.PageInfo{Limit: query.Limit, HasMore: hasMore, NextCursor: mediametrics.SnapshotNextCursor(query, items, hasMore)},
		Window:   mediametrics.SnapshotWindow(query), EvaluatedAt: evaluatedAt,
		LatestFreshnessStatus: mediametrics.FreshnessStatus(latest, evaluatedAt),
	})
}

func writeContentHistoryResponse(c *gin.Context, query mediametrics.ContentQuery, items []model.ContentMetric, hasMore bool, latest *time.Time, evaluatedAt time.Time) {
	items = mediametrics.PrepareContentPage(items)
	c.JSON(http.StatusOK, metricHistoryResponse[model.ContentMetric]{
		Items:    items,
		PageInfo: mediametrics.PageInfo{Limit: query.Limit, HasMore: hasMore, NextCursor: mediametrics.ContentNextCursor(query, items, hasMore)},
		Window:   mediametrics.ContentWindow(query), EvaluatedAt: evaluatedAt,
		LatestFreshnessStatus: mediametrics.FreshnessStatus(latest, evaluatedAt),
	})
}

func hasMediaPlatformID(platforms []model.MediaPlatform, platformID string) bool {
	for _, platform := range platforms {
		if platform.ID == platformID {
			return true
		}
	}
	return false
}

func validMediaAccountSyncType(value string) bool {
	switch value {
	case "profile", "metrics", "content_metrics", "full":
		return true
	default:
		return false
	}
}

func accountSnapshotFreshness(account model.MediaAccount) string {
	// 数据新鲜度用于运营判断，不代表授权状态；授权问题单独进入 health/warnings。
	if account.LastMetricsSyncedAt == nil {
		return "missing"
	}
	age := time.Since(*account.LastMetricsSyncedAt)
	if age <= 24*time.Hour {
		return "fresh"
	}
	if age <= 72*time.Hour {
		return "stale"
	}
	return "expired"
}

func mediaAccountMatrixWarnings(account model.MediaAccount, platform model.MediaPlatform, freshness string) []string {
	warnings := []string{}
	if platform.ID == "" {
		warnings = append(warnings, "media platform is missing")
	} else if !platform.Enabled {
		warnings = append(warnings, "media platform is disabled")
	}
	if account.Status != "connected" {
		warnings = append(warnings, "media account authorization is not connected")
	}
	if freshness == "missing" {
		warnings = append(warnings, "metrics have not been synced")
	} else if freshness == "expired" {
		warnings = append(warnings, "metrics are older than the freshness window")
	}
	return warnings
}
