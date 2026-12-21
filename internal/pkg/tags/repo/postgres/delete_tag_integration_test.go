package postgres_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"bnn/internal/pkg/tags/client"
	tagsgrpc "bnn/internal/pkg/tags/delivery/grpc"
	"bnn/internal/pkg/tags/delivery/grpc/gen"
	tagshttp "bnn/internal/pkg/tags/delivery/http"
	"bnn/internal/pkg/tags/delivery/http/api"
	"bnn/internal/pkg/tags/repo/postgres"
	"bnn/internal/pkg/tags/usecase"
	"bnn/internal/pkg/utils/ctxutil"
	"bnn/internal/pkg/utils/grpcutil/grpctest"
	"bnn/internal/testutil"

	"github.com/gorilla/mux"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

func TestDeleteTagPersists(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	owner, other := uuid.NewV4(), uuid.NewV4()
	for _, userID := range []uuid.UUID{owner, other} {
		_, err := pool.Exec(ctx, "INSERT INTO users(id,login,password_hash) VALUES($1,$2,$3)", userID, "u"+userID.String()[:8], []byte("hash"))
		require.NoError(t, err)
	}

	uc := usecase.NewUsecase(postgres.NewRepo(pool))
	unlinked, err := uc.CreateTag(ctx, owner, "unlinked", "#12345678")
	require.NoError(t, err)
	linked, err := uc.CreateTag(ctx, owner, "linked", "#12345678")
	require.NoError(t, err)
	remaining, err := uc.CreateTag(ctx, owner, "remaining", "#12345678")
	require.NoError(t, err)

	versions := make(map[uuid.UUID]int64)
	for range 2 {
		noteID := uuid.NewV4()
		_, err := pool.Exec(ctx, "INSERT INTO notes(id,created_by,title) VALUES($1,$2,'note')", noteID, owner)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, "INSERT INTO note_tags(note_id,tag_id) VALUES($1,$2),($1,$3)", noteID, linked.ID, remaining.ID)
		require.NoError(t, err)
		var version int64
		require.NoError(t, pool.QueryRow(ctx, "SELECT version FROM notes WHERE id=$1", noteID).Scan(&version))
		versions[noteID] = version
	}

	conn := grpctest.Dial(t, func(server *grpc.Server) {
		gen.RegisterTagsServer(server, tagsgrpc.NewHandler(uc))
	})
	router := mux.NewRouter()
	api.HandlerFromMux(api.NewStrictHandler(tagshttp.NewHandler(client.NewClient(conn)), nil), router.PathPrefix("/api").Subrouter())

	call := func(method, path string, userID uuid.UUID) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/tags"+path, nil).WithContext(ctxutil.WithUserID(ctx, userID))
		result := httptest.NewRecorder()
		router.ServeHTTP(result, req)
		return result
	}
	list := func() []uuid.UUID {
		t.Helper()
		response := call(http.MethodGet, "", owner)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var tags []api.Tag
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &tags))
		ids := make([]uuid.UUID, 0, len(tags))
		for _, tag := range tags {
			ids = append(ids, tag.Id)
		}
		return ids
	}

	require.ElementsMatch(t, []uuid.UUID{unlinked.ID, linked.ID, remaining.ID}, list())
	require.Equal(t, http.StatusNotFound, call(http.MethodDelete, "/"+linked.ID.String(), other).Code)
	require.ElementsMatch(t, []uuid.UUID{unlinked.ID, linked.ID, remaining.ID}, list())

	require.Equal(t, http.StatusNoContent, call(http.MethodDelete, "/"+unlinked.ID.String(), owner).Code)
	require.ElementsMatch(t, []uuid.UUID{linked.ID, remaining.ID}, list())
	require.Equal(t, http.StatusNotFound, call(http.MethodDelete, "/"+unlinked.ID.String(), owner).Code)

	require.Equal(t, http.StatusNoContent, call(http.MethodDelete, "/"+linked.ID.String(), owner).Code)
	require.Equal(t, []uuid.UUID{remaining.ID}, list())
	require.Equal(t, http.StatusNotFound, call(http.MethodDelete, "/"+linked.ID.String(), owner).Code)

	var count int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM tags WHERE id IN ($1,$2)", unlinked.ID, linked.ID).Scan(&count))
	require.Zero(t, count)
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM note_tags WHERE tag_id=$1", linked.ID).Scan(&count))
	require.Zero(t, count)
	for noteID, before := range versions {
		var version int64
		require.NoError(t, pool.QueryRow(ctx, "SELECT version FROM notes WHERE id=$1", noteID).Scan(&version))
		require.Greater(t, version, before)
		require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM note_tags WHERE note_id=$1 AND tag_id=$2", noteID, remaining.ID).Scan(&count))
		require.Equal(t, 1, count)
	}
}
