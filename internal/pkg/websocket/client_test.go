package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fixedNotes struct{ note models.Note }

func (r fixedNotes) GetNote(context.Context, uuid.UUID, uuid.UUID) (models.Note, error) {
	return r.note, nil
}
func (r fixedNotes) GetNoteUpdatedAt(context.Context, uuid.UUID) (time.Time, error) {
	return r.note.UpdatedAt, nil
}
func (r fixedNotes) CheckAccess(context.Context, uuid.UUID, uuid.UUID) (string, error) {
	return "owner", nil
}

type expiringProfiles struct{ expired atomic.Bool }

func (p *expiringProfiles) Authenticate(_ context.Context, token string) (uuid.UUID, error) {
	if p.expired.Load() {
		return uuid.Nil, models.ErrInvalidToken
	}
	return uuid.FromString(token)
}
func (p *expiringProfiles) GetUser(_ context.Context, id uuid.UUID) (models.User, error) {
	return models.User{ID: id, Login: "server-user"}, nil
}

func clientFixture(t *testing.T) (*Hub, *websocket.Conn, *expiringProfiles, context.CancelFunc, <-chan struct{}) {
	t.Helper()
	id, userID := uuid.NewV4(), uuid.NewV4()
	repo := fixedNotes{note: models.Note{ID: id, CreatedBy: userID, Version: 1, UpdatedAt: time.Now()}}
	hub := NewHub(repo)
	profiles := &expiringProfiles{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); hub.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(6 * time.Second):
			t.Error("hub did not stop")
		}
	})
	handler := NewHandler(hub, "", repo, profiles)
	router := mux.NewRouter()
	router.HandleFunc("/ws/{noteID}", func(w http.ResponseWriter, r *http.Request) {
		handler.ServeNoteWS(w, r.WithContext(ctxutil.WithUserID(r.Context(), userID)))
	})
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	socket, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws/"+id.String(), http.Header{"Cookie": []string{"bnn_access=" + userID.String()}})
	require.NoError(t, err)
	t.Cleanup(func() { _ = socket.Close() })
	require.NoError(t, socket.SetReadDeadline(time.Now().Add(3*time.Second)))
	for {
		var event Message
		require.NoError(t, socket.ReadJSON(&event))
		if event.Type == EventNoteSnapshot {
			break
		}
	}
	return hub, socket, profiles, cancel, done
}
func TestExpiredSessionClosesLiveSocket(t *testing.T) {
	hub, socket, profiles, _, _ := clientFixture(t)
	profiles.expired.Store(true)
	hub.RefreshAllNotes()
	for {
		var event Message
		require.NoError(t, socket.ReadJSON(&event))
		if event.Type == EventSessionExpired {
			break
		}
	}
	_, _, err := socket.ReadMessage()
	require.True(t, websocket.IsCloseError(err, 4401), "%v", err)
}
func TestShutdownClosesLiveSocket(t *testing.T) {
	_, socket, _, cancel, done := clientFixture(t)
	cancel()
	for {
		_, _, err := socket.ReadMessage()
		if err != nil {
			require.True(t, websocket.IsCloseError(err, 1001), "%v", err)
			break
		}
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("shutdown leaked a pump")
	}
}
func TestMalformedFramesAreRejected(t *testing.T) {
	for _, test := range []struct {
		name string
		kind int
		raw  []byte
		code int
	}{
		{"invalid JSON", websocket.TextMessage, []byte("{"), 1007},
		{"binary", websocket.BinaryMessage, []byte("binary"), 1003},
		{"invalid position", websocket.TextMessage, []byte(`{"type":"cursor_move","payload":{"offset":-1}}`), 1008},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, socket, _, _, _ := clientFixture(t)
			require.NoError(t, socket.WriteMessage(test.kind, test.raw))
			for {
				_, _, err := socket.ReadMessage()
				if err != nil {
					require.True(t, websocket.IsCloseError(err, test.code), "%v", err)
					break
				}
			}
		})
	}
}
func TestCursorVersionsAndBlockBoundaries(t *testing.T) {
	first, second, foreign := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	c := &Client{version: 4, blocks: map[uuid.UUID]struct{}{first: {}, second: {}}}
	for _, test := range []struct {
		name         string
		payload      string
		valid, stale bool
	}{
		{"cross block", `{"version":4,"anchor":{"block_id":"` + first.String() + `","offset":0},"focus":{"block_id":"` + second.String() + `","offset":3}}`, true, false},
		{"foreign block", `{"version":4,"block_id":"` + foreign.String() + `","offset":0}`, false, false},
		{"negative", `{"version":4,"block_id":"` + first.String() + `","offset":-1}`, false, false},
		{"half selection", `{"version":4,"anchor":{"block_id":"` + first.String() + `","offset":0}}`, false, false},
		{"stale", `{"version":3,"block_id":"` + first.String() + `","offset":0}`, true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var cursor CursorPayload
			require.NoError(t, json.Unmarshal([]byte(test.payload), &cursor))
			valid, stale := c.validateCursor(&cursor)
			assert.Equal(t, test.valid, valid)
			assert.Equal(t, test.stale, stale)
		})
	}
}
