SELECT created_by
FROM tags
WHERE id = $1
FOR UPDATE;
