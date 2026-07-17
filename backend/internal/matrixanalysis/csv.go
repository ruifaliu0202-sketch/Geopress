package matrixanalysis

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
)

func ExportCSV(result Result, dimension string) ([]byte, error) {
	items := dimensionItems(result, dimension)
	buffer := bytes.NewBufferString("\xEF\xBB\xBF")
	writer := csv.NewWriter(buffer)
	if err := writer.Write([]string{"dimension", "key", "label", "rank", "comparison_eligible", "ranking_eligible", "confidence", "accounts", "publications", "follower_start", "follower_end", "follower_delta", "impressions", "views", "likes", "comments", "shares", "favorites", "clicks", "engagement_rates_by_basis", "unified_engagement_rate", "fresh", "stale", "expired", "missing", "comparison_reasons", "ranking_reasons"}); err != nil {
		return nil, err
	}
	for _, item := range items {
		row := []string{dimension, safeCell(item.Key), safeCell(item.Label), fmt.Sprint(item.Rank), fmt.Sprint(item.ComparisonEligible), fmt.Sprint(item.RankingEligible), item.Confidence,
			fmt.Sprint(item.AccountCount), fmt.Sprint(item.PublicationCount), number(item.FollowerStart), number(item.FollowerEnd), number(item.FollowerDelta),
			number(item.ImpressionCount), number(item.ViewCount), number(item.LikeCount), number(item.CommentCount), number(item.ShareCount),
			number(item.FavoriteCount), number(item.ClickCount), safeCell(rateSummary(item.EngagementRates)), number(item.UnifiedEngagementRate), fmt.Sprint(item.Coverage.Fresh), fmt.Sprint(item.Coverage.Stale),
			fmt.Sprint(item.Coverage.Expired), fmt.Sprint(item.Coverage.Missing), safeCell(strings.Join(item.ComparisonReasons, ";")), safeCell(strings.Join(item.RankingReasons, ";"))}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func rateSummary(items []RateAggregate) string {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, fmt.Sprintf("%s:%s(n=%d)", item.Basis, number(item.Value), item.SampleCount))
	}
	return strings.Join(parts, ";")
}

func dimensionItems(result Result, dimension string) []Aggregate {
	switch dimension {
	case "platform":
		return result.ByPlatform
	case "account":
		return result.ByAccount
	case "group":
		return result.ByGroup
	case "role":
		return result.ByRole
	case "region":
		return result.ByRegion
	case "owner":
		return result.ByOwner
	default:
		return []Aggregate{result.Summary}
	}
}

func safeCell(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}

func number(value *float64) string {
	if value == nil {
		return ""
	}
	return fmt.Sprintf("%.6f", *value)
}
