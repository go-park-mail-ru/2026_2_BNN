-- Первые $3 совпавших блока каждой найденной заметки, по порядку в заметке.
SELECT note_id, id, content, created_at, updated_at, version
FROM (
    SELECT n.id AS note_id, b.id, b.content, b.created_at, b.updated_at, b.version, o.pos,
        row_number() OVER (PARTITION BY n.id ORDER BY o.pos) AS place
    FROM notes n
    CROSS JOIN unnest(n.block_ids) WITH ORDINALITY AS o(block_id, pos)
    JOIN blocks b ON b.id = o.block_id
    WHERE n.id = ANY($1)
      AND strpos(lower(translate(b.content->>'text', E'', '')), lower($2)) > 0
) AS found
WHERE place <= $3
ORDER BY note_id, pos;