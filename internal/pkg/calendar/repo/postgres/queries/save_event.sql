INSERT INTO note_calendar_events (
    user_id, note_id, scheduled_at, remind_before_minutes, remind_at
)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (user_id, note_id) DO UPDATE SET
    scheduled_at = EXCLUDED.scheduled_at,
    remind_before_minutes = EXCLUDED.remind_before_minutes,
    remind_at = EXCLUDED.remind_at,
    reminded_at = NULL;
