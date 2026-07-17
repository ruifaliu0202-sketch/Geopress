package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"geopress/backend/internal/http/middleware"
	"geopress/backend/internal/matrixanalysis"
	"geopress/backend/internal/mediaaccountops"
	"geopress/backend/internal/model"

	"github.com/gin-gonic/gin"
)

type matrixReportDefinitionRequest struct {
	Name    string         `json:"name"`
	Cadence string         `json:"cadence"`
	Filters map[string]any `json:"filters"`
}

type matrixReportArchiveRequest struct {
	ExpectedVersion int64 `json:"expectedVersion"`
}

type matrixReportSnapshotRequest struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func (h *WorkspaceHandler) GetMatrixAnalysis(c *gin.Context) {
	workspaceID, _, ok := h.matrixAnalysisAccess(c, false)
	if !ok {
		return
	}
	query, err := parseMatrixAnalysisQuery(c, workspaceID, time.Now().UTC())
	if err != nil {
		writeMatrixAnalysisError(c, err)
		return
	}
	result, err := h.currentMatrixAnalysisStore().Analyze(c.Request.Context(), query)
	if err != nil {
		writeMatrixAnalysisError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *WorkspaceHandler) ExportMatrixAnalysisCSV(c *gin.Context) {
	workspaceID, _, ok := h.matrixAnalysisAccess(c, false)
	if !ok {
		return
	}
	dimension := strings.TrimSpace(c.DefaultQuery("dimension", "summary"))
	if !validMatrixDimension(dimension) {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_analysis_dimension_invalid", "error": "dimension is invalid"})
		return
	}
	query, err := parseMatrixAnalysisQuery(c, workspaceID, time.Now().UTC())
	if err != nil {
		writeMatrixAnalysisError(c, err)
		return
	}
	result, err := h.currentMatrixAnalysisStore().Analyze(c.Request.Context(), query)
	if err != nil {
		writeMatrixAnalysisError(c, err)
		return
	}
	payload, err := matrixanalysis.ExportCSV(result, dimension)
	if err != nil {
		writeMatrixAnalysisError(c, err)
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="matrix-%s-%s.csv"`, dimension, query.To.Format("20060102")))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", payload)
}

func (h *WorkspaceHandler) ListMatrixReportDefinitions(c *gin.Context) {
	workspaceID, _, ok := h.matrixAnalysisAccess(c, false)
	if !ok {
		return
	}
	items, err := h.currentMatrixAnalysisStore().ListDefinitions(c.Request.Context(), workspaceID)
	if err != nil {
		writeMatrixAnalysisError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) CreateMatrixReportDefinition(c *gin.Context) {
	workspaceID, userID, ok := h.matrixAnalysisAccess(c, true)
	if !ok {
		return
	}
	var request matrixReportDefinitionRequest
	if c.ShouldBindJSON(&request) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_report_definition_invalid", "error": "request body is invalid"})
		return
	}
	request.Name = strings.TrimSpace(request.Name)
	request.Cadence = strings.TrimSpace(request.Cadence)
	filters, err := normalizeMatrixReportFilters(request.Filters)
	if err != nil || request.Name == "" || len(request.Name) > 120 {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_report_definition_invalid", "error": "name or filters are invalid"})
		return
	}
	now := time.Now().UTC()
	definition := matrixanalysis.ReportDefinition{ID: fmt.Sprintf("mrd_%d", now.UnixNano()), WorkspaceID: workspaceID, Name: request.Name,
		Cadence: request.Cadence, Status: "active", Filters: filters, Version: 1, CreatedByUserID: userID, CreatedAt: now, UpdatedAt: now}
	if err := matrixanalysis.ValidateDefinition(definition); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_report_definition_invalid", "error": err.Error()})
		return
	}
	validationQuery := queryWithFilters(workspaceID, now.Add(-time.Minute), now, now, filters)
	store := h.currentMatrixAnalysisStore()
	if _, err := store.Analyze(c.Request.Context(), validationQuery); err != nil {
		writeMatrixAnalysisError(c, err)
		return
	}
	created, err := store.CreateDefinition(c.Request.Context(), definition)
	if err != nil {
		writeMatrixAnalysisError(c, err)
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (h *WorkspaceHandler) ArchiveMatrixReportDefinition(c *gin.Context) {
	workspaceID, _, ok := h.matrixAnalysisAccess(c, true)
	if !ok {
		return
	}
	definitionID := strings.TrimSpace(c.Param("definitionId"))
	var request matrixReportArchiveRequest
	if definitionID == "" || c.ShouldBindJSON(&request) != nil || request.ExpectedVersion < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_report_definition_invalid", "error": "definitionId and expectedVersion are required"})
		return
	}
	item, err := h.currentMatrixAnalysisStore().ArchiveDefinition(c.Request.Context(), workspaceID, definitionID, request.ExpectedVersion, time.Now().UTC())
	if err != nil {
		writeMatrixAnalysisError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *WorkspaceHandler) ListMatrixReportSnapshots(c *gin.Context) {
	workspaceID, _, ok := h.matrixAnalysisAccess(c, false)
	if !ok {
		return
	}
	definitionID := strings.TrimSpace(c.Query("definitionId"))
	store := h.currentMatrixAnalysisStore()
	if definitionID != "" {
		if _, found, err := matrixReportDefinitionByID(c.Request.Context(), store, workspaceID, definitionID); err != nil {
			writeMatrixAnalysisError(c, err)
			return
		} else if !found {
			writeMatrixAnalysisError(c, matrixanalysis.ErrDefinitionNotFound)
			return
		}
	}
	items, err := store.ListSnapshots(c.Request.Context(), workspaceID, definitionID)
	if err != nil {
		writeMatrixAnalysisError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *WorkspaceHandler) GenerateMatrixReportSnapshot(c *gin.Context) {
	workspaceID, userID, ok := h.matrixAnalysisAccess(c, true)
	if !ok {
		return
	}
	definitionID := strings.TrimSpace(c.Param("definitionId"))
	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	var request matrixReportSnapshotRequest
	if definitionID == "" || idempotencyKey == "" || len(idempotencyKey) > 200 || c.ShouldBindJSON(&request) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_report_snapshot_invalid", "error": "definitionId, Idempotency-Key, from and to are required"})
		return
	}
	now := time.Now().UTC()
	from, to, err := matrixanalysis.ParseWindow(request.From, request.To, now)
	if err != nil {
		writeMatrixAnalysisError(c, err)
		return
	}
	store := h.currentMatrixAnalysisStore()
	definition, found, err := matrixReportDefinitionByID(c.Request.Context(), store, workspaceID, definitionID)
	if err != nil {
		writeMatrixAnalysisError(c, err)
		return
	}
	if !found {
		writeMatrixAnalysisError(c, matrixanalysis.ErrDefinitionNotFound)
		return
	}
	if definition.Status != "active" {
		c.JSON(http.StatusConflict, gin.H{"code": "matrix_report_definition_archived", "error": "archived report definitions do not generate snapshots"})
		return
	}
	snapshot, replayed, err := store.GenerateSnapshot(c.Request.Context(), matrixanalysis.SnapshotCommand{WorkspaceID: workspaceID, DefinitionID: definitionID,
		UserID: userID, IdempotencyKey: idempotencyKey, From: from, To: to, EvaluatedAt: now})
	if err != nil {
		writeMatrixAnalysisError(c, err)
		return
	}
	if replayed {
		c.Header("Idempotent-Replayed", "true")
		c.JSON(http.StatusOK, snapshot)
		return
	}
	c.JSON(http.StatusCreated, snapshot)
}

func (h *WorkspaceHandler) matrixAnalysisAccess(c *gin.Context, mutate bool) (string, string, bool) {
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
		c.JSON(http.StatusForbidden, gin.H{"code": "matrix_analysis_forbidden", "error": "workspace role cannot perform this matrix operation"})
		return "", "", false
	}
	return workspaceID, userID, true
}

func parseMatrixAnalysisQuery(c *gin.Context, workspaceID string, evaluatedAt time.Time) (matrixanalysis.Query, error) {
	from, to, err := matrixanalysis.ParseWindow(c.Query("from"), c.Query("to"), evaluatedAt)
	if err != nil {
		return matrixanalysis.Query{}, err
	}
	return matrixanalysis.Query{WorkspaceID: workspaceID, From: from, To: to, EvaluatedAt: evaluatedAt,
		PlatformID: strings.TrimSpace(c.Query("platformId")), MediaAccountID: strings.TrimSpace(c.Query("accountId")),
		Group: strings.TrimSpace(c.Query("group")), Role: strings.TrimSpace(c.Query("role")), Region: strings.TrimSpace(c.Query("region")), OwnerID: strings.TrimSpace(c.Query("ownerId"))}, nil
}

func normalizeMatrixReportFilters(filters map[string]any) (map[string]any, error) {
	result := map[string]any{}
	allowed := map[string]struct{}{"platformId": {}, "accountId": {}, "group": {}, "role": {}, "region": {}, "ownerId": {}}
	for key, raw := range filters {
		if _, ok := allowed[key]; !ok {
			return nil, errors.New("unknown report filter")
		}
		value, ok := raw.(string)
		if !ok {
			return nil, errors.New("report filter must be a string")
		}
		value = strings.TrimSpace(value)
		if value != "" {
			result[key] = value
		}
	}
	return result, nil
}

func queryWithFilters(workspaceID string, from, to, evaluatedAt time.Time, filters map[string]any) matrixanalysis.Query {
	stringValue := func(key string) string { value, _ := filters[key].(string); return value }
	return matrixanalysis.Query{WorkspaceID: workspaceID, From: from, To: to, EvaluatedAt: evaluatedAt, PlatformID: stringValue("platformId"),
		MediaAccountID: stringValue("accountId"), Group: stringValue("group"), Role: stringValue("role"), Region: stringValue("region"), OwnerID: stringValue("ownerId")}
}

func validMatrixDimension(value string) bool {
	switch value {
	case "summary", "platform", "account", "group", "role", "region", "owner":
		return true
	default:
		return false
	}
}

func matrixReportDefinitionByID(ctx context.Context, store matrixanalysis.Store, workspaceID, definitionID string) (matrixanalysis.ReportDefinition, bool, error) {
	items, err := store.ListDefinitions(ctx, workspaceID)
	if err != nil {
		return matrixanalysis.ReportDefinition{}, false, err
	}
	for _, item := range items {
		if item.ID == definitionID {
			return item, true, nil
		}
	}
	return matrixanalysis.ReportDefinition{}, false, nil
}

func (h *WorkspaceHandler) currentMatrixAnalysisStore() matrixanalysis.Store {
	if memory, ok := h.matrixAnalysisStore.(*matrixanalysis.MemoryStore); ok {
		memory.SetInput(h.matrixAnalysisInput())
	}
	return h.matrixAnalysisStore
}

func (h *WorkspaceHandler) matrixAnalysisInput() matrixanalysis.Input {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.matrixAnalysisInputLocked()
}

func (h *WorkspaceHandler) matrixAnalysisInputLocked() matrixanalysis.Input {
	platformNames := map[string]string{}
	for _, platform := range h.platforms {
		platformNames[platform.ID] = platform.Name
	}
	accounts := make([]matrixanalysis.Account, 0, len(h.accounts))
	assignments := append([]model.MediaAccountAssignment(nil), h.mediaAccountAssignments...)
	assignmentAccounts := map[string]struct{}{}
	for _, item := range assignments {
		assignmentAccounts[item.WorkspaceID+"\x00"+item.MediaAccountID] = struct{}{}
	}
	userNames := map[string]string{}
	for _, user := range h.users {
		userNames[user.ID] = user.Name
	}
	for _, account := range h.accounts {
		accounts = append(accounts, matrixanalysis.Account{ID: account.ID, WorkspaceID: account.WorkspaceID, PlatformID: account.PlatformID, Name: account.Name, PlatformName: platformNames[account.PlatformID]})
		if _, found := assignmentAccounts[account.WorkspaceID+"\x00"+account.ID]; !found {
			assignments = append(assignments, model.MediaAccountAssignment{ID: "maa_seed_" + account.ID, WorkspaceID: account.WorkspaceID, MediaAccountID: account.ID,
				ParentAccountID: account.ParentAccountID, AccountGroup: account.AccountGroup, OperatingRole: account.OperatingRole, Brand: account.Brand,
				BusinessLine: account.BusinessLine, Region: account.Region, Store: account.Store, ResponsibleUserID: account.ResponsibleUserID,
				ResponsibleUserName: userNames[account.ResponsibleUserID], EffectiveFrom: time.Unix(0, 0).UTC(), Version: max(account.TopologyVersion, 1)})
		}
	}
	return matrixanalysis.Input{Accounts: accounts, Assignments: assignments,
		Snapshots: append([]model.MediaAccountMetricSnapshot(nil), h.mediaAccountMetricSnapshots...), Content: append([]model.ContentMetric(nil), h.contentMetrics...)}
}

func writeMatrixAnalysisError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, matrixanalysis.ErrInvalidWindow):
		c.JSON(http.StatusBadRequest, gin.H{"code": "matrix_analysis_window_invalid", "error": "from and to must be RFC3339 timestamps within 365 days"})
	case errors.Is(err, matrixanalysis.ErrFilterNotFound):
		c.JSON(http.StatusNotFound, gin.H{"code": "matrix_analysis_filter_not_found", "error": err.Error()})
	case errors.Is(err, matrixanalysis.ErrDefinitionNotFound):
		c.JSON(http.StatusNotFound, gin.H{"code": "matrix_report_definition_not_found", "error": err.Error()})
	case errors.Is(err, matrixanalysis.ErrVersionConflict), errors.Is(err, matrixanalysis.ErrIdempotencyConflict):
		c.JSON(http.StatusConflict, gin.H{"code": "matrix_report_conflict", "error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"code": "matrix_analysis_failed", "error": "matrix analysis operation failed"})
	}
}
