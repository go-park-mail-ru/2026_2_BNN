WITH subscriptions AS (
    SELECT id
    FROM calendar_push_subscriptions
    WHERE user_id = $1 AND $4::timestamptz > statement_timestamp()
    ORDER BY id
    FOR SHARE
)
INSERT INTO calendar_push_jobs (reminder_id, subscription_id, notification_id, expires_at)
SELECT $2, s.id, $3, $4
FROM subscriptions s
ON CONFLICT (notification_id, subscription_id) DO NOTHING;
