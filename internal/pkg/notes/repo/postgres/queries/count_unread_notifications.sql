SELECT count(*)
FROM note_notifications
WHERE user_id = $1 AND read_at IS NULL;
