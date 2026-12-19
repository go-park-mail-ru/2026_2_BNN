SELECT j.notification_id::text, e.note_id::text, e.user_id::text,
       s.endpoint, s.p256dh, s.auth, s.updated_at, j.expires_at
FROM calendar_push_jobs j
JOIN note_calendar_reminders r ON r.id = j.reminder_id
JOIN note_calendar_events e ON e.id = r.event_id
JOIN calendar_push_subscriptions s ON s.id = j.subscription_id AND s.user_id = e.user_id
JOIN notes n ON n.id = e.note_id
WHERE j.id = $1 AND j.attempts = $2
  AND j.expires_at > statement_timestamp()
  AND (
      n.created_by = e.user_id OR EXISTS (
          SELECT 1
          FROM note_collaborators nc
          WHERE nc.note_id = e.note_id AND nc.user_id = e.user_id
      )
  );
