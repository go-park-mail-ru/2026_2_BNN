SELECT id, type, actor_id IS NOT DISTINCT FROM $2, read_at, created_at >= clock_timestamp() - $3::interval
FROM note_notifications
WHERE user_id = $1
ORDER BY sequence DESC
LIMIT 1
FOR UPDATE;
