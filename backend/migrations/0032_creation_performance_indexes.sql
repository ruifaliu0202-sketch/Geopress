BEGIN;

CREATE INDEX IF NOT EXISTS idx_content_metrics_workspace_job_captured
    ON content_metrics(workspace_id, publish_job_id, captured_at DESC, metric_date DESC, created_at DESC)
    WHERE publish_job_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_publish_results_workspace_job_created
    ON publish_results(workspace_id, job_id, created_at DESC);

COMMIT;
