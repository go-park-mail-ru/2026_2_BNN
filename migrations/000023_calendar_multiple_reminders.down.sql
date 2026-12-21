DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM note_calendar_reminders
        GROUP BY event_id
        HAVING count(*) > 1
    ) OR EXISTS (
        SELECT 1
        FROM note_calendar_reminders
        WHERE offset_minutes NOT IN (0, 5, 10)
    ) THEN
        RAISE EXCEPTION 'Calendar reminders cannot be represented by the previous schema';
    END IF;
END;
$$;

ALTER TABLE note_calendar_events
    ADD COLUMN remind_before_minutes SMALLINT,
    ADD COLUMN remind_at TIMESTAMPTZ,
    ADD COLUMN reminded_at TIMESTAMPTZ;

UPDATE note_calendar_events AS event
SET remind_before_minutes = reminder.offset_minutes,
    remind_at = reminder.remind_at,
    reminded_at = reminder.reminded_at
FROM note_calendar_reminders AS reminder
WHERE reminder.event_id = event.id;

ALTER TABLE note_calendar_events
    ADD CONSTRAINT note_calendar_events_reminder_offset_check
        CHECK (remind_before_minutes IN (0, 5, 10)),
    ADD CONSTRAINT note_calendar_events_reminder_time_check
        CHECK (
            (remind_before_minutes IS NULL AND remind_at IS NULL AND reminded_at IS NULL)
            OR
            (remind_before_minutes IS NOT NULL AND remind_at IS NOT NULL
                AND remind_at = scheduled_at - remind_before_minutes * INTERVAL '1 minute')
        );

CREATE INDEX note_calendar_events_pending_reminder_idx
    ON note_calendar_events (remind_at, id)
    WHERE remind_at IS NOT NULL AND reminded_at IS NULL;

ALTER TABLE calendar_push_jobs
    ADD COLUMN event_id UUID REFERENCES note_calendar_events(id) ON DELETE CASCADE;

UPDATE calendar_push_jobs AS job
SET event_id = reminder.event_id
FROM note_calendar_reminders AS reminder
WHERE reminder.id = job.reminder_id;

ALTER TABLE calendar_push_jobs
    ALTER COLUMN event_id SET NOT NULL,
    DROP COLUMN reminder_id;

CREATE INDEX calendar_push_jobs_event_idx ON calendar_push_jobs (event_id);

DROP TABLE note_calendar_reminders;
ALTER TABLE note_calendar_events DROP COLUMN time_zone;

CREATE FUNCTION clear_rescheduled_calendar_push_jobs()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    DELETE FROM calendar_push_jobs WHERE event_id = OLD.id;
    RETURN NEW;
END;
$$;

CREATE TRIGGER calendar_event_rescheduled
    AFTER UPDATE OF scheduled_at, remind_before_minutes ON note_calendar_events
    FOR EACH ROW
    WHEN (
        OLD.scheduled_at IS DISTINCT FROM NEW.scheduled_at
        OR OLD.remind_before_minutes IS DISTINCT FROM NEW.remind_before_minutes
    )
    EXECUTE FUNCTION clear_rescheduled_calendar_push_jobs();
