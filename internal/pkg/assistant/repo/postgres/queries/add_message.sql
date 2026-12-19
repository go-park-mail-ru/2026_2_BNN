INSERT INTO ai_messages (id, chat_id, role, content, tool_calls, tool_call_id)
VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))
RETURNING created_at;
