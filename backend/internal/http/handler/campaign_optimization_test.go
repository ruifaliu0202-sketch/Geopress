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

	"geopress/backend/internal/model"
)

func TestCampaignOptimizationPreviewNoSideEffectsAndReportDriven(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	campaign := seedCampaignOptimizationSource(t, handler)
	before := campaignCopySideEffectsSnapshot(handler)

	rec := getCampaignOptimizationSuggestions(t, router, campaign.ID)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response model.CampaignOptimizationSuggestionsResponse
	decodeCampaignOptimizationSuggestions(t, rec, &response)
	if response.Suggestions == nil || response.Warnings == nil || response.DataReadiness.Warnings == nil {
		t.Fatalf("response collections must be non-null: %#v", response)
	}
	if !response.DataReadiness.HasAttribution || !response.DataReadiness.HasMetricBackedContent {
		t.Fatalf("expected report-backed readiness: %#v", response.DataReadiness)
	}
	assertCampaignOptimizationSuggestion(t, response.Suggestions, model.CampaignOptimizationAddTopic)
	assertCampaignOptimizationSuggestion(t, response.Suggestions, model.CampaignOptimizationReuseTopic)
	assertCampaignOptimizationSuggestion(t, response.Suggestions, model.CampaignOptimizationPauseTopic)
	if suggestion := assertCampaignOptimizationSuggestion(t, response.Suggestions, model.CampaignOptimizationAddTopic); len(suggestion.Evidence) == 0 || !strings.Contains(strings.Join(suggestion.Evidence, "|"), "winnerEngagementRate") {
		t.Fatalf("suggestion should expose metric evidence: %#v", suggestion)
	}

	after := campaignCopySideEffectsSnapshot(handler)
	if after != before {
		t.Fatalf("preview mutated state: before=%#v after=%#v", before, after)
	}
}

func TestCampaignOptimizationPreviewWithoutMetricsReturnsDiagnostic(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	campaign := seedCampaignOptimizationSource(t, handler)
	handler.mu.Lock()
	handler.contentMetrics = nil
	handler.mu.Unlock()

	rec := getCampaignOptimizationSuggestions(t, router, campaign.ID)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response model.CampaignOptimizationSuggestionsResponse
	decodeCampaignOptimizationSuggestions(t, rec, &response)
	if len(response.Suggestions) != 1 || response.Suggestions[0].Action != model.CampaignOptimizationDiagnostic || !response.Suggestions[0].Blocked {
		t.Fatalf("expected only blocked diagnostic without metrics: %#v", response.Suggestions)
	}
}

