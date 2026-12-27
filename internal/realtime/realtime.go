// Package realtime holds the process-local WebSocket hub. The deployment is a
// single backend instance, so connection state stays in memory; multi-instance
// deployments would need a Redis fan-out instead.
package realtime

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/gofiber/contrib/v3/websocket"
	"github.com/gofiber/fiber/v3/log"

	"tarot/internal/db"
)

// Server behaviour constants.
const (
	KickCloseCode   = 4001
	NormalClose     = websocket.CloseNormalClosure
	sendQueueSize   = 64
	pingPeriod      = 20 * time.Second
	readTimeout     = 60 * time.Second
	maxReadBytes    = 64 * 1024
	maxConnsPerUser = 8
	typingThrottle  = time.Second
)

// Envelope is the JSON shape of every server event.
type Envelope struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// inbound is the client-to-server message shape.
type inbound struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

type typingData struct {
	ConversationID uint `json:"conversationId"`
}

type closeSignal struct {
	code   int
	reason string
}

type client struct {
	hub       *Hub
	userID    uint
	conn      *websocket.Conn
	send      chan []byte
	stop      chan closeSignal
	done      chan struct{}
	closeOnce sync.Once
}

type Hub struct {
	mu       sync.RWMutex
	clients  map[uint]map[*client]struct{}
	typingMu sync.Mutex
	typingAt map[uint]time.Time
}

// NewHub builds an empty hub.
func NewHub() *Hub {
	return &Hub{clients: map[uint]map[*client]struct{}{}}
}

// Default is the process-wide hub.
var Default = NewHub()

// Publish sends an event to every connection of the listed users.
func Publish(userIDs []uint, event string, data any) {
	Default.Publish(userIDs, event, data)
}

// Kick closes every connection of the user with code 4001.
func Kick(userID uint) {
	Default.Kick(userID)
}

// Serve registers an upgraded connection and blocks until it closes.
func Serve(conn *websocket.Conn, userID uint) {
	Default.Serve(conn, userID)
}

// add registers c unless the user already holds the maximum number of
// connections. The check and insertion share one lock so concurrent upgrades
// cannot exceed the cap.
func (h *Hub) add(c *client) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.clients[c.userID]
	if len(set) >= maxConnsPerUser {
		return false
	}
	if set == nil {
		set = map[*client]struct{}{}
		h.clients[c.userID] = set
	}
	set[c] = struct{}{}
	return true
}

func (h *Hub) remove(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if set := h.clients[c.userID]; set != nil {
		delete(set, c)
		if len(set) == 0 {
			delete(h.clients, c.userID)
		}
	}
}

// Publish serializes the event once and queues it to each target connection. A
// connection whose queue is full is deemed slow and closed.
func (h *Hub) Publish(userIDs []uint, event string, data any) {
	b, err := json.Marshal(Envelope{Type: event, Data: data})
	if err != nil {
		log.Warn("marshal realtime event: ", err)
		return
	}
	seen := make(map[uint]struct{}, len(userIDs))
	h.mu.RLock()
	var targets []*client
	for _, uid := range userIDs {
		if _, ok := seen[uid]; ok {
			continue
		}
		seen[uid] = struct{}{}
		for c := range h.clients[uid] {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()
	for _, c := range targets {
		select {
		case c.send <- b:
		default:
			c.closeWithCode(websocket.ClosePolicyViolation, "slow consumer")
		}
	}
}

// Kick closes every connection of the user with code 4001 so the client knows
// not to reconnect.
func (h *Hub) Kick(userID uint) {
	h.mu.RLock()
	var targets []*client
	for c := range h.clients[userID] {
		targets = append(targets, c)
	}
	h.mu.RUnlock()
	for _, c := range targets {
		c.closeWithCode(KickCloseCode, "kicked")
	}
}

// Serve runs the reader in the calling goroutine and a single writer goroutine.
func (h *Hub) Serve(conn *websocket.Conn, userID uint) {
	c := &client{
		hub:    h,
		userID: userID,
		conn:   conn,
		send:   make(chan []byte, sendQueueSize),
		stop:   make(chan closeSignal, 1),
		done:   make(chan struct{}),
	}
	if !h.add(c) {
		if err := conn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "too many connections"),
			time.Now().Add(2*time.Second),
		); err != nil {
			log.Warn("ws close frame: ", err)
		}
		if err := conn.Close(); err != nil {
			log.Warn("ws close: ", err)
		}
		return
	}
	go c.writePump()
	c.readLoop()
	h.remove(c)
	c.closeWithCode(NormalClose, "")
	<-c.done
}

