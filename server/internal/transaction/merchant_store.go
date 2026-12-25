package transaction

import (
	"context"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
)

func resolveStoreIDForExpense(
	_ context.Context,
	_ sqlcdb.DBTX,
	_, _ string,
	_ *string,
	storeID *string,
	_ *string,
) (*string, error) {
	return storeID, nil
}
