package delivery

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strings"

	"bnn/internal/models"
	"bnn/internal/pkg/importmd"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/utils/ctxutil"
	"bnn/internal/pkg/utils/httpjson"
)

const (
	maxMarkdownFileBytes    = 1 << 20
	maxMarkdownRequestBytes = maxMarkdownFileBytes + (64 << 10)
)

func (h *Handler) ImportMarkdown(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxMarkdownRequestBytes)
	if err := r.ParseMultipartForm(maxMarkdownRequestBytes); err != nil {
		httpjson.RequestError(w, r, err)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()

	files := r.MultipartForm.File["file"]
	if len(files) != 1 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	header := files[0]
	if !strings.EqualFold(path.Ext(header.Filename), ".md") {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return
	}
	if header.Size > maxMarkdownFileBytes {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}

	file, err := header.Open()
	if err != nil {
		httpjson.ResponseError(w, r, err)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		httpjson.ResponseError(w, r, err)
		return
	}

	doc, err := importmd.Parse(header.Filename, data)
	if err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}

	blocks := make([][]byte, 0, len(doc.Blocks))
	for _, block := range doc.Blocks {
		content, err := json.Marshal(block)
		if err != nil {
			httpjson.ResponseError(w, r, err)
			return
		}
		blocks = append(blocks, content)
	}

	note, err := h.uc.CreateNote(ctx, userID, notes.CreateNoteRequest{
		Title:         doc.Title,
		InitialBlocks: blocks,
	})
	if errors.Is(err, models.ErrValidation) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	if err != nil {
		httpjson.ResponseError(w, r, err)
		return
	}

	result := struct {
		ID       string   `json:"id"`
		Warnings []string `json:"warnings"`
	}{
		ID:       note.ID.String(),
		Warnings: doc.Warnings,
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Location", "/api/notes/"+result.ID)
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(result); err != nil {
		slog.WarnContext(ctx, "Failed to write Markdown import response", "error", err)
	}
}
