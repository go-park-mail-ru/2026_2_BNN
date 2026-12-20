SELECT id, chat_id, role, content, reasoning, tool_calls, COALESCE(tool_call_id, ''), created_at
FROM ai_messages
WHERE chat_id = $1
ORDER BY seq;