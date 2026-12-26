ALTER TABLE files
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

DROP INDEX IF EXISTS idx_files_user_created;

CREATE INDEX IF NOT EXISTS idx_files_user_active_cursor
    ON files (user_id, created_at DESC, id DESC)
    WHERE deleted_at IS NULL;