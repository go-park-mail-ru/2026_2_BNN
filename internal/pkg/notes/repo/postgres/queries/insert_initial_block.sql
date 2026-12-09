INSERT INTO blocks (id, note_id, content, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING version;
