package database

import (
	"context"
	"fmt"

	"geopress/backend/internal/model"
)

func (db *DB) loadPublishResults(ctx context.Context, workspaceID string) ([]model.PublishResultRecord, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT id, workspace_id, job_id, media_account_id, status,
			COALESCE(external_url, ''), COALESCE(external_id, ''), response::text,
			COALESCE(error_message, ''), created_at
		FROM publish_results
		WHERE workspace_id = $1
		ORDER BY created_at DESC, id DESC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.PublishResultRecord{}
	for rows.Next() {
		var item model.PublishResultRecord
		var response string
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.JobID, &item.MediaAccountID, &item.Status, &item.ExternalURL, &item.ExternalID, &response, &item.ErrorMessage, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.Response = decodeAnyMap(response)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) loadPublishJobRuns(ctx context.Context, workspaceID string) ([]model.PublishJobRun, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT id, workspace_id, job_id, attempt, status,
			prepared_post::text, publish_result::text, COALESCE(error_message, ''),
			COALESCE(created_by, ''), started_at, finished_at, created_at, updated_at
		FROM publish_job_runs
		WHERE workspace_id = $1
		ORDER BY created_at DESC, id DESC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.PublishJobRun{}
	for rows.Next() {
		item, err := scanPublishJobRun(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (db *DB) LoadMediaPublishWorkloadAssociations(ctx context.Context, workspaceID string) ([]model.PublishResultRecord, []model.PublishJobRun, error) {
	if db == nil || db.conn == nil {
		return nil, nil, nil
	}
	results, err := db.loadPublishResults(ctx, workspaceID)
	if err != nil {
		return nil, nil, fmt.Errorf("load publish workload results: %w", err)
	}
	runs, err := db.loadPublishJobRuns(ctx, workspaceID)
	if err != nil {
		return nil, nil, fmt.Errorf("load publish workload runs: %w", err)
	}
	return results, runs, nil
}
