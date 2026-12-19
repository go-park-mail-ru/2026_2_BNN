package delivery

import (
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"

	"bnn/internal/models"
	"bnn/internal/pkg/exportmd"
	"bnn/internal/pkg/utils/ctxutil"
	"bnn/internal/pkg/utils/httpjson"

	"github.com/gorilla/mux"
	uuid "github.com/satori/go.uuid"
)

func (h *Handler) ExportMarkdown(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")

	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	noteID, err := uuid.FromString(mux.Vars(r)["id"])
	if err != nil || noteID == uuid.Nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	note, err := h.uc.GetNote(ctx, userID, noteID)
	switch {
	case errors.Is(err, models.ErrNoteNotFound):
		w.WriteHeader(http.StatusNotFound)
		return
	case errors.Is(err, models.ErrForbidden):
		w.WriteHeader(http.StatusForbidden)
		return
	case err != nil:
		httpjson.ResponseError(w, r, err)
		return
	}

	body, err := exportmd.Render(note)
	if err != nil {
		slog.WarnContext(ctx, "Failed to render Markdown export", "note_id", noteID, "error", err)
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}

	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{
		"filename": "note-" + noteID.String() + ".md",
	}))
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if _, err := io.WriteString(w, body); err != nil {
		slog.WarnContext(ctx, "Failed to write Markdown export", "note_id", noteID, "error", err)
	}
}
