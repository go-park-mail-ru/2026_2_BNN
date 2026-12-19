package postgres_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"bnn/internal/models"
	notesclient "bnn/internal/pkg/notes/client"
	notesgrpc "bnn/internal/pkg/notes/delivery/grpc"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	noteshttp "bnn/internal/pkg/notes/delivery/http"
	"bnn/internal/pkg/notes/delivery/http/api"
	"bnn/internal/pkg/notes/repo/postgres"
	notesusecase "bnn/internal/pkg/notes/usecase"
	"bnn/internal/pkg/utils/ctxutil"
	"bnn/internal/pkg/utils/grpcutil/grpctest"

	"github.com/gorilla/mux"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/require"
	grpcgo "google.golang.org/grpc"
)

func TestInviteHTTPThroughGRPCAndPostgres(t *testing.T) {
	pool := collaborationPool(t)
	owner, noteID := seedCollaboration(t, pool)
	member, _ := seedCollaboration(t, pool)
	repo := postgres.NewRepo(pool)
	uc, err := notesusecase.NewUsecaseWithInvites(repo, nil, strings.Repeat("ab", 32), "https://example.test", 7*24*time.Hour)
	require.NoError(t, err)
	conn := grpctest.Dial(t, func(s *grpcgo.Server) { gen.RegisterNotesServer(s, notesgrpc.NewHandler(uc)) })
	handler := noteshttp.NewHandler(notesclient.NewClient(conn))
	router := mux.NewRouter()
	sub := router.PathPrefix("/api").Subrouter()
	api.HandlerFromMux(api.NewStrictHandler(handler, nil), sub)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	request := func(method, path string, user uuid.UUID, want int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, "/api"+path, nil).WithContext(ctx)
		if user != uuid.Nil {
			req = req.WithContext(ctxutil.WithUserID(req.Context(), user))
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, want, w.Code, w.Body.String())
		return w.Body.Bytes()
	}
	base := "/notes/" + noteID.String() + "/invite-link"
	decodeLink := func(body []byte) *api.NoteInviteLink {
		t.Helper()
		var response api.InviteLinkResponse
		require.NoError(t, json.Unmarshal(body, &response))
		require.NotNil(t, response.Invite)
		return response.Invite
	}
	acceptPath := func(link *api.NoteInviteLink) string {
		t.Helper()
		address, err := url.Parse(link.Url)
		require.NoError(t, err)
		token := strings.TrimPrefix(address.Path, "/invite/")
		require.Len(t, token, 66)
		return "/note-invites/" + token + "/accept"
	}

	require.JSONEq(t, "{\"invite\":null}", string(request(http.MethodGet, base, owner, 200)))
	request(http.MethodGet, base, uuid.Nil, 401)
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		request(method, base, member, 403)
	}
	link := decodeLink(request(http.MethodPost, base, owner, 200))
	require.Equal(t, "viewer", string(link.Role))
	require.WithinDuration(t, time.Now().Add(168*time.Hour), link.ExpiresAt, 5*time.Second)
	same := decodeLink(request(http.MethodGet, base, owner, 200))
	require.Equal(t, link, same)
	accept := acceptPath(link)
	request(http.MethodPost, accept, uuid.Nil, 401)

	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSuffix(strings.TrimPrefix(accept, "/note-invites/"), "/accept"))
	require.NoError(t, err)
	raw[20] ^= 1
	request(http.MethodPost, "/note-invites/"+base64.RawURLEncoding.EncodeToString(raw)+"/accept", member, 404)

	var granted api.NoteInviteAcceptance
	require.NoError(t, json.Unmarshal(request(http.MethodPost, accept, member, 200), &granted))
	require.Equal(t, uuid.UUID(granted.NoteId), noteID)
	require.Equal(t, "viewer", string(granted.Role))
	first, err := repo.ReadSnapshot(ctx, noteID)
	require.NoError(t, err)
	request(http.MethodPost, accept, member, 200)
	repeated, err := repo.ReadSnapshot(ctx, noteID)
	require.NoError(t, err)
	require.Equal(t, first.Version, repeated.Version)

	require.NoError(t, repo.AddCollaborator(ctx, noteID, member, "editor"))
	require.NoError(t, json.Unmarshal(request(http.MethodPost, accept, member, 200), &granted))
	require.Equal(t, "editor", string(granted.Role))
	next := decodeLink(request(http.MethodPost, base, owner, 200))
	require.NotEqual(t, link.Url, next.Url)
	request(http.MethodPost, accept, member, 410)
	role, err := repo.ReadCollaboratorRole(ctx, noteID, member)
	require.NoError(t, err)
	require.Equal(t, "editor", role)

	require.NoError(t, repo.RemoveCollaborator(ctx, noteID, member))
	request(http.MethodPost, acceptPath(next), member, 403)
	newest := decodeLink(request(http.MethodPost, base, owner, 200))
	request(http.MethodPost, acceptPath(newest), member, 200)

	request(http.MethodDelete, base, owner, 204)
	request(http.MethodDelete, base, owner, 204)
	request(http.MethodPost, acceptPath(newest), member, 410)
	role, err = repo.ReadCollaboratorRole(ctx, noteID, member)
	require.NoError(t, err)
	require.Equal(t, "viewer", role)

	expiring := decodeLink(request(http.MethodPost, base, owner, 200))
	_, err = pool.Exec(ctx, "UPDATE note_invites SET created_at=clock_timestamp()-interval '8 days',expires_at=clock_timestamp()-interval '1 second' WHERE note_id=$1 AND revoked_at IS NULL", noteID)
	require.NoError(t, err)
	request(http.MethodPost, acceptPath(expiring), member, 410)
	require.JSONEq(t, "{\"invite\":null}", string(request(http.MethodGet, base, owner, 200)))
	require.NoError(t, repo.DeleteNote(ctx, noteID, owner))
	request(http.MethodPost, acceptPath(expiring), member, 404)
	_, err = repo.ReadCollaboratorRole(ctx, noteID, member)
	require.ErrorIs(t, err, models.ErrNoteNotFound)
}
