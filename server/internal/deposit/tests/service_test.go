package deposit_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/deposit"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
	"github.com/kai-zer-ru/buhgalter/internal/wallet"
)

func TestCreateDepositAndPostInterest(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	rate := 36.5
	period := deposit.PeriodDay
	opened := "2026-01-15"
	acc, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Вклад", Type: "deposit", InitialBalance: 100_00,
		Deposit: &deposit.Input{
			OpenedOn: opened, InterestRate: &rate, InterestPeriod: &period, RateEffectiveFrom: opened,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if acc.Deposit == nil || acc.Deposit.OpenedOn != opened {
		t.Fatalf("deposit profile %+v", acc.Deposit)
	}
	preview, err := deposit.Preview(ctx, mgr.DB(), acc.ID, opened, opened)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Calculated != 10 {
		t.Fatalf("preview %d want 10", preview.Calculated)
	}
	posted, err := deposit.PostManual(ctx, mgr.DB(), userID, acc.ID, opened, opened, nil, deposit.NewCalendar(""))
	if err != nil {
		t.Fatal(err)
	}
	if posted.Amount != 10 {
		t.Fatalf("posted %d", posted.Amount)
	}
	profile, err := deposit.LoadOne(ctx, mgr.DB(), acc.ID, 100_10)
	if err != nil {
		t.Fatal(err)
	}
	if profile == nil || profile.InterestReceived != 10 {
		t.Fatalf("interest received %+v", profile)
	}
	if _, err := deposit.PostManual(ctx, mgr.DB(), userID, acc.ID, opened, opened, nil, deposit.NewCalendar("")); !errors.Is(err, deposit.ErrOverlap) {
		t.Fatalf("overlap err %v", err)
	}
}

func TestPostManualSplitsEachDay(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep-split", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	rate := 15.5
	period := deposit.PeriodDay
	opened := "2026-12-13"
	acc, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Вклад", Type: "deposit", InitialBalance: 190000_00,
		Deposit: &deposit.Input{
			OpenedOn: opened, InterestRate: &rate, InterestPeriod: &period, RateEffectiveFrom: opened,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	posted, err := deposit.PostManual(ctx, mgr.DB(), userID, acc.ID, opened, "2026-12-16", nil, deposit.NewCalendar(""))
	if err != nil {
		t.Fatal(err)
	}
	if posted.PeriodFrom != opened || posted.PeriodTo != "2026-12-16" {
		t.Fatalf("range %+v", posted)
	}
	listed, err := transaction.List(ctx, mgr.DB(), userID, transaction.ListFilters{WalletID: acc.ID, Limit: 20, Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	var days []string
	for _, tx := range listed.Data {
		if tx.InterestAccrual {
			days = append(days, tx.TransactionDate[:10])
		}
	}
	if len(days) != 4 {
		t.Fatalf("interest txs %v", days)
	}
}

func TestPostManualSkipsFundingDay(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep-fund", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	cash, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Наличные", Type: "cash", InitialBalance: 190000_00,
	})
	if err != nil {
		t.Fatal(err)
	}
	rate := 15.5
	period := deposit.PeriodDay
	opened := "2026-12-13"
	acc, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Вклад", Type: "deposit", InitialBalance: 0,
		Deposit: &deposit.Input{
			OpenedOn: opened, InterestRate: &rate, InterestPeriod: &period, RateEffectiveFrom: opened,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	funded := time.Date(2026, 12, 13, 15, 8, 0, 0, time.UTC)
	if _, err := transaction.CreateTransfer(ctx, mgr.DB(), userID, transaction.TransferInput{
		FromWalletID: cash.ID, ToWalletID: acc.ID, Amount: 190000_00, TransactionDate: funded,
	}); err != nil {
		t.Fatal(err)
	}
	posted, err := deposit.PostManual(ctx, mgr.DB(), userID, acc.ID, opened, opened, nil, deposit.NewCalendar(""))
	if err != nil {
		t.Fatal(err)
	}
	if posted.Amount != 0 {
		t.Fatalf("funding day posted %d", posted.Amount)
	}
	listed, err := transaction.List(ctx, mgr.DB(), userID, transaction.ListFilters{WalletID: acc.ID, Limit: 20, Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, tx := range listed.Data {
		if tx.InterestAccrual {
			t.Fatalf("funding day interest %s", tx.TransactionDate)
		}
	}
	next, err := deposit.PostManual(ctx, mgr.DB(), userID, acc.ID, "2026-12-14", "2026-12-14", nil, deposit.NewCalendar(""))
	if err != nil {
		t.Fatal(err)
	}
	if next.Amount <= 0 {
		t.Fatalf("day after funding posted %d", next.Amount)
	}
}

func TestPostManualCarriesRemainderLikeBank(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep-carry", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	cash, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Наличные", Type: "cash", InitialBalance: 190000_00,
	})
	if err != nil {
		t.Fatal(err)
	}
	rate := 15.5
	period := deposit.PeriodDay
	opened := "2026-12-13"
	acc, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Вклад", Type: "deposit", InitialBalance: 0,
		Deposit: &deposit.Input{
			OpenedOn: opened, InterestRate: &rate, InterestPeriod: &period, RateEffectiveFrom: opened,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	funded := time.Date(2026, 12, 13, 15, 8, 0, 0, time.UTC)
	if _, err := transaction.CreateTransfer(ctx, mgr.DB(), userID, transaction.TransferInput{
		FromWalletID: cash.ID, ToWalletID: acc.ID, Amount: 190000_00, TransactionDate: funded,
	}); err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{"2026-12-14": 8068, "2026-12-15": 8072, "2026-12-16": 8076}
	for _, day := range []string{"2026-12-14", "2026-12-15", "2026-12-16"} {
		posted, err := deposit.PostManual(ctx, mgr.DB(), userID, acc.ID, day, day, nil, deposit.NewCalendar(""))
		if err != nil {
			t.Fatal(err)
		}
		if posted.Amount != want[day] {
			t.Fatalf("%s posted %d want %d", day, posted.Amount, want[day])
		}
	}
}

func TestInterestTimeIsOwnerLocal(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep-tz", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.DB().ExecContext(ctx, `UPDATE users SET timezone = 'Asia/Irkutsk' WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	rate := 36.5
	period := deposit.PeriodDay
	opened := "2026-01-15"
	acc, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Вклад", Type: "deposit", InitialBalance: 100_00,
		Deposit: &deposit.Input{
			OpenedOn: opened, InterestRate: &rate, InterestPeriod: &period, RateEffectiveFrom: opened,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deposit.PostManual(ctx, mgr.DB(), userID, acc.ID, opened, opened, nil, deposit.NewCalendar("")); err != nil {
		t.Fatal(err)
	}
	listed, err := transaction.List(ctx, mgr.DB(), userID, transaction.ListFilters{WalletID: acc.ID, Limit: 5, Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Data) != 1 || !strings.HasSuffix(listed.Data[0].TransactionDate, "00:00:00") {
		t.Fatalf("date %v", listed.Data)
	}
}

func TestPostManualSkipsSubUnitInterest(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep-subunit", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	rate := 1.0
	period := deposit.PeriodDay
	opened := "2026-01-15"
	acc, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Вклад", Type: "deposit", InitialBalance: 1,
		Deposit: &deposit.Input{
			OpenedOn: opened, InterestRate: &rate, InterestPeriod: &period, RateEffectiveFrom: opened,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	posted, err := deposit.PostManual(ctx, mgr.DB(), userID, acc.ID, opened, opened, nil, deposit.NewCalendar(""))
	if err != nil {
		t.Fatal(err)
	}
	if posted.Amount != 0 {
		t.Fatalf("posted %d", posted.Amount)
	}
	listed, err := transaction.List(ctx, mgr.DB(), userID, transaction.ListFilters{WalletID: acc.ID, Limit: 20, Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Data) != 0 {
		t.Fatalf("txs %+v", listed.Data)
	}
}

func TestOpenedOnFutureRejected(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep2", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	_, err = wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Будущий", Type: "deposit", InitialBalance: 0,
		Deposit: &deposit.Input{OpenedOn: "2099-01-01"},
	})
	if !errors.Is(err, deposit.ErrFutureDate) {
		t.Fatalf("err %v", err)
	}
}

func TestDepositCannotBePrimary(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep3", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	acc, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Вклад", Type: "deposit", InitialBalance: 0,
		Deposit: &deposit.Input{OpenedOn: "2026-01-15"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if acc.IsPrimary {
		t.Fatal("deposit became primary")
	}
}

func TestDashboardOmitsDepositFromTotalAndAttachesProfile(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep4", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Наличные", Type: "cash", InitialBalance: 50_00,
	}); err != nil {
		t.Fatal(err)
	}
	target := int64(200_00)
	acc, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Вклад", Type: "deposit", InitialBalance: 100_00,
		Deposit: &deposit.Input{OpenedOn: "2026-01-15", TargetAmount: &target},
	})
	if err != nil {
		t.Fatal(err)
	}
	sum, err := transaction.WalletsSummaryForOwners(ctx, mgr.DB(), userID, []string{userID})
	if err != nil {
		t.Fatal(err)
	}
	if sum.TotalBalance != 50_00 {
		t.Fatalf("total %d want 5000", sum.TotalBalance)
	}
	if sum.DepositsSummary == nil || sum.DepositsSummary.TotalBalance != 100_00 {
		t.Fatalf("deposits %+v", sum.DepositsSummary)
	}
	var found bool
	for _, w := range sum.Wallets {
		if w.ID == acc.ID {
			found = true
			if w.Deposit == nil || w.Deposit.TargetAmount == nil || *w.Deposit.TargetAmount != target {
				t.Fatalf("dashboard deposit %+v", w.Deposit)
			}
		}
	}
	if !found {
		t.Fatal("deposit missing from dashboard wallets")
	}
}

func TestDeleteInterestMarksSkipped(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep5", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	rate := 36.5
	period := deposit.PeriodDay
	opened := "2026-01-15"
	acc, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Вклад", Type: "deposit", InitialBalance: 100_00,
		Deposit: &deposit.Input{
			OpenedOn: opened, InterestRate: &rate, InterestPeriod: &period, RateEffectiveFrom: opened,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	posted, err := deposit.PostManual(ctx, mgr.DB(), userID, acc.ID, opened, opened, nil, deposit.NewCalendar(""))
	if err != nil {
		t.Fatal(err)
	}
	if err := transaction.DeleteOwned(ctx, mgr.DB(), []string{userID}, userID, posted.TransactionID); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	if err := deposit.RunDue(ctx, mgr.DB(), userID, "UTC", now, deposit.NewCalendar("")); err != nil {
		t.Fatal(err)
	}
	listed, err := transaction.List(ctx, mgr.DB(), userID, transaction.ListFilters{WalletID: acc.ID, Limit: 20, Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, tx := range listed.Data {
		if tx.InterestAccrual {
			t.Fatal("scheduler recreated skipped interest")
		}
	}
}

func TestRateHistoryIgnoresDefaultAnchorRewrite(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep6", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	rate := 15.5
	period := deposit.PeriodDay
	opened := "2026-01-15"
	acc, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Вклад", Type: "deposit", InitialBalance: 100_00,
		Deposit: &deposit.Input{
			OpenedOn: opened, InterestRate: &rate, InterestPeriod: &period, RateEffectiveFrom: opened,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	history, err := deposit.ListHistory(ctx, mgr.DB(), acc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 {
		t.Fatalf("history after create %d", len(history))
	}
	anchor := deposit.AnchorOpened
	if _, err := wallet.Update(ctx, mgr.DB(), userID, acc.ID, wallet.UpdateInput{
		Name: "Вклад",
		Deposit: &deposit.Input{
			OpenedOn: opened, InterestRate: &rate, InterestPeriod: &period, InterestAnchor: &anchor,
			RateEffectiveFrom: opened,
		},
	}); err != nil {
		t.Fatal(err)
	}
	history, err = deposit.ListHistory(ctx, mgr.DB(), acc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 {
		t.Fatalf("history after same terms %d", len(history))
	}
	next := 16.0
	if _, err := wallet.Update(ctx, mgr.DB(), userID, acc.ID, wallet.UpdateInput{
		Name: "Вклад",
		Deposit: &deposit.Input{
			OpenedOn: opened, InterestRate: &next, InterestPeriod: &period, InterestAnchor: &anchor,
			RateEffectiveFrom: "2026-01-16",
		},
	}); err != nil {
		t.Fatal(err)
	}
	history, err = deposit.ListHistory(ctx, mgr.DB(), acc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[1].InterestRate != next {
		t.Fatalf("history after rate change %+v", history)
	}
}

func TestOpenedOnChangeMovesRateHistoryStart(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep7", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	rate := 15.5
	period := deposit.PeriodDay
	opened := "2026-01-15"
	acc, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Вклад", Type: "deposit", InitialBalance: 100_00,
		Deposit: &deposit.Input{
			OpenedOn: opened, InterestRate: &rate, InterestPeriod: &period, RateEffectiveFrom: opened,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	earlier := "2026-01-10"
	if _, err := wallet.Update(ctx, mgr.DB(), userID, acc.ID, wallet.UpdateInput{
		Name: "Вклад",
		Deposit: &deposit.Input{
			OpenedOn: earlier, InterestRate: &rate, InterestPeriod: &period,
		},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := wallet.GetByID(ctx, mgr.DB(), userID, acc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Deposit == nil || got.Deposit.OpenedOn != earlier {
		t.Fatalf("opened_on after earlier %+v", got.Deposit)
	}
	history, err := deposit.ListHistory(ctx, mgr.DB(), acc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].EffectiveFrom != earlier {
		t.Fatalf("history after earlier %+v", history)
	}
	later := "2026-01-12"
	if _, err := wallet.Update(ctx, mgr.DB(), userID, acc.ID, wallet.UpdateInput{
		Name: "Вклад",
		Deposit: &deposit.Input{
			OpenedOn: later, InterestRate: &rate, InterestPeriod: &period,
		},
	}); err != nil {
		t.Fatal(err)
	}
	got, err = wallet.GetByID(ctx, mgr.DB(), userID, acc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Deposit == nil || got.Deposit.OpenedOn != later {
		t.Fatalf("opened_on after later %+v", got.Deposit)
	}
	history, err = deposit.ListHistory(ctx, mgr.DB(), acc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].EffectiveFrom != later {
		t.Fatalf("history after later %+v", history)
	}
}

func TestRunDuePostsTodayAfterInterestTime(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep-due", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	rate := 36.5
	period := deposit.PeriodDay
	opened := "2026-12-13"
	acc, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Вклад", Type: "deposit", InitialBalance: 100_00,
		Deposit: &deposit.Input{
			OpenedOn: opened, InterestRate: &rate, InterestPeriod: &period, RateEffectiveFrom: opened,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	before := time.Date(2026, 12, 25, 0, 11, 0, 0, time.UTC)
	if err := deposit.RunDue(ctx, mgr.DB(), userID, "UTC", before, deposit.NewCalendar("")); err != nil {
		t.Fatal(err)
	}
	if days := interestDays(t, ctx, mgr, userID, acc.ID); len(days) != 0 {
		t.Fatalf("before interest time %v", days)
	}

	after := time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)
	if err := deposit.RunDue(ctx, mgr.DB(), userID, "UTC", after, deposit.NewCalendar("")); err != nil {
		t.Fatal(err)
	}
	days := interestDays(t, ctx, mgr, userID, acc.ID)
	if len(days) != 1 || days[0] != "2026-12-25" {
		t.Fatalf("want only today, got %v", days)
	}
}

func TestPostManualUsesInterestTimeLocal(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep-hhmm", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.DB().ExecContext(ctx, `UPDATE users SET timezone = 'UTC' WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	rate := 36.5
	period := deposit.PeriodDay
	opened := "2026-01-15"
	hhmm := "10:30"
	acc, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Вклад", Type: "deposit", InitialBalance: 100_00,
		Deposit: &deposit.Input{
			OpenedOn: opened, InterestRate: &rate, InterestPeriod: &period,
			InterestTimeLocal: &hhmm, RateEffectiveFrom: opened,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deposit.PostManual(ctx, mgr.DB(), userID, acc.ID, opened, opened, nil, deposit.NewCalendar("")); err != nil {
		t.Fatal(err)
	}
	listed, err := transaction.List(ctx, mgr.DB(), userID, transaction.ListFilters{WalletID: acc.ID, Limit: 5, Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Data) != 1 || !strings.HasSuffix(listed.Data[0].TransactionDate, "10:30:00") {
		t.Fatalf("date %v", listed.Data)
	}
}

func TestRunDueWaitsForCustomInterestTime(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "dep-due-hhmm", "hash", "Dep", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.DB().ExecContext(ctx, `UPDATE users SET timezone = 'UTC' WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	rate := 36.5
	period := deposit.PeriodDay
	opened := "2026-12-13"
	hhmm := "10:30"
	acc, err := wallet.Create(ctx, mgr.DB(), userID, wallet.CreateInput{
		Name: "Вклад", Type: "deposit", InitialBalance: 100_00,
		Deposit: &deposit.Input{
			OpenedOn: opened, InterestRate: &rate, InterestPeriod: &period,
			InterestTimeLocal: &hhmm, RateEffectiveFrom: opened,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	before := time.Date(2026, 12, 25, 10, 29, 0, 0, time.UTC)
	if err := deposit.RunDue(ctx, mgr.DB(), userID, "UTC", before, deposit.NewCalendar("")); err != nil {
		t.Fatal(err)
	}
	if days := interestDays(t, ctx, mgr, userID, acc.ID); len(days) != 0 {
		t.Fatalf("before interest time %v", days)
	}

	after := time.Date(2026, 12, 25, 10, 30, 0, 0, time.UTC)
	if err := deposit.RunDue(ctx, mgr.DB(), userID, "UTC", after, deposit.NewCalendar("")); err != nil {
		t.Fatal(err)
	}
	listed, err := transaction.List(ctx, mgr.DB(), userID, transaction.ListFilters{WalletID: acc.ID, Limit: 5, Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Data) != 1 || listed.Data[0].TransactionDate != "2026-12-25 10:30:00" {
		t.Fatalf("want today 10:30, got %v", listed.Data)
	}
}

func interestDays(t *testing.T, ctx context.Context, mgr *db.Manager, userID, walletID string) []string {
	t.Helper()
	listed, err := transaction.List(ctx, mgr.DB(), userID, transaction.ListFilters{WalletID: walletID, Limit: 50, Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	var days []string
	for _, tx := range listed.Data {
		if tx.InterestAccrual {
			days = append(days, tx.TransactionDate[:10])
		}
	}
	return days
}
