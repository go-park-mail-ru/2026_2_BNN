INSERT INTO calendar_push_subscriptions (user_id, endpoint, p256dh, auth)
VALUES ($1, $2, $3, $4)
ON CONFLICT (endpoint) DO UPDATE SET
    user_id = EXCLUDED.user_id,
    p256dh = EXCLUDED.p256dh,
    auth = EXCLUDED.auth,
    updated_at = clock_timestamp()
WHERE calendar_push_subscriptions.user_id = EXCLUDED.user_id
   OR (
       calendar_push_subscriptions.p256dh = EXCLUDED.p256dh
       AND calendar_push_subscriptions.auth = EXCLUDED.auth
   );
