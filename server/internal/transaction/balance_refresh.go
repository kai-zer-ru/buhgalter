package transaction

import (
	"context"
	"database/sql"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/balance_hooks"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

func RefreshBalances(ctx context.Context, db *sql.DB, userID string, asOf time.Time, walletIDs ...string) error {
	return refreshWalletBalances(ctx, db, userID, asOf, walletIDs...)
}

func refreshWalletBalances(ctx context.Context, db *sql.DB, userID string, asOf time.Time, walletIDs ...string) error {
	ids := uniqueWalletIDs(walletIDs...)
	if err := refreshBalancesOnTx(ctx, db, userID, ids...); err != nil {
		return err
	}
	balance_hooks.NotifyRefresh(ctx, db, userID, asOf, ids...)
	return nil
}

func refreshBalancesOnTx(ctx context.Context, db sqlcdb.DBTX, userID string, walletIDs ...string) error {
	return wallet_balance.Refresh(ctx, db, userID, uniqueWalletIDs(walletIDs...)...)
}

func notifyBalancesAfterCommit(ctx context.Context, db *sql.DB, userID string, asOf time.Time, walletIDs ...string) {
	balance_hooks.NotifyRefresh(ctx, db, userID, asOf, uniqueWalletIDs(walletIDs...)...)
}

func uniqueWalletIDs(ids ...string) []string {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
