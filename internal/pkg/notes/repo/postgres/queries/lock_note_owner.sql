SELECT created_by
FROM notes
WHERE id = $1
FOR UPDATE;
