package credit_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/credit"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

func seedCreditEnv(t *testing.T) (context.Context, *db.Handle, string, string) {
	t.Helper()
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })
	ctx := context.Background()
	sqlDB := mgr.DB()

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, sqlDB, "credituser", hash, "Credit", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	walletID := "acc-credit"
	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Ипотека-счёт', 'cash', 0, 'active', utc_now_text(), utc_now_text())`,
		walletID, userID)
	if err != nil {
		t.Fatal(err)
	}
	return ctx, db.NewHandle(mgr), userID, walletID
}

func TestPayNextScheduledAlternateWallet(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	altWalletID := "acc-alt"
	_, err := sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Другой счёт', 'cash', 0, 'active', utc_now_text(), utc_now_text())`,
		altWalletID, userID)
	if err != nil {
		t.Fatal(err)
	}

	issue := time_util.NowUTC().AddDate(0, 1, 0)
	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount: 60_000,
		IssueDate:       issue,
		TermMonths:      6,
		PaymentInterval: credit.IntervalMonth,
		DebitWalletID:   walletID,
	})
	if err != nil {
		t.Fatal(err)
	}

	paid, err := credit.PayNextScheduled(ctx, sqlDB, userID, c.ID, credit.PayPaymentInput{
		Amount: c.MonthlyPayment, PaymentDate: time_util.NowUTC(), WalletID: altWalletID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if paid.DebitWalletID != walletID {
		t.Fatalf("credit debit wallet changed: %s", paid.DebitWalletID)
	}

	var txWalletID string
	for _, p := range paid.Schedule {
		if p.TransactionID != nil {
			if err := sqlDB.QueryRowContext(ctx, `SELECT wallet_id FROM transactions WHERE id = $1`, *p.TransactionID).Scan(&txWalletID); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if txWalletID != altWalletID {
		t.Fatalf("expected tx on %s, got %s", altWalletID, txWalletID)
	}
}

func TestPayNextScheduledRejectsForeignCurrency(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	usdID := "acc-usd-pay"
	if _, err := sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, currency, created_at, updated_at)
		VALUES ($1, $2, 'USD', 'cash', 0, 'active', 'USD', utc_now_text(), utc_now_text())`,
		usdID, userID); err != nil {
		t.Fatal(err)
	}

	issue := time_util.NowUTC().AddDate(0, 1, 0)
	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount: 60_000,
		IssueDate:       issue,
		TermMonths:      6,
		PaymentInterval: credit.IntervalMonth,
		DebitWalletID:   walletID,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = credit.PayNextScheduled(ctx, sqlDB, userID, c.ID, credit.PayPaymentInput{
		Amount: c.MonthlyPayment, PaymentDate: time_util.NowUTC(), WalletID: usdID,
	})
	if !errors.Is(err, credit.ErrCurrencyMismatch) {
		t.Fatalf("err %v, want ErrCurrencyMismatch", err)
	}
	var n int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM credit_payments WHERE credit_id = $1 AND is_applied = TRUE`, c.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("applied payments %d err %v", n, err)
	}
}

func TestCreateListGetCredit(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, 1, 0)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		Name:               new("Ипотека"),
		PrincipalAmount:    1_000_000,
		IssueDate:          issue,
		TermMonths:         12,
		InterestRate:       0,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.RemainingAmount != 1_000_000 {
		t.Fatalf("remaining %d", c.RemainingAmount)
	}
	if len(c.Schedule) != 12 {
		t.Fatalf("schedule len %d", len(c.Schedule))
	}

	list, err := credit.List(ctx, sqlDB, userID, "active")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("list len %d", len(list))
	}

	got, err := credit.GetByID(ctx, sqlDB, userID, c.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != c.ID {
		t.Fatalf("GetByID: %+v", got)
	}
}

func TestPreviewSchedule(t *testing.T) {
	issue := time_util.NowUTC().AddDate(0, 1, 0)

	result, err := credit.PreviewSchedule(credit.PreviewInput{
		Principal:       600_000,
		IssueDate:       issue,
		TermMonths:      6,
		InterestRate:    0,
		PaymentInterval: credit.IntervalMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Schedule) != 6 {
		t.Fatalf("preview len %d", len(result.Schedule))
	}
	if result.CalculatedMonthly <= 0 {
		t.Fatalf("monthly %d", result.CalculatedMonthly)
	}
}

func TestUpdateAndCloseCredit(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, 1, 0)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    300_000,
		IssueDate:          issue,
		TermMonths:         3,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}

	newName := "Обновлённый"
	newMonthly := int64(120_000)
	updated, err := credit.Update(ctx, sqlDB, userID, c.ID, credit.UpdateInput{
		Name:           &newName,
		MonthlyPayment: &newMonthly,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name == nil || *updated.Name != newName {
		t.Fatalf("name not updated: %+v", updated.Name)
	}

	closed, err := credit.Complete(ctx, sqlDB, userID, c.ID, credit.CompleteInput{
		AffectsBalance: false,
		PaymentDate:    time_util.NowUTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if closed.Status != "closed" {
		t.Fatalf("status %s", closed.Status)
	}
}

func TestCreateValidationErrors(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC()

	_, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount: 0, IssueDate: issue, TermMonths: 12,
		PaymentInterval: credit.IntervalMonth, DebitWalletID: walletID,
	})
	if !errors.Is(err, credit.ErrInvalidAmount) {
		t.Fatalf("expected ErrInvalidAmount, got %v", err)
	}

	_, err = credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount: 100_000, IssueDate: issue, TermMonths: 0,
		PaymentInterval: credit.IntervalMonth, DebitWalletID: walletID,
	})
	if !errors.Is(err, credit.ErrInvalidTerm) {
		t.Fatalf("expected ErrInvalidTerm, got %v", err)
	}
}

