package realtime

import (
	"encoding/json"
	"sync"
	"time"
)

const (
	MaxConnsPerUser = 16
	SendBuffer      = 8
	pingInterval    = 25 * time.Second
	writeWait       = 10 * time.Second
)

type Conn struct {
	userID    string
	Send      chan Event
	closeOnce sync.Once
	closed    chan struct{}
}

func (c *Conn) close() {
	c.closeOnce.Do(func() {
		close(c.closed)
		// Do not close send: concurrent Publish may still select on it.
	})
}

type Hub struct {
	Mu    sync.Mutex
	Conns map[string]map[*Conn]struct{} // userID → set
}

func NewHub() *Hub {
	return &Hub{Conns: make(map[string]map[*Conn]struct{})}
}

func (h *Hub) Register(userID string) *Conn {
	c := &Conn{
		userID: userID,
		Send:   make(chan Event, SendBuffer),
		closed: make(chan struct{}),
	}

	h.Mu.Lock()
	defer h.Mu.Unlock()
	set := h.Conns[userID]
	if set == nil {
		set = make(map[*Conn]struct{})
		h.Conns[userID] = set
	}
	for len(set) >= MaxConnsPerUser {
		var oldest *Conn
		for existing := range set {
			oldest = existing
			break
		}
		if oldest == nil {
			break
		}
		delete(set, oldest)
		oldest.close()
	}
	set[c] = struct{}{}
	return c
}

func (h *Hub) Unregister(c *Conn) {
	if c == nil {
		return
	}
	h.Mu.Lock()
	set := h.Conns[c.userID]
	if set != nil {
		delete(set, c)
		if len(set) == 0 {
			delete(h.Conns, c.userID)
		}
	}
	h.Mu.Unlock()
	c.close()
}

func (h *Hub) Publish(userID string, ev Event) {
	if h == nil || userID == "" {
		return
	}
	h.Mu.Lock()
	set := h.Conns[userID]
	targets := make([]*Conn, 0, len(set))
	for c := range set {
		targets = append(targets, c)
	}
	h.Mu.Unlock()

	for _, c := range targets {
		select {
		case <-c.closed:
		case c.Send <- ev:
		default:
			h.drop(c)
		}
	}
}

func (h *Hub) PublishInvalidateHints(userID string, hintPaths, entities []string) {
	h.Publish(userID, NewInvalidate(hintPaths, entities))
}

func (h *Hub) drop(c *Conn) {
	h.Mu.Lock()
	set := h.Conns[c.userID]
	if set != nil {
		delete(set, c)
		if len(set) == 0 {
			delete(h.Conns, c.userID)
		}
	}
	h.Mu.Unlock()
	c.close()
}

func encodeEvent(ev Event) ([]byte, error) {
	return json.Marshal(ev)
}
