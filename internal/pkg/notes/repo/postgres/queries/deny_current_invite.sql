INSERT INTO note_invite_denials (invite_id, user_id)
SELECT id, $2
FROM note_invites
WHERE note_id = $1
  AND revoked_at IS NULL
  AND expires_at > clock_timestamp()
ON CONFLICT (invite_id, user_id) DO NOTHING;
