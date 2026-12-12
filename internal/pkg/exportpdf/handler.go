package exportpdf

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/gorilla/mux"
	uuid "github.com/satori/go.uuid"
)

//go:embed template.html fonts/*
var resources embed.FS

const (
	maxFileBytes      = 10 << 20
	maxResourcesBytes = 20 << 20
	maxPDFBytes       = 20 << 20
)

var (
	errDocument = errors.New("invalid export document")
	errRenderer = errors.New("PDF renderer failed")
)

type NoteReader interface {
	GetNote(
		ctx context.Context,
		userID, noteID uuid.UUID,
	) (models.Note, error)
}

type AttachmentReader interface {
	GetAttachment(
		ctx context.Context,
		userID, attachmentID uuid.UUID,
	) (models.File, error)
}

type asset struct {
	name string
	data []byte
}

type Handler struct {
	notes       NoteReader
	attachments AttachmentReader
	endpoint    string
	client      *http.Client
	slots       chan struct{}
}

func NewHandler(
	notes NoteReader,
	attachments AttachmentReader,
	baseURL string,
) (*Handler, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse Gotenberg URL: %w", err)
	}

	if (u.Scheme != "http" && u.Scheme != "https") ||
		u.Host == "" ||
		u.User != nil ||
		u.RawQuery != "" ||
		u.Fragment != "" {
		return nil, errors.New("invalid Gotenberg URL")
	}

	return &Handler{
		notes:       notes,
		attachments: attachments,
		endpoint: strings.TrimRight(baseURL, "/") +
			"/forms/chromium/convert/html",
		client: &http.Client{
			Timeout: 30 * time.Second,
			CheckRedirect: func(
				_ *http.Request,
				_ []*http.Request,
			) error {
				return http.ErrUseLastResponse
			},
		},
		slots: make(chan struct{}, 1),
	}, nil
}

func (h *Handler) ServeHTTP(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	userID, ok := ctxutil.GetUserID(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	noteID, err := uuid.FromString(mux.Vars(r)["id"])
	if err != nil || noteID == uuid.Nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	default:
		w.Header().Set("Retry-After", "3")
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}

	ctx, cancel := context.WithTimeout(
		r.Context(),
		35*time.Second,
	)
	defer cancel()

	note, err := h.notes.GetNote(ctx, userID, noteID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	files, err := h.buildDocument(ctx, userID, note)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	pdf, err := h.convert(ctx, files)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	filename := "note-" + noteID.String() + ".pdf"

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set(
		"Content-Disposition",
		mime.FormatMediaType(
			"attachment",
			map[string]string{"filename": filename},
		),
	)
	w.Header().Set("Content-Length", strconv.Itoa(len(pdf)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)

	if _, err := w.Write(pdf); err != nil {
		slog.WarnContext(
			r.Context(),
			"Failed to write PDF response",
			"error", err,
		)
	}
}

func (h *Handler) writeError(
	w http.ResponseWriter,
	r *http.Request,
	err error,
) {
	status := http.StatusInternalServerError

	switch {
	case errors.Is(err, models.ErrNoteNotFound),
		errors.Is(err, models.ErrAttachmentNotFound):
		status = http.StatusNotFound

	case errors.Is(err, models.ErrForbidden):
		status = http.StatusForbidden

	case errors.Is(err, context.DeadlineExceeded):
		status = http.StatusGatewayTimeout

	case errors.Is(err, errDocument):
		status = http.StatusUnprocessableEntity

	case errors.Is(err, errRenderer):
		status = http.StatusBadGateway
	}

	slog.WarnContext(
		r.Context(),
		"PDF export failed",
		"status", status,
		"error", err,
	)

	w.WriteHeader(status)
}

func (h *Handler) convert(
	ctx context.Context,
	files []asset,
) ([]byte, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	for _, file := range files {
		part, err := writer.CreateFormFile("files", file.name)
		if err != nil {
			return nil, fmt.Errorf("create PDF form file: %w", err)
		}
		if _, err := part.Write(file.data); err != nil {
			return nil, fmt.Errorf("write PDF form file: %w", err)
		}
	}

	fields := map[string]string{
		"paperWidth":      "8.27",
		"paperHeight":     "11.7",
		"marginTop":       "0.71",
		"marginBottom":    "0.71",
		"marginLeft":      "0.71",
		"marginRight":     "0.71",
		"printBackground": "true",
	}

	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			return nil, fmt.Errorf("write PDF form field: %w", err)
		}
	}

	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("close PDF form: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		h.endpoint,
		&body,
	)
	if err != nil {
		return nil, fmt.Errorf("create Gotenberg request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errRenderer, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"%w: HTTP %d",
			errRenderer,
			resp.StatusCode,
		)
	}

	pdf, err := io.ReadAll(
		io.LimitReader(resp.Body, maxPDFBytes+1),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errRenderer, err)
	}

	if len(pdf) > maxPDFBytes {
		return nil, fmt.Errorf("%w: PDF is too large", errRenderer)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return nil, fmt.Errorf("%w: response is not a PDF", errRenderer)
	}

	return pdf, nil
}
