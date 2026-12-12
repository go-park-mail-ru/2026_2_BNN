package ws

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"bnn/internal/models"

	"github.com/gorilla/websocket"
	uuid "github.com/satori/go.uuid"
)

type closeRequest struct {
	code   int
	reason string
	event  []byte
}
type Client struct {
	queuedBytes                  atomic.Int64
	conn                         *websocket.Conn
	userID, noteID, connectionID uuid.UUID
	profile                      models.User
	verifySession                func(context.Context) error
	cursor                       *CursorPayload
	stateMu                      sync.RWMutex
	role                         string
	version                      int64
	blocks                       map[uuid.UUID]struct{}
	lastSentUpdate               time.Time // Written only by Run after the client is registered.
	send                         chan []byte
	done                         chan struct{}
	ending                       chan struct{}
	finish                       chan closeRequest
	closeOnce, finishOnce        sync.Once
}

func (c *Client) getRole() string     { c.stateMu.RLock(); defer c.stateMu.RUnlock(); return c.role }
func (c *Client) setRole(role string) { c.stateMu.Lock(); c.role = role; c.stateMu.Unlock() }
func (c *Client) getVersion() int64   { c.stateMu.RLock(); defer c.stateMu.RUnlock(); return c.version }
func (c *Client) setSnapshot(note models.Note) {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	if note.Version != c.version {
		c.cursor = nil
	}
	c.version = note.Version
	c.blocks = make(map[uuid.UUID]struct{}, len(note.Blocks))
	for _, b := range note.Blocks {
		c.blocks[b.ID] = struct{}{}
	}
	c.lastSentUpdate = note.UpdatedAt
}
func (c *Client) isEnding() bool {
	select {
	case <-c.ending:
		return true
	default:
		return false
	}
}
func (c *Client) isClosed() bool {
	if c.isEnding() {
		return true
	}
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}
func (c *Client) shutdown() { c.closeOnce.Do(func() { close(c.done); _ = c.conn.Close() }) }
func (c *Client) closeWithEvent(code int, reason string, event []byte) {
	c.finishOnce.Do(func() { c.finish <- closeRequest{code: code, reason: reason, event: event}; close(c.ending) })
}
func (c *Client) enqueue(raw []byte) bool {
	if c.isClosed() {
		return false
	}
	for {
		queued := c.queuedBytes.Load()
		if queued+int64(len(raw)) > 32<<20 {
			return false
		}
		if c.queuedBytes.CompareAndSwap(queued, queued+int64(len(raw))) {
			break
		}
	}
	select {
	case <-c.done:
		c.queuedBytes.Add(-int64(len(raw)))
		return false
	case <-c.ending:
		c.queuedBytes.Add(-int64(len(raw)))
		return false
	case c.send <- raw:
		return true
	default:
		c.queuedBytes.Add(-int64(len(raw)))
		return false
	}
}
func (c *Client) participant() Participant {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	var avatar *string
	if c.profile.Avatar != "" {
		value := c.profile.Avatar
		avatar = &value
	}
	colors := []string{"#2563EB", "#DB2777", "#059669", "#D97706", "#7C3AED", "#0891B2"}
	return Participant{ConnectionID: c.connectionID, UserID: c.userID, Login: c.profile.Login, AvatarURL: avatar, Role: c.role, Color: colors[int(c.userID[0])%len(colors)], Cursor: c.cursor}
}
func (c *Client) writeFrame(kind int, raw []byte) error {
	if err := c.conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
		return err
	}
	return c.conn.WriteMessage(kind, raw)
}
func (c *Client) writeClose(request closeRequest) {
	if len(request.event) > 0 {
		if err := c.writeFrame(websocket.TextMessage, request.event); err != nil {
			return
		}
	}
	_ = c.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(request.code, request.reason), time.Now().Add(writeWait))
}
func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	defer c.shutdown()
	for {
		select {
		case request := <-c.finish:
			c.writeClose(request)
			return
		default:
		}
		select {
		case <-c.done:
			return
		case request := <-c.finish:
			c.writeClose(request)
			return
		case raw := <-c.send:
			if c.isEnding() {
				c.writeClose(<-c.finish)
				return
			}
			err := c.writeFrame(websocket.TextMessage, raw)
			c.queuedBytes.Add(-int64(len(raw)))
			if err != nil {
				return
			}
		case <-ticker.C:
			if c.isEnding() {
				c.writeClose(<-c.finish)
				return
			}
			if err := c.writeFrame(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
func (c *Client) readPump(h *Hub) {
	defer func() {
		h.removeClient(c)
		if !c.isEnding() {
			c.shutdown()
		}
	}()
	c.conn.SetReadLimit(maxMsgSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error { return c.conn.SetReadDeadline(time.Now().Add(pongWait)) })
	tokens, last := float64(60), time.Now()
	for {
		kind, raw, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		if c.isClosed() {
			return
		}
		if kind != websocket.TextMessage {
			h.disconnectClient(c, websocket.CloseUnsupportedData, "text messages required")
			return
		}
		now := time.Now()
		tokens += now.Sub(last).Seconds() * 30
		last = now
		if tokens > 60 {
			tokens = 60
		}
		if tokens < 1 {
			h.disconnectClient(c, websocket.ClosePolicyViolation, "cursor rate exceeded")
			return
		}
		tokens--
		var incoming Message
		if json.Unmarshal(raw, &incoming) != nil {
			h.disconnectClient(c, websocket.CloseInvalidFramePayloadData, "invalid JSON")
			return
		}
		if incoming.Type != EventCursorMove {
			continue
		}
		if c.getRole() == "" {
			continue
		}
		var cursor CursorPayload
		if len(incoming.Payload) == 0 || string(incoming.Payload) == "null" || json.Unmarshal(incoming.Payload, &cursor) != nil {
			h.disconnectClient(c, websocket.CloseInvalidFramePayloadData, "invalid cursor")
			return
		}
		valid, stale := c.validateCursor(&cursor)
		if stale {
			continue
		}
		if !valid {
			h.disconnectClient(c, websocket.ClosePolicyViolation, "invalid cursor position")
			return
		}
		participant := c.participant()
		cursor.UserName = participant.Login
		cursor.Color = participant.Color
		c.stateMu.Lock()
		if cursor.Version != c.version {
			c.stateMu.Unlock()
			continue
		}
		c.cursor = &cursor
		c.stateMu.Unlock()
		message, err := marshalEvent(EventCursorMove, c.noteID, &c.userID, &c.connectionID, cursor)
		if err != nil {
			continue
		}
		h.broadcastCursor(c, message)
	}
}
func (c *Client) validateCursor(cursor *CursorPayload) (bool, bool) {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	if cursor.Version != 0 && cursor.Version != c.version {
		return true, true
	}
	cursor.Version = c.version
	validPosition := func(id uuid.UUID, offset int) bool {
		_, ok := c.blocks[id]
		return ok && id != uuid.Nil && offset >= 0 && offset <= 1000000
	}
	if cursor.BlockID != nil && !validPosition(*cursor.BlockID, cursor.Offset) {
		return false, false
	}
	if cursor.Offset < 0 || cursor.Offset > 1000000 {
		return false, false
	}
	if cursor.Selection != nil && (cursor.BlockID == nil || cursor.Selection.Start < 0 || cursor.Selection.End < cursor.Selection.Start || cursor.Selection.End > 1000000) {
		return false, false
	}
	if (cursor.Anchor == nil) != (cursor.Focus == nil) {
		return false, false
	}
	if cursor.Anchor != nil && (!validPosition(cursor.Anchor.BlockID, cursor.Anchor.Offset) || !validPosition(cursor.Focus.BlockID, cursor.Focus.Offset)) {
		return false, false
	}
	return true, false
}
