package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"geopress/backend/internal/model"
)

var (
	ErrCampaignCalendarItemPublishLinkConflict = errors.New("campaign calendar item already has publish links")
	ErrCampaignCalendarItemPublishLinkNotFound = errors.New("campaign calendar item not found")
	ErrCampaignOptimizationConflict            = errors.New("campaign optimization target is no longer eligible")
)

type campaignSQLExecutor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type campaignRowScanner interface {
	Scan(dest ...any) error
}

type CampaignReportData struct {
	Campaign        model.Campaign
	CampaignTopics  []model.CampaignTopic
	CalendarItems   []model.CampaignCalendarItem
	Contents        []model.Content
	Schedules       []model.PublishSchedule
	Jobs            []model.PublishJob
	Accounts        []model.MediaAccount
	Platforms       []model.MediaPlatform
	ContentMetrics  []model.ContentMetric
	CampaignMetrics []model.CampaignMetric
	CampaignRollups []model.CampaignRollup
}

func (db *DB) LoadCampaignReportData(ctx context.Context, workspaceID string, campaignID string) (CampaignReportData, bool, error) {
	if db == nil || db.conn == nil {
		return CampaignReportData{}, false, nil
	}

	campaign, found, err := db.loadCampaignByID(ctx, workspaceID, campaignID)
	if err != nil || !found {
		return CampaignReportData{}, found, err
	}

	data := CampaignReportData{
		Campaign:        campaign,
		CampaignTopics:  []model.CampaignTopic{},
		CalendarItems:   []model.CampaignCalendarItem{},
		Contents:        []model.Content{},
		Schedules:       []model.PublishSchedule{},
		Jobs:            []model.PublishJob{},
		Accounts:        []model.MediaAccount{},
		Platforms:       []model.MediaPlatform{},
		ContentMetrics:  []model.ContentMetric{},
		CampaignMetrics: []model.CampaignMetric{},
		CampaignRollups: []model.CampaignRollup{},
	}
	if data.CalendarItems, err = db.loadCampaignCalendarItemsByCampaign(ctx, workspaceID, campaignID); err != nil {
		return CampaignReportData{}, false, err
	}
	if data.CampaignTopics, err = db.loadCampaignTopicsByCampaign(ctx, workspaceID, campaignID); err != nil {
		return CampaignReportData{}, false, err
	}
	if data.Contents, err = db.loadCampaignReportContents(ctx, workspaceID, campaignID); err != nil {
		return CampaignReportData{}, false, err
	}
	if data.Schedules, err = db.loadCampaignReportSchedules(ctx, workspaceID, campaignID); err != nil {
		return CampaignReportData{}, false, err
	}
	if data.Jobs, err = db.loadCampaignReportJobs(ctx, workspaceID, campaignID); err != nil {
		return CampaignReportData{}, false, err
	}
	if data.Accounts, err = db.loadCampaignReportAccounts(ctx, workspaceID, campaignID); err != nil {
		return CampaignReportData{}, false, err
	}
	if data.Platforms, err = db.loadMediaPlatforms(ctx); err != nil {
		return CampaignReportData{}, false, err
	}
	if data.ContentMetrics, err = db.loadCampaignReportContentMetrics(ctx, workspaceID, campaignID); err != nil {
		return CampaignReportData{}, false, err
	}
	if data.CampaignMetrics, err = db.loadCampaignMetricsByCampaign(ctx, workspaceID, campaignID); err != nil {
		return CampaignReportData{}, false, err
	}
	if data.CampaignRollups, err = db.loadCampaignRollupsByCampaign(ctx, workspaceID, campaignID); err != nil {
		return CampaignReportData{}, false, err
	}

	return data, true, nil
}

