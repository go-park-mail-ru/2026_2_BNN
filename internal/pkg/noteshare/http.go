package noteshare

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"bnn/internal/pkg/noteshare/gen"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/gorilla/mux"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

//go:embed page.html
var pageHTML []byte

//go:embed page.js
var pageJS []byte

//go:embed page.css
var pageCSS []byte

type HTTP struct {
	client gen.NoteSharesClient
	origin *url.URL
}

func NewHTTP(client gen.NoteSharesClient, rawOrigin string) (*HTTP, error) {
	origin, err := url.Parse(rawOrigin)
	if err != nil || origin.Hostname() == "" || origin.User != nil ||
		(origin.Scheme != "https" && origin.Scheme != "http") ||
		(origin.Path != "" && origin.Path != "/") ||
		origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" {
		return nil, errors.New("note share origin must be an HTTP(S) origin")
	}
	return &HTTP{client: client, origin: origin}, nil
}

func (h *HTTP) RegisterPublic(r *mux.Router) {
	r.HandleFunc("/share", shareAsset("text/html; charset=utf-8", pageHTML)).
		Methods(http.MethodGet)
	r.HandleFunc("/share.js", shareAsset("text/javascript; charset=utf-8", pageJS)).
		Methods(http.MethodGet)
	r.HandleFunc("/share.css", shareAsset("text/css; charset=utf-8", pageCSS)).
		Methods(http.MethodGet)
	r.HandleFunc("/api/public/shared-note", h.readNote).Methods(http.MethodGet)
	r.HandleFunc("/api/public/shared-note/attachments/{id}", h.readAttachment).
		Methods(http.MethodGet)
}

func (h *HTTP) RegisterOwner(r *mux.Router) {
	r.HandleFunc("/notes/{id}/share-link", h.manage).
		Methods(http.MethodGet, http.MethodPost, http.MethodDelete)
}

func setShareHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func shareAsset(contentType string, data []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		setShareHeaders(w)
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Security-Policy",
			"default-src 'none'; script-src 'self'; style-src 'self'; "+
				"connect-src 'self'; img-src blob:; base-uri 'none'; "+
				"form-action 'none'; frame-ancestors 'none'")
		_, _ = w.Write(data)
	}
}

type shareLinkJSON struct {
	URL       string    `json:"url,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (h *HTTP) manage(w http.ResponseWriter, r *http.Request) {
	setShareHeaders(w)
	userID, ok := ctxutil.GetUserID(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	req := &gen.ShareOwnerRequest{
		UserId: userID.String(),
		NoteId: mux.Vars(r)["id"],
	}
	var (
		link *gen.ShareLink
		err  error
	)
	switch r.Method {
	case http.MethodGet:
		link, err = h.client.GetShare(r.Context(), req)
	case http.MethodPost:
		link, err = h.client.RotateShare(r.Context(), req)
	case http.MethodDelete:
		if _, err := h.client.RevokeShare(r.Context(), req); err != nil {
			writeShareError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		writeShareError(w, err)
		return
	}

	var result *shareLinkJSON
	if expires := link.GetExpiresAt(); expires != nil {
		result = &shareLinkJSON{ExpiresAt: expires.AsTime()}
		if token := link.GetToken(); token != "" {
			result.URL = h.origin.ResolveReference(
				&url.URL{Path: "/share", Fragment: token},
			).String()
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Share *shareLinkJSON `json:"share"`
	}{Share: result})
}

func requestShareToken(r *http.Request) string {
	fields := strings.Fields(r.Header.Get("Authorization"))
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return ""
	}
	return fields[1]
}

func (h *HTTP) readNote(w http.ResponseWriter, r *http.Request) {
	setShareHeaders(w)
	token := requestShareToken(r)
	if token == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	note, err := h.client.GetSharedNote(r.Context(), &gen.SharedNoteRequest{Token: token})
	if err != nil {
		writeShareError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(note.GetJson())
}

func (h *HTTP) readAttachment(w http.ResponseWriter, r *http.Request) {
	setShareHeaders(w)
	token := requestShareToken(r)
	if token == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	file, err := h.client.GetSharedAttachment(r.Context(), &gen.SharedAttachmentRequest{
		Token:        token,
		AttachmentId: mux.Vars(r)["id"],
	})
	if err != nil {
		writeShareError(w, err)
		return
	}
	w.Header().Set("Content-Type", file.GetContentType())
	w.Header().Set("Content-Disposition", "attachment")
	_, _ = w.Write(file.GetData())
}

func writeShareError(w http.ResponseWriter, err error) {
	switch status.Code(err) {
	case codes.InvalidArgument:
		w.WriteHeader(http.StatusBadRequest)
	case codes.PermissionDenied:
		w.WriteHeader(http.StatusForbidden)
	case codes.NotFound:
		w.WriteHeader(http.StatusNotFound)
	case codes.ResourceExhausted:
		w.WriteHeader(http.StatusRequestEntityTooLarge)
	case codes.DeadlineExceeded:
		w.WriteHeader(http.StatusGatewayTimeout)
	default:
		w.WriteHeader(http.StatusInternalServerError)
	}
}
