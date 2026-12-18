package postgres

import _ "embed"

//go:embed queries/list_events.sql
var listEventsQuery string

//go:embed queries/read_event.sql
var readEventQuery string

//go:embed queries/lock_note.sql
var lockNoteQuery string

//go:embed queries/is_future.sql
var isFutureQuery string

//go:embed queries/save_event.sql
var saveEventQuery string

//go:embed queries/delete_event.sql
var deleteEventQuery string

//go:embed queries/read_reminder_history.sql
var readReminderHistoryQuery string

//go:embed queries/claim_reminder.sql
var claimReminderQuery string

//go:embed queries/create_reminder_notification.sql
var createReminderNotificationQuery string

//go:embed queries/mark_reminder_created.sql
var markReminderCreatedQuery string

//go:embed queries/enqueue_push.sql
var enqueuePushQuery string

//go:embed queries/save_subscription.sql
var saveSubscriptionQuery string

//go:embed queries/delete_subscription.sql
var deleteSubscriptionQuery string

//go:embed queries/claim_push_job.sql
var claimPushJobQuery string

//go:embed queries/read_push_job.sql
var readPushJobQuery string

//go:embed queries/delete_push_job.sql
var deletePushJobQuery string

//go:embed queries/retry_push_job.sql
var retryPushJobQuery string

//go:embed queries/delete_gone_subscription.sql
var deleteGoneSubscriptionQuery string

//go:embed queries/delete_expired_push_jobs.sql
var deleteExpiredPushJobsQuery string

//go:embed queries/delete_changed_reminders.sql
var deleteChangedRemindersQuery string

//go:embed queries/insert_reminders.sql
var insertRemindersQuery string
