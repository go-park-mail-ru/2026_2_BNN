SELECT n.id, n.parent_note_id, n.created_by, n.title, n.header, n.cover_preset, n.cover_color, n.icon, n.icon_preset, n.icon_color, n.icon_image, n.created_at, n.updated_at,
    CASE WHEN n.created_by = $1 THEN 'owner' ELSE nc.role END AS role
FROM notes n
LEFT JOIN note_collaborators nc ON nc.note_id = n.id AND nc.user_id = $1
WHERE (n.created_by = $1 OR nc.user_id = $1)
  AND EXISTS (
      SELECT 1
      FROM note_tags nt
      JOIN tags t ON t.id = nt.tag_id
      WHERE nt.note_id = n.id AND lower(t.name) = lower($2)
  )
ORDER BY n.updated_at DESC, n.id
LIMIT $3 OFFSET $4;