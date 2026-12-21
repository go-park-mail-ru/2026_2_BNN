package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	neturl "net/url"
	"strings"
	"testing"
	"time"

	"bnn/internal/models"
	attachmentsrepo "bnn/internal/pkg/attachments/repo/postgres"
	notesclient "bnn/internal/pkg/notes/client"
	notesgrpc "bnn/internal/pkg/notes/delivery/grpc"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	notesrepo "bnn/internal/pkg/notes/repo/postgres"
	notesusecase "bnn/internal/pkg/notes/usecase"
	"bnn/internal/pkg/utils/ctxutil"
	"bnn/internal/pkg/utils/grpcutil/grpctest"
	"bnn/internal/testutil"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	grpcgo "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type databaseProfiles struct{ pool *pgxpool.Pool }

func (p databaseProfiles) CheckUserExists(ctx context.Context, id uuid.UUID) (bool, error) {
	var exists bool
	err := p.pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)", id).Scan(&exists)
	return exists, err
}

func (p databaseProfiles) Authenticate(_ context.Context, token string) (uuid.UUID, error) {
	return uuid.FromString(token)
}
func (p databaseProfiles) GetUser(ctx context.Context, id uuid.UUID) (models.User, error) {
	user := models.User{ID: id}
	err := p.pool.QueryRow(ctx, "SELECT login,avatar FROM users WHERE id=$1", id).Scan(&user.Login, &user.Avatar)
	return user, err
}
func (p databaseProfiles) GetUserByLogin(ctx context.Context, login string) (uuid.UUID, error) {
	var id uuid.UUID
	err := p.pool.QueryRow(ctx, "SELECT id FROM users WHERE login=$1", login).Scan(&id)
	return id, err
}

type resyncObserver struct {
	hub    *Hub
	resync chan struct{}
}

func (o *resyncObserver) RefreshNote(id uuid.UUID) { o.hub.RefreshNote(id) }
func (o *resyncObserver) RefreshAllNotes()         { o.hub.RefreshAllNotes(); o.resync <- struct{}{} }

