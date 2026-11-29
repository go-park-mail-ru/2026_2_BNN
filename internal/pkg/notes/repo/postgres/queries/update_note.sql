UPDATE notes
SET title = $1, header = $2, icon = $3, block_ids = $4, updated_at = $5
WHERE id = $6
  AND ($7::timestamptz IS NULL
       OR updated_at = $7::timestamptz)
  AND version = $8;
