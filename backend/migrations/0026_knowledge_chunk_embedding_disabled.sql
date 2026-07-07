BEGIN;

ALTER TABLE knowledge_chunks
    DROP CONSTRAINT IF EXISTS knowledge_chunks_embedding_status_check;

ALTER TABLE knowledge_chunks
    ALTER COLUMN embedding_status SET DEFAULT 'disabled',
    ADD CONSTRAINT knowledge_chunks_embedding_status_check
        CHECK (embedding_status IN ('disabled', 'pending', 'processing', 'ready', 'failed', 'skipped'));

COMMIT;
