package mediametrics

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"geopress/backend/internal/model"
)

func TestMetricHistoryQueryValidationAndCursorFilterDigest(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	query, err := ParseContentQuery(url.Values{
		"from": {"2026-07-01"}, "to": {"2026-07-17"}, "limit": {"25"}, "platformId": {"plt_xhs"},
	}, now)
	if err != nil || query.FromDate != "2026-07-01" || query.ToDate != "2026-07-17" || query.Limit != 25 {
		t.Fatalf("parse content query=%#v err=%v", query, err)
	}
	cursor := EncodeContentCursor(query.FilterDigest, ContentPosition{MetricDate: "2026-07-10", CapturedAt: now, ID: "metric-2"})
	values := url.Values{"from": {"2026-07-01"}, "to": {"2026-07-17"}, "limit": {"10"}, "platformId": {"plt_xhs"}, "cursor": {cursor}}
	continued, err := ParseContentQuery(values, now)
	if err != nil || continued.After == nil || continued.After.ID != "metric-2" {
		t.Fatalf("cursor continuation=%#v err=%v", continued, err)
	}
	values.Set("platformId", "plt_other")
	if _, err = ParseContentQuery(values, now); err == nil {
		t.Fatal("cursor was accepted under different filters")
	}
	for _, values := range []url.Values{
		{"from": {"bad-date"}},
		{"from": {"2025-01-01"}, "to": {"2026-07-17"}},
		{"limit": {"0"}},
		{"limit": {"501"}},
		{"cursor": {"not-base64"}},
	} {
		if _, err = ParseContentQuery(values, now); err == nil {
			t.Fatalf("invalid query accepted: %#v", values)
		}
	}
}

func TestDefaultHistoryWindowIncludesToday(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	content, err := ParseContentQuery(url.Values{}, now)
	if err != nil {
		t.Fatal(err)
	}
	if content.FromDate != "2026-04-19" || content.ToDate != "2026-07-17" {
		t.Fatalf("default content window=%s..%s, want 2026-04-19..2026-07-17", content.FromDate, content.ToDate)
	}
	snapshot, err := ParseSnapshotQuery(url.Values{}, "account-1", now)
	if err != nil {
		t.Fatal(err)
	}
	wantFrom := time.Date(2026, 4, 19, 0, 0, 0, 0, time.UTC)
	if !snapshot.From.Equal(wantFrom) || snapshot.To.Format("2006-01-02") != "2026-07-17" {
		t.Fatalf("default snapshot window=%s..%s, want %s..2026-07-17", snapshot.From, snapshot.To, wantFrom)
	}
}

