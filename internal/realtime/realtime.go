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
	KickCloseCode = 4001
	NormalClose   = websocket.CloseNormalClosure
	sendQueueSize = 64
	pingPeriod    = 20 * time.Second
	readTimeout   = 60 * time.Second
	maxReadBytes  = 64 * 1024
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

type client struct {
	hub       *Hub
	userID    uint
	conn      *websocket.Conn
	send      chan []byte
	done      chan struct{}
	closeOnce sync.Once
}

type Hub struct {
	mu      sync.RWMutex
	clients map[uint]map[*client]struct{}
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

func (h *Hub) add(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.clients[c.userID]
	if set == nil {
		set = map[*client]struct{}{}
		h.clients[c.userID] = set
	}
	set[c] = struct{}{}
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
		done:   make(chan struct{}),
	}
	h.add(c)
	go c.writePump()
	c.readLoop()
	h.remove(c)
	c.closeWithCode(NormalClose, "")
}

func (c *client) closeWithCode(code int, reason string) {
	c.closeOnce.Do(func() {
		if err := c.conn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(code, reason),
			time.Now().Add(2*time.Second),
		); err != nil {
			log.Warn("ws close frame: ", err)
		}
		if err := c.conn.Close(); err != nil {
			log.Warn("ws close: ", err)
		}
		close(c.done)
	})
}

func (c *client) readLoop() {
	c.conn.SetReadLimit(maxReadBytes)
	if err := c.conn.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
		log.Warn("ws set read deadline: ", err)
	}
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(readTimeout))
	})
	var lastTyping time.Time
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
		now := time.Now()
		if now.Sub(lastTyping) < time.Second {
			continue
		}
		lastTyping = now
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
		case <-c.done:
			return
		case msg := <-c.send:
			if err := c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
				c.closeWithCode(NormalClose, "")
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				c.closeWithCode(NormalClose, "")
				return
			}
		case <-ticker.C:
			if err := c.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
				c.closeWithCode(NormalClose, "")
				return
			}
		}
	}
}
