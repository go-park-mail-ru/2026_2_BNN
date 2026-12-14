UPDATE notes AS n
SET icon = '', icon_preset = $2, icon_color = $3, icon_image = $4
FROM notes AS old
WHERE n.id = $1
  AND old.id = n.id
RETURNING old.icon_image;
