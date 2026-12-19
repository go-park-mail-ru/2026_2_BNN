UPDATE note_notifications
SET sequence = nextval(pg_get_serial_sequence('note_notifications', 'sequence')),
    note_title = $2,
    actor_login = $3,
    created_at = clock_timestamp()
WHERE id = $1;
