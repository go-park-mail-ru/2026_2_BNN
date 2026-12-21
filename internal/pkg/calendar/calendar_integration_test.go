package calendar

import (
	"net/http"
	"testing"
	"time"

	"bnn/internal/pkg/calendar/gen"
	"bnn/internal/testutil"

	"github.com/jackc/pgx/v5/pgxpool"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const integrationPushEndpoint = "https://fcm.googleapis.com/fcm/send/calendar-integration-test"

func TestCalendarMultipleReminders(t *testing.T) {
	pool := testutil.Postgres(t)
	userID, noteID := seedCalendarNote(t, pool)
	ctx := t.Context()
	service := NewService(pool, &PushSender{})
	_, err := service.Subscribe(ctx, calendarSubscription(t, userID))
	require.NoError(t, err)

	scheduledAt := time.Now().UTC().Truncate(time.Minute).Add(-time.Minute)
	zone := "UTC"
	if scheduledAt.Hour() == 23 {
		zone = "Etc/GMT-12"
	}
	put := &gen.PutRequest{
		UserId: userID, NoteId: noteID, TimeZone: zone,
		ScheduledAt:            timestamppb.New(nextCalendarTestNoon().Add(-time.Hour)),
		ReminderOffsetsMinutes: []int32{-30, 0},
	}
	_, err = service.Put(ctx, put)
	require.NoError(t, err)
	list, err := service.List(ctx, &gen.ListRequest{
		UserId: userID, From: timestamppb.New(nextCalendarTestNoon().Add(-2 * time.Hour)),
		To: timestamppb.New(nextCalendarTestNoon()),
	})
	require.NoError(t, err)
	require.Len(t, list.GetItems(), 1)
	require.Len(t, list.GetItems()[0].GetScheduledReminders(), 2)
	_, err = service.Put(ctx, &gen.PutRequest{
		UserId: userID, NoteId: noteID, KeepReminderOffset: true, TimeZone: "UTC",
		ScheduledAt: timestamppb.New(nextCalendarTestNoon().Add(11*time.Hour + 45*time.Minute)),
	})
	require.Equal(t, codeReminderOutsideDate, status.Convert(err).Message())
	unchanged, err := service.Get(ctx, &gen.NoteRequest{UserId: userID, NoteId: noteID})
	require.NoError(t, err)
	require.Equal(t, put.GetScheduledAt().AsTime(), unchanged.GetEvent().GetScheduledAt().AsTime())

	note := uuid.FromStringOrNil(noteID)
	_, err = pool.Exec(ctx, `WITH event AS (
		UPDATE note_calendar_events SET scheduled_at = $2 WHERE note_id = $1
		RETURNING id, scheduled_at
	)
	UPDATE note_calendar_reminders r
	SET remind_at = event.scheduled_at - r.offset_minutes * INTERVAL '1 minute'
	FROM event WHERE r.event_id = event.id`, note, scheduledAt)
	require.NoError(t, err)
	assertCalendarReminderCreated(t, service)
	assertPendingPushJobs(t, pool, 1)
	processed, err := service.processNextReminder(ctx)
	require.NoError(t, err)
	require.False(t, processed)

	put.ScheduledAt = timestamppb.New(scheduledAt)
	put.ReminderOffsetsMinutes = []int32{-45, 0}
	updated, err := service.Put(ctx, put)
	require.NoError(t, err)
	items := updated.GetScheduledReminders()
	require.Len(t, items, 2)
	require.Zero(t, items[0].GetOffsetMinutes())
	require.NotNil(t, items[0].GetRemindedAt())
	require.EqualValues(t, -45, items[1].GetOffsetMinutes())
	require.Nil(t, items[1].GetRemindedAt())
	assertPendingPushJobs(t, pool, 1)

	_, err = pool.Exec(ctx, `UPDATE note_calendar_reminders r
	SET remind_at = $2 FROM note_calendar_events e
	WHERE r.event_id = e.id AND e.note_id = $1 AND r.offset_minutes = -45`, note, scheduledAt)
	require.NoError(t, err)
	assertCalendarReminderCreated(t, service)
	assertPendingPushJobs(t, pool, 2)
	schedule, err := service.Get(ctx, &gen.NoteRequest{UserId: userID, NoteId: noteID})
	require.NoError(t, err)
	require.Len(t, schedule.GetReminders(), 2)
	require.NotEqual(t, schedule.GetReminders()[0].GetId(), schedule.GetReminders()[1].GetId())
}

func TestCalendarMoveCancelsQueuedPush(t *testing.T) {
	pool := testutil.Postgres(t)
	userID, noteID := seedCalendarNote(t, pool)
	ctx := t.Context()
	service := NewService(pool, &PushSender{})
	subscribe := calendarSubscription(t, userID)
	_, err := service.Subscribe(ctx, subscribe)
	require.NoError(t, err)

	scheduledAt := nextCalendarTestNoon()
	offset := int32(5)
	put := &gen.PutRequest{
		UserId: userID, NoteId: noteID, ScheduledAt: timestamppb.New(scheduledAt), ReminderOffsetsMinutes: []int32{offset},
	}
	initial, err := service.Put(ctx, put)
	require.NoError(t, err)
	require.Equal(t, scheduledAt.Add(-5*time.Minute), initial.GetScheduledReminders()[0].GetRemindAt().AsTime())
	near := nextCalendarTestNoon().AddDate(0, 0, -2)
	_, err = service.Put(ctx, &gen.PutRequest{
		UserId: userID, NoteId: noteID, ScheduledAt: timestamppb.New(near), KeepReminderOffset: true,
	})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.Equal(t, codeReminderInPast, status.Convert(err).Message())

	due := makeCalendarReminderDue(t, pool, userID, noteID, offset)
	assertCalendarReminderCreated(t, service)
	assertPendingPushJobs(t, pool, 1)

	put.ScheduledAt = timestamppb.New(due)
	replayed, err := service.Put(ctx, put)
	require.NoError(t, err)
	require.NotNil(t, replayed.GetScheduledReminders()[0].GetRemindedAt())
	assertPendingPushJobs(t, pool, 1)

	moved, err := service.Put(ctx, &gen.PutRequest{
		UserId: userID, NoteId: noteID, ScheduledAt: timestamppb.New(scheduledAt), KeepReminderOffset: true,
	})
	require.NoError(t, err)
	require.Equal(t, offset, moved.GetScheduledReminders()[0].GetOffsetMinutes())
	require.Equal(t, scheduledAt.Add(-5*time.Minute), moved.GetScheduledReminders()[0].GetRemindAt().AsTime())
	require.Nil(t, moved.GetScheduledReminders()[0].GetRemindedAt())
	assertPendingPushJobs(t, pool, 0)

	request := &gen.NoteRequest{UserId: userID, NoteId: noteID}
	_, err = service.Delete(ctx, request)
	require.NoError(t, err)
	schedule, err := service.Get(ctx, request)
	require.NoError(t, err)
	require.Nil(t, schedule.GetEvent())
	require.Len(t, schedule.GetReminders(), 1)
}

func TestCalendarPushRetriesAndRemovesExpiredSubscription(t *testing.T) {
	pool := testutil.Postgres(t)
	userID, noteID := seedCalendarNote(t, pool)
	ctx := t.Context()
	responses := []int{http.StatusServiceUnavailable, http.StatusCreated, http.StatusGone}
	calls := 0
	sender := newTestPushSender(t, func(_ *http.Request) (*http.Response, error) {
		statusCode := responses[calls]
		calls++
		return &http.Response{StatusCode: statusCode, Body: http.NoBody}, nil
	})
	service := NewService(pool, sender)
	_, err := service.Subscribe(ctx, calendarSubscription(t, userID))
	require.NoError(t, err)

	offset := int32(0)
	put := &gen.PutRequest{
		UserId: userID, NoteId: noteID, ScheduledAt: timestamppb.New(nextCalendarTestNoon()), ReminderOffsetsMinutes: []int32{offset},
	}
	_, err = service.Put(ctx, put)
	require.NoError(t, err)
	makeCalendarReminderDue(t, pool, userID, noteID, offset)

	type result struct {
		processed bool
		err       error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			processed, err := service.processNextReminder(ctx)
			results <- result{processed, err}
		}()
	}
	count := 0
	for range 2 {
		res := <-results
		require.NoError(t, res.err)
		if res.processed {
			count++
		}
	}
	require.Equal(t, 1, count)
	assertPendingPushJobs(t, pool, 1)

	processNextPush := func() bool {
		processed, err := service.processNextPushJob(ctx)
		require.NoError(t, err)
		return processed
	}

	require.True(t, processNextPush())
	assertPendingPushJobs(t, pool, 1)
	require.False(t, processNextPush())
	_, err = pool.Exec(ctx, "UPDATE calendar_push_jobs SET available_at = statement_timestamp()")
	require.NoError(t, err)
	require.True(t, processNextPush())
	assertPendingPushJobs(t, pool, 0)
	require.Equal(t, 2, calls)

	_, err = service.Put(ctx, put)
	require.NoError(t, err)
	makeCalendarReminderDue(t, pool, userID, noteID, offset)
	assertCalendarReminderCreated(t, service)
	require.True(t, processNextPush())
	assertPendingPushJobs(t, pool, 0)
	var subscriptions int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM calendar_push_subscriptions").Scan(&subscriptions))
	require.Zero(t, subscriptions)
}

