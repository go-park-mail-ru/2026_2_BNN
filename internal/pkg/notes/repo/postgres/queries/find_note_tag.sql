SELECT t.id
FROM notes n
JOIN tags t ON t.created_by = n.created_by
WHERE n.id = $1 AND lower(t.name) = lower($2)
ORDER BY t.name = $2 DESC
LIMIT 1
FOR KEY SHARE OF t;