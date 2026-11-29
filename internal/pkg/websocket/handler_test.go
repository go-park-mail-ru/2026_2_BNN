package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	notesclient "bnn/internal/pkg/notes/client"
	notesgrpc "bnn/internal/pkg/notes/delivery/grpc"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/notes/mocks"
	"bnn/internal/pkg/utils/ctxutil"
	"bnn/internal/pkg/utils/grpcutil/grpctest"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	grpcgo "google.golang.org/grpc"
)

type mockNotesGetter struct {
	note    *models.Note
	err     error
	role    string
	roleErr error
}

func (m *mockNotesGetter) GetNote(ctx context.Context, userID, noteID uuid.UUID) (models.Note, error) {
	return *m.note, m.err
}

func (m *mockNotesGetter) CheckAccess(ctx context.Context, userID, noteID uuid.UUID) (string, error) {
	return m.role, m.roleErr
}

func (m *mockNotesGetter) GetUser(_ context.Context, userID uuid.UUID) (models.User, error) {
	return models.User{ID: userID, Login: "server-user"}, nil
}

func (m *mockNotesGetter) Authenticate(_ context.Context, token string) (uuid.UUID, error) {
	return uuid.FromString(token)
}

func TestServeNoteWS(t *testing.T) {
	noteID := uuid.NewV4()
	userID := uuid.NewV4()

	tests := []struct {
		name         string
		userID       *uuid.UUID
		noteIDStr    string
		mockNote     *models.Note
		mockErr      error
		role         string
		roleErr      error
		expectedCode int
	}{
		{
			name:         "unauthorized (401)",
			userID:       nil,
			noteIDStr:    noteID.String(),
			expectedCode: http.StatusUnauthorized,
		},
		{
			name:         "invalid note id (400)",
			userID:       &userID,
			noteIDStr:    "not-a-uuid",
			expectedCode: http.StatusBadRequest,
		},
		{
			name:         "note not found (404 - IDOR)",
			userID:       &userID,
			noteIDStr:    noteID.String(),
			mockNote:     &models.Note{},
			mockErr:      models.ErrNoteNotFound,
			roleErr:      models.ErrNoteNotFound,
			expectedCode: http.StatusNotFound,
		},
		{
			name:         "forbidden (403 - no access)",
			userID:       &userID,
			noteIDStr:    noteID.String(),
			mockNote:     &models.Note{},
			role:         "",
			roleErr:      models.ErrForbidden,
			expectedCode: http.StatusForbidden,
		},
		{
			name:         "internal server error (500)",
			userID:       &userID,
			noteIDStr:    noteID.String(),
			mockNote:     &models.Note{},
			mockErr:      assert.AnError,
			roleErr:      assert.AnError,
			expectedCode: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockGetter := &mockNotesGetter{
				note:    tt.mockNote,
				err:     tt.mockErr,
				role:    tt.role,
				roleErr: tt.roleErr,
			}

			h := NewHandler(nil, "*", mockGetter, mockGetter)

			req := httptest.NewRequest(http.MethodGet, "/api/ws/notes/"+tt.noteIDStr, nil)
			req = mux.SetURLVars(req, map[string]string{"noteID": tt.noteIDStr})

			if tt.userID != nil {
				req = req.WithContext(ctxutil.WithUserID(req.Context(), *tt.userID))
			}

			w := httptest.NewRecorder()
			h.ServeNoteWS(w, req)

			assert.Equal(t, tt.expectedCode, w.Code)
		})
	}
}

type readyNoteObserver struct {
	hub   *Hub
	ready chan struct{}
	once  sync.Once
}

func (o *readyNoteObserver) RefreshNote(noteID uuid.UUID) {
	o.hub.RefreshNote(noteID)
}

func (o *readyNoteObserver) RefreshAllNotes() {
	o.hub.RefreshAllNotes()
	o.once.Do(func() { close(o.ready) })
}

