SELECT e.id, e.user_id, e.note_id, n.title, e.remind_at
FROM note_calendar_events e
JOIN notes n ON n.id = e.note_id
WHERE e.remind_at IS NOT NULL
  AND e.remind_at <= statement_timestamp()
  AND e.reminded_at IS NULL
  AND (
      n.created_by = e.user_id OR EXISTS (
          SELECT 1
          FROM note_collaborators nc
          WHERE nc.note_id = e.note_id AND nc.user_id = e.user_id
      )
  )
ORDER BY e.remind_at, e.id
LIMIT 1
FOR KEY SHARE OF n SKIP LOCKED
FOR UPDATE OF e SKIP LOCKED;
