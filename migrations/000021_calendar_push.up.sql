CREATE TABLE calendar_push_subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    user_id UUID NOT NULL
        REFERENCES users(id) ON DELETE CASCADE,

    endpoint TEXT NOT NULL,

    p256dh TEXT NOT NULL,

    auth TEXT NOT NULL,

    created_at TIMESTAMPTZ NOT NULL
        DEFAULT clock_timestamp(),

    updated_at TIMESTAMPTZ NOT NULL
        DEFAULT clock_timestamp(),

    CONSTRAINT calendar_push_subscriptions_endpoint_unique
        UNIQUE (endpoint),

    CONSTRAINT calendar_push_subscriptions_endpoint_length
        CHECK (octet_length(endpoint) BETWEEN 1 AND 2048),

    CONSTRAINT calendar_push_subscriptions_p256dh_length
        CHECK (char_length(p256dh) BETWEEN 1 AND 256),

    CONSTRAINT calendar_push_subscriptions_auth_length
        CHECK (char_length(auth) BETWEEN 1 AND 128)
);

CREATE INDEX calendar_push_subscriptions_user_idx
    ON calendar_push_subscriptions (user_id);


CREATE TABLE calendar_push_jobs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    event_id UUID NOT NULL
        REFERENCES note_calendar_events(id)
        ON DELETE CASCADE,

    subscription_id UUID NOT NULL
        REFERENCES calendar_push_subscriptions(id)
        ON DELETE CASCADE,

    notification_id UUID NOT NULL
        REFERENCES note_notifications(id)
        ON DELETE CASCADE,

    attempts INTEGER NOT NULL DEFAULT 0,

    available_at TIMESTAMPTZ NOT NULL
        DEFAULT clock_timestamp(),

    expires_at TIMESTAMPTZ NOT NULL,

    created_at TIMESTAMPTZ NOT NULL
        DEFAULT clock_timestamp(),

    CONSTRAINT calendar_push_jobs_attempts_check
        CHECK (attempts >= 0),

    CONSTRAINT calendar_push_jobs_notification_subscription_unique
        UNIQUE (notification_id, subscription_id)
);

CREATE INDEX calendar_push_jobs_available_idx
    ON calendar_push_jobs (available_at, id);

CREATE INDEX calendar_push_jobs_event_idx
    ON calendar_push_jobs (event_id);

CREATE INDEX calendar_push_jobs_subscription_idx
    ON calendar_push_jobs (subscription_id);

CREATE INDEX calendar_push_jobs_expires_idx
    ON calendar_push_jobs (expires_at);


CREATE FUNCTION clear_rescheduled_calendar_push_jobs()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    DELETE FROM calendar_push_jobs
    WHERE event_id = OLD.id;

    RETURN NEW;
END;
$$;

CREATE TRIGGER calendar_event_rescheduled
    AFTER UPDATE OF scheduled_at, remind_before_minutes
    ON note_calendar_events
    FOR EACH ROW
    WHEN (
        OLD.scheduled_at IS DISTINCT FROM NEW.scheduled_at
        OR OLD.remind_before_minutes
            IS DISTINCT FROM NEW.remind_before_minutes
    )
    EXECUTE FUNCTION clear_rescheduled_calendar_push_jobs();


CREATE FUNCTION clear_changed_calendar_subscription_jobs()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    DELETE FROM calendar_push_jobs
    WHERE subscription_id = OLD.id;

    RETURN NEW;
END;
$$;

CREATE TRIGGER calendar_subscription_changed
    AFTER UPDATE OF user_id, endpoint, p256dh, auth
    ON calendar_push_subscriptions
    FOR EACH ROW
    WHEN (
        OLD.user_id IS DISTINCT FROM NEW.user_id
        OR OLD.endpoint IS DISTINCT FROM NEW.endpoint
        OR OLD.p256dh IS DISTINCT FROM NEW.p256dh
        OR OLD.auth IS DISTINCT FROM NEW.auth
    )
    EXECUTE FUNCTION clear_changed_calendar_subscription_jobs();
    