SELECT n.id, n.title, p.user_id
FROM notes n
CROSS JOIN LATERAL (
    SELECT n.created_by AS user_id
    UNION
    SELECT nc.user_id FROM note_collaborators nc WHERE nc.note_id = n.id
) p
WHERE n.id = ANY($1::uuid[]) AND p.user_id <> $2
ORDER BY n.id, p.user_id;
