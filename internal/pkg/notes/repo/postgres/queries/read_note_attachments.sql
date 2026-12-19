SELECT a.id, a.block_id, a.path
FROM attachments a
JOIN blocks b ON b.id = a.block_id
WHERE b.note_id = $1
ORDER BY a.id;
