BEGIN;

CREATE INDEX IF NOT EXISTS idx_media_account_metric_snapshots_history_cursor
    ON media_account_metric_snapshots(workspace_id, media_account_id, captured_at DESC, created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_content_metrics_history_cursor
    ON content_metrics(workspace_id, metric_date DESC, captured_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_content_metrics_platform_history_cursor
    ON content_metrics(workspace_id, platform_id, metric_date DESC, captured_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_content_metrics_account_history_cursor
    ON content_metrics(workspace_id, media_account_id, metric_date DESC, captured_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_content_metrics_content_history_cursor
    ON content_metrics(workspace_id, content_id, metric_date DESC, captured_at DESC, id DESC);

COMMIT;
