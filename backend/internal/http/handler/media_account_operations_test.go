package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"geopress/backend/internal/mediaaccountops"
	"geopress/backend/internal/model"

	"github.com/gin-gonic/gin"
)

func addOperationTestAccounts(handler *WorkspaceHandler) {
	handler.mu.Lock()
	defer handler.mu.Unlock()
	handler.accounts = append(handler.accounts,
		model.MediaAccount{ID: "acc_ops_a", WorkspaceID: "wks_acme", PlatformID: "plt_xiaohongshu", Name: "A", Status: "connected", TopologyVersion: 1, MatrixMetadata: map[string]any{}, ContentCategories: []string{}, AuthorizationScopes: []string{}, LastCheckedAt: time.Now().Add(-time.Hour)},
		model.MediaAccount{ID: "acc_ops_b", WorkspaceID: "wks_acme", PlatformID: "plt_xiaohongshu", Name: "B", Status: "connected", ParentAccountID: "acc_ops_a", TopologyVersion: 1, MatrixMetadata: map[string]any{}, ContentCategories: []string{}, AuthorizationScopes: []string{}, LastCheckedAt: time.Now().Add(-time.Hour)},
	)
}

func operationRequest(router *gin.Engine, method, path, token, workspaceID, body, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Workspace-ID", workspaceID)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestMediaAccountOperationPermissionsAndWorkspaceMembers(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	addOperationTestAccounts(handler)

	members := operationRequest(router, http.MethodGet, "/api/media-account-matrix/workspace-members", "growth-token", "wks_acme", "", "")
	if members.Code != http.StatusOK || strings.Contains(members.Body.String(), "wks_personal") {
		t.Fatalf("tenant member list status=%d body=%s", members.Code, members.Body.String())
	}

	profile := operationRequest(router, http.MethodPatch, "/api/media-account-matrix/acc_ops_a/profile", "growth-token", "wks_acme", `{"version":1,"brand":"blocked"}`, "")
	if profile.Code != http.StatusForbidden {
		t.Fatalf("editor profile status=%d body=%s", profile.Code, profile.Body.String())
	}

	assign := operationRequest(router, http.MethodPost, "/api/media-account-matrix/bulk-operations", "growth-token", "wks_acme", `{"action":"assign_group","group":"blocked","targets":[{"accountId":"acc_ops_a","version":1}]}`, "editor-group")
	if assign.Code != http.StatusForbidden {
		t.Fatalf("editor assign-group status=%d body=%s", assign.Code, assign.Body.String())
	}

	sync := operationRequest(router, http.MethodPost, "/api/media-account-matrix/bulk-operations", "growth-token", "wks_acme", `{"action":"request_sync","syncType":"full","targets":[{"accountId":"acc_ops_a","version":1}]}`, "editor-sync")
	if sync.Code != http.StatusCreated {
		t.Fatalf("editor request-sync status=%d body=%s", sync.Code, sync.Body.String())
	}

	handler.mu.Lock()
	for index := range handler.members {
		if handler.members[index].WorkspaceID == "wks_acme" && handler.members[index].UserID == "usr_demo" {
			handler.members[index].Role = "viewer"
		}
	}
	handler.mu.Unlock()
	viewerSync := operationRequest(router, http.MethodPost, "/api/media-account-matrix/acc_ops_a/sync-jobs", "demo-token", "wks_acme", `{"syncType":"full","idempotencyKey":"viewer-sync"}`, "")
	if viewerSync.Code != http.StatusForbidden {
		t.Fatalf("viewer single-account sync status=%d body=%s", viewerSync.Code, viewerSync.Body.String())
	}
}

func TestMediaAccountProfileVersionTenantAndParentCycle(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	addOperationTestAccounts(handler)

	cycle := operationRequest(router, http.MethodPatch, "/api/media-account-matrix/acc_ops_a/profile", "demo-token", "wks_acme", `{"version":1,"parentAccountId":"acc_ops_b"}`, "")
	if cycle.Code != http.StatusBadRequest {
		t.Fatalf("cycle status=%d body=%s", cycle.Code, cycle.Body.String())
	}
	cross := operationRequest(router, http.MethodPatch, "/api/media-account-matrix/acc_ops_a/profile", "demo-token", "wks_acme", `{"version":1,"parentAccountId":"acc_xhs_personal"}`, "")
	if cross.Code != http.StatusBadRequest {
		t.Fatalf("cross-workspace parent status=%d body=%s", cross.Code, cross.Body.String())
	}

	updated := operationRequest(router, http.MethodPatch, "/api/media-account-matrix/acc_ops_a/profile", "demo-token", "wks_acme", `{"version":1,"brand":"Acme","region":"华东","responsibleUserId":"usr_growth"}`, "")
	if updated.Code != http.StatusOK {
		t.Fatalf("profile update status=%d body=%s", updated.Code, updated.Body.String())
	}
	var result mediaaccountops.ProfileResult
	if err := json.Unmarshal(updated.Body.Bytes(), &result); err != nil || result.Account.TopologyVersion != 2 || result.Account.ResponsibleUserID != "usr_growth" {
		t.Fatalf("profile result=%#v err=%v", result, err)
	}
	stale := operationRequest(router, http.MethodPatch, "/api/media-account-matrix/acc_ops_a/profile", "demo-token", "wks_acme", `{"version":1,"brand":"stale"}`, "")
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale profile status=%d body=%s", stale.Code, stale.Body.String())
	}

	handler.mu.RLock()
	history := append([]model.MediaAccountAssignment(nil), handler.mediaAccountAssignments...)
	handler.mu.RUnlock()
	if len(history) != 2 || history[0].EffectiveTo == nil || !history[0].EffectiveTo.Equal(history[1].EffectiveFrom) || history[1].EffectiveTo != nil {
		t.Fatalf("assignment history is not continuous: %#v", history)
	}
}