func TestCampaignOptimizationApplyRequiresConfirmationAndRejectsStale(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	campaign := seedCampaignOptimizationSource(t, handler)
	addSuggestion := fetchCampaignOptimizationSuggestion(t, router, campaign.ID, model.CampaignOptimizationAddTopic)

	rec := postCampaignOptimizationApply(t, router, campaign.ID, addSuggestion.ID, fmt.Sprintf(`{"confirmation":false,"action":%q}`, addSuggestion.Action))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("confirmation status = %d, want %d, body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}

	handler.mu.Lock()
	handler.contentMetrics = nil
	handler.mu.Unlock()
	staleRec := postCampaignOptimizationApply(t, router, campaign.ID, addSuggestion.ID, fmt.Sprintf(`{"confirmation":true,"action":%q}`, addSuggestion.Action))
	if staleRec.Code != http.StatusConflict {
		t.Fatalf("stale status = %d, want %d, body = %s", staleRec.Code, http.StatusConflict, staleRec.Body.String())
	}

	mismatchRouter, mismatchHandler := testWorkspaceRouterWithHandler()
	mismatchCampaign := seedCampaignOptimizationSource(t, mismatchHandler)
	mismatchSuggestion := fetchCampaignOptimizationSuggestion(t, mismatchRouter, mismatchCampaign.ID, model.CampaignOptimizationAddTopic)
	mismatchRec := postCampaignOptimizationApply(t, mismatchRouter, mismatchCampaign.ID, mismatchSuggestion.ID, `{"confirmation":true,"action":"pause_topic"}`)
	if mismatchRec.Code != http.StatusConflict {
		t.Fatalf("mismatch status = %d, want %d, body = %s", mismatchRec.Code, http.StatusConflict, mismatchRec.Body.String())
	}
	unknownRec := postCampaignOptimizationApply(t, mismatchRouter, mismatchCampaign.ID, "opt_missing", `{"confirmation":true,"action":"add_topic"}`)
	if unknownRec.Code != http.StatusConflict {
		t.Fatalf("unknown status = %d, want %d, body = %s", unknownRec.Code, http.StatusConflict, unknownRec.Body.String())
	}
}

func TestCampaignOptimizationApplyAddTopicPlanningOnlyAndSanitizesMetadata(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	campaign := seedCampaignOptimizationSource(t, handler)
	suggestion := fetchCampaignOptimizationSuggestion(t, router, campaign.ID, model.CampaignOptimizationAddTopic)
	before := campaignCopySideEffectsSnapshot(handler)

	rec := postCampaignOptimizationApply(t, router, campaign.ID, suggestion.ID, fmt.Sprintf(`{
		"confirmation": true,
		"action": %q,
		"proposedChange": {"title":"安全延展标题","brief":"只创建规划稿","publishWindowStartAt":"2026-10-10T09:00:00Z","publishWindowEndAt":"2026-10-10T11:00:00Z"},
		"metadata": {"safe":{"label":"keep","report":{"unsafe":true},"contentId":"cnt_leak","items":[{"jobId":"job_leak","name":"keep"}]}},
		"attribution": {"operatorNotes":"确认新增规划"}
	}`, suggestion.Action))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response model.ApplyCampaignOptimizationSuggestionResponse
	decodeCampaignOptimizationApply(t, rec, &response)
	if len(response.CreatedTopics) != 1 || len(response.CreatedCalendarItems) != 1 {
		t.Fatalf("expected one topic and one item: %#v", response)
	}
	topic := response.CreatedTopics[0]
	item := response.CreatedCalendarItems[0]
	if topic.ContentID != "" || item.ContentID != "" || item.PublishScheduleID != "" || item.PublishJobID != "" || item.AssignedUserID != "" || item.Status != model.CampaignCalendarPlanned {
		t.Fatalf("apply retained execution state: topic=%#v item=%#v", topic, item)
	}
	assertMetadataJSONOmits(t, "optimization topic", topic.Metadata, []string{"contentId", "jobId", "cnt_leak", "job_leak", "unsafe"})
	assertOptimizationMetadata(t, item.Metadata, suggestion.ID)

	after := campaignCopySideEffectsSnapshot(handler)
	assertCampaignCopySideEffects(t, before, after, 0, 1, 1)
}

func TestCampaignOptimizationApplyReuseTopicPlanningOnly(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	campaign := seedCampaignOptimizationSource(t, handler)
	suggestion := fetchCampaignOptimizationSuggestion(t, router, campaign.ID, model.CampaignOptimizationReuseTopic)
	before := campaignCopySideEffectsSnapshot(handler)

	rec := postCampaignOptimizationApply(t, router, campaign.ID, suggestion.ID, fmt.Sprintf(`{"confirmation":true,"action":%q,"attribution":{"operatorNotes":"复用高表现结构"}}`, suggestion.Action))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response model.ApplyCampaignOptimizationSuggestionResponse
	decodeCampaignOptimizationApply(t, rec, &response)
	if len(response.CreatedTopics) != 1 || len(response.CreatedCalendarItems) != 1 {
		t.Fatalf("expected one topic and one item: %#v", response)
	}
	if response.CreatedTopics[0].ContentID != "" || response.CreatedCalendarItems[0].ContentID != "" || response.CreatedCalendarItems[0].PublishScheduleID != "" || response.CreatedCalendarItems[0].PublishJobID != "" {
		t.Fatalf("reuse retained execution state: %#v", response)
	}
	after := campaignCopySideEffectsSnapshot(handler)
	assertCampaignCopySideEffects(t, before, after, 0, 1, 1)
}

func TestCampaignOptimizationApplyPauseAndRescheduleArePlanningOnly(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	campaign := seedCampaignOptimizationSource(t, handler)
	pauseSuggestion := fetchCampaignOptimizationSuggestion(t, router, campaign.ID, model.CampaignOptimizationPauseTopic)
	before := campaignCopySideEffectsSnapshot(handler)

	pauseRec := postCampaignOptimizationApply(t, router, campaign.ID, pauseSuggestion.ID, fmt.Sprintf(`{"confirmation":true,"action":%q,"attribution":{"operatorNotes":"暂停低表现后续"}}`, pauseSuggestion.Action))
	if pauseRec.Code != http.StatusOK {
		t.Fatalf("pause status = %d, want %d, body = %s", pauseRec.Code, http.StatusOK, pauseRec.Body.String())
	}
	var pauseResponse model.ApplyCampaignOptimizationSuggestionResponse
	decodeCampaignOptimizationApply(t, pauseRec, &pauseResponse)
	if len(pauseResponse.UpdatedCalendarItems) == 0 {
		t.Fatalf("expected paused rows: %#v", pauseResponse)
	}
	for _, item := range pauseResponse.UpdatedCalendarItems {
		if item.Status != model.CampaignCalendarSkipped || item.ContentID != "" || item.PublishScheduleID != "" || item.PublishJobID != "" {
			t.Fatalf("pause changed non-planning state: %#v", item)
		}
		assertOptimizationMetadata(t, item.Metadata, pauseSuggestion.ID)
	}
	afterPause := campaignCopySideEffectsSnapshot(handler)
	assertCampaignCopySideEffects(t, before, afterPause, 0, 0, 0)

	handler2Router, handler2 := testWorkspaceRouterWithHandler()
	campaign2 := seedCampaignOptimizationRescheduleSource(t, handler2)
	rescheduleSuggestion := fetchCampaignOptimizationSuggestion(t, handler2Router, campaign2.ID, model.CampaignOptimizationRescheduleItem)
	beforeReschedule := campaignCopySideEffectsSnapshot(handler2)
	rescheduleRec := postCampaignOptimizationApply(t, handler2Router, campaign2.ID, rescheduleSuggestion.ID, fmt.Sprintf(`{"confirmation":true,"action":%q,"proposedChange":{"publishWindowStartAt":"2026-10-12T09:00:00Z","publishWindowEndAt":"2026-10-12T11:00:00Z"},"attribution":{"operatorNotes":"调整窗口"}}`, rescheduleSuggestion.Action))
	if rescheduleRec.Code != http.StatusOK {
		t.Fatalf("reschedule status = %d, want %d, body = %s", rescheduleRec.Code, http.StatusOK, rescheduleRec.Body.String())
	}
	var rescheduleResponse model.ApplyCampaignOptimizationSuggestionResponse
	decodeCampaignOptimizationApply(t, rescheduleRec, &rescheduleResponse)
	if len(rescheduleResponse.UpdatedCalendarItems) != 1 || rescheduleResponse.UpdatedCalendarItems[0].Status != model.CampaignCalendarPlanned {
		t.Fatalf("expected one planned row window update: %#v", rescheduleResponse)
	}
	afterReschedule := campaignCopySideEffectsSnapshot(handler2)
	assertCampaignCopySideEffects(t, beforeReschedule, afterReschedule, 0, 0, 0)
}

func TestCampaignOptimizationApplyRequiresOperatorNotesForPauseAndReschedule(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	campaign := seedCampaignOptimizationSource(t, handler)
	pauseSuggestion := fetchCampaignOptimizationSuggestion(t, router, campaign.ID, model.CampaignOptimizationPauseTopic)
	pauseRec := postCampaignOptimizationApply(t, router, campaign.ID, pauseSuggestion.ID, fmt.Sprintf(`{"confirmation":true,"action":%q}`, pauseSuggestion.Action))
	if pauseRec.Code != http.StatusBadRequest {
		t.Fatalf("pause status = %d, want %d, body = %s", pauseRec.Code, http.StatusBadRequest, pauseRec.Body.String())
	}

	rescheduleRouter, rescheduleHandler := testWorkspaceRouterWithHandler()
	rescheduleCampaign := seedCampaignOptimizationRescheduleSource(t, rescheduleHandler)
	rescheduleSuggestion := fetchCampaignOptimizationSuggestion(t, rescheduleRouter, rescheduleCampaign.ID, model.CampaignOptimizationRescheduleItem)
	rescheduleRec := postCampaignOptimizationApply(t, rescheduleRouter, rescheduleCampaign.ID, rescheduleSuggestion.ID, fmt.Sprintf(`{"confirmation":true,"action":%q}`, rescheduleSuggestion.Action))
	if rescheduleRec.Code != http.StatusBadRequest {
		t.Fatalf("reschedule status = %d, want %d, body = %s", rescheduleRec.Code, http.StatusBadRequest, rescheduleRec.Body.String())
	}
}

func TestCampaignOptimizationRulesRequireHighThresholdAndWeakWindowTarget(t *testing.T) {
	summary := model.CampaignReportSummary{
		CampaignID: "cmp_threshold",
		Totals:     model.CampaignAttributionTotals{CampaignAttributionMetricTotals: model.CampaignAttributionMetricTotals{EngagementRate: 0.10}},
		ContentTotals: []model.CampaignContentAttributionTotal{
			{CalendarItemID: "cci_6pct", MetricSnapshotCount: 1, Totals: model.CampaignAttributionMetricTotals{EngagementRate: 0.06, ViewCount: 100, EngagementCount: 6}},
		},
	}
	if winners := campaignOptimizationHighPerformers(summary); len(winners) != 0 {
		t.Fatalf("6%% row should not pass max(5%%, 1.5x avg) threshold: %#v", winners)
	}

	now := time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)
	futureStart := time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)
	futureEnd := futureStart.Add(2 * time.Hour)
	input := campaignReportInput{
		Campaign: model.Campaign{ID: "cmp_no_weak_target", WorkspaceID: "wks_personal"},
		CalendarItems: []model.CampaignCalendarItem{
			{ID: "cci_future_other", WorkspaceID: "wks_personal", CampaignID: "cmp_no_weak_target", Status: model.CampaignCalendarPlanned, PublishWindowStartAt: &futureStart, PublishWindowEndAt: &futureEnd},
		},
		Now: now,
	}
	summary = model.CampaignReportSummary{
		WorkspaceID: "wks_personal",
		CampaignID:  "cmp_no_weak_target",
		AttributionReport: model.CampaignAttributionReportMeta{
			AttributedMetricRowCount: 2,
		},
		TimeWindowTotals: []model.CampaignTimeWindowAttributionTotal{
			{WindowKey: "daily:2026-09-29", WindowStart: time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC), WindowEnd: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC), MetricSnapshotCount: 1, Totals: model.CampaignAttributionMetricTotals{EngagementRate: 0.20}},
			{WindowKey: "daily:2026-09-30", WindowStart: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC), WindowEnd: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), MetricSnapshotCount: 1, Totals: model.CampaignAttributionMetricTotals{EngagementRate: 0.01}},
		},
	}
	if suggestion, ok := campaignOptimizationRescheduleSuggestion(input, summary, input.CalendarItems); ok {
		t.Fatalf("reschedule should not be actionable without weak-window target: %#v", suggestion)
	}
}

