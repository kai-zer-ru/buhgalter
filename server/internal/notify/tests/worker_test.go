package notify_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/notify"
)

func TestWorkerCreditPaymentReminder(t *testing.T) {
	manager := db.OpenTestManager(t)

	ctx := context.Background()
	userID := "u-credit"
	now := time.Now().UTC()
	_, err := manager.DB().ExecContext(ctx, `
		INSERT INTO users (id, login, password_hash, display_name, is_admin, language, currency, timezone, theme, created_at, updated_at)
		VALUES ($1, 'creduser', 'hash', 'Cred', FALSE, 'ru', 'RUB', 'Europe/Moscow', 'light', $2, $3)`,
		userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, created_at, updated_at)
		VALUES ('acc-n', $1, 'Счёт', 'cash', 0, 'active', $2, $3)`, userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO credits (id, user_id, name, principal_amount, issue_date, term_months, interest_rate, payment_interval,
			paid_amount, monthly_payment, debit_wallet_id, added_retroactively, recorded_at, status, created_at, updated_at)
		VALUES ('cr-1', $1, 'Кредит', 100000, (utc_now_text()::timestamp + interval '-1 month')::text, 12, 0, 'month', 0, 10000, 'acc-n', FALSE, utc_now_text(), 'active', $2, $3)`,
		userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	payDate := now.Format("2006-01-02 15:04:05")
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO credit_payments (id, credit_id, amount, payment_date, kind, is_applied, exclude_from_stats, created_at)
		VALUES ('cp-1', 'cr-1', 10000, $1, 'scheduled', FALSE, FALSE, utc_now_text())`, payDate)
	if err != nil {
		t.Fatal(err)
	}

	var called bool
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer mock.Close()
	t.Setenv("BUHGALTER_TELEGRAM_BASE_URL", mock.URL)

	secret := "12345678901234567890123456789012"
	_, err = manager.DB().ExecContext(ctx, `UPDATE system_settings SET notification_secret_key = $1 WHERE id = 1`, secret)
	if err != nil {
		t.Fatal(err)
	}
	box, err := notify.NewSecretBox(secret)
	if err != nil {
		t.Fatal(err)
	}
	token, err := box.Encrypt("telegram-token")
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO notification_settings (
			user_id, telegram_enabled, telegram_bot_token, telegram_chat_id,
			max_enabled, trigger_debt, trigger_credit, trigger_planned, debt_days_before, credit_days_before,
			notification_time_local, updated_at
		) VALUES ($1, TRUE, $2, '12345', FALSE, FALSE, TRUE, FALSE, 1, 0, '00:00', $3)`,
		userID, token, now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}

	worker := notify.NewWorker(manager.DB(), slog.Default())
	settings := sqlNotificationSettings(t, manager, ctx, userID)
	if err := worker.RunForUser(ctx, userID, now, now.In(time.FixedZone("MSK", 3*3600)), settings); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("expected telegram notifier to be called")
	}
}

