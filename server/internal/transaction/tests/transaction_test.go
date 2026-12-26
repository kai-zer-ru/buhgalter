package transaction_test

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/bank"
	"github.com/kai-zer-ru/buhgalter/internal/category"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
	"github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

type seedEnv struct {
	userID    string
	walletID  string
	wallet2   string
	expenseID string
	incomeID  string
}

func seedEnvFull(t *testing.T) (*db.Handle, seedEnv) {
	t.Helper()
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })
	ctx := context.Background()
	sqlDB := mgr.DB()

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, sqlDB, "txuser", hash, "Tx User", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}

	walletID := "acc-1"
	wallet2 := "acc-2"
	for _, row := range []struct{ id, name string }{
		{walletID, "Кошелёк"},
		{wallet2, "Банк"},
	} {
		_, err := sqlDB.ExecContext(ctx, `
			INSERT INTO wallets (id, user_id, name, type, initial_balance, status, created_at, updated_at)
			VALUES ($1, $2, $3, 'cash', 100000, 'active', utc_now_text(), utc_now_text())`,
			row.id, userID, row.name)
		if err != nil {
			t.Fatal(err)
		}
	}

	cats, err := category.ListByUser(ctx, sqlDB, userID, "")
	if err != nil {
		t.Fatal(err)
	}
	var expenseID, incomeID string
	for _, c := range cats {
		if c.Type == "expense" && expenseID == "" {
			expenseID = c.ID
		}
		if c.Type == "income" && incomeID == "" {
			incomeID = c.ID
		}
	}
	if expenseID == "" || incomeID == "" {
		t.Fatal("expected seeded categories")
	}
	if err := wallet_balance.Refresh(ctx, sqlDB, userID); err != nil {
		t.Fatal(err)
	}

	return db.NewHandle(mgr), seedEnv{userID: userID, walletID: walletID, wallet2: wallet2, expenseID: expenseID, incomeID: incomeID}
}

