package noteshare

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	attachmentgen "bnn/internal/pkg/attachments/delivery/grpc/gen"
	"bnn/internal/pkg/noteshare/gen"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/gorilla/mux"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type fakeShares struct {
	link       *gen.ShareLink
	note       []byte
	file       *attachmentgen.File
	copyResult *gen.CopySharedNoteResponse
	err        error
	token      string
	copyUserID string
}

func (f *fakeShares) GetShare(context.Context, *gen.ShareOwnerRequest, ...grpc.CallOption) (*gen.ShareLink, error) {
	return f.link, f.err
}

func (f *fakeShares) RotateShare(context.Context, *gen.ShareOwnerRequest, ...grpc.CallOption) (*gen.ShareLink, error) {
	return f.link, f.err
}

func (f *fakeShares) RevokeShare(context.Context, *gen.ShareOwnerRequest, ...grpc.CallOption) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, f.err
}

func (f *fakeShares) GetSharedNote(_ context.Context, in *gen.SharedNoteRequest, _ ...grpc.CallOption) (*gen.SharedNote, error) {
	f.token = in.GetToken()
	return &gen.SharedNote{Json: f.note}, f.err
}

func (f *fakeShares) GetSharedAttachment(_ context.Context, in *gen.SharedAttachmentRequest, _ ...grpc.CallOption) (*attachmentgen.File, error) {
	f.token = in.GetToken()
	return f.file, f.err
}

func (f *fakeShares) CopySharedNote(
	_ context.Context,
	in *gen.CopySharedNoteRequest,
	_ ...grpc.CallOption,
) (*gen.CopySharedNoteResponse, error) {
	f.token = in.GetToken()
	f.copyUserID = in.GetUserId()

	return f.copyResult, f.err
}

func newTestRouter(t *testing.T, client gen.NoteSharesClient, userID uuid.UUID) *mux.Router {
	h, err := NewHTTP(client, "https://brandnewnotes.ru")
	require.NoError(t, err)

	router := mux.NewRouter()
	h.RegisterPublic(router)
	api := router.PathPrefix("/api").Subrouter()
	api.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if userID != uuid.Nil {
				r = r.WithContext(ctxutil.WithUserID(r.Context(), userID))
			}
			next.ServeHTTP(w, r)
		})
	})
	h.RegisterAuthenticated(api)
	return router
}

func TestNewHTTPOrigin(t *testing.T) {
	for _, origin := range []string{"", "ftp://x.ru", "https://x.ru/path", "https://u@x.ru", "https://x.ru?a=1"} {
		_, err := NewHTTP(&fakeShares{}, origin)
		assert.Error(t, err, origin)
	}
}

func TestManageShareLink(t *testing.T) {
	expires := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	noteID := uuid.NewV4().String()

	tests := []struct {
		name   string
		method string
		client *fakeShares
		user   uuid.UUID
		code   int
		body   string
	}{
		{name: "no share", method: http.MethodGet, client: &fakeShares{link: &gen.ShareLink{}}, user: uuid.NewV4(), code: http.StatusOK, body: `{"share":null}`},
		{name: "share expiry", method: http.MethodGet, client: &fakeShares{link: &gen.ShareLink{ExpiresAt: timestamppb.New(expires)}}, user: uuid.NewV4(), code: http.StatusOK, body: `{"share":{"expires_at":"2027-01-01T00:00:00Z"}}`},
		{name: "rotate", method: http.MethodPost, client: &fakeShares{link: &gen.ShareLink{Token: "abc", ExpiresAt: timestamppb.New(expires)}}, user: uuid.NewV4(), code: http.StatusOK, body: `{"share":{"url":"https://brandnewnotes.ru/share#abc","expires_at":"2027-01-01T00:00:00Z"}}`},
		{name: "revoke", method: http.MethodDelete, client: &fakeShares{}, user: uuid.NewV4(), code: http.StatusNoContent},
		{name: "revoke error", method: http.MethodDelete, client: &fakeShares{err: status.Error(codes.PermissionDenied, "no")}, user: uuid.NewV4(), code: http.StatusForbidden},
		{name: "not owner", method: http.MethodPost, client: &fakeShares{err: status.Error(codes.PermissionDenied, "no")}, user: uuid.NewV4(), code: http.StatusForbidden},
		{name: "no user", method: http.MethodGet, client: &fakeShares{}, code: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tt.method, "/api/notes/"+noteID+"/share-link", nil)

			newTestRouter(t, tt.client, tt.user).ServeHTTP(rec, req)

			assert.Equal(t, tt.code, rec.Code)
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			if tt.body != "" {
				assert.JSONEq(t, tt.body, rec.Body.String())
			}
		})
	}
}

