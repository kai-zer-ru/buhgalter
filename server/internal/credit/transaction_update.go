package credit

import (
	"context"
	"database/sql"
	"errors"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
)

func GuardTransactionUpdate(ctx context.Context, db *sql.DB, userID, txID string) error {
	_, err := Queries(db).GetCreditPaymentLinkByTransactionID(ctx, sqlcdb.GetCreditPaymentLinkByTransactionIDParams{
		TransactionID: &txID,
		OwnerIds:      []string{userID},
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return ErrCannotEditPayment
}