func TestNoteChangesReachAllWebSocketConnections(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	userID, ownerID, noteID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	now := time.Now().UTC().Truncate(time.Microsecond)
	current := models.Note{
		Version: 1,
		ID:      noteID, CreatedBy: ownerID, Title: "Original", Header: "Old cover",
		CreatedAt: now, UpdatedAt: now,
		Blocks: []models.Block{{ID: uuid.NewV4(), Content: []byte(`{"text":"hello"}`), CreatedAt: now, UpdatedAt: now}},
		Tags:   []models.Tag{{ID: uuid.NewV4(), Name: "Original tag"}},
	}
	var stateMu sync.Mutex
	role := "editor"
	uc.EXPECT().CheckAccess(gomock.Any(), userID, noteID).AnyTimes().
		DoAndReturn(func(context.Context, uuid.UUID, uuid.UUID) (string, error) {
			stateMu.Lock()
			defer stateMu.Unlock()
			if role == "" {
				return "", models.ErrNoteNotFound
			}
			return role, nil
		})
	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).AnyTimes().
		DoAndReturn(func(context.Context, uuid.UUID, uuid.UUID) (models.Note, error) {
			stateMu.Lock()
			defer stateMu.Unlock()
			if role == "" {
				return models.Note{}, models.ErrNoteNotFound
			}
			return current, nil
		})
	uc.EXPECT().GetNoteUpdatedAt(gomock.Any(), noteID).AnyTimes().
		DoAndReturn(func(context.Context, uuid.UUID) (time.Time, error) {
			stateMu.Lock()
			defer stateMu.Unlock()
			return current.UpdatedAt, nil
		})
	uc.EXPECT().UpdateNote(gomock.Any(), userID, noteID, gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ uuid.UUID, req notes.UpdateNoteRequest) (models.Note, error) {
			stateMu.Lock()
			defer stateMu.Unlock()
			current.Title, current.Header, current.Icon = req.Title, *req.Header, *req.Icon
			current.Blocks = []models.Block{}
			current.Tags = []models.Tag{}
			current.Version++
			// Keeping the timestamp proves delivery is driven by the event, not the polling fallback.
			return current, nil
		})
	uc.EXPECT().AddCollaborator(gomock.Any(), ownerID, noteID, "editor", "viewer").
		DoAndReturn(func(context.Context, uuid.UUID, uuid.UUID, string, string) error {
			stateMu.Lock()
			defer stateMu.Unlock()
			role = "viewer"
			return nil
		})
	uc.EXPECT().RemoveCollaborator(gomock.Any(), ownerID, noteID, userID).
		DoAndReturn(func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
			stateMu.Lock()
			defer stateMu.Unlock()
			role = ""
			return nil
		})

	conn := grpctest.Dial(t, func(server *grpcgo.Server) {
		gen.RegisterNotesServer(server, notesgrpc.NewHandler(uc))
	})
	service := notesclient.NewClient(conn)
	hub := NewHub(service)
	ctx, cancel := context.WithCancel(context.Background())
	hubDone, watchDone := make(chan struct{}), make(chan struct{})
	go func() { defer close(hubDone); hub.Run(ctx) }()
	observer := &readyNoteObserver{hub: hub, ready: make(chan struct{})}
	go func() { defer close(watchDone); service.WatchNoteChanges(ctx, observer) }()
	t.Cleanup(func() {
		cancel()
		for _, done := range []chan struct{}{hubDone, watchDone} {
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("background task did not stop")
			}
		}
	})
	select {
	case <-observer.ready:
	case <-time.After(5 * time.Second):
		t.Fatal("note stream did not become ready")
	}

	router := mux.NewRouter()
	handler := NewHandler(hub, "", service, &mockNotesGetter{})
	router.HandleFunc("/api/ws/notes/{noteID}", func(w http.ResponseWriter, r *http.Request) {
		handler.ServeNoteWS(w, r.WithContext(ctxutil.WithUserID(r.Context(), userID)))
	})
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	readUntil := func(socket *websocket.Conn, eventType string, accepts func(Message) bool) Message {
		t.Helper()
		require.NoError(t, socket.SetReadDeadline(time.Now().Add(5*time.Second)))
		for {
			var message Message
			require.NoError(t, socket.ReadJSON(&message))
			if message.Type == eventType && accepts(message) {
				return message
			}
		}
	}
	var sockets []*websocket.Conn
	for range 2 {
		socket, _, err := websocket.DefaultDialer.Dial(
			"ws"+strings.TrimPrefix(server.URL, "http")+"/api/ws/notes/"+noteID.String(), http.Header{"Cookie": []string{"bnn_access=" + userID.String()}},
		)
		require.NoError(t, err)
		t.Cleanup(func() { _ = socket.Close() })
		sockets = append(sockets, socket)
		message := readUntil(socket, EventNoteSnapshot, func(Message) bool { return true })
		var snapshot noteSnapshotPayload
		require.NoError(t, json.Unmarshal(message.Payload, &snapshot))
		require.Len(t, snapshot.Blocks, 1)
		assert.JSONEq(t, `{"text":"hello"}`, string(snapshot.Blocks[0].Content))
	}

	api := gen.NewNotesClient(conn)
	rpcCtx, rpcCancel := context.WithTimeout(ctx, 5*time.Second)
	defer rpcCancel()
	header, icon := "New cover", "new-icon"
	_, err := api.UpdateNote(rpcCtx, &gen.UpdateNoteRequest{
		UserId: userID.String(), NoteId: noteID.String(), Title: "Changed",
		Header: &header, Icon: &icon, TagIds: &gen.TagIDs{},
	})
	require.NoError(t, err)
	for _, socket := range sockets {
		message := readUntil(socket, EventNoteUpdated, func(message Message) bool {
			var payload noteSnapshotPayload
			return json.Unmarshal(message.Payload, &payload) == nil && payload.Title == "Changed"
		})
		var snapshot noteSnapshotPayload
		require.NoError(t, json.Unmarshal(message.Payload, &snapshot))
		assert.Equal(t, header, snapshot.Header)
		assert.Equal(t, icon, snapshot.Icon)
		require.NotNil(t, snapshot.Blocks)
		require.NotNil(t, snapshot.Tags)
		assert.Empty(t, snapshot.Blocks)
		assert.Empty(t, snapshot.Tags)
	}
	_, err = api.AddCollaborator(rpcCtx, &gen.AddCollaboratorRequest{
		UserId: ownerID.String(), NoteId: noteID.String(), Login: "editor", Role: "viewer",
	})
	require.NoError(t, err)
	for _, socket := range sockets {
		readUntil(socket, EventAccessChanged, func(message Message) bool {
			var payload AccessChangedPayload
			return json.Unmarshal(message.Payload, &payload) == nil && payload.Role == "viewer"
		})
	}
	_, err = api.RemoveCollaborator(rpcCtx, &gen.RemoveCollaboratorRequest{
		UserId: ownerID.String(), NoteId: noteID.String(), TargetUserId: userID.String(),
	})
	require.NoError(t, err)
	for _, socket := range sockets {
		require.NoError(t, socket.SetReadDeadline(time.Now().Add(5*time.Second)))
		for {
			_, _, err := socket.ReadMessage()
			if err != nil {
				require.True(t, websocket.IsCloseError(err, websocket.ClosePolicyViolation), "%v", err)
				break
			}
		}
	}
}
