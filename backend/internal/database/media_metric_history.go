package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"geopress/backend/internal/mediametrics"
	"geopress/backend/internal/model"
)

type MediaAccountMetricSnapshotHistoryPage struct {
	Items            []model.MediaAccountMetricSnapshot
	HasMore          bool
	LatestCapturedAt *time.Time
}

type ContentMetricHistoryPage struct {
	Items            []model.ContentMetric
	HasMore          bool
	LatestCapturedAt *time.Time
}

func (db *DB) QueryMediaAccountMetricSnapshotHistory(ctx context.Context, workspaceID string, query mediametrics.SnapshotQuery) (MediaAccountMetricSnapshotHistoryPage, error) {
	page := MediaAccountMetricSnapshotHistoryPage{Items: []model.MediaAccountMetricSnapshot{}}
	if db == nil || db.conn == nil {
		return page, nil
	}
	if query.Limit < 1 || query.Limit > mediametrics.SnapshotMaxLimit {
		return page, fmt.Errorf("snapshot history limit is invalid")
	}
	var latest sql.NullTime
	if err := db.conn.QueryRowContext(ctx, `
		SELECT max(captured_at)
		FROM media_account_metric_snapshots
		WHERE workspace_id = $1 AND media_account_id = $2 AND captured_at >= $3 AND captured_at <= $4
	`, workspaceID, query.AccountID, query.From, query.To).Scan(&latest); err != nil {
		return page, err
	}
	if latest.Valid {
		page.LatestCapturedAt = &latest.Time
	}
	afterCapturedAt, afterCreatedAt, afterID := time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC), time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC), "\U0010ffff"
	if query.After != nil {
		afterCapturedAt, afterCreatedAt, afterID = query.After.CapturedAt, query.After.CreatedAt, query.After.ID
	}
	rows, err := db.conn.QueryContext(ctx, `
		SELECT id, workspace_id, media_account_id, platform_id, source, captured_at,
			follower_count, following_count, content_count, total_like_count, total_favorite_count,
			total_comment_count, total_share_count, engagement_rate::float8,
			audience_signals::text, profile::text, raw_metrics::text, freshness_status, created_at
		FROM media_account_metric_snapshots
		WHERE workspace_id = $1 AND media_account_id = $2
		  AND captured_at >= $3 AND captured_at <= $4
		  AND (captured_at, created_at, id) < ($5, $6, $7)
		ORDER BY captured_at DESC, created_at DESC, id DESC
		LIMIT $8
	`, workspaceID, query.AccountID, query.From, query.To, afterCapturedAt, afterCreatedAt, afterID, query.Limit+1)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		item, scanErr := scanMetricSnapshotRow(rows)
		if scanErr != nil {
			return page, scanErr
		}
		page.Items = append(page.Items, item)
	}
	if err = rows.Err(); err != nil {
		return page, err
	}
	if len(page.Items) > query.Limit {
		page.HasMore = true
		page.Items = page.Items[:query.Limit]
	}
	return page, nil
}

