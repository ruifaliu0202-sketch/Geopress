package handler

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestBuildCampaignReportSummaryAggregatesAttributionSafely(t *testing.T) {
	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 9, 30, 23, 59, 0, 0, time.UTC)
	input := campaignReportInput{
		Campaign: model.Campaign{
			ID:              "cmp_attr",
			WorkspaceID:     "wks_attr",
			Status:          model.CampaignActive,
			ContentQuota:    7,
			MediaAccountIDs: []string{"acc_xhs", "acc_tt", "acc_empty"},
			StartAt:         &start,
			EndAt:           &end,
		},
		CalendarItems: []model.CampaignCalendarItem{
			campaignReportTestItem("item_xhs", "cmp_attr", "cnt_shared", "acc_xhs", "sch_xhs", "job_xhs", model.CampaignCalendarScheduled),
			campaignReportTestItem("item_tt", "cmp_attr", "cnt_shared", "acc_tt", "sch_tt", "job_tt", model.CampaignCalendarScheduled),
			campaignReportTestItem("item_sched", "cmp_attr", "cnt_sched", "acc_xhs", "sch_sched", "", model.CampaignCalendarPlanned),
			campaignReportTestItem("item_fail", "cmp_attr", "cnt_fail", "acc_tt", "sch_fail", "job_fail", model.CampaignCalendarScheduled),
			campaignReportTestItem("item_missing", "cmp_attr", "cnt_missing", "acc_xhs", "sch_missing", "job_missing", model.CampaignCalendarScheduled),
			campaignReportTestItem("item_overdue", "cmp_attr", "cnt_missing", "acc_xhs", "sch_overdue", "job_overdue", model.CampaignCalendarScheduled),
			campaignReportTestItem("item_other_campaign", "cmp_other", "cnt_other", "acc_xhs", "", "", model.CampaignCalendarPublished),
		},
		Contents: []model.Content{
			campaignReportTestContent("cnt_shared"),
			campaignReportTestContent("cnt_sched"),
			campaignReportTestContent("cnt_fail"),
			campaignReportTestContent("cnt_missing"),
			{ID: "cnt_other_workspace", WorkspaceID: "wks_other", Title: "other"},
		},
		Schedules: []model.PublishSchedule{
			campaignReportTestSchedule("sch_xhs", "cnt_shared", "acc_xhs", start.Add(24*time.Hour)),
			campaignReportTestSchedule("sch_tt", "cnt_shared", "acc_tt", start.Add(25*time.Hour)),
			campaignReportTestSchedule("sch_sched", "cnt_sched", "acc_xhs", start.Add(48*time.Hour)),
			campaignReportTestSchedule("sch_fail", "cnt_fail", "acc_tt", start.Add(72*time.Hour)),
			campaignReportTestSchedule("sch_missing", "cnt_missing", "acc_xhs", start.Add(96*time.Hour)),
			campaignReportTestSchedule("sch_overdue", "cnt_missing", "acc_xhs", start.Add(100*time.Hour)),
		},
		Jobs: []model.PublishJob{
			campaignReportTestJob("job_xhs", "sch_xhs", "cnt_shared", "acc_xhs", model.PublishJobSucceeded, now.Add(-96*time.Hour)),
			campaignReportTestJob("job_tt", "sch_tt", "cnt_shared", "acc_tt", model.PublishJobSucceeded, now.Add(-95*time.Hour)),
			campaignReportTestJob("job_sched", "sch_sched", "cnt_sched", "acc_xhs", model.PublishJobSucceeded, now.Add(-94*time.Hour)),
			campaignReportTestJob("job_fail", "sch_fail", "cnt_fail", "acc_tt", model.PublishJobFailed, now.Add(-93*time.Hour)),
			campaignReportTestJob("job_missing", "sch_missing", "cnt_missing", "acc_xhs", model.PublishJobSucceeded, now.Add(-92*time.Hour)),
			campaignReportTestJob("job_overdue", "sch_missing", "cnt_missing", "acc_xhs", model.PublishJobQueued, now.Add(-49*time.Hour)),
			{ID: "job_other_workspace", WorkspaceID: "wks_other", ScheduleID: "sch_other", ContentID: "cnt_shared", MediaAccountID: "acc_xhs", Status: model.PublishJobSucceeded, ScheduledAt: now.Add(-90 * time.Hour)},
		},
		Accounts: []model.MediaAccount{
			{ID: "acc_xhs", WorkspaceID: "wks_attr", PlatformID: "plt_xhs", Name: "小红书账号", Status: "connected", HealthStatus: "healthy", LastSyncStatus: "succeeded"},
			{ID: "acc_tt", WorkspaceID: "wks_attr", PlatformID: "plt_tt", Name: "头条账号", Status: "connected", HealthStatus: "healthy", LastSyncStatus: "succeeded"},
			{ID: "acc_empty", WorkspaceID: "wks_attr", PlatformID: "plt_xhs", Name: "空账号", Status: "connected"},
		},
		Platforms: []model.MediaPlatform{
			{ID: "plt_xhs", Name: "小红书", Type: "xiaohongshu"},
			{ID: "plt_tt", Name: "头条号", Type: "toutiao"},
		},
		ContentMetrics: []model.ContentMetric{
			campaignReportTestMetric("met_xhs_old", "cnt_shared", "job_xhs", "acc_xhs", "plt_xhs", "2026-09-02", now.Add(-80*time.Hour), 100, 50, 5, 1, 1, 1, 2),
			campaignReportTestMetric("met_xhs_new", "cnt_shared", "job_xhs", "acc_xhs", "plt_xhs", "2026-09-02", now.Add(-79*time.Hour), 120, 60, 6, 2, 1, 1, 3),
			campaignReportTestMetric("met_tt", "cnt_shared", "job_tt", "acc_tt", "plt_tt", "2026-09-03", now.Add(-78*time.Hour), 300, 200, 20, 5, 2, 3, 8),
			campaignReportTestMetric("met_sched", "cnt_sched", "", "acc_xhs", "plt_xhs", "2026-09-04", now.Add(-2*time.Hour), 90, 40, 4, 1, 1, 0, 1),
			campaignReportTestMetric("met_outside", "cnt_shared", "job_xhs", "acc_xhs", "plt_xhs", "2026-10-04", now.Add(-1*time.Hour), 999, 999, 9, 9, 9, 9, 9),
			campaignReportTestMetric("met_other_workspace", "cnt_shared", "job_xhs", "acc_xhs", "plt_xhs", "2026-09-02", now, 999, 999, 9, 9, 9, 9, 9),
			campaignReportTestMetric("met_wrong_job_content", "cnt_other", "job_xhs", "acc_xhs", "plt_xhs", "2026-09-05", now.Add(-3*time.Hour), 999, 999, 9, 9, 9, 9, 9),
			campaignReportTestMetric("met_wrong_job_account", "cnt_shared", "job_xhs", "acc_tt", "plt_tt", "2026-09-05", now.Add(-4*time.Hour), 999, 999, 9, 9, 9, 9, 9),
		},
		Now: now,
	}
	input.ContentMetrics[3].AttributionMetadata = map[string]any{"campaignId": "cmp_attr", "campaignCalendarItemId": "item_sched"}
	input.ContentMetrics[5].WorkspaceID = "wks_other"

	summary := buildCampaignReportSummary(input)

	if summary.CalendarItemCount != 6 || summary.ContentCount != 4 || summary.PublishJobCount != 6 {
		t.Fatalf("unexpected legacy counts: items=%d contents=%d jobs=%d", summary.CalendarItemCount, summary.ContentCount, summary.PublishJobCount)
	}
	if summary.PublishedItemCount != 4 || summary.FailedItemCount != 1 {
		t.Fatalf("unexpected status counts: published=%d failed=%d", summary.PublishedItemCount, summary.FailedItemCount)
	}
	if summary.Totals.MetricSnapshotCount != 3 {
		t.Fatalf("metric snapshot count = %d, want 3", summary.Totals.MetricSnapshotCount)
	}
	if summary.Totals.ViewCount != 300 || summary.Totals.ImpressionCount != 510 || summary.Totals.ClickCount != 12 {
		t.Fatalf("unexpected totals: %#v", summary.Totals)
	}
	if summary.Totals.EngagementCount != 46 {
		t.Fatalf("engagements = %d, want 46", summary.Totals.EngagementCount)
	}
	if math.Abs(summary.Totals.EngagementRate-(46.0/300.0)) > 0.000001 {
		t.Fatalf("engagementRate = %f, want %f", summary.Totals.EngagementRate, 46.0/300.0)
	}
	if summary.MetricTotals["views"] != 300 || summary.MetricTotals["engagements"] != 46 {
		t.Fatalf("legacy metricTotals not populated from content metrics: %#v", summary.MetricTotals)
	}
	if len(summary.PlatformTotals) != 2 || summary.PlatformTotals[0].PlatformID != "plt_tt" || summary.PlatformTotals[0].Totals.ViewCount != 200 {
		t.Fatalf("unexpected platform totals: %#v", summary.PlatformTotals)
	}
	if len(summary.AccountTotals) != 3 {
		t.Fatalf("account totals length = %d, want 3: %#v", len(summary.AccountTotals), summary.AccountTotals)
	}
	assertCampaignReportAccountTotal(t, summary.AccountTotals, "acc_xhs", 100, 3, "fresh")
	assertCampaignReportAccountTotal(t, summary.AccountTotals, "acc_tt", 200, 2, "stale")
	assertCampaignReportAccountTotal(t, summary.AccountTotals, "acc_empty", 0, 0, "missing")
	if len(summary.ContentTotals) != 6 {
		t.Fatalf("content totals length = %d, want 6: %#v", len(summary.ContentTotals), summary.ContentTotals)
	}
	assertCampaignReportContentTotal(t, summary.ContentTotals, "item_xhs", "acc_xhs", 60)
	assertCampaignReportContentTotal(t, summary.ContentTotals, "item_tt", "acc_tt", 200)
	assertCampaignReportContentTotal(t, summary.ContentTotals, "item_sched", "acc_xhs", 40)
	if len(summary.TimeWindowTotals) != 3 {
		t.Fatalf("window totals length = %d, want 3: %#v", len(summary.TimeWindowTotals), summary.TimeWindowTotals)
	}
	if summary.AttributionCoverage.PublishedOrSucceededJobCount != 4 || summary.AttributionCoverage.MetricMissingPublishJobCount != 1 {
		t.Fatalf("unexpected coverage: %#v", summary.AttributionCoverage)
	}
	if summary.AttributionCoverage.StaleMetricAccountCount != 1 || summary.AttributionCoverage.MetricBackedAccountCount != 2 || summary.AttributionCoverage.AmbiguousMetricMatchCount != 2 {
		t.Fatalf("unexpected account coverage: %#v", summary.AttributionCoverage)
	}
	assertCampaignReportRecommendation(t, summary.Recommendations, "campaign.quota_gap")
	assertCampaignReportRecommendation(t, summary.Recommendations, "campaign.metrics_missing")
	assertCampaignReportRecommendation(t, summary.Recommendations, "campaign.metrics_stale")
	assertCampaignReportRecommendationAbsent(t, summary.Recommendations, "campaign.scope_account_no_metrics")
	assertCampaignReportRecommendation(t, summary.Recommendations, "campaign.publish_failure")
	assertCampaignReportRecommendation(t, summary.Recommendations, "campaign.publish_overdue")
}

