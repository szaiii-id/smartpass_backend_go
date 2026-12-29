ALTER TABLE api_tokens ADD COLUMN expires_at DATETIME NULL;

-- Existing sessions get a bounded lifetime instead of living forever.
UPDATE api_tokens SET expires_at = DATE_ADD(created_at, INTERVAL 7 DAY);

-- The sentinel default keeps inserts from an old instance valid during a
-- rolling deploy; such rows are already expired and rejected by the new
-- middleware. New code always writes expires_at explicitly.

ALTER TABLE api_tokens MODIFY expires_at DATETIME NOT NULL DEFAULT '1970-01-01 00:00:01';
CREATE INDEX idx_api_tokens_expires_at ON api_tokens (expires_at);
