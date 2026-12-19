INSERT INTO ai_chats (id, user_id, title, provider)
VALUES ($1, $2, $3, $4)
RETURNING created_at, updated_at;