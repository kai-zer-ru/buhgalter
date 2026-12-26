package notification_intercept_test

import (
	"context"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/bank"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/notification_intercept"
)

func TestReplaceSettingsValidatesWalletType(t *testing.T) {
	ctx := context.Background()
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, mgr.DB(), "u1", hash, "User", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	q := sqlcdb.New(mgr.DB())
	if err := q.InsertWallet(ctx, sqlcdb.InsertWalletParams{
		ID:             "acc-cash",
		UserID:         userID,
		Name:           "Cash",
		Type:           "cash",
		InitialBalance: 0,
		CurrentBalance: 0,
		IsPrimary:      true,
		CreatedAt:      "2020-01-01T00:00:00Z",
		UpdatedAt:      "2020-01-01T00:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}

	_, err = notification_intercept.ReplaceSettings(ctx, mgr.DB(), userID, notification_intercept.UpdateInput{
		BankBindings: []notification_intercept.BankBinding{{
			PackageName: "ru.sberbankmobile",
			BankID:      "sberbank",
			WalletID:    "acc-cash",
		}},
	})
	if err == nil || err.Error() != "ERR_NOTIFICATION_INTERCEPT_WALLET_TYPE" {
		t.Fatalf("expected wallet type error, got %v", err)
	}
}

func TestGetReplaceRoundTrip(t *testing.T) {
	ctx := context.Background()
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, mgr.DB(), "u2", hash, "User", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	if err := bank.SeedIfEmpty(ctx, mgr.DB()); err != nil {
		t.Fatal(err)
	}
	_, err = mgr.DB().ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, bank_id, initial_balance, current_balance, status, is_primary, created_at, updated_at)
		VALUES ($1, $2, 'Bank', 'bank', 'tinkoff', 0, 0, 'active', TRUE, utc_now_text(), utc_now_text())`,
		"acc-bank", userID)
	if err != nil {
		t.Fatal(err)
	}

	in := notification_intercept.UpdateInput{
		BankBindings: []notification_intercept.BankBinding{{
			PackageName: "com.idamob.tinkoff.android",
			BankID:      "tinkoff",
			WalletID:    "acc-bank",
		}},
		CardBindings: []notification_intercept.CardBinding{{
			BankID:   "tinkoff",
			Last4:    "4242",
			WalletID: "acc-bank",
		}},
	}
	saved, err := notification_intercept.ReplaceSettings(ctx, mgr.DB(), userID, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.BankBindings) != 1 {
		t.Fatalf("bank bindings: %+v", saved.BankBindings)
	}
	got, err := notification_intercept.GetSettings(ctx, mgr.DB(), userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.BankBindings) != 1 || got.BankBindings[0].WalletID != "acc-bank" {
		t.Fatalf("bank: %+v", got.BankBindings)
	}
	if len(got.CardBindings) != 1 || got.CardBindings[0].Last4 != "4242" {
		t.Fatalf("card: %+v", got.CardBindings)
	}
}
