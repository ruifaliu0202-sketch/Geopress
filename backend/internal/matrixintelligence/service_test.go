package matrixintelligence

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestImportIsTenantScopedIdempotentAndSanitized(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	service := NewService(store)
	now := time.Date(2026, 7, 17, 8, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	watchlist, err := service.CreateWatchlist(ctx, "workspace-a", "user-a", "竞品账号", WatchCompetitorAccount)
	if err != nil {
		t.Fatal(err)
	}
	target, err := service.CreateTarget(ctx, "workspace-a", watchlist.ID, Target{Label: "对照账号", ExternalReference: "external-account-1", PlatformID: "platform-a"})
	if err != nil {
		t.Fatal(err)
	}
	urlTarget, err := service.CreateTarget(ctx, "workspace-a", watchlist.ID, Target{Label: "公开页面", ExternalReference: "https://example.test/account/1?token=secret#detail", PlatformID: "platform-a"})
	if err != nil || urlTarget.ExternalReference != "https://example.test/account/1" {
		t.Fatalf("sanitized target=%#v err=%v", urlTarget, err)
	}
	command := ImportCommand{WorkspaceID: "workspace-a", WatchlistID: watchlist.ID, Source: "manual-file", CaptureMethod: "manual_import", IdempotencyKey: "import-once", RequestedByUserID: "user-a", Observations: []ObservationInput{{TargetID: target.ID, PlatformID: "platform-a", MetricKey: "followers", MetricUnit: "count", MetricValue: 120, AggregationSemantics: "point_in_time", WindowFrom: now.Add(-24 * time.Hour), WindowTo: now, ObservedAt: now, DedupeKey: "row-1", Confidence: "high", Evidence: map[string]any{"title": "公开资料", "cookie": "must disappear"}}}}
	first, err := service.Import(ctx, command)
	if err != nil || first.Replayed || len(first.Observations) != 1 {
		t.Fatalf("first=%#v err=%v", first, err)
	}
	if _, exists := first.Observations[0].Evidence["cookie"]; exists {
		t.Fatalf("unsanitized evidence: %#v", first.Observations[0].Evidence)
	}
	replay, err := service.Import(ctx, command)
	if err != nil || !replay.Replayed || replay.Run.ID != first.Run.ID {
		t.Fatalf("replay=%#v err=%v", replay, err)
	}
	changed := command
	changed.Observations = append([]ObservationInput{}, command.Observations...)
	changed.Observations[0].MetricValue = 121
	if _, err = service.Import(ctx, changed); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("changed import err=%v", err)
	}
	service.now = func() time.Time { return now.Add(10 * 24 * time.Hour) }
	agedReplay, err := service.Import(ctx, command)
	if err != nil || agedReplay.Observations[0].Freshness != "stale" || !agedReplay.Observations[0].FreshnessEvaluatedAt.Equal(now.Add(10*24*time.Hour)) {
		t.Fatalf("aged replay freshness=%#v err=%v", agedReplay.Observations, err)
	}
	other, err := service.ListObservations(ctx, "workspace-b", ObservationFilter{})
	if err != nil || len(other) != 0 {
		t.Fatalf("cross tenant observations=%#v err=%v", other, err)
	}
	if _, err = service.Compare(ctx, "workspace-b", "user-b", first.Observations[0].ID, first.Observations[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross tenant compare err=%v", err)
	}
}

func TestComparisonExplainsCompatibilityFreshnessAndRateBasis(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	service := NewService(store)
	now := time.Date(2026, 7, 17, 8, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	watchlist, _ := service.CreateWatchlist(ctx, "workspace-a", "user-a", "内容对标", WatchCompetitorContent)
	leftTarget, _ := service.CreateTarget(ctx, "workspace-a", watchlist.ID, Target{Label: "A", ExternalReference: "a", PlatformID: "xhs"})
	rightTarget, _ := service.CreateTarget(ctx, "workspace-a", watchlist.ID, Target{Label: "B", ExternalReference: "b", PlatformID: "xhs"})
	windowFrom := now.Add(-24 * time.Hour)
	command := ImportCommand{WorkspaceID: "workspace-a", WatchlistID: watchlist.ID, Source: "partner", CaptureMethod: "partner_api", IdempotencyKey: "pair", Observations: []ObservationInput{
		{TargetID: leftTarget.ID, PlatformID: "xhs", MetricKey: "engagement_rate", MetricUnit: "ratio", MetricValue: .2, AggregationSemantics: "interval", WindowFrom: windowFrom, WindowTo: now, ObservedAt: now, DedupeKey: "a", Confidence: "high"},
		{TargetID: rightTarget.ID, PlatformID: "xhs", MetricKey: "engagement_rate", MetricUnit: "ratio", MetricValue: .1, AggregationSemantics: "interval", WindowFrom: windowFrom, WindowTo: now, ObservedAt: now, DedupeKey: "b", Confidence: "high"},
	}}
	imported, err := service.Import(ctx, command)
	if err != nil {
		t.Fatal(err)
	}
	missingBasis, err := service.Compare(ctx, "workspace-a", "user-a", imported.Observations[0].ID, imported.Observations[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if missingBasis.ComparisonEligible || !slices.Contains(missingBasis.ComparisonReasons, "engagement_rate_basis_missing") || missingBasis.ComparisonScore != nil {
		t.Fatalf("missing basis insight=%#v", missingBasis)
	}

	command.IdempotencyKey = "compatible"
	command.Observations[0].DedupeKey = "a2"
	command.Observations[1].DedupeKey = "b2"
	command.Observations[0].EngagementRateBasis = "views"
	command.Observations[1].EngagementRateBasis = "views"
	compatibleImport, err := service.Import(ctx, command)
	if err != nil {
		t.Fatal(err)
	}
	compatible, err := service.Compare(ctx, "workspace-a", "user-a", compatibleImport.Observations[0].ID, compatibleImport.Observations[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if !compatible.ComparisonEligible || compatible.ComparisonScore == nil || *compatible.ComparisonScore != 1 || compatible.HandoffReference.InsightID != compatible.ID {
		t.Fatalf("compatible insight=%#v", compatible)
	}
	service.now = func() time.Time { return now.Add(10 * 24 * time.Hour) }
	agedInsight, err := service.Compare(ctx, "workspace-a", "user-a", compatibleImport.Observations[0].ID, compatibleImport.Observations[1].ID)
	if err != nil || agedInsight.ID == compatible.ID || agedInsight.ComparisonEligible || !slices.Contains(agedInsight.ComparisonReasons, "evidence_not_fresh") {
		t.Fatalf("aged insight=%#v err=%v", agedInsight, err)
	}
	service.now = func() time.Time { return now }

	command.IdempotencyKey = "stale"
	command.Observations[0].DedupeKey = "a3"
	command.Observations[1].DedupeKey = "b3"
	command.Observations[0].ObservedAt = now.Add(-10 * 24 * time.Hour)
	command.Observations[1].ObservedAt = now.Add(-10 * 24 * time.Hour)
	command.Observations[0].WindowFrom = now.Add(-11 * 24 * time.Hour)
	command.Observations[1].WindowFrom = now.Add(-11 * 24 * time.Hour)
	command.Observations[0].WindowTo = now.Add(-10 * 24 * time.Hour)
	command.Observations[1].WindowTo = now.Add(-10 * 24 * time.Hour)
	staleImport, err := service.Import(ctx, command)
	if err != nil {
		t.Fatal(err)
	}
	stale, err := service.Compare(ctx, "workspace-a", "user-a", staleImport.Observations[0].ID, staleImport.Observations[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if stale.ComparisonEligible || !slices.Contains(stale.ComparisonReasons, "evidence_not_fresh") {
		t.Fatalf("stale insight=%#v", stale)
	}
}

func TestComparisonRejectsWatchlistContextAndSemanticMismatch(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	service := NewService(store)
	now := time.Date(2026, 7, 17, 8, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	first, _ := service.CreateWatchlist(ctx, "w", "u", "热点", WatchHotspot)
	second, _ := service.CreateWatchlist(ctx, "w", "u", "基准", WatchIndustryBenchmark)
	t1, _ := service.CreateTarget(ctx, "w", first.ID, Target{Label: "A", ExternalReference: "a"})
	t2, _ := service.CreateTarget(ctx, "w", second.ID, Target{Label: "B", ExternalReference: "b"})
	importOne := func(watchlistID, key string, target Target, semantics string) Observation {
		result, err := service.Import(ctx, ImportCommand{WorkspaceID: "w", WatchlistID: watchlistID, Source: key, CaptureMethod: "public_feed", IdempotencyKey: key, Observations: []ObservationInput{{TargetID: target.ID, MetricKey: "views", MetricUnit: "count", MetricValue: 10, AggregationSemantics: semantics, WindowFrom: now.Add(-time.Hour), WindowTo: now, ObservedAt: now, DedupeKey: key, Confidence: "high"}}})
		if err != nil {
			t.Fatal(err)
		}
		return result.Observations[0]
	}
	left := importOne(first.ID, "one", t1, "interval")
	right := importOne(second.ID, "two", t2, "cumulative")
	insight, err := service.Compare(ctx, "w", "u", left.ID, right.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, reason := range []string{"watchlist_context_mismatch", "watch_type_mismatch", "aggregation_semantics_mismatch"} {
		if !slices.Contains(insight.ComparisonReasons, reason) {
			t.Fatalf("reasons=%#v", insight.ComparisonReasons)
		}
	}
}
