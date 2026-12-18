UPDATE note_notifications
SET read_at = COALESCE(read_at, clock_timestamp())
WHERE id = $1 AND user_id = $2;