func TestCampaignOptimizationDiagnosticsForWeakAmbiguousAndUnattributedData(t *testing.T) {
	base := model.CampaignReportSummary{
		WorkspaceID: "wks_personal",
		CampaignID:  "cmp_quality",
		AttributionReport: model.CampaignAttributionReportMeta{
			AttributedMetricRowCount: 2,
			MetricSnapshotCount:      2,
		},
		AttributionCoverage: model.CampaignAttributionCoverage{
			MetricBackedContentCount: 2,
		},
		ContentTotals: []model.CampaignContentAttributionTotal{
			{CalendarItemID: "cci_win", MetricSnapshotCount: 1, Totals: model.CampaignAttributionMetricTotals{EngagementRate: 0.2, ViewCount: 100, EngagementCount: 20}},
			{CalendarItemID: "cci_low", MetricSnapshotCount: 1, Totals: model.CampaignAttributionMetricTotals{EngagementRate: 0.01, ViewCount: 100, EngagementCount: 1}},
		},
		Totals: model.CampaignAttributionTotals{CampaignAttributionMetricTotals: model.CampaignAttributionMetricTotals{EngagementRate: 0.105, ViewCount: 200, EngagementCount: 21}},
	}
	cases := []struct {
		name    string
		mutate  func(*model.CampaignReportSummary)
		wantTag string
	}{
		{name: "sparse", mutate: func(summary *model.CampaignReportSummary) { summary.AttributionReport.AttributedMetricRowCount = 1 }, wantTag: "attribution_sparse"},
		{name: "stale", mutate: func(summary *model.CampaignReportSummary) { summary.AttributionCoverage.StaleMetricAccountCount = 1 }, wantTag: "stale_metrics"},
		{name: "ambiguous", mutate: func(summary *model.CampaignReportSummary) { summary.AttributionCoverage.AmbiguousMetricMatchCount = 1 }, wantTag: "ambiguous_metrics"},
		{name: "unattributed", mutate: func(summary *model.CampaignReportSummary) { summary.AttributionReport.UnattributedMetricRowCount = 1 }, wantTag: "unattributed_metrics"},
		{name: "warnings", mutate: func(summary *model.CampaignReportSummary) {
			summary.AttributionReport.Warnings = []string{"metric warning"}
		}, wantTag: "report_warnings_present"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			summary := base
			tc.mutate(&summary)
			response := buildCampaignOptimizationSuggestions(campaignOptimizationBuildContext{
				input:   campaignReportInput{Campaign: model.Campaign{ID: summary.CampaignID, WorkspaceID: summary.WorkspaceID}, Now: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)},
				summary: summary,
			})
			if len(response.Suggestions) != 1 || response.Suggestions[0].Action != model.CampaignOptimizationDiagnostic || !response.Suggestions[0].Blocked {
				t.Fatalf("expected blocked diagnostic: %#v", response.Suggestions)
			}
			if !containsWarning(response.Warnings, tc.wantTag) || !containsWarning(response.Suggestions[0].Warnings, tc.wantTag) {
				t.Fatalf("expected warning %s in response=%#v suggestion=%#v", tc.wantTag, response.Warnings, response.Suggestions[0].Warnings)
			}
		})
	}
}

