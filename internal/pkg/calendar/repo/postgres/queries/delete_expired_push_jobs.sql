WITH expired AS (
    SELECT id
    FROM calendar_push_jobs
    WHERE expires_at <= statement_timestamp()
    ORDER BY expires_at, id
    LIMIT $1
    FOR UPDATE SKIP LOCKED
)
DELETE FROM calendar_push_jobs j
USING expired
WHERE j.id = expired.id;
