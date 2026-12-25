package balance_hooks

import (
	"context"
	"database/sql"
	"time"
)

// AfterRefresh is wired from main to evaluate auto-topup after balance changes.
// asOf is the trigger operation's transaction_date; zero means "now".
var AfterRefresh func(ctx context.Context, db *sql.DB, userID string, asOf time.Time, walletIDs ...string)

func NotifyRefresh(ctx context.Context, db *sql.DB, userID string, asOf time.Time, walletIDs ...string) {
	if AfterRefresh != nil {
		AfterRefresh(ctx, db, userID, asOf, walletIDs...)
	}
}

var NotifyAll func(ctx context.Context, db *sql.DB, userID string, asOf time.Time)

func NotifyAllRefresh(ctx context.Context, db *sql.DB, userID string, asOf time.Time) {
	if NotifyAll != nil {
		NotifyAll(ctx, db, userID, asOf)
	}
}
