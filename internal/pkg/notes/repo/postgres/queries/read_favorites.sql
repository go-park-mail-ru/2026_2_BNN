SELECT n.id, n.parent_note_id, n.created_by, n.title, n.header, n.icon, n.created_at, n.updated_at
FROM favorite f
JOIN notes n ON n.id = f.note_id
LEFT JOIN note_collaborators nc ON nc.note_id = n.id AND nc.user_id = f.user_id
WHERE f.user_id = $1
  AND (n.created_by = $1 OR nc.user_id IS NOT NULL)
ORDER BY n.updated_at DESC;
