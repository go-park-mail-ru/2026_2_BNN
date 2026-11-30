package ws

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"sync"
	"time"

	"bnn/internal/models"
	"github.com/gorilla/websocket"
	uuid "github.com/satori/go.uuid"
)

const (
	pollInterval       = 5 * time.Second
	writeWait          = 5 * time.Second
	pongWait           = 60 * time.Second
	pingPeriod         = pongWait * 9 / 10
	maxMsgSize         = 16 * 1024
	accessCheckTimeout = 3 * time.Second
)

type Repo interface {
	GetNote(context.Context, uuid.UUID, uuid.UUID) (models.Note, error)
	GetNoteUpdatedAt(context.Context, uuid.UUID) (time.Time, error)
	CheckAccess(context.Context, uuid.UUID, uuid.UUID) (string, error)
}
type Hub struct {
	connect     sync.Map
	repo        Repo
	notePending sync.Map
	noteWake    chan struct{}
	presenceMu  sync.Mutex
	closed      bool
	pumps       sync.WaitGroup
}

func NewHub(repo Repo) *Hub { return &Hub{repo: repo, noteWake: make(chan struct{}, 1)} }

func (h *Hub) AddClient(userID, noteID uuid.UUID, role string, snapshot models.Note, conn *websocket.Conn, profile models.User, verifySession func(context.Context) error) {
	c := &Client{conn: conn, userID: userID, noteID: noteID, connectionID: uuid.NewV4(), profile: profile,
		verifySession: verifySession,
		role:          role, send: make(chan []byte, 32), done: make(chan struct{}), ending: make(chan struct{}), finish: make(chan closeRequest, 1)}
	c.setSnapshot(snapshot)
	snapshot.Role = role
	access, err := marshalEvent(EventAccessChanged, noteID, &c.userID, &c.connectionID, AccessChangedPayload{Role: role})
	if err != nil {
		c.shutdown()
		return
	}
	raw, err := marshalNoteMessage(EventNoteSnapshot, snapshot)
	if err != nil {
		c.shutdown()
		return
	}
	if !c.enqueue(access) || !c.enqueue(raw) {
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseMessageTooBig, "snapshot too large"), time.Now().Add(writeWait))
		c.shutdown()
		return
	}

	h.presenceMu.Lock()
	if h.closed {
		h.presenceMu.Unlock()
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseGoingAway, "server shutting down"), time.Now().Add(writeWait))
		c.shutdown()
		return
	}
	participants := []Participant{c.participant()}
	var peers []*Client
	total := 0
	h.connect.Range(func(key, _ any) bool {
		total++
		peer := key.(*Client)
		if peer.noteID == noteID && !peer.isClosed() {
			participants = append(participants, peer.participant())
			peers = append(peers, peer)
		}
		return true
	})
	if total >= 4096 || len(peers) >= 128 {
		h.presenceMu.Unlock()
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseTryAgainLater, "connection limit reached"), time.Now().Add(writeWait))
		c.shutdown()
		return
	}
	sort.Slice(participants, func(i, j int) bool {
		return participants[i].ConnectionID.String() < participants[j].ConnectionID.String()
	})
	presence, _ := marshalEvent(EventPresence, noteID, &c.userID, &c.connectionID, PresencePayload{SelfConnectionID: c.connectionID, Participants: participants})
	if !c.enqueue(presence) {
		h.presenceMu.Unlock()
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseMessageTooBig, "snapshot too large"), time.Now().Add(writeWait))
		c.shutdown()
		return
	}
	h.connect.Store(c, userID)
	joined, _ := marshalEvent(EventUserJoined, noteID, &c.userID, &c.connectionID, c.participant())
	var slow []*Client
	for _, peer := range peers {
		if !peer.enqueue(joined) {
			slow = append(slow, peer)
		}
	}
	h.pumps.Add(2)
	h.presenceMu.Unlock()
	go func() { defer h.pumps.Done(); c.writePump() }()
	go func() { defer h.pumps.Done(); c.readPump(h) }()
	for _, peer := range slow {
		h.disconnectClient(peer, websocket.CloseTryAgainLater, "client too slow")
	}
	h.RefreshNote(noteID)
}

func (h *Hub) removeClient(c *Client) {
	h.presenceMu.Lock()
	_, exists := h.connect.LoadAndDelete(c)
	if !exists {
		h.presenceMu.Unlock()
		return
	}
	raw, _ := marshalEvent(EventUserLeft, c.noteID, &c.userID, &c.connectionID, c.participant())
	var slow []*Client
	h.connect.Range(func(key, _ any) bool {
		peer := key.(*Client)
		if peer.noteID == c.noteID && !peer.enqueue(raw) {
			slow = append(slow, peer)
		}
		return true
	})
	h.presenceMu.Unlock()
	for _, peer := range slow {
		h.disconnectClient(peer, websocket.CloseTryAgainLater, "client too slow")
	}
}

