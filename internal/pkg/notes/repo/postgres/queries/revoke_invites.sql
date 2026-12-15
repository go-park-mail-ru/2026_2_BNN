UPDATE note_invites
SET revoked_at = clock_timestamp()
WHERE note_id = $1 AND revoked_at IS NULL;