func TestBuildCampaignReportSummaryPreservesLegacyMetricTotalsWhenNoAttributedMetrics(t *testing.T) {
	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	summary := buildCampaignReportSummary(campaignReportInput{
		Campaign: model.Campaign{ID: "cmp_legacy", WorkspaceID: "wks_attr", Status: model.CampaignActive},
		CampaignMetrics: []model.CampaignMetric{
			{ID: "met_legacy_views", WorkspaceID: "wks_attr", CampaignID: "cmp_legacy", MetricName: "views", MetricValue: 123},
			{ID: "met_legacy_clicks", WorkspaceID: "wks_attr", CampaignID: "cmp_legacy", MetricName: "clicks", MetricValue: 7},
		},
		Now: now,
	})
	if summary.Totals.MetricSnapshotCount != 0 {
		t.Fatalf("unexpected attributed snapshots: %#v", summary.Totals)
	}
	if summary.MetricTotals["views"] != 123 || summary.MetricTotals["clicks"] != 7 {
		t.Fatalf("legacy metric totals were not preserved: %#v", summary.MetricTotals)
	}
}

func TestBuildCampaignReportSummaryRequiresCampaignMetadataForContentAccountFallback(t *testing.T) {
	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 9, 30, 23, 59, 0, 0, time.UTC)
	base := campaignReportInput{
		Campaign: model.Campaign{ID: "cmp_fallback", WorkspaceID: "wks_attr", Status: model.CampaignActive, StartAt: &start, EndAt: &end},
		CalendarItems: []model.CampaignCalendarItem{
			campaignReportTestItem("item_fallback", "cmp_fallback", "cnt_shared", "acc_xhs", "sch_fallback", "job_fallback", model.CampaignCalendarScheduled),
		},
		Contents:  []model.Content{campaignReportTestContent("cnt_shared")},
		Schedules: []model.PublishSchedule{campaignReportTestSchedule("sch_fallback", "cnt_shared", "acc_xhs", start.Add(24*time.Hour))},
		Jobs:      []model.PublishJob{campaignReportTestJob("job_fallback", "sch_fallback", "cnt_shared", "acc_xhs", model.PublishJobSucceeded, now.Add(-72*time.Hour))},
		Accounts:  []model.MediaAccount{{ID: "acc_xhs", WorkspaceID: "wks_attr", PlatformID: "plt_xhs", Name: "小红书账号"}},
		Platforms: []model.MediaPlatform{{ID: "plt_xhs", Name: "小红书", Type: "xiaohongshu"}},
		Now:       now,
	}
	noMetadata := base
	noMetadata.ContentMetrics = []model.ContentMetric{campaignReportTestMetric("met_no_metadata", "cnt_shared", "", "acc_xhs", "plt_xhs", "2026-09-02", now, 100, 50, 1, 1, 1, 1, 1)}
	noMetadataSummary := buildCampaignReportSummary(noMetadata)
	if noMetadataSummary.Totals.MetricSnapshotCount != 0 || noMetadataSummary.AttributionCoverage.AmbiguousMetricMatchCount != 1 {
		t.Fatalf("fallback without metadata should be rejected: totals=%#v coverage=%#v", noMetadataSummary.Totals, noMetadataSummary.AttributionCoverage)
	}
	assertCampaignReportRecommendation(t, noMetadataSummary.Recommendations, "campaign.metrics_missing")

	withMetadata := base
	withMetadata.ContentMetrics = []model.ContentMetric{campaignReportTestMetric("met_with_metadata", "cnt_shared", "", "acc_xhs", "plt_xhs", "2026-09-02", now, 100, 50, 1, 1, 1, 1, 1)}
	withMetadata.ContentMetrics[0].AttributionMetadata = map[string]any{"campaignId": "cmp_fallback", "campaignCalendarItemId": "item_fallback"}
	withMetadataSummary := buildCampaignReportSummary(withMetadata)
	if withMetadataSummary.Totals.MetricSnapshotCount != 1 || withMetadataSummary.AttributionCoverage.MetricMissingPublishJobCount != 0 {
		t.Fatalf("fallback with metadata should satisfy coverage: totals=%#v coverage=%#v", withMetadataSummary.Totals, withMetadataSummary.AttributionCoverage)
	}
	assertCampaignReportRecommendationAbsent(t, withMetadataSummary.Recommendations, "campaign.metrics_missing")
}

