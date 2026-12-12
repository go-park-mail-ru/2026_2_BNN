SELECT n.id, n.parent_note_id, n.created_by, n.title, n.updated_at,
    CASE WHEN n.created_by = $1 THEN 'owner' ELSE nc.role END AS role,
    b.id, b.content, b.created_at, b.updated_at, b.version
FROM notes n
LEFT JOIN note_collaborators nc ON nc.note_id = n.id AND nc.user_id = $1
CROSS JOIN unnest(n.block_ids) WITH ORDINALITY AS o(block_id, pos)
JOIN blocks b ON b.id = o.block_id
WHERE (n.created_by = $1 OR nc.user_id = $1)
  AND ($2::uuid IS NULL OR n.id = $2)
  AND b.content->>'type' = 'checklist'
  AND b.content->'checked' IS DISTINCT FROM 'true'::jsonb
ORDER BY n.updated_at DESC, n.id, o.pos
LIMIT $3;