package service

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/model"
)

func TestPerformanceInsightSelectorFiltersTenantAndRanksTargetDimensions(t *testing.T) {
	now := time.Date(2026, time.July, 10, 12, 0, 0, 0, time.UTC)
	evidence := performanceInsightEvidence("wks_target", "account_target", "platform_target", "article", "skill_v1", []string{"chunk_target"}, 3, 100, now)
	evidence = append(evidence, performanceInsightEvidence("wks_target", "account_other", "platform_other", "image_note", "skill_other", nil, 3, 900, now)...)
	evidence = append(evidence, performanceInsightEvidence("wks_other", "account_target", "platform_target", "article", "skill_v1", []string{"chunk_target"}, 3, 10000, now)...)

	context := (PerformanceInsightSelector{}).Select(PerformanceInsightSelectionCommand{
		WorkspaceID: "wks_target", Requested: true, PlatformID: "platform_target", PublishFormatID: "article",
		MediaAccountID: "account_target", SkillPackageVersionID: "skill_v1", KnowledgeEvidenceIDs: []string{"chunk_target"},
		Evidence: evidence, Now: now,
	})
	if context.Decision != ai.PerformanceInsightDecisionSelected || len(context.Signals) != PerformanceInsightMaxGroups {
		t.Fatalf("unexpected selection: %#v", context)
	}
	wantKeys := []string{"account:account_target", "platform:platform_target", "publishFormat:article", "skillPackage:skill_v1"}
	for index, want := range wantKeys {
		if context.SelectedAggregateKeys[index] != want {
			t.Fatalf("selected keys = %#v, want priority prefix %#v", context.SelectedAggregateKeys, wantKeys)
		}
		if context.Signals[index].Metrics.AverageViewCount != 100 {
			t.Fatalf("cross-tenant or irrelevant evidence affected signal: %#v", context.Signals[index])
		}
	}
}

func TestPerformanceInsightSelectorExcludesLowSamplesAndSupportsOptOut(t *testing.T) {
	now := time.Now().UTC()
	lowSample := performanceInsightEvidence("wks", "account", "platform", "article", "", nil, 2, 100, now)
	selector := PerformanceInsightSelector{}
	context := selector.Select(PerformanceInsightSelectionCommand{
		WorkspaceID: "wks", Requested: true, PlatformID: "platform", PublishFormatID: "article", MediaAccountID: "account", Evidence: lowSample, Now: now,
	})
	if context.Decision != ai.PerformanceInsightDecisionNoEligibleData || len(context.Signals) != 0 || context.Reason != "no_comparison_eligible_target_groups" {
		t.Fatalf("low sample data must not be selected: %#v", context)
	}
	stale := performanceInsightEvidence("wks", "account", "platform", "article", "", nil, 3, 100, now)
	for index := range stale {
		stale[index].Metric.CapturedAt = now.AddDate(0, 0, -8-index)
	}
	context = selector.Select(PerformanceInsightSelectionCommand{
		WorkspaceID: "wks", Requested: true, PlatformID: "platform", PublishFormatID: "article", MediaAccountID: "account", Evidence: stale, Now: now,
	})
	if context.Decision != ai.PerformanceInsightDecisionNoEligibleData || len(context.Signals) != 0 {
		t.Fatalf("stale samples must not be selected: %#v", context)
	}
	context = selector.Select(PerformanceInsightSelectionCommand{
		WorkspaceID: "wks", Requested: false, PlatformID: "platform", Evidence: performanceInsightEvidence("wks", "account", "platform", "article", "", nil, 4, 100, now), Now: now,
	})
	if context.Decision != ai.PerformanceInsightDecisionDisabled || context.Reason != "request_opt_out" || len(context.Signals) != 0 {
		t.Fatalf("opt-out must remain unchanged: %#v", context)
	}
}

