SELECT id
FROM tags
WHERE id IN (SELECT tag_id FROM note_tags WHERE note_id = $1)
   OR id = ANY($2::uuid[])
ORDER BY id
FOR KEY SHARE;
