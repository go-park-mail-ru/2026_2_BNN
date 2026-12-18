package aitools

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
)

const (
	defaultNotificationsLimit = 20
	maxNotificationsLimit     = 100

	notificationEdited  = "note_edited"
	notificationDeleted = "note_deleted"
	notificationTime    = "2006-01-02 15:04"

	noNotifications = "Уведомлений нет"
)

var (
	errInvalidLimit  = errors.New("limit должен быть от 1 до 100")
	errInvalidCursor = errors.New("cursor должен быть значением из предыдущего ответа list_notifications")
)

type listNotificationsArgs struct {
	Limit  int64  `json:"limit,omitempty" jsonschema:"сколько уведомлений вернуть, от 1 до 100, по умолчанию 20"`
	Cursor string `json:"cursor,omitempty" jsonschema:"курсор следующей страницы из предыдущего ответа"`
}

func listNotifications(uc notes.Usecase) runFunc[listNotificationsArgs] {
	return func(ctx context.Context, userID uuid.UUID, args listNotificationsArgs) (string, error) {
		limit := lo.CoalesceOrEmpty(args.Limit, defaultNotificationsLimit)
		if limit < 1 || limit > maxNotificationsLimit {
			return "", errInvalidLimit
		}

		page, err := uc.GetNotifications(ctx, userID, limit, args.Cursor)
		if errors.Is(err, models.ErrValidation) {
			return "", errInvalidCursor
		}
		if err != nil {
			return "", toolError(ctx, err)
		}

		return formatNotifications(page), nil
	}
}

func formatNotifications(page models.NotificationPage) string {
	if len(page.Items) == 0 {
		return noNotifications
	}

	var b strings.Builder
	b.WriteString("Непрочитанных: " + strconv.FormatInt(page.UnreadCount, 10) + "\n\n")
	for _, n := range page.Items {
		b.WriteString("- " + lo.Ternary(n.ReadAt == nil, "[новое] ", ""))
		b.WriteString(n.CreatedAt.UTC().Format(notificationTime) + " UTC — " + describeNotification(n))
		if n.NoteAvailable {
			b.WriteString(" (id: " + n.NoteID.String() + ")")
		}
		b.WriteString("\n")
	}

	if page.NextCursor != "" {
		b.WriteString("\nЕсть ещё уведомления: вызови list_notifications с cursor=" + page.NextCursor + "\n")
	}

	return b.String()
}

func describeNotification(n models.Notification) string {
	title := "«" + lo.CoalesceOrEmpty(n.NoteTitle, untitled) + "»"

	switch n.Type {
	case notificationEdited:
		return "изменения в заметке " + title + " от " + n.ActorLogin
	case notificationDeleted:
		return "заметка " + title + " удалена пользователем " + n.ActorLogin
	case models.NotificationTypeReminder:
		return "Напоминание о заметке " + title
	default:
		return "событие " + n.Type + " в заметке " + title + " от " + n.ActorLogin
	}
}
