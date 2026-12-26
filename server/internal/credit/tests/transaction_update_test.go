package credit_test

import (
	"errors"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/credit"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

func TestGuardTransactionUpdateBlocksAppliedPayment(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, -1, 0)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    120_000,
		IssueDate:          issue,
		TermMonths:         12,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		CreateTransactions: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	paid, err := credit.PayNextScheduled(ctx, sqlDB, userID, c.ID, credit.PayPaymentInput{
		Amount:      c.MonthlyPayment,
		PaymentDate: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}

	var txID string
	for _, p := range paid.Schedule {
		if p.TransactionID != nil && p.IsApplied {
			txID = *p.TransactionID
			break
		}
	}
	if txID == "" {
		t.Fatal("expected applied payment with transaction")
	}

	if err := credit.GuardTransactionUpdate(ctx, sqlDB, userID, txID); !errors.Is(err, credit.ErrCannotEditPayment) {
		t.Fatalf("expected ErrCannotEditPayment, got %v", err)
	}
}