func TestCalendarPushSubscriptionRebind(t *testing.T) {
	pool := testutil.Postgres(t)
	userID, noteID := seedCalendarNote(t, pool)
	ctx := t.Context()
	otherID := seedCalendarUser(t, pool)
	service := NewService(pool, &PushSender{})
	subscription := calendarSubscription(t, userID)
	_, err := service.Subscribe(ctx, subscription)
	require.NoError(t, err)

	offset := int32(0)
	_, err = service.Put(ctx, &gen.PutRequest{
		UserId: userID, NoteId: noteID, ScheduledAt: timestamppb.New(nextCalendarTestNoon()), ReminderOffsetsMinutes: []int32{offset},
	})
	require.NoError(t, err)
	makeCalendarReminderDue(t, pool, userID, noteID, offset)
	assertCalendarReminderCreated(t, service)
	assertPendingPushJobs(t, pool, 1)

	_, err = service.Subscribe(ctx, calendarSubscription(t, otherID))
	require.Equal(t, codes.AlreadyExists, status.Code(err))
	assertPendingPushJobs(t, pool, 1)

	subscription.UserId = otherID
	_, err = service.Subscribe(ctx, subscription)
	require.NoError(t, err)
	assertPendingPushJobs(t, pool, 0)
	_, err = service.Unsubscribe(ctx, &gen.UnsubscribeRequest{UserId: userID, Endpoint: integrationPushEndpoint})
	require.NoError(t, err)

	var owner string
	require.NoError(t, pool.QueryRow(ctx, "SELECT user_id::text FROM calendar_push_subscriptions").Scan(&owner))
	require.Equal(t, otherID, owner)
}

func TestCalendarAccessRevocationCancelsQueuedPush(t *testing.T) {
	pool := testutil.Postgres(t)
	_, noteID := seedCalendarNote(t, pool)
	viewerID := seedCalendarUser(t, pool)
	ctx := t.Context()
	service := NewService(pool, &PushSender{})
	_, err := service.Subscribe(ctx, calendarSubscription(t, viewerID))
	require.NoError(t, err)

	viewer := uuid.FromStringOrNil(viewerID)
	note := uuid.FromStringOrNil(noteID)
	_, err = pool.Exec(ctx, "INSERT INTO note_collaborators (note_id, user_id, role) VALUES ($1, $2, 'viewer')",
		note, viewer)
	require.NoError(t, err)
	offset := int32(0)
	put := &gen.PutRequest{
		UserId: viewerID, NoteId: noteID, ScheduledAt: timestamppb.New(nextCalendarTestNoon()), ReminderOffsetsMinutes: []int32{offset},
	}
	_, err = service.Put(ctx, put)
	require.NoError(t, err)
	makeCalendarReminderDue(t, pool, viewerID, noteID, offset)
	assertCalendarReminderCreated(t, service)
	assertPendingPushJobs(t, pool, 1)

	_, err = pool.Exec(ctx, "DELETE FROM note_collaborators WHERE note_id = $1 AND user_id = $2", note, viewer)
	require.NoError(t, err)
	assertPendingPushJobs(t, pool, 0)
	_, err = service.Get(ctx, &gen.NoteRequest{UserId: viewerID, NoteId: noteID})
	require.Equal(t, codes.NotFound, status.Code(err))
	_, err = service.Put(ctx, put)
	require.Equal(t, codes.NotFound, status.Code(err))
}

