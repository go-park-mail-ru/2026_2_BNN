INSERT INTO ai_connections (user_id, provider, api_key, key_hint, model)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (user_id, provider) DO UPDATE
SET api_key    = EXCLUDED.api_key,
    key_hint   = EXCLUDED.key_hint,
    model      = EXCLUDED.model,
    updated_at = now()
RETURNING created_at, updated_at;