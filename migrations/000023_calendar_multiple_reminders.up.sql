ALTER TABLE note_calendar_events
    ADD COLUMN time_zone TEXT NOT NULL DEFAULT 'UTC';

CREATE TABLE note_calendar_reminders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL REFERENCES note_calendar_events(id) ON DELETE CASCADE,
    offset_minutes INTEGER NOT NULL,
    remind_at TIMESTAMPTZ NOT NULL,
    reminded_at TIMESTAMPTZ,

    UNIQUE (event_id, offset_minutes)
);

CREATE INDEX note_calendar_reminders_pending_idx
    ON note_calendar_reminders (remind_at, id)
    WHERE reminded_at IS NULL;

INSERT INTO note_calendar_reminders (event_id, offset_minutes, remind_at, reminded_at)
SELECT id, remind_before_minutes, remind_at, reminded_at
FROM note_calendar_events
WHERE remind_before_minutes IS NOT NULL;

ALTER TABLE calendar_push_jobs
    ADD COLUMN reminder_id UUID REFERENCES note_calendar_reminders(id) ON DELETE CASCADE;

UPDATE calendar_push_jobs AS job
SET reminder_id = reminder.id
FROM note_calendar_reminders AS reminder
WHERE reminder.event_id = job.event_id;

-- Задания без исходного напоминания больше не могут быть доставлены.
DELETE FROM calendar_push_jobs WHERE reminder_id IS NULL;

ALTER TABLE calendar_push_jobs
    ALTER COLUMN reminder_id SET NOT NULL,
    DROP COLUMN event_id;

CREATE INDEX calendar_push_jobs_reminder_idx ON calendar_push_jobs (reminder_id);

DROP TRIGGER calendar_event_rescheduled ON note_calendar_events;
DROP FUNCTION clear_rescheduled_calendar_push_jobs();

ALTER TABLE note_calendar_events
    DROP COLUMN remind_before_minutes,
    DROP COLUMN remind_at,
    DROP COLUMN reminded_at;
