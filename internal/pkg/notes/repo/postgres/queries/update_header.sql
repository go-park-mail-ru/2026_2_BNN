UPDATE notes AS n
SET header = $2
FROM notes AS old
WHERE n.id = $1
  AND old.id = n.id
RETURNING old.header;
