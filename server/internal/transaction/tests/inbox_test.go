package transaction_test

import (
	"context"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
)

func TestInboxListAndCount(t *testing.T) {
	mgr := db.OpenTestManager(t)
	ctx := context.Background()
	sqlDB := mgr.DB()

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, sqlDB, "inboxuser", hash, "Inbox", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}

	accID := "acc-inbox-1"
	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Cash', 'cash', 0, 'active', utc_now_text(), utc_now_text())`,
		accID, userID)
	if err != nil {
		t.Fatal(err)
	}

	_, err = transaction.Create(ctx, sqlDB, userID, transaction.CreateInput{
		WalletID:        accID,
		Type:            "expense",
		Amount:          1000,
		Description:     transaction.StrPtr("uncategorized e2e"),
		TransactionDate: mustParseTxDate(t, "2026-01-15 12:00:00"),
	})
	if err != nil {
		t.Fatal(err)
	}

	n, err := transaction.CountInboxOwned(ctx, sqlDB, []string{userID})
	if err != nil || n != 1 {
		t.Fatalf("count=%d err=%v", n, err)
	}

	res, err := transaction.ListInboxOwned(ctx, sqlDB, []string{userID}, 1, 20, "date_desc")
	if err != nil || res.Meta.Total != 1 || len(res.Data) != 1 {
		t.Fatalf("list=%+v err=%v", res, err)
	}
	if res.Data[0].CategoryID != nil {
		t.Fatalf("expected null category, got %v", res.Data[0].CategoryID)
	}
	if res.Data[0].Currency != "RUB" {
		t.Fatalf("inbox currency %q, want RUB", res.Data[0].Currency)
	}
}

func TestInboxCarriesWalletCurrency(t *testing.T) {
	mgr := db.OpenTestManager(t)
	ctx := context.Background()
	sqlDB := mgr.DB()

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, sqlDB, "inboxusd", hash, "Inbox USD", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	accID := "acc-inbox-usd"
	if _, err := sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, currency, created_at, updated_at)
		VALUES ($1, $2, 'USD', 'cash', 0, 'active', 'USD', utc_now_text(), utc_now_text())`,
		accID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := transaction.Create(ctx, sqlDB, userID, transaction.CreateInput{
		WalletID:        accID,
		Type:            "expense",
		Amount:          2500,
		Description:     transaction.StrPtr("usd inbox"),
		TransactionDate: mustParseTxDate(t, "2026-01-15 12:00:00"),
	}); err != nil {
		t.Fatal(err)
	}
	res, err := transaction.ListInboxOwned(ctx, sqlDB, []string{userID}, 1, 20, "date_desc")
	if err != nil || len(res.Data) != 1 {
		t.Fatalf("list=%+v err=%v", res, err)
	}
	if res.Data[0].Currency != "USD" {
		t.Fatalf("inbox currency %q, want USD", res.Data[0].Currency)
	}
}

func mustParseTxDate(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time_util.ParseUTC(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
