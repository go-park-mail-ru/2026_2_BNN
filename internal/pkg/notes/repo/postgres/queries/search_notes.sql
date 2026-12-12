-- Символы U+E000–U+E007 — разметка жирного, курсива и т. п. внутри текста блока, при поиске их убираем.
SELECT n.id, n.parent_note_id, n.created_by, n.title, n.header, n.cover_preset, n.cover_color, n.icon, n.icon_preset, n.icon_color, n.icon_image, n.created_at, n.updated_at,
    CASE WHEN n.created_by = $1 THEN 'owner' ELSE nc.role END AS role
FROM notes n
LEFT JOIN note_collaborators nc ON nc.note_id = n.id AND nc.user_id = $1
WHERE (n.created_by = $1 OR nc.user_id = $1)
  AND (
      strpos(lower(n.title), lower($2)) > 0
      OR EXISTS (
          SELECT 1
          FROM unnest(n.block_ids) AS o(block_id)
          JOIN blocks b ON b.id = o.block_id
          WHERE strpos(lower(translate(b.content->>'text', E'', '')), lower($2)) > 0
      )
  )
ORDER BY n.updated_at DESC, n.id
LIMIT $3;