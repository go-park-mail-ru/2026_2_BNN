UPDATE ai_chats
SET updated_at = now(),
    title = CASE WHEN title = '' THEN $2 ELSE title END
WHERE id = $1;
