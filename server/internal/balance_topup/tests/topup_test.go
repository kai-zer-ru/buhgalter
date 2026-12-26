package balance_topup_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/balance_hooks"
	"github.com/kai-zer-ru/buhgalter/internal/balance_topup"
	"github.com/kai-zer-ru/buhgalter/internal/bank"
	"github.com/kai-zer-ru/buhgalter/internal/category"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
	"github.com/kai-zer-ru/buhgalter/internal/wallet"
	"github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

func seedAutoTopupEnv(t *testing.T) (context.Context, *sql.DB, string, string, string) {
	t.Helper()
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })
	ctx := context.Background()
	sqlDB := mgr.DB()

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, sqlDB, "topupuser", hash, "Topup User", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}

	if err := bank.SeedIfEmpty(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	banks, err := bank.ListAll(ctx, sqlDB)
	if err != nil || len(banks) == 0 {
		t.Fatal("expected seeded bank")
	}
	bankIDStr := banks[0].ID

	targetID := "acc-target"
	sourceID := "acc-source"
	for _, row := range []struct {
		id, name string
		bal      int64
	}{
		{targetID, "Яндекс", 250000},
		{sourceID, "Сбер", 500000},
	} {
		_, err := sqlDB.ExecContext(ctx, `
			INSERT INTO wallets (id, user_id, name, type, bank_id, initial_balance, current_balance, status, created_at, updated_at)
			VALUES ($1, $2, $3, 'bank', $4, $5, $6, 'active', utc_now_text(), utc_now_text())`,
			row.id, userID, row.name, bankIDStr, row.bal, row.bal)
		if err != nil {
			t.Fatal(err)
		}
	}

	if _, err := category.ListByUser(ctx, sqlDB, userID, ""); err != nil {
		t.Fatal(err)
	}
	if err := wallet_balance.Refresh(ctx, sqlDB, userID); err != nil {
		t.Fatal(err)
	}

	_, err = wallet.Update(ctx, sqlDB, userID, targetID, wallet.UpdateInput{
		Name:   "Яндекс",
		BankID: &bankIDStr,
		AutoTopup: &wallet.AutoTopupInput{
			Enabled:        true,
			Threshold:      300000,
			Target:         500000,
			SourceWalletID: sourceID,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ctx, sqlDB, userID, targetID, sourceID
}

func TestApplyIfNeededCreatesTransfer(t *testing.T) {
	ctx, sqlDB, userID, targetID, sourceID := seedAutoTopupEnv(t)

	applied, err := balance_topup.ApplyIfNeeded(ctx, sqlDB, userID, targetID, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if !applied {
		t.Fatal("expected auto topup transfer")
	}

	rows, err := sqlDB.QueryContext(ctx, `
		SELECT description, transaction_date FROM transactions
		WHERE user_id = $1 AND type = 'transfer' AND wallet_id = $2`,
		userID, targetID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("expected transfer leg on target wallet")
	}
	var desc, txDate string
	if err := rows.Scan(&desc, &txDate); err != nil {
		t.Fatal(err)
	}
	if desc != balance_topup.Description {
		t.Fatalf("description %q, want %q", desc, balance_topup.Description)
	}
	parsed, err := time_util.ParseUTC(txDate)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(parsed); d < 0 || d > time.Minute {
		t.Fatalf("zero asOf should stamp near now, got %v", txDate)
	}

	target, err := wallet.GetByID(ctx, sqlDB, userID, targetID)
	if err != nil {
		t.Fatal(err)
	}
	if target.Balance != 500000 {
		t.Fatalf("target balance %d, want 500000", target.Balance)
	}
	source, err := wallet.GetByID(ctx, sqlDB, userID, sourceID)
	if err != nil {
		t.Fatal(err)
	}
	if source.Balance != 250000 {
		t.Fatalf("source balance %d, want 250000", source.Balance)
	}
}

func TestApplyIfNeededDisablesWhenSourceInsufficient(t *testing.T) {
	ctx, sqlDB, userID, targetID, sourceID := seedAutoTopupEnv(t)

	_, err := sqlDB.ExecContext(ctx, `UPDATE wallets SET current_balance = 100000 WHERE id = $1`, sourceID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sqlDB.ExecContext(ctx, `UPDATE wallets SET current_balance = 100000 WHERE id = $1`, targetID)
	if err != nil {
		t.Fatal(err)
	}

	applied, err := balance_topup.ApplyIfNeeded(ctx, sqlDB, userID, targetID, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if applied {
		t.Fatal("expected no transfer")
	}
	acc, err := wallet.GetByID(ctx, sqlDB, userID, targetID)
	if err != nil {
		t.Fatal(err)
	}
	if acc.AutoTopupEnabled {
		t.Fatal("expected auto topup disabled")
	}
}

func TestApplyIfNeededNoOpForCashWallet(t *testing.T) {
	ctx, sqlDB, userID, _, _ := seedAutoTopupEnv(t)
	cashID := "acc-cash"
	_, err := sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Cash', 'cash', 0, 0, 'active', utc_now_text(), utc_now_text())`,
		cashID, userID)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := balance_topup.ApplyIfNeeded(ctx, sqlDB, userID, cashID, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if applied {
		t.Fatal("cash wallet must not auto top up")
	}
}

func TestCheckAfterRefreshViaTransactionHook(t *testing.T) {
	ctx, sqlDB, userID, targetID, _ := seedAutoTopupEnv(t)
	balance_hooks.AfterRefresh = balance_topup.CheckAfterRefresh
	t.Cleanup(func() { balance_hooks.AfterRefresh = nil })

	cats, err := category.ListByUser(ctx, sqlDB, userID, "")
	if err != nil {
		t.Fatal(err)
	}
	var expenseID string
	for _, c := range cats {
		if c.Type == "expense" {
			expenseID = c.ID
			break
		}
	}
	if expenseID == "" {
		t.Fatal("missing expense category")
	}

	_, err = transaction.Create(ctx, sqlDB, userID, transaction.CreateInput{
		WalletID:        targetID,
		Type:            "expense",
		Amount:          200000,
		CategoryID:      &expenseID,
		TransactionDate: time_util.NowUTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	acc, err := wallet.GetByID(ctx, sqlDB, userID, targetID)
	if err != nil {
		t.Fatal(err)
	}
	if acc.Balance != 500000 {
		t.Fatalf("balance after hook %d, want 500000", acc.Balance)
	}
}

func TestApplyIfNeededUsesTriggerOperationDate(t *testing.T) {
	ctx, sqlDB, userID, targetID, _ := seedAutoTopupEnv(t)
	balance_hooks.AfterRefresh = balance_topup.CheckAfterRefresh
	t.Cleanup(func() { balance_hooks.AfterRefresh = nil })

	cats, err := category.ListByUser(ctx, sqlDB, userID, "")
	if err != nil {
		t.Fatal(err)
	}
	var expenseID string
	for _, c := range cats {
		if c.Type == "expense" {
			expenseID = c.ID
			break
		}
	}
	if expenseID == "" {
		t.Fatal("missing expense category")
	}

	past := time_util.NowUTC().Add(-48 * time.Hour).Truncate(time.Second)
	_, err = transaction.Create(ctx, sqlDB, userID, transaction.CreateInput{
		WalletID:        targetID,
		Type:            "expense",
		Amount:          200000,
		CategoryID:      &expenseID,
		TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}

	var txDate string
	err = sqlDB.QueryRowContext(ctx, `
		SELECT transaction_date FROM transactions
		WHERE user_id = $1 AND type = 'transfer' AND wallet_id = $2
		  AND description = $3
		ORDER BY created_at DESC LIMIT 1`,
		userID, targetID, balance_topup.Description).Scan(&txDate)
	if err != nil {
		t.Fatal(err)
	}
	got, err := time_util.ParseUTC(txDate)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(past.Add(time.Second)) {
		t.Fatalf("topup transaction_date %v, want trigger+1s %v", got, past.Add(time.Second))
	}
}

func TestAutoTopupListedAfterTrigger(t *testing.T) {
	ctx, sqlDB, userID, targetID, _ := seedAutoTopupEnv(t)
	balance_hooks.AfterRefresh = balance_topup.CheckAfterRefresh
	t.Cleanup(func() { balance_hooks.AfterRefresh = nil })

	cats, err := category.ListByUser(ctx, sqlDB, userID, "")
	if err != nil {
		t.Fatal(err)
	}
	var expenseID string
	for _, c := range cats {
		if c.Type == "expense" {
			expenseID = c.ID
			break
		}
	}
	if expenseID == "" {
		t.Fatal("missing expense category")
	}

	expense, err := transaction.Create(ctx, sqlDB, userID, transaction.CreateInput{
		WalletID:        targetID,
		Type:            "expense",
		Amount:          200000,
		CategoryID:      &expenseID,
		TransactionDate: time_util.NowUTC(),
	})
	if err != nil {
		t.Fatal(err)
	}

	res, err := transaction.List(ctx, sqlDB, userID, transaction.ListFilters{
		WalletID: targetID,
		Sort:     "date_desc",
		Page:     1,
		Limit:    10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data) < 2 {
		t.Fatalf("expected trigger and auto-topup, got %d", len(res.Data))
	}
	if res.Data[0].Type != "transfer" || res.Data[0].Description == nil || *res.Data[0].Description != balance_topup.Description {
		t.Fatalf("first row (newest) want auto-topup, got type=%s desc=%v", res.Data[0].Type, res.Data[0].Description)
	}
	if res.Data[1].ID != expense.ID {
		t.Fatalf("second row %s (%s), want trigger expense %s", res.Data[1].ID, res.Data[1].Type, expense.ID)
	}
}

func TestUpdateRejectsAutoTopupForCash(t *testing.T) {
	ctx, sqlDB, userID, _, _ := seedAutoTopupEnv(t)
	cashID := "acc-cash2"
	_, err := sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Cash', 'cash', 0, 0, 'active', utc_now_text(), utc_now_text())`,
		cashID, userID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = wallet.Update(ctx, sqlDB, userID, cashID, wallet.UpdateInput{
		Name: "Cash",
		AutoTopup: &wallet.AutoTopupInput{
			Enabled:        true,
			Threshold:      100000,
			Target:         200000,
			SourceWalletID: "acc-source",
		},
	})
	if err == nil {
		t.Fatal("expected error for cash auto topup")
	}
	if !errors.Is(err, wallet.ErrAutoTopupNotAllowed) {
		t.Fatalf("got %v, want ErrAutoTopupNotAllowed", err)
	}
}
