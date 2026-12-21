INSERT INTO note_notifications (
    user_id, type, actor_id, actor_login, note_id, note_title
)
VALUES ($1, $2, NULL, '', $3, $4)
RETURNING id;
