package scheduler_test

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/features"
	"github.com/kai-zer-ru/buhgalter/internal/scheduler"
)

func testScheduler(t *testing.T) (*scheduler.Scheduler, *sql.DB, string) {
	t.Helper()
	mgr := db.OpenTestManager(t)
	sqlDB := mgr.DB()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	name := "sched"
	if err := sqlcdb.New(sqlDB).InsertUser(context.Background(), sqlcdb.InsertUserParams{
		ID:           "user-1",
		Login:        "sched",
		PasswordHash: "x",
		DisplayName:  &name,
		IsAdmin:      false,
		Status:       "active",
	}); err != nil {
		t.Fatal(err)
	}
	s := scheduler.New(
		&scheduler.CreditRunner{DB: sqlDB, Logger: logger},
		&scheduler.RecurringRunner{DB: sqlDB, Logger: logger},
		&scheduler.SubscriptionRunner{DB: sqlDB, Logger: logger},
		nil,
		logger,
	)
	return s, sqlDB, "user-1"
}

func slotKey(now time.Time) string {
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		panic(err)
	}
	return now.In(loc).Format("2006-01-02 15:04")
}

func TestLastRunStampedAfterSuccessfulApplyDue(t *testing.T) {
	s, _, uid := testScheduler(t)
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	want := slotKey(now)

	s.RunCreditPayments(now)
	s.RunRecurring(now)
	s.RunSubscriptions(now)

	if s.CreditLastRun[uid] != want {
		t.Fatalf("credit lastRun=%q want %q", s.CreditLastRun[uid], want)
	}
	if s.RecurringLastRun[uid] != want {
		t.Fatalf("recurring lastRun=%q want %q", s.RecurringLastRun[uid], want)
	}
	if s.SubscriptionLastRun[uid] != want {
		t.Fatalf("subscription lastRun=%q want %q", s.SubscriptionLastRun[uid], want)
	}

	s.RunCreditPayments(now)
	s.RunRecurring(now)
	s.RunSubscriptions(now)

	if s.CreditLastRun[uid] != want || s.RecurringLastRun[uid] != want || s.SubscriptionLastRun[uid] != want {
		t.Fatalf("second pass lastRun credit=%q recurring=%q sub=%q want %q",
			s.CreditLastRun[uid], s.RecurringLastRun[uid], s.SubscriptionLastRun[uid], want)
	}
}

func TestLastRunNotStampedWhenApplyDueFails(t *testing.T) {
	s, sqlDB, uid := testScheduler(t)
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

	if _, err := sqlDB.Exec(`ALTER TABLE credit_payments RENAME TO credit_payments_off`); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`ALTER TABLE recurring_operations RENAME TO recurring_operations_off`); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`ALTER TABLE subscriptions RENAME TO subscriptions_off`); err != nil {
		t.Fatal(err)
	}

	s.RunCreditPayments(now)
	s.RunRecurring(now)
	s.RunSubscriptions(now)

	if _, ok := s.CreditLastRun[uid]; ok {
		t.Fatalf("credit lastRun set on error: %q", s.CreditLastRun[uid])
	}
	if _, ok := s.RecurringLastRun[uid]; ok {
		t.Fatalf("recurring lastRun set on error: %q", s.RecurringLastRun[uid])
	}
	if _, ok := s.SubscriptionLastRun[uid]; ok {
		t.Fatalf("subscription lastRun set on error: %q", s.SubscriptionLastRun[uid])
	}

	if _, err := sqlDB.Exec(`ALTER TABLE credit_payments_off RENAME TO credit_payments`); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`ALTER TABLE recurring_operations_off RENAME TO recurring_operations`); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`ALTER TABLE subscriptions_off RENAME TO subscriptions`); err != nil {
		t.Fatal(err)
	}

	s.RunCreditPayments(now)
	s.RunRecurring(now)
	s.RunSubscriptions(now)

	want := slotKey(now)
	if s.CreditLastRun[uid] != want || s.RecurringLastRun[uid] != want || s.SubscriptionLastRun[uid] != want {
		t.Fatalf("retry after repair lastRun credit=%q recurring=%q sub=%q want %q",
			s.CreditLastRun[uid], s.RecurringLastRun[uid], s.SubscriptionLastRun[uid], want)
	}
}

