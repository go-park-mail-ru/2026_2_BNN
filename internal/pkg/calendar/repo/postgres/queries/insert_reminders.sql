INSERT INTO note_calendar_reminders (event_id, offset_minutes, remind_at)
SELECT $1, desired.offset_minutes, desired.remind_at
FROM unnest($2::integer[], $3::timestamptz[]) AS desired(offset_minutes, remind_at)
ON CONFLICT (event_id, offset_minutes) DO NOTHING;
