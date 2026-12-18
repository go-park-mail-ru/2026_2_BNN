DROP TRIGGER calendar_subscription_changed
    ON calendar_push_subscriptions;

DROP FUNCTION clear_changed_calendar_subscription_jobs();

DROP TRIGGER calendar_event_rescheduled
    ON note_calendar_events;

DROP FUNCTION clear_rescheduled_calendar_push_jobs();

DROP TABLE calendar_push_jobs;

DROP TABLE calendar_push_subscriptions;
