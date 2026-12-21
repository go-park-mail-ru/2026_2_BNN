SELECT n.id::text, n.title, n.icon, e.scheduled_at, e.time_zone,
       COALESCE((
           SELECT jsonb_agg(
               jsonb_build_object(
                   'offset_minutes', r.offset_minutes,
                   'remind_at', r.remind_at,
                   'reminded_at', r.reminded_at
               )
               ORDER BY r.remind_at
           )
           FROM note_calendar_reminders r
           WHERE r.event_id = e.id
       ), '[]'::jsonb)
FROM note_calendar_events e
JOIN notes n ON n.id = e.note_id
WHERE e.user_id = $1
  AND e.scheduled_at >= $2
  AND e.scheduled_at < $3
  AND (
      n.created_by = $1 OR EXISTS (
          SELECT 1
          FROM note_collaborators nc
          WHERE nc.note_id = n.id AND nc.user_id = $1
      )
  )
ORDER BY e.scheduled_at, e.note_id;
