-- Запрос списка заметок из internal/pkg/notes/repo/postgres/queries/read_notes.sql
SELECT id AS user_id FROM users WHERE login = 'perfaa' \gset

EXPLAIN (ANALYZE, BUFFERS)
SELECT DISTINCT n.id, n.parent_note_id, n.created_by, n.title, n.header, n.icon, n.created_at, n.updated_at
FROM notes n
LEFT JOIN note_collaborators nc ON nc.note_id = n.id AND nc.user_id = :'user_id'
WHERE n.created_by = :'user_id' OR nc.user_id = :'user_id'
ORDER BY n.updated_at DESC
LIMIT 20 OFFSET 0;
