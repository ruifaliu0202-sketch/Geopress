package mediametrics

import (
	"sort"
	"time"

	"geopress/backend/internal/model"
)

type SnapshotPage struct {
	Items            []model.MediaAccountMetricSnapshot
	HasMore          bool
	LatestCapturedAt *time.Time
}

type ContentPage struct {
	Items            []model.ContentMetric
	HasMore          bool
	LatestCapturedAt *time.Time
}

func PaginateSnapshots(items []model.MediaAccountMetricSnapshot, workspaceID string, query SnapshotQuery) SnapshotPage {
	filtered := make([]model.MediaAccountMetricSnapshot, 0, len(items))
	var latest *time.Time
	for _, item := range items {
		if item.WorkspaceID != workspaceID || item.MediaAccountID != query.AccountID || item.CapturedAt.Before(query.From) || item.CapturedAt.After(query.To) {
			continue
		}
		if latest == nil || item.CapturedAt.After(*latest) {
			value := item.CapturedAt
			latest = &value
		}
		if query.After != nil && !snapshotBefore(item, *query.After) {
			continue
		}
		filtered = append(filtered, item)
	}
	sort.Slice(filtered, func(i, j int) bool { return snapshotBefore(filtered[j], snapshotPosition(filtered[i])) })
	hasMore := len(filtered) > query.Limit
	if hasMore {
		filtered = filtered[:query.Limit]
	}
	return SnapshotPage{Items: filtered, HasMore: hasMore, LatestCapturedAt: latest}
}

func PaginateContent(items []model.ContentMetric, workspaceID string, query ContentQuery) ContentPage {
	filtered := make([]model.ContentMetric, 0, len(items))
	var latest *time.Time
	for _, item := range items {
		if item.WorkspaceID != workspaceID || (query.PlatformID != "" && item.PlatformID != query.PlatformID) ||
			(query.MediaAccountID != "" && item.MediaAccountID != query.MediaAccountID) || (query.ContentID != "" && item.ContentID != query.ContentID) ||
			item.MetricDate < query.FromDate || item.MetricDate > query.ToDate {
			continue
		}
		if latest == nil || item.CapturedAt.After(*latest) {
			value := item.CapturedAt
			latest = &value
		}
		if query.After != nil && !contentBefore(item, *query.After) {
			continue
		}
		filtered = append(filtered, item)
	}
	sort.Slice(filtered, func(i, j int) bool { return contentBefore(filtered[j], contentPosition(filtered[i])) })
	hasMore := len(filtered) > query.Limit
	if hasMore {
		filtered = filtered[:query.Limit]
	}
	return ContentPage{Items: filtered, HasMore: hasMore, LatestCapturedAt: latest}
}

func SnapshotNextCursor(query SnapshotQuery, items []model.MediaAccountMetricSnapshot, hasMore bool) string {
	if !hasMore || len(items) == 0 {
		return ""
	}
	return EncodeSnapshotCursor(query.FilterDigest, snapshotPosition(items[len(items)-1]))
}

func ContentNextCursor(query ContentQuery, items []model.ContentMetric, hasMore bool) string {
	if !hasMore || len(items) == 0 {
		return ""
	}
	return EncodeContentCursor(query.FilterDigest, contentPosition(items[len(items)-1]))
}

func snapshotPosition(item model.MediaAccountMetricSnapshot) SnapshotPosition {
	return SnapshotPosition{CapturedAt: item.CapturedAt, CreatedAt: item.CreatedAt, ID: item.ID}
}

func contentPosition(item model.ContentMetric) ContentPosition {
	return ContentPosition{MetricDate: item.MetricDate, CapturedAt: item.CapturedAt, ID: item.ID}
}

func snapshotBefore(item model.MediaAccountMetricSnapshot, cursor SnapshotPosition) bool {
	if !item.CapturedAt.Equal(cursor.CapturedAt) {
		return item.CapturedAt.Before(cursor.CapturedAt)
	}
	if !item.CreatedAt.Equal(cursor.CreatedAt) {
		return item.CreatedAt.Before(cursor.CreatedAt)
	}
	return item.ID < cursor.ID
}

func contentBefore(item model.ContentMetric, cursor ContentPosition) bool {
	if item.MetricDate != cursor.MetricDate {
		return item.MetricDate < cursor.MetricDate
	}
	if !item.CapturedAt.Equal(cursor.CapturedAt) {
		return item.CapturedAt.Before(cursor.CapturedAt)
	}
	return item.ID < cursor.ID
}