// closeWithCode schedules the close frame on the writer goroutine. Only the
// writer may touch the connection, so the signal is queued instead of writing
// here.
func (c *client) closeWithCode(code int, reason string) {
	c.closeOnce.Do(func() {
		select {
		case c.stop <- closeSignal{code: code, reason: reason}:
		default:
		}
	})
}

// shutdown writes the close frame, closes the connection, and releases Serve.
// It runs only on the writer goroutine.
func (c *client) shutdown(sig closeSignal) {
	if err := c.conn.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(sig.code, sig.reason),
		time.Now().Add(2*time.Second),
	); err != nil {
		log.Warn("ws close frame: ", err)
	}
	if err := c.conn.Close(); err != nil {
		log.Warn("ws close: ", err)
	}
	close(c.done)
}

func (c *client) readLoop() {
	c.conn.SetReadLimit(maxReadBytes)
	if err := c.conn.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
		log.Warn("ws set read deadline: ", err)
	}
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(readTimeout))
	})
	for {
		mt, msg, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		if err := c.conn.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
			return
		}
		if mt != websocket.TextMessage {
			continue
		}
		var in inbound
		if err := json.Unmarshal(msg, &in); err != nil {
			continue
		}
		if in.Type != "typing" {
			continue
		}
		c.handleTyping(in.Data)
	}
}

// handleTyping validates conversation membership and forwards the indicator to
// every other member currently online.
func (c *client) handleTyping(raw json.RawMessage) {
	var d typingData
	if err := json.Unmarshal(raw, &d); err != nil || d.ConversationID == 0 {
		return
	}
	// Throttle per user across all of their connections before any DB lookup.
	now := time.Now()
	c.hub.typingMu.Lock()
	if c.hub.typingAt == nil {
		c.hub.typingAt = map[uint]time.Time{}
	}
	last := c.hub.typingAt[c.userID]
	if !last.IsZero() && now.Sub(last) < typingThrottle {
		c.hub.typingMu.Unlock()
		return
	}
	c.hub.typingAt[c.userID] = now
	c.hub.typingMu.Unlock()
	if !isMember(d.ConversationID, c.userID) {
		return
	}
	var ids []uint
	if err := db.Tx.Model(&db.ConversationMember{}).
		Where("conversation_id = ? AND user_id <> ?", d.ConversationID, c.userID).
		Pluck("user_id", &ids).Error; err != nil {
		log.Warn("typing lookup members: ", err)
		return
	}
	if len(ids) == 0 {
		return
	}
	c.hub.Publish(ids, "typing", map[string]any{
		"conversationId": d.ConversationID,
		"userId":         c.userID,
	})
}

func (c *client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	for {
		select {
		case sig := <-c.stop:
			c.shutdown(sig)
			return
		case msg := <-c.send:
			if err := c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
				c.closeWithCode(NormalClose, "")
				c.shutdown(<-c.stop)
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				c.closeWithCode(NormalClose, "")
				c.shutdown(<-c.stop)
				return
			}
		case <-ticker.C:
			if err := c.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
				c.closeWithCode(NormalClose, "")
				c.shutdown(<-c.stop)
				return
			}
		}
	}
}
