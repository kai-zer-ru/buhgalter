package subscription_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/category_seed"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/subscription"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

func setup(t *testing.T) (*db.Manager, string, string) {
	t.Helper()
	mgr := db.OpenTestManager(t)
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "subuser", "hash", "Sub", false, auth.UserStatusActive)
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
	return mgr, userID, accID
}

func TestCreateNoSubcategoryUntilApply(t *testing.T) {
	mgr, userID, accID := setup(t)
	ctx := context.Background()
	day := int64(1)
	sub, err := subscription.Create(ctx, mgr.DB(), userID, subscription.Input{
		Name: "Netflix", Amount: 99900, WalletID: accID, Period: "month",
		DayOfMonth: &day, StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		TimeLocal: "08:00", Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sub.SubcategoryID != nil {
		t.Fatalf("expected no subcategory before charge, got %v", sub.SubcategoryID)
	}
	var count int
	_ = mgr.DB().QueryRow(`SELECT COUNT(*) FROM subcategories`).Scan(&count)
	if count != 0 {
		t.Fatalf("expected 0 subcategories, got %d", count)
	}

	tz := "Europe/Moscow"
	past := time_util.FormatUTC(time_util.NowUTC().Add(-time.Hour))
	upcomingJSON := mustEncodeUpcoming(t, []string{
		past,
		time_util.FormatUTC(time_util.NowUTC().Add(24 * time.Hour)),
		time_util.FormatUTC(time_util.NowUTC().Add(48 * time.Hour)),
	})
	_, err = sqlcdb.New(mgr.DB()).MarkSubscriptionRan(ctx, sqlcdb.MarkSubscriptionRanParams{
		NextRunAt: past, UpcomingRunAts: upcomingJSON, LastRunAt: nil, SubcategoryID: nil,
		UpdatedAt: time_util.FormatUTC(time_util.NowUTC()), ID: sub.ID, UserID: userID,
	})
	if err != nil {
		t.Fatal(err)
	}
	n, err := subscription.ApplyDue(ctx, mgr.DB(), userID, time_util.NowUTC(), tz)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("applied %d", n)
	}
	got, err := subscription.List(ctx, mgr.DB(), userID)
	if err != nil || len(got) != 1 || got[0].SubcategoryID == nil {
		t.Fatalf("expected subcategory after apply: %+v err=%v", got, err)
	}
	catID, err := category_seed.SubscriptionsCategoryID(ctx, mgr.DB(), userID)
	if err != nil {
		t.Fatal(err)
	}
	var txCat, txSub, txSubID string
	err = mgr.DB().QueryRow(`SELECT category_id, subcategory_id, subscription_id FROM transactions WHERE user_id = $1`, userID).
		Scan(&txCat, &txSub, &txSubID)
	if err != nil {
		t.Fatal(err)
	}
	if txCat != catID || txSubID != sub.ID || txSub == "" {
		t.Fatalf("tx cat=%s sub=%s sid=%s", txCat, txSub, txSubID)
	}
}

func TestSameNameSharesSubcategory(t *testing.T) {
	mgr, userID, accID := setup(t)
	ctx := context.Background()
	day := int64(5)
	in := subscription.Input{
		Name: "Яндекс Плюс", Amount: 29900, WalletID: accID, Period: "month",
		DayOfMonth: &day, StartDate: time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC),
		TimeLocal: "08:00", Active: true,
	}
	a, err := subscription.Create(ctx, mgr.DB(), userID, in)
	if err != nil {
		t.Fatal(err)
	}
	desc := "мамина"
	in.Description = &desc
	in.Amount = 39900
	b, err := subscription.Create(ctx, mgr.DB(), userID, in)
	if err != nil {
		t.Fatal(err)
	}
	past := time_util.FormatUTC(time_util.NowUTC().Add(-time.Hour))
	upcomingJSON := mustEncodeUpcoming(t, []string{
		past,
		time_util.FormatUTC(time_util.NowUTC().Add(24 * time.Hour)),
		time_util.FormatUTC(time_util.NowUTC().Add(48 * time.Hour)),
	})
	for _, id := range []string{a.ID, b.ID} {
		_, _ = sqlcdb.New(mgr.DB()).MarkSubscriptionRan(ctx, sqlcdb.MarkSubscriptionRanParams{
			NextRunAt: past, UpcomingRunAts: upcomingJSON, UpdatedAt: past, ID: id, UserID: userID,
		})
	}
	if _, err := subscription.ApplyDue(ctx, mgr.DB(), userID, time_util.NowUTC(), "Europe/Moscow"); err != nil {
		t.Fatal(err)
	}
	list, err := subscription.List(ctx, mgr.DB(), userID)
	if err != nil {
		t.Fatal(err)
	}
	if list[0].SubcategoryID == nil || list[1].SubcategoryID == nil || *list[0].SubcategoryID != *list[1].SubcategoryID {
		t.Fatalf("expected shared subcategory: %+v", list)
	}
}

