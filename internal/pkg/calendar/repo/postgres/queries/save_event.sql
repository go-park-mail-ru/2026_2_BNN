INSERT INTO note_calendar_events (user_id, note_id, scheduled_at, time_zone)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id, note_id) DO UPDATE SET
    scheduled_at = EXCLUDED.scheduled_at,
    time_zone = EXCLUDED.time_zone
RETURNING id;