func TestBudgetCopyForwardRunsOnceOnTheFirst(t *testing.T) {
	s, sqlDB, uid := testScheduler(t)
	s.Budget = &scheduler.BudgetRunner{DB: sqlDB}
	// 2026-10-31 11:00 UTC is 2026-11-01 01:00 in Pacific/Kiritimati (UTC+14)
	// and still 31 October in UTC and Europe/Moscow.
	setSchedulerTimezone(t, sqlDB, uid, "Pacific/Kiritimati")
	if _, err := sqlDB.Exec(`
		INSERT INTO budgets (
			id, user_id, name, scope, amount, period, month, copy_forward,
			alert_at_percent, is_active, created_at, updated_at
		) VALUES ('b-nov', $1, 'Ноябрь', 'all_expense', 10000, 'month', '2026-11', TRUE, 90, TRUE, '2026-11-01 00:00:00', '2026-11-01 00:00:00')`, uid); err != nil {
		t.Fatal(err)
	}
	countMonth := func(month string) int {
		t.Helper()
		var n int
		if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM budgets WHERE user_id = $1 AND month = $2`, uid, month).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	localFirst := time.Date(2026, 10, 31, 11, 0, 0, 0, time.UTC)
	s.RunBudgetCopyForward(localFirst)
	if countMonth("2026-12") != 1 {
		t.Fatalf("december rows = %d", countMonth("2026-12"))
	}
	if _, err := sqlDB.Exec(`DELETE FROM budgets WHERE user_id = $1 AND month = '2026-12'`, uid); err != nil {
		t.Fatal(err)
	}
	s.RunBudgetCopyForward(localFirst)
	if countMonth("2026-12") != 0 {
		t.Fatal("same local day created december again")
	}
	// 2026-11-01 11:00 UTC is 2 November in Kiritimati and 1 November in Moscow.
	s.RunBudgetCopyForward(time.Date(2026, 11, 1, 11, 0, 0, 0, time.UTC))
	if countMonth("2026-12") != 0 {
		t.Fatal("2 November created december")
	}
}

func TestBudgetCopyForwardRetriesSameDayAfterError(t *testing.T) {
	s, sqlDB, uid := testScheduler(t)
	s.Budget = &scheduler.BudgetRunner{DB: sqlDB}
	setSchedulerTimezone(t, sqlDB, uid, "Pacific/Kiritimati")
	if _, err := sqlDB.Exec(`
		INSERT INTO budgets (
			id, user_id, name, scope, amount, period, month, copy_forward,
			alert_at_percent, is_active, created_at, updated_at
		) VALUES ('b-nov', $1, 'Ноябрь', 'all_expense', 10000, 'month', '2026-11', TRUE, 90, TRUE, '2026-11-01 00:00:00', '2026-11-01 00:00:00')`, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`ALTER TABLE budgets RENAME TO budgets_off`); err != nil {
		t.Fatal(err)
	}
	restored := false
	restore := func() {
		if restored {
			return
		}
		if _, err := sqlDB.Exec(`ALTER TABLE budgets_off RENAME TO budgets`); err != nil {
			t.Fatal(err)
		}
		restored = true
	}
	t.Cleanup(restore)
	localFirst := time.Date(2026, 10, 31, 11, 0, 0, 0, time.UTC)
	s.RunBudgetCopyForward(localFirst)
	restore()
	s.RunBudgetCopyForward(localFirst)
	var n int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM budgets WHERE user_id = $1 AND month = '2026-12'`, uid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("retry after error created %d rows", n)
	}
}

func TestBudgetCopyForwardSkipsWhenFeatureOff(t *testing.T) {
	s, sqlDB, uid := testScheduler(t)
	s.Budget = &scheduler.BudgetRunner{DB: sqlDB}
	setSchedulerTimezone(t, sqlDB, uid, "Pacific/Kiritimati")
	if _, err := sqlDB.Exec(`
		INSERT INTO budgets (
			id, user_id, name, scope, amount, period, month, copy_forward,
			alert_at_percent, is_active, created_at, updated_at
		) VALUES ('b-nov', $1, 'Ноябрь', 'all_expense', 10000, 'month', '2026-11', TRUE, 90, TRUE, '2026-11-01 00:00:00', '2026-11-01 00:00:00')`, uid); err != nil {
		t.Fatal(err)
	}
	if err := features.SetOne(context.Background(), sqlDB, features.Budget, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = features.SetOne(context.Background(), sqlDB, features.Budget, true)
		features.Invalidate()
	})
	s.RunBudgetCopyForward(time.Date(2026, 10, 31, 11, 0, 0, 0, time.UTC))
	var n int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM budgets WHERE user_id = $1 AND month = '2026-12'`, uid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("feature off created %d rows", n)
	}
}

func setSchedulerTimezone(t *testing.T, sqlDB *sql.DB, userID, tz string) {
	t.Helper()
	if _, err := sqlDB.Exec(`UPDATE users SET timezone = $1 WHERE id = $2`, tz, userID); err != nil {
		t.Fatal(err)
	}
}
