SELECT role, revoked_at IS NULL AND expires_at > clock_timestamp()
FROM note_invites
WHERE id = $1 AND note_id = $2;