func TestStableInMemoryContentPaginationIncludesDateBoundaries(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	query, err := ParseContentQuery(url.Values{"from": {"2026-07-10"}, "to": {"2026-07-17"}, "limit": {"2"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	items := []model.ContentMetric{
		{ID: "metric-a", WorkspaceID: "wks", MetricDate: "2026-07-17", CapturedAt: now},
		{ID: "metric-b", WorkspaceID: "wks", MetricDate: "2026-07-17", CapturedAt: now},
		{ID: "metric-c", WorkspaceID: "wks", MetricDate: "2026-07-10", CapturedAt: now.Add(-time.Hour)},
		{ID: "metric-out", WorkspaceID: "wks", MetricDate: "2026-07-09", CapturedAt: now},
	}
	first := PaginateContent(items, "wks", query)
	if !first.HasMore || len(first.Items) != 2 || first.Items[0].ID != "metric-b" || first.Items[1].ID != "metric-a" {
		t.Fatalf("first page=%#v", first)
	}
	query.After = ptr(contentPosition(first.Items[len(first.Items)-1]))
	second := PaginateContent(items, "wks", query)
	if second.HasMore || len(second.Items) != 1 || second.Items[0].ID != "metric-c" {
		t.Fatalf("second page=%#v", second)
	}
}

func TestNormalizeContentMissingTrueZeroPartialRateAndAggregation(t *testing.T) {
	legacy := NormalizeContentMetric(model.ContentMetric{ImpressionCount: 99, ViewCount: 0})
	if legacy.ImpressionCount.Status != StatusObserved || legacy.ImpressionCount.Value == nil || legacy.ViewCount.Status != StatusUnavailable || legacy.ViewCount.Value != nil {
		t.Fatalf("legacy direct metrics=%#v", legacy)
	}
	metadata := map[string]any{"normalization": map[string]any{
		"metricCoverage": map[string]any{
			"impressionCount": "observed", "viewCount": "observed", "likeCount": "observed", "commentCount": "observed",
			"shareCount": "unavailable", "favoriteCount": "unavailable", "clickCount": "unavailable", "engagementRate": "unavailable",
		},
		"aggregationMode": map[string]any{
			"impressionCount": "lifetime_cumulative", "viewCount": "lifetime_cumulative", "likeCount": "lifetime_cumulative", "commentCount": "lifetime_cumulative",
		},
		"engagementRateBasis": "unknown",
	}}
	normalized := NormalizeContentMetric(model.ContentMetric{ImpressionCount: 100, ViewCount: 50, LikeCount: 0, CommentCount: 2, AttributionMetadata: metadata})
	if normalized.LikeCount.Value == nil || *normalized.LikeCount.Value != 0 || normalized.LikeCount.Status != StatusObserved {
		t.Fatalf("true zero was not observed: %#v", normalized.LikeCount)
	}
	if normalized.EngagementCompleteness != "partial" || normalized.EngagementCount.Value == nil || *normalized.EngagementCount.Value != 2 {
		t.Fatalf("partial engagement=%#v", normalized)
	}
	if normalized.EngagementCount.AggregationMode != AggregationLifetime {
		t.Fatalf("shared aggregation=%q", normalized.EngagementCount.AggregationMode)
	}
	if normalized.EngagementRate.Status != StatusDerived || normalized.EngagementRate.Basis != "view" {
		t.Fatalf("derived rate=%#v", normalized.EngagementRate)
	}
}

func TestNormalizeContentCompleteEngagementAndUnknownAggregationConflict(t *testing.T) {
	coverage := map[string]any{}
	aggregation := map[string]any{}
	for _, key := range []string{"likeCount", "commentCount", "shareCount", "favoriteCount", "clickCount"} {
		coverage[key] = "observed"
		aggregation[key] = "lifetime_cumulative"
	}
	metadata := map[string]any{"normalization": map[string]any{"metricCoverage": coverage, "aggregationMode": aggregation}}
	complete := NormalizeContentMetric(model.ContentMetric{LikeCount: 1, CommentCount: 2, ShareCount: 3, FavoriteCount: 4, ClickCount: 5, AttributionMetadata: metadata})
	if complete.EngagementCompleteness != "complete" || complete.EngagementCount.Value == nil || *complete.EngagementCount.Value != 15 || complete.EngagementCount.AggregationMode != AggregationLifetime {
		t.Fatalf("complete engagement=%#v", complete)
	}
	aggregation["clickCount"] = "period_delta"
	conflict := NormalizeContentMetric(model.ContentMetric{LikeCount: 1, CommentCount: 2, ShareCount: 3, FavoriteCount: 4, ClickCount: 5, AttributionMetadata: metadata})
	if conflict.EngagementCount.AggregationMode != AggregationUnknown {
		t.Fatalf("incompatible aggregation was compared: %q", conflict.EngagementCount.AggregationMode)
	}
}

func TestNormalizeXHSCombinedMetricDoesNotSplitTotals(t *testing.T) {
	snapshot := model.MediaAccountMetricSnapshot{
		TotalLikeCount: 0, TotalFavoriteCount: 0,
		RawMetrics: map[string]any{
			"likedAndFavoritedCount": float64(42),
			"normalization": map[string]any{
				"metricCoverage":  map[string]any{"likedAndFavoritedCount": "observed", "totalLikeCount": "unavailable", "totalFavoriteCount": "unavailable"},
				"aggregationMode": map[string]any{"likedAndFavoritedCount": "lifetime_cumulative"},
			},
		},
	}
	normalized := NormalizeAccountSnapshot(snapshot)
	if normalized.LikedAndFavoritedCount.Value == nil || *normalized.LikedAndFavoritedCount.Value != 42 || normalized.LikedAndFavoritedCount.AggregationMode != AggregationLifetime {
		t.Fatalf("combined metric=%#v", normalized.LikedAndFavoritedCount)
	}
	if normalized.TotalLikeCount.Value != nil || normalized.TotalFavoriteCount.Value != nil {
		t.Fatalf("combined metric was split: %#v", normalized)
	}
}

func TestEvidenceSanitizationIsUTF8AndPageBounded(t *testing.T) {
	hugeKey := strings.Repeat("超长键", 2000)
	hugeValue := strings.Repeat("矩阵证据", 1000)
	items := make([]model.ContentMetric, 500)
	for index := range items {
		items[index] = model.ContentMetric{
			ID: "metric", RawMetrics: map[string]any{hugeKey: hugeValue, "token": "secret", "safe": hugeValue},
			AttributionMetadata: map[string]any{"normalization": map[string]any{"metricCoverage": map[string]any{"viewCount": "observed"}}, "cookie": "secret"},
		}
	}
	prepared := PrepareContentPage(items)
	evidence := make([]any, 0, len(prepared)*2)
	for _, item := range prepared {
		evidence = append(evidence, item.AttributionMetadata, item.RawMetrics)
		if _, ok := item.RawMetrics["token"]; ok {
			t.Fatal("sensitive evidence survived sanitization")
		}
		for key := range item.RawMetrics {
			if len([]rune(key)) > 128 {
				t.Fatalf("evidence key was not bounded: %d runes", len([]rune(key)))
			}
		}
	}
	encoded, err := json.Marshal(evidence)
	if err != nil || !utf8.Valid(encoded) {
		t.Fatalf("evidence JSON invalid utf8 err=%v", err)
	}
	if len(encoded) > EvidencePageBudgetBytes {
		t.Fatalf("evidence JSON=%d exceeds budget=%d", len(encoded), EvidencePageBudgetBytes)
	}
}
