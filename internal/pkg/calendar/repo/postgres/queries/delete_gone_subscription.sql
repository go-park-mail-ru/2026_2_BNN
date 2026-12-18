DELETE FROM calendar_push_subscriptions s
USING calendar_push_jobs j
WHERE j.id = $1 AND j.attempts = $2
  AND s.id = j.subscription_id
  AND s.user_id::text = $3
  AND s.updated_at = $4;