func TestBuildCampaignReportSummaryRejectsAmbiguousContentAccountMetric(t *testing.T) {
	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 9, 30, 23, 59, 0, 0, time.UTC)
	input := campaignReportInput{
		Campaign: model.Campaign{ID: "cmp_ambiguous", WorkspaceID: "wks_attr", Status: model.CampaignActive, StartAt: &start, EndAt: &end},
		CalendarItems: []model.CampaignCalendarItem{
			campaignReportTestItem("item_a", "cmp_ambiguous", "cnt_shared", "acc_xhs", "", "", model.CampaignCalendarPublished),
			campaignReportTestItem("item_b", "cmp_ambiguous", "cnt_shared", "acc_xhs", "", "", model.CampaignCalendarPublished),
		},
		Contents:       []model.Content{campaignReportTestContent("cnt_shared")},
		Accounts:       []model.MediaAccount{{ID: "acc_xhs", WorkspaceID: "wks_attr", PlatformID: "plt_xhs", Name: "小红书账号"}},
		Platforms:      []model.MediaPlatform{{ID: "plt_xhs", Name: "小红书", Type: "xiaohongshu"}},
		ContentMetrics: []model.ContentMetric{campaignReportTestMetric("met_ambiguous", "cnt_shared", "", "acc_xhs", "plt_xhs", "2026-09-02", now, 100, 50, 1, 1, 1, 1, 1)},
		Now:            now,
	}

	summary := buildCampaignReportSummary(input)

	if summary.Totals.MetricSnapshotCount != 0 || summary.Totals.ViewCount != 0 {
		t.Fatalf("ambiguous content/account metric should not be counted: %#v", summary.Totals)
	}
	if summary.AttributionCoverage.AmbiguousMetricMatchCount != 1 || summary.AttributionReport.UnattributedMetricRowCount != 1 {
		t.Fatalf("ambiguity not surfaced: coverage=%#v report=%#v", summary.AttributionCoverage, summary.AttributionReport)
	}
}

func TestBuildCampaignReportSummaryEmptyArraysMarshalAsNonNull(t *testing.T) {
	summary := buildCampaignReportSummary(campaignReportInput{
		Campaign: model.Campaign{ID: "cmp_empty", WorkspaceID: "wks_attr", Status: model.CampaignDraft},
		Now:      time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC),
	})
	data, err := json.Marshal(summary)
	if err != nil {
		t.Fatalf("marshal summary: %v", err)
	}
	payload := map[string]any{}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("unmarshal summary: %v", err)
	}
	for _, key := range []string{"platformTotals", "accountTotals", "contentTotals", "timeWindowTotals", "recommendations", "metrics", "rollups"} {
		if _, ok := payload[key].([]any); !ok {
			t.Fatalf("%s = %#v, want JSON array", key, payload[key])
		}
	}
	coverage, ok := payload["attributionCoverage"].(map[string]any)
	if !ok {
		t.Fatalf("coverage missing: %#v", payload["attributionCoverage"])
	}
	if _, ok := coverage["warnings"].([]any); !ok {
		t.Fatalf("coverage warnings = %#v, want JSON array", coverage["warnings"])
	}
	assertCampaignReportRecommendation(t, summary.Recommendations, "campaign.calendar_empty")
}

func campaignReportTestItem(id string, campaignID string, contentID string, accountID string, scheduleID string, jobID string, status model.CampaignCalendarItemStatus) model.CampaignCalendarItem {
	return model.CampaignCalendarItem{
		ID:                id,
		WorkspaceID:       "wks_attr",
		CampaignID:        campaignID,
		ContentID:         contentID,
		PublishScheduleID: scheduleID,
		PublishJobID:      jobID,
		MediaAccountID:    accountID,
		Title:             id,
		Status:            status,
		CreatedAt:         time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
		UpdatedAt:         time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
	}
}

