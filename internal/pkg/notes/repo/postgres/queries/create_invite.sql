INSERT INTO note_invites (id, note_id, expires_at)
VALUES ($1, $2, clock_timestamp() + $3::interval)
RETURNING id, note_id, role, expires_at;
