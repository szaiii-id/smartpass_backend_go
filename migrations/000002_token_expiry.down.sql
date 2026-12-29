DROP INDEX idx_api_tokens_expires_at ON api_tokens;
ALTER TABLE api_tokens DROP COLUMN expires_at;