func TestTodayCutoffUTC(t *testing.T) {
	cutoff, err := credit.TodayCutoffUTC("Europe/Moscow", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if cutoff == "" {
		t.Fatal("expected non-empty cutoff")
	}
}

func TestCompleteCredit(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, 1, 0)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    60_000,
		IssueDate:          issue,
		TermMonths:         6,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}

	closed, err := credit.Complete(ctx, sqlDB, userID, c.ID, credit.CompleteInput{
		AffectsBalance: false,
		PaymentDate:    time_util.NowUTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if closed.Status != "closed" {
		t.Fatalf("status %s", closed.Status)
	}
}

func TestApplyDuePayments(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, -1, 0)
	localTime := time_util.NowUTC().In(time.FixedZone("MSK", 3*3600)).Format("15:04")

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    120_000,
		IssueDate:          issue,
		TermMonths:         12,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		DebitTimeLocal:     &localTime,
		CreateTransactions: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = sqlDB.ExecContext(ctx, `
		UPDATE credit_payments SET payment_date = (utc_now_text()::timestamp + interval '-1 day')::text
		WHERE id = (
			SELECT id FROM credit_payments
			WHERE credit_id = $1 AND is_applied = FALSE AND kind = 'scheduled' LIMIT 1
		)`, c.ID)
	if err != nil {
		t.Fatal(err)
	}

	cutoff, err := credit.TodayCutoffUTC("Europe/Moscow", time_util.NowUTC())
	if err != nil {
		t.Fatal(err)
	}
	n, err := credit.ApplyDuePayments(ctx, sqlDB, userID, cutoff, localTime)
	if err != nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Fatalf("applied %d", n)
	}

	var txKind string
	err = sqlDB.QueryRowContext(ctx, `
		SELECT t.kind FROM transactions t
		JOIN credit_payments cp ON cp.transaction_id = t.id
		WHERE cp.credit_id = $1 AND cp.is_applied = TRUE
		ORDER BY cp.payment_date DESC LIMIT 1`, c.ID).Scan(&txKind)
	if err != nil {
		t.Fatal(err)
	}
	if txKind != "manual" {
		t.Fatalf("expected manual tx after apply, got %s", txKind)
	}
}

func TestPaymentTransactionDate(t *testing.T) {
	payDate, err := time_util.ParseUTC("2026-06-15 00:00:00")
	if err != nil {
		t.Fatal(err)
	}
	debitTime := "10:00"
	got, err := credit.PaymentTransactionDate(payDate, &debitTime, "Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("Europe/Moscow")
	local := got.In(loc)
	if local.Format("15:04") != "10:00" {
		t.Fatalf("expected 10:00 local, got %s", local.Format("15:04"))
	}
	if local.Format("2006-01-02") != "2026-06-15" {
		t.Fatalf("expected 2026-06-15, got %s", local.Format("2006-01-02"))
	}
}

func TestApplyDuePaymentsUsesDebitTimeForTransaction(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, -1, 0)
	debitTime := "10:00"

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    60_000,
		IssueDate:          issue,
		TermMonths:         6,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		DebitTimeLocal:     &debitTime,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = sqlDB.ExecContext(ctx, `
		UPDATE credit_payments SET payment_date = (utc_now_text()::timestamp + interval '-1 day')::text
		WHERE id = (
			SELECT id FROM credit_payments
			WHERE credit_id = $1 AND is_applied = FALSE AND kind = 'scheduled' LIMIT 1
		)`, c.ID)
	if err != nil {
		t.Fatal(err)
	}

	cutoff, err := credit.TodayCutoffUTC("Europe/Moscow", time_util.NowUTC())
	if err != nil {
		t.Fatal(err)
	}
	n, err := credit.ApplyDuePayments(ctx, sqlDB, userID, cutoff, debitTime)
	if err != nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Fatalf("applied %d", n)
	}

	var txDate string
	err = sqlDB.QueryRowContext(ctx, `
		SELECT t.transaction_date FROM transactions t
		JOIN credit_payments cp ON cp.transaction_id = t.id
		WHERE cp.credit_id = $1 AND cp.kind = 'auto' LIMIT 1`, c.ID).Scan(&txDate)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := time_util.ParseUTC(txDate)
	if err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("Europe/Moscow")
	local := parsed.In(loc)
	if local.Format("15:04") != debitTime {
		t.Fatalf("expected transaction at %s local, got %s (%s)", debitTime, local.Format("15:04"), txDate)
	}
}