func seedCalendarNote(t *testing.T, pool *pgxpool.Pool) (string, string) {
	t.Helper()
	userID, noteID := seedCalendarUser(t, pool), uuid.NewV4()
	_, err := pool.Exec(t.Context(), "INSERT INTO notes (id, created_by, title) VALUES ($1, $2, $3)",
		noteID, uuid.FromStringOrNil(userID), "Calendar note")
	require.NoError(t, err)
	return userID, noteID.String()
}

func seedCalendarUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	id := uuid.NewV4()
	_, err := pool.Exec(t.Context(), "INSERT INTO users (id, login, password_hash) VALUES ($1, $2, $3)",
		id, "u"+id.String()[:8], []byte("hash"))
	require.NoError(t, err)
	return id.String()
}

func calendarSubscription(t *testing.T, userID string) *gen.SubscribeRequest {
	t.Helper()
	key, auth := testPushKeys(t)
	return &gen.SubscribeRequest{UserId: userID, Endpoint: integrationPushEndpoint, ClientPublicKey: key, AuthSecret: auth}
}

func makeCalendarReminderDue(t *testing.T, pool *pgxpool.Pool, userID, noteID string, offset int32) time.Time {
	t.Helper()
	remindAt := time.Now().UTC().Add(-time.Minute).Truncate(time.Minute)
	scheduledAt := remindAt.Add(time.Duration(offset) * time.Minute)
	tag, err := pool.Exec(t.Context(), `WITH event AS (
		UPDATE note_calendar_events SET scheduled_at = $3
		WHERE user_id = $1 AND note_id = $2 RETURNING id
	)
	UPDATE note_calendar_reminders AS reminder
	SET remind_at = $4, reminded_at = NULL
	FROM event WHERE reminder.event_id = event.id`,
		uuid.FromStringOrNil(userID), uuid.FromStringOrNil(noteID), scheduledAt, remindAt)
	require.NoError(t, err)
	require.EqualValues(t, 1, tag.RowsAffected())
	return scheduledAt
}

func nextCalendarTestNoon() time.Time {
	year, month, day := time.Now().UTC().Date()
	return time.Date(year, month, day, 12, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
}

func assertCalendarReminderCreated(t *testing.T, service *Service) {
	t.Helper()
	processed, err := service.processNextReminder(t.Context())
	require.NoError(t, err)
	require.True(t, processed)
}

func assertPendingPushJobs(t *testing.T, pool *pgxpool.Pool, want int) {
	t.Helper()
	var count int
	require.NoError(t, pool.QueryRow(t.Context(), "SELECT count(*) FROM calendar_push_jobs").Scan(&count))
	require.Equal(t, want, count)
}
