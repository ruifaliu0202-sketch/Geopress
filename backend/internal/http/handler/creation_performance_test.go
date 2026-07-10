package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestGetCreationPerformanceInMemoryTenantScopedLatestMetrics(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	now := time.Now().UTC()
	variant := model.ContentVariant{
		ID: "variant_performance", WorkspaceID: "wks_personal", MasterContentID: "cnt_2001",
		PlatformID: "plt_xiaohongshu", PublishFormatID: "xiaohongshu_long_article", MediaAccountID: "acc_xhs_personal",
		Title: "个人渠道版本", GenerationRequestID: "gen_variant_performance", GenerationRunID: "run_performance",
		Provenance: map[string]any{"sourceGenerationRequestId": "gen_source_performance"},
	}
	handler.mu.Lock()
	handler.contentVariants = append(handler.contentVariants, variant)
	handler.generations = append(handler.generations,
		model.GenerationRequest{ID: "gen_source_performance", WorkspaceID: "wks_personal", ContentID: "cnt_2001", SkillPackageVersionID: "spv_performance", PromptVersion: "p1", RetrievedKnowledgeIDs: []string{"chunk_performance"}, CreatedAt: now.AddDate(0, 0, -10)},
		model.GenerationRequest{ID: "gen_variant_performance", WorkspaceID: "wks_personal", ContentID: "cnt_2001", AttributionMetadata: map[string]any{"generationMode": "channel_variant"}, CreatedAt: now.AddDate(0, 0, -9)},
	)
	for index := 1; index <= 4; index++ {
		jobID := fmt.Sprintf("job_performance_%d", index)
		handler.jobs = append(handler.jobs, model.PublishJob{
			ID: jobID, WorkspaceID: "wks_personal", ContentID: "cnt_2001", ContentVariantID: variant.ID,
			MediaAccountID: "acc_xhs_personal", Status: model.PublishJobSucceeded, ScheduledAt: now.Add(-time.Duration(index) * time.Hour),
		})
	}
	handler.jobs = append(handler.jobs, model.PublishJob{
		ID: "job_other_tenant", WorkspaceID: "wks_acme", ContentID: "cnt_1001", MediaAccountID: "acc_xhs_acme",
		Status: model.PublishJobSucceeded, ScheduledAt: now.Add(-time.Hour),
	})
	handler.publishResults = append(handler.publishResults, model.PublishResultRecord{ID: "result_performance", WorkspaceID: "wks_personal", JobID: "job_performance_1", CreatedAt: now.Add(-30 * time.Minute)})
	handler.contentMetrics = append(handler.contentMetrics,
		model.ContentMetric{ID: "metric_old", WorkspaceID: "wks_personal", PublishJobID: "job_performance_1", CapturedAt: now.Add(-2 * time.Hour), ViewCount: 999},
		model.ContentMetric{ID: "metric_latest", WorkspaceID: "wks_personal", PublishJobID: "job_performance_1", CapturedAt: now.Add(-time.Hour), ViewCount: 30, LikeCount: 3},
		model.ContentMetric{ID: "metric_2", WorkspaceID: "wks_personal", PublishJobID: "job_performance_2", CapturedAt: now.Add(-time.Hour), ViewCount: 10, LikeCount: 1},
		model.ContentMetric{ID: "metric_3", WorkspaceID: "wks_personal", PublishJobID: "job_performance_3", CapturedAt: now.Add(-time.Hour), ViewCount: 20, LikeCount: 2},
		model.ContentMetric{ID: "metric_other", WorkspaceID: "wks_acme", PublishJobID: "job_other_tenant", CapturedAt: now, ViewCount: 100000},
	)
	handler.mu.Unlock()

	req := httptest.NewRequest(http.MethodGet, "/api/creation-performance?variantId=variant_performance", nil)
	setWorkspaceHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var response model.CreationPerformanceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if response.Summary.SampleCount != 4 || response.Summary.MeasuredCount != 3 || response.Summary.MissingCount != 1 || response.Summary.Metrics.AverageViewCount != 20 {
		t.Fatalf("unexpected tenant aggregate: %#v", response.Summary)
	}
	if !response.Summary.ComparisonEligible || response.Summary.FreshnessStatus != "mixed" {
		t.Fatalf("unexpected eligibility/freshness: %#v", response.Summary)
	}
	if len(response.Lineage) != 4 || response.Lineage[0].MetricID != "metric_latest" || response.Lineage[0].MetricSnapshot == nil || response.Lineage[0].MetricSnapshot.ViewCount != 30 {
		t.Fatalf("latest metric lineage mismatch: %#v", response.Lineage)
	}
	if response.Lineage[0].PublishResultID != "result_performance" || response.Lineage[0].SourceGenerationRequestID != "gen_source_performance" {
		t.Fatalf("result/generation lineage mismatch: %#v", response.Lineage[0])
	}
}

func TestGetCreationPerformanceValidatesWindowAndVariant(t *testing.T) {
	router := testWorkspaceRouter()
	tests := []struct {
		path       string
		wantStatus int
	}{
		{path: "/api/creation-performance?from=not-a-date", wantStatus: http.StatusBadRequest},
		{path: "/api/creation-performance?from=2026-07-10&to=2026-07-01", wantStatus: http.StatusBadRequest},
		{path: "/api/creation-performance?from=2024-01-01&to=2026-01-01", wantStatus: http.StatusBadRequest},
		{path: "/api/creation-performance?variantId=missing", wantStatus: http.StatusNotFound},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, test.path, nil)
			setWorkspaceHeaders(req)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, test.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestGetCreationPerformanceEmptyResponseCollections(t *testing.T) {
	router := testWorkspaceRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/creation-performance", nil)
	setWorkspaceHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	for _, field := range []string{"byVariant", "byAccount", "byPlatform", "byPublishFormat", "bySkillPackage", "byKnowledgeEvidence", "lineage"} {
		if string(raw[field]) == "null" {
			t.Fatalf("%s must be an empty array, body = %s", field, rec.Body.String())
		}
	}
}
