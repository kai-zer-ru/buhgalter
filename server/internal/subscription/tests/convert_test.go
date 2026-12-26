package subscription_test

import (
	"context"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/recurring"
	"github.com/kai-zer-ru/buhgalter/internal/subscription"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

func setupConvert(t *testing.T) (*db.Manager, string, string, string) {
	t.Helper()
	mgr := db.OpenTestManager(t)
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "cuser", "hash", "C", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	accID := "acc-1"
	now := time_util.FormatUTC(time_util.NowUTC())
	if _, err := mgr.DB().ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Cash', 'cash', 0, 0, 'active', $3, $4)`, accID, userID, now, now); err != nil {
		t.Fatal(err)
	}
	catID := "cat-1"
	if _, err := mgr.DB().ExecContext(ctx, `
		INSERT INTO categories (id, user_id, name, type, icon, sort_order, is_primary, is_system, created_at)
		VALUES ($1, $2, 'Misc', 'expense', 'default', 0, TRUE, FALSE, $3)`, catID, userID, now); err != nil {
		t.Fatal(err)
	}
	return mgr, userID, accID, catID
}

func TestConvertPreservesExplicitTimeLocal(t *testing.T) {
	mgr, userID, accID, catID := setupConvert(t)
	ctx := context.Background()
	day := int64(15)
	op, err := recurring.Create(ctx, mgr.DB(), userID, recurring.Input{
		Type: "expense", Amount: 10000, WalletID: accID, CategoryID: catID,
		Period: "month", DayOfMonth: &day,
		StartDate: time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
		TimeLocal: "14:30", Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := subscription.ConvertFromRecurring(ctx, mgr.DB(), userID, op.ID, "", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Subscription.TimeLocal != "14:30" {
		t.Fatalf("got time_local %q want 14:30", res.Subscription.TimeLocal)
	}
}

func TestConvertPreservesMidnightTimeLocal(t *testing.T) {
	mgr, userID, accID, catID := setupConvert(t)
	ctx := context.Background()
	day := int64(10)
	op, err := recurring.Create(ctx, mgr.DB(), userID, recurring.Input{
		Type: "expense", Amount: 29900, WalletID: accID, CategoryID: catID,
		Period: "month", DayOfMonth: &day,
		StartDate: time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC),
		TimeLocal: "00:00", Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := subscription.ConvertFromRecurring(ctx, mgr.DB(), userID, op.ID, "Яндекс Плюс", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Subscription.TimeLocal != "00:00" {
		t.Fatalf("got time_local %q want 00:00", res.Subscription.TimeLocal)
	}
}
