BEGIN;

ALTER TABLE media_account_sync_jobs
    ADD COLUMN IF NOT EXISTS request_hash TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS attempt_count INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS max_attempts INT NOT NULL DEFAULT 3,
    ADD COLUMN IF NOT EXISTS last_attempt_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS next_attempt_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS lease_owner TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS lease_token TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS lease_expires_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_error_code TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS attempt_history JSONB NOT NULL DEFAULT '[]'::jsonb;

UPDATE media_account_sync_jobs
SET
    status = CASE WHEN attempt_count >= max_attempts THEN 'failed' ELSE 'retry_wait' END,
    next_attempt_at = CASE WHEN attempt_count >= max_attempts THEN NULL ELSE now() END,
    lease_owner = '',
    lease_token = '',
    lease_expires_at = NULL,
    last_error_code = 'lease_expired',
    error_message = CASE WHEN error_message = '' THEN 'worker lease expired during migration' ELSE error_message END,
    finished_at = CASE WHEN attempt_count >= max_attempts THEN now() ELSE NULL END,
    updated_at = now()
WHERE status = 'running';

UPDATE media_account_sync_jobs
SET next_attempt_at = requested_at
WHERE status IN ('queued', 'retry_wait')
  AND next_attempt_at IS NULL;

UPDATE media_account_sync_jobs
SET request_hash = md5(sync_type || ':' || request_payload::text)
WHERE request_hash = '';

UPDATE media_account_sync_jobs
SET max_attempts = GREATEST(max_attempts, 1),
    attempt_count = LEAST(GREATEST(attempt_count, 0), GREATEST(max_attempts, 1));

ALTER TABLE media_account_sync_jobs
    DROP CONSTRAINT IF EXISTS media_account_sync_jobs_status_check;

ALTER TABLE media_account_sync_jobs
    ADD CONSTRAINT media_account_sync_jobs_status_check
    CHECK (status IN ('queued', 'retry_wait', 'running', 'completed', 'failed', 'unsupported', 'pending_reconcile'));

ALTER TABLE media_account_sync_jobs
    DROP CONSTRAINT IF EXISTS media_account_sync_jobs_attempts_check;

ALTER TABLE media_account_sync_jobs
    ADD CONSTRAINT media_account_sync_jobs_attempts_check
    CHECK (attempt_count >= 0 AND max_attempts > 0 AND attempt_count <= max_attempts);

CREATE INDEX IF NOT EXISTS idx_media_account_sync_jobs_due
    ON media_account_sync_jobs(status, next_attempt_at, requested_at, id)
    WHERE status IN ('queued', 'retry_wait');

CREATE INDEX IF NOT EXISTS idx_media_account_sync_jobs_expired_lease
    ON media_account_sync_jobs(lease_expires_at)
    WHERE status = 'running';

CREATE UNIQUE INDEX IF NOT EXISTS idx_media_account_sync_jobs_one_running_account
    ON media_account_sync_jobs(media_account_id)
    WHERE status = 'running';

COMMIT;
