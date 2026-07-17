package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"geopress/backend/internal/matrixanalysis"
	"geopress/backend/internal/model"
)

func TestMatrixAnalysisAPIWindowTenantAndCSV(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	now := time.Now().UTC().Add(-time.Minute)
	handler.mu.Lock()
	handler.contentMetrics = append(handler.contentMetrics,
		matrixHandlerMetric("matrix-a", "matrix-job-a", 10, now.Add(-time.Minute)),
		matrixHandlerMetric("matrix-b", "matrix-job-b", 20, now),
	)
	handler.mu.Unlock()
	from := now.Add(-time.Hour).Format(time.RFC3339)
	to := now.Add(time.Second).Format(time.RFC3339)

	badWindow := operationRequest(router, http.MethodGet, "/api/media-account-matrix/analysis?from=2026-07-01&to="+url.QueryEscape(to), "demo-token", "wks_personal", "", "")
	if badWindow.Code != http.StatusBadRequest {
		t.Fatalf("bad window status=%d body=%s", badWindow.Code, badWindow.Body.String())
	}
	crossTenant := operationRequest(router, http.MethodGet, "/api/media-account-matrix/analysis?from="+url.QueryEscape(from)+"&to="+url.QueryEscape(to)+"&accountId=acc_xhs_acme", "demo-token", "wks_personal", "", "")
	if crossTenant.Code != http.StatusNotFound {
		t.Fatalf("cross tenant status=%d body=%s", crossTenant.Code, crossTenant.Body.String())
	}

	path := "/api/media-account-matrix/analysis?from=" + url.QueryEscape(from) + "&to=" + url.QueryEscape(to) + "&accountId=acc_xhs_personal"
	analysis := operationRequest(router, http.MethodGet, path, "demo-token", "wks_personal", "", "")
	if analysis.Code != http.StatusOK {
		t.Fatalf("analysis status=%d body=%s", analysis.Code, analysis.Body.String())
	}
	var result matrixanalysis.Result
	if err := json.Unmarshal(analysis.Body.Bytes(), &result); err != nil || result.Summary.ViewCount == nil || *result.Summary.ViewCount != 30 || !result.Summary.RankingEligible {
		t.Fatalf("analysis=%#v err=%v", result, err)
	}
	export := operationRequest(router, http.MethodGet, strings.Replace(path, "/analysis", "/export.csv", 1)+"&dimension=account", "demo-token", "wks_personal", "", "")
	if export.Code != http.StatusOK || !strings.Contains(export.Header().Get("Content-Type"), "text/csv") || !strings.HasPrefix(export.Body.String(), "\xEF\xBB\xBF") {
		t.Fatalf("export status=%d headers=%v body=%q", export.Code, export.Header(), export.Body.String())
	}
}

func TestMatrixReportDefinitionSnapshotLifecycle(t *testing.T) {
	router, _ := testWorkspaceRouterWithHandler()
	create := operationRequest(router, http.MethodPost, "/api/media-account-matrix/report-definitions", "demo-token", "wks_personal", `{"name":"个人账号周报","cadence":"weekly","filters":{"accountId":"acc_xhs_personal"}}`, "")
	if create.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", create.Code, create.Body.String())
	}
	var definition matrixanalysis.ReportDefinition
	if err := json.Unmarshal(create.Body.Bytes(), &definition); err != nil {
		t.Fatal(err)
	}

	unknown := operationRequest(router, http.MethodPost, "/api/media-account-matrix/report-definitions", "demo-token", "wks_personal", `{"name":"错误分组","cadence":"weekly","filters":{"group":"not-in-workspace"}}`, "")
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown filter status=%d body=%s", unknown.Code, unknown.Body.String())
	}
	viewer := operationRequest(router, http.MethodPost, "/api/media-account-matrix/report-definitions", "growth-token", "wks_acme", `{"name":"blocked","cadence":"weekly","filters":{}}`, "")
	if viewer.Code != http.StatusForbidden {
		t.Fatalf("editor mutation status=%d body=%s", viewer.Code, viewer.Body.String())
	}

	now := time.Now().UTC().Add(-time.Minute)
	body := fmt.Sprintf(`{"from":%q,"to":%q}`, now.Add(-24*time.Hour).Format(time.RFC3339), now.Format(time.RFC3339))
	path := "/api/media-account-matrix/report-definitions/" + definition.ID + "/snapshots"
	first := operationRequest(router, http.MethodPost, path, "demo-token", "wks_personal", body, "weekly-once")
	if first.Code != http.StatusCreated {
		t.Fatalf("snapshot status=%d body=%s", first.Code, first.Body.String())
	}
	replay := operationRequest(router, http.MethodPost, path, "demo-token", "wks_personal", body, "weekly-once")
	if replay.Code != http.StatusOK || replay.Header().Get("Idempotent-Replayed") != "true" || replay.Body.String() != first.Body.String() {
		t.Fatalf("replay status=%d header=%q body=%s", replay.Code, replay.Header().Get("Idempotent-Replayed"), replay.Body.String())
	}
	changedBody := fmt.Sprintf(`{"from":%q,"to":%q}`, now.Add(-12*time.Hour).Format(time.RFC3339), now.Format(time.RFC3339))
	conflict := operationRequest(router, http.MethodPost, path, "demo-token", "wks_personal", changedBody, "weekly-once")
	if conflict.Code != http.StatusConflict {
		t.Fatalf("idempotency conflict status=%d body=%s", conflict.Code, conflict.Body.String())
	}

	archive := operationRequest(router, http.MethodPost, "/api/media-account-matrix/report-definitions/"+definition.ID+"/archive", "demo-token", "wks_personal", `{"expectedVersion":1}`, "")
	if archive.Code != http.StatusOK {
		t.Fatalf("archive status=%d body=%s", archive.Code, archive.Body.String())
	}
	archivedGenerate := operationRequest(router, http.MethodPost, path, "demo-token", "wks_personal", body, "after-archive")
	if archivedGenerate.Code != http.StatusConflict {
		t.Fatalf("archived generate status=%d body=%s", archivedGenerate.Code, archivedGenerate.Body.String())
	}
	list := operationRequest(router, http.MethodGet, "/api/media-account-matrix/report-snapshots?definitionId="+url.QueryEscape(definition.ID), "demo-token", "wks_personal", "", "")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"definitionVersion":1`) {
		t.Fatalf("list status=%d body=%s", list.Code, list.Body.String())
	}
}

func matrixHandlerMetric(id, jobID string, views int, capturedAt time.Time) model.ContentMetric {
	return model.ContentMetric{ID: id, WorkspaceID: "wks_personal", PublishJobID: jobID, MediaAccountID: "acc_xhs_personal", PlatformID: "plt_xiaohongshu",
		ViewCount: views, CapturedAt: capturedAt, AttributionMetadata: map[string]any{"normalization": map[string]any{
			"metricCoverage": map[string]any{"viewCount": "observed"}, "aggregationMode": map[string]any{"viewCount": "lifetime_cumulative"},
		}}}
}