func seedCampaignOptimizationSource(t *testing.T, handler *WorkspaceHandler) model.Campaign {
	t.Helper()
	now := time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)
	futureWeakStart := time.Date(2026, 9, 30, 9, 0, 0, 0, time.UTC)
	futureWeakEnd := futureWeakStart.Add(2 * time.Hour)
	source := model.Campaign{
		ID:              "cmp_optimization",
		WorkspaceID:     "wks_personal",
		Name:            "优化战役",
		Status:          model.CampaignActive,
		Goal:            "提升互动率",
		Products:        []string{"产品A"},
		TargetAudiences: []string{"增长负责人"},
		Channels:        []string{"xiaohongshu"},
		MediaAccountIDs: []string{"acc_xhs_personal"},
		ContentQuota:    8,
		ApprovalPolicy:  "manual",
		SuccessMetrics:  []string{"engagement_rate"},
		Metadata:        map[string]any{},
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	topics := []model.CampaignTopic{
		{ID: "ct_opt_win", WorkspaceID: "wks_personal", CampaignID: source.ID, Title: "高表现选题", Brief: "复用洞察", ContentType: "article", TargetAudience: "增长负责人", FunnelStage: "awareness", Keywords: []string{"增长"}, Status: model.CampaignTopicPublished, ContentID: "cnt_opt_win", Metadata: map[string]any{}, CreatedAt: now, UpdatedAt: now},
		{ID: "ct_opt_low", WorkspaceID: "wks_personal", CampaignID: source.ID, Title: "低表现选题", ContentType: "article", Status: model.CampaignTopicPlanned, ContentID: "cnt_opt_low", Metadata: map[string]any{}, CreatedAt: now, UpdatedAt: now},
	}
	items := []model.CampaignCalendarItem{
		{ID: "cci_opt_win", WorkspaceID: "wks_personal", CampaignID: source.ID, TopicID: "ct_opt_win", ContentID: "cnt_opt_win", PublishScheduleID: "sch_opt_win", PublishJobID: "job_opt_win", MediaAccountID: "acc_xhs_personal", Title: "高表现内容", ContentType: "article", Channel: "xiaohongshu", Status: model.CampaignCalendarPublished, Metadata: map[string]any{}, CreatedAt: now, UpdatedAt: now},
		{ID: "cci_opt_low", WorkspaceID: "wks_personal", CampaignID: source.ID, TopicID: "ct_opt_low", ContentID: "cnt_opt_low", PublishScheduleID: "sch_opt_low", PublishJobID: "job_opt_low", MediaAccountID: "acc_xhs_personal", Title: "低表现内容", ContentType: "article", Channel: "xiaohongshu", Status: model.CampaignCalendarPublished, Metadata: map[string]any{}, CreatedAt: now, UpdatedAt: now},
		{ID: "cci_opt_future_pause", WorkspaceID: "wks_personal", CampaignID: source.ID, TopicID: "ct_opt_low", MediaAccountID: "acc_xhs_personal", Title: "低表现后续", ContentType: "article", Channel: "xiaohongshu", PublishWindowStartAt: &futureWeakStart, PublishWindowEndAt: &futureWeakEnd, Status: model.CampaignCalendarPlanned, Metadata: map[string]any{}, CreatedAt: now, UpdatedAt: now},
		{ID: "cci_opt_future_linked", WorkspaceID: "wks_personal", CampaignID: source.ID, TopicID: "ct_opt_low", ContentID: "cnt_linked", PublishScheduleID: "sch_linked", PublishJobID: "job_linked", MediaAccountID: "acc_xhs_personal", Title: "已链接不能暂停", ContentType: "article", Channel: "xiaohongshu", PublishWindowStartAt: &futureWeakStart, PublishWindowEndAt: &futureWeakEnd, Status: model.CampaignCalendarScheduled, Metadata: map[string]any{}, CreatedAt: now, UpdatedAt: now},
	}
	contents := []model.Content{
		{ID: "cnt_opt_win", WorkspaceID: "wks_personal", Title: "高表现内容", Status: model.ContentPublished, UpdatedAt: now},
		{ID: "cnt_opt_low", WorkspaceID: "wks_personal", Title: "低表现内容", Status: model.ContentPublished, UpdatedAt: now},
		{ID: "cnt_linked", WorkspaceID: "wks_personal", Title: "已链接内容", Status: model.ContentDraft, UpdatedAt: now},
	}
	schedules := []model.PublishSchedule{
		{ID: "sch_opt_win", WorkspaceID: "wks_personal", Name: "高表现发布", ContentID: "cnt_opt_win", MediaAccountID: "acc_xhs_personal", Frequency: model.PublishScheduleOnce, NextRunAt: now.Add(-48 * time.Hour), Enabled: true, CreatedAt: now},
		{ID: "sch_opt_low", WorkspaceID: "wks_personal", Name: "低表现发布", ContentID: "cnt_opt_low", MediaAccountID: "acc_xhs_personal", Frequency: model.PublishScheduleOnce, NextRunAt: now.Add(-24 * time.Hour), Enabled: true, CreatedAt: now},
		{ID: "sch_linked", WorkspaceID: "wks_personal", Name: "已链接发布", ContentID: "cnt_linked", MediaAccountID: "acc_xhs_personal", Frequency: model.PublishScheduleOnce, NextRunAt: futureWeakStart, Enabled: true, CreatedAt: now},
	}
	jobs := []model.PublishJob{
		{ID: "job_opt_win", WorkspaceID: "wks_personal", ScheduleID: "sch_opt_win", ContentID: "cnt_opt_win", MediaAccountID: "acc_xhs_personal", Status: model.PublishJobSucceeded, ScheduledAt: now.Add(-48 * time.Hour)},
		{ID: "job_opt_low", WorkspaceID: "wks_personal", ScheduleID: "sch_opt_low", ContentID: "cnt_opt_low", MediaAccountID: "acc_xhs_personal", Status: model.PublishJobSucceeded, ScheduledAt: now.Add(-24 * time.Hour)},
		{ID: "job_linked", WorkspaceID: "wks_personal", ScheduleID: "sch_linked", ContentID: "cnt_linked", MediaAccountID: "acc_xhs_personal", Status: model.PublishJobQueued, ScheduledAt: futureWeakStart},
	}
	metrics := []model.ContentMetric{
		campaignOptimizationMetric("met_opt_win", "cnt_opt_win", "job_opt_win", "2026-09-29", now.Add(-48*time.Hour), 1000, 1000, 120, 40, 20, 20, 30),
		campaignOptimizationMetric("met_opt_low", "cnt_opt_low", "job_opt_low", "2026-09-30", now.Add(-24*time.Hour), 1000, 1000, 2, 1, 0, 0, 1),
	}
	handler.mu.Lock()
	defer handler.mu.Unlock()
	handler.campaigns = append(handler.campaigns, source)
	handler.campaignTopics = append(handler.campaignTopics, topics...)
	handler.campaignCalendarItems = append(handler.campaignCalendarItems, items...)
	handler.contents = append(handler.contents, contents...)
	handler.schedules = append(handler.schedules, schedules...)
	handler.jobs = append(handler.jobs, jobs...)
	handler.contentMetrics = append(handler.contentMetrics, metrics...)
	return source
}