func TestReadSharedNote(t *testing.T) {
	client := &fakeShares{note: []byte(`{"title":"x"}`)}
	router := newTestRouter(t, client, uuid.Nil)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/shared-note", nil))
	assert.Equal(t, http.StatusNotFound, rec.Code)

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/public/shared-note", nil)
	req.Header.Set("Authorization", "Bearer secret")
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "secret", client.token)
	assert.JSONEq(t, `{"title":"x"}`, rec.Body.String())

	client.err = status.Error(codes.NotFound, "gone")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestReadSharedAttachment(t *testing.T) {
	client := &fakeShares{file: &attachmentgen.File{Data: []byte("png"), ContentType: "image/png"}}
	router := newTestRouter(t, client, uuid.Nil)
	path := "/api/public/shared-note/attachments/" + uuid.NewV4().String()

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	assert.Equal(t, http.StatusNotFound, rec.Code)

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer secret")
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "attachment", rec.Header().Get("Content-Disposition"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "png", rec.Body.String())
}

func TestShareAssetsNotServedByBackend(t *testing.T) {
	router := newTestRouter(t, &fakeShares{}, uuid.Nil)

	paths := []string{
		"/share",
		"/share.js",
		"/share.css",
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()

			req := httptest.NewRequest(
				http.MethodGet,
				path,
				nil,
			)

			router.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusNotFound, rec.Code)
		})
	}
}
func TestWriteShareError(t *testing.T) {
	tests := map[codes.Code]int{
		codes.InvalidArgument:   http.StatusBadRequest,
		codes.PermissionDenied:  http.StatusForbidden,
		codes.NotFound:          http.StatusNotFound,
		codes.ResourceExhausted: http.StatusRequestEntityTooLarge,
		codes.DeadlineExceeded:  http.StatusGatewayTimeout,
		codes.Internal:          http.StatusInternalServerError,
		codes.Aborted:           http.StatusConflict,
		codes.Unauthenticated:   http.StatusUnauthorized,
	}
	for code, expected := range tests {
		rec := httptest.NewRecorder()
		writeShareError(rec, status.Error(code, "x"))
		assert.Equal(t, expected, rec.Code)
	}
}

func TestCopySharedNote(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()

	tests := []struct {
		name          string
		userID        uuid.UUID
		authorization string
		err           error
		expectedCode  int
		called        bool
	}{
		{
			name:          "success",
			userID:        userID,
			authorization: "Bearer secret",
			expectedCode:  http.StatusCreated,
			called:        true,
		},
		{
			name:          "unauthorized",
			authorization: "Bearer secret",
			expectedCode:  http.StatusUnauthorized,
		},
		{
			name:         "missing token",
			userID:       userID,
			expectedCode: http.StatusNotFound,
		},
		{
			name:          "invalid authorization",
			userID:        userID,
			authorization: "Basic secret",
			expectedCode:  http.StatusNotFound,
		},
		{
			name:          "invalid or expired share",
			userID:        userID,
			authorization: "Bearer secret",
			err:           status.Error(codes.NotFound, "share not available"),
			expectedCode:  http.StatusNotFound,
			called:        true,
		},
		{
			name:          "source changed",
			userID:        userID,
			authorization: "Bearer secret",
			err:           status.Error(codes.Aborted, "note changed"),
			expectedCode:  http.StatusConflict,
			called:        true,
		},
		{
			name:          "copy limit exceeded",
			userID:        userID,
			authorization: "Bearer secret",
			err:           status.Error(codes.ResourceExhausted, "too large"),
			expectedCode:  http.StatusRequestEntityTooLarge,
			called:        true,
		},
		{
			name:          "internal error",
			userID:        userID,
			authorization: "Bearer secret",
			err:           status.Error(codes.Internal, "internal error"),
			expectedCode:  http.StatusInternalServerError,
			called:        true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeShares{
				copyResult: &gen.CopySharedNoteResponse{
					NoteId: noteID.String(),
				},
				err: tt.err,
			}

			router := newTestRouter(t, client, tt.userID)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/shared-note/copy",
				nil,
			)

			if tt.authorization != "" {
				req.Header.Set(
					"Authorization",
					tt.authorization,
				)
			}

			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedCode, rec.Code)
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

			if tt.called {
				assert.Equal(t, userID.String(), client.copyUserID)
				assert.Equal(t, "secret", client.token)
			} else {
				assert.Empty(t, client.copyUserID)
				assert.Empty(t, client.token)
			}

			if tt.expectedCode == http.StatusCreated {
				assert.JSONEq(
					t,
					`{"note_id":"`+noteID.String()+`"}`,
					rec.Body.String(),
				)
			}
		})
	}
}
