INSERT INTO ai_messages (id, chat_id, role, content, reasoning, tool_calls, tool_call_id)
VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''))
RETURNING created_at;
