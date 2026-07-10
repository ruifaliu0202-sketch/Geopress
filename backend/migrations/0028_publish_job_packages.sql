BEGIN;

ALTER TABLE publish_jobs
    ADD COLUMN IF NOT EXISTS package_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS package_version INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS package_digest TEXT NOT NULL DEFAULT '';

ALTER TABLE publish_jobs DROP CONSTRAINT IF EXISTS publish_jobs_package_version_check;

ALTER TABLE publish_jobs
    ADD CONSTRAINT publish_jobs_package_version_check
    CHECK (package_version >= 0);

WITH downgraded_jobs AS (
    UPDATE publish_jobs
    SET status = 'manual_pending',
        last_message = '缺少已确认发布包，请重新确认后发布。',
        attribution_metadata = attribution_metadata || jsonb_build_object(
            'packageFallback', 'missing_confirmed_package',
            'fallbackAt', now()
        ),
        updated_at = now()
    WHERE status = 'queued'
      AND (
          package_version = 0
          OR package_digest = ''
          OR package_snapshot = '{}'::jsonb
      )
    RETURNING schedule_id
)
UPDATE publish_schedules
SET enabled = FALSE,
    updated_at = now()
WHERE id IN (
      SELECT schedule_id
      FROM downgraded_jobs
      WHERE schedule_id IS NOT NULL
  );

CREATE INDEX IF NOT EXISTS idx_publish_jobs_due
    ON publish_jobs(status, scheduled_at)
    WHERE status = 'queued';

CREATE INDEX IF NOT EXISTS idx_publish_jobs_running_account
    ON publish_jobs(media_account_id)
    WHERE status = 'running';

COMMIT;
