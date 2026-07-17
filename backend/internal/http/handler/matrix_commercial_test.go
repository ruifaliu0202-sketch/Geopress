package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"geopress/backend/internal/matrixcommercial"
)

func TestMatrixCommercialAPIIdempotencyPermissionsAndTenantReads(t *testing.T) {
	router, _ := testWorkspaceRouterWithHandler()
	now := time.Now().UTC().Format(time.RFC3339)
	body := fmt.Sprintf(`{"kind":"revenue","category":"commerce_revenue","amountMinor":20000,"currency":"CNY","recognition":"realized","occurredAt":%q,"factStatus":"confirmed","factConfidence":0.95,"links":[{"linkRole":"lineage","relationship":"direct","attributionConfidence":0.95,"targetType":"media_account","targetId":"acc_xhs_acme"}]}`, now)
	created := operationRequest(router, http.MethodPost, "/api/media-account-matrix/commercial/events", "demo-token", "wks_acme", body, "commercial-once")
	if created.Code != http.StatusCreated {
		t.Fatalf("created status=%d body=%s", created.Code, created.Body.String())
	}
	replay := operationRequest(router, http.MethodPost, "/api/media-account-matrix/commercial/events", "demo-token", "wks_acme", body, "commercial-once")
	if replay.Code != http.StatusOK || replay.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replay status=%d header=%q body=%s", replay.Code, replay.Header().Get("Idempotent-Replayed"), replay.Body.String())
	}
	changed := strings.Replace(body, "20000", "20001", 1)
	conflict := operationRequest(router, http.MethodPost, "/api/media-account-matrix/commercial/events", "demo-token", "wks_acme", changed, "commercial-once")
	if conflict.Code != http.StatusConflict {
		t.Fatalf("conflict status=%d body=%s", conflict.Code, conflict.Body.String())
	}
	editor := operationRequest(router, http.MethodPost, "/api/media-account-matrix/commercial/events", "growth-token", "wks_acme", body, "editor-blocked")
	if editor.Code != http.StatusForbidden {
		t.Fatalf("editor status=%d body=%s", editor.Code, editor.Body.String())
	}
	personal := operationRequest(router, http.MethodGet, "/api/media-account-matrix/commercial/events", "demo-token", "wks_personal", "", "")
	if personal.Code != http.StatusOK || strings.Contains(personal.Body.String(), "commercial-once") || strings.Contains(personal.Body.String(), "acc_xhs_acme") {
		t.Fatalf("tenant read status=%d body=%s", personal.Code, personal.Body.String())
	}
	summary := operationRequest(router, http.MethodGet, "/api/media-account-matrix/commercial/summary", "demo-token", "wks_acme", "", "")
	var result matrixcommercial.Summary
	if summary.Code != http.StatusOK || json.Unmarshal(summary.Body.Bytes(), &result) != nil || result.EventCount != 1 || result.OverallROI.Status != "missing_positive_cost" {
		t.Fatalf("summary status=%d payload=%#v body=%s", summary.Code, result, summary.Body.String())
	}
}
