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
	"geopress/backend/internal/model"

	"github.com/gin-gonic/gin"
)

type mediaAccountProfilePatchRequest struct {
	ParentAccountID   *string `json:"parentAccountId"`
	AccountGroup      *string `json:"accountGroup"`
	OperatingRole     *string `json:"operatingRole"`
	Brand             *string `json:"brand"`
	BusinessLine      *string `json:"businessLine"`
	Region            *string `json:"region"`
	Store             *string `json:"store"`
	ResponsibleUserID *string `json:"responsibleUserId"`
	Version           int64   `json:"version"`
}

func (h *WorkspaceHandler) ListMediaAccountOperationAccounts(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	if !mediaaccountops.CanRead(h.workspaceRole(workspaceID, middleware.CurrentUserID(c))) {
		c.JSON(http.StatusForbidden, gin.H{"error": "workspace role cannot read media account operations"})
		return
	}
	if h.db != nil && h.db.SQL() != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()
		items, err := mediaaccountops.NewPostgresRepository(h.db).ListAccounts(ctx, workspaceID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "media account operation accounts could not be loaded"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
		return
	}
	h.mu.RLock()
	items := append([]model.MediaAccount(nil), filterByWorkspace(h.accounts, workspaceID, func(item model.MediaAccount) string { return item.WorkspaceID })...)
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) ListMediaAccountOperationMembers(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	if !mediaaccountops.CanRead(h.workspaceRole(workspaceID, middleware.CurrentUserID(c))) {
		c.JSON(http.StatusForbidden, gin.H{"error": "workspace role cannot read workspace members"})
		return
	}
	if h.db != nil && h.db.SQL() != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()
		items, err := mediaaccountops.NewPostgresRepository(h.db).ListMembers(ctx, workspaceID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "workspace members could not be loaded"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
		return
	}
	h.mu.RLock()
	items := []model.WorkspaceMember{}
	for _, member := range h.members {
		if member.WorkspaceID != workspaceID {
			continue
		}
		item := member
		if user, found := h.userByID(member.UserID); found {
			item.Name, item.Email = user.Name, user.Email
		}
		items = append(items, item)
	}
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) PatchMediaAccountProfile(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	if !mediaaccountops.CanMutate(h.workspaceRole(workspaceID, userID)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "only workspace owner or admin can change account assignments"})
		return
	}
	accountID := strings.TrimSpace(c.Param("accountId"))
	var req mediaAccountProfilePatchRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Version < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "version and a valid profile patch are required"})
		return
	}
	patch := mediaaccountops.ProfilePatch{ParentAccountID: req.ParentAccountID, AccountGroup: req.AccountGroup, OperatingRole: req.OperatingRole,
		Brand: req.Brand, BusinessLine: req.BusinessLine, Region: req.Region, Store: req.Store, ResponsibleUserID: req.ResponsibleUserID, Version: req.Version}
	now := time.Now().UTC()
	if h.db != nil && h.db.SQL() != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		result, err := mediaaccountops.NewPostgresRepository(h.db).UpdateProfile(ctx, workspaceID, accountID, userID, patch, now)
		if err != nil {
			writeMediaAccountOperationError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
		return
	}
	result, err := h.updateMediaAccountProfileMemory(workspaceID, userID, accountID, patch, now)
	if err != nil {
		writeMediaAccountOperationError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *WorkspaceHandler) ExecuteMediaAccountBulkOperation(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	var request mediaaccountops.BulkRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid bulk operation request"})
		return
	}
	if request.Action == mediaaccountops.ActionRequestSync && strings.TrimSpace(request.SyncType) == "" {
		request.SyncType = "full"
	}
	if !mediaaccountops.CanBulkAction(h.workspaceRole(workspaceID, userID), request.Action) {
		c.JSON(http.StatusForbidden, gin.H{"error": "workspace role cannot perform this bulk action"})
		return
	}
	if err := mediaaccountops.ValidateBulkRequest(request); err != nil {
		writeMediaAccountOperationError(c, err)
		return
	}
	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idempotencyKey == "" || len(idempotencyKey) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key header is required and must be <= 200 characters"})
		return
	}
	requestHash := mediaaccountops.RequestHash(request)
	now := time.Now().UTC()
	if h.db != nil && h.db.SQL() != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
		defer cancel()
		result, err := mediaaccountops.NewPostgresRepository(h.db).ExecuteBulk(ctx, workspaceID, userID, idempotencyKey, requestHash, request, now)
		if err != nil {
			writeMediaAccountOperationError(c, err)
			return
		}
		if result.Replayed {
			c.Header("Idempotent-Replayed", "true")
		}
		status := http.StatusCreated
		if result.Replayed {
			status = http.StatusOK
		}
		c.JSON(status, result)
		return
	}
	result, err := h.executeMediaAccountBulkMemory(workspaceID, userID, idempotencyKey, requestHash, request, now)
	if err != nil {
		writeMediaAccountOperationError(c, err)
		return
	}
	if result.Replayed {
		c.Header("Idempotent-Replayed", "true")
		c.JSON(http.StatusOK, result)
		return
	}
	c.JSON(http.StatusCreated, result)
}

