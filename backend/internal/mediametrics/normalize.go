package mediametrics

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"geopress/backend/internal/model"
)

const (
	StatusObserved    = "observed"
	StatusDerived     = "derived"
	StatusUnavailable = "unavailable"

	AggregationLifetime = "lifetime_cumulative"
	AggregationRolling  = "rolling_window"
	AggregationDelta    = "period_delta"
	AggregationPoint    = "point_in_time"
	AggregationUnknown  = "unknown"
)

func NormalizeAccountSnapshot(item model.MediaAccountMetricSnapshot) model.NormalizedAccountMetrics {
	normalization := normalizationMetadata(item.RawMetrics)
	combinedValue, combinedPresent := numericValue(item.RawMetrics["likedAndFavoritedCount"])
	return model.NormalizedAccountMetrics{
		FollowerCount:          normalizedFlatValue(float64(item.FollowerCount), "followerCount", normalization),
		FollowingCount:         normalizedFlatValue(float64(item.FollowingCount), "followingCount", normalization),
		ContentCount:           normalizedFlatValue(float64(item.ContentCount), "contentCount", normalization),
		TotalLikeCount:         normalizedFlatValue(float64(item.TotalLikeCount), "totalLikeCount", normalization),
		TotalFavoriteCount:     normalizedFlatValue(float64(item.TotalFavoriteCount), "totalFavoriteCount", normalization),
		TotalCommentCount:      normalizedFlatValue(float64(item.TotalCommentCount), "totalCommentCount", normalization),
		TotalShareCount:        normalizedFlatValue(float64(item.TotalShareCount), "totalShareCount", normalization),
		LikedAndFavoritedCount: normalizedRawValue(combinedValue, combinedPresent, "likedAndFavoritedCount", normalization),
		EngagementRate:         normalizedRateValue(item.EngagementRate, "engagementRate", normalization),
	}
}

func NormalizeContentMetric(item model.ContentMetric) model.NormalizedContentMetrics {
	normalization := normalizationMetadata(item.AttributionMetadata)
	result := model.NormalizedContentMetrics{
		ImpressionCount: normalizedFlatValue(float64(item.ImpressionCount), "impressionCount", normalization),
		ViewCount:       normalizedFlatValue(float64(item.ViewCount), "viewCount", normalization),
		LikeCount:       normalizedFlatValue(float64(item.LikeCount), "likeCount", normalization),
		CommentCount:    normalizedFlatValue(float64(item.CommentCount), "commentCount", normalization),
		ShareCount:      normalizedFlatValue(float64(item.ShareCount), "shareCount", normalization),
		FavoriteCount:   normalizedFlatValue(float64(item.FavoriteCount), "favoriteCount", normalization),
		ClickCount:      normalizedFlatValue(float64(item.ClickCount), "clickCount", normalization),
	}
	interactions := []model.NormalizedMetricValue{result.LikeCount, result.CommentCount, result.ShareCount, result.FavoriteCount, result.ClickCount}
	var engagement float64
	available := 0
	for _, metric := range interactions {
		if metric.Value != nil && metric.Status != StatusUnavailable {
			engagement += *metric.Value
			available++
		}
	}
	result.EngagementCompleteness = "partial"
	if available == len(interactions) {
		result.EngagementCompleteness = "complete"
	}
	if available > 0 {
		reason := "derived_from_partial_interactions"
		if result.EngagementCompleteness == "complete" {
			reason = "derived_from_complete_interactions"
		}
		result.EngagementCount = metricValue(engagement, StatusDerived, reason, "likeCount+commentCount+shareCount+favoriteCount+clickCount", sharedAggregation(interactions), "")
	} else {
		result.EngagementCount = unavailableMetric("interaction_metrics_unavailable", "likeCount+commentCount+shareCount+favoriteCount+clickCount", AggregationUnknown, "")
	}
	result.EngagementRate = normalizedRateValue(item.EngagementRate, "engagementRate", normalization)
	if result.EngagementRate.Status == StatusUnavailable && result.EngagementCount.Value != nil {
		result.EngagementRate = deriveEngagementRate(result.EngagementCount, result.ViewCount, result.ImpressionCount)
	}
	return result
}

func sharedAggregation(metrics []model.NormalizedMetricValue) string {
	shared := ""
	for _, metric := range metrics {
		if metric.Value == nil || metric.Status == StatusUnavailable {
			continue
		}
		mode := normalizedAggregation(metric.AggregationMode)
		if mode == AggregationUnknown {
			return AggregationUnknown
		}
		if shared == "" {
			shared = mode
			continue
		}
		if shared != mode {
			return AggregationUnknown
		}
	}
	if shared == "" {
		return AggregationUnknown
	}
	return shared
}

func normalizedFlatValue(value float64, key string, metadata metricNormalization) model.NormalizedMetricValue {
	return normalizedRawValue(value, true, key, metadata)
}

