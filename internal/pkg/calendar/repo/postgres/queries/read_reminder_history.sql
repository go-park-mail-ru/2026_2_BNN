SELECT id::text, created_at, read_at
FROM note_notifications
WHERE user_id = $1 AND note_id = $2 AND type = 'note_reminder'
ORDER BY sequence DESC
LIMIT $3;
