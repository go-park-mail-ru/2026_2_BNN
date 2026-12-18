WITH locked_note AS (
    SELECT n.id
    FROM notes n
    WHERE n.id = $2
      AND (
          n.created_by = $1 OR EXISTS (
              SELECT 1 FROM note_collaborators nc
              WHERE nc.note_id = n.id AND nc.user_id = $1
          )
      )
    FOR UPDATE OF n
)
DELETE FROM note_calendar_events e
USING locked_note n
WHERE e.user_id = $1 AND e.note_id = n.id;
