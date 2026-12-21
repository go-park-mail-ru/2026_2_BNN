SELECT model, api_key
FROM ai_connections
WHERE user_id = $1 AND provider = $2;
