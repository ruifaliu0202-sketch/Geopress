package matrixanalysis

import (
	"reflect"
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestFollowerDeltaUsesTemporalEndpointAssignments(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	changedAt := now.Add(-90 * time.Minute)
	input := baseInput()
	input.Assignments = []model.MediaAccountAssignment{
		{ID: "as-x", WorkspaceID: "w1", MediaAccountID: "a1", AccountGroup: "X", EffectiveFrom: now.Add(-24 * time.Hour), EffectiveTo: &changedAt},
		{ID: "as-y", WorkspaceID: "w1", MediaAccountID: "a1", AccountGroup: "Y", EffectiveFrom: changedAt},
	}
	input.Snapshots = []model.MediaAccountMetricSnapshot{
		followerSnapshot("s-start", 100, now.Add(-2*time.Hour)),
		followerSnapshot("s-end", 120, now.Add(-time.Hour)),
	}

	result := Build(input, testQuery(now))
	if result.Summary.FollowerDelta == nil || *result.Summary.FollowerDelta != 20 {
		t.Fatalf("summary delta = %v, want 20", result.Summary.FollowerDelta)
	}
	x := aggregateByKey(t, result.ByGroup, "X")
	y := aggregateByKey(t, result.ByGroup, "Y")
	if x.FollowerStart == nil || *x.FollowerStart != 100 || x.FollowerEnd != nil || x.FollowerDelta != nil {
		t.Fatalf("group X endpoints = start %v end %v delta %v", x.FollowerStart, x.FollowerEnd, x.FollowerDelta)
	}
	if y.FollowerStart != nil || y.FollowerEnd == nil || *y.FollowerEnd != 120 || y.FollowerDelta != nil {
		t.Fatalf("group Y endpoints = start %v end %v delta %v", y.FollowerStart, y.FollowerEnd, y.FollowerDelta)
	}
	assertContains(t, x.ComparisonReasons, "follower_assignment_changed")
	assertContains(t, y.ComparisonReasons, "follower_assignment_changed")
}

func TestFollowerResetDoesNotBecomeNegativeGrowth(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	input := baseInput()
	input.Snapshots = []model.MediaAccountMetricSnapshot{
		followerSnapshot("s1", 100, now.Add(-2*time.Hour)),
		followerSnapshotWithReset("s2", 5, now.Add(-time.Hour)),
	}
	result := Build(input, testQuery(now))
	if result.Summary.FollowerDelta != nil {
		t.Fatalf("reset delta = %v, want nil", *result.Summary.FollowerDelta)
	}
	assertContains(t, result.Summary.ComparisonReasons, "follower_counter_reset")
}

func TestContentUsesLatestLifetimeEndpointPerPublication(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	input := baseInput()
	input.Content = []model.ContentMetric{
		contentMetric("old", "job-1", "a1", 10, now.Add(-2*time.Hour), "lifetime_cumulative", ""),
		contentMetric("new", "job-1", "a1", 25, now.Add(-time.Hour), "lifetime_cumulative", ""),
	}
	result := Build(input, testQuery(now))
	if result.Summary.PublicationCount != 1 || result.Summary.ViewCount == nil || *result.Summary.ViewCount != 25 {
		t.Fatalf("publication/view = %d/%v, want 1/25", result.Summary.PublicationCount, result.Summary.ViewCount)
	}
	if !reflect.DeepEqual(result.EvidenceIDs, []string{"new"}) {
		t.Fatalf("evidence = %v", result.EvidenceIDs)
	}
}

func TestRatesStaySeparatedByBasis(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	input := baseInput()
	first := contentMetric("m1", "job-1", "a1", 100, now.Add(-time.Hour), "lifetime_cumulative", "view")
	second := contentMetric("m2", "job-2", "a1", 100, now.Add(-30*time.Minute), "lifetime_cumulative", "impression")
	third := contentMetric("m3", "job-3", "a1", 100, now.Add(-15*time.Minute), "lifetime_cumulative", "platform_reported")
	first.EngagementRate, second.EngagementRate, third.EngagementRate = .1, .3, .9
	input.Content = []model.ContentMetric{first, second, third}
	result := Build(input, testQuery(now))
	if len(result.Summary.EngagementRates) != 2 {
		t.Fatalf("rates = %#v", result.Summary.EngagementRates)
	}
	if result.Summary.EngagementRates[0].Basis != "impression" || result.Summary.EngagementRates[1].Basis != "view" {
		t.Fatalf("rate bases = %#v", result.Summary.EngagementRates)
	}
	assertExcluded(t, result.ExcludedEvidence, "m3", "engagementRate", "platform_reported_basis_not_normalized")
}

func TestRollingMetricIsExcludedAndAuditable(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	input := baseInput()
	input.Content = []model.ContentMetric{
		contentMetric("life", "job-1", "a1", 100, now.Add(-time.Hour), "lifetime_cumulative", ""),
		contentMetric("roll", "job-2", "a1", 400, now.Add(-30*time.Minute), "rolling_window", ""),
	}
	result := Build(input, testQuery(now))
	if result.Summary.ViewCount != nil {
		t.Fatalf("mixed view total = %v, want nil", *result.Summary.ViewCount)
	}
	if result.Summary.RankingEligible || result.Summary.Rank != 0 {
		t.Fatalf("mixed total should not rank: %#v", result.Summary)
	}
	assertContains(t, result.Summary.ComparisonReasons, "non_comparable_view_aggregation")
	assertExcluded(t, result.ExcludedEvidence, "roll", "viewCount", "non_comparable_interval")
	assertExcluded(t, result.ExcludedEvidence, "life", "viewCount", "mixed_aggregation_modes")
}

func TestRankingRequiresTwoFreshViewSamplesAndUsesOnlyViews(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	input := Input{Accounts: []Account{
		{ID: "a1", WorkspaceID: "w1", PlatformID: "p1", Name: "A"},
		{ID: "a2", WorkspaceID: "w1", PlatformID: "p1", Name: "B"},
	}}
	input.Content = []model.ContentMetric{
		contentMetric("a-1", "a-job-1", "a1", 100, now.Add(-time.Hour), "lifetime_cumulative", ""),
		contentMetric("a-2", "a-job-2", "a1", 200, now.Add(-30*time.Minute), "lifetime_cumulative", ""),
		contentMetric("b-1", "b-job-1", "a2", 999, now.Add(-time.Hour), "lifetime_cumulative", ""),
	}
	result := Build(input, testQuery(now))
	a := aggregateByKey(t, result.ByAccount, "a1")
	b := aggregateByKey(t, result.ByAccount, "a2")
	if !a.RankingEligible || a.Rank != 1 {
		t.Fatalf("A rank = eligible %v rank %d", a.RankingEligible, a.Rank)
	}
	if b.RankingEligible || b.Rank != 0 {
		t.Fatalf("B rank = eligible %v rank %d", b.RankingEligible, b.Rank)
	}
	assertContains(t, b.RankingReasons, "ranking_requires_two_fresh_view_samples")
}

func TestEvidenceIsDeterministic(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	input := baseInput()
	input.Content = []model.ContentMetric{
		contentMetric("z", "job-z", "a1", 2, now.Add(-time.Hour), "rolling_window", ""),
		contentMetric("a", "job-a", "a1", 1, now.Add(-time.Hour), "lifetime_cumulative", ""),
	}
	first := Build(input, testQuery(now))
	input.Content[0], input.Content[1] = input.Content[1], input.Content[0]
	second := Build(input, testQuery(now))
	if !reflect.DeepEqual(first.EvidenceIDs, second.EvidenceIDs) || !reflect.DeepEqual(first.ExcludedEvidence, second.ExcludedEvidence) {
		t.Fatalf("evidence changed:\n%#v\n%#v", first, second)
	}
}

func baseInput() Input {
	return Input{Accounts: []Account{{ID: "a1", WorkspaceID: "w1", PlatformID: "p1", Name: "A", PlatformName: "P"}}}
}

func testQuery(now time.Time) Query {
	return Query{WorkspaceID: "w1", From: now.Add(-24 * time.Hour), To: now, EvaluatedAt: now}
}

func followerSnapshot(id string, count int, at time.Time) model.MediaAccountMetricSnapshot {
	return model.MediaAccountMetricSnapshot{ID: id, WorkspaceID: "w1", MediaAccountID: "a1", PlatformID: "p1", FollowerCount: count, CapturedAt: at,
		RawMetrics: map[string]any{"normalization": map[string]any{"metricCoverage": map[string]any{"followerCount": "observed"}, "aggregationMode": map[string]any{"followerCount": "point_in_time"}}}}
}

func followerSnapshotWithReset(id string, count int, at time.Time) model.MediaAccountMetricSnapshot {
	item := followerSnapshot(id, count, at)
	item.RawMetrics["normalization"].(map[string]any)["resetDetected"] = true
	return item
}

func contentMetric(id, jobID, accountID string, views int, at time.Time, mode, rateBasis string) model.ContentMetric {
	coverage := map[string]any{"viewCount": "observed"}
	aggregation := map[string]any{"viewCount": mode}
	if rateBasis != "" {
		coverage["engagementRate"] = "observed"
		aggregation["engagementRate"] = mode
	}
	return model.ContentMetric{ID: id, WorkspaceID: "w1", PublishJobID: jobID, MediaAccountID: accountID, PlatformID: "p1", ViewCount: views, CapturedAt: at,
		AttributionMetadata: map[string]any{"normalization": map[string]any{"metricCoverage": coverage, "aggregationMode": aggregation, "engagementRateBasis": rateBasis}}}
}

func aggregateByKey(t *testing.T, items []Aggregate, key string) Aggregate {
	t.Helper()
	for _, item := range items {
		if item.Key == key {
			return item
		}
	}
	t.Fatalf("aggregate %q missing in %#v", key, items)
	return Aggregate{}
}

func assertContains(t *testing.T, values []string, wanted string) {
	t.Helper()
	for _, value := range values {
		if value == wanted {
			return
		}
	}
	t.Fatalf("%q missing in %v", wanted, values)
}

func assertExcluded(t *testing.T, values []ExcludedEvidence, evidenceID, metric, reason string) {
	t.Helper()
	for _, value := range values {
		if value.EvidenceID == evidenceID && value.Metric == metric && value.Reason == reason {
			return
		}
	}
	t.Fatalf("excluded evidence %s/%s/%s missing in %#v", evidenceID, metric, reason, values)
}
