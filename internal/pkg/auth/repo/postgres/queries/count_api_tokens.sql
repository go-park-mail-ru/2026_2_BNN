SELECT count(*)
FROM api_tokens
WHERE user_id = $1 AND expires_at > now();