package backup

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
)

const (
	restorePingInterval = 25 * time.Second
	restoreWriteWait    = 10 * time.Second
)

type restoreEvent struct {
	V          int     `json:"v"`
	Type       string  `json:"type"`
	At         string  `json:"at,omitempty"`
	JobID      string  `json:"job_id,omitempty"`
	Status     string  `json:"status,omitempty"`
	Source     string  `json:"source,omitempty"`
	Configured *bool   `json:"configured,omitempty"`
	Error      *string `json:"error_message,omitempty"`
}

type restoreConn struct {
	send      chan restoreEvent
	closeOnce sync.Once
	closed    chan struct{}
}

func (c *restoreConn) close() {
	c.closeOnce.Do(func() {
		close(c.closed)
	})
}

// RestoreHub broadcasts restore job events. The channel is unauthenticated so
// setup and a reload during pg_restore (when the DB is closed) can still follow.
type RestoreHub struct {
	mu    sync.Mutex
	conns map[*restoreConn]struct{}
}

func NewRestoreHub() *RestoreHub {
	return &RestoreHub{conns: make(map[*restoreConn]struct{})}
}

func (h *RestoreHub) Broadcast(job RestoreJob) {
	if h == nil {
		return
	}
	ev := restoreEventFromJob(job)
	h.mu.Lock()
	targets := make([]*restoreConn, 0, len(h.conns))
	for c := range h.conns {
		targets = append(targets, c)
	}
	h.mu.Unlock()
	for _, c := range targets {
		select {
		case <-c.closed:
		case c.send <- ev:
		default:
			h.drop(c)
		}
	}
}

func (h *RestoreHub) ServeHTTP(w http.ResponseWriter, r *http.Request, snapshot *RestoreJob) {
	if h == nil {
		app_error.WriteUnavailable(w, r, errRestoreHubNil)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: []string{},
	})
	if err != nil {
		return
	}
	conn.SetReadLimit(4096)

	c := h.register()
	defer h.unregister(c)

	ctx := r.Context()
	writeCtx, cancelWrite := context.WithTimeout(ctx, restoreWriteWait)
	_ = writeRestoreJSON(writeCtx, conn, restoreEvent{
		V:    1,
		Type: "hello",
		At:   time.Now().UTC().Format(time.RFC3339),
	})
	cancelWrite()
	if snapshot != nil {
		writeCtx, cancelWrite = context.WithTimeout(ctx, restoreWriteWait)
		_ = writeRestoreJSON(writeCtx, conn, restoreEventFromJob(*snapshot))
		cancelWrite()
	}

	pingTicker := time.NewTicker(restorePingInterval)
	defer pingTicker.Stop()

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		for {
			_, _, err := conn.Read(ctx)
			if err != nil {
				return
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			_ = conn.Close(websocket.StatusNormalClosure, "")
			return
		case <-readDone:
			_ = conn.Close(websocket.StatusNormalClosure, "")
			return
		case <-c.closed:
			_ = conn.Close(websocket.StatusGoingAway, "dropped")
			return
		case <-pingTicker.C:
			wctx, cancel := context.WithTimeout(ctx, restoreWriteWait)
			err := writeRestoreJSON(wctx, conn, restoreEvent{
				V:    1,
				Type: "ping",
				At:   time.Now().UTC().Format(time.RFC3339),
			})
			cancel()
			if err != nil {
				_ = conn.Close(websocket.StatusGoingAway, "ping failed")
				return
			}
		case ev := <-c.send:
			wctx, cancel := context.WithTimeout(ctx, restoreWriteWait)
			err := writeRestoreJSON(wctx, conn, ev)
			cancel()
			if err != nil {
				_ = conn.Close(websocket.StatusGoingAway, "write failed")
				return
			}
		}
	}
}

func (h *RestoreHub) register() *restoreConn {
	c := &restoreConn{
		send:   make(chan restoreEvent, 8),
		closed: make(chan struct{}),
	}
	h.mu.Lock()
	h.conns[c] = struct{}{}
	h.mu.Unlock()
	return c
}

func (h *RestoreHub) unregister(c *restoreConn) {
	if c == nil {
		return
	}
	h.drop(c)
}

func (h *RestoreHub) drop(c *restoreConn) {
	h.mu.Lock()
	delete(h.conns, c)
	h.mu.Unlock()
	c.close()
}

func restoreEventFromJob(job RestoreJob) restoreEvent {
	ev := restoreEvent{
		V:          1,
		At:         time.Now().UTC().Format(time.RFC3339),
		JobID:      job.ID,
		Status:     string(job.Status),
		Source:     job.Source,
		Configured: job.Configured,
		Error:      job.Error,
	}
	switch job.Status {
	case JobDone:
		ev.Type = "restore.done"
	case JobFailed:
		ev.Type = "restore.failed"
	default:
		ev.Type = "restore.progress"
	}
	return ev
}

func writeRestoreJSON(ctx context.Context, conn *websocket.Conn, ev restoreEvent) error {
	payload, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, payload)
}

var errRestoreHubNil = errString("restore hub is nil")

type errString string

func (e errString) Error() string { return string(e) }
