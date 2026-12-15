SELECT id, user_id, name, created_at, expires_at, last_used_at
FROM api_tokens
WHERE user_id = $1
ORDER BY created_at DESC;