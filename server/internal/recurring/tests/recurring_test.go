package recurring_test

import (
	"context"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/category"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/recurring"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
	"github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

func seedRecurringEnv(t *testing.T) (context.Context, *db.Handle, string, string, string) {
	t.Helper()
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })
	ctx := context.Background()
	sqlDB := mgr.DB()

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, sqlDB, "recuser", hash, "Recurring", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}

	walletID := "acc-rec"
	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Кошелёк', 'cash', 100000, 'active', utc_now_text(), utc_now_text())`,
		walletID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if err := wallet_balance.Refresh(ctx, sqlDB, userID, walletID); err != nil {
		t.Fatal(err)
	}

	cats, err := category.ListByUser(ctx, sqlDB, userID, "expense")
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) == 0 {
		t.Fatal("expected expense categories")
	}

	return ctx, db.NewHandle(mgr), userID, walletID, cats[0].ID
}

func TestApplyDueUpdatesWalletBalance(t *testing.T) {
	ctx, handle, userID, walletID, categoryID := seedRecurringEnv(t)
	sqlDB := handle.DB()

	startDate := time_util.NowUTC().AddDate(0, -1, 0)
	day := int64(startDate.Day())
	op, err := recurring.Create(ctx, sqlDB, userID, recurring.Input{
		Type:       "expense",
		Amount:     5_000,
		WalletID:   walletID,
		CategoryID: categoryID,
		Period:     "month",
		DayOfMonth: &day,
		StartDate:  startDate,
		TimeLocal:  "08:00",
		Active:     true,
	})
	if err != nil {
		t.Fatal(err)
	}

	past := time_util.FormatUTC(time_util.NowUTC().Add(-time.Hour))
	_, err = sqlDB.ExecContext(ctx, `UPDATE recurring_operations SET next_run_at = $1 WHERE id = $2`, past, op.ID)
	if err != nil {
		t.Fatal(err)
	}

	applied, err := recurring.ApplyDue(ctx, sqlDB, userID, time_util.NowUTC(), "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if applied != 1 {
		t.Fatalf("expected 1 applied operation, got %d", applied)
	}

	var balance int64
	err = sqlDB.QueryRowContext(ctx, `SELECT current_balance FROM wallets WHERE id = $1`, walletID).Scan(&balance)
	if err != nil {
		t.Fatal(err)
	}
	if balance != 95_000 {
		t.Fatalf("expected balance 95000 after recurring expense 5000, got %d", balance)
	}
}

func TestApplyDueRollsBackChargeIfMarkFails(t *testing.T) {
	ctx, handle, userID, walletID, categoryID := seedRecurringEnv(t)
	sqlDB := handle.DB()

	startDate := time_util.NowUTC().AddDate(0, -1, 0)
	day := int64(startDate.Day())
	op, err := recurring.Create(ctx, sqlDB, userID, recurring.Input{
		Type:       "expense",
		Amount:     5_000,
		WalletID:   walletID,
		CategoryID: categoryID,
		Period:     "month",
		DayOfMonth: &day,
		StartDate:  startDate,
		TimeLocal:  "08:00",
		Active:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	past := time_util.FormatUTC(time_util.NowUTC().Add(-time.Hour))
	if _, err = sqlDB.ExecContext(ctx, `UPDATE recurring_operations SET next_run_at = $1 WHERE id = $2`, past, op.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`
	CREATE OR REPLACE FUNCTION test_fail_recurring_mark()
	RETURNS trigger AS $$
	BEGIN
		RAISE EXCEPTION 'test-fail-mark';
	END;
	$$ LANGUAGE plpgsql;
`); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`
	CREATE TRIGGER test_fail_recurring_mark
	AFTER UPDATE OF next_run_at ON recurring_operations
	FOR EACH ROW EXECUTE FUNCTION test_fail_recurring_mark();
`); err != nil {
		t.Fatal(err)
	}

	applied, err := recurring.ApplyDue(ctx, sqlDB, userID, time_util.NowUTC(), "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if applied != 0 {
		t.Fatalf("applied %d, want 0", applied)
	}
	var txs int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM transactions WHERE user_id = $1`, userID).Scan(&txs); err != nil {
		t.Fatal(err)
	}
	if txs != 0 {
		t.Fatalf("transactions after failed mark = %d, want 0", txs)
	}
}
