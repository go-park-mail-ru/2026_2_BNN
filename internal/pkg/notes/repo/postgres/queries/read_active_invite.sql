SELECT id, note_id, role, expires_at
FROM note_invites
WHERE note_id = $1
  AND revoked_at IS NULL
  AND expires_at > clock_timestamp();
