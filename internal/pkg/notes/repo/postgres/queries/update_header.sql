UPDATE notes AS n
SET header = $2, cover_preset = $3, cover_color = $4
FROM notes AS old
WHERE n.id = $1
  AND old.id = n.id
RETURNING old.header;
