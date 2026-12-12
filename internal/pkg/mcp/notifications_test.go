package mcp

import (
	"testing"
	"time"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

func TestFormatNotifications(t *testing.T) {
	noteID := uuid.NewV4()
	at := time.Date(2026, 12, 11, 9, 30, 0, 0, time.UTC)
	readAt := at.Add(time.Hour)

	assert.Equal(t, noNotifications, formatNotifications(models.NotificationPage{}))

	page := models.NotificationPage{
		UnreadCount: 1,
		NextCursor:  "AAAAAAAAAAU",
		Items: []models.Notification{
			{Type: notificationEdited, ActorLogin: "liza", NoteID: noteID, NoteTitle: "План", NoteAvailable: true, CreatedAt: at},
			{Type: notificationDeleted, ActorLogin: "liza", NoteTitle: "Старое", CreatedAt: at, ReadAt: &readAt},
			{Type: "something_new", ActorLogin: "liza", CreatedAt: at, ReadAt: &readAt},
		},
	}
	assert.Equal(t, "Непрочитанных: 1\n\n"+
		"- [новое] 2026-12-11 09:30 UTC — изменения в заметке «План» от liza (id: "+noteID.String()+")\n"+
		"- 2026-12-11 09:30 UTC — заметка «Старое» удалена пользователем liza\n"+
		"- 2026-12-11 09:30 UTC — событие something_new в заметке «"+untitled+"» от liza\n"+
		"\nЕсть ещё уведомления: вызови list_notifications с cursor=AAAAAAAAAAU\n", formatNotifications(page))
}

func TestListNotificationsTool(t *testing.T) {
	session, uc, userID := newSession(t)

	uc.EXPECT().GetNotifications(gomock.Any(), userID, int64(defaultNotificationsLimit), "").Return(models.NotificationPage{}, nil)
	text, isErr := callTool(t, session, "list_notifications", nil)
	assert.False(t, isErr)
	assert.Equal(t, noNotifications, text)

	uc.EXPECT().GetNotifications(gomock.Any(), userID, int64(5), "bad").Return(models.NotificationPage{}, models.ErrValidation)
	text, isErr = callTool(t, session, "list_notifications", map[string]any{"limit": 5, "cursor": "bad"})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidCursor.Error(), text)

	for _, limit := range []int{-1, 101} {
		text, isErr = callTool(t, session, "list_notifications", map[string]any{"limit": limit})
		assert.True(t, isErr)
		assert.Equal(t, errInvalidLimit.Error(), text)
	}
}
