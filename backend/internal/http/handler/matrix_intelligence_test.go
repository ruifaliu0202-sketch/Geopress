package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"geopress/backend/internal/matrixintelligence"
)

func TestMatrixIntelligenceHTTPPermissionsTenantAndIdempotency(t *testing.T) {
	router, _ := testWorkspaceRouterWithHandler()
	blocked := operationRequest(router, http.MethodPost, "/api/media-account-matrix/intelligence/watchlists", "growth-token", "wks_acme", `{"name":"blocked","watchType":"hotspot"}`, "")
	if blocked.Code != http.StatusForbidden {
		t.Fatalf("editor mutation status=%d body=%s", blocked.Code, blocked.Body.String())
	}
	created := operationRequest(router, http.MethodPost, "/api/media-account-matrix/intelligence/watchlists", "demo-token", "wks_personal", `{"name":"行业观察","watchType":"industry_benchmark"}`, "")
	var watchlist matrixintelligence.Watchlist
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &watchlist) != nil {
		t.Fatalf("watchlist status=%d body=%s", created.Code, created.Body.String())
	}
	targetResponse := operationRequest(router, http.MethodPost, "/api/media-account-matrix/intelligence/watchlists/"+watchlist.ID+"/targets", "demo-token", "wks_personal", `{"label":"行业中位线","externalReference":"benchmark-2026","platformId":"plt_xiaohongshu"}`, "")
	var target matrixintelligence.Target
	if targetResponse.Code != http.StatusCreated || json.Unmarshal(targetResponse.Body.Bytes(), &target) != nil {
		t.Fatalf("target status=%d body=%s", targetResponse.Code, targetResponse.Body.String())
	}
	now := time.Now().UTC().Truncate(time.Second)
	body := fmt.Sprintf(`{"watchlistId":%q,"source":"manual-csv","captureMethod":"manual_import","observations":[{"targetId":%q,"platformId":"plt_xiaohongshu","metricKey":"view_count","metricUnit":"count","metricValue":500,"aggregationSemantics":"interval","windowFrom":%q,"windowTo":%q,"observedAt":%q,"dedupeKey":"benchmark-row","confidence":"medium","evidence":{"title":"行业公开报告","rawCookie":"drop"}}]}`, watchlist.ID, target.ID, now.Add(-24*time.Hour).Format(time.RFC3339), now.Format(time.RFC3339), now.Format(time.RFC3339))
	imported := operationRequest(router, http.MethodPost, "/api/media-account-matrix/intelligence/imports", "demo-token", "wks_personal", body, "import-http-once")
	if imported.Code != http.StatusCreated || strings.Contains(imported.Body.String(), "rawCookie") {
		t.Fatalf("import status=%d body=%s", imported.Code, imported.Body.String())
	}
	var importResult matrixintelligence.ImportResult
	if err := json.Unmarshal(imported.Body.Bytes(), &importResult); err != nil || len(importResult.Observations) != 1 {
		t.Fatalf("import contract=%#v err=%v", importResult, err)
	}
	observationID := importResult.Observations[0].ID
	comparisonBody := fmt.Sprintf(`{"leftObservationId":%q,"rightObservationId":%q}`, observationID, observationID)
	comparison := operationRequest(router, http.MethodPost, "/api/media-account-matrix/intelligence/comparisons", "demo-token", "wks_personal", comparisonBody, "")
	var insight matrixintelligence.Insight
	if comparison.Code != http.StatusCreated || json.Unmarshal(comparison.Body.Bytes(), &insight) != nil || insight.ComparisonEligible || insight.HandoffReference.InsightID != insight.ID {
		t.Fatalf("comparison status=%d insight=%#v body=%s", comparison.Code, insight, comparison.Body.String())
	}
	replayed := operationRequest(router, http.MethodPost, "/api/media-account-matrix/intelligence/imports", "demo-token", "wks_personal", body, "import-http-once")
	if replayed.Code != http.StatusOK || replayed.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replay status=%d header=%s body=%s", replayed.Code, replayed.Header().Get("Idempotent-Replayed"), replayed.Body.String())
	}
	changed := strings.Replace(body, `"metricValue":500`, `"metricValue":501`, 1)
	conflict := operationRequest(router, http.MethodPost, "/api/media-account-matrix/intelligence/imports", "demo-token", "wks_personal", changed, "import-http-once")
	if conflict.Code != http.StatusConflict {
		t.Fatalf("conflict status=%d body=%s", conflict.Code, conflict.Body.String())
	}
	otherWorkspace := operationRequest(router, http.MethodGet, "/api/media-account-matrix/intelligence/observations", "growth-token", "wks_acme", "", "")
	if otherWorkspace.Code != http.StatusOK || !strings.Contains(otherWorkspace.Body.String(), `"items":[]`) {
		t.Fatalf("tenant list status=%d body=%s", otherWorkspace.Code, otherWorkspace.Body.String())
	}
	invalidLimit := operationRequest(router, http.MethodGet, "/api/media-account-matrix/intelligence/insights?limit=201", "demo-token", "wks_personal", "", "")
	if invalidLimit.Code != http.StatusBadRequest {
		t.Fatalf("invalid limit status=%d body=%s", invalidLimit.Code, invalidLimit.Body.String())
	}
}