func TestApplyDuePaymentsWithoutPrecreatedTx(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, -1, 0)
	localTime := time_util.NowUTC().In(time.FixedZone("MSK", 3*3600)).Format("15:04")

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    60_000,
		IssueDate:          issue,
		TermMonths:         6,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		DebitTimeLocal:     &localTime,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = sqlDB.ExecContext(ctx, `
		UPDATE credit_payments SET payment_date = (utc_now_text()::timestamp + interval '-1 day')::text
		WHERE id = (
			SELECT id FROM credit_payments
			WHERE credit_id = $1 AND is_applied = FALSE AND kind = 'scheduled' LIMIT 1
		)`, c.ID)
	if err != nil {
		t.Fatal(err)
	}

	cutoff, err := credit.TodayCutoffUTC("Europe/Moscow", time_util.NowUTC())
	if err != nil {
		t.Fatal(err)
	}
	n, err := credit.ApplyDuePayments(ctx, sqlDB, userID, cutoff, localTime)
	if err != nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Fatalf("applied %d", n)
	}
	got, err := credit.GetByID(ctx, sqlDB, userID, c.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.PaidAmount <= 0 {
		t.Fatalf("paid %d", got.PaidAmount)
	}
}

func TestDeleteKeepTransactions(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, -1, 0)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    60_000,
		IssueDate:          issue,
		TermMonths:         6,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		CreateTransactions: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	paid, err := credit.PayNextScheduled(ctx, sqlDB, userID, c.ID, credit.PayPaymentInput{
		Amount: c.MonthlyPayment, PaymentDate: time_util.NowUTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	var txID string
	for _, p := range paid.Schedule {
		if p.TransactionID != nil {
			txID = *p.TransactionID
			break
		}
	}
	if txID == "" {
		t.Fatal("expected transaction")
	}
	if err := credit.Delete(ctx, sqlDB, userID, c.ID, "keep_transactions"); err != nil {
		t.Fatal(err)
	}
	var cnt int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions WHERE id = $1`, txID).Scan(&cnt); err != nil {
		t.Fatal(err)
	}
	if cnt != 1 {
		t.Fatalf("transaction should remain, count %d", cnt)
	}
}

func TestCreateWithInterestRate(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, 1, 0)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    1_000_000,
		IssueDate:          issue,
		TermMonths:         12,
		InterestRate:       12,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.MonthlyPayment <= 0 {
		t.Fatalf("monthly %d", c.MonthlyPayment)
	}
	result, err := credit.PreviewSchedule(credit.PreviewInput{
		Principal: 1_000_000, IssueDate: issue, TermMonths: 12,
		InterestRate: 12, PaymentInterval: credit.IntervalMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Schedule) != 12 || result.CalculatedMonthly <= 0 {
		t.Fatalf("preview len %d monthly %d", len(result.Schedule), result.CalculatedMonthly)
	}
}

func TestCreateCredit36MonthsWithInterest(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, 1, 0)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    1_000_000,
		IssueDate:          issue,
		TermMonths:         36,
		InterestRate:       12,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Schedule) != 36 {
		t.Fatalf("schedule len %d, want 36", len(c.Schedule))
	}
}

func TestRepairShortSchedules(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, 1, 0)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    1_000_000,
		IssueDate:          issue,
		TermMonths:         36,
		InterestRate:       12,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	payments, err := credit.Queries(sqlDB).ListCreditPayments(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(payments) != 36 {
		t.Fatalf("setup: expected 36 payments, got %d", len(payments))
	}
	for i := 22; i < len(payments); i++ {
		if _, err := sqlDB.ExecContext(ctx, `DELETE FROM credit_payments WHERE id = $1`, payments[i].ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := credit.RepairShortSchedules(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	payments, err = credit.Queries(sqlDB).ListCreditPayments(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(payments) != 36 {
		t.Fatalf("after repair: expected 36 payments, got %d", len(payments))
	}
}

func TestRepairShortSchedulesMortgage(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, 1, 0)
	price := int64(6_000_000)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		CreditKind:         credit.CreditKindMortgage,
		PropertyPrice:      &price,
		DownPayment:        1_000_000,
		IssueDate:          issue,
		TermMonths:         12,
		InterestRate:       12,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	payments, err := credit.Queries(sqlDB).ListCreditPayments(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(payments) != 12 {
		t.Fatalf("setup: expected 12 payments, got %d", len(payments))
	}
	origLast := payments[len(payments)-1].Amount
	issueParsed, err := time_util.ParseUTC(c.IssueDate)
	if err != nil {
		t.Fatal(err)
	}
	consumer, err := credit.GenerateAutoSchedule(
		c.PrincipalAmount, c.TermMonths, c.MonthlyPayment, credit.IntervalMonth, issueParsed, c.InterestRate, credit.CreditKindConsumer,
	)
	if err != nil {
		t.Fatal(err)
	}
	if consumer[len(consumer)-1].Amount == origLast {
		t.Fatal("fixture: consumer last payment matches mortgage")
	}
	for i := 8; i < len(payments); i++ {
		if _, err := sqlDB.ExecContext(ctx, `DELETE FROM credit_payments WHERE id = $1`, payments[i].ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := credit.RepairShortSchedules(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	payments, err = credit.Queries(sqlDB).ListCreditPayments(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(payments) != 12 {
		t.Fatalf("after repair: expected 12 payments, got %d", len(payments))
	}
	if payments[len(payments)-1].Amount != origLast {
		t.Fatalf("last payment %d want mortgage %d (consumer would be %d)",
			payments[len(payments)-1].Amount, origLast, consumer[len(consumer)-1].Amount)
	}
}

func TestAutoCloseOnFullPayment(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, -1, 0)
	localTime := time_util.NowUTC().In(time.FixedZone("MSK", 3*3600)).Format("15:04")

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    12_000,
		IssueDate:          issue,
		TermMonths:         1,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		DebitTimeLocal:     &localTime,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = sqlDB.ExecContext(ctx, `
		UPDATE credit_payments SET payment_date = (utc_now_text()::timestamp + interval '-1 day')::text, amount = $1
		WHERE credit_id = $2`, c.PrincipalAmount, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	cutoff, err := credit.TodayCutoffUTC("Europe/Moscow", time_util.NowUTC())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := credit.ApplyDuePayments(ctx, sqlDB, userID, cutoff, localTime); err != nil {
		t.Fatal(err)
	}
	got, err := credit.GetByID(ctx, sqlDB, userID, c.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "closed" {
		t.Fatalf("expected closed, got %s paid %d", got.Status, got.PaidAmount)
	}
}

func TestCreateRetroactiveCredit(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, -2, 0)
	added := true

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    120_000,
		IssueDate:          issue,
		TermMonths:         12,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		AddedRetroactively: &added,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !c.AddedRetroactively {
		t.Fatal("expected retroactive flag")
	}
	var retro int
	for _, p := range c.Schedule {
		if p.Kind == "retroactive" {
			retro++
		}
	}
	if retro == 0 {
		t.Fatal("expected retroactive payments")
	}
}

func TestCreateRetroactiveCreditWithWalletDebit(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	_, err := sqlDB.ExecContext(ctx,
		`UPDATE wallets SET initial_balance = 1000000 WHERE id = $1`, walletID)
	if err != nil {
		t.Fatal(err)
	}
	issue := time_util.NowUTC().AddDate(0, -2, 0)
	added := true
	debitCount := 1

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:       120_000,
		IssueDate:             issue,
		TermMonths:            12,
		PaymentInterval:       credit.IntervalMonth,
		DebitWalletID:         walletID,
		AddedRetroactively:    &added,
		RetroactiveDebitCount: debitCount,
		CreateTransactions:    false,
	})
	if err != nil {
		t.Fatal(err)
	}
	var retroTotal, debited, notDebited int
	var debitedAmount int64
	for _, p := range c.Schedule {
		if p.Kind != "retroactive" {
			continue
		}
		retroTotal++
		if p.TransactionID != nil {
			debited++
			debitedAmount += p.Amount
			if p.ExcludeFromStats {
				t.Fatal("debited retro payment should count in stats")
			}
		} else {
			notDebited++
			if !p.ExcludeFromStats {
				t.Fatal("non-debited retro should be excluded from stats")
			}
		}
	}
	if retroTotal < 1 {
		t.Fatalf("expected at least 1 retro payment, got %d", retroTotal)
	}
	if debited != debitCount {
		t.Fatalf("expected %d debited retro payments, got %d", debitCount, debited)
	}
	if notDebited != retroTotal-debitCount {
		t.Fatalf("unexpected non-debited retro count %d", notDebited)
	}
	var txCount int
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM transactions WHERE user_id = $1 AND wallet_id = $2`,
		userID, walletID,
	).Scan(&txCount); err != nil {
		t.Fatal(err)
	}
	if txCount != debitCount {
		t.Fatalf("expected %d transactions, got %d", debitCount, txCount)
	}
	if c.PaidAmount < debitedAmount {
		t.Fatalf("paid_amount %d should include debited %d", c.PaidAmount, debitedAmount)
	}
}

