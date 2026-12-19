WITH ready AS (
    SELECT id
    FROM calendar_push_jobs
    WHERE available_at <= statement_timestamp()
      AND expires_at > statement_timestamp()
    ORDER BY available_at, id
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
UPDATE calendar_push_jobs j
SET attempts = j.attempts + 1,
    available_at = statement_timestamp() + $1::interval
FROM ready
WHERE j.id = ready.id
RETURNING j.id, j.attempts;
