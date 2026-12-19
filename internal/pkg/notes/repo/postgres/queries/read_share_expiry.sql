SELECT expires_at
FROM note_shares
WHERE note_id = $1 AND revoked_at IS NULL
  AND expires_at > statement_timestamp();
