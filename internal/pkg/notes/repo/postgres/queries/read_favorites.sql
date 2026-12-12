SELECT
    n.id,
    n.parent_note_id,
    n.created_by,
    n.title,
    n.header,
    n.cover_preset,
    n.cover_color,
    n.icon,
    n.icon_preset,
    n.icon_color,
    n.icon_image,
    n.created_at,
    n.updated_at
FROM favorite AS f
JOIN notes AS n ON n.id = f.note_id
WHERE f.user_id = $1
  AND (
      n.created_by = $1
      OR EXISTS (
          SELECT 1
          FROM note_collaborators AS nc
          WHERE nc.note_id = n.id
            AND nc.user_id = $1
            AND nc.role IN ('editor', 'viewer')
      )
  )
ORDER BY n.updated_at DESC, n.id DESC;
