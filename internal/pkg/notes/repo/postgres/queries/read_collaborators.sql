SELECT user_id, role
FROM note_collaborators
WHERE note_id = $1
ORDER BY created_at, user_id;
