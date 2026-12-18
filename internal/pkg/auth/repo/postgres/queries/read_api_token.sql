SELECT id, user_id, name, created_at, expires_at, last_used_at
FROM api_tokens
WHERE token_hash = $1;