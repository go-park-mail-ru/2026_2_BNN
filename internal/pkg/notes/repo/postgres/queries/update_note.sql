UPDATE notes
SET title = $1, header = $2, icon = $3, block_ids = $4, updated_at = $5
WHERE id = $6
  AND ($7::timestamptz IS NULL
       OR date_trunc('milliseconds', updated_at) = date_trunc('milliseconds', $7::timestamptz));