func (h *Hub) disconnectClient(c *Client, code int, reason string) { h.endClient(c, "", code, reason) }
func (h *Hub) endClient(c *Client, event string, code int, reason string) {
	c.setRole("")
	h.removeClient(c)
	var raw []byte
	if event != "" {
		raw, _ = marshalEvent(event, c.noteID, &c.userID, &c.connectionID, struct{}{})
	}
	c.closeWithEvent(code, reason, raw)
}
func (h *Hub) sendToPeer(c *Client, raw []byte) bool {
	if c.enqueue(raw) {
		return true
	}
	if !c.isClosed() {
		h.disconnectClient(c, websocket.CloseTryAgainLater, "client too slow")
	}
	return false
}
func (h *Hub) broadcastCursor(sender *Client, raw []byte) {
	h.presenceMu.Lock()
	if _, exists := h.connect.Load(sender); !exists || sender.isClosed() || sender.getRole() == "" {
		h.presenceMu.Unlock()
		return
	}
	var slow []*Client
	h.connect.Range(func(key, _ any) bool {
		peer := key.(*Client)
		if peer != sender && peer.noteID == sender.noteID {
			if !peer.enqueue(raw) {
				slow = append(slow, peer)
			}
		}
		return true
	})
	h.presenceMu.Unlock()
	for _, peer := range slow {
		h.disconnectClient(peer, websocket.CloseTryAgainLater, "client too slow")
	}
}
func (h *Hub) closeNoteClients(noteID uuid.UUID) {
	h.connect.Range(func(key, _ any) bool {
		c := key.(*Client)
		if c.noteID == noteID {
			h.endClient(c, EventNoteDeleted, websocket.ClosePolicyViolation, "note deleted")
		}
		return true
	})
}
func (h *Hub) refreshClientAccess(ctx context.Context, c *Client) {
	sessionCtx, stopSession := context.WithTimeout(ctx, accessCheckTimeout)
	err := c.verifySession(sessionCtx)
	stopSession()
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		if errors.Is(err, models.ErrInvalidToken) || errors.Is(err, models.ErrInvalidCredentials) {
			h.endClient(c, EventSessionExpired, 4401, "session expired")
		} else {
			h.disconnectClient(c, websocket.CloseTryAgainLater, "session check unavailable")
		}
		return
	}
	checkCtx, cancel := context.WithTimeout(ctx, accessCheckTimeout)
	role, err := h.repo.CheckAccess(checkCtx, c.userID, c.noteID)
	cancel()
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		if errors.Is(err, models.ErrForbidden) || errors.Is(err, models.ErrNoteNotFound) {
			h.endClient(c, EventAccessRevoked, websocket.ClosePolicyViolation, "access revoked")
		} else {
			slog.WarnContext(ctx, "WS: access check unavailable", "error", err)
			h.disconnectClient(c, websocket.CloseTryAgainLater, "access check unavailable")
		}
		return
	}
	if role != "owner" && role != "editor" && role != "viewer" {
		h.disconnectClient(c, websocket.CloseInternalServerErr, "invalid access role")
		return
	}
	h.updateClientRole(c, role)
}

func (h *Hub) updateClientRole(c *Client, role string) bool {
	if c.isClosed() {
		return false
	}
	h.presenceMu.Lock()
	if _, exists := h.connect.Load(c); !exists {
		h.presenceMu.Unlock()
		return false
	}
	if c.getRole() == role {
		h.presenceMu.Unlock()
		return true
	}
	c.setRole(role)
	access, _ := marshalEvent(EventAccessChanged, c.noteID, &c.userID, &c.connectionID, AccessChangedPayload{Role: role})
	slow := make(map[*Client]struct{})
	if !c.enqueue(access) {
		slow[c] = struct{}{}
	}
	updated, _ := marshalEvent(EventUserUpdated, c.noteID, &c.userID, &c.connectionID, c.participant())
	h.connect.Range(func(key, _ any) bool {
		peer := key.(*Client)
		if peer.noteID == c.noteID && !peer.enqueue(updated) {
			slow[peer] = struct{}{}
		}
		return true
	})
	h.presenceMu.Unlock()
	for peer := range slow {
		h.disconnectClient(peer, websocket.CloseTryAgainLater, "client too slow")
	}
	return !c.isClosed()
}

