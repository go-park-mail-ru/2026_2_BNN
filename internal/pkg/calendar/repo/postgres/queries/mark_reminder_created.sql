UPDATE note_calendar_reminders
SET reminded_at = clock_timestamp()
WHERE id = $1;