func TestMediaAccountBulkAtomicIdempotentAndAuditSanitized(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	addOperationTestAccounts(handler)

	failed := operationRequest(router, http.MethodPost, "/api/media-account-matrix/bulk-operations", "demo-token", "wks_acme", `{"action":"assign_group","group":"regional","targets":[{"accountId":"acc_ops_a","version":1},{"accountId":"missing","version":1}]}`, "atomic-fail")
	if failed.Code != http.StatusNotFound {
		t.Fatalf("atomic validation status=%d body=%s", failed.Code, failed.Body.String())
	}
	handler.mu.RLock()
	accountA, _ := handler.mediaAccountByID("wks_acme", "acc_ops_a")
	handler.mu.RUnlock()
	if accountA.AccountGroup != "" || accountA.TopologyVersion != 1 {
		t.Fatalf("failed bulk changed account: %#v", accountA)
	}

	body := `{"action":"assign_group","group":"regional","targets":[{"accountId":"acc_ops_a","version":1},{"accountId":"acc_ops_b","version":1}]}`
	created := operationRequest(router, http.MethodPost, "/api/media-account-matrix/bulk-operations", "demo-token", "wks_acme", body, "group-once")
	if created.Code != http.StatusCreated {
		t.Fatalf("bulk create status=%d body=%s", created.Code, created.Body.String())
	}
	replay := operationRequest(router, http.MethodPost, "/api/media-account-matrix/bulk-operations", "demo-token", "wks_acme", body, "group-once")
	if replay.Code != http.StatusOK || replay.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatalf("bulk replay status=%d replay=%q body=%s", replay.Code, replay.Header().Get("Idempotent-Replayed"), replay.Body.String())
	}
	conflict := operationRequest(router, http.MethodPost, "/api/media-account-matrix/bulk-operations", "demo-token", "wks_acme", `{"action":"assign_group","group":"other","targets":[{"accountId":"acc_ops_a","version":2}]}`, "group-once")
	if conflict.Code != http.StatusConflict {
		t.Fatalf("bulk conflict status=%d body=%s", conflict.Code, conflict.Body.String())
	}
	authorize := operationRequest(router, http.MethodPost, "/api/media-account-matrix/bulk-operations", "demo-token", "wks_acme", `{"action":"authorize","targets":[{"accountId":"acc_ops_a","version":2}]}`, "no-bulk-auth")
	if authorize.Code != http.StatusBadRequest {
		t.Fatalf("bulk authorization status=%d body=%s", authorize.Code, authorize.Body.String())
	}

	audit := operationRequest(router, http.MethodGet, "/api/media-account-matrix/audit-logs", "demo-token", "wks_acme", "", "")
	if audit.Code != http.StatusOK || strings.Contains(strings.ToLower(audit.Body.String()), "credential") || strings.Contains(strings.ToLower(audit.Body.String()), "token") || strings.Contains(strings.ToLower(audit.Body.String()), "phonenumber") {
		t.Fatalf("audit response status=%d body=%s", audit.Code, audit.Body.String())
	}
}

func TestMediaAccountBulkRejectsMoreThanOneHundredTargets(t *testing.T) {
	router, _ := testWorkspaceRouterWithHandler()
	targets := make([]mediaaccountops.BulkTarget, mediaaccountops.MaxBulkTargets+1)
	for index := range targets {
		targets[index] = mediaaccountops.BulkTarget{AccountID: fmt.Sprintf("account-%d", index), Version: 1}
	}
	payload, err := json.Marshal(mediaaccountops.BulkRequest{Action: mediaaccountops.ActionRequestSync, SyncType: "full", Targets: targets})
	if err != nil {
		t.Fatal(err)
	}
	rec := operationRequest(router, http.MethodPost, "/api/media-account-matrix/bulk-operations", "demo-token", "wks_acme", string(payload), "too-many-targets")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "100") {
		t.Fatalf("oversized bulk status=%d body=%s", rec.Code, rec.Body.String())
	}
}
