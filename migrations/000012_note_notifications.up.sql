CREATE TABLE note_notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sequence BIGSERIAL NOT NULL UNIQUE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type TEXT NOT NULL CHECK (type IN ('note_edited','note_deleted')),
    actor_id UUID REFERENCES users(id) ON DELETE SET NULL,
    actor_login TEXT NOT NULL,
    note_id UUID NOT NULL,
    note_title VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    read_at TIMESTAMPTZ
);
CREATE INDEX note_notifications_feed_idx ON note_notifications(user_id, sequence DESC);
CREATE INDEX note_notifications_unread_idx ON note_notifications(user_id) WHERE read_at IS NULL;