func seedCampaignOptimizationRescheduleSource(t *testing.T, handler *WorkspaceHandler) model.Campaign {
	t.Helper()
	return seedCampaignOptimizationSource(t, handler)
}

func campaignOptimizationMetric(id string, contentID string, jobID string, metricDate string, capturedAt time.Time, impressions int, views int, likes int, comments int, shares int, favorites int, clicks int) model.ContentMetric {
	return model.ContentMetric{
		ID:              id,
		WorkspaceID:     "wks_personal",
		ContentID:       contentID,
		PublishJobID:    jobID,
		MediaAccountID:  "acc_xhs_personal",
		PlatformID:      "xhs",
		ExternalURL:     "https://example.test/" + id,
		MetricDate:      metricDate,
		CapturedAt:      capturedAt,
		ImpressionCount: impressions,
		ViewCount:       views,
		LikeCount:       likes,
		CommentCount:    comments,
		ShareCount:      shares,
		FavoriteCount:   favorites,
		ClickCount:      clicks,
		CreatedAt:       capturedAt.Add(time.Minute),
		AttributionMetadata: map[string]any{
			"campaignId": sourceCampaignOptimizationID(),
		},
	}
}

func sourceCampaignOptimizationID() string {
	return "cmp_optimization"
}

func getCampaignOptimizationSuggestions(t *testing.T, router http.Handler, campaignID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/campaigns/%s/optimization-suggestions", campaignID), nil)
	setWorkspaceHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func postCampaignOptimizationApply(t *testing.T, router http.Handler, campaignID string, suggestionID string, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/optimization-suggestions/%s/apply", campaignID, suggestionID), bytes.NewBufferString(body))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func fetchCampaignOptimizationSuggestion(t *testing.T, router http.Handler, campaignID string, action model.CampaignOptimizationAction) model.CampaignOptimizationSuggestion {
	t.Helper()
	rec := getCampaignOptimizationSuggestions(t, router, campaignID)
	if rec.Code != http.StatusOK {
		t.Fatalf("suggestions status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var response model.CampaignOptimizationSuggestionsResponse
	decodeCampaignOptimizationSuggestions(t, rec, &response)
	return assertCampaignOptimizationSuggestion(t, response.Suggestions, action)
}

func decodeCampaignOptimizationSuggestions(t *testing.T, rec *httptest.ResponseRecorder, response *model.CampaignOptimizationSuggestionsResponse) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), response); err != nil {
		t.Fatalf("unmarshal optimization suggestions: %v", err)
	}
}

