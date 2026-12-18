UPDATE note_calendar_events
SET reminded_at = clock_timestamp()
WHERE id = $1;
