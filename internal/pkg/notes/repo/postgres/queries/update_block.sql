WITH updated_block AS (
    UPDATE blocks
    SET content = jsonb_set(content, '{checked}', ($3::jsonb)->'checked'), updated_at = $4
    WHERE id = $1 AND note_id = $2 AND content->>'type' = 'checklist'
    RETURNING note_id
)
UPDATE notes
SET updated_at = $4
WHERE id = (SELECT note_id FROM updated_block);