func normalizedRawValue(value float64, present bool, key string, metadata metricNormalization) model.NormalizedMetricValue {
	coverage, hasCoverage := metadata.Coverage[key]
	aggregation := metadata.Aggregation[key]
	if aggregation == "" {
		aggregation = AggregationUnknown
	}
	if hasCoverage {
		switch coverage {
		case StatusObserved:
			return metricValue(value, StatusObserved, "collector_observed", key, aggregation, "")
		case StatusDerived:
			return metricValue(value, StatusDerived, "collector_derived", key, aggregation, "")
		default:
			return unavailableMetric("collector_unavailable", key, aggregation, "")
		}
	}
	// 旧数据没有 coverage，只有正值能证明平台确实返回过该指标；零值语义未知。
	if present && value > 0 {
		return metricValue(value, StatusObserved, "legacy_positive", key, AggregationUnknown, "")
	}
	return unavailableMetric("legacy_unknown", key, AggregationUnknown, "")
}

func normalizedRateValue(value float64, key string, metadata metricNormalization) model.NormalizedMetricValue {
	metric := normalizedRawValue(value, key != "", key, metadata)
	metric.Basis = normalizedBasis(metadata.RateBasis)
	return metric
}

func deriveEngagementRate(engagement, view, impression model.NormalizedMetricValue) model.NormalizedMetricValue {
	for _, candidate := range []struct {
		value model.NormalizedMetricValue
		basis string
	}{{view, "view"}, {impression, "impression"}} {
		if candidate.value.Value == nil || candidate.value.Status == StatusUnavailable || *candidate.value.Value <= 0 {
			continue
		}
		value := *engagement.Value / *candidate.value.Value
		return metricValue(value, StatusDerived, "derived_engagement_rate", "engagementCount/"+candidate.basis, AggregationUnknown, candidate.basis)
	}
	return unavailableMetric("engagement_rate_denominator_unavailable", "engagementRate", AggregationUnknown, "unknown")
}

type metricNormalization struct {
	Coverage    map[string]string
	Aggregation map[string]string
	RateBasis   string
}

func normalizationMetadata(container map[string]any) metricNormalization {
	result := metricNormalization{Coverage: map[string]string{}, Aggregation: map[string]string{}, RateBasis: "unknown"}
	raw, ok := container["normalization"].(map[string]any)
	if !ok {
		return result
	}
	if coverage, ok := raw["metricCoverage"].(map[string]any); ok {
		for key, value := range coverage {
			status := strings.TrimSpace(stringValue(value))
			if status == StatusObserved || status == StatusDerived || status == StatusUnavailable {
				result.Coverage[key] = status
			}
		}
	}
	if aggregation, ok := raw["aggregationMode"].(map[string]any); ok {
		for key, value := range aggregation {
			result.Aggregation[key] = normalizedAggregation(stringValue(value))
		}
	}
	result.RateBasis = normalizedBasis(stringValue(raw["engagementRateBasis"]))
	return result
}

func normalizedAggregation(value string) string {
	switch strings.TrimSpace(value) {
	case AggregationLifetime:
		return AggregationLifetime
	case "period_window", AggregationRolling:
		return AggregationRolling
	case AggregationDelta:
		return AggregationDelta
	case AggregationPoint:
		return AggregationPoint
	default:
		return AggregationUnknown
	}
}

func normalizedBasis(value string) string {
	switch strings.TrimSpace(value) {
	case "view", "impression", "platform_reported":
		return strings.TrimSpace(value)
	default:
		return "unknown"
	}
}

func metricValue(value float64, status, reason, sourceKey, aggregation, basis string) model.NormalizedMetricValue {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return unavailableMetric("invalid_numeric_value", sourceKey, aggregation, basis)
	}
	return model.NormalizedMetricValue{Value: floatPtr(value), Status: status, Reason: reason, SourceKey: sourceKey, AggregationMode: normalizedAggregation(aggregation), Basis: basis}
}

func unavailableMetric(reason, sourceKey, aggregation, basis string) model.NormalizedMetricValue {
	return model.NormalizedMetricValue{Value: nil, Status: StatusUnavailable, Reason: reason, SourceKey: sourceKey, AggregationMode: normalizedAggregation(aggregation), Basis: basis}
}

func FreshnessStatus(latest *time.Time, evaluatedAt time.Time) string {
	if latest == nil {
		return "missing"
	}
	age := evaluatedAt.UTC().Sub(latest.UTC())
	if age <= 24*time.Hour {
		return "fresh"
	}
	if age <= 72*time.Hour {
		return "stale"
	}
	return "expired"
}

func numericValue(value any) (float64, bool) {
	switch typed := value.(type) {
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case float64:
		return typed, true
	case json.Number:
		result, err := typed.Float64()
		return result, err == nil
	default:
		return 0, false
	}
}

func stringValue(value any) string {
	return strings.TrimSpace(fmt.Sprint(value))
}

func floatPtr(value float64) *float64 { return &value }