func (db *DB) loadCampaigns(ctx context.Context) ([]model.Campaign, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id,
			workspace_id,
			name,
			description,
			status,
			goal,
			to_json(products)::text,
			to_json(target_audiences)::text,
			to_json(channels)::text,
			to_json(media_account_ids)::text,
			start_at,
			end_at,
			budget_cents,
			currency,
			content_quota,
			approval_policy,
			to_json(success_metrics)::text,
			metadata::text,
			created_at,
			updated_at
		FROM campaigns
		ORDER BY updated_at DESC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.Campaign{}
	for rows.Next() {
		var item model.Campaign
		var status string
		var products string
		var targetAudiences string
		var channels string
		var mediaAccountIDs string
		var successMetrics string
		var metadata string
		var startAt sql.NullTime
		var endAt sql.NullTime
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.Name,
			&item.Description,
			&status,
			&item.Goal,
			&products,
			&targetAudiences,
			&channels,
			&mediaAccountIDs,
			&startAt,
			&endAt,
			&item.BudgetCents,
			&item.Currency,
			&item.ContentQuota,
			&item.ApprovalPolicy,
			&successMetrics,
			&metadata,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		item.Status = model.CampaignStatus(status)
		item.Products = decodeStringSlice(products)
		item.TargetAudiences = decodeStringSlice(targetAudiences)
		item.Channels = decodeStringSlice(channels)
		item.MediaAccountIDs = decodeStringSlice(mediaAccountIDs)
		item.SuccessMetrics = decodeStringSlice(successMetrics)
		item.Metadata = decodeJSONMap(metadata)
		if startAt.Valid {
			item.StartAt = &startAt.Time
		}
		if endAt.Valid {
			item.EndAt = &endAt.Time
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) loadCampaignByID(ctx context.Context, workspaceID string, campaignID string) (model.Campaign, bool, error) {
	row := db.conn.QueryRowContext(ctx, `
		SELECT
			id,
			workspace_id,
			name,
			description,
			status,
			goal,
			to_json(products)::text,
			to_json(target_audiences)::text,
			to_json(channels)::text,
			to_json(media_account_ids)::text,
			start_at,
			end_at,
			budget_cents,
			currency,
			content_quota,
			approval_policy,
			to_json(success_metrics)::text,
			metadata::text,
			created_at,
			updated_at
		FROM campaigns
		WHERE workspace_id = $1
		  AND id = $2
	`, workspaceID, campaignID)
	item, err := scanCampaign(row)
	if err == sql.ErrNoRows {
		return model.Campaign{}, false, nil
	}
	if err != nil {
		return model.Campaign{}, false, err
	}
	return item, true, nil
}

func scanCampaign(row campaignRowScanner) (model.Campaign, error) {
	var item model.Campaign
	var status string
	var products string
	var targetAudiences string
	var channels string
	var mediaAccountIDs string
	var successMetrics string
	var metadata string
	var startAt sql.NullTime
	var endAt sql.NullTime
	if err := row.Scan(
		&item.ID,
		&item.WorkspaceID,
		&item.Name,
		&item.Description,
		&status,
		&item.Goal,
		&products,
		&targetAudiences,
		&channels,
		&mediaAccountIDs,
		&startAt,
		&endAt,
		&item.BudgetCents,
		&item.Currency,
		&item.ContentQuota,
		&item.ApprovalPolicy,
		&successMetrics,
		&metadata,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		return model.Campaign{}, err
	}
	item.Status = model.CampaignStatus(status)
	item.Products = decodeStringSlice(products)
	item.TargetAudiences = decodeStringSlice(targetAudiences)
	item.Channels = decodeStringSlice(channels)
	item.MediaAccountIDs = decodeStringSlice(mediaAccountIDs)
	item.SuccessMetrics = decodeStringSlice(successMetrics)
	item.Metadata = decodeJSONMap(metadata)
	if startAt.Valid {
		item.StartAt = &startAt.Time
	}
	if endAt.Valid {
		item.EndAt = &endAt.Time
	}
	return item, nil
}

func (db *DB) loadCampaignTopics(ctx context.Context) ([]model.CampaignTopic, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id,
			workspace_id,
			campaign_id,
			title,
			brief,
			content_type,
			target_audience,
			funnel_stage,
			to_json(keywords)::text,
			status,
			COALESCE(content_id, ''),
			metadata::text,
			created_at,
			updated_at
		FROM campaign_topics
		ORDER BY updated_at DESC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.CampaignTopic{}
	for rows.Next() {
		var item model.CampaignTopic
		var keywords string
		var status string
		var metadata string
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.CampaignID,
			&item.Title,
			&item.Brief,
			&item.ContentType,
			&item.TargetAudience,
			&item.FunnelStage,
			&keywords,
			&status,
			&item.ContentID,
			&metadata,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		item.Keywords = decodeStringSlice(keywords)
		item.Status = model.CampaignTopicStatus(status)
		item.Metadata = decodeJSONMap(metadata)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) loadCampaignTopicsByCampaign(ctx context.Context, workspaceID string, campaignID string) ([]model.CampaignTopic, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id,
			workspace_id,
			campaign_id,
			title,
			brief,
			content_type,
			target_audience,
			funnel_stage,
			to_json(keywords)::text,
			status,
			COALESCE(content_id, ''),
			metadata::text,
			created_at,
			updated_at
		FROM campaign_topics
		WHERE workspace_id = $1
		  AND campaign_id = $2
		ORDER BY updated_at DESC, id ASC
	`, workspaceID, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.CampaignTopic{}
	for rows.Next() {
		var item model.CampaignTopic
		var keywords string
		var status string
		var metadata string
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.CampaignID,
			&item.Title,
			&item.Brief,
			&item.ContentType,
			&item.TargetAudience,
			&item.FunnelStage,
			&keywords,
			&status,
			&item.ContentID,
			&metadata,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		item.Keywords = decodeStringSlice(keywords)
		item.Status = model.CampaignTopicStatus(status)
		item.Metadata = decodeJSONMap(metadata)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) loadCampaignCalendarItems(ctx context.Context) ([]model.CampaignCalendarItem, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id,
			workspace_id,
			campaign_id,
			COALESCE(topic_id, ''),
			COALESCE(content_id, ''),
			COALESCE(publish_schedule_id, ''),
			COALESCE(publish_job_id, ''),
			COALESCE(media_account_id, ''),
			COALESCE(assigned_user_id, ''),
			title,
			brief,
			content_type,
			channel,
			publish_window_start_at,
			publish_window_end_at,
			status,
			to_json(dependency_item_ids)::text,
			approval_required,
			approval_status,
			metadata::text,
			created_at,
			updated_at
		FROM campaign_calendar_items
		ORDER BY publish_window_start_at ASC NULLS LAST, created_at DESC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.CampaignCalendarItem{}
	for rows.Next() {
		var item model.CampaignCalendarItem
		var status string
		var dependencyItemIDs string
		var metadata string
		var publishWindowStartAt sql.NullTime
		var publishWindowEndAt sql.NullTime
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.CampaignID,
			&item.TopicID,
			&item.ContentID,
			&item.PublishScheduleID,
			&item.PublishJobID,
			&item.MediaAccountID,
			&item.AssignedUserID,
			&item.Title,
			&item.Brief,
			&item.ContentType,
			&item.Channel,
			&publishWindowStartAt,
			&publishWindowEndAt,
			&status,
			&dependencyItemIDs,
			&item.ApprovalRequired,
			&item.ApprovalStatus,
			&metadata,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		item.Status = model.CampaignCalendarItemStatus(status)
		item.DependencyItemIDs = decodeStringSlice(dependencyItemIDs)
		item.Metadata = decodeJSONMap(metadata)
		if publishWindowStartAt.Valid {
			item.PublishWindowStartAt = &publishWindowStartAt.Time
		}
		if publishWindowEndAt.Valid {
			item.PublishWindowEndAt = &publishWindowEndAt.Time
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) loadCampaignCalendarItemsByCampaign(ctx context.Context, workspaceID string, campaignID string) ([]model.CampaignCalendarItem, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id,
			workspace_id,
			campaign_id,
			COALESCE(topic_id, ''),
			COALESCE(content_id, ''),
			COALESCE(publish_schedule_id, ''),
			COALESCE(publish_job_id, ''),
			COALESCE(media_account_id, ''),
			COALESCE(assigned_user_id, ''),
			title,
			brief,
			content_type,
			channel,
			publish_window_start_at,
			publish_window_end_at,
			status,
			to_json(dependency_item_ids)::text,
			approval_required,
			approval_status,
			metadata::text,
			created_at,
			updated_at
		FROM campaign_calendar_items
		WHERE workspace_id = $1
		  AND campaign_id = $2
		ORDER BY publish_window_start_at ASC NULLS LAST, created_at DESC, id ASC
	`, workspaceID, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.CampaignCalendarItem{}
	for rows.Next() {
		item, err := scanCampaignCalendarItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanCampaignCalendarItem(row campaignRowScanner) (model.CampaignCalendarItem, error) {
	var item model.CampaignCalendarItem
	var status string
	var dependencyItemIDs string
	var metadata string
	var publishWindowStartAt sql.NullTime
	var publishWindowEndAt sql.NullTime
	if err := row.Scan(
		&item.ID,
		&item.WorkspaceID,
		&item.CampaignID,
		&item.TopicID,
		&item.ContentID,
		&item.PublishScheduleID,
		&item.PublishJobID,
		&item.MediaAccountID,
		&item.AssignedUserID,
		&item.Title,
		&item.Brief,
		&item.ContentType,
		&item.Channel,
		&publishWindowStartAt,
		&publishWindowEndAt,
		&status,
		&dependencyItemIDs,
		&item.ApprovalRequired,
		&item.ApprovalStatus,
		&metadata,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		return model.CampaignCalendarItem{}, err
	}
	item.Status = model.CampaignCalendarItemStatus(status)
	item.DependencyItemIDs = decodeStringSlice(dependencyItemIDs)
	item.Metadata = decodeJSONMap(metadata)
	if publishWindowStartAt.Valid {
		item.PublishWindowStartAt = &publishWindowStartAt.Time
	}
	if publishWindowEndAt.Valid {
		item.PublishWindowEndAt = &publishWindowEndAt.Time
	}
	return item, nil
}

func (db *DB) loadCampaignMetrics(ctx context.Context) ([]model.CampaignMetric, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id,
			workspace_id,
			campaign_id,
			COALESCE(calendar_item_id, ''),
			COALESCE(content_id, ''),
			COALESCE(publish_job_id, ''),
			COALESCE(media_account_id, ''),
			metric_name,
			metric_value,
			metric_unit,
			source,
			collected_at,
			metadata::text,
			created_at
		FROM campaign_metrics
		ORDER BY collected_at DESC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.CampaignMetric{}
	for rows.Next() {
		var item model.CampaignMetric
		var metadata string
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.CampaignID,
			&item.CalendarItemID,
			&item.ContentID,
			&item.PublishJobID,
			&item.MediaAccountID,
			&item.MetricName,
			&item.MetricValue,
			&item.MetricUnit,
			&item.Source,
			&item.CollectedAt,
			&metadata,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.Metadata = decodeJSONMap(metadata)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) loadCampaignRollups(ctx context.Context) ([]model.CampaignRollup, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id,
			workspace_id,
			campaign_id,
			period_start,
			period_end,
			content_count,
			scheduled_count,
			published_count,
			failed_count,
			impression_count,
			engagement_count,
			click_count,
			conversion_count,
			spend_cents,
			revenue_cents,
			metadata::text,
			created_at
		FROM campaign_rollups
		ORDER BY period_start DESC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.CampaignRollup{}
	for rows.Next() {
		var item model.CampaignRollup
		var metadata string
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.CampaignID,
			&item.PeriodStart,
			&item.PeriodEnd,
			&item.ContentCount,
			&item.ScheduledCount,
			&item.PublishedCount,
			&item.FailedCount,
			&item.ImpressionCount,
			&item.EngagementCount,
			&item.ClickCount,
			&item.ConversionCount,
			&item.SpendCents,
			&item.RevenueCents,
			&metadata,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.Metadata = decodeJSONMap(metadata)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) loadCampaignReportContents(ctx context.Context, workspaceID string, campaignID string) ([]model.Content, error) {
	rows, err := db.conn.QueryContext(ctx, `
		WITH campaign_items AS (
			SELECT COALESCE(content_id, '') AS content_id,
			       COALESCE(publish_schedule_id, '') AS publish_schedule_id,
			       COALESCE(publish_job_id, '') AS publish_job_id
			FROM campaign_calendar_items
			WHERE workspace_id = $1
			  AND campaign_id = $2
		),
		candidate_content AS (
			SELECT content_id FROM campaign_items WHERE content_id <> ''
			UNION
			SELECT COALESCE(ps.content_id, '')
			FROM publish_schedules ps
			JOIN campaign_items ci ON ci.publish_schedule_id <> '' AND ps.id = ci.publish_schedule_id
			WHERE ps.workspace_id = $1
			UNION
			SELECT COALESCE(pj.content_id, '')
			FROM publish_jobs pj
			JOIN campaign_items ci ON (ci.publish_job_id <> '' AND pj.id = ci.publish_job_id)
				OR (ci.publish_schedule_id <> '' AND pj.schedule_id = ci.publish_schedule_id)
			WHERE pj.workspace_id = $1
		)
		SELECT
			id,
			workspace_id,
			COALESCE(knowledge_base_id, ''),
			COALESCE(attributed_media_account_id, ''),
			title,
			summary,
			body,
			to_json(keywords)::text,
			status,
			author_name,
			source,
			metadata::text,
			updated_at
		FROM contents
		WHERE workspace_id = $1
		  AND id IN (SELECT content_id FROM candidate_content WHERE content_id <> '')
		ORDER BY updated_at DESC, id ASC
	`, workspaceID, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.Content{}
	for rows.Next() {
		var item model.Content
		var keywords string
		var status string
		var metadata string
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.KnowledgeBaseID, &item.AttributedMediaAccountID, &item.Title, &item.Summary, &item.Body, &keywords, &status, &item.Author, &item.Source, &metadata, &item.UpdatedAt); err != nil {
			return nil, err
		}
		item.Keywords = decodeStringSlice(keywords)
		item.Status = model.ContentStatus(status)
		item.AttributionMetadata = decodeAnyMap(metadata)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) loadCampaignReportSchedules(ctx context.Context, workspaceID string, campaignID string) ([]model.PublishSchedule, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT DISTINCT ps.id, ps.workspace_id, ps.name, COALESCE(ps.content_id, ''), ps.media_account_id, ps.frequency, ps.next_run_at, ps.enabled, ps.created_at
		FROM publish_schedules ps
		JOIN campaign_calendar_items ci ON ci.workspace_id = ps.workspace_id
			AND ci.publish_schedule_id = ps.id
		WHERE ci.workspace_id = $1
		  AND ci.campaign_id = $2
		ORDER BY ps.next_run_at ASC, ps.id ASC
	`, workspaceID, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.PublishSchedule{}
	for rows.Next() {
		var item model.PublishSchedule
		var frequency string
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.ContentID, &item.MediaAccountID, &frequency, &item.NextRunAt, &item.Enabled, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.Frequency = model.PublishScheduleFrequency(frequency)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) loadCampaignReportJobs(ctx context.Context, workspaceID string, campaignID string) ([]model.PublishJob, error) {
	rows, err := db.conn.QueryContext(ctx, `
		WITH campaign_items AS (
			SELECT COALESCE(publish_schedule_id, '') AS publish_schedule_id,
			       COALESCE(publish_job_id, '') AS publish_job_id
			FROM campaign_calendar_items
			WHERE workspace_id = $1
			  AND campaign_id = $2
		)
		SELECT DISTINCT pj.id, pj.workspace_id, COALESCE(pj.schedule_id, ''), COALESCE(pj.content_id, ''), pj.media_account_id, pj.status, pj.scheduled_at, pj.external_url, pj.last_message, pj.attribution_metadata::text
		FROM publish_jobs pj
		WHERE pj.workspace_id = $1
		  AND EXISTS (
			  SELECT 1
			  FROM campaign_items ci
			  WHERE (ci.publish_job_id <> '' AND pj.id = ci.publish_job_id)
			     OR (ci.publish_schedule_id <> '' AND pj.schedule_id = ci.publish_schedule_id)
		  )
		ORDER BY pj.scheduled_at DESC, pj.id ASC
	`, workspaceID, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.PublishJob{}
	for rows.Next() {
		item, err := scanCampaignReportPublishJob(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanCampaignReportPublishJob(row campaignRowScanner) (model.PublishJob, error) {
	var item model.PublishJob
	var status string
	var attributionMetadata string
	if err := row.Scan(&item.ID, &item.WorkspaceID, &item.ScheduleID, &item.ContentID, &item.MediaAccountID, &status, &item.ScheduledAt, &item.ExternalURL, &item.LastMessage, &attributionMetadata); err != nil {
		return model.PublishJob{}, err
	}
	item.Status = model.PublishJobStatus(status)
	item.AttributionMetadata = decodeAnyMap(attributionMetadata)
	return item, nil
}

func (db *DB) loadCampaignReportAccounts(ctx context.Context, workspaceID string, campaignID string) ([]model.MediaAccount, error) {
	rows, err := db.conn.QueryContext(ctx, `
		WITH campaign_scope AS (
			SELECT media_account_ids
			FROM campaigns
			WHERE workspace_id = $1
			  AND id = $2
		),
		campaign_items AS (
			SELECT COALESCE(media_account_id, '') AS media_account_id,
			       COALESCE(publish_schedule_id, '') AS publish_schedule_id,
			       COALESCE(publish_job_id, '') AS publish_job_id
			FROM campaign_calendar_items
			WHERE workspace_id = $1
			  AND campaign_id = $2
		),
		candidate_accounts AS (
			SELECT media_account_id FROM campaign_items WHERE media_account_id <> ''
			UNION
			SELECT ps.media_account_id
			FROM publish_schedules ps
			JOIN campaign_items ci ON ci.publish_schedule_id <> '' AND ps.id = ci.publish_schedule_id
			WHERE ps.workspace_id = $1
			UNION
			SELECT pj.media_account_id
			FROM publish_jobs pj
			JOIN campaign_items ci ON (ci.publish_job_id <> '' AND pj.id = ci.publish_job_id)
				OR (ci.publish_schedule_id <> '' AND pj.schedule_id = ci.publish_schedule_id)
			WHERE pj.workspace_id = $1
		)
		SELECT
			ma.id,
			ma.workspace_id,
			ma.platform_id,
			ma.name,
			ma.external_id,
			ma.status,
			ma.credentials::text,
			ma.expires_at,
			COALESCE(ma.last_checked_at, ma.updated_at),
			ma.account_group,
			ma.ownership_type,
			ma.operating_role,
			ma.persona,
			ma.positioning,
			ma.target_audience,
			to_json(ma.content_categories)::text,
			ma.health_status,
			ma.health_notes,
			to_json(ma.authorization_scopes)::text,
			ma.sync_enabled,
			ma.last_sync_job_id,
			ma.last_sync_status,
			ma.last_sync_message,
			ma.last_profile_synced_at,
			ma.last_metrics_synced_at,
			ma.next_sync_at,
			ma.matrix_metadata::text
		FROM media_accounts ma
		WHERE ma.workspace_id = $1
		  AND (
			  EXISTS (SELECT 1 FROM candidate_accounts ca WHERE ca.media_account_id = ma.id)
			  OR EXISTS (SELECT 1 FROM campaign_scope cs WHERE ma.id = ANY(cs.media_account_ids))
		  )
		ORDER BY ma.updated_at DESC, ma.id ASC
	`, workspaceID, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.MediaAccount{}
	for rows.Next() {
		item, err := scanCampaignReportMediaAccount(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanCampaignReportMediaAccount(row campaignRowScanner) (model.MediaAccount, error) {
	var item model.MediaAccount
	var credentials string
	var expiresAt sql.NullTime
	var contentCategories string
	var authorizationScopes string
	var matrixMetadata string
	var lastProfileSyncedAt sql.NullTime
	var lastMetricsSyncedAt sql.NullTime
	var nextSyncAt sql.NullTime
	if err := row.Scan(
		&item.ID,
		&item.WorkspaceID,
		&item.PlatformID,
		&item.Name,
		&item.ExternalID,
		&item.Status,
		&credentials,
		&expiresAt,
		&item.LastCheckedAt,
		&item.AccountGroup,
		&item.OwnershipType,
		&item.OperatingRole,
		&item.Persona,
		&item.Positioning,
		&item.TargetAudience,
		&contentCategories,
		&item.HealthStatus,
		&item.HealthNotes,
		&authorizationScopes,
		&item.SyncEnabled,
		&item.LastSyncJobID,
		&item.LastSyncStatus,
		&item.LastSyncMessage,
		&lastProfileSyncedAt,
		&lastMetricsSyncedAt,
		&nextSyncAt,
		&matrixMetadata,
	); err != nil {
		return model.MediaAccount{}, err
	}
	hydrateMediaAccountFromStorage(&item, credentials, contentCategories, authorizationScopes, matrixMetadata, expiresAt, lastProfileSyncedAt, lastMetricsSyncedAt, nextSyncAt)
	return item, nil
}

func (db *DB) loadCampaignReportContentMetrics(ctx context.Context, workspaceID string, campaignID string) ([]model.ContentMetric, error) {
	rows, err := db.conn.QueryContext(ctx, `
		WITH campaign_items AS (
			SELECT COALESCE(content_id, '') AS content_id,
			       COALESCE(media_account_id, '') AS media_account_id,
			       COALESCE(publish_schedule_id, '') AS publish_schedule_id,
			       COALESCE(publish_job_id, '') AS publish_job_id
			FROM campaign_calendar_items
			WHERE workspace_id = $1
			  AND campaign_id = $2
		),
		scoped_jobs AS (
			SELECT pj.id, COALESCE(pj.content_id, '') AS content_id, pj.media_account_id
			FROM publish_jobs pj
			JOIN campaign_items ci ON (ci.publish_job_id <> '' AND pj.id = ci.publish_job_id)
				OR (ci.publish_schedule_id <> '' AND pj.schedule_id = ci.publish_schedule_id)
			WHERE pj.workspace_id = $1
		),
		candidate_pairs AS (
			SELECT content_id, media_account_id
			FROM campaign_items
			WHERE content_id <> '' AND media_account_id <> ''
			UNION
			SELECT COALESCE(ps.content_id, ''), ps.media_account_id
			FROM publish_schedules ps
			JOIN campaign_items ci ON ci.publish_schedule_id <> '' AND ps.id = ci.publish_schedule_id
			WHERE ps.workspace_id = $1
			  AND COALESCE(ps.content_id, '') <> ''
			  AND ps.media_account_id <> ''
			UNION
			SELECT content_id, media_account_id
			FROM scoped_jobs
			WHERE content_id <> '' AND media_account_id <> ''
		)
		SELECT
			cm.id,
			cm.workspace_id,
			cm.content_id,
			COALESCE(cm.publish_job_id, ''),
			cm.media_account_id,
			cm.platform_id,
			cm.external_content_id,
			cm.external_url,
			cm.metric_date::text,
			cm.captured_at,
			cm.impression_count,
			cm.view_count,
			cm.like_count,
			cm.comment_count,
			cm.share_count,
			cm.favorite_count,
			cm.click_count,
			cm.engagement_rate::float8,
			cm.attribution_metadata::text,
			cm.raw_metrics::text,
			cm.created_at
		FROM content_metrics cm
		WHERE cm.workspace_id = $1
		  AND (
			  EXISTS (SELECT 1 FROM scoped_jobs sj WHERE cm.publish_job_id = sj.id)
			  OR EXISTS (
				  SELECT 1
				  FROM candidate_pairs cp
				  WHERE cp.content_id = cm.content_id
				    AND cp.media_account_id = cm.media_account_id
			  )
		  )
		ORDER BY cm.metric_date DESC, cm.captured_at DESC, cm.created_at DESC, cm.id DESC
	`, workspaceID, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.ContentMetric{}
	for rows.Next() {
		item, err := scanCampaignReportContentMetric(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanCampaignReportContentMetric(row campaignRowScanner) (model.ContentMetric, error) {
	var item model.ContentMetric
	var attributionMetadata, rawMetrics string
	if err := row.Scan(
		&item.ID,
		&item.WorkspaceID,
		&item.ContentID,
		&item.PublishJobID,
		&item.MediaAccountID,
		&item.PlatformID,
		&item.ExternalContentID,
		&item.ExternalURL,
		&item.MetricDate,
		&item.CapturedAt,
		&item.ImpressionCount,
		&item.ViewCount,
		&item.LikeCount,
		&item.CommentCount,
		&item.ShareCount,
		&item.FavoriteCount,
		&item.ClickCount,
		&item.EngagementRate,
		&attributionMetadata,
		&rawMetrics,
		&item.CreatedAt,
	); err != nil {
		return model.ContentMetric{}, err
	}
	item.AttributionMetadata = decodeAnyMap(attributionMetadata)
	item.RawMetrics = decodeAnyMap(rawMetrics)
	return item, nil
}

func (db *DB) loadCampaignMetricsByCampaign(ctx context.Context, workspaceID string, campaignID string) ([]model.CampaignMetric, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id,
			workspace_id,
			campaign_id,
			COALESCE(calendar_item_id, ''),
			COALESCE(content_id, ''),
			COALESCE(publish_job_id, ''),
			COALESCE(media_account_id, ''),
			metric_name,
			metric_value,
			metric_unit,
			source,
			collected_at,
			metadata::text,
			created_at
		FROM campaign_metrics
		WHERE workspace_id = $1
		  AND campaign_id = $2
		ORDER BY collected_at DESC, id ASC
	`, workspaceID, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.CampaignMetric{}
	for rows.Next() {
		var item model.CampaignMetric
		var metadata string
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.CampaignID,
			&item.CalendarItemID,
			&item.ContentID,
			&item.PublishJobID,
			&item.MediaAccountID,
			&item.MetricName,
			&item.MetricValue,
			&item.MetricUnit,
			&item.Source,
			&item.CollectedAt,
			&metadata,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.Metadata = decodeJSONMap(metadata)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) loadCampaignRollupsByCampaign(ctx context.Context, workspaceID string, campaignID string) ([]model.CampaignRollup, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			id,
			workspace_id,
			campaign_id,
			period_start,
			period_end,
			content_count,
			scheduled_count,
			published_count,
			failed_count,
			impression_count,
			engagement_count,
			click_count,
			conversion_count,
			spend_cents,
			revenue_cents,
			metadata::text,
			created_at
		FROM campaign_rollups
		WHERE workspace_id = $1
		  AND campaign_id = $2
		ORDER BY period_start DESC, id ASC
	`, workspaceID, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.CampaignRollup{}
	for rows.Next() {
		var item model.CampaignRollup
		var metadata string
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.CampaignID,
			&item.PeriodStart,
			&item.PeriodEnd,
			&item.ContentCount,
			&item.ScheduledCount,
			&item.PublishedCount,
			&item.FailedCount,
			&item.ImpressionCount,
			&item.EngagementCount,
			&item.ClickCount,
			&item.ConversionCount,
			&item.SpendCents,
			&item.RevenueCents,
			&metadata,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.Metadata = decodeJSONMap(metadata)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) SaveCampaign(ctx context.Context, item model.Campaign) error {
	if db == nil || db.conn == nil {
		return nil
	}
	return saveCampaignExec(ctx, db.conn, item)
}

func saveCampaignTx(ctx context.Context, tx *sql.Tx, item model.Campaign) error {
	return saveCampaignExec(ctx, tx, item)
}

func saveCampaignExec(ctx context.Context, exec campaignSQLExecutor, item model.Campaign) error {
	metadata, err := json.Marshal(defaultJSONMap(item.Metadata))
	if err != nil {
		return err
	}
	createdAt := item.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	updatedAt := item.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}

	_, err = exec.ExecContext(ctx, `
		INSERT INTO campaigns (
			id,
			workspace_id,
			name,
			description,
			status,
			goal,
			products,
			target_audiences,
			channels,
			media_account_ids,
			start_at,
			end_at,
			budget_cents,
			currency,
			content_quota,
			approval_policy,
			success_metrics,
			metadata,
			created_at,
			updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7::text[], $8::text[], $9::text[], $10::text[], $11, $12, $13, $14, $15, $16, $17::text[], $18::jsonb, $19, $20)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			description = EXCLUDED.description,
			status = EXCLUDED.status,
			goal = EXCLUDED.goal,
			products = EXCLUDED.products,
			target_audiences = EXCLUDED.target_audiences,
			channels = EXCLUDED.channels,
			media_account_ids = EXCLUDED.media_account_ids,
			start_at = EXCLUDED.start_at,
			end_at = EXCLUDED.end_at,
			budget_cents = EXCLUDED.budget_cents,
			currency = EXCLUDED.currency,
			content_quota = EXCLUDED.content_quota,
			approval_policy = EXCLUDED.approval_policy,
			success_metrics = EXCLUDED.success_metrics,
			metadata = EXCLUDED.metadata,
			updated_at = EXCLUDED.updated_at
	`, item.ID,
		item.WorkspaceID,
		item.Name,
		item.Description,
		item.Status,
		item.Goal,
		pgTextArray(item.Products),
		pgTextArray(item.TargetAudiences),
		pgTextArray(item.Channels),
		pgTextArray(item.MediaAccountIDs),
		timePtrSQLValue(item.StartAt),
		timePtrSQLValue(item.EndAt),
		item.BudgetCents,
		item.Currency,
		item.ContentQuota,
		item.ApprovalPolicy,
		pgTextArray(item.SuccessMetrics),
		string(metadata),
		createdAt,
		updatedAt,
	)
	return err
}

func (db *DB) SaveCampaignTopic(ctx context.Context, item model.CampaignTopic) error {
	if db == nil || db.conn == nil {
		return nil
	}
	return saveCampaignTopicExec(ctx, db.conn, item)
}

func saveCampaignTopicTx(ctx context.Context, tx *sql.Tx, item model.CampaignTopic) error {
	return saveCampaignTopicExec(ctx, tx, item)
}

func saveCampaignTopicExec(ctx context.Context, exec campaignSQLExecutor, item model.CampaignTopic) error {
	metadata, err := json.Marshal(defaultJSONMap(item.Metadata))
	if err != nil {
		return err
	}
	createdAt := item.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	updatedAt := item.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}

	_, err = exec.ExecContext(ctx, `
		INSERT INTO campaign_topics (
			id,
			workspace_id,
			campaign_id,
			title,
			brief,
			content_type,
			target_audience,
			funnel_stage,
			keywords,
			status,
			content_id,
			metadata,
			created_at,
			updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::text[], $10, nullif($11, ''), $12::jsonb, $13, $14)
		ON CONFLICT (id) DO UPDATE SET
			title = EXCLUDED.title,
			brief = EXCLUDED.brief,
			content_type = EXCLUDED.content_type,
			target_audience = EXCLUDED.target_audience,
			funnel_stage = EXCLUDED.funnel_stage,
			keywords = EXCLUDED.keywords,
			status = EXCLUDED.status,
			content_id = EXCLUDED.content_id,
			metadata = EXCLUDED.metadata,
			updated_at = EXCLUDED.updated_at
	`, item.ID,
		item.WorkspaceID,
		item.CampaignID,
		item.Title,
		item.Brief,
		item.ContentType,
		item.TargetAudience,
		item.FunnelStage,
		pgTextArray(item.Keywords),
		item.Status,
		item.ContentID,
		string(metadata),
		createdAt,
		updatedAt,
	)
	return err
}

func (db *DB) SaveCampaignCalendarItem(ctx context.Context, item model.CampaignCalendarItem) error {
	if db == nil || db.conn == nil {
		return nil
	}
	return saveCampaignCalendarItemExec(ctx, db.conn, item)
}

func (db *DB) SavePublishScheduleJobAndCampaignCalendarItem(ctx context.Context, schedule model.PublishSchedule, job model.PublishJob, item model.CampaignCalendarItem) error {
	if db == nil || db.conn == nil {
		return nil
	}

	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var currentScheduleID sql.NullString
	var currentJobID sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT publish_schedule_id, publish_job_id
		FROM campaign_calendar_items
		WHERE id = $1 AND workspace_id = $2 AND campaign_id = $3
		FOR UPDATE
	`, item.ID, item.WorkspaceID, item.CampaignID).Scan(&currentScheduleID, &currentJobID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrCampaignCalendarItemPublishLinkNotFound
	}
	if err != nil {
		return err
	}
	// 多进程部署下以内存锁无法保证幂等，必须在同一事务里锁住当前排期行并重新确认尚未被发布链路认领。
	if strings.TrimSpace(currentScheduleID.String) != "" || strings.TrimSpace(currentJobID.String) != "" {
		return ErrCampaignCalendarItemPublishLinkConflict
	}
	if err = savePublishScheduleTx(ctx, tx, schedule); err != nil {
		return err
	}
	if err = savePublishJobTx(ctx, tx, job); err != nil {
		return err
	}
	if err = claimCampaignCalendarItemPublishLinkTx(ctx, tx, item); err != nil {
		return err
	}
	return tx.Commit()
}

func claimCampaignCalendarItemPublishLinkTx(ctx context.Context, tx *sql.Tx, item model.CampaignCalendarItem) error {
	metadata, err := json.Marshal(defaultJSONMap(item.Metadata))
	if err != nil {
		return err
	}
	updatedAt := item.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE campaign_calendar_items
		SET
			publish_schedule_id = nullif($4, ''),
			publish_job_id = nullif($5, ''),
			media_account_id = nullif($6, ''),
			status = $7,
			metadata = $8::jsonb,
			updated_at = $9
		WHERE id = $1
			AND workspace_id = $2
			AND campaign_id = $3
			AND (publish_schedule_id IS NULL OR publish_schedule_id = '')
			AND (publish_job_id IS NULL OR publish_job_id = '')
	`, item.ID, item.WorkspaceID, item.CampaignID, item.PublishScheduleID, item.PublishJobID, item.MediaAccountID, item.Status, string(metadata), updatedAt)
	if err != nil {
		return err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return ErrCampaignCalendarItemPublishLinkConflict
	}
	return nil
}

func saveCampaignCalendarItemTx(ctx context.Context, tx *sql.Tx, item model.CampaignCalendarItem) error {
	return saveCampaignCalendarItemExec(ctx, tx, item)
}

func saveCampaignCalendarItemExec(ctx context.Context, exec campaignSQLExecutor, item model.CampaignCalendarItem) error {
	metadata, err := json.Marshal(defaultJSONMap(item.Metadata))
	if err != nil {
		return err
	}
	createdAt := item.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	updatedAt := item.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}

	_, err = exec.ExecContext(ctx, `
		INSERT INTO campaign_calendar_items (
			id,
			workspace_id,
			campaign_id,
			topic_id,
			content_id,
			publish_schedule_id,
			publish_job_id,
			media_account_id,
			assigned_user_id,
			title,
			brief,
			content_type,
			channel,
			publish_window_start_at,
			publish_window_end_at,
			status,
			dependency_item_ids,
			approval_required,
			approval_status,
			metadata,
			created_at,
			updated_at
		)
		VALUES ($1, $2, $3, nullif($4, ''), nullif($5, ''), nullif($6, ''), nullif($7, ''), nullif($8, ''), nullif($9, ''), $10, $11, $12, $13, $14, $15, $16, $17::text[], $18, $19, $20::jsonb, $21, $22)
		ON CONFLICT (id) DO UPDATE SET
			topic_id = EXCLUDED.topic_id,
			content_id = EXCLUDED.content_id,
			publish_schedule_id = EXCLUDED.publish_schedule_id,
			publish_job_id = EXCLUDED.publish_job_id,
			media_account_id = EXCLUDED.media_account_id,
			assigned_user_id = EXCLUDED.assigned_user_id,
			title = EXCLUDED.title,
			brief = EXCLUDED.brief,
			content_type = EXCLUDED.content_type,
			channel = EXCLUDED.channel,
			publish_window_start_at = EXCLUDED.publish_window_start_at,
			publish_window_end_at = EXCLUDED.publish_window_end_at,
			status = EXCLUDED.status,
			dependency_item_ids = EXCLUDED.dependency_item_ids,
			approval_required = EXCLUDED.approval_required,
			approval_status = EXCLUDED.approval_status,
			metadata = EXCLUDED.metadata,
			updated_at = EXCLUDED.updated_at
	`, item.ID,
		item.WorkspaceID,
		item.CampaignID,
		item.TopicID,
		item.ContentID,
		item.PublishScheduleID,
		item.PublishJobID,
		item.MediaAccountID,
		item.AssignedUserID,
		item.Title,
		item.Brief,
		item.ContentType,
		item.Channel,
		timePtrSQLValue(item.PublishWindowStartAt),
		timePtrSQLValue(item.PublishWindowEndAt),
		item.Status,
		pgTextArray(item.DependencyItemIDs),
		item.ApprovalRequired,
		item.ApprovalStatus,
		string(metadata),
		createdAt,
		updatedAt,
	)
	return err
}

func (db *DB) SaveCampaignPlanConfirmation(ctx context.Context, topics []model.CampaignTopic, items []model.CampaignCalendarItem) error {
	if db == nil || db.conn == nil {
		return nil
	}

	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	for _, topic := range topics {
		if err := saveCampaignTopicTx(ctx, tx, topic); err != nil {
			return err
		}
	}
	for _, item := range items {
		if err := saveCampaignCalendarItemTx(ctx, tx, item); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (db *DB) SaveCampaignCopy(ctx context.Context, campaign model.Campaign, topics []model.CampaignTopic, items []model.CampaignCalendarItem) error {
	if db == nil || db.conn == nil {
		return nil
	}

	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if err := saveCampaignTx(ctx, tx, campaign); err != nil {
		return err
	}
	for _, topic := range topics {
		if err := saveCampaignTopicTx(ctx, tx, topic); err != nil {
			return err
		}
	}
	for _, item := range items {
		if err := saveCampaignCalendarItemTx(ctx, tx, item); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (db *DB) SaveCampaignOptimizationChanges(ctx context.Context, createdTopics []model.CampaignTopic, updatedTopics []model.CampaignTopic, createdItems []model.CampaignCalendarItem, updatedItems []model.CampaignCalendarItem) error {
	if db == nil || db.conn == nil {
		return nil
	}

	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	for _, topic := range createdTopics {
		if err := saveCampaignTopicTx(ctx, tx, topic); err != nil {
			return err
		}
	}
	for _, topic := range updatedTopics {
		if err := saveCampaignTopicTx(ctx, tx, topic); err != nil {
			return err
		}
	}
	for _, item := range createdItems {
		if err := saveCampaignCalendarItemTx(ctx, tx, item); err != nil {
			return err
		}
	}
	for _, item := range updatedItems {
		switch item.Status {
		case model.CampaignCalendarSkipped:
			if err := updateCampaignOptimizationPausedCalendarItemTx(ctx, tx, item); err != nil {
				return err
			}
		case model.CampaignCalendarPlanned, model.CampaignCalendarDrafting, model.CampaignCalendarReview:
			if err := updateCampaignOptimizationRescheduledCalendarItemTx(ctx, tx, item); err != nil {
				return err
			}
		default:
			return ErrCampaignOptimizationConflict
		}
	}
	return tx.Commit()
}

func updateCampaignOptimizationPausedCalendarItemTx(ctx context.Context, tx *sql.Tx, item model.CampaignCalendarItem) error {
	return updateCampaignOptimizationPausedCalendarItemExec(ctx, tx, item)
}

func updateCampaignOptimizationPausedCalendarItemExec(ctx context.Context, exec campaignSQLExecutor, item model.CampaignCalendarItem) error {
	metadata, err := json.Marshal(defaultJSONMap(item.Metadata))
	if err != nil {
		return err
	}
	updatedAt := item.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	// 优化暂停只能修改规划态行的状态和元数据，不能用整行 upsert 覆盖并发产生的执行链路。
	result, err := exec.ExecContext(ctx, `
		UPDATE campaign_calendar_items
		SET
			status = $4,
			metadata = $5::jsonb,
			updated_at = $6
		WHERE id = $1
		  AND workspace_id = $2
		  AND campaign_id = $3
		  AND (content_id IS NULL OR content_id = '')
		  AND (publish_schedule_id IS NULL OR publish_schedule_id = '')
		  AND (publish_job_id IS NULL OR publish_job_id = '')
		  AND status IN ('planned', 'drafting', 'review')
		  AND (publish_window_start_at IS NULL OR publish_window_start_at >= $6)
	`, item.ID, item.WorkspaceID, item.CampaignID, item.Status, string(metadata), updatedAt)
	if err != nil {
		return err
	}
	return campaignOptimizationRowsAffectedConflict(result)
}

func updateCampaignOptimizationRescheduledCalendarItemTx(ctx context.Context, tx *sql.Tx, item model.CampaignCalendarItem) error {
	return updateCampaignOptimizationRescheduledCalendarItemExec(ctx, tx, item)
}

func updateCampaignOptimizationRescheduledCalendarItemExec(ctx context.Context, exec campaignSQLExecutor, item model.CampaignCalendarItem) error {
	metadata, err := json.Marshal(defaultJSONMap(item.Metadata))
	if err != nil {
		return err
	}
	updatedAt := item.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	// 优化改期只允许改窗口和元数据；若行已被内容/发布链路认领，交给 handler 作为 stale conflict 返回。
	result, err := exec.ExecContext(ctx, `
		UPDATE campaign_calendar_items
		SET
			publish_window_start_at = $4,
			publish_window_end_at = $5,
			metadata = $6::jsonb,
			updated_at = $7
		WHERE id = $1
		  AND workspace_id = $2
		  AND campaign_id = $3
		  AND (content_id IS NULL OR content_id = '')
		  AND (publish_schedule_id IS NULL OR publish_schedule_id = '')
		  AND (publish_job_id IS NULL OR publish_job_id = '')
		  AND status IN ('planned', 'drafting', 'review')
		  AND (publish_window_start_at IS NULL OR publish_window_start_at >= $7)
	`, item.ID, item.WorkspaceID, item.CampaignID, timePtrSQLValue(item.PublishWindowStartAt), timePtrSQLValue(item.PublishWindowEndAt), string(metadata), updatedAt)
	if err != nil {
		return err
	}
	return campaignOptimizationRowsAffectedConflict(result)
}

func campaignOptimizationRowsAffectedConflict(result sql.Result) error {
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return ErrCampaignOptimizationConflict
	}
	return nil
}

func (db *DB) SaveCampaignMetric(ctx context.Context, item model.CampaignMetric) error {
	if db == nil || db.conn == nil {
		return nil
	}

	metadata, err := json.Marshal(defaultJSONMap(item.Metadata))
	if err != nil {
		return err
	}
	collectedAt := item.CollectedAt
	if collectedAt.IsZero() {
		collectedAt = time.Now().UTC()
	}
	createdAt := item.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}

	_, err = db.conn.ExecContext(ctx, `
		INSERT INTO campaign_metrics (
			id,
			workspace_id,
			campaign_id,
			calendar_item_id,
			content_id,
			publish_job_id,
			media_account_id,
			metric_name,
			metric_value,
			metric_unit,
			source,
			collected_at,
			metadata,
			created_at
		)
		VALUES ($1, $2, $3, nullif($4, ''), nullif($5, ''), nullif($6, ''), nullif($7, ''), $8, $9, $10, $11, $12, $13::jsonb, $14)
		ON CONFLICT (id) DO UPDATE SET
			calendar_item_id = EXCLUDED.calendar_item_id,
			content_id = EXCLUDED.content_id,
			publish_job_id = EXCLUDED.publish_job_id,
			media_account_id = EXCLUDED.media_account_id,
			metric_name = EXCLUDED.metric_name,
			metric_value = EXCLUDED.metric_value,
			metric_unit = EXCLUDED.metric_unit,
			source = EXCLUDED.source,
			collected_at = EXCLUDED.collected_at,
			metadata = EXCLUDED.metadata
	`, item.ID,
		item.WorkspaceID,
		item.CampaignID,
		item.CalendarItemID,
		item.ContentID,
		item.PublishJobID,
		item.MediaAccountID,
		item.MetricName,
		item.MetricValue,
		item.MetricUnit,
		item.Source,
		collectedAt,
		string(metadata),
		createdAt,
	)
	return err
}

func (db *DB) SaveCampaignRollup(ctx context.Context, item model.CampaignRollup) error {
	if db == nil || db.conn == nil {
		return nil
	}

	metadata, err := json.Marshal(defaultJSONMap(item.Metadata))
	if err != nil {
		return err
	}
	createdAt := item.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}

	_, err = db.conn.ExecContext(ctx, `
		INSERT INTO campaign_rollups (
			id,
			workspace_id,
			campaign_id,
			period_start,
			period_end,
			content_count,
			scheduled_count,
			published_count,
			failed_count,
			impression_count,
			engagement_count,
			click_count,
			conversion_count,
			spend_cents,
			revenue_cents,
			metadata,
			created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16::jsonb, $17)
		ON CONFLICT (id) DO UPDATE SET
			period_start = EXCLUDED.period_start,
			period_end = EXCLUDED.period_end,
			content_count = EXCLUDED.content_count,
			scheduled_count = EXCLUDED.scheduled_count,
			published_count = EXCLUDED.published_count,
			failed_count = EXCLUDED.failed_count,
			impression_count = EXCLUDED.impression_count,
			engagement_count = EXCLUDED.engagement_count,
			click_count = EXCLUDED.click_count,
			conversion_count = EXCLUDED.conversion_count,
			spend_cents = EXCLUDED.spend_cents,
			revenue_cents = EXCLUDED.revenue_cents,
			metadata = EXCLUDED.metadata
	`, item.ID,
		item.WorkspaceID,
		item.CampaignID,
		item.PeriodStart,
		item.PeriodEnd,
		item.ContentCount,
		item.ScheduledCount,
		item.PublishedCount,
		item.FailedCount,
		item.ImpressionCount,
		item.EngagementCount,
		item.ClickCount,
		item.ConversionCount,
		item.SpendCents,
		item.RevenueCents,
		string(metadata),
		createdAt,
	)
	return err
}

func decodeJSONMap(value string) map[string]any {
	var result map[string]any
	if err := json.Unmarshal([]byte(value), &result); err == nil && result != nil {
		return result
	}
	return map[string]any{}
}

func defaultJSONMap(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	return value
}

func timePtrSQLValue(value *time.Time) any {
	if value == nil {
		return nil
	}
	return *value
}
