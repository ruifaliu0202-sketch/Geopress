BEGIN;

ALTER TABLE knowledge_chunks
    ADD COLUMN IF NOT EXISTS embedding_provider TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS embedding_model TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS embedding_dimensions INT NOT NULL DEFAULT 0;

ALTER TABLE knowledge_processing_tasks
    ALTER COLUMN asset_id DROP NOT NULL;

CREATE INDEX IF NOT EXISTS idx_knowledge_chunks_embedding_vector
    ON knowledge_chunks USING ivfflat (embedding vector_cosine_ops)
    WHERE embedding IS NOT NULL AND embedding_status = 'ready';

CREATE INDEX IF NOT EXISTS idx_knowledge_chunks_embedding_model
    ON knowledge_chunks(workspace_id, embedding_provider, embedding_model, embedding_dimensions, embedding_status);

COMMIT;