func TestCreateRetroactiveDebitCountInvalid(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, -2, 0)
	added := true
	tooMany := 99

	_, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:       120_000,
		IssueDate:             issue,
		TermMonths:            12,
		PaymentInterval:       credit.IntervalMonth,
		DebitWalletID:         walletID,
		AddedRetroactively:    &added,
		RetroactiveDebitCount: tooMany,
	})
	if !errors.Is(err, credit.ErrInvalidRetroactiveDebit) {
		t.Fatalf("expected ErrInvalidRetroactiveDebit, got %v", err)
	}
}

func TestRemovePayment(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, 2, 0)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    60_000,
		IssueDate:          issue,
		TermMonths:         6,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		CreateTransactions: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var pendingID string
	for _, p := range c.Schedule {
		if p.Kind == "scheduled" && !p.IsApplied {
			pendingID = p.ID
			break
		}
	}
	if pendingID == "" {
		t.Fatal("no pending payment")
	}
	_, err = credit.RemovePayment(ctx, sqlDB, userID, c.ID, pendingID)
	if !errors.Is(err, credit.ErrOnlyLatestPaymentDelete) {
		t.Fatalf("expected ErrOnlyLatestPaymentDelete, got %v", err)
	}
}

func TestRemoveAppliedScheduledPaymentRestoresUnpaidRow(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, -1, 0)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    60_000,
		IssueDate:          issue,
		TermMonths:         6,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		CreateTransactions: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	paid, err := credit.PayNextScheduled(ctx, sqlDB, userID, c.ID, credit.PayPaymentInput{
		Amount:      c.MonthlyPayment,
		PaymentDate: time_util.NowUTC(),
	})
	if err != nil {
		t.Fatal(err)
	}

	var appliedID string
	beforeLen := len(paid.Schedule)
	for _, p := range paid.Schedule {
		if p.Kind == "scheduled" && p.IsApplied && p.TransactionID != nil {
			appliedID = p.ID
			break
		}
	}
	if appliedID == "" {
		t.Fatal("no applied scheduled payment")
	}

	updated, err := credit.RemovePayment(ctx, sqlDB, userID, c.ID, appliedID)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Schedule) != beforeLen {
		t.Fatalf("expected schedule len %d, got %d", beforeLen, len(updated.Schedule))
	}

	var restored *credit.CreditPayment
	for i := range updated.Schedule {
		if updated.Schedule[i].ID == appliedID {
			restored = &updated.Schedule[i]
			break
		}
	}
	if restored == nil {
		t.Fatal("restored schedule row not found")
	}
	if restored.IsApplied {
		t.Fatal("restored row must be unpaid")
	}
	if restored.TransactionID != nil {
		t.Fatal("restored row must not keep transaction link")
	}
	if restored.Kind != "scheduled" {
		t.Fatalf("restored row kind should be scheduled, got %s", restored.Kind)
	}
}

