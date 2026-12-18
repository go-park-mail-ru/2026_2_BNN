DELETE FROM calendar_push_jobs
WHERE id = $1 AND attempts = $2;
