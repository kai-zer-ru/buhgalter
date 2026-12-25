package realtime_test

import (
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/realtime"
)

func countForUser(h *realtime.Hub, userID string) int {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	return len(h.Conns[userID])
}

func TestHubPublishIsolatesUsers(t *testing.T) {
	h := realtime.NewHub()
	a := h.Register("user-a")
	b := h.Register("user-b")
	defer h.Unregister(a)
	defer h.Unregister(b)

	h.PublishInvalidateHints("user-a", nil, nil)

	select {
	case ev := <-a.Send:
		if ev.Type != realtime.TypeInvalidate {
			t.Fatalf("type=%q", ev.Type)
		}
	case <-time.After(time.Second):
		t.Fatal("expected event for user-a")
	}

	select {
	case ev := <-b.Send:
		t.Fatalf("user-b got unexpected event: %+v", ev)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestHubFanoutSameUser(t *testing.T) {
	h := realtime.NewHub()
	c1 := h.Register("user-1")
	c2 := h.Register("user-1")
	defer h.Unregister(c1)
	defer h.Unregister(c2)

	h.PublishInvalidateHints("user-1", nil, nil)
	for _, c := range []*realtime.Conn{c1, c2} {
		select {
		case ev := <-c.Send:
			if ev.Type != realtime.TypeInvalidate {
				t.Fatalf("type=%q", ev.Type)
			}
		case <-time.After(time.Second):
			t.Fatal("expected event")
		}
	}
}

func TestHubDropsSlowClient(t *testing.T) {
	h := realtime.NewHub()
	c := h.Register("user-1")
	for i := 0; i < realtime.SendBuffer; i++ {
		h.PublishInvalidateHints("user-1", nil, nil)
	}
	h.PublishInvalidateHints("user-1", nil, nil)

	deadline := time.After(time.Second)
	for countForUser(h, "user-1") != 0 {

		select {
		case <-deadline:
			t.Fatalf("expected slow client dropped, count=%d", countForUser(h, "user-1"))
		case <-time.After(10 * time.Millisecond):
		}
	}
	_ = c
}

func TestHubCapsConnectionsPerUser(t *testing.T) {
	h := realtime.NewHub()
	conns := make([]*realtime.Conn, 0, realtime.MaxConnsPerUser+2)
	for i := 0; i < realtime.MaxConnsPerUser+2; i++ {
		conns = append(conns, h.Register("user-1"))
	}
	if got := countForUser(h, "user-1"); got != realtime.MaxConnsPerUser {
		t.Fatalf("count=%d want=%d", got, realtime.MaxConnsPerUser)
	}
	for _, c := range conns {
		h.Unregister(c)
	}
}