func TestWorkerCreditPaymentShortfall(t *testing.T) {
	manager := db.OpenTestManager(t)

	ctx := context.Background()
	userID := "u-credit-short"
	now := time.Now().UTC()
	_, err := manager.DB().ExecContext(ctx, `
		INSERT INTO users (id, login, password_hash, display_name, is_admin, language, currency, timezone, theme, created_at, updated_at)
		VALUES ($1, 'credshort', 'hash', 'Cred', FALSE, 'ru', 'RUB', 'Europe/Moscow', 'light', $2, $3)`,
		userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, created_at, updated_at)
		VALUES ('acc-short', $1, 'Счёт', 'cash', 880000, 880000, 'active', $2, $3)`, userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO credits (id, user_id, name, principal_amount, issue_date, term_months, interest_rate, payment_interval,
			paid_amount, monthly_payment, debit_wallet_id, added_retroactively, recorded_at, status, created_at, updated_at)
		VALUES ('cr-short', $1, 'Кредит', 100000, (utc_now_text()::timestamp + interval '-1 month')::text, 12, 0, 'month', 0, 10000, 'acc-short', FALSE, utc_now_text(), 'active', $2, $3)`,
		userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	payDate := now.Format("2006-01-02 15:04:05")
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO credit_payments (id, credit_id, amount, payment_date, kind, is_applied, exclude_from_stats, created_at)
		VALUES ('cp-short', 'cr-short', 1000000, $1, 'scheduled', FALSE, FALSE, utc_now_text())`, payDate)
	if err != nil {
		t.Fatal(err)
	}

	var called bool
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer mock.Close()
	t.Setenv("BUHGALTER_TELEGRAM_BASE_URL", mock.URL)

	secret := "12345678901234567890123456789012"
	_, err = manager.DB().ExecContext(ctx, `UPDATE system_settings SET notification_secret_key = $1 WHERE id = 1`, secret)
	if err != nil {
		t.Fatal(err)
	}
	box, err := notify.NewSecretBox(secret)
	if err != nil {
		t.Fatal(err)
	}
	token, err := box.Encrypt("telegram-token")
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO notification_settings (
			user_id, telegram_enabled, telegram_bot_token, telegram_chat_id,
			max_enabled, trigger_debt, trigger_credit, trigger_planned, trigger_negative_balance,
			debt_days_before, credit_days_before, notification_time_local, updated_at
		) VALUES ($1, TRUE, $2, '12345', FALSE, FALSE, TRUE, FALSE, TRUE, 1, 0, '00:00', $3)`,
		userID, token, now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}

	worker := notify.NewWorker(manager.DB(), slog.Default())
	settings := sqlNotificationSettings(t, manager, ctx, userID)
	if err := worker.RunForUser(ctx, userID, now, now.In(time.FixedZone("MSK", 3*3600)), settings); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("expected telegram notifier to be called")
	}
	var message string
	err = manager.DB().QueryRowContext(ctx, `
		SELECT message FROM notification_log WHERE user_id = $1 AND trigger_type = $2 ORDER BY created_at DESC LIMIT 1`,
		userID, notify.TriggerCreditPayment).Scan(&message)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(message, "На балансе не хватает 1 200.00 ₽!") {
		t.Fatalf("expected shortfall suffix in %q", message)
	}
}

func TestWorkerCreditPaymentNoShortfallWhenDisabled(t *testing.T) {
	manager := db.OpenTestManager(t)

	ctx := context.Background()
	userID := "u-credit-no-short"
	now := time.Now().UTC()
	_, err := manager.DB().ExecContext(ctx, `
		INSERT INTO users (id, login, password_hash, display_name, is_admin, language, currency, timezone, theme, created_at, updated_at)
		VALUES ($1, 'crednoshort', 'hash', 'Cred', FALSE, 'ru', 'RUB', 'Europe/Moscow', 'light', $2, $3)`,
		userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, created_at, updated_at)
		VALUES ('acc-noshort', $1, 'Счёт', 'cash', 0, 0, 'active', $2, $3)`, userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO credits (id, user_id, name, principal_amount, issue_date, term_months, interest_rate, payment_interval,
			paid_amount, monthly_payment, debit_wallet_id, added_retroactively, recorded_at, status, created_at, updated_at)
		VALUES ('cr-noshort', $1, 'Кредит', 100000, (utc_now_text()::timestamp + interval '-1 month')::text, 12, 0, 'month', 0, 10000, 'acc-noshort', FALSE, utc_now_text(), 'active', $2, $3)`,
		userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	payDate := now.Format("2006-01-02 15:04:05")
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO credit_payments (id, credit_id, amount, payment_date, kind, is_applied, exclude_from_stats, created_at)
		VALUES ('cp-noshort', 'cr-noshort', 1000000, $1, 'scheduled', FALSE, FALSE, utc_now_text())`, payDate)
	if err != nil {
		t.Fatal(err)
	}

	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer mock.Close()
	t.Setenv("BUHGALTER_TELEGRAM_BASE_URL", mock.URL)

	secret := "12345678901234567890123456789012"
	_, err = manager.DB().ExecContext(ctx, `UPDATE system_settings SET notification_secret_key = $1 WHERE id = 1`, secret)
	if err != nil {
		t.Fatal(err)
	}
	box, err := notify.NewSecretBox(secret)
	if err != nil {
		t.Fatal(err)
	}
	token, err := box.Encrypt("telegram-token")
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO notification_settings (
			user_id, telegram_enabled, telegram_bot_token, telegram_chat_id,
			max_enabled, trigger_debt, trigger_credit, trigger_planned, trigger_negative_balance,
			debt_days_before, credit_days_before, notification_time_local, updated_at
		) VALUES ($1, TRUE, $2, '12345', FALSE, FALSE, TRUE, FALSE, FALSE, 1, 0, '00:00', $3)`,
		userID, token, now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}

	worker := notify.NewWorker(manager.DB(), slog.Default())
	settings := sqlNotificationSettings(t, manager, ctx, userID)
	if err := worker.RunForUser(ctx, userID, now, now.In(time.FixedZone("MSK", 3*3600)), settings); err != nil {
		t.Fatal(err)
	}
	var message string
	err = manager.DB().QueryRowContext(ctx, `
		SELECT message FROM notification_log WHERE user_id = $1 AND trigger_type = $2 ORDER BY created_at DESC LIMIT 1`,
		userID, notify.TriggerCreditPayment).Scan(&message)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(message, "не хватает") {
		t.Fatalf("did not expect shortfall suffix in %q", message)
	}
}

