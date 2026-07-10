package service

import (
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestCreationPerformanceUsesLatestFreshMetricsAndPreservesDiagnostics(t *testing.T) {
	now := time.Date(2026, time.July, 10, 12, 0, 0, 0, time.UTC)
	workspaceID := "wks_performance"
	jobs := []model.PublishJob{}
	metrics := []model.ContentMetric{}
	for index := 1; index <= 5; index++ {
		jobID := "job_" + string(rune('0'+index))
		jobs = append(jobs, model.PublishJob{
			ID: jobID, WorkspaceID: workspaceID, ContentID: "cnt_master", ContentVariantID: "variant_1",
			MediaAccountID: "account_1", Status: model.PublishJobSucceeded, ScheduledAt: now.AddDate(0, 0, -index),
		})
	}
	metrics = append(metrics,
		model.ContentMetric{ID: "metric_old", WorkspaceID: workspaceID, PublishJobID: "job_1", CapturedAt: now.Add(-48 * time.Hour), ViewCount: 999, LikeCount: 999},
		model.ContentMetric{ID: "metric_latest", WorkspaceID: workspaceID, PublishJobID: "job_1", CapturedAt: now.Add(-time.Hour), ViewCount: 300, LikeCount: 30, EngagementRate: 0.1},
		model.ContentMetric{ID: "metric_2", WorkspaceID: workspaceID, PublishJobID: "job_2", CapturedAt: now.Add(-2 * time.Hour), ViewCount: 100, LikeCount: 10, EngagementRate: 0.1},
		model.ContentMetric{ID: "metric_3", WorkspaceID: workspaceID, PublishJobID: "job_3", CapturedAt: now.Add(-3 * time.Hour), ViewCount: 200, LikeCount: 20, EngagementRate: 0.1},
		model.ContentMetric{ID: "metric_stale", WorkspaceID: workspaceID, PublishJobID: "job_4", CapturedAt: now.AddDate(0, 0, -8), ViewCount: 5000, LikeCount: 500},
		model.ContentMetric{ID: "metric_other_tenant", WorkspaceID: "wks_other", PublishJobID: "job_5", CapturedAt: now, ViewCount: 10000},
	)
	snapshot := CreationPerformanceSnapshot{
		Jobs: jobs,
		Results: []model.PublishResultRecord{
			{ID: "result_1", WorkspaceID: workspaceID, JobID: "job_1", CreatedAt: now.Add(-30 * time.Minute)},
		},
		Metrics: metrics,
		Variants: []model.ContentVariant{{
			ID: "variant_1", WorkspaceID: workspaceID, MasterContentID: "cnt_master", PlatformID: "platform_1",
			PublishFormatID: "article", MediaAccountID: "account_1", Title: "渠道版本", GenerationRequestID: "generation_variant",
			GenerationRunID: "run_variant", Provenance: map[string]any{"sourceGenerationRequestId": "generation_source"},
		}},
		Generations: []model.GenerationRequest{
			{ID: "generation_source", WorkspaceID: workspaceID, ContentID: "cnt_master", SkillPackageVersionID: "skill_package_v1", SkillID: "skill_1", SkillVersion: "v1", PromptVersion: "prompt_v1", RetrievedKnowledgeIDs: []string{"chunk_1"}, CreatedAt: now.AddDate(0, 0, -10)},
			{ID: "generation_variant", WorkspaceID: workspaceID, ContentID: "cnt_master", AttributionMetadata: map[string]any{"generationMode": "channel_variant"}, CreatedAt: now.AddDate(0, 0, -9)},
		},
		Accounts:  []model.MediaAccount{{ID: "account_1", WorkspaceID: workspaceID, PlatformID: "platform_1", Name: "主账号"}},
		Platforms: []model.MediaPlatform{{ID: "platform_1", Name: "测试平台"}},
	}
	query := model.CreationPerformanceQuery{From: now.AddDate(0, 0, -30), To: now}
	performanceService := CreationPerformanceService{}
	evidence := performanceService.EvidenceFromSnapshot(workspaceID, query, snapshot)
	response := performanceService.Build(query, evidence, now)

	if response.Summary.SampleCount != 5 || response.Summary.MeasuredCount != 4 || response.Summary.MissingCount != 1 || response.Summary.StaleCount != 1 || response.Summary.FreshMeasuredCount != 3 {
		t.Fatalf("unexpected sample diagnostics: %#v", response.Summary)
	}
	if response.Summary.Metrics.AverageViewCount != 200 {
		t.Fatalf("average views = %v, want 200; latest-only/fresh-only aggregation failed", response.Summary.Metrics.AverageViewCount)
	}
	if response.Summary.Metrics.EngagementPerView != 0.1 {
		t.Fatalf("engagement per view = %v, want 0.1", response.Summary.Metrics.EngagementPerView)
	}
	if response.Summary.FreshnessStatus != "mixed" || !response.Summary.ComparisonEligible || response.Summary.Confidence != "medium" {
		t.Fatalf("unexpected eligibility: %#v", response.Summary)
	}
	if len(response.Lineage) != 5 || response.Lineage[0].PublishResultID != "result_1" || response.Lineage[0].MetricSnapshot == nil || response.Lineage[0].MetricSnapshot.ViewCount != 300 {
		t.Fatalf("latest metric lineage is not auditable: %#v", response.Lineage)
	}
	if response.Lineage[0].SourceGenerationRequestID != "generation_source" || response.Lineage[0].VariantGenerationRequestID != "generation_variant" {
		t.Fatalf("generation lineage lost: %#v", response.Lineage[0])
	}
	if len(response.ByKnowledgeEvidence) != 1 || response.ByKnowledgeEvidence[0].Key != "chunk_1" || len(response.ByKnowledgeEvidence[0].Diagnostics) == 0 {
		t.Fatalf("knowledge evidence grouping is incomplete: %#v", response.ByKnowledgeEvidence)
	}
}

func TestCreationPerformanceLegacyAttributionAndMinimumSampleGate(t *testing.T) {
	now := time.Date(2026, time.July, 10, 12, 0, 0, 0, time.UTC)
	attributedAt := now.Add(-time.Hour)
	query := model.CreationPerformanceQuery{From: now.Add(-2 * time.Hour), To: now}
	performanceService := CreationPerformanceService{}
	evidence := performanceService.EvidenceFromSnapshot("wks", query, CreationPerformanceSnapshot{
		Jobs: []model.PublishJob{{
			ID: "legacy_job", WorkspaceID: "wks", ContentID: "content", MediaAccountID: "account", Status: model.PublishJobSucceeded,
			ScheduledAt: now.AddDate(0, 0, -30), AttributionMetadata: map[string]any{"attributedAt": attributedAt.Format(time.RFC3339), "publishFormatId": "legacy_article"},
		}},
		Metrics:     []model.ContentMetric{{ID: "metric", WorkspaceID: "wks", PublishJobID: "legacy_job", CapturedAt: now, ViewCount: 42}},
		Generations: []model.GenerationRequest{{ID: "master_generation", WorkspaceID: "wks", ContentID: "content", PromptVersion: "p1", Status: "succeeded", CreatedAt: now.AddDate(0, 0, -40)}},
		Accounts:    []model.MediaAccount{{ID: "account", WorkspaceID: "wks", PlatformID: "platform"}},
		Platforms:   []model.MediaPlatform{{ID: "platform", Name: "Platform"}},
	})
	response := performanceService.Build(query, evidence, now)
	if len(response.Lineage) != 1 || response.Lineage[0].PublishedAt != attributedAt || response.Lineage[0].PublishFormatID != "legacy_article" {
		t.Fatalf("legacy lineage fallback failed: %#v", response.Lineage)
	}
	if response.Summary.ComparisonEligible || response.Summary.EligibilityReason != "insufficient_fresh_samples" || response.Summary.Confidence != "low" {
		t.Fatalf("minimum sample gate failed: %#v", response.Summary)
	}
}

func TestCreationPerformanceEmptyResponseUsesStableCollections(t *testing.T) {
	now := time.Now().UTC()
	query := model.CreationPerformanceQuery{From: now.AddDate(0, 0, -30), To: now}
	response := (CreationPerformanceService{}).Build(query, nil, now)
	if response.ByVariant == nil || response.ByAccount == nil || response.ByPlatform == nil || response.ByPublishFormat == nil || response.BySkillPackage == nil || response.ByKnowledgeEvidence == nil || response.Lineage == nil {
		t.Fatalf("empty response contains nil collections: %#v", response)
	}
	if response.Summary.Diagnostics == nil || response.Summary.LineageIDs.PublishJobIDs == nil {
		t.Fatalf("empty summary contains nil diagnostics or lineage IDs: %#v", response.Summary)
	}
}
