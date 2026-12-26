package notify_test

import (
	"context"
	"strings"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/notify"
)

func TestFormatWithBalanceShortfallAppendsSuffix(t *testing.T) {
	manager := db.OpenTestManager(t)

	ctx := context.Background()
	userID := "u-bal"
	now := mustTime("2026-06-01 12:00:00")
	_, err := manager.DB().ExecContext(ctx, `
		INSERT INTO users (id, login, password_hash, display_name, is_admin, language, currency, timezone, theme, created_at, updated_at)
		VALUES ($1, 'baluser', 'hash', 'Bal', FALSE, 'ru', 'RUB', 'Europe/Moscow', 'light', $2, $3)`,
		userID, now.Format("2006-01-02 15:04:05"), now.Format("2006-01-02 15:04:05"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, created_at, updated_at)
		VALUES ('acc-bal', $1, 'Счёт', 'cash', 880000, 880000, 'active', $2, $3)`,
		userID, now.Format("2006-01-02 15:04:05"), now.Format("2006-01-02 15:04:05"))
	if err != nil {
		t.Fatal(err)
	}

	q := sqlcdb.New(manager.DB())
	lookup := notify.NewBalanceLookup(q, userID)
	mainText := "Платёж по кредиту «Кредит»: 10 000.00 ₽. Дата: сегодня"
	const externalURL = "https://buhgalter.example"
	text, shortfallData, err := notify.FormatWithBalanceShortfall(ctx, lookup, true, "ru", "RUB", map[string]*string{}, mainText, "acc-bal", 1000000, externalURL)
	if err != nil {
		t.Fatal(err)
	}
	if shortfallData == nil {
		t.Fatal("expected shortfall applied")
	}
	if shortfallData["amount"] != "1 200.00 ₽" {
		t.Fatalf("shortfall amount for keyboard: %q", shortfallData["amount"])
	}
	wantWalletURL := externalURL + "/wallets/acc-bal"
	if shortfallData["wallet_url"] != wantWalletURL {
		t.Fatalf("shortfall wallet_url: %q, want %q", shortfallData["wallet_url"], wantWalletURL)
	}
	if !strings.Contains(text, mainText) {
		t.Fatalf("expected main text preserved: %q", text)
	}
	if !strings.Contains(text, "На балансе не хватает 1 200.00 ₽!") {
		t.Fatalf("expected shortfall suffix, got: %q", text)
	}
}

func TestFormatWithBalanceShortfallDisabled(t *testing.T) {
	manager := db.OpenTestManager(t)

	ctx := context.Background()
	userID := "u-bal-off"
	now := mustTime("2026-06-01 12:00:00")
	_, err := manager.DB().ExecContext(ctx, `
		INSERT INTO users (id, login, password_hash, display_name, is_admin, language, currency, timezone, theme, created_at, updated_at)
		VALUES ($1, 'baloff', 'hash', 'Bal', FALSE, 'ru', 'RUB', 'Europe/Moscow', 'light', $2, $3)`,
		userID, now.Format("2006-01-02 15:04:05"), now.Format("2006-01-02 15:04:05"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, created_at, updated_at)
		VALUES ('acc-off', $1, 'Счёт', 'cash', 0, 0, 'active', $2, $3)`,
		userID, now.Format("2006-01-02 15:04:05"), now.Format("2006-01-02 15:04:05"))
	if err != nil {
		t.Fatal(err)
	}

	q := sqlcdb.New(manager.DB())
	lookup := notify.NewBalanceLookup(q, userID)
	mainText := "Платёж: 10 000.00 ₽"
	text, shortfallData, err := notify.FormatWithBalanceShortfall(ctx, lookup, false, "ru", "RUB", map[string]*string{}, mainText, "acc-off", 1000000, "")
	if err != nil {
		t.Fatal(err)
	}
	if shortfallData != nil {
		t.Fatal("expected shortfall not applied when disabled")
	}
	if text != mainText {
		t.Fatalf("expected unchanged text, got %q", text)
	}
}

func TestFormatWithBalanceShortfallSufficientFunds(t *testing.T) {
	manager := db.OpenTestManager(t)

	ctx := context.Background()
	userID := "u-bal-ok"
	now := mustTime("2026-06-01 12:00:00")
	_, err := manager.DB().ExecContext(ctx, `
		INSERT INTO users (id, login, password_hash, display_name, is_admin, language, currency, timezone, theme, created_at, updated_at)
		VALUES ($1, 'balok', 'hash', 'Bal', FALSE, 'ru', 'RUB', 'Europe/Moscow', 'light', $2, $3)`,
		userID, now.Format("2006-01-02 15:04:05"), now.Format("2006-01-02 15:04:05"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, created_at, updated_at)
		VALUES ('acc-ok', $1, 'Счёт', 'cash', 2000000, 2000000, 'active', $2, $3)`,
		userID, now.Format("2006-01-02 15:04:05"), now.Format("2006-01-02 15:04:05"))
	if err != nil {
		t.Fatal(err)
	}

	q := sqlcdb.New(manager.DB())
	lookup := notify.NewBalanceLookup(q, userID)
	mainText := "Платёж: 10 000.00 ₽"
	text, shortfallData, err := notify.FormatWithBalanceShortfall(ctx, lookup, true, "ru", "RUB", map[string]*string{}, mainText, "acc-ok", 1000000, "https://buhgalter.example")
	if err != nil {
		t.Fatal(err)
	}
	if shortfallData != nil {
		t.Fatal("expected shortfall not applied when funds sufficient")
	}
	if text != mainText {
		t.Fatalf("expected unchanged text when balance is enough, got %q", text)
	}
}