func TestWorkerPlannedOperations(t *testing.T) {
	manager := db.OpenTestManager(t)

	ctx := context.Background()
	now := time.Now().UTC()
	userID := "u-plan"
	_, err := manager.DB().ExecContext(ctx, `
		INSERT INTO users (id, login, password_hash, display_name, is_admin, language, currency, timezone, theme, created_at, updated_at)
		VALUES ($1, 'planuser', 'hash', 'Plan', FALSE, 'ru', 'RUB', 'Europe/Moscow', 'light', $2, $3)`,
		userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, created_at, updated_at)
		VALUES ('acc-p', $1, 'Кошелёк', 'cash', 0, 'active', $2, $3)`, userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	catID := "cat-expense"
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO categories (id, user_id, name, type, icon, sort_order, is_primary, is_system, created_at)
		VALUES ($1, $2, 'Еда', 'expense', 'default', 0, TRUE, FALSE, $3)`,
		catID, userID, now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	txDate := now.Format("2006-01-02 15:04:05")
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO transactions (
			id, user_id, wallet_id, type, kind, amount, description, category_id,
			transaction_date, affects_balance, created_at, updated_at
		) VALUES ('tx-future', $1, 'acc-p', 'expense', 'future', 5000, 'Подписка', $2, $3, TRUE, $4, $5)`,
		userID, catID, txDate, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}

	var called bool
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer mock.Close()
	t.Setenv("BUHGALTER_TELEGRAM_BASE_URL", mock.URL)

	secret := "12345678901234567890123456789012"
	_, err = manager.DB().ExecContext(ctx, `UPDATE system_settings SET notification_secret_key = $1 WHERE id = 1`, secret)
	if err != nil {
		t.Fatal(err)
	}
	box, err := notify.NewSecretBox(secret)
	if err != nil {
		t.Fatal(err)
	}
	token, err := box.Encrypt("telegram-token")
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO notification_settings (
			user_id, telegram_enabled, telegram_bot_token, telegram_chat_id,
			max_enabled, trigger_debt, trigger_credit, trigger_planned, debt_days_before, credit_days_before,
			notification_time_local, updated_at
		) VALUES ($1, TRUE, $2, '12345', FALSE, FALSE, FALSE, TRUE, 1, 0, '00:00', $3)`,
		userID, token, now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}

	worker := notify.NewWorker(manager.DB(), slog.Default())
	settings := sqlNotificationSettings(t, manager, ctx, userID)
	msk := time.FixedZone("MSK", 3*3600)
	if err := worker.RunForUser(ctx, userID, now, now.In(msk), settings); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("expected planned operation notification")
	}
	var kind string
	if err := manager.DB().QueryRowContext(ctx, `SELECT kind FROM transactions WHERE id = 'tx-future'`).Scan(&kind); err != nil {
		t.Fatal(err)
	}
	if kind != "manual" {
		t.Fatalf("kind=%q, want manual", kind)
	}
}

