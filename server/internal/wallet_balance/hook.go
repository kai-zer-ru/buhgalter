package wallet_balance

import (
	"context"
	"database/sql"

	"github.com/kai-zer-ru/buhgalter/internal/db"
)

func init() {
	db.RegisterOpenHook(backfillHook)
}

func backfillHook(ctx context.Context, sqlDB *sql.DB) error {
	return BackfillAll(ctx, sqlDB)
}