func TestPerformanceInsightSelectorBoundsGroupsEvidenceAndSerializedContext(t *testing.T) {
	now := time.Now().UTC()
	knowledgeIDs := make([]string, 0, 20)
	for index := 0; index < 20; index++ {
		knowledgeIDs = append(knowledgeIDs, fmt.Sprintf("chunk_%02d_%s", index, string(make([]byte, 200))))
	}
	evidence := performanceInsightEvidence("wks", "account", "platform", "article", "skill_v1", knowledgeIDs, 6, 120, now)
	context := (PerformanceInsightSelector{}).Select(PerformanceInsightSelectionCommand{
		WorkspaceID: "wks", Requested: true, PlatformID: "platform", PublishFormatID: "article", MediaAccountID: "account",
		SkillPackageVersionID: "skill_v1", KnowledgeEvidenceIDs: knowledgeIDs, Evidence: evidence, Now: now,
	})
	if context.Decision != ai.PerformanceInsightDecisionSelected || len(context.Signals) > PerformanceInsightMaxGroups {
		t.Fatalf("group bound failed: %#v", context)
	}
	evidenceIDCount := 0
	for _, signal := range context.Signals {
		evidenceIDCount += len(signal.Evidence.PublishJobIDs) + len(signal.Evidence.MetricIDs) + len(signal.Evidence.ContentVariantIDs) + len(signal.Evidence.SourceGenerationRequestIDs) + len(signal.Evidence.RetrievedKnowledgeEvidenceIDs)
	}
	if evidenceIDCount > PerformanceInsightMaxEvidenceIDs {
		t.Fatalf("global evidence bound = %d, want <= %d", evidenceIDCount, PerformanceInsightMaxEvidenceIDs)
	}
	serialized, err := json.Marshal(context)
	if err != nil {
		t.Fatalf("marshal context: %v", err)
	}
	if len(serialized) != context.SerializedBytes || len(serialized) > PerformanceInsightMaxSerializedBytes {
		t.Fatalf("serialized size actual=%d recorded=%d limit=%d", len(serialized), context.SerializedBytes, PerformanceInsightMaxSerializedBytes)
	}
}

func TestPerformanceInsightSelectorNoDataAndLookupFallback(t *testing.T) {
	now := time.Now().UTC()
	selector := PerformanceInsightSelector{}
	noData := selector.Select(PerformanceInsightSelectionCommand{WorkspaceID: "wks", Requested: true, Now: now})
	if noData.Decision != ai.PerformanceInsightDecisionNoEligibleData || noData.Reason != "no_tenant_performance_evidence" || noData.Signals == nil || noData.Guidance == nil {
		t.Fatalf("no-data fallback is unstable: %#v", noData)
	}
	unavailable := selector.Select(PerformanceInsightSelectionCommand{WorkspaceID: "wks", Requested: true, LookupUnavailable: true, Now: now})
	if unavailable.Decision != ai.PerformanceInsightDecisionNoEligibleData || unavailable.Reason != "performance_lookup_unavailable" {
		t.Fatalf("lookup fallback is unstable: %#v", unavailable)
	}
}

func performanceInsightEvidence(workspaceID string, accountID string, platformID string, publishFormatID string, skillPackageVersionID string, knowledgeIDs []string, count int, views int, now time.Time) []model.CreationPerformanceEvidence {
	items := make([]model.CreationPerformanceEvidence, 0, count)
	for index := 0; index < count; index++ {
		metric := model.ContentMetric{
			ID: fmt.Sprintf("metric_%s_%s_%d", workspaceID, accountID, index), WorkspaceID: workspaceID,
			PublishJobID: fmt.Sprintf("job_%s_%s_%d", workspaceID, accountID, index), CapturedAt: now.Add(-time.Duration(index+1) * time.Hour),
			ViewCount: views, ImpressionCount: views * 2, LikeCount: views / 10, EngagementRate: 0.1,
		}
		items = append(items, model.CreationPerformanceEvidence{
			WorkspaceID: workspaceID,
			Lineage: model.CreationPerformanceLineage{
				PublishJobID: metric.PublishJobID, PublishedAt: now.Add(-time.Duration(index+1) * time.Hour), ContentID: fmt.Sprintf("content_%s_%d", workspaceID, index),
				ContentVariantID: fmt.Sprintf("variant_%s_%d", workspaceID, index), SourceGenerationRequestID: fmt.Sprintf("generation_%s_%d", workspaceID, index),
				SkillPackageVersionID: skillPackageVersionID, RetrievedKnowledgeIDs: append([]string(nil), knowledgeIDs...),
				MediaAccountID: accountID, MediaAccountLabel: accountID, PlatformID: platformID, PlatformLabel: platformID, PublishFormatID: publishFormatID,
			},
			Metric: &metric,
		})
	}
	return items
}