func (db *DB) QueryContentMetricHistory(ctx context.Context, workspaceID string, query mediametrics.ContentQuery) (ContentMetricHistoryPage, error) {
	page := ContentMetricHistoryPage{Items: []model.ContentMetric{}}
	if db == nil || db.conn == nil {
		return page, nil
	}
	if query.Limit < 1 || query.Limit > mediametrics.ContentMaxLimit {
		return page, fmt.Errorf("content metric history limit is invalid")
	}
	baseArgs := []any{workspaceID, query.PlatformID, query.MediaAccountID, query.ContentID, query.FromDate, query.ToDate}
	var latest sql.NullTime
	if err := db.conn.QueryRowContext(ctx, `
		SELECT max(captured_at)
		FROM content_metrics
		WHERE workspace_id = $1
		  AND ($2 = '' OR platform_id = $2)
		  AND ($3 = '' OR media_account_id = $3)
		  AND ($4 = '' OR content_id = $4)
		  AND metric_date >= $5::date AND metric_date <= $6::date
	`, baseArgs...).Scan(&latest); err != nil {
		return page, err
	}
	if latest.Valid {
		page.LatestCapturedAt = &latest.Time
	}
	afterDate, afterCapturedAt, afterID := "9999-12-31", time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC), "\U0010ffff"
	if query.After != nil {
		afterDate, afterCapturedAt, afterID = query.After.MetricDate, query.After.CapturedAt, query.After.ID
	}
	rows, err := db.conn.QueryContext(ctx, `
		SELECT id, workspace_id, content_id, COALESCE(publish_job_id, ''), media_account_id, platform_id,
			external_content_id, external_url, metric_date::text, captured_at,
			impression_count, view_count, like_count, comment_count, share_count, favorite_count, click_count,
			engagement_rate::float8, attribution_metadata::text, raw_metrics::text, created_at
		FROM content_metrics
		WHERE workspace_id = $1
		  AND ($2 = '' OR platform_id = $2)
		  AND ($3 = '' OR media_account_id = $3)
		  AND ($4 = '' OR content_id = $4)
		  AND metric_date >= $5::date AND metric_date <= $6::date
		  AND (metric_date, captured_at, id) < ($7::date, $8, $9)
		ORDER BY metric_date DESC, captured_at DESC, id DESC
		LIMIT $10
	`, workspaceID, query.PlatformID, query.MediaAccountID, query.ContentID, query.FromDate, query.ToDate,
		afterDate, afterCapturedAt, afterID, query.Limit+1)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		item, scanErr := scanContentMetricRow(rows)
		if scanErr != nil {
			return page, scanErr
		}
		page.Items = append(page.Items, item)
	}
	if err = rows.Err(); err != nil {
		return page, err
	}
	if len(page.Items) > query.Limit {
		page.HasMore = true
		page.Items = page.Items[:query.Limit]
	}
	return page, nil
}

type metricRowScanner interface{ Scan(...any) error }

func scanMetricSnapshotRow(row metricRowScanner) (model.MediaAccountMetricSnapshot, error) {
	var item model.MediaAccountMetricSnapshot
	var audienceSignals, profile, rawMetrics string
	err := row.Scan(
		&item.ID, &item.WorkspaceID, &item.MediaAccountID, &item.PlatformID, &item.Source, &item.CapturedAt,
		&item.FollowerCount, &item.FollowingCount, &item.ContentCount, &item.TotalLikeCount, &item.TotalFavoriteCount,
		&item.TotalCommentCount, &item.TotalShareCount, &item.EngagementRate,
		&audienceSignals, &profile, &rawMetrics, &item.FreshnessStatus, &item.CreatedAt,
	)
	if err != nil {
		return item, err
	}
	item.AudienceSignals, item.Profile, item.RawMetrics = decodeAnyMap(audienceSignals), decodeAnyMap(profile), decodeAnyMap(rawMetrics)
	return item, nil
}

func scanContentMetricRow(row metricRowScanner) (model.ContentMetric, error) {
	var item model.ContentMetric
	var attributionMetadata, rawMetrics string
	err := row.Scan(
		&item.ID, &item.WorkspaceID, &item.ContentID, &item.PublishJobID, &item.MediaAccountID, &item.PlatformID,
		&item.ExternalContentID, &item.ExternalURL, &item.MetricDate, &item.CapturedAt,
		&item.ImpressionCount, &item.ViewCount, &item.LikeCount, &item.CommentCount, &item.ShareCount,
		&item.FavoriteCount, &item.ClickCount, &item.EngagementRate, &attributionMetadata, &rawMetrics, &item.CreatedAt,
	)
	if err != nil {
		return item, err
	}
	item.AttributionMetadata, item.RawMetrics = decodeAnyMap(attributionMetadata), decodeAnyMap(rawMetrics)
	return item, nil
}
