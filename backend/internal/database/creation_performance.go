package database

import (
	"context"
	"database/sql"
	"fmt"

	"geopress/backend/internal/model"
)

// CreationPerformanceEvidence returns one row per succeeded publication. Lateral joins
// deliberately select only the latest result and metric snapshots for each publish job.
func (db *DB) CreationPerformanceEvidence(ctx context.Context, workspaceID string, query model.CreationPerformanceQuery) ([]model.CreationPerformanceEvidence, error) {
	if db == nil || db.conn == nil {
		return []model.CreationPerformanceEvidence{}, nil
	}
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			pj.id,
			COALESCE(pr.id, ''),
			COALESCE(pr.created_at,
				CASE WHEN COALESCE(pj.attribution_metadata->>'attributedAt', '') ~ '^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$'
					THEN (pj.attribution_metadata->>'attributedAt')::timestamptz END,
				pj.scheduled_at) AS published_at,
			COALESCE(NULLIF(pj.content_id, ''), cv.master_content_id, ''),
			COALESCE(cv.id, ''),
			COALESCE(cv.title, ''),
			COALESCE(cv.generation_request_id, ''),
			COALESCE(sgr.id, ''),
			COALESCE(cv.generation_run_id, ''),
			CASE WHEN sgr.id IS NOT NULL THEN COALESCE(sgr.skill_package_version_id, '') ELSE COALESCE(vgr.skill_package_version_id, '') END,
			CASE WHEN sgr.id IS NOT NULL THEN COALESCE(sgr.skill_id, '') ELSE COALESCE(vgr.skill_id, '') END,
			CASE WHEN sgr.id IS NOT NULL THEN COALESCE(sgr.skill_version, '') ELSE COALESCE(vgr.skill_version, '') END,
			CASE WHEN sgr.id IS NOT NULL THEN COALESCE(sgr.prompt_version, '') ELSE COALESCE(vgr.prompt_version, '') END,
			CASE WHEN sgr.id IS NOT NULL THEN COALESCE(sgr.retrieved_knowledge_ids, '[]'::jsonb) ELSE COALESCE(vgr.retrieved_knowledge_ids, '[]'::jsonb) END::text,
			pj.media_account_id,
			COALESCE(ma.name, ''),
			COALESCE(NULLIF(ma.platform_id, ''), cv.platform_id, ''),
			COALESCE(mp.name, ''),
			COALESCE(NULLIF(cv.publish_format_id, ''), pj.attribution_metadata->>'publishFormatId', ''),
			COALESCE(lm.id, ''),
			lm.captured_at,
			COALESCE(lm.metric_date::text, ''),
			COALESCE(lm.impression_count, 0),
			COALESCE(lm.view_count, 0),
			COALESCE(lm.like_count, 0),
			COALESCE(lm.comment_count, 0),
			COALESCE(lm.share_count, 0),
			COALESCE(lm.favorite_count, 0),
			COALESCE(lm.click_count, 0),
			COALESCE(lm.engagement_rate, 0),
			COALESCE(lm.created_at, pj.scheduled_at)
		FROM publish_jobs pj
		LEFT JOIN content_variants cv
		  ON cv.workspace_id = pj.workspace_id AND cv.id = pj.content_variant_id
		LEFT JOIN media_accounts ma
		  ON ma.workspace_id = pj.workspace_id AND ma.id = pj.media_account_id
		LEFT JOIN media_platforms mp
		  ON mp.id = COALESCE(NULLIF(ma.platform_id, ''), cv.platform_id)
		LEFT JOIN generation_requests vgr
		  ON vgr.workspace_id = pj.workspace_id AND vgr.id = cv.generation_request_id
		LEFT JOIN LATERAL (
			SELECT gr.*
			FROM generation_requests gr
			WHERE gr.workspace_id = pj.workspace_id
			  AND (
				gr.id = NULLIF(cv.provenance->>'sourceGenerationRequestId', '')
				OR (
					gr.content_id = COALESCE(NULLIF(pj.content_id, ''), cv.master_content_id)
					AND COALESCE(gr.attribution_metadata->>'generationMode', '') <> 'channel_variant'
					AND gr.status = 'succeeded'
				)
			  )
			ORDER BY
				CASE WHEN gr.id = NULLIF(cv.provenance->>'sourceGenerationRequestId', '') THEN 0 ELSE 1 END,
				gr.created_at DESC,
				gr.id ASC
			LIMIT 1
		) sgr ON TRUE
		LEFT JOIN LATERAL (
			SELECT result.id, result.created_at
			FROM publish_results result
			WHERE result.workspace_id = pj.workspace_id AND result.job_id = pj.id
			ORDER BY result.created_at DESC, result.id ASC
			LIMIT 1
		) pr ON TRUE
		LEFT JOIN LATERAL (
			SELECT metric.*
			FROM content_metrics metric
			WHERE metric.workspace_id = pj.workspace_id AND metric.publish_job_id = pj.id
			ORDER BY metric.captured_at DESC, metric.metric_date DESC, metric.created_at DESC, metric.id ASC
			LIMIT 1
		) lm ON TRUE
		WHERE pj.workspace_id = $1
		  AND pj.status = 'succeeded'
		  AND COALESCE(pr.created_at,
			CASE WHEN COALESCE(pj.attribution_metadata->>'attributedAt', '') ~ '^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$'
				THEN (pj.attribution_metadata->>'attributedAt')::timestamptz END,
			pj.scheduled_at) >= $2
		  AND COALESCE(pr.created_at,
			CASE WHEN COALESCE(pj.attribution_metadata->>'attributedAt', '') ~ '^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$'
				THEN (pj.attribution_metadata->>'attributedAt')::timestamptz END,
			pj.scheduled_at) <= $3
		  AND ($4 = '' OR cv.id = $4)
		ORDER BY published_at DESC, pj.id ASC
	`, workspaceID, query.From, query.To, query.VariantID)
	if err != nil {
		return nil, fmt.Errorf("query creation performance evidence: %w", err)
	}
	defer rows.Close()

	items := []model.CreationPerformanceEvidence{}
	for rows.Next() {
		item, scanErr := scanCreationPerformanceEvidence(rows, workspaceID)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate creation performance evidence: %w", err)
	}
	return items, nil
}

func scanCreationPerformanceEvidence(rows *sql.Rows, workspaceID string) (model.CreationPerformanceEvidence, error) {
	item := model.CreationPerformanceEvidence{WorkspaceID: workspaceID}
	var retrievedKnowledgeIDs string
	var metricCapturedAt sql.NullTime
	var metricID string
	var metric model.ContentMetric
	if err := rows.Scan(
		&item.Lineage.PublishJobID,
		&item.Lineage.PublishResultID,
		&item.Lineage.PublishedAt,
		&item.Lineage.ContentID,
		&item.Lineage.ContentVariantID,
		&item.VariantLabel,
		&item.Lineage.VariantGenerationRequestID,
		&item.Lineage.SourceGenerationRequestID,
		&item.Lineage.GenerationRunID,
		&item.Lineage.SkillPackageVersionID,
		&item.Lineage.SkillID,
		&item.Lineage.SkillVersion,
		&item.Lineage.PromptVersion,
		&retrievedKnowledgeIDs,
		&item.Lineage.MediaAccountID,
		&item.Lineage.MediaAccountLabel,
		&item.Lineage.PlatformID,
		&item.Lineage.PlatformLabel,
		&item.Lineage.PublishFormatID,
		&metricID,
		&metricCapturedAt,
		&metric.MetricDate,
		&metric.ImpressionCount,
		&metric.ViewCount,
		&metric.LikeCount,
		&metric.CommentCount,
		&metric.ShareCount,
		&metric.FavoriteCount,
		&metric.ClickCount,
		&metric.EngagementRate,
		&metric.CreatedAt,
	); err != nil {
		return model.CreationPerformanceEvidence{}, fmt.Errorf("scan creation performance evidence: %w", err)
	}
	item.Lineage.RetrievedKnowledgeIDs = decodeStringSlice(retrievedKnowledgeIDs)
	if item.Lineage.RetrievedKnowledgeIDs == nil {
		item.Lineage.RetrievedKnowledgeIDs = []string{}
	}
	if metricID != "" && metricCapturedAt.Valid {
		metric.ID = metricID
		metric.WorkspaceID = workspaceID
		metric.PublishJobID = item.Lineage.PublishJobID
		metric.ContentID = item.Lineage.ContentID
		metric.MediaAccountID = item.Lineage.MediaAccountID
		metric.PlatformID = item.Lineage.PlatformID
		metric.CapturedAt = metricCapturedAt.Time
		item.Metric = &metric
		item.Lineage.MetricID = metric.ID
		capturedAt := metric.CapturedAt
		item.Lineage.MetricCapturedAt = &capturedAt
		item.Lineage.MetricSnapshot = &model.CreationPerformanceMetricSnapshot{
			ImpressionCount: metric.ImpressionCount,
			ViewCount:       metric.ViewCount,
			LikeCount:       metric.LikeCount,
			CommentCount:    metric.CommentCount,
			ShareCount:      metric.ShareCount,
			FavoriteCount:   metric.FavoriteCount,
			ClickCount:      metric.ClickCount,
			EngagementRate:  metric.EngagementRate,
		}
	}
	return item, nil
}
