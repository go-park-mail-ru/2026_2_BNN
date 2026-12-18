WITH RECURSIVE subtree AS (
    SELECT id FROM notes WHERE id = $1
    UNION ALL
    SELECT n.id FROM notes n JOIN subtree s ON n.parent_note_id = s.id
)
SELECT n.id
FROM notes n
JOIN subtree s ON s.id = n.id
ORDER BY n.id
FOR UPDATE OF n;
