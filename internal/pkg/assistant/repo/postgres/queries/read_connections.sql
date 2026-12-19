SELECT user_id, provider, model, key_hint, created_at, updated_at
FROM ai_connections
WHERE user_id = $1
ORDER BY provider;