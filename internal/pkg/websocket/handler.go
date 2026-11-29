package ws

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/middleware"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
	uuid "github.com/satori/go.uuid"
)

type NotesAccessChecker interface {
	GetNote(ctx context.Context, userID, noteID uuid.UUID) (models.Note, error)
	CheckAccess(ctx context.Context, userID, noteID uuid.UUID) (string, error)
}

type Handler struct {
	hub      *Hub
	upgrader websocket.Upgrader
	notes    NotesAccessChecker
	profiles ProfileGetter
}

type ProfileGetter interface {
	GetUser(context.Context, uuid.UUID) (models.User, error)
	Authenticate(context.Context, string) (uuid.UUID, error)
}

func NewHandler(hub *Hub, allowedOrigins string, notes NotesAccessChecker, profiles ProfileGetter) *Handler {
	allowed := middleware.ParseOrigins(allowedOrigins)

	return &Handler{
		hub:      hub,
		notes:    notes,
		profiles: profiles,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin: func(r *http.Request) bool {
				origin := r.Header.Get("Origin")
				if origin == "" {
					return true
				}
				return slices.Contains(allowed, origin)
			},
		},
	}
}

func (h *Handler) ServeNoteWS(w http.ResponseWriter, r *http.Request) {
	userID, ok := ctxutil.GetUserID(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	vars := mux.Vars(r)
	noteID, err := uuid.FromString(vars["noteID"])
	if err != nil {
		http.Error(w, "invalid note id", http.StatusBadRequest)
		return
	}

	ctx, cancelRequest := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancelRequest()
	role, err := h.notes.CheckAccess(ctx, userID, noteID)
	if err != nil {
		if errors.Is(err, models.ErrNoteNotFound) {
			http.Error(w, "note not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, models.ErrForbidden) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		slog.ErrorContext(r.Context(), "Failed to check role", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	snapshotCtx, cancel := context.WithTimeout(
		ctx,
		5*time.Second,
	)
	snapshot, err := h.notes.GetNote(snapshotCtx, userID, noteID)
	cancel()

	if err != nil {
		switch {
		case errors.Is(err, models.ErrNoteNotFound):
			http.Error(w, "note not found", http.StatusNotFound)
		case errors.Is(err, models.ErrForbidden):
			http.Error(w, "forbidden", http.StatusForbidden)
		default:
			slog.ErrorContext(r.Context(), "Failed to read note snapshot",
				"error", err,
			)
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
		return
	}

	cookie, err := r.Cookie("bnn_access")
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	verifySession := func(ctx context.Context) error {
		authenticatedID, err := h.profiles.Authenticate(ctx, cookie.Value)
		if err != nil {
			return err
		}
		if authenticatedID != userID {
			return models.ErrInvalidToken
		}
		return nil
	}
	if err := verifySession(ctx); err != nil {
		if errors.Is(err, models.ErrInvalidToken) || errors.Is(err, models.ErrInvalidCredentials) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		} else {
			http.Error(w, "session unavailable", http.StatusServiceUnavailable)
		}
		return
	}
	profile, err := h.profiles.GetUser(ctx, userID)
	if err != nil {
		http.Error(w, "profile unavailable", http.StatusServiceUnavailable)
		return
	}
	if snapshot.Role != "" {
		role = snapshot.Role
	}
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.ErrorContext(r.Context(), "Failed to upgrade connection", "error", err)
		return
	}

	h.hub.AddClient(userID, noteID, role, snapshot, conn, profile, verifySession)
}
