SELECT n.id
FROM notes n
WHERE n.id = $2
  AND (
      n.created_by = $1 OR EXISTS (
          SELECT 1
          FROM note_collaborators nc
          WHERE nc.note_id = n.id AND nc.user_id = $1
      )
  )
FOR UPDATE OF n;