func (h *WorkspaceHandler) ListMediaAccountOperationAudit(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	if !mediaaccountops.CanRead(h.workspaceRole(workspaceID, middleware.CurrentUserID(c))) {
		c.JSON(http.StatusForbidden, gin.H{"error": "workspace role cannot read audit logs"})
		return
	}
	limit := 50
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		if _, err := fmt.Sscanf(raw, "%d", &limit); err != nil {
			limit = 50
		}
	}
	action := strings.TrimSpace(c.Query("action"))
	if h.db != nil && h.db.SQL() != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()
		items, err := mediaaccountops.NewPostgresRepository(h.db).ListAuditLogs(ctx, workspaceID, action, limit)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "media account audit logs could not be loaded"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
		return
	}
	h.mu.RLock()
	items := []mediaaccountops.AuditLog{}
	for _, item := range h.mediaAccountAuditLogs {
		if item.WorkspaceID == workspaceID && (action == "" || item.Action == action) {
			items = append(items, item)
			if len(items) >= limit {
				break
			}
		}
	}
	h.mu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func writeMediaAccountOperationError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, mediaaccountops.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, mediaaccountops.ErrVersionConflict), errors.Is(err, mediaaccountops.ErrIdempotencyConflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, mediaaccountops.ErrAccountNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, mediaaccountops.ErrParentCycle), errors.Is(err, mediaaccountops.ErrCrossWorkspace), errors.Is(err, mediaaccountops.ErrMemberNotFound), errors.Is(err, mediaaccountops.ErrBulkAuth):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	}
}

func (h *WorkspaceHandler) workspaceRole(workspaceID, userID string) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, member := range h.members {
		if member.WorkspaceID == workspaceID && member.UserID == userID {
			return member.Role
		}
	}
	return ""
}

func (h *WorkspaceHandler) updateMediaAccountProfileMemory(workspaceID, userID, accountID string, patch mediaaccountops.ProfilePatch, now time.Time) (mediaaccountops.ProfileResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	accounts := filterByWorkspace(h.accounts, workspaceID, func(item model.MediaAccount) string { return item.WorkspaceID })
	index := -1
	for i := range h.accounts {
		if h.accounts[i].WorkspaceID == workspaceID && h.accounts[i].ID == accountID {
			index = i
			break
		}
	}
	if index < 0 {
		return mediaaccountops.ProfileResult{}, mediaaccountops.ErrAccountNotFound
	}
	current := h.accounts[index]
	if current.TopologyVersion == 0 {
		current.TopologyVersion = 1
	}
	if current.TopologyVersion != patch.Version {
		return mediaaccountops.ProfileResult{}, mediaaccountops.ErrVersionConflict
	}
	next := mediaaccountops.ApplyProfilePatch(current, patch)
	if err := mediaaccountops.ValidateParent(accounts, workspaceID, accountID, next.ParentAccountID); err != nil {
		return mediaaccountops.ProfileResult{}, err
	}
	if next.ResponsibleUserID != "" && !workspaceMemberInMemory(h.members, workspaceID, next.ResponsibleUserID) {
		return mediaaccountops.ProfileResult{}, mediaaccountops.ErrMemberNotFound
	}
	assignment := h.appendMediaAccountAssignmentLocked(current, next, userID, "", now)
	h.accounts[index] = next
	h.mediaAccountAuditLogs = append([]mediaaccountops.AuditLog{{ID: fmt.Sprintf("audit_matrix_%d_%s", now.UnixNano(), accountID), WorkspaceID: workspaceID, ActorID: userID, Action: "media_account.profile_updated", ResourceType: "media_account", ResourceID: accountID, Metadata: map[string]any{"before": memoryAssignmentState(current), "after": memoryAssignmentState(next), "version": next.TopologyVersion}, CreatedAt: now}}, h.mediaAccountAuditLogs...)
	return mediaaccountops.ProfileResult{Account: next, Assignment: assignment}, nil
}

func (h *WorkspaceHandler) executeMediaAccountBulkMemory(workspaceID, userID, idempotencyKey, requestHash string, request mediaaccountops.BulkRequest, now time.Time) (mediaaccountops.BulkResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, existing := range h.mediaAccountBulkOperations {
		if existing.WorkspaceID == workspaceID && existing.UserID == userID && existing.IdempotencyKey == idempotencyKey {
			if existing.RequestHash != requestHash {
				return mediaaccountops.BulkResult{Operation: existing, Conflict: true}, mediaaccountops.ErrIdempotencyConflict
			}
			return mediaaccountops.BulkResult{Operation: existing, Replayed: true}, nil
		}
	}
	accounts := filterByWorkspace(h.accounts, workspaceID, func(item model.MediaAccount) string { return item.WorkspaceID })
	byID := make(map[string]*model.MediaAccount, len(accounts))
	for index := range h.accounts {
		if h.accounts[index].WorkspaceID == workspaceID {
			if h.accounts[index].TopologyVersion == 0 {
				h.accounts[index].TopologyVersion = 1
			}
			byID[h.accounts[index].ID] = &h.accounts[index]
		}
	}
	for _, target := range request.Targets {
		account, found := byID[target.AccountID]
		if !found {
			return mediaaccountops.BulkResult{}, mediaaccountops.ErrAccountNotFound
		}
		if account.TopologyVersion != target.Version {
			return mediaaccountops.BulkResult{}, mediaaccountops.ErrVersionConflict
		}
	}
	if request.Action == mediaaccountops.ActionAssignResponsible && !workspaceMemberInMemory(h.members, workspaceID, request.ResponsibleUserID) {
		return mediaaccountops.BulkResult{}, mediaaccountops.ErrMemberNotFound
	}
	operation := model.MediaAccountBulkOperation{ID: fmt.Sprintf("maop_%d", now.UnixNano()), WorkspaceID: workspaceID, UserID: userID, IdempotencyKey: idempotencyKey, RequestHash: requestHash, Action: request.Action, Status: "completed", CreatedAt: now, UpdatedAt: now}
	updatedAccounts := make([]model.MediaAccount, 0, len(request.Targets))
	jobs := make([]model.MediaAccountSyncJob, 0, len(request.Targets))
	for _, target := range request.Targets {
		account := byID[target.AccountID]
		before := *account
		after := before
		if request.Action == mediaaccountops.ActionAssignGroup {
			after.AccountGroup = strings.TrimSpace(request.Group)
		}
		if request.Action == mediaaccountops.ActionAssignResponsible {
			after.ResponsibleUserID = strings.TrimSpace(request.ResponsibleUserID)
		}
		if request.Action == mediaaccountops.ActionSetSyncEnabled {
			after.SyncEnabled = *request.SyncEnabled
		}
		if request.Action != mediaaccountops.ActionRequestSync {
			after.TopologyVersion++
			*account = after
			h.appendMediaAccountAssignmentLocked(before, after, userID, operation.ID, now)
		}
		var job model.MediaAccountSyncJob
		if request.Action == mediaaccountops.ActionRequestSync {
			var err error
			job, err = h.enqueueBulkSyncMemoryLocked(before, userID, operation.ID, request.SyncType, now)
			if err != nil {
				return mediaaccountops.BulkResult{}, err
			}
			jobs = append(jobs, job)
		}
		updatedAccounts = append(updatedAccounts, after)
		operation.TargetIDs = append(operation.TargetIDs, target.AccountID)
		outcome := map[string]any{"accountId": target.AccountID, "status": "completed", "version": after.TopologyVersion}
		operation.Outcomes = append(operation.Outcomes, outcome)
		h.mediaAccountAuditLogs = append([]mediaaccountops.AuditLog{{ID: fmt.Sprintf("audit_matrix_%d_%s", now.UnixNano(), target.AccountID), WorkspaceID: workspaceID, ActorID: userID, Action: "media_account.bulk_" + request.Action, ResourceType: "media_account", ResourceID: target.AccountID, Metadata: map[string]any{"action": request.Action, "before": memoryAssignmentState(before), "after": memoryAssignmentState(after), "version": after.TopologyVersion, "bulkOperationId": operation.ID}, CreatedAt: now}}, h.mediaAccountAuditLogs...)
	}
	h.mediaAccountBulkOperations = append([]model.MediaAccountBulkOperation{operation}, h.mediaAccountBulkOperations...)
	return mediaaccountops.BulkResult{Operation: operation, Accounts: updatedAccounts, Jobs: jobs}, nil
}

