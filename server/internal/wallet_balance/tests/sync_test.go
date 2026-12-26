package wallet_balance_test

import (
	"context"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

func TestComputeAndRefreshBalance(t *testing.T) {
	ctx := context.Background()
	mgr := db.OpenTestManager(t)
	sqlDB := mgr.DB()

	userID := "user-1"
	walletID := "acc-1"
	_, err := sqlDB.ExecContext(ctx, `INSERT INTO users (id, login, password_hash, timezone) VALUES ($1, 'test', 'hash', 'UTC')`, userID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Test', 'cash', 100000, 100000, 'active', utc_now_text(), utc_now_text())`,
		walletID, userID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO transactions (id, user_id, wallet_id, type, kind, amount, transaction_date, created_at, updated_at)
		VALUES ('tx-1', $1, $2, 'income', 'manual', 5000, utc_now_text(), utc_now_text(), utc_now_text())`,
		userID, walletID)
	if err != nil {
		t.Fatal(err)
	}

	if err := wallet_balance.Refresh(ctx, sqlDB, userID, walletID); err != nil {
		t.Fatal(err)
	}

	var stored int64
	err = sqlDB.QueryRowContext(ctx, `SELECT current_balance FROM wallets WHERE id = $1`, walletID).Scan(&stored)
	if err != nil {
		t.Fatal(err)
	}
	if stored != 105000 {
		t.Fatalf("expected stored balance 105000, got %d", stored)
	}
}

func TestComputeAllAsOfCutoff(t *testing.T) {
	ctx := context.Background()
	mgr := db.OpenTestManager(t)
	sqlDB := mgr.DB()

	userID := "user-1"
	walletID := "acc-1"
	_, err := sqlDB.ExecContext(ctx, `INSERT INTO users (id, login, password_hash, timezone) VALUES ($1, 'test', 'hash', 'UTC')`, userID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Test', 'cash', 100000, 100000, 'active', '2020-01-01 00:00:00', '2020-01-01 00:00:00')`,
		walletID, userID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO transactions (id, user_id, wallet_id, type, kind, amount, affects_balance, transaction_date, created_at, updated_at)
		VALUES ('tx-jan', $1, $2, 'expense', 'manual', 10000, TRUE, '2026-01-10 11:00:00', utc_now_text(), utc_now_text())`,
		userID, walletID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO transactions (id, user_id, wallet_id, type, kind, amount, affects_balance, transaction_date, created_at, updated_at)
		VALUES ('tx-feb', $1, $2, 'expense', 'manual', 5000, TRUE, '2026-02-15 11:00:00', utc_now_text(), utc_now_text())`,
		userID, walletID)
	if err != nil {
		t.Fatal(err)
	}

	janEnd, err := wallet_balance.ComputeAllAsOf(ctx, sqlDB, userID, "2026-01-31 23:59:59")
	if err != nil {
		t.Fatal(err)
	}
	if janEnd[walletID] != 90000 {
		t.Fatalf("jan as-of want 90000, got %d", janEnd[walletID])
	}
	febEnd, err := wallet_balance.ComputeAllAsOf(ctx, sqlDB, userID, "2026-02-28 23:59:59")
	if err != nil {
		t.Fatal(err)
	}
	if febEnd[walletID] != 85000 {
		t.Fatalf("feb as-of want 85000, got %d", febEnd[walletID])
	}
}
