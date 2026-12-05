package grpc

import (
	"context"
	"log/slog"
	"time"

	"bnn/internal/pkg/notes/delivery/grpc/gen"

	"github.com/jackc/pgx/v5"
	uuid "github.com/satori/go.uuid"
)

// ListenNoteChanges receives committed changes, including writes by other services or replicas.
func (h *Handler) ListenNoteChanges(ctx context.Context, databaseURL string) {
	for ctx.Err() == nil {
		err := h.listenNoteChanges(ctx, databaseURL)
		if ctx.Err() != nil {
			return
		}
		slog.WarnContext(ctx, "Note database event stream interrupted", "error", err)
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (h *Handler) listenNoteChanges(ctx context.Context, databaseURL string) error {
	connectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	conn, err := pgx.Connect(connectCtx, databaseURL)
	cancel()
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
	}()
	listenCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	_, err = conn.Exec(listenCtx, "LISTEN bnn_note_changes")
	cancel()
	if err != nil {
		return err
	}
	// LISTEN must commit before a resynchronization is requested, otherwise a startup gap exists.
	h.publishChange(&gen.NoteChange{Resync: true})
	for {
		event, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		noteID, err := uuid.FromString(event.Payload)
		if err != nil || noteID == uuid.Nil {
			slog.WarnContext(ctx, "Invalid note database notification")
			continue
		}
		h.publishNoteChange(noteID)
	}
}