func (h *WorkspaceHandler) appendMediaAccountAssignmentLocked(before, after model.MediaAccount, userID, bulkID string, now time.Time) model.MediaAccountAssignment {
	foundActive := false
	for i := range h.mediaAccountAssignments {
		item := &h.mediaAccountAssignments[i]
		if item.WorkspaceID == before.WorkspaceID && item.MediaAccountID == before.ID && item.EffectiveTo == nil {
			foundActive = true
			end := now
			item.EffectiveTo = &end
		}
	}
	if !foundActive {
		from := before.LastCheckedAt
		if from.IsZero() || !from.Before(now) {
			from = now.Add(-time.Nanosecond)
		}
		end := now
		responsibleName := ""
		if user, found := h.userByID(before.ResponsibleUserID); found {
			responsibleName = user.Name
		}
		h.mediaAccountAssignments = append(h.mediaAccountAssignments, model.MediaAccountAssignment{ID: fmt.Sprintf("maa_initial_%s", before.ID), WorkspaceID: before.WorkspaceID, MediaAccountID: before.ID, ParentAccountID: before.ParentAccountID, AccountGroup: before.AccountGroup, OperatingRole: before.OperatingRole, Brand: before.Brand, BusinessLine: before.BusinessLine, Region: before.Region, Store: before.Store, ResponsibleUserID: before.ResponsibleUserID, ResponsibleUserName: responsibleName, EffectiveFrom: from, EffectiveTo: &end, Version: before.TopologyVersion, CreatedAt: from})
	}
	responsibleName := ""
	if user, found := h.userByID(after.ResponsibleUserID); found {
		responsibleName = user.Name
	}
	assignment := model.MediaAccountAssignment{ID: fmt.Sprintf("maa_%d_%s", now.UnixNano(), after.ID), WorkspaceID: after.WorkspaceID, MediaAccountID: after.ID, ParentAccountID: after.ParentAccountID, AccountGroup: after.AccountGroup, OperatingRole: after.OperatingRole, Brand: after.Brand, BusinessLine: after.BusinessLine, Region: after.Region, Store: after.Store, ResponsibleUserID: after.ResponsibleUserID, ResponsibleUserName: responsibleName, EffectiveFrom: now, Version: after.TopologyVersion, ChangedByUserID: userID, BulkOperationID: bulkID, CreatedAt: now}
	h.mediaAccountAssignments = append(h.mediaAccountAssignments, assignment)
	return assignment
}

func (h *WorkspaceHandler) enqueueBulkSyncMemoryLocked(account model.MediaAccount, userID, operationID, syncType string, now time.Time) (model.MediaAccountSyncJob, error) {
	payload := map[string]any{"requestedVia": "media_matrix_bulk_operation", "bulkOperationId": operationID}
	key := fmt.Sprintf("bulk:%s:%s", operationID, account.ID)
	hash := database.MediaAccountSyncRequestHash(syncType, payload)
	for _, existing := range h.mediaAccountSyncJobs {
		if existing.WorkspaceID == account.WorkspaceID && existing.MediaAccountID == account.ID && existing.IdempotencyKey == key {
			if existing.RequestHash != hash {
				return model.MediaAccountSyncJob{}, mediaaccountops.ErrIdempotencyConflict
			}
			return existing, nil
		}
	}
	job := model.MediaAccountSyncJob{ID: fmt.Sprintf("masj_%d_%s", now.UnixNano(), account.ID), WorkspaceID: account.WorkspaceID, MediaAccountID: account.ID, PlatformID: account.PlatformID, RequestedByUserID: userID, SyncType: syncType, Status: "queued", RequestedAt: now, IdempotencyKey: key, RequestPayload: payload, RequestHash: hash, ResultSummary: map[string]any{"message": "sync job queued by bulk operation"}, MaxAttempts: database.DefaultMediaAccountSyncMaxAttempts, AttemptHistory: []model.MediaAccountSyncAttempt{}, CreatedAt: now, UpdatedAt: now}
	next := now
	job.NextAttemptAt = &next
	h.mediaAccountSyncJobs = append([]model.MediaAccountSyncJob{job}, h.mediaAccountSyncJobs...)
	for index := range h.accounts {
		if h.accounts[index].WorkspaceID == account.WorkspaceID && h.accounts[index].ID == account.ID {
			h.accounts[index].LastSyncJobID, h.accounts[index].LastSyncStatus, h.accounts[index].LastSyncMessage = job.ID, "queued", "sync job queued by bulk operation"
		}
	}
	return job, nil
}

func workspaceMemberInMemory(members []model.WorkspaceMember, workspaceID, userID string) bool {
	for _, member := range members {
		if member.WorkspaceID == workspaceID && member.UserID == userID {
			return true
		}
	}
	return false
}

func memoryAssignmentState(account model.MediaAccount) map[string]any {
	return map[string]any{"parentAccountId": account.ParentAccountID, "accountGroup": account.AccountGroup, "operatingRole": account.OperatingRole, "brand": account.Brand, "businessLine": account.BusinessLine, "region": account.Region, "store": account.Store, "responsibleUserId": account.ResponsibleUserID, "syncEnabled": account.SyncEnabled, "topologyVersion": account.TopologyVersion}
}