func decodeCampaignOptimizationApply(t *testing.T, rec *httptest.ResponseRecorder, response *model.ApplyCampaignOptimizationSuggestionResponse) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), response); err != nil {
		t.Fatalf("unmarshal optimization apply: %v", err)
	}
}

func assertCampaignOptimizationSuggestion(t *testing.T, items []model.CampaignOptimizationSuggestion, action model.CampaignOptimizationAction) model.CampaignOptimizationSuggestion {
	t.Helper()
	for _, item := range items {
		if item.Action == action && !item.Blocked {
			if !item.PreviewOnly || !item.RequiresConfirmation {
				t.Fatalf("actionable suggestion should be preview-only and confirmed: %#v", item)
			}
			return item
		}
	}
	t.Fatalf("suggestion action %s not found in %#v", action, items)
	return model.CampaignOptimizationSuggestion{}
}

func assertOptimizationMetadata(t *testing.T, metadata map[string]any, suggestionID string) {
	t.Helper()
	value, ok := metadata["optimization"].(map[string]any)
	if !ok {
		t.Fatalf("metadata missing optimization provenance: %#v", metadata)
	}
	if fmt.Sprint(value["suggestionId"]) != suggestionID || fmt.Sprint(value["executionStateChanged"]) != "false" {
		t.Fatalf("unexpected optimization provenance: %#v", value)
	}
}