func TestWorkerPlannedUSDWalletUsesDollarSymbol(t *testing.T) {
	manager := db.OpenTestManager(t)

	ctx := context.Background()
	now := time.Now().UTC()
	userID := "u-plan-usd"
	_, err := manager.DB().ExecContext(ctx, `
		INSERT INTO users (id, login, password_hash, display_name, is_admin, language, currency, timezone, theme, created_at, updated_at)
		VALUES ($1, 'planusd', 'hash', 'PlanUSD', FALSE, 'ru', 'RUB', 'Europe/Moscow', 'light', $2, $3)`,
		userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, currency, created_at, updated_at)
		VALUES ('acc-usd', $1, 'Dollars', 'cash', 0, 'active', 'USD', $2, $3)`, userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	catID := "cat-expense-usd"
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO categories (id, user_id, name, type, icon, sort_order, is_primary, is_system, created_at)
		VALUES ($1, $2, 'Еда', 'expense', 'default', 0, TRUE, FALSE, $3)`,
		catID, userID, now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	txDate := now.Format("2006-01-02 15:04:05")
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO transactions (
			id, user_id, wallet_id, type, kind, amount, description, category_id,
			transaction_date, affects_balance, created_at, updated_at
		) VALUES ('tx-future-usd', $1, 'acc-usd', 'expense', 'future', 1000, 'Coffee', $2, $3, TRUE, $4, $5)`,
		userID, catID, txDate, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}

	var gotBody string
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.WriteHeader(http.StatusOK)
	}))
	defer mock.Close()
	t.Setenv("BUHGALTER_TELEGRAM_BASE_URL", mock.URL)

	secret := "12345678901234567890123456789012"
	_, err = manager.DB().ExecContext(ctx, `UPDATE system_settings SET notification_secret_key = $1 WHERE id = 1`, secret)
	if err != nil {
		t.Fatal(err)
	}
	box, err := notify.NewSecretBox(secret)
	if err != nil {
		t.Fatal(err)
	}
	token, err := box.Encrypt("telegram-token")
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO notification_settings (
			user_id, telegram_enabled, telegram_bot_token, telegram_chat_id,
			max_enabled, trigger_debt, trigger_credit, trigger_planned, debt_days_before, credit_days_before,
			notification_time_local, updated_at
		) VALUES ($1, TRUE, $2, '12345', FALSE, FALSE, FALSE, TRUE, 1, 0, '00:00', $3)`,
		userID, token, now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}

	worker := notify.NewWorker(manager.DB(), slog.Default())
	settings := sqlNotificationSettings(t, manager, ctx, userID)
	msk := time.FixedZone("MSK", 3*3600)
	if err := worker.RunForUser(ctx, userID, now, now.In(msk), settings); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotBody, "$") {
		t.Fatalf("planned USD notify should use dollar symbol, body=%s", gotBody)
	}
	if strings.Contains(gotBody, "₽") {
		t.Fatalf("planned USD notify should not use profile ruble symbol, body=%s", gotBody)
	}
}

