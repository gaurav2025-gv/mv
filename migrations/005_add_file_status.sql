ALTER TABLE files
    ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'ready';

CREATE INDEX IF NOT EXISTS idx_files_user_sha256
    ON files (user_id, sha256)
    WHERE deleted_at IS NULL AND status = 'ready';