func campaignReportTestContent(id string) model.Content {
	return model.Content{ID: id, WorkspaceID: "wks_attr", Title: id, Status: model.ContentDraft, UpdatedAt: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)}
}

func campaignReportTestSchedule(id string, contentID string, accountID string, nextRunAt time.Time) model.PublishSchedule {
	return model.PublishSchedule{
		ID:             id,
		WorkspaceID:    "wks_attr",
		Name:           id,
		ContentID:      contentID,
		MediaAccountID: accountID,
		Frequency:      model.PublishScheduleOnce,
		NextRunAt:      nextRunAt,
		Enabled:        true,
		CreatedAt:      nextRunAt.Add(-time.Hour),
	}
}

func campaignReportTestJob(id string, scheduleID string, contentID string, accountID string, status model.PublishJobStatus, scheduledAt time.Time) model.PublishJob {
	return model.PublishJob{
		ID:             id,
		WorkspaceID:    "wks_attr",
		ScheduleID:     scheduleID,
		ContentID:      contentID,
		MediaAccountID: accountID,
		Status:         status,
		ScheduledAt:    scheduledAt,
		ExternalURL:    "https://example.test/" + id,
	}
}

func campaignReportTestMetric(id string, contentID string, jobID string, accountID string, platformID string, metricDate string, capturedAt time.Time, impressions int, views int, likes int, comments int, shares int, favorites int, clicks int) model.ContentMetric {
	return model.ContentMetric{
		ID:              id,
		WorkspaceID:     "wks_attr",
		ContentID:       contentID,
		PublishJobID:    jobID,
		MediaAccountID:  accountID,
		PlatformID:      platformID,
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
	}
}

