package calendar

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCalculateReminders(t *testing.T) {
	location, err := time.LoadLocation("Europe/Moscow")
	require.NoError(t, err)
	event := time.Date(2027, time.September, 24, 12, 0, 0, 0, location).UTC()
	reminders, err := calculateReminders(event, []int32{-390, 720, 36, 0, -719}, location, nil)
	require.NoError(t, err)
	require.Len(t, reminders, 5)
	for i, want := range []string{"00:00", "11:24", "12:00", "18:30", "23:59"} {
		require.Equal(t, want, reminders[i].RemindAt.In(location).Format("15:04"))
	}

	for _, tt := range []struct {
		name    string
		offsets []int32
		code    string
	}{
		{"previous day", []int32{721}, codeReminderOutsideDate},
		{"next day", []int32{-720}, codeReminderOutsideDate},
		{"duplicate", []int32{36, 36}, codeInvalidReminderOffset},
		{"excessive offset", []int32{2881}, codeInvalidReminderOffset},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := calculateReminders(event, tt.offsets, location, nil)
			require.Equal(t, codes.InvalidArgument, status.Code(err))
			require.Equal(t, tt.code, status.Convert(err).Message())
		})
	}
}

func TestCalculateRemindersOnClockChange(t *testing.T) {
	location, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	event := time.Date(2027, time.October, 31, 23, 59, 0, 0, location)
	reminders, err := calculateReminders(event, []int32{1499}, location, nil)
	require.NoError(t, err)
	require.Len(t, reminders, 1)
	require.Equal(t, "2027-10-31 00:00", reminders[0].RemindAt.In(location).Format("2006-01-02 15:04"))
}
