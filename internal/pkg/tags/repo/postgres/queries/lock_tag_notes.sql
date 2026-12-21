SELECT n.id
FROM notes n
JOIN note_tags nt ON nt.note_id = n.id
WHERE nt.tag_id = $1
ORDER BY n.id
FOR UPDATE OF n;
