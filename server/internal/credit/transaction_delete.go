package credit

import (
	"context"
	"database/sql"
	"errors"
	"time"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
)

func OnTransactionDelete(ctx context.Context, q *sqlcdb.Queries, userID, txID string) error {
	link, err := q.GetCreditPaymentLinkByTransactionID(ctx, sqlcdb.GetCreditPaymentLinkByTransactionIDParams{
		TransactionID: &txID,
		OwnerIds:      []string{userID},
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}

	nowStr := time.Now().UTC().Format(time.RFC3339)
	if link.PaymentKind == "early" {
		if _, err := q.DeleteCreditPaymentByID(ctx, sqlcdb.DeleteCreditPaymentByIDParams{
			ID:       link.PaymentID,
			CreditID: link.CreditID,
		}); err != nil {
			return err
		}
	} else {
		n, err := q.RevertCreditPaymentLink(ctx, sqlcdb.RevertCreditPaymentLinkParams{
			ID:            link.PaymentID,
			CreditID:      link.CreditID,
			TransactionID: &txID,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
	}

	return adjustPaidAfterPaymentRemoved(ctx, q, userID, link.CreditID, link.PaidAmount, link.PaymentAmount, link.CreditStatus, nowStr)
}

func RemovePayment(ctx context.Context, db *sql.DB, userID, creditID, paymentID string) (Credit, error) {
	row, err := Queries(db).GetCreditPaymentForUser(ctx, sqlcdb.GetCreditPaymentForUserParams{
		ID: paymentID, CreditID: creditID, OwnerIds: []string{userID},
	})
	if errors.Is(err, sql.ErrNoRows) {
		return Credit{}, ErrNotFound
	}
	if err != nil {
		return Credit{}, err
	}
	if row.Kind == "retroactive" {
		return Credit{}, ErrCannotRemoveRetroactive
	}
	if !row.IsApplied {
		return Credit{}, ErrOnlyLatestPaymentDelete
	}
	creditWithSchedule, err := GetByID(ctx, db, userID, creditID, true)
	if err != nil {
		return Credit{}, err
	}
	if latestID := latestDeletableAppliedPaymentID(creditWithSchedule); latestID == "" || latestID != paymentID {
		return Credit{}, ErrOnlyLatestPaymentDelete
	}

	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Credit{}, err
	}
	defer func() { _ = dbTx.Rollback() }()

	q := Queries(dbTx)
	nowStr := time.Now().UTC().Format(time.RFC3339)
	txID := row.TransactionID

	if row.IsApplied {
		if err := adjustPaidAfterPaymentRemoved(ctx, q, userID, creditID, row.PaidAmount, row.Amount, row.CreditStatus, nowStr); err != nil {
			return Credit{}, err
		}
	}
	keepScheduleRow := row.IsApplied && row.Kind == "scheduled" && txID != nil
	if keepScheduleRow {
		// Deleting an applied scheduled payment should restore the schedule row as unpaid.
		n, err := q.RevertCreditPaymentLink(ctx, sqlcdb.RevertCreditPaymentLinkParams{
			ID:            paymentID,
			CreditID:      creditID,
			TransactionID: txID,
		})
		if err != nil {
			return Credit{}, err
		}
		if n == 0 {
			return Credit{}, ErrNotFound
		}
	} else {
		if _, err := q.DeleteCreditPaymentByID(ctx, sqlcdb.DeleteCreditPaymentByIDParams{
			ID: paymentID, CreditID: creditID,
		}); err != nil {
			return Credit{}, err
		}
	}

	if txID != nil {
		if err := q.ClearDebtTransactionLink(ctx, sqlcdb.ClearDebtTransactionLinkParams{
			TransactionID: txID, UserID: userID,
		}); err != nil {
			return Credit{}, err
		}
		if err := q.DeleteDebtTransactionLink(ctx, *txID); err != nil {
			return Credit{}, err
		}
		if _, err := q.DeleteTransaction(ctx, sqlcdb.DeleteTransactionParams{ID: *txID, UserID: userID}); err != nil {
			return Credit{}, err
		}
	}

	if err := dbTx.Commit(); err != nil {
		return Credit{}, err
	}
	return GetByID(ctx, db, userID, creditID, true)
}

func latestDeletableAppliedPaymentID(c Credit) string {
	for i := len(c.Schedule) - 1; i >= 0; i-- {
		p := c.Schedule[i]
		if p.Kind == "retroactive" || !p.IsApplied || p.TransactionID == nil {
			continue
		}
		return p.ID
	}
	return ""
}

func adjustPaidAfterPaymentRemoved(
	ctx context.Context,
	q *sqlcdb.Queries,
	userID, creditID string,
	paidAmount, paymentAmount int64,
	creditStatus, nowStr string,
) error {
	newPaid := paidAmount - paymentAmount
	if newPaid < 0 {
		newPaid = 0
	}
	if err := q.UpdateCreditPaidAmount(ctx, sqlcdb.UpdateCreditPaidAmountParams{
		PaidAmount: newPaid,
		UpdatedAt:  nowStr,
		ID:         creditID,
		UserID:     userID,
	}); err != nil {
		return err
	}
	if creditStatus == "closed" {
		_, err := q.ReopenCredit(ctx, sqlcdb.ReopenCreditParams{
			UpdatedAt: nowStr,
			ID:        creditID,
			UserID:    userID,
		})
		return err
	}
	return nil
}
