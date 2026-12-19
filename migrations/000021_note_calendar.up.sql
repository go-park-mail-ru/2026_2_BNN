CREATE TABLE note_calendar_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    note_id UUID NOT NULL REFERENCES notes(id) ON DELETE CASCADE,

    scheduled_at TIMESTAMPTZ NOT NULL,
    remind_before_minutes SMALLINT,
    remind_at TIMESTAMPTZ,
    reminded_at TIMESTAMPTZ,

    CONSTRAINT note_calendar_events_user_note_unique
        UNIQUE (user_id, note_id),

    CONSTRAINT note_calendar_events_reminder_offset_check
        CHECK (remind_before_minutes IN (0, 5, 10)),

    CONSTRAINT note_calendar_events_reminder_time_check
        CHECK (
            (
                remind_before_minutes IS NULL
                AND remind_at IS NULL
                AND reminded_at IS NULL
            )
            OR
            (
                remind_before_minutes IS NOT NULL
                AND remind_at IS NOT NULL
                AND remind_at = scheduled_at
                    - remind_before_minutes * INTERVAL '1 minute'
            )
        )
);

CREATE INDEX note_calendar_events_user_date_idx
    ON note_calendar_events (user_id, scheduled_at, note_id);

CREATE INDEX note_calendar_events_note_idx
    ON note_calendar_events (note_id);

CREATE INDEX note_calendar_events_pending_reminder_idx
    ON note_calendar_events (remind_at, id)
    WHERE remind_at IS NOT NULL AND reminded_at IS NULL;

CREATE FUNCTION clear_revoked_note_calendar()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    DELETE FROM note_calendar_events
    WHERE user_id = OLD.user_id
      AND note_id = OLD.note_id;

    RETURN OLD;
END;
$$;

CREATE TRIGGER note_collaborator_calendar_delete
    AFTER DELETE ON note_collaborators
    FOR EACH ROW
    EXECUTE FUNCTION clear_revoked_note_calendar();