func TestPostgresWebSocketCollaboration(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	owner, editor, viewer := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	for login, id := range map[string]uuid.UUID{"owner": owner, "editor": editor, "viewer": viewer} {
		_, err := pool.Exec(ctx, "INSERT INTO users(id,login,password_hash) VALUES($1,$2,$3)", id, login, []byte("hash"))
		require.NoError(t, err)
	}
	id, first, second, tagID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	repo := notesrepo.NewRepo(pool)
	now := time.Now().UTC()
	require.NoError(t, repo.CreateNote(ctx, models.Note{ID: id, CreatedBy: owner, Title: "original", CreatedAt: now, UpdatedAt: now}, nil))
	initial, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	blocks := []models.Block{
		{ID: first, Content: []byte(`{"type":"text","text":"first"}`), CreatedAt: now, UpdatedAt: now},
		{ID: second, Content: []byte(`{"type":"text","text":"second"}`), CreatedAt: now, UpdatedAt: now},
	}
	require.NoError(t, repo.UpdateNote(ctx, initial, blocks, nil, nil, initial.Version, owner))
	_, err = pool.Exec(ctx, "INSERT INTO tags(id,created_by,name,color) VALUES($1,$2,'tag','#12345678')", tagID, owner)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "INSERT INTO note_tags(note_id,tag_id) VALUES($1,$2)", id, tagID)
	require.NoError(t, err)
	require.NoError(t, repo.AddCollaborator(ctx, id, editor, "editor"))
	require.NoError(t, repo.AddCollaborator(ctx, id, viewer, "viewer"))
	profiles := databaseProfiles{pool: pool}
	grpcHandler := notesgrpc.NewHandler(notesusecase.NewUsecase(repo, profiles))
	conn := grpctest.Dial(t, func(server *grpcgo.Server) { gen.RegisterNotesServer(server, grpcHandler) })
	service := notesclient.NewClient(conn)
	hub := NewHub(service)
	hubDone, watchDone, dbDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() { defer close(hubDone); hub.Run(ctx) }()
	observer := &resyncObserver{hub: hub, resync: make(chan struct{}, 8)}
	go func() { defer close(watchDone); service.WatchNoteChanges(ctx, observer) }()
	t.Cleanup(func() {
		cancel()
		for _, done := range []chan struct{}{hubDone, watchDone, dbDone} {
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("collaboration worker did not stop")
			}
		}
	})
	waitResync := func() {
		t.Helper()
		select {
		case <-observer.resync:
		case <-time.After(5 * time.Second):
			t.Fatal("missing resync")
		}
	}
	waitResync()
	listenerURL, err := neturl.Parse(pool.Config().ConnString())
	require.NoError(t, err)
	listenerQuery := listenerURL.Query()
	listenerQuery.Set("application_name", id.String())
	listenerURL.RawQuery = listenerQuery.Encode()
	go func() { defer close(dbDone); grpcHandler.ListenNoteChanges(ctx, listenerURL.String()) }()
	waitResync()
	router := mux.NewRouter()
	handler := NewHandler(hub, "https://front.example", service, profiles)
	router.HandleFunc("/api/ws/notes/{noteID}", func(w http.ResponseWriter, r *http.Request) {
		userID, err := uuid.FromString(r.Header.Get("X-Test-User"))
		if err != nil {
			w.WriteHeader(401)
			return
		}
		handler.ServeNoteWS(w, r.WithContext(ctxutil.WithUserID(r.Context(), userID)))
	})
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/ws/notes/" + id.String()
	read := func(socket *websocket.Conn, kind string, predicate func(Message) bool) Message {
		t.Helper()
		require.NoError(t, socket.SetReadDeadline(time.Now().Add(3*time.Second)))
		for {
			var msg Message
			require.NoError(t, socket.ReadJSON(&msg))
			if msg.Type == kind && predicate(msg) {
				return msg
			}
		}
	}
	open := func(userID uuid.UUID) (*websocket.Conn, PresencePayload) {
		t.Helper()
		socket, _, err := websocket.DefaultDialer.Dial(url, http.Header{"X-Test-User": []string{userID.String()}, "Cookie": []string{"bnn_access=" + userID.String()}})
		require.NoError(t, err)
		t.Cleanup(func() { _ = socket.Close() })
		snapshot := read(socket, EventNoteSnapshot, func(Message) bool { return true })
		require.Nil(t, snapshot.UserID)
		message := read(socket, EventPresence, func(Message) bool { return true })
		var presence PresencePayload
		require.NoError(t, json.Unmarshal(message.Payload, &presence))
		return socket, presence
	}
	ownerSocket, _ := open(owner)
	editorSocket, editorPresence := open(editor)
	viewerSocket, viewerPresence := open(viewer)
	extraEditor, extraPresence := open(editor)
	require.Len(t, viewerPresence.Participants, 3)
	assert.NotEqual(t, editorPresence.SelfConnectionID, extraPresence.SelfConnectionID)
	for _, p := range viewerPresence.Participants {
		require.Contains(t, []string{"owner", "editor", "viewer"}, p.Login)
	}
	api := gen.NewNotesClient(conn)
	current, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	request := &gen.UpdateNoteRequest{UserId: owner.String(), NoteId: id.String(), Title: "updated", ExpectedVersion: current.Version, Blocks: []*gen.BlockInput{{Id: ptr(first.String()), Content: []byte(`{"type":"text","text":"changed"}`)}, {Id: ptr(second.String()), Content: []byte(`{"type":"text","text":"second"}`)}}}
	saved, err := api.UpdateNote(ctx, request)
	require.NoError(t, err)
	require.Greater(t, saved.Version, current.Version)
	for _, socket := range []*websocket.Conn{ownerSocket, editorSocket, viewerSocket, extraEditor} {
		read(socket, EventNoteUpdated, func(msg Message) bool {
			var n noteSnapshotPayload
			return json.Unmarshal(msg.Payload, &n) == nil && n.Version == saved.Version && n.Title == "updated"
		})
	}
	_, err = api.UpdateNote(ctx, request)
	assert.Equal(t, codes.Aborted, status.Code(err))
	viewerRequest := &gen.UpdateNoteRequest{UserId: viewer.String(), NoteId: id.String(), Title: "denied", ExpectedVersion: saved.Version}
	_, err = api.UpdateNote(ctx, viewerRequest)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
	_, err = api.AddCollaborator(ctx, &gen.AddCollaboratorRequest{UserId: editor.String(), NoteId: id.String(), Login: "viewer", Role: "editor"})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
	cursor, _ := json.Marshal(CursorPayload{Version: saved.Version, Anchor: &CursorPosition{BlockID: first, Offset: 1}, Focus: &CursorPosition{BlockID: second, Offset: 2}, UserName: "forged", Color: "forged"})
	require.NoError(t, viewerSocket.WriteJSON(Message{Type: EventCursorMove, NoteID: uuid.NewV4(), UserID: &owner, Payload: cursor}))
	cursorEvent := read(ownerSocket, EventCursorMove, func(Message) bool { return true })
	require.NotNil(t, cursorEvent.UserID)
	assert.Equal(t, viewer, *cursorEvent.UserID)
	assert.Equal(t, viewerPresence.SelfConnectionID, *cursorEvent.ConnectionID)
	var realCursor CursorPayload
	require.NoError(t, json.Unmarshal(cursorEvent.Payload, &realCursor))
	assert.Equal(t, "viewer", realCursor.UserName)
	assert.NotEqual(t, "forged", realCursor.Color)
	badCursor, _ := json.Marshal(CursorPayload{Version: saved.Version, BlockID: ptr(uuid.NewV4()), Offset: 0})
	require.NoError(t, extraEditor.WriteJSON(Message{Type: EventCursorMove, Payload: badCursor}))
	for {
		_, _, err := extraEditor.ReadMessage()
		if err != nil {
			require.True(t, websocket.IsCloseError(err, 1008), "%v", err)
			break
		}
	}
	read(ownerSocket, EventUserLeft, func(msg Message) bool {
		return msg.ConnectionID != nil && *msg.ConnectionID == extraPresence.SelfConnectionID
	})
	_, err = pool.Exec(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE application_name=$1 AND pid<>pg_backend_pid()", id.String())
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "UPDATE tags SET name='renamed' WHERE id=$1", tagID)
	require.NoError(t, err)
	waitResync()
	read(ownerSocket, EventNoteUpdated, func(msg Message) bool {
		var n noteSnapshotPayload
		return json.Unmarshal(msg.Payload, &n) == nil && len(n.Tags) == 1 && n.Tags[0].Name == "renamed"
	})
	attachment := models.Attachment{ID: uuid.NewV4(), BlockID: first, Path: "test.png"}
	files := attachmentsrepo.NewRepo(pool)
	denied := attachment
	denied.ID = uuid.NewV4()
	denied.Path = "denied.png"
	require.ErrorIs(t, files.CreateAttachment(ctx, denied, viewer), models.ErrForbidden)
	require.NoError(t, files.CreateAttachment(ctx, attachment, owner))
	read(viewerSocket, EventNoteUpdated, func(msg Message) bool {
		var n noteSnapshotPayload
		return json.Unmarshal(msg.Payload, &n) == nil && len(n.Attachments) == 1 && n.Attachments[0].ID == attachment.ID
	})
	require.NoError(t, files.DeleteAttachment(ctx, attachment.ID, owner))
	read(viewerSocket, EventNoteUpdated, func(msg Message) bool {
		var n noteSnapshotPayload
		return json.Unmarshal(msg.Payload, &n) == nil && len(n.Attachments) == 0 && n.Version > saved.Version
	})
	beforeChild, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	child, err := api.CreateNote(ctx, &gen.CreateNoteRequest{UserId: owner.String(), Title: "child", ParentNoteId: ptr(id.String())})
	require.NoError(t, err)
	read(ownerSocket, EventNoteUpdated, func(msg Message) bool {
		var n noteSnapshotPayload
		return json.Unmarshal(msg.Payload, &n) == nil && n.Version > beforeChild.Version
	})
	_, err = api.GetNote(ctx, &gen.NoteRequest{UserId: viewer.String(), NoteId: child.Id})
	assert.Equal(t, codes.NotFound, status.Code(err))
	childSocket, _, err := websocket.DefaultDialer.Dial(strings.TrimSuffix(url, id.String())+child.Id, http.Header{"X-Test-User": []string{owner.String()}, "Cookie": []string{"bnn_access=" + owner.String()}})
	require.NoError(t, err)
	t.Cleanup(func() { _ = childSocket.Close() })
	read(childSocket, EventNoteSnapshot, func(Message) bool { return true })
	_, err = api.AddCollaborator(ctx, &gen.AddCollaboratorRequest{UserId: owner.String(), NoteId: id.String(), Login: "editor", Role: "viewer"})
	require.NoError(t, err)
	read(editorSocket, EventAccessChanged, func(msg Message) bool {
		var p AccessChangedPayload
		return json.Unmarshal(msg.Payload, &p) == nil && p.Role == "viewer"
	})
	read(ownerSocket, EventUserUpdated, func(msg Message) bool {
		var p Participant
		return json.Unmarshal(msg.Payload, &p) == nil && p.UserID == editor && p.Role == "viewer"
	})
	_, err = api.RemoveCollaborator(ctx, &gen.RemoveCollaboratorRequest{UserId: owner.String(), NoteId: id.String(), TargetUserId: editor.String()})
	require.NoError(t, err)
	read(editorSocket, EventAccessRevoked, func(Message) bool { return true })
	_, _, err = editorSocket.ReadMessage()
	require.True(t, websocket.IsCloseError(err, 1008), "%v", err)
	_, response, err := websocket.DefaultDialer.Dial(url, http.Header{"X-Test-User": []string{editor.String()}, "Cookie": []string{"bnn_access=" + editor.String()}})
	require.Error(t, err)
	require.NotNil(t, response)
	assert.Equal(t, 404, response.StatusCode)
	response.Body.Close()
	_, response, err = websocket.DefaultDialer.Dial(url, http.Header{"X-Test-User": []string{owner.String()}, "Cookie": []string{"bnn_access=" + owner.String()}, "Origin": []string{"https://evil.example"}})
	require.Error(t, err)
	require.NotNil(t, response)
	assert.Equal(t, 403, response.StatusCode)
	response.Body.Close()
	_, err = api.DeleteNote(ctx, &gen.NoteRequest{UserId: owner.String(), NoteId: id.String()})
	require.NoError(t, err)
	for _, socket := range []*websocket.Conn{ownerSocket, viewerSocket, childSocket} {
		read(socket, EventNoteDeleted, func(Message) bool { return true })
		_, _, err = socket.ReadMessage()
		require.True(t, websocket.IsCloseError(err, 1008), "%v", err)
	}
}

func ptr[T any](value T) *T { return &value }
