SELECT n.version
FROM notes n
JOIN note_shares s ON s.note_id = n.id
WHERE n.id = $1
  AND s.token_hash = $2
  AND s.revoked_at IS NULL
  AND s.expires_at > statement_timestamp();
  