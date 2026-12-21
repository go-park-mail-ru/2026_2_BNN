SELECT r.id, e.user_id, e.note_id, n.title, r.remind_at
FROM note_calendar_reminders r
JOIN note_calendar_events e ON e.id = r.event_id
JOIN notes n ON n.id = e.note_id
WHERE r.remind_at <= statement_timestamp()
  AND r.reminded_at IS NULL
  AND (
      n.created_by = e.user_id OR EXISTS (
          SELECT 1
          FROM note_collaborators nc
          WHERE nc.note_id = e.note_id AND nc.user_id = e.user_id
      )
  )
ORDER BY r.remind_at, r.id
LIMIT 1
FOR KEY SHARE OF n SKIP LOCKED
FOR UPDATE OF r SKIP LOCKED;