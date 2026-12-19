DELETE FROM blocks
WHERE id = $1 AND note_id = $2;
