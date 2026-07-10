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

	"geopress/backend/internal/ai"
	"geopress/backend/internal/model"
)

func TestGenerateContentSelectsServerOwnedPerformanceContextAndPersistsProvenance(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	now := time.Now().UTC()
	handler.mu.Lock()
	for index := 0; index < model.CreationPerformanceMinimumFreshSamples; index++ {
		jobID := fmt.Sprintf("job_performance_generation_%d", index)
		handler.jobs = append(handler.jobs, model.PublishJob{
			ID: jobID, WorkspaceID: "wks_acme", ContentID: "cnt_1001", MediaAccountID: "acc_xhs_acme",
			Status: model.PublishJobSucceeded, ScheduledAt: now.Add(-time.Duration(index+1) * time.Hour),
			AttributionMetadata: map[string]any{"publishFormatId": "article", "attributedAt": now.Add(-time.Duration(index+1) * time.Hour).Format(time.RFC3339)},
		})
		handler.contentMetrics = append(handler.contentMetrics, model.ContentMetric{
			ID: fmt.Sprintf("metric_performance_generation_%d", index), WorkspaceID: "wks_acme", ContentID: "cnt_1001",
			PublishJobID: jobID, MediaAccountID: "acc_xhs_acme", PlatformID: "plt_xiaohongshu",
			CapturedAt: now.Add(-time.Duration(index+1) * time.Hour), ViewCount: 100, ImpressionCount: 200, LikeCount: 10, EngagementRate: 0.1,
		})
	}
	previousGenerationCount := len(handler.generations)
	handler.mu.Unlock()

	body := bytes.NewBufferString(`{
		"keywords":["内容增长"],
		"contentType":"article",
		"publishFormatId":"article",
		"platformId":"plt_xiaohongshu",
		"mediaAccountId":"acc_xhs_acme",
		"knowledgeScope":{"mode":"none"},
		"usePerformanceInsights":true,
		"performanceInsights":{"signals":[{"averageViewCount":999999}]}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/contents/generate", body)
	req.Header.Set("Authorization", "Bearer growth-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response generateContentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Trace.Performance.Decision != ai.PerformanceInsightDecisionSelected || len(response.Trace.Performance.Signals) < 3 {
		t.Fatalf("performance trace not selected: %#v", response.Trace.Performance)
	}
	if response.Trace.Performance.Signals[0].Metrics.AverageViewCount != 100 {
		t.Fatalf("client-supplied metrics affected context: %#v", response.Trace.Performance.Signals[0])
	}
	performanceStep, found := generationTraceStepByID(response.Trace, ai.GenerationStagePerformance)
	if !found || performanceStep.Status != "succeeded" || performanceStep.PerformanceInsights == nil {
		t.Fatalf("performance trace step missing: %#v", response.Trace.Steps)
	}
	retrievalIndex := generationTraceStepIndex(response.Trace, ai.GenerationStageRetrieval)
	performanceIndex := generationTraceStepIndex(response.Trace, ai.GenerationStagePerformance)
	if retrievalIndex < 0 || performanceIndex != retrievalIndex+1 {
		t.Fatalf("performance trace must follow knowledge retrieval: %#v", response.Trace.Steps)
	}

	handler.mu.RLock()
	if len(handler.generations) != previousGenerationCount+1 {
		handler.mu.RUnlock()
		t.Fatalf("generation count=%d want=%d", len(handler.generations), previousGenerationCount+1)
	}
	generation := handler.generations[0]
	handler.mu.RUnlock()
	contextValue, ok := generation.AttributionMetadata["performanceInsights"].(ai.PerformanceInsightContext)
	if !ok || contextValue.Decision != ai.PerformanceInsightDecisionSelected || len(contextValue.SelectedAggregateKeys) == 0 {
		t.Fatalf("generation attribution missing selected context: %#v", generation.AttributionMetadata)
	}
	if generation.PromptVersion != ai.PerformancePromptVersion || !strings.Contains(generation.Prompt, "历史表现观察上下文 JSON") || strings.Contains(generation.Prompt, "999999") {
		t.Fatalf("unexpected persisted prompt/version: version=%q prompt=%s", generation.PromptVersion, generation.Prompt)
	}
}

func TestGenerateContentPerformanceNoDataKeepsPromptUnchanged(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	body := bytes.NewBufferString(`{"keywords":["无样本"],"contentType":"article","publishFormatId":"article","platformId":"plt_xiaohongshu","knowledgeScope":{"mode":"none"},"usePerformanceInsights":true}`)
	req := httptest.NewRequest(http.MethodPost, "/api/contents/generate", body)
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response generateContentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Trace.Performance.Decision != ai.PerformanceInsightDecisionNoEligibleData {
		t.Fatalf("no-data decision=%#v", response.Trace.Performance)
	}
	step, found := generationTraceStepByID(response.Trace, ai.GenerationStagePerformance)
	if !found || step.Status != "skipped" || !strings.Contains(step.Summary, "没有符合") {
		t.Fatalf("no-data trace step=%#v", step)
	}
	handler.mu.RLock()
	generation := handler.generations[0]
	handler.mu.RUnlock()
	if generation.PromptVersion != ai.PromptVersion || strings.Contains(generation.Prompt, "历史表现观察上下文 JSON") {
		t.Fatalf("no-data prompt changed: version=%q prompt=%s", generation.PromptVersion, generation.Prompt)
	}
}

func TestContentGenerationRunIdempotencyHashIncludesPerformanceOptIn(t *testing.T) {
	router := testWorkspaceRouter()
	create := func(enabled bool) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"keywords":["幂等表现"],"knowledgeScope":{"mode":"none"},"usePerformanceInsights":%t}`, enabled)
		req := httptest.NewRequest(http.MethodPost, "/api/contents/generation-runs", bytes.NewBufferString(body))
		setWorkspaceJSONHeaders(req)
		req.Header.Set("Idempotency-Key", "performance-opt-in-hash")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	first := create(false)
	if first.Code != http.StatusAccepted {
		t.Fatalf("first status=%d body=%s", first.Code, first.Body.String())
	}
	conflict := create(true)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("opt-in hash conflict status=%d body=%s", conflict.Code, conflict.Body.String())
	}
}

func generationTraceStepByID(trace ai.GenerationTrace, id string) (ai.GenerationTraceStep, bool) {
	for _, step := range trace.Steps {
		if step.ID == id {
			return step, true
		}
	}
	return ai.GenerationTraceStep{}, false
}

func generationTraceStepIndex(trace ai.GenerationTrace, id string) int {
	for index, step := range trace.Steps {
		if step.ID == id {
			return index
		}
	}
	return -1
}