func TestCreateUpdateDeleteExpense(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	past := time_util.NowUTC().Add(-24 * time.Hour)

	tx, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID:        env.walletID,
		Type:            "expense",
		Amount:          2500,
		CategoryID:      &env.expenseID,
		TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}
	if tx.Type != "expense" || tx.Amount != 2500 {
		t.Fatalf("unexpected tx: %+v", tx)
	}

	got, err := transaction.GetByID(ctx, database, env.userID, tx.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != tx.ID {
		t.Fatalf("GetByID: %+v", got)
	}

	updated, err := transaction.UpdateOwned(ctx, database, []string{env.userID}, env.userID, tx.ID, transaction.UpdateInput{
		WalletID:        env.walletID,
		Type:            "expense",
		Amount:          3000,
		CategoryID:      &env.expenseID,
		TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Amount != 3000 {
		t.Fatalf("expected 3000, got %d", updated.Amount)
	}

	_, err = transaction.UpdateOwned(ctx, database, []string{env.userID}, env.userID, tx.ID, transaction.UpdateInput{
		WalletID:        env.walletID,
		Type:            "income",
		Amount:          3000,
		CategoryID:      &env.incomeID,
		TransactionDate: past,
	})
	if !errors.Is(err, transaction.ErrTypeChange) {
		t.Fatalf("expected ErrTypeChange, got %v", err)
	}

	future := time_util.NowUTC().Add(72 * time.Hour)
	updatedFuture, err := transaction.UpdateOwned(ctx, database, []string{env.userID}, env.userID, tx.ID, transaction.UpdateInput{
		WalletID:        env.walletID,
		Type:            "expense",
		Amount:          3000,
		CategoryID:      &env.expenseID,
		TransactionDate: future,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updatedFuture.Kind != "future" {
		t.Fatalf("expected future kind, got %s", updatedFuture.Kind)
	}

	if err := transaction.DeleteOwned(ctx, database, []string{env.userID}, env.userID, tx.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := transaction.GetByID(ctx, database, env.userID, tx.ID); !errors.Is(err, transaction.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestCreateIncomeAndList(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	past := time_util.NowUTC().Add(-48 * time.Hour)

	_, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID:        env.walletID,
		Type:            "income",
		Amount:          5000,
		CategoryID:      &env.incomeID,
		TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}

	res, err := transaction.List(ctx, database, env.userID, transaction.ListFilters{Type: "income", Page: 1, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if res.Meta.Total < 1 || len(res.Data) < 1 {
		t.Fatalf("expected income rows, got %+v", res)
	}
}

func TestCreateValidationErrors(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	past := time_util.NowUTC()

	_, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "transfer", Amount: 100, TransactionDate: past,
	})
	if !errors.Is(err, transaction.ErrInvalidType) {
		t.Fatalf("expected ErrInvalidType, got %v", err)
	}

	_, err = transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "expense", Amount: 0, TransactionDate: past,
	})
	if !errors.Is(err, transaction.ErrInvalidAmount) {
		t.Fatalf("expected ErrInvalidAmount, got %v", err)
	}
}

func TestTransferCRUD(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	past := time_util.NowUTC().Add(-time.Hour)

	tr, err := transaction.CreateTransfer(ctx, database, env.userID, transaction.TransferInput{
		FromWalletID: env.walletID, ToWalletID: env.wallet2,
		Amount: 10000, TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Legs) != 2 {
		t.Fatalf("expected 2 legs, got %d", len(tr.Legs))
	}

	got, err := transaction.GetTransferOwned(ctx, database, []string{env.userID}, env.userID, tr.GroupID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Amount != 10000 {
		t.Fatalf("amount %d", got.Amount)
	}

	updated, err := transaction.UpdateTransferOwned(ctx, database, []string{env.userID}, env.userID, tr.GroupID, transaction.TransferInput{
		FromWalletID: env.walletID, ToWalletID: env.wallet2,
		Amount: 15000, TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Amount != 15000 {
		t.Fatalf("updated amount %d", updated.Amount)
	}

	if err := transaction.DeleteTransferOwned(ctx, database, []string{env.userID}, env.userID, tr.GroupID); err != nil {
		t.Fatal(err)
	}
	_, err = transaction.GetTransferOwned(ctx, database, []string{env.userID}, env.userID, tr.GroupID)
	if !errors.Is(err, transaction.ErrTransferNotFound) {
		t.Fatalf("expected transfer not found, got %v", err)
	}
}

func TestGetTransferRestoresExchangeAmounts(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, `UPDATE wallets SET currency = 'USD' WHERE id = $1`, env.wallet2); err != nil {
		t.Fatal(err)
	}
	past := time_util.NowUTC().Add(-time.Hour)
	created, err := transaction.CreateTransfer(ctx, database, env.userID, transaction.TransferInput{
		FromWalletID: env.walletID, ToWalletID: env.wallet2,
		Amount: 900000, ToAmount: 10000, TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.ToAmount != 10000 || created.ToCurrency != "USD" || created.FromCurrency != "RUB" || created.Rate != "0.011111" {
		t.Fatalf("create %+v", created)
	}
	got, err := transaction.GetTransferOwned(ctx, database, []string{env.userID}, env.userID, created.GroupID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Amount != 900000 || got.ToAmount != 10000 || got.ToAmountDisplay != "100.00" {
		t.Fatalf("get amounts %+v", got)
	}
	if got.FromCurrency != "RUB" || got.ToCurrency != "USD" || got.Rate != "0.011111" {
		t.Fatalf("get currencies %+v", got)
	}
	if len(got.Legs) != 2 || got.Legs[0].Currency != "RUB" || got.Legs[1].Currency != "USD" {
		t.Fatalf("legs %+v", got.Legs)
	}
}

func TestTransferWithCommission(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	past := time_util.NowUTC().Add(-time.Hour)

	tr, err := transaction.CreateTransfer(ctx, database, env.userID, transaction.TransferInput{
		FromWalletID: env.walletID, ToWalletID: env.wallet2,
		Amount: 10000, Commission: 500, TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}
	if tr.Commission != 500 {
		t.Fatalf("commission %d", tr.Commission)
	}
	if len(tr.Legs) != 2 {
		t.Fatalf("expected 2 transfer legs, got %d", len(tr.Legs))
	}

	bal, err := transaction.Balance(ctx, database, env.userID, env.walletID, 100000)
	if err != nil {
		t.Fatal(err)
	}
	if bal != 89500 {
		t.Fatalf("from balance %d, want 89500", bal)
	}

	updated, err := transaction.UpdateTransferOwned(ctx, database, []string{env.userID}, env.userID, tr.GroupID, transaction.TransferInput{
		FromWalletID: env.walletID, ToWalletID: env.wallet2,
		Amount: 10000, Commission: 0, TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Commission != 0 {
		t.Fatalf("updated commission %d", updated.Commission)
	}
	bal, err = transaction.Balance(ctx, database, env.userID, env.walletID, 100000)
	if err != nil {
		t.Fatal(err)
	}
	if bal != 90000 {
		t.Fatalf("from balance after commission removal %d, want 90000", bal)
	}

	if err := transaction.DeleteTransferOwned(ctx, database, []string{env.userID}, env.userID, tr.GroupID); err != nil {
		t.Fatal(err)
	}
}

func TestTransferCommissionLinkedAndHiddenFromList(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	past := time_util.NowUTC().Add(-time.Hour)

	tr, err := transaction.CreateTransfer(ctx, database, env.userID, transaction.TransferInput{
		FromWalletID: env.walletID, ToWalletID: env.wallet2,
		Amount: 10000, Commission: 500, TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}

	list, err := transaction.List(ctx, database, env.userID, transaction.ListFilters{Page: 1, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if list.Meta.Total != 1 {
		t.Fatalf("transfer with commission counts as 1 operation, got %d", list.Meta.Total)
	}
	var transferOut *transaction.Transaction
	for i := range list.Data {
		tx := &list.Data[i]
		if tx.Type == "expense" && tx.TransferGroupID != nil && *tx.TransferGroupID == tr.GroupID {
			t.Fatalf("commission expense must not appear in list: %+v", tx)
		}
		if tx.Type == "transfer" && tx.TransferGroupID != nil && *tx.TransferGroupID == tr.GroupID {
			if !tx.TransferIsOut {
				t.Fatalf("incoming transfer leg must not be a separate journal row: %+v", tx)
			}
			transferOut = tx
		}
	}
	if transferOut == nil {
		t.Fatal("expected transfer out leg in list")
	}
	byDest, err := transaction.List(ctx, database, env.userID, transaction.ListFilters{WalletID: env.wallet2, Page: 1, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if byDest.Meta.Total != 1 || len(byDest.Data) != 1 || byDest.Data[0].TransferIsOut {
		t.Fatalf("destination wallet keeps its incoming leg, got total=%d data=%+v", byDest.Meta.Total, byDest.Data)
	}
	if transferOut.Commission != 500 {
		t.Fatalf("list commission %d, want 500", transferOut.Commission)
	}
	if transferOut.CommissionDisplay != "5.00" {
		t.Fatalf("list commission_display %q, want 5.00", transferOut.CommissionDisplay)
	}

	got, err := transaction.GetByID(ctx, database, env.userID, transferOut.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Commission != 500 {
		t.Fatalf("get commission %d, want 500", got.Commission)
	}

	commissionID := commissionLegID(t, ctx, database, env.userID, tr.GroupID)
	if _, err := transaction.UpdateOwned(ctx, database, []string{env.userID}, env.userID, commissionID, transaction.UpdateInput{
		WalletID: env.walletID, Type: "expense", Amount: 100, TransactionDate: past,
	}); !errors.Is(err, transaction.ErrCommissionLinked) {
		t.Fatalf("update commission: want ErrCommissionLinked, got %v", err)
	}
	if err := transaction.DeleteOwned(ctx, database, []string{env.userID}, env.userID, commissionID); !errors.Is(err, transaction.ErrCommissionLinked) {
		t.Fatalf("delete commission: want ErrCommissionLinked, got %v", err)
	}

	if err := transaction.DeleteOwned(ctx, database, []string{env.userID}, env.userID, transferOut.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := transaction.GetTransferOwned(ctx, database, []string{env.userID}, env.userID, tr.GroupID); !errors.Is(err, transaction.ErrTransferNotFound) {
		t.Fatalf("after deleting transfer, group should be gone, got %v", err)
	}
}

func TestActivateFutureTransaction(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	future := time_util.NowUTC().Add(72 * time.Hour)

	tx, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID:        env.walletID,
		Type:            "expense",
		Amount:          1000,
		CategoryID:      &env.expenseID,
		TransactionDate: future,
	})
	if err != nil {
		t.Fatal(err)
	}
	if tx.Kind != "future" {
		t.Fatalf("expected future, got %s", tx.Kind)
	}

	activated, err := transaction.Activate(ctx, database, env.userID, tx.ID)
	if err != nil {
		t.Fatal(err)
	}
	if activated.Kind != "manual" {
		t.Fatalf("expected manual after activate, got %s", activated.Kind)
	}
}

func TestCreateFutureForSystemCategoryRejected(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	future := time_util.NowUTC().Add(72 * time.Hour)

	cats, err := category.ListByUser(ctx, database, env.userID, "expense")
	if err != nil {
		t.Fatal(err)
	}
	var systemExpenseID string
	for _, c := range cats {
		if c.IsSystem {
			systemExpenseID = c.ID
			break
		}
	}
	if systemExpenseID == "" {
		t.Fatal("expected system expense category")
	}

	_, err = transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID:        env.walletID,
		Type:            "expense",
		Amount:          1000,
		CategoryID:      &systemExpenseID,
		TransactionDate: future,
	})
	if !errors.Is(err, transaction.ErrSystemCategoryPlanned) {
		t.Fatalf("expected ErrSystemCategoryPlanned, got %v", err)
	}
}

func TestWalletsSummaryAndDashboard(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	past := time_util.NowUTC().Add(-time.Hour)

	_, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "expense", Amount: 5000,
		CategoryID: &env.expenseID, TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}

	summary, err := transaction.WalletsSummaryForOwners(ctx, database, env.userID, []string{env.userID})
	if err != nil {
		t.Fatal(err)
	}
	if summary.TotalBalance != 195000 {
		t.Fatalf("total balance %d", summary.TotalBalance)
	}

	dash, err := transaction.DashboardForOwners(ctx, database, env.userID, []string{env.userID})
	if err != nil {
		t.Fatal(err)
	}
	if dash.TotalBalance != 195000 {
		t.Fatalf("dashboard balance %d", dash.TotalBalance)
	}
	if len(dash.RecentTransactions) < 1 {
		t.Fatal("expected recent transactions")
	}
}

func TestListOwnedTwoOwnerIDs(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	past := time_util.NowUTC().Add(-time.Hour)

	created, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "income", Amount: 250,
		CategoryID: &env.incomeID, TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	principalID, err := auth.CreateUser(ctx, database, "txprincipal", hash, "Principal", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	owners := []string{env.userID, principalID}

	res, err := transaction.ListOwned(ctx, database, owners, env.userID, transaction.ListFilters{Page: 1, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if res.Meta.Total < 1 {
		t.Fatalf("meta %+v", res.Meta)
	}

	recent, err := transaction.ListRecentOwned(ctx, database, owners, env.userID, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) < 1 {
		t.Fatal("expected recent list")
	}
	found := false
	for _, row := range recent {
		if row.ID == created.ID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("recent missing %s: %+v", created.ID, recent)
	}

	dash, err := transaction.DashboardForOwners(ctx, database, env.userID, owners)
	if err != nil {
		t.Fatal(err)
	}
	if len(dash.RecentTransactions) < 1 {
		t.Fatal("expected recent transactions")
	}
}

func TestListRecent(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	past := time_util.NowUTC().Add(-time.Hour)

	_, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "income", Amount: 100,
		CategoryID: &env.incomeID, TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}

	recent, err := transaction.ListRecentOwned(ctx, database, []string{env.userID}, env.userID, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) < 1 {
		t.Fatal("expected recent list")
	}
}

func TestListWithFilters(t *testing.T) {
	handle, env := seedEnvFull(t)
	ctx := context.Background()
	database := handle.DB()
	past := time_util.NowUTC().Add(-time.Hour)

	_, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "expense", Amount: 999,
		CategoryID: &env.expenseID, TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}

	res, err := transaction.List(ctx, database, env.userID, transaction.ListFilters{
		WalletID: env.walletID, Type: "expense", Kind: "manual",
		From: "2020-01-01 00:00:00", To: "2030-12-31 23:59:59", Sort: "date_desc",
		Page: 1, Limit: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Meta.Total < 1 {
		t.Fatalf("meta %+v", res.Meta)
	}

	resAsc, err := transaction.List(ctx, database, env.userID, transaction.ListFilters{Sort: "date_asc", Page: 1, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(resAsc.Data) < 1 {
		t.Fatal("expected asc list")
	}

	desc := "уникальный-поиск-xyz"
	_, err = transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "expense", Amount: 100,
		CategoryID: &env.expenseID, TransactionDate: past, Description: &desc,
	})
	if err != nil {
		t.Fatal(err)
	}
	resSearch, err := transaction.List(ctx, database, env.userID, transaction.ListFilters{
		Search: "уникальный-поиск", Page: 1, Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resSearch.Meta.Total < 1 {
		t.Fatalf("search meta %+v", resSearch.Meta)
	}
}

func TestCreateInvalidCategory(t *testing.T) {
	handle, env := seedEnvFull(t)
	ctx := context.Background()
	database := handle.DB()
	badCat := "bad-cat"
	_, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "expense", Amount: 100,
		CategoryID: &badCat, TransactionDate: time_util.NowUTC(),
	})
	if err == nil {
		t.Fatal("expected category error")
	}
}

func TestCreateWithSubcategoryName(t *testing.T) {
	handle, env := seedEnvFull(t)
	ctx := context.Background()
	database := handle.DB()
	subName := "Автобус"
	tx, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "expense", Amount: 500,
		CategoryID: &env.expenseID, SubcategoryName: &subName,
		TransactionDate: time_util.NowUTC().Add(-time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if tx.SubcategoryID == nil || *tx.SubcategoryID == "" {
		t.Fatal("expected subcategory id")
	}
}

func TestCreateWithMerchantAndTags(t *testing.T) {
	handle, env := seedEnvFull(t)
	ctx := context.Background()
	database := handle.DB()
	merchantName := "Пятёрочка"
	tx, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "expense", Amount: 1200,
		CategoryID: &env.expenseID, ShopName: &merchantName,
		TagNames:        []string{"отпуск", "семья"},
		TransactionDate: time_util.NowUTC().Add(-time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if tx.ShopID == nil || tx.ShopName == nil || *tx.ShopName != "Пятёрочка" {
		t.Fatalf("shop=%v %v", tx.ShopID, tx.ShopName)
	}
	if len(tx.Tags) != 2 {
		t.Fatalf("tags=%v", tx.Tags)
	}

	list, err := transaction.List(ctx, database, env.userID, transaction.ListFilters{
		ShopID: *tx.ShopID, Page: 1, Limit: 10,
	})
	if err != nil {
		t.Fatalf("shop filter: %v", err)
	}
	if list.Meta.Total != 1 {
		t.Fatalf("shop filter meta=%+v", list.Meta)
	}
	listTag, err := transaction.List(ctx, database, env.userID, transaction.ListFilters{
		TagID: tx.Tags[0].ID, Page: 1, Limit: 10,
	})
	if err != nil {
		t.Fatalf("tag filter: %v", err)
	}
	if listTag.Meta.Total != 1 {
		t.Fatalf("tag filter meta=%+v", listTag.Meta)
	}

	updated, err := transaction.UpdateOwned(ctx, database, []string{env.userID}, env.userID, tx.ID, transaction.UpdateInput{
		WalletID: env.walletID, Type: "expense", Amount: 1300,
		CategoryID: &env.expenseID, ShopID: tx.ShopID,
		TagIDs:          []string{tx.Tags[0].ID},
		SetTags:         true,
		TransactionDate: time_util.NowUTC().Add(-time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Tags) != 1 || updated.Tags[0].ID != tx.Tags[0].ID {
		t.Fatalf("updated tags=%v", updated.Tags)
	}
	// Update without SetTags must keep existing tags
	kept, err := transaction.UpdateOwned(ctx, database, []string{env.userID}, env.userID, tx.ID, transaction.UpdateInput{
		WalletID: env.walletID, Type: "expense", Amount: 1400,
		CategoryID: &env.expenseID, ShopID: tx.ShopID,
		TransactionDate: time_util.NowUTC().Add(-time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(kept.Tags) != 1 {
		t.Fatalf("tags cleared unexpectedly: %v", kept.Tags)
	}

	if _, err := database.ExecContext(ctx, `DELETE FROM shops WHERE id = $1`, *tx.ShopID); err != nil {
		t.Fatal(err)
	}
	got, err := transaction.GetByID(ctx, database, env.userID, tx.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ShopID != nil {
		t.Fatalf("expected shop cleared, got %v", *got.ShopID)
	}
}

func seedBanksForTest(t *testing.T, ctx context.Context, database *sql.DB) {
	t.Helper()
	if err := bank.SeedIfEmpty(ctx, database); err != nil {
		t.Fatal(err)
	}
}

func insertCreditCardWallet(t *testing.T, ctx context.Context, database *sql.DB, userID, id string, limit, balance int64) {
	t.Helper()
	seedBanksForTest(t, ctx, database)
	_, err := database.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, bank_id, credit_limit, initial_balance, current_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Кредитка', 'credit_card', 'tinkoff', $3, $4, $5, 'active', utc_now_text(), utc_now_text())`,
		id, userID, limit, balance, balance)
	if err != nil {
		t.Fatal(err)
	}
}

func commissionDescription(t *testing.T, ctx context.Context, database *sql.DB, userID, groupID string, amount int64) string {
	t.Helper()
	var desc sql.NullString
	err := database.QueryRowContext(ctx, `
		SELECT description FROM transactions
		WHERE user_id = $1 AND transfer_group_id = $2 AND type = 'expense' AND amount = $3`,
		userID, groupID, amount).Scan(&desc)
	if err != nil {
		t.Fatal(err)
	}
	if !desc.Valid {
		return ""
	}
	return desc.String
}

func commissionLegID(t *testing.T, ctx context.Context, database *sql.DB, userID, groupID string) string {
	t.Helper()
	var id string
	err := database.QueryRowContext(ctx, `
		SELECT id FROM transactions
		WHERE user_id = $1 AND transfer_group_id = $2 AND type = 'expense'
		LIMIT 1`,
		userID, groupID).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDashboardExcludesCreditCards(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	insertCreditCardWallet(t, ctx, database, env.userID, "cc-1", 6_500_000, 50_000)
	if err := wallet_balance.Refresh(ctx, database, env.userID); err != nil {
		t.Fatal(err)
	}

	dash, err := transaction.DashboardForOwners(ctx, database, env.userID, []string{env.userID})
	if err != nil {
		t.Fatal(err)
	}
	if dash.TotalBalance != 200_000 {
		t.Fatalf("total balance %d, want 200000 (cash only)", dash.TotalBalance)
	}
	if dash.CreditCardsSummary == nil {
		t.Fatal("expected credit_cards_summary")
	}
	if dash.CreditCardsSummary.Count != 1 || dash.CreditCardsSummary.TotalBalance != 50_000 {
		t.Fatalf("credit summary %+v", dash.CreditCardsSummary)
	}
	if dash.CreditCardsSummary.TotalLimit != 6_500_000 {
		t.Fatalf("total limit %d", dash.CreditCardsSummary.TotalLimit)
	}
}

func TestTransferCommissionCreditCardDescriptions(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	past := time_util.NowUTC().Add(-time.Hour)
	insertCreditCardWallet(t, ctx, database, env.userID, "cc-1", 6_500_000, 0)
	if err := wallet_balance.Refresh(ctx, database, env.userID); err != nil {
		t.Fatal(err)
	}

	toCC, err := transaction.CreateTransfer(ctx, database, env.userID, transaction.TransferInput{
		FromWalletID: env.walletID, ToWalletID: "cc-1",
		Amount: 10_000, Commission: 100, TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := commissionDescription(t, ctx, database, env.userID, toCC.GroupID, 100); got != "Комиссия за использование карты" {
		t.Fatalf("to credit card commission desc %q", got)
	}

	fromCC, err := transaction.CreateTransfer(ctx, database, env.userID, transaction.TransferInput{
		FromWalletID: "cc-1", ToWalletID: env.wallet2,
		Amount: 5_000, Commission: 50, TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := commissionDescription(t, ctx, database, env.userID, fromCC.GroupID, 50); got != "Комиссия за перевод" {
		t.Fatalf("from credit card commission desc %q", got)
	}
}

func TestCreditCardPaymentMayExceedLimit(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	past := time_util.NowUTC().Add(-time.Hour)
	insertCreditCardWallet(t, ctx, database, env.userID, "cc-1", 200_000, 0)
	if err := wallet_balance.Refresh(ctx, database, env.userID); err != nil {
		t.Fatal(err)
	}

	_, err := transaction.CreateTransfer(ctx, database, env.userID, transaction.TransferInput{
		FromWalletID: env.walletID, ToWalletID: "cc-1",
		Amount: 250_000, TransactionDate: past,
	})
	if err != nil {
		t.Fatalf("over-limit payment: %v", err)
	}
	var balance int64
	if err := database.QueryRowContext(ctx, `SELECT current_balance FROM wallets WHERE id = 'cc-1'`).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	if balance != 250_000 {
		t.Fatalf("credit card balance %d, want 250000", balance)
	}
}

func TestCreditCardConcurrentPaymentsMayBothExceedLimit(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	past := time_util.NowUTC().Add(-time.Hour)
	insertCreditCardWallet(t, ctx, database, env.userID, "cc-1", 200_000, 100_000)
	if err := wallet_balance.Refresh(ctx, database, env.userID); err != nil {
		t.Fatal(err)
	}

	const n = 2
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = transaction.CreateTransfer(ctx, database, env.userID, transaction.TransferInput{
				FromWalletID: env.walletID, ToWalletID: "cc-1",
				Amount: 100_000, TransactionDate: past,
			})
		}(i)
	}
	wg.Wait()

	for _, err := range errs {
		if err != nil {
			t.Fatalf("unexpected error: %v", errs)
		}
	}
	var legs int
	if err := database.QueryRow(`SELECT COUNT(*) FROM transactions WHERE wallet_id = 'cc-1' AND type = 'transfer'`).Scan(&legs); err != nil {
		t.Fatal(err)
	}
	if legs != 2 {
		t.Fatalf("credit card transfer legs = %d, want 2", legs)
	}
	var balance int64
	if err := database.QueryRowContext(ctx, `SELECT current_balance FROM wallets WHERE id = 'cc-1'`).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	if balance != 300_000 {
		t.Fatalf("credit card balance %d, want 300000", balance)
	}
}

func countUserTransactions(t *testing.T, database *sql.DB, userID string) int {
	t.Helper()
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM transactions WHERE user_id = $1`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreateRollsBackWhenTagsFail(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	if _, err := database.Exec(`
	CREATE OR REPLACE FUNCTION test_fail_tx_tags()
	RETURNS trigger AS $$
	BEGIN
		RAISE EXCEPTION 'test-fail-tags';
	END;
	$$ LANGUAGE plpgsql;
`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`
	CREATE TRIGGER test_fail_tx_tags
	AFTER INSERT ON transaction_tags
	FOR EACH ROW EXECUTE FUNCTION test_fail_tx_tags();
`); err != nil {
		t.Fatal(err)
	}

	_, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID:        env.walletID,
		Type:            "expense",
		Amount:          2500,
		CategoryID:      &env.expenseID,
		TagNames:        []string{"отпуск"},
		TransactionDate: time_util.NowUTC().Add(-time.Hour),
	})
	if err == nil {
		t.Fatal("expected tag insert to fail")
	}
	if n := countUserTransactions(t, database, env.userID); n != 0 {
		t.Fatalf("transactions after tag failure = %d, want 0", n)
	}
}

func TestCreateRollsBackWhenBalanceRefreshFails(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	if _, err := database.Exec(`
	CREATE OR REPLACE FUNCTION test_fail_balance_refresh()
	RETURNS trigger AS $$
	BEGIN
		RAISE EXCEPTION 'test-fail-refresh';
	END;
	$$ LANGUAGE plpgsql;
`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`
	CREATE TRIGGER test_fail_balance_refresh
	AFTER UPDATE OF current_balance ON wallets
	FOR EACH ROW EXECUTE FUNCTION test_fail_balance_refresh();
`); err != nil {
		t.Fatal(err)
	}

	_, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID:        env.walletID,
		Type:            "expense",
		Amount:          2500,
		CategoryID:      &env.expenseID,
		TransactionDate: time_util.NowUTC().Add(-time.Hour),
	})
	if err == nil {
		t.Fatal("expected balance refresh to fail")
	}
	if n := countUserTransactions(t, database, env.userID); n != 0 {
		t.Fatalf("transactions after refresh failure = %d, want 0", n)
	}
}

func TestUpdateRollsBackWhenTagsFail(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	past := time_util.NowUTC().Add(-time.Hour)
	tx, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID:        env.walletID,
		Type:            "expense",
		Amount:          2500,
		CategoryID:      &env.expenseID,
		TransactionDate: past,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`
	CREATE OR REPLACE FUNCTION test_fail_tx_tags_update()
	RETURNS trigger AS $$
	BEGIN
		RAISE EXCEPTION 'test-fail-tags';
	END;
	$$ LANGUAGE plpgsql;
`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`
	CREATE TRIGGER test_fail_tx_tags_update
	AFTER INSERT ON transaction_tags
	FOR EACH ROW EXECUTE FUNCTION test_fail_tx_tags_update();
`); err != nil {
		t.Fatal(err)
	}

	_, err = transaction.UpdateOwned(ctx, database, []string{env.userID}, env.userID, tx.ID, transaction.UpdateInput{
		WalletID:        env.walletID,
		Type:            "expense",
		Amount:          9999,
		CategoryID:      &env.expenseID,
		TagNames:        []string{"отпуск"},
		SetTags:         true,
		TransactionDate: past,
	})
	if err == nil {
		t.Fatal("expected tag update to fail")
	}
	got, err := transaction.GetByID(ctx, database, env.userID, tx.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Amount != 2500 {
		t.Fatalf("amount after failed update = %d, want 2500", got.Amount)
	}
}

func TestCreateTransferRollsBackWhenBalanceRefreshFails(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	if _, err := database.Exec(`
	CREATE OR REPLACE FUNCTION test_fail_transfer_refresh()
	RETURNS trigger AS $$
	BEGIN
		RAISE EXCEPTION 'test-fail-refresh';
	END;
	$$ LANGUAGE plpgsql;
`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`
	CREATE TRIGGER test_fail_transfer_refresh
	AFTER UPDATE OF current_balance ON wallets
	FOR EACH ROW EXECUTE FUNCTION test_fail_transfer_refresh();
`); err != nil {
		t.Fatal(err)
	}

	_, err := transaction.CreateTransfer(ctx, database, env.userID, transaction.TransferInput{
		FromWalletID:    env.walletID,
		ToWalletID:      env.wallet2,
		Amount:          1000,
		TransactionDate: time_util.NowUTC().Add(-time.Hour),
	})
	if err == nil {
		t.Fatal("expected transfer refresh to fail")
	}
	if n := countUserTransactions(t, database, env.userID); n != 0 {
		t.Fatalf("transactions after failed transfer = %d, want 0", n)
	}
}
