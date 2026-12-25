package realtime

import (
	"context"
	"sync"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/scope"
)

// Wired from http_server.
var (
	notifyMu sync.RWMutex
	notifyFn func(userID string)

	publishMu sync.RWMutex
	publishFn func(userID string, ev Event)
)

func SetUserDataChangedHandler(fn func(userID string)) {
	notifyMu.Lock()
	notifyFn = fn
	notifyMu.Unlock()
}

func NotifyUserDataChanged(userID string) {
	if userID == "" {
		return
	}
	notifyMu.RLock()
	fn := notifyFn
	notifyMu.RUnlock()
	if fn != nil {
		fn(userID)
	}
}

func NotifyOwnerDataChanged(ctx context.Context, db sqlcdb.DBTX, ownerID string) {
	ids, err := scope.AffectedUsers(ctx, db, ownerID)
	if err != nil || len(ids) == 0 {
		NotifyUserDataChanged(ownerID)
		return
	}
	for _, id := range ids {
		NotifyUserDataChanged(id)
	}
}

func SetPublisher(fn func(userID string, ev Event)) {
	publishMu.Lock()
	publishFn = fn
	publishMu.Unlock()
}

func Publish(userID string, ev Event) {
	if userID == "" {
		return
	}
	publishMu.RLock()
	fn := publishFn
	publishMu.RUnlock()
	if fn != nil {
		fn(userID, ev)
	}
}