func (h *Hub) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	defer h.shutdown()
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.noteWake:
			h.processNoteChanges(ctx)
		case <-ticker.C:
			groups := make(map[uuid.UUID][]*Client)
			h.connect.Range(func(key, _ any) bool { c := key.(*Client); groups[c.noteID] = append(groups[c.noteID], c); return true })
			for id, clients := range groups {
				if ctx.Err() != nil {
					return
				}
				h.pollNote(ctx, id, clients, false)
			}
		}
	}
}
func (h *Hub) shutdown() {
	h.presenceMu.Lock()
	h.closed = true
	var clients []*Client
	h.connect.Range(func(key, _ any) bool {
		c := key.(*Client)
		clients = append(clients, c)
		h.connect.Delete(c)
		return true
	})
	h.presenceMu.Unlock()
	for _, c := range clients {
		c.closeWithEvent(websocket.CloseGoingAway, "server shutting down", nil)
	}
	done := make(chan struct{})
	go func() { h.pumps.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(writeWait):
		for _, c := range clients {
			c.shutdown()
		}
		<-done
	}
}
func (h *Hub) pollNote(ctx context.Context, noteID uuid.UUID, clients []*Client, force bool) {
	if len(clients) == 0 || ctx.Err() != nil {
		return
	}
	readCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	updatedAt, err := h.repo.GetNoteUpdatedAt(readCtx, noteID)
	cancel()
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		if errors.Is(err, models.ErrNoteNotFound) {
			h.closeNoteClients(noteID)
			return
		}
		slog.WarnContext(ctx, "WS: note check unavailable", "error", err)
		for _, c := range clients {
			h.disconnectClient(c, websocket.CloseTryAgainLater, "note temporarily unavailable")
		}
		return
	}
	var shared *models.Note
	for _, c := range clients {
		if ctx.Err() != nil {
			return
		}
		if c.isClosed() {
			continue
		}
		h.refreshClientAccess(ctx, c)
		if c.isClosed() || ctx.Err() != nil {
			continue
		}
		if !force && !updatedAt.After(c.lastSentUpdate) {
			continue
		}
		var note models.Note
		var err error
		if shared != nil {
			note = *shared
			note.Role = c.getRole()
		} else {
			readCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			note, err = h.repo.GetNote(readCtx, c.userID, noteID)
			cancel()
		}
		if ctx.Err() != nil {
			return
		}
		if err == nil && shared == nil {
			shared = &note
		}
		if err != nil {
			if errors.Is(err, models.ErrForbidden) || errors.Is(err, models.ErrNoteNotFound) {
				checkCtx, stop := context.WithTimeout(ctx, accessCheckTimeout)
				_, existsErr := h.repo.GetNoteUpdatedAt(checkCtx, noteID)
				stop()
				if errors.Is(existsErr, models.ErrNoteNotFound) {
					h.closeNoteClients(noteID)
					return
				}
				if existsErr != nil {
					h.disconnectClient(c, websocket.CloseTryAgainLater, "note temporarily unavailable")
				} else {
					h.endClient(c, EventAccessRevoked, websocket.ClosePolicyViolation, "access revoked")
				}
			} else {
				h.disconnectClient(c, websocket.CloseTryAgainLater, "note temporarily unavailable")
			}
			continue
		}
		if note.Version > 0 && note.Version <= c.getVersion() {
			continue
		}
		if note.Version == 0 && !force && !note.UpdatedAt.After(c.lastSentUpdate) {
			continue
		}
		if note.Role != "" && !h.updateClientRole(c, note.Role) {
			continue
		}
		if note.Role == "" {
			note.Role = c.getRole()
		}
		raw, err := marshalNoteMessage(EventNoteUpdated, note)
		if err != nil {
			h.disconnectClient(c, websocket.CloseInternalServerErr, "invalid note snapshot")
			continue
		}
		if h.sendToPeer(c, raw) {
			c.setSnapshot(note)
		}
	}
}
func (h *Hub) RefreshNote(noteID uuid.UUID) {
	active := false
	h.connect.Range(func(key, _ any) bool {
		if key.(*Client).noteID == noteID {
			active = true
			return false
		}
		return true
	})
	if !active {
		return
	}
	h.notePending.Store(noteID, struct{}{})
	h.wakeNoteRefresh()
}
func (h *Hub) RefreshAllNotes() {
	h.connect.Range(func(key, _ any) bool { h.notePending.Store(key.(*Client).noteID, struct{}{}); return true })
	h.wakeNoteRefresh()
}
func (h *Hub) wakeNoteRefresh() {
	select {
	case h.noteWake <- struct{}{}:
	default:
	}
}
func (h *Hub) processNoteChanges(ctx context.Context) {
	h.notePending.Range(func(key, _ any) bool {
		if ctx.Err() != nil {
			return false
		}
		id := key.(uuid.UUID)
		h.notePending.Delete(id)
		var clients []*Client
		h.connect.Range(func(key, _ any) bool {
			c := key.(*Client)
			if c.noteID == id {
				clients = append(clients, c)
			}
			return true
		})
		h.pollNote(ctx, id, clients, true)
		return true
	})
}
