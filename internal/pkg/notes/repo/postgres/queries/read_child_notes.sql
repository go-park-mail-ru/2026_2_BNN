SELECT n.id, n.parent_note_id, n.created_by, n.title, n.header, n.cover_preset, n.cover_color, n.icon, n.icon_preset, n.icon_color, n.icon_image, n.created_at, n.updated_at,
    CASE WHEN n.created_by = $1 THEN 'owner' ELSE nc.role END AS role
FROM notes n
LEFT JOIN note_collaborators nc ON nc.note_id = n.id AND nc.user_id = $1
WHERE n.parent_note_id = $2
  AND (n.created_by = $1 OR nc.user_id = $1)
ORDER BY n.created_at, n.id;