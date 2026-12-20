DELETE FROM note_notifications
WHERE id = $1 AND user_id = $2;
