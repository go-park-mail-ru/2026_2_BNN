DELETE FROM note_calendar_events
WHERE user_id = $1 AND note_id = $2;
