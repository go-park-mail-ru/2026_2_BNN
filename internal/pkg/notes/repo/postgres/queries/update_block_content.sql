UPDATE blocks
SET content = $3, updated_at = clock_timestamp()
WHERE id = $1 AND note_id = $2;