func TestApplyDueRollsBackChargeIfMarkFails(t *testing.T) {
	mgr, userID, accID := setup(t)
	ctx := context.Background()
	day := int64(1)
	sub, err := subscription.Create(ctx, mgr.DB(), userID, subscription.Input{
		Name: "Netflix", Amount: 99900, WalletID: accID, Period: "month",
		DayOfMonth: &day, StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		TimeLocal: "08:00", Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	past := time_util.FormatUTC(time_util.NowUTC().Add(-time.Hour))
	upcomingJSON := mustEncodeUpcoming(t, []string{
		past,
		time_util.FormatUTC(time_util.NowUTC().Add(24 * time.Hour)),
		time_util.FormatUTC(time_util.NowUTC().Add(48 * time.Hour)),
	})
	_, err = sqlcdb.New(mgr.DB()).MarkSubscriptionRan(ctx, sqlcdb.MarkSubscriptionRanParams{
		NextRunAt: past, UpcomingRunAts: upcomingJSON, LastRunAt: nil, SubcategoryID: nil,
		UpdatedAt: time_util.FormatUTC(time_util.NowUTC()), ID: sub.ID, UserID: userID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.DB().Exec(`
	CREATE OR REPLACE FUNCTION test_fail_sub_mark()
	RETURNS trigger AS $$
	BEGIN
		RAISE EXCEPTION 'test-fail-mark';
	END;
	$$ LANGUAGE plpgsql;
`); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.DB().Exec(`
	CREATE TRIGGER test_fail_sub_mark
	AFTER UPDATE OF next_run_at ON subscriptions
	FOR EACH ROW EXECUTE FUNCTION test_fail_sub_mark();
`); err != nil {
		t.Fatal(err)
	}

	n, err := subscription.ApplyDue(ctx, mgr.DB(), userID, time_util.NowUTC(), "Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("applied %d, want 0", n)
	}
	var txs int
	if err := mgr.DB().QueryRow(`SELECT COUNT(*) FROM transactions WHERE user_id = $1`, userID).Scan(&txs); err != nil {
		t.Fatal(err)
	}
	if txs != 0 {
		t.Fatalf("transactions after failed mark = %d, want 0", txs)
	}
}

func TestSummaryByCurrencyKeepsProfileTotals(t *testing.T) {
	mgr, userID, rubAcc := setup(t)
	ctx := context.Background()
	now := time_util.FormatUTC(time_util.NowUTC())
	usdAcc := "acc-usd"
	if _, err := mgr.DB().ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, currency, created_at, updated_at)
		VALUES ($1, $2, 'USD', 'cash', 0, 0, 'active', 'USD', $3, $4)`, usdAcc, userID, now, now); err != nil {
		t.Fatal(err)
	}
	day := int64(1)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := subscription.Create(ctx, mgr.DB(), userID, subscription.Input{
		Name: "RUB sub", Amount: 10000, WalletID: rubAcc, Period: "month",
		DayOfMonth: &day, StartDate: start, TimeLocal: "08:00", Active: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := subscription.Create(ctx, mgr.DB(), userID, subscription.Input{
		Name: "USD sub", Amount: 2000, WalletID: usdAcc, Period: "month",
		DayOfMonth: &day, StartDate: start, TimeLocal: "08:00", Active: true,
	}); err != nil {
		t.Fatal(err)
	}
	sum, err := subscription.SummaryForUser(ctx, mgr.DB(), userID, 14)
	if err != nil {
		t.Fatal(err)
	}
	if sum.MonthlyTotal != 10000 {
		t.Fatalf("profile monthly %d want 10000", sum.MonthlyTotal)
	}
	if len(sum.ByCurrency) != 2 {
		t.Fatalf("by_currency %+v", sum.ByCurrency)
	}
	if sum.ByCurrency[0].Currency != "RUB" || sum.ByCurrency[0].MonthlyTotal != 10000 {
		t.Fatalf("first %+v", sum.ByCurrency[0])
	}
	if sum.ByCurrency[1].Currency != "USD" || sum.ByCurrency[1].MonthlyTotal != 2000 {
		t.Fatalf("usd %+v", sum.ByCurrency[1])
	}
}

func mustEncodeUpcoming(t *testing.T, dates []string) string {
	t.Helper()
	if err := subscription.ValidateUpcoming(dates); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(dates)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