func TestWorkerPlannedOffDoesNotActivateFuture(t *testing.T) {
	manager := db.OpenTestManager(t)

	ctx := context.Background()
	now := time.Now().UTC()
	userID := "u-plan-off"
	_, err := manager.DB().ExecContext(ctx, `
		INSERT INTO users (id, login, password_hash, display_name, is_admin, language, currency, timezone, theme, created_at, updated_at)
		VALUES ($1, 'planoff', 'hash', 'PlanOff', FALSE, 'ru', 'RUB', 'Europe/Moscow', 'light', $2, $3)`,
		userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, created_at, updated_at)
		VALUES ('acc-p', $1, 'Кошелёк', 'cash', 0, 'active', $2, $3)`, userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	catID := "cat-expense"
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO categories (id, user_id, name, type, icon, sort_order, is_primary, is_system, created_at)
		VALUES ($1, $2, 'Еда', 'expense', 'default', 0, TRUE, FALSE, $3)`,
		catID, userID, now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	txDate := now.Format("2006-01-02 15:04:05")
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO transactions (
			id, user_id, wallet_id, type, kind, amount, description, category_id,
			transaction_date, affects_balance, created_at, updated_at
		) VALUES ('tx-future', $1, 'acc-p', 'expense', 'future', 5000, 'Подписка', $2, $3, TRUE, $4, $5)`,
		userID, catID, txDate, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}

	var called bool
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer mock.Close()
	t.Setenv("BUHGALTER_TELEGRAM_BASE_URL", mock.URL)

	secret := "12345678901234567890123456789012"
	_, err = manager.DB().ExecContext(ctx, `UPDATE system_settings SET notification_secret_key = $1 WHERE id = 1`, secret)
	if err != nil {
		t.Fatal(err)
	}
	box, err := notify.NewSecretBox(secret)
	if err != nil {
		t.Fatal(err)
	}
	token, err := box.Encrypt("telegram-token")
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO notification_settings (
			user_id, telegram_enabled, telegram_bot_token, telegram_chat_id,
			max_enabled, trigger_debt, trigger_credit, trigger_planned, debt_days_before, credit_days_before,
			notification_time_local, updated_at
		) VALUES ($1, TRUE, $2, '12345', FALSE, FALSE, FALSE, FALSE, 1, 0, '00:00', $3)`,
		userID, token, now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}

	worker := notify.NewWorker(manager.DB(), slog.Default())
	settings := sqlNotificationSettings(t, manager, ctx, userID)
	msk := time.FixedZone("MSK", 3*3600)
	if err := worker.RunForUser(ctx, userID, now, now.In(msk), settings); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("planned-off must not send")
	}
	var kind string
	if err := manager.DB().QueryRowContext(ctx, `SELECT kind FROM transactions WHERE id = 'tx-future'`).Scan(&kind); err != nil {
		t.Fatal(err)
	}
	if kind != "future" {
		t.Fatalf("kind=%q, want future", kind)
	}
}

func TestWorkerRunAllUsers(t *testing.T) {
	manager := db.OpenTestManager(t)
	worker := notify.NewWorker(manager.DB(), slog.Default())
	worker.Run(time.Now().UTC())
}

func TestWorkerSendsOverdueDebtNotification(t *testing.T) {
	manager := db.OpenTestManager(t)

	ctx := context.Background()
	userID := "u1"
	now := time.Now().UTC()
	_, err := manager.DB().ExecContext(ctx, `
		INSERT INTO users (id, login, password_hash, display_name, is_admin, language, currency, timezone, theme, created_at, updated_at)
		VALUES ($1, 'user', 'hash', 'User', FALSE, 'ru', 'RUB', 'Europe/Moscow', 'light', $2, $3)`,
		userID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `INSERT INTO debtors (id, user_id, name, created_at) VALUES ('debtor-1', $1, 'Денис', $2)`, userID, now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	dueDate := now.Add(-24 * time.Hour).Format("2006-01-02 15:04:05")
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO debts (id, user_id, debtor_id, direction, amount, affects_balance, debt_date, due_date, is_settled, created_at)
		VALUES ('debt-1', $1, 'debtor-1', 'lent', 100000, FALSE, $2, $3, FALSE, $4)`,
		userID, now.Format("2006-01-02 15:04:05"), dueDate, now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}

	var called bool
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer mock.Close()
	t.Setenv("BUHGALTER_TELEGRAM_BASE_URL", mock.URL)

	secret := "12345678901234567890123456789012"
	_, err = manager.DB().ExecContext(ctx, `UPDATE system_settings SET notification_secret_key = $1 WHERE id = 1`, secret)
	if err != nil {
		t.Fatal(err)
	}
	box, err := notify.NewSecretBox(secret)
	if err != nil {
		t.Fatal(err)
	}
	token, err := box.Encrypt("telegram-token")
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.DB().ExecContext(ctx, `
		INSERT INTO notification_settings (
			user_id, telegram_enabled, telegram_bot_token, telegram_chat_id,
			max_enabled, trigger_debt, trigger_credit, trigger_planned, debt_days_before, credit_days_before,
			notification_time_local, updated_at
		) VALUES ($1, TRUE, $2, '12345', FALSE, TRUE, FALSE, FALSE, 1, 1, '00:00', $3)`,
		userID, token, now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}

	worker := notify.NewWorker(manager.DB(), slog.Default())
	settings := sqlNotificationSettings(t, manager, ctx, userID)
	if err := worker.RunForUser(ctx, userID, now, now.In(time.FixedZone("MSK", 3*3600)), settings); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("expected telegram notifier to be called")
	}

	var count int
	if err := manager.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM notification_log WHERE user_id = $1 AND trigger_type = $2`, userID, notify.TriggerDebtOverdue).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Fatal("expected notification log entry")
	}
}

