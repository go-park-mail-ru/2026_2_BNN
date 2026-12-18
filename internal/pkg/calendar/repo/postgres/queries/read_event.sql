SELECT n.id::text, n.title, n.icon, e.scheduled_at,
       e.remind_before_minutes, e.remind_at, e.reminded_at
FROM notes n
LEFT JOIN note_calendar_events e ON e.note_id = n.id AND e.user_id = $1
WHERE n.id = $2
  AND (
      n.created_by = $1 OR EXISTS (
          SELECT 1
          FROM note_collaborators nc
          WHERE nc.note_id = n.id AND nc.user_id = $1
      )
  );