func assertCampaignReportAccountTotal(t *testing.T, items []model.CampaignAccountAttributionTotal, accountID string, views int64, contentCount int, freshness string) {
	t.Helper()
	for _, item := range items {
		if item.MediaAccountID == accountID {
			if item.Totals.ViewCount != views || item.Totals.ContentCount != contentCount || item.DataFreshness != freshness {
				t.Fatalf("account %s total = %#v, want views=%d content=%d freshness=%s", accountID, item, views, contentCount, freshness)
			}
			return
		}
	}
	t.Fatalf("account total %s not found in %#v", accountID, items)
}

func assertCampaignReportContentTotal(t *testing.T, items []model.CampaignContentAttributionTotal, itemID string, accountID string, views int64) {
	t.Helper()
	for _, item := range items {
		if item.CalendarItemID == itemID && item.MediaAccountID == accountID {
			if item.Totals.ViewCount != views {
				t.Fatalf("content total %s/%s = %#v, want views=%d", itemID, accountID, item, views)
			}
			return
		}
	}
	t.Fatalf("content total %s/%s not found in %#v", itemID, accountID, items)
}

func assertCampaignReportRecommendation(t *testing.T, items []model.CampaignRecommendation, ruleID string) {
	t.Helper()
	for _, item := range items {
		if item.RuleID == ruleID {
			if item.Severity == "" || len(item.Evidence) == 0 {
				t.Fatalf("recommendation %s missing explainability fields: %#v", ruleID, item)
			}
			return
		}
	}
	t.Fatalf("recommendation %s not found in %#v", ruleID, items)
}

func assertCampaignReportRecommendationAbsent(t *testing.T, items []model.CampaignRecommendation, ruleID string) {
	t.Helper()
	for _, item := range items {
		if item.RuleID == ruleID {
			t.Fatalf("recommendation %s should be absent, got %#v", ruleID, item)
		}
	}
}