func TestParseNotificationSendTime(t *testing.T) {
	h, m := notify.ParseNotificationSendTime("09:30")
	if h != 9 || m != 30 {
		t.Fatalf("time %d:%d", h, m)
	}
	h, m = notify.ParseNotificationSendTime("bad")
	if h != 0 || m != 0 {
		t.Fatalf("bad time %d:%d", h, m)
	}
}

func TestPickDebtTrigger(t *testing.T) {
	t.Parallel()

	settings := sqlcdb.NotificationSetting{
		DebtDaysBefore:                2,
		MyDebtOverdueDaysLimit:        7,
		OwedDebtOverdueStartAfterDays: 3,
		OwedDebtOverdueDaysLimit:      5,
	}

	if trigger, ok := notify.PickDebtTrigger(settings, "borrowed", 2); !ok || trigger != notify.TriggerDebtDueSoon {
		t.Fatalf("expected borrowed due soon for diff=2, got ok=%v trigger=%q", ok, trigger)
	}
	if trigger, ok := notify.PickDebtTrigger(settings, "borrowed", 0); !ok || trigger != notify.TriggerDebtDueSoon {
		t.Fatalf("expected borrowed due soon for diff=0, got ok=%v trigger=%q", ok, trigger)
	}
	if trigger, ok := notify.PickDebtTrigger(settings, "borrowed", -7); !ok || trigger != notify.TriggerDebtOverdue {
		t.Fatalf("expected borrowed overdue for diff=-7, got ok=%v trigger=%q", ok, trigger)
	}
	if _, ok := notify.PickDebtTrigger(settings, "borrowed", -8); ok {
		t.Fatal("expected borrowed overdue limit to stop at day 8")
	}

	if trigger, ok := notify.PickDebtTrigger(settings, "lent", 0); !ok || trigger != notify.TriggerDebtDueSoon {
		t.Fatalf("expected lent due day trigger, got ok=%v trigger=%q", ok, trigger)
	}
	if _, ok := notify.PickDebtTrigger(settings, "lent", -3); ok {
		t.Fatal("expected lent overdue delay to skip first 3 overdue days")
	}
	if trigger, ok := notify.PickDebtTrigger(settings, "lent", -4); !ok || trigger != notify.TriggerDebtOverdue {
		t.Fatalf("expected lent overdue trigger starting after delay, got ok=%v trigger=%q", ok, trigger)
	}
	if _, ok := notify.PickDebtTrigger(settings, "lent", -9); ok {
		t.Fatal("expected lent overdue limit to stop after configured send days")
	}
}

func sqlNotificationSettings(t *testing.T, manager *db.Manager, ctx context.Context, userID string) sqlcdb.NotificationSetting {
	t.Helper()
	settings, err := sqlcdb.New(manager.DB()).GetNotificationSettings(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	return settings
}
