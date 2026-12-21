package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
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
	"github.com/jackc/pgx/v5/pgxpool"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/require"
	grpcgo "google.golang.org/grpc"
)

type collaborationHTTP struct {
	t                             *testing.T
	ctx                           context.Context
	pool                          *pgxpool.Pool
	repo                          *postgres.Repo
	uc                            *notesusecase.Usecase
	router                        http.Handler
	owner, editor, viewer, noteID uuid.UUID
}

func newCollaborationHTTP(t *testing.T) *collaborationHTTP {
	t.Helper()
	pool := collaborationPool(t)
	owner, id := seedCollaboration(t, pool)
	editor, _ := seedCollaboration(t, pool)
	viewer, _ := seedCollaboration(t, pool)
	repo := postgres.NewRepo(pool)
	require.NoError(t, repo.AddCollaborator(context.Background(), id, editor, "editor"))
	require.NoError(t, repo.AddCollaborator(context.Background(), id, viewer, "viewer"))
	uc := notesusecase.NewUsecase(repo, nil)
	conn := grpctest.Dial(t, func(server *grpcgo.Server) { gen.RegisterNotesServer(server, notesgrpc.NewHandler(uc)) })
	router := mux.NewRouter()
	api.HandlerFromMux(api.NewStrictHandler(noteshttp.NewHandler(notesclient.NewClient(conn)), nil), router.PathPrefix("/api").Subrouter())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return &collaborationHTTP{t: t, ctx: ctx, pool: pool, repo: repo, uc: uc, router: router, owner: owner, editor: editor, viewer: viewer, noteID: id}
}

func (h *collaborationHTTP) call(method, path string, user uuid.UUID, body any) *httptest.ResponseRecorder {
	h.t.Helper()
	var data []byte
	if body != nil {
		var err error
		data, err = json.Marshal(body)
		require.NoError(h.t, err)
	}
	req := httptest.NewRequest(method, "/api"+path, bytes.NewReader(data)).WithContext(h.ctx)
	if user != uuid.Nil {
		req = req.WithContext(ctxutil.WithUserID(req.Context(), user))
	}
	req.Header.Set("Content-Type", "application/json")
	result := httptest.NewRecorder()
	h.router.ServeHTTP(result, req)
	return result
}

func (h *collaborationHTTP) snapshot() models.Note {
	h.t.Helper()
	note, err := h.uc.GetNote(h.ctx, h.owner, h.noteID)
	require.NoError(h.t, err)
	return note
}

func (h *collaborationHTTP) seedBlocks() models.Note {
	h.t.Helper()
	initial := h.snapshot()
	note, err := h.uc.UpdateNote(h.ctx, h.owner, h.noteID, notes.UpdateNoteRequest{Title: "shared", ExpectedVersion: initial.Version, Blocks: []notes.BlockInput{
		{Content: []byte("{\"type\":\"text\",\"text\":\"A\"}")},
		{Content: []byte("{\"type\":\"text\",\"text\":\"B\"}")},
	}})
	require.NoError(h.t, err)
	return note
}

func operationRequest(note models.Note, ops ...notes.NoteOperation) notes.ApplyOperationsRequest {
	version := note.OrderVersion
	return notes.ApplyOperationsRequest{BaseVersion: note.Version, RequestID: uuid.NewV4(), ExpectedOrderVersion: &version, Operations: ops}
}

func updateOperation(block models.Block, text string) notes.NoteOperation {
	version := block.Version
	content, _ := json.Marshal(map[string]string{"type": "text", "text": text})
	return notes.NoteOperation{Type: "update_block", BlockID: block.ID, ExpectedBlockVersion: &version, Content: content}
}
