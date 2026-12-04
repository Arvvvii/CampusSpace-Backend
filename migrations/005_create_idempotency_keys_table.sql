-- Migration: 005_create_idempotency_keys_table.sql
-- Description: Create idempotency_keys table for preventing duplicate booking creation on retry

CREATE TABLE IF NOT EXISTS idempotency_keys (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    endpoint VARCHAR(100) NOT NULL,
    idempotency_key VARCHAR(128) NOT NULL,
    request_hash CHAR(64) NOT NULL,
    response_status INT NULL,
    response_body JSONB NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT uq_idempotency_keys_user_endpoint_key UNIQUE (user_id, endpoint, idempotency_key)
);

-- Index untuk membantu pemeriksaan key yang sudah kedaluwarsa (TTL 24 jam)
CREATE INDEX IF NOT EXISTS idx_idempotency_keys_expires_at ON idempotency_keys (expires_at);