func TestRepairScheduleOnList(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, 1, 0)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    60_000,
		IssueDate:          issue,
		TermMonths:         6,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM credit_payments WHERE credit_id = $1`, c.ID); err != nil {
		t.Fatal(err)
	}
	list, err := credit.List(ctx, sqlDB, userID, "active")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("list len %d", len(list))
	}
	got, err := credit.GetByID(ctx, sqlDB, userID, c.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Schedule) == 0 {
		t.Fatal("expected repaired schedule on get")
	}
}

func TestRepairScheduleOnGetMortgage(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, 1, 0)
	price := int64(6_000_000)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		CreditKind:         credit.CreditKindMortgage,
		PropertyPrice:      &price,
		DownPayment:        1_000_000,
		IssueDate:          issue,
		TermMonths:         12,
		InterestRate:       12,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	orig, err := credit.GetByID(ctx, sqlDB, userID, c.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(orig.Schedule) != 12 {
		t.Fatalf("setup schedule %d", len(orig.Schedule))
	}
	origLast := orig.Schedule[len(orig.Schedule)-1].Amount
	issueParsed, err := time_util.ParseUTC(orig.IssueDate)
	if err != nil {
		t.Fatal(err)
	}
	consumer, err := credit.GenerateAutoSchedule(
		orig.PrincipalAmount, orig.TermMonths, orig.MonthlyPayment, credit.IntervalMonth, issueParsed, orig.InterestRate, credit.CreditKindConsumer,
	)
	if err != nil {
		t.Fatal(err)
	}
	if consumer[len(consumer)-1].Amount == origLast {
		t.Fatal("fixture: consumer last payment matches mortgage")
	}
	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM credit_payments WHERE credit_id = $1`, c.ID); err != nil {
		t.Fatal(err)
	}
	got, err := credit.GetByID(ctx, sqlDB, userID, c.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Schedule) != 12 {
		t.Fatalf("repaired schedule %d", len(got.Schedule))
	}
	if got.Schedule[len(got.Schedule)-1].Amount != origLast {
		t.Fatalf("last payment %d want mortgage %d (consumer would be %d)",
			got.Schedule[len(got.Schedule)-1].Amount, origLast, consumer[len(consumer)-1].Amount)
	}
}

