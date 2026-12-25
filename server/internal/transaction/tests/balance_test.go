package transaction_test

import (
	"context"
	"database/sql"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
	"github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })
	return mgr.DB()
}

func seedUserWallet(t *testing.T, database *sql.DB) (userID, walletID string) {
	t.Helper()
	ctx := context.Background()
	userID = "user-1"
	walletID = "acc-1"
	_, err := database.ExecContext(ctx, `INSERT INTO users (id, login, password_hash, timezone) VALUES ($1, 'test', 'hash', 'UTC')`, userID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = database.ExecContext(ctx, `INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, created_at, updated_at) VALUES ($1, $2, 'Test', 'cash', 100000, 100000, 'active', utc_now_text(), utc_now_text())`, walletID, userID)
	if err != nil {
		t.Fatal(err)
	}
	return userID, walletID
}

var testTxSeq atomic.Uint64

func insertTx(t *testing.T, database *sql.DB, userID, walletID, txType, kind, date string, amount int64) {
	t.Helper()
	id := fmt.Sprintf("tx-%d", testTxSeq.Add(1))
	_, err := database.ExecContext(context.Background(), `
		INSERT INTO transactions (id, user_id, wallet_id, type, kind, amount, transaction_date, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, utc_now_text(), utc_now_text())`,
		id, userID, walletID, txType, kind, amount, date)
	if err != nil {
		t.Fatal(err)
	}
}

func TestBalanceManualOnly(t *testing.T) {
	database := testDB(t)
	userID, walletID := seedUserWallet(t, database)
	now := time_util.FormatUTC(time_util.NowUTC())
	past := time_util.FormatUTC(time_util.NowUTC().Add(-24 * time.Hour))

	insertTx(t, database, userID, walletID, "income", "manual", past, 5000)
	insertTx(t, database, userID, walletID, "income", "manual", past, 5000)
	insertTx(t, database, userID, walletID, "expense", "manual", past, 2000)
	if err := wallet_balance.Refresh(context.Background(), database, userID, walletID); err != nil {
		t.Fatal(err)
	}

	bal, err := transaction.Balance(context.Background(), database, userID, walletID, 100000)
	if err != nil {
		t.Fatal(err)
	}
	// 100000 + 5000 + 5000 - 2000 = 108000
	if bal != 108000 {
		t.Fatalf("expected 108000, got %d", bal)
	}

	insertTx(t, database, userID, walletID, "income", "future", now, 99999)
	bal2, err := transaction.Balance(context.Background(), database, userID, walletID, 100000)
	if err != nil {
		t.Fatal(err)
	}
	if bal2 != 108000 {
		t.Fatalf("future should not affect balance, got %d", bal2)
	}
}

func futureInCurrentMonthUTC(t *testing.T) time.Time {
	t.Helper()
	now := time_util.NowUTC()
	_, monthEnd, err := time_util.MonthBoundsUTC("UTC", now)
	if err != nil {
		t.Fatal(err)
	}
	monthEndTime, err := time_util.ParseUTC(monthEnd)
	if err != nil {
		t.Fatal(err)
	}
	future := now.Add(48 * time.Hour)
	if !future.Before(monthEndTime) {
		future = monthEndTime.Add(-time.Hour)
	}
	if !future.After(now) {
		t.Skip("no room for future transaction in current month")
	}
	return future
}

func TestForecastWithFutureInMonth(t *testing.T) {
	database := testDB(t)
	userID, walletID := seedUserWallet(t, database)
	past := time_util.FormatUTC(time_util.NowUTC().Add(-24 * time.Hour))
	future := time_util.FormatUTC(futureInCurrentMonthUTC(t))

	insertTx(t, database, userID, walletID, "expense", "manual", past, 1000)
	insertTx(t, database, userID, walletID, "expense", "future", future, 3000)

	if err := wallet_balance.Refresh(context.Background(), database, userID, walletID); err != nil {
		t.Fatal(err)
	}
	bal, err := transaction.Balance(context.Background(), database, userID, walletID, 100000)
	if err != nil {
		t.Fatal(err)
	}
	tz, err := transaction.UserTimezone(context.Background(), database, userID)
	if err != nil {
		t.Fatal(err)
	}
	forecasts, err := wallet_balance.ForecastsByUser(context.Background(), database, userID, tz, map[string]int64{walletID: bal})
	if err != nil {
		t.Fatal(err)
	}
	fc := forecasts[walletID]
	forecast, hasFuture := fc.Balance, fc.HasFutureThisMonth
	if !hasFuture {
		t.Fatal("expected has_future_this_month")
	}
	// 99000 - 3000 future expense = 96000
	if forecast != 96000 {
		t.Fatalf("expected forecast 96000, got %d", forecast)
	}
}

func TestResolveKindFuture(t *testing.T) {
	database := testDB(t)
	userID, _ := seedUserWallet(t, database)
	future := time_util.NowUTC().Add(72 * time.Hour)
	kind, err := transaction.ResolveKindForDate(context.Background(), database, userID, future)
	if err != nil {
		t.Fatal(err)
	}
	if kind != "future" {
		t.Fatalf("expected future, got %s", kind)
	}
	past := time_util.NowUTC().Add(-time.Hour)
	kind2, err := transaction.ResolveKindForDate(context.Background(), database, userID, past)
	if err != nil {
		t.Fatal(err)
	}
	if kind2 != "manual" {
		t.Fatalf("expected manual, got %s", kind2)
	}
}
