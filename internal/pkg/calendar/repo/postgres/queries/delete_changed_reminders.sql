DELETE FROM note_calendar_reminders r
WHERE r.event_id = $1
  AND NOT EXISTS (
      SELECT 1
      FROM unnest($2::integer[], $3::timestamptz[]) AS desired(offset_minutes, remind_at)
      WHERE desired.offset_minutes = r.offset_minutes
        AND desired.remind_at = r.remind_at
  );
