package noteshare

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"bnn/internal/pkg/noteshare/gen"
	"bnn/internal/pkg/utils/ctxutil"
	"bnn/internal/pkg/utils/httpjson"

	"github.com/gorilla/mux"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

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
	r.HandleFunc(
		"/api/public/shared-note",
		h.readNote,
	).Methods(http.MethodGet)

	r.HandleFunc(
		"/api/public/shared-note/attachments/{id}",
		h.readAttachment,
	).Methods(http.MethodGet)
}

func (h *HTTP) RegisterAuthenticated(r *mux.Router) {
	r.HandleFunc("/notes/{id}/share-link", h.manage).
		Methods(http.MethodGet, http.MethodPost, http.MethodDelete)

	r.HandleFunc("/shared-note/copy", h.copyNote).
		Methods(http.MethodPost)
}

func setShareHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("X-Content-Type-Options", "nosniff")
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

	httpjson.Write(w, r, http.StatusOK, &shareResponse{Share: result})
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

func (h *HTTP) copyNote(
	w http.ResponseWriter,
	r *http.Request,
) {
	setShareHeaders(w)

	userID, ok := ctxutil.GetUserID(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	token := requestShareToken(r)
	if token == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	result, err := h.client.CopySharedNote(
		r.Context(),
		&gen.CopySharedNoteRequest{
			UserId: userID.String(),
			Token:  token,
		},
	)
	if err != nil {
		writeShareError(w, err)
		return
	}

	if result.GetNoteId() == "" {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	httpjson.Write(
		w,
		r,
		http.StatusCreated,
		&copySharedNoteResponse{
			NoteID: result.GetNoteId(),
		},
	)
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
	case codes.Unauthenticated:
		w.WriteHeader(http.StatusUnauthorized)
	case codes.PermissionDenied:
		w.WriteHeader(http.StatusForbidden)
	case codes.NotFound:
		w.WriteHeader(http.StatusNotFound)
	case codes.Aborted:
		w.WriteHeader(http.StatusConflict)
	case codes.ResourceExhausted:
		w.WriteHeader(http.StatusRequestEntityTooLarge)
	case codes.DeadlineExceeded:
		w.WriteHeader(http.StatusGatewayTimeout)
	default:
		w.WriteHeader(http.StatusInternalServerError)
	}
}
