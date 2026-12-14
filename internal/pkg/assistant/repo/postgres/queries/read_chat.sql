SELECT id, user_id, title, provider, full_access, created_at, updated_at
FROM ai_chats
WHERE id = $1 AND user_id = $2;