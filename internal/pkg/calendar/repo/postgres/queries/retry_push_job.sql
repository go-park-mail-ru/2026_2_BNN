UPDATE calendar_push_jobs
SET available_at = statement_timestamp() + $3::interval
WHERE id = $1 AND attempts = $2;
