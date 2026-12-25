package realtime

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
)

type Handler struct {
	Hub *Hub
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.Hub == nil {
		app_error.WriteUnavailable(w, r, errors.New("realtime hub is nil"))
		return
	}
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// Empty OriginPatterns allow the request host.
		OriginPatterns: []string{},
	})
	if err != nil {
		return
	}
	conn.SetReadLimit(4096)

	c := h.Hub.Register(info.User.ID)
	defer h.Hub.Unregister(c)

	ctx := r.Context()
	writeCtx, cancelWrite := context.WithTimeout(ctx, writeWait)
	_ = writeJSON(writeCtx, conn, newHello())
	cancelWrite()

	pingTicker := time.NewTicker(pingInterval)
	defer pingTicker.Stop()

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		for {
			_, _, err := conn.Read(ctx)
			if err != nil {
				return
			}
			// Client pong/subscribe messages are ignored.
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
			_ = conn.Close(websocket.StatusGoingAway, "replaced")
			return
		case <-pingTicker.C:
			wctx, cancel := context.WithTimeout(ctx, writeWait)
			err := writeJSON(wctx, conn, newPing())
			cancel()
			if err != nil {
				_ = conn.Close(websocket.StatusGoingAway, "ping failed")
				return
			}
		case ev := <-c.Send:
			wctx, cancel := context.WithTimeout(ctx, writeWait)
			err := writeJSON(wctx, conn, ev)
			cancel()
			if err != nil {
				_ = conn.Close(websocket.StatusGoingAway, "write failed")
				return
			}
		}
	}
}

func writeJSON(ctx context.Context, conn *websocket.Conn, ev Event) error {
	payload, err := encodeEvent(ev)
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, payload)
}
