package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"geopress/backend/internal/mediametrics"
	"geopress/backend/internal/model"
)

func TestMetricHistoryHandlersValidateDatesLimitsCursorsAndTenantFilters(t *testing.T) {
	router := testWorkspaceRouter()
	tests := []struct {
		workspace string
		path      string
		status    int
	}{
		{"wks_acme", "/api/media-account-matrix/acc_xhs_acme/metric-snapshots?from=bad", http.StatusBadRequest},
		{"wks_acme", "/api/media-account-matrix/acc_xhs_acme/metric-snapshots?limit=0", http.StatusBadRequest},
		{"wks_acme", "/api/media-account-matrix/acc_xhs_acme/metric-snapshots?limit=366", http.StatusBadRequest},
		{"wks_acme", "/api/content-metrics?from=2025-01-01&to=2026-07-17", http.StatusBadRequest},
		{"wks_acme", "/api/content-metrics?cursor=broken", http.StatusBadRequest},
		{"wks_personal", "/api/media-account-matrix/acc_xhs_acme/metric-snapshots", http.StatusNotFound},
		{"wks_personal", "/api/content-metrics?contentId=cnt_1001", http.StatusNotFound},
		{"wks_acme", "/api/content-metrics?platformId=missing", http.StatusNotFound},
	}
	for _, test := range tests {
		req := httptest.NewRequest(http.MethodGet, test.path, nil)
		req.Header.Set("Authorization", "Bearer demo-token")
		req.Header.Set("X-Workspace-ID", test.workspace)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != test.status {
			t.Fatalf("%s status=%d want=%d body=%s", test.path, rec.Code, test.status, rec.Body.String())
		}
		if test.status == http.StatusBadRequest {
			var body map[string]any
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if body["code"] == nil {
				t.Fatalf("typed bad request missing code: %s", rec.Body.String())
			}
		}
	}
}

func TestMetricHistoryHandlersStablePaginationAndFilterDigest(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	now := time.Now().UTC().Truncate(time.Microsecond)
	handler.mu.Lock()
	handler.mediaAccountMetricSnapshots = append(handler.mediaAccountMetricSnapshots,
		model.MediaAccountMetricSnapshot{ID: "snapshot-b", WorkspaceID: "wks_acme", MediaAccountID: "acc_xhs_acme", PlatformID: "plt_xiaohongshu", CapturedAt: now, CreatedAt: now},
		model.MediaAccountMetricSnapshot{ID: "snapshot-a", WorkspaceID: "wks_acme", MediaAccountID: "acc_xhs_acme", PlatformID: "plt_xiaohongshu", CapturedAt: now, CreatedAt: now},
	)
	handler.contentMetrics = append(handler.contentMetrics,
		model.ContentMetric{ID: "content-metric-b", WorkspaceID: "wks_acme", ContentID: "cnt_1001", MediaAccountID: "acc_xhs_acme", PlatformID: "plt_xiaohongshu", MetricDate: now.Format("2006-01-02"), CapturedAt: now},
		model.ContentMetric{ID: "content-metric-a", WorkspaceID: "wks_acme", ContentID: "cnt_1001", MediaAccountID: "acc_xhs_acme", PlatformID: "plt_xiaohongshu", MetricDate: now.Format("2006-01-02"), CapturedAt: now},
	)
	handler.mu.Unlock()

	first := requestMetricHistory(t, router, "wks_acme", "/api/media-account-matrix/acc_xhs_acme/metric-snapshots?limit=1")
	var snapshotPage metricHistoryResponse[model.MediaAccountMetricSnapshot]
	if err := json.Unmarshal(first.Body.Bytes(), &snapshotPage); err != nil || len(snapshotPage.Items) != 1 || snapshotPage.Items[0].ID != "snapshot-b" || !snapshotPage.PageInfo.HasMore || snapshotPage.PageInfo.NextCursor == "" {
		t.Fatalf("snapshot first page=%s err=%v", first.Body.String(), err)
	}
	second := requestMetricHistory(t, router, "wks_acme", "/api/media-account-matrix/acc_xhs_acme/metric-snapshots?limit=1&cursor="+url.QueryEscape(snapshotPage.PageInfo.NextCursor))
	var snapshotSecond metricHistoryResponse[model.MediaAccountMetricSnapshot]
	if err := json.Unmarshal(second.Body.Bytes(), &snapshotSecond); err != nil || len(snapshotSecond.Items) != 1 || snapshotSecond.Items[0].ID != "snapshot-a" {
		t.Fatalf("snapshot second page=%s err=%v", second.Body.String(), err)
	}
	mismatch := requestMetricHistory(t, router, "wks_acme", "/api/media-account-matrix/acc_xhs_acme/metric-snapshots?limit=1&from=2026-01-01&cursor="+url.QueryEscape(snapshotPage.PageInfo.NextCursor))
	if mismatch.Code != http.StatusBadRequest {
		t.Fatalf("snapshot cursor filter mismatch status=%d body=%s", mismatch.Code, mismatch.Body.String())
	}

	contentFirst := requestMetricHistory(t, router, "wks_acme", "/api/content-metrics?platformId=plt_xiaohongshu&limit=1")
	var contentPage metricHistoryResponse[model.ContentMetric]
	if err := json.Unmarshal(contentFirst.Body.Bytes(), &contentPage); err != nil || len(contentPage.Items) != 1 || contentPage.Items[0].ID != "content-metric-b" || contentPage.PageInfo.NextCursor == "" {
		t.Fatalf("content first page=%s err=%v", contentFirst.Body.String(), err)
	}
	contentMismatch := requestMetricHistory(t, router, "wks_acme", "/api/content-metrics?platformId=plt_toutiao&limit=1&cursor="+url.QueryEscape(contentPage.PageInfo.NextCursor))
	if contentMismatch.Code != http.StatusBadRequest {
		t.Fatalf("content cursor filter mismatch status=%d body=%s", contentMismatch.Code, contentMismatch.Body.String())
	}
}

func TestMetricHistoryEmptyResponseContract(t *testing.T) {
	router := testWorkspaceRouter()
	rec := requestMetricHistory(t, router, "wks_acme", "/api/media-account-matrix/acc_xhs_acme/metric-snapshots")
	var response metricHistoryResponse[model.MediaAccountMetricSnapshot]
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Items == nil || len(response.Items) != 0 || response.PageInfo.Limit != mediametrics.SnapshotDefaultLimit || response.PageInfo.HasMore || response.Window.Field != "capturedAt" || response.EvaluatedAt.IsZero() || response.LatestFreshnessStatus != "missing" {
		t.Fatalf("empty history contract=%s", rec.Body.String())
	}
}

func requestMetricHistory(t *testing.T, router http.Handler, workspaceID, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", workspaceID)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}
