INSERT INTO note_shares (note_id, token_hash, created_at, expires_at)
VALUES ($1, $2, statement_timestamp(), statement_timestamp() + $3::interval)
ON CONFLICT (note_id) DO UPDATE SET
    token_hash = EXCLUDED.token_hash,
    created_at = EXCLUDED.created_at,
    expires_at = EXCLUDED.expires_at,
    revoked_at = NULL
RETURNING expires_at;
