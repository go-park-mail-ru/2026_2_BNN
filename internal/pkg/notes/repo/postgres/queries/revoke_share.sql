UPDATE note_shares
SET revoked_at = statement_timestamp()
WHERE note_id = $1 AND revoked_at IS NULL;
