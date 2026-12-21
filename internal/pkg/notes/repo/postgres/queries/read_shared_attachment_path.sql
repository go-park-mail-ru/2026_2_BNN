SELECT visible.path
FROM attachments requested
JOIN blocks b ON b.id = requested.block_id
JOIN notes n ON n.id = b.note_id
JOIN note_shares s ON s.note_id = n.id
JOIN LATERAL (
    SELECT candidate.id, candidate.path
    FROM (
        SELECT a.id, a.path, count(*) OVER () AS matches
        FROM attachments a
        WHERE a.block_id = b.id
          AND b.content->>'type' IN ('image', 'file')
          AND (COALESCE(b.content->>'attachmentId', '') = ''
               OR a.id::text = b.content->>'attachmentId')
    ) candidate
    WHERE candidate.matches = 1
) visible ON visible.id = requested.id
WHERE requested.id = $2 AND b.id = ANY(n.block_ids)
  AND s.token_hash = $1 AND s.revoked_at IS NULL
  AND s.expires_at > statement_timestamp();
