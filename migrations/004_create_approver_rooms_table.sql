-- Migration: 004_create_approver_rooms_table.sql
-- Description: Create approver_rooms table for CampusSpace Backend

CREATE TABLE IF NOT EXISTS approver_rooms (
    id BIGSERIAL PRIMARY KEY,
    approver_id BIGINT NOT NULL REFERENCES users(id),
    room_id BIGINT NOT NULL REFERENCES rooms(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_approver_rooms_approver_room UNIQUE (approver_id, room_id)
);

-- Index pendukung untuk query penugasan approver per pengguna maupun per ruangan
CREATE INDEX IF NOT EXISTS idx_approver_rooms_approver_id ON approver_rooms (approver_id);
CREATE INDEX IF NOT EXISTS idx_approver_rooms_room_id ON approver_rooms (room_id);
