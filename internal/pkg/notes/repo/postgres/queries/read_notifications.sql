SELECT f.id, f.sequence, f.type, f.actor_login, f.note_id, f.note_title, f.created_at, f.read_at,
    EXISTS (
        SELECT 1
        FROM notes n
        WHERE n.id = f.note_id
          AND (n.created_by = $1 OR EXISTS (
              SELECT 1 FROM note_collaborators nc WHERE nc.note_id = n.id AND nc.user_id = $1
          ))
    )
FROM note_notifications f
WHERE f.user_id = $1 AND ($2::bigint = 0 OR f.sequence < $2)
ORDER BY f.sequence DESC
LIMIT $3;
