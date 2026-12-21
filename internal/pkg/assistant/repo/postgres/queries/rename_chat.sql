UPDATE ai_chats
SET title = $3
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, title, provider, full_access, created_at, updated_at;