func TestOnTransactionDeleteRevertsAppliedPayment(t *testing.T) {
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
		PaymentDate: time_util.NowUTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if paid.PaidAmount <= 0 {
		t.Fatalf("paid amount %d", paid.PaidAmount)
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
	paidBefore := paid.PaidAmount
	q := credit.Queries(sqlDB)
	if err := credit.OnTransactionDelete(ctx, q, userID, txID); err != nil {
		t.Fatal(err)
	}
	got, err := credit.GetByID(ctx, sqlDB, userID, c.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.PaidAmount >= paidBefore {
		t.Fatalf("paid should roll back: before %d after %d", paidBefore, got.PaidAmount)
	}
}

func TestPayNextScheduledAndDelete(t *testing.T) {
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
		PaymentDate: time_util.NowUTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if paid.PaidAmount <= 0 {
		t.Fatalf("paid amount %d", paid.PaidAmount)
	}

	if err := credit.Delete(ctx, sqlDB, userID, c.ID, "cascade"); err != nil {
		t.Fatal(err)
	}
	if _, err := credit.GetByID(ctx, sqlDB, userID, c.ID, false); !errors.Is(err, credit.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestPayNextScheduledWithFutureDateAllowed(t *testing.T) {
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

	futurePayDate := time_util.NowUTC().AddDate(0, 1, 0)
	paid, err := credit.PayNextScheduled(ctx, sqlDB, userID, c.ID, credit.PayPaymentInput{
		Amount:      c.MonthlyPayment,
		PaymentDate: futurePayDate,
	})
	if err != nil {
		t.Fatal(err)
	}
	if paid.PaidAmount <= 0 {
		t.Fatalf("paid amount %d", paid.PaidAmount)
	}
	var foundFutureTx bool
	for _, p := range paid.Schedule {
		if p.Kind == "scheduled" && p.IsApplied && p.TransactionKind != nil && *p.TransactionKind == "future" {
			foundFutureTx = true
			break
		}
	}
	if !foundFutureTx {
		t.Fatal("expected applied scheduled payment with future transaction kind")
	}
}

func TestRemovePaymentRejectsNotLatestApplied(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, -2, 0)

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
	paid1, err := credit.PayNextScheduled(ctx, sqlDB, userID, c.ID, credit.PayPaymentInput{
		Amount:      c.MonthlyPayment,
		PaymentDate: time_util.NowUTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = credit.PayNextScheduled(ctx, sqlDB, userID, c.ID, credit.PayPaymentInput{
		Amount:      c.MonthlyPayment,
		PaymentDate: time_util.NowUTC().AddDate(0, 0, 1),
	})
	if err != nil {
		t.Fatal(err)
	}
	var firstAppliedID string
	for _, p := range paid1.Schedule {
		if p.IsApplied && p.Kind == "scheduled" && p.TransactionID != nil {
			firstAppliedID = p.ID
			break
		}
	}
	if firstAppliedID == "" {
		t.Fatal("first applied payment not found")
	}
	_, err = credit.RemovePayment(ctx, sqlDB, userID, c.ID, firstAppliedID)
	if !errors.Is(err, credit.ErrOnlyLatestPaymentDelete) {
		t.Fatalf("expected ErrOnlyLatestPaymentDelete, got %v", err)
	}
}

func TestCreatePrincipalAffectsBalance(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC()
	principal := int64(500_000)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:         principal,
		IssueDate:               issue,
		TermMonths:              12,
		InterestRate:            12,
		PaymentInterval:         credit.IntervalMonth,
		DebitWalletID:           walletID,
		PrincipalAffectsBalance: true,
		CreateTransactions:      false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.PrincipalTransactionID == nil {
		t.Fatal("expected principal_transaction_id")
	}
	if !c.PrincipalAffectsBalance {
		t.Fatal("expected principal_affects_balance true")
	}
	var balance int64
	if err := sqlDB.QueryRowContext(ctx, `SELECT current_balance FROM wallets WHERE id = $1`, walletID).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	if balance != principal {
		t.Fatalf("balance %d, want %d", balance, principal)
	}
	if err := credit.Delete(ctx, sqlDB, userID, c.ID, "cascade"); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT current_balance FROM wallets WHERE id = $1`, walletID).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	if balance != 0 {
		t.Fatalf("balance after delete %d, want 0", balance)
	}
}

func TestCreatePrincipalIncomePastPaymentRejected(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, -3, 0)

	_, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:         300_000,
		IssueDate:               issue,
		TermMonths:              6,
		InterestRate:            10,
		PaymentInterval:         credit.IntervalMonth,
		DebitWalletID:           walletID,
		PrincipalAffectsBalance: true,
	})
	if !errors.Is(err, credit.ErrPrincipalIncomePastPayment) {
		t.Fatalf("expected ErrPrincipalIncomePastPayment, got %v", err)
	}
}

func TestCreatePrincipalIncomeAllowedWithRetroactiveFuturePayments(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, 1, 0)
	addedRetro := true

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:         200_000,
		IssueDate:               issue,
		TermMonths:              6,
		InterestRate:            10,
		PaymentInterval:         credit.IntervalMonth,
		DebitWalletID:           walletID,
		AddedRetroactively:      &addedRetro,
		PrincipalAffectsBalance: true,
		CreateTransactions:      false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.PrincipalTransactionID == nil {
		t.Fatal("expected principal income when all payments are in the future")
	}
}

func TestCreatePrincipalIncomeNotAllowedForInstallment(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, 1, 0)

	_, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:         100_000,
		IssueDate:               issue,
		TermMonths:              6,
		InterestRate:            0,
		PaymentInterval:         credit.IntervalMonth,
		DebitWalletID:           walletID,
		PrincipalAffectsBalance: true,
	})
	if !errors.Is(err, credit.ErrInvalidPrincipalIncome) {
		t.Fatalf("expected ErrInvalidPrincipalIncome, got %v", err)
	}
}

func TestPayNextScheduledAttachExistingTransaction(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()

	issue := time_util.NowUTC().AddDate(0, 1, 0)
	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount: 60_000,
		IssueDate:       issue,
		TermMonths:      6,
		PaymentInterval: credit.IntervalMonth,
		DebitWalletID:   walletID,
	})
	if err != nil {
		t.Fatal(err)
	}

	var otherCat string
	if err := sqlDB.QueryRowContext(ctx, `
		SELECT id FROM categories WHERE user_id = $1 AND is_system = FALSE AND type = 'expense' LIMIT 1`,
		userID).Scan(&otherCat); err != nil {
		t.Fatal(err)
	}
	txID := "tx-attach-credit"
	now := time_util.FormatUTC(time_util.NowUTC())
	desc := "Мой платёж"
	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO transactions (
			id, user_id, wallet_id, type, kind, amount, description, category_id,
			transaction_date, affects_balance, created_at, updated_at
		) VALUES ($1, $2, $3, 'expense', 'manual', $4, $5, $6, $7, TRUE, $8, $9)`,
		txID, userID, walletID, c.MonthlyPayment, desc, otherCat, now, now, now)
	if err != nil {
		t.Fatal(err)
	}

	paid, err := credit.PayNextScheduled(ctx, sqlDB, userID, c.ID, credit.PayPaymentInput{
		TransactionID: txID,
	})
	if err != nil {
		t.Fatal(err)
	}

	var linked bool
	for _, p := range paid.Schedule {
		if p.IsApplied && p.TransactionID != nil && *p.TransactionID == txID {
			linked = true
			break
		}
	}
	if !linked {
		t.Fatal("expected attached transaction on applied payment")
	}

	var catName, gotDesc string
	var subID sql.NullString
	if err := sqlDB.QueryRowContext(ctx, `
		SELECT c.name, t.description, t.subcategory_id
		FROM transactions t
		JOIN categories c ON c.id = t.category_id
		WHERE t.id = $1`, txID).Scan(&catName, &gotDesc, &subID); err != nil {
		t.Fatal(err)
	}
	if catName != "Кредиты" {
		t.Fatalf("expected category Кредиты, got %q", catName)
	}
	if gotDesc != desc {
		t.Fatalf("expected description preserved %q, got %q", desc, gotDesc)
	}
	if subID.Valid {
		t.Fatalf("expected null subcategory, got %v", subID.String)
	}
}

func TestPayNextScheduledAttachForbidden(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()

	issue := time_util.NowUTC().AddDate(0, 1, 0)
	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount: 60_000,
		IssueDate:       issue,
		TermMonths:      6,
		PaymentInterval: credit.IntervalMonth,
		DebitWalletID:   walletID,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = credit.PayNextScheduled(ctx, sqlDB, userID, c.ID, credit.PayPaymentInput{
		TransactionID: "missing-tx",
	})
	if !errors.Is(err, credit.ErrTransactionNotFound) {
		t.Fatalf("expected ErrTransactionNotFound, got %v", err)
	}

	paid, err := credit.PayNextScheduled(ctx, sqlDB, userID, c.ID, credit.PayPaymentInput{
		Amount: c.MonthlyPayment, PaymentDate: time_util.NowUTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	var linkedID string
	for _, p := range paid.Schedule {
		if p.IsApplied && p.TransactionID != nil {
			linkedID = *p.TransactionID
			break
		}
	}
	if linkedID == "" {
		t.Fatal("expected linked payment tx")
	}

	_, err = credit.PayNextScheduled(ctx, sqlDB, userID, c.ID, credit.PayPaymentInput{
		TransactionID: linkedID,
	})
	if !errors.Is(err, credit.ErrAttachForbidden) {
		t.Fatalf("expected ErrAttachForbidden for already linked tx, got %v", err)
	}
}

func TestEnsureCreditPaymentCategories(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()

	issue := time_util.NowUTC().AddDate(0, 1, 0)
	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount: 60_000,
		IssueDate:       issue,
		TermMonths:      6,
		PaymentInterval: credit.IntervalMonth,
		DebitWalletID:   walletID,
	})
	if err != nil {
		t.Fatal(err)
	}
	paid, err := credit.PayNextScheduled(ctx, sqlDB, userID, c.ID, credit.PayPaymentInput{
		Amount: c.MonthlyPayment, PaymentDate: time_util.NowUTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	var txID string
	for _, p := range paid.Schedule {
		if p.IsApplied && p.TransactionID != nil {
			txID = *p.TransactionID
			break
		}
	}
	if txID == "" {
		t.Fatal("expected payment tx")
	}

	var otherCat string
	if err := sqlDB.QueryRowContext(ctx, `
		SELECT id FROM categories WHERE user_id = $1 AND is_system = FALSE AND type = 'expense' LIMIT 1`,
		userID).Scan(&otherCat); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, `
		UPDATE transactions SET category_id = $1, subcategory_id = NULL WHERE id = $2`,
		otherCat, txID); err != nil {
		t.Fatal(err)
	}

	if err := credit.EnsureCreditPaymentCategories(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	var catName string
	if err := sqlDB.QueryRowContext(ctx, `
		SELECT c.name FROM transactions t
		JOIN categories c ON c.id = t.category_id
		WHERE t.id = $1`, txID).Scan(&catName); err != nil {
		t.Fatal(err)
	}
	if catName != "Кредиты" {
		t.Fatalf("expected backfill to Кредиты, got %q", catName)
	}

	if err := credit.EnsureCreditPaymentCategories(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
}

func TestApplyDuePaymentsCapsPaidAtPrincipal(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, -1, 0)
	localTime := time_util.NowUTC().In(time.FixedZone("MSK", 3*3600)).Format("15:04")

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    12_000,
		IssueDate:          issue,
		TermMonths:         1,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		DebitTimeLocal:     &localTime,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	overshoot := c.PrincipalAmount + 50_000
	_, err = sqlDB.ExecContext(ctx, `
		UPDATE credit_payments SET payment_date = (utc_now_text()::timestamp + interval '-1 day')::text, amount = $1
		WHERE credit_id = $2`, overshoot, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	cutoff, err := credit.TodayCutoffUTC("Europe/Moscow", time_util.NowUTC())
	if err != nil {
		t.Fatal(err)
	}
	n, err := credit.ApplyDuePayments(ctx, sqlDB, userID, cutoff, localTime)
	if err != nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Fatalf("applied %d", n)
	}
	got, err := credit.GetByID(ctx, sqlDB, userID, c.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.PaidAmount != c.PrincipalAmount {
		t.Fatalf("paid %d want principal %d", got.PaidAmount, c.PrincipalAmount)
	}
}

func TestApplyDuePaymentsCapsPaidAtPrincipalPrecreated(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, -1, 0)
	localTime := time_util.NowUTC().In(time.FixedZone("MSK", 3*3600)).Format("15:04")

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    12_000,
		IssueDate:          issue,
		TermMonths:         1,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		DebitTimeLocal:     &localTime,
		CreateTransactions: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	overshoot := c.PrincipalAmount + 50_000
	_, err = sqlDB.ExecContext(ctx, `
		UPDATE credit_payments SET payment_date = (utc_now_text()::timestamp + interval '-1 day')::text, amount = $1
		WHERE credit_id = $2`, overshoot, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	cutoff, err := credit.TodayCutoffUTC("Europe/Moscow", time_util.NowUTC())
	if err != nil {
		t.Fatal(err)
	}
	n, err := credit.ApplyDuePayments(ctx, sqlDB, userID, cutoff, localTime)
	if err != nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Fatalf("applied %d", n)
	}
	got, err := credit.GetByID(ctx, sqlDB, userID, c.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.PaidAmount != c.PrincipalAmount {
		t.Fatalf("paid %d want principal %d", got.PaidAmount, c.PrincipalAmount)
	}
}

func TestRepairMissingScheduleCapsPaidApply(t *testing.T) {
	ctx, handle, userID, walletID := seedCreditEnv(t)
	sqlDB := handle.DB()
	issue := time_util.NowUTC().AddDate(0, 1, 0)

	c, err := credit.Create(ctx, sqlDB, userID, credit.CreateInput{
		PrincipalAmount:    100_000,
		IssueDate:          issue,
		TermMonths:         3,
		InterestRate:       24,
		PaymentInterval:    credit.IntervalMonth,
		DebitWalletID:      walletID,
		CreateTransactions: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	var schedSum int64
	for _, p := range c.Schedule {
		schedSum += p.Amount
	}
	if schedSum <= c.PrincipalAmount {
		t.Fatalf("need interest schedule sum %d > principal %d", schedSum, c.PrincipalAmount)
	}
	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM credit_payments WHERE credit_id = $1`, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, `UPDATE credits SET paid_amount = $1 WHERE id = $2`, 10*c.PrincipalAmount, c.ID); err != nil {
		t.Fatal(err)
	}

	got, err := credit.GetByID(ctx, sqlDB, userID, c.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	var appliedSum int64
	appliedN := 0
	for _, p := range got.Schedule {
		if p.IsApplied {
			appliedSum += p.Amount
			appliedN++
		}
	}
	if appliedN == len(got.Schedule) {
		t.Fatalf("overpaid repair applied all %d slots (schedule sum %d principal %d)", appliedN, schedSum, c.PrincipalAmount)
	}
	if appliedSum > c.PrincipalAmount {
		t.Fatalf("applied amounts %d exceed principal %d", appliedSum, c.PrincipalAmount)
	}
}
