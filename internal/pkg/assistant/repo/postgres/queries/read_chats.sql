SELECT id, user_id, title, provider, full_access, created_at, updated_at
FROM ai_chats
WHERE user_id = $1
ORDER BY updated_at DESC, id;