package receipt

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"database/sql"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/category"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/merchant"
	"github.com/kai-zer-ru/buhgalter/internal/receipt/fns"
	"github.com/kai-zer-ru/buhgalter/internal/store"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
)

type receiptSeed struct {
	mgr       *db.Manager
	userID    string
	accountID string
	expenseID string
}

func seedReceiptEnv(t *testing.T) receiptSeed {
	t.Helper()
	dir := t.TempDir()
	mgr, err := db.NewManager(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mgr.Close() })
	ctx := context.Background()
	sqlDB := mgr.DB()

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, sqlDB, "receiptuser", hash, "Receipt User", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	accountID := "acc-receipt"
	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO accounts (id, user_id, name, type, initial_balance, status, created_at, updated_at)
		VALUES (?, ?, 'Кошелёк', 'cash', 100000, 'active', datetime('now'), datetime('now'))`,
		accountID, userID)
	if err != nil {
		t.Fatal(err)
	}
	cats, err := category.ListByUser(ctx, sqlDB, userID, "expense")
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) == 0 {
		t.Fatal("expected expense categories")
	}
	return receiptSeed{mgr: mgr, userID: userID, accountID: accountID, expenseID: cats[0].ID}
}

func sampleParsedReceipt() fns.ParsedReceipt {
	dt := time.Date(2026, 1, 15, 10, 30, 0, 0, time.UTC)
	return fns.ParsedReceipt{
		FiscalDriveNumber:    "7288940700123456",
		FiscalDocumentNumber: "12345",
		FiscalSign:           "9876543210",
		DateTime:             dt,
		TotalSum:             15000,
		StoreName:            "Магнит",
		UserINN:              "7701234567",
		Items: []fns.Item{
			{Name: "Молоко", Quantity: 1, Price: 10000, Sum: 10000},
			{Name: "Хлеб", Quantity: 1, Price: 5000, Sum: 5000},
		},
		FNSCheckURL: "https://proverkacheka.nalog.ru/?fn=7288940700123456",
	}
}

func TestImport_createsStoreAndTransactions(t *testing.T) {
	env := seedReceiptEnv(t)
	ctx := context.Background()
	receipt := sampleParsedReceipt()
	cat := env.expenseID

	receipt.TotalSum = 14000
	result, err := Import(ctx, env.mgr.DB(), env.userID, ImportInput{
		AccountID:            env.accountID,
		FiscalDriveNumber:    receipt.FiscalDriveNumber,
		FiscalDocumentNumber: receipt.FiscalDocumentNumber,
		FiscalSign:           receipt.FiscalSign,
		Receipt:              receipt,
		Items: []ImportItemInput{
			{Index: 0, CategoryID: &cat, Include: true},
			{Index: 1, CategoryID: &cat, Include: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Transactions) != 1 {
		t.Fatalf("expected 1 transaction, got %d", len(result.Transactions))
	}
	txRow := result.Transactions[0]
	if txRow.Amount != 14000 {
		t.Fatalf("expected receipt total 14000, got %d", txRow.Amount)
	}
	if txRow.ReceiptImportID == nil || *txRow.ReceiptImportID != result.ReceiptImportID {
		t.Fatalf("missing receipt_import_id on tx %s", txRow.ID)
	}
	if txRow.StoreID == nil || txRow.StoreName == nil || *txRow.StoreName != "Магнит" {
		t.Fatalf("expected store on tx %+v", txRow)
	}
	if txRow.MerchantID == nil || txRow.MerchantName == nil || *txRow.MerchantName != "Магнит" {
		t.Fatalf("expected merchant on tx %+v", txRow)
	}
	if txRow.Description == nil || *txRow.Description != "Чек №12345" {
		t.Fatalf("unexpected description: %v", txRow.Description)
	}
	if txRow.CategoryID == nil || *txRow.CategoryID != cat {
		t.Fatalf("expected shared category on the expense, got %+v", txRow.CategoryID)
	}
	var itemIndex sql.NullInt64
	if err := env.mgr.DB().QueryRow(`SELECT receipt_item_index FROM transactions WHERE id = ?`, txRow.ID).Scan(&itemIndex); err != nil {
		t.Fatal(err)
	}
	if itemIndex.Valid {
		t.Fatalf("expected no receipt_item_index, got %v", itemIndex.Int64)
	}

	stores, err := store.List(ctx, env.mgr.DB(), env.userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stores) != 1 || stores[0].Name != "Магнит" {
		t.Fatalf("unexpected stores: %+v", stores)
	}
	if result.Transactions[0].MerchantID == nil {
		t.Fatalf("expected merchant id on the expense: %+v", result.Transactions[0])
	}
	merchants, err := merchant.List(ctx, env.mgr.DB(), env.userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(merchants) != 1 || merchants[0].Name != "Магнит" || merchants[0].Icon != "default" {
		t.Fatalf("expected one default merchant Магнит, got %+v", merchants)
	}

	detail, err := GetByID(ctx, env.mgr.DB(), env.userID, result.ReceiptImportID, result.Transactions[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Items) != 2 || detail.FNSCheckURL == "" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	if detail.HighlightItemIndex != nil {
		t.Fatalf("expected no highlight on a whole-receipt expense, got %v", *detail.HighlightItemIndex)
	}
	if detail.Items[0].CategoryName == "" || detail.Items[1].CategoryName == "" {
		t.Fatalf("expected category on both lines, got %+v", detail.Items)
	}
	if n := countRows(t, env.mgr.DB(), `SELECT COUNT(*) FROM receipt_import_item_categories WHERE receipt_import_id = ?`, result.ReceiptImportID); n != 2 {
		t.Fatalf("expected 2 item categories, got %d", n)
	}
}

func TestImport_excludedLineStaysUncategorizedAndAmountCapped(t *testing.T) {
	env := seedReceiptEnv(t)
	ctx := context.Background()
	receipt := sampleParsedReceipt()
	receipt.TotalSum = 8000
	cat := env.expenseID
	result, err := Import(ctx, env.mgr.DB(), env.userID, ImportInput{
		AccountID:            env.accountID,
		FiscalDriveNumber:    receipt.FiscalDriveNumber,
		FiscalDocumentNumber: receipt.FiscalDocumentNumber,
		FiscalSign:           receipt.FiscalSign,
		Receipt:              receipt,
		Items: []ImportItemInput{
			{Index: 0, CategoryID: &cat, Include: true},
			{Index: 1, CategoryID: &cat, Include: false},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Transactions) != 1 || result.Transactions[0].Amount != 8000 {
		t.Fatalf("expected one expense capped at receipt total, got %+v", result.Transactions)
	}
	detail, err := GetByID(ctx, env.mgr.DB(), env.userID, result.ReceiptImportID, result.Transactions[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Items[0].CategoryName == "" {
		t.Fatal("expected category on the included line")
	}
	if detail.Items[1].CategoryName != "" || detail.Items[1].SubcategoryName != "" {
		t.Fatalf("excluded line picked up the expense category: %+v", detail.Items[1])
	}
}

func TestImport_duplicateRejected(t *testing.T) {
	env := seedReceiptEnv(t)
	ctx := context.Background()
	receipt := sampleParsedReceipt()
	cat := env.expenseID
	in := ImportInput{
		AccountID:            env.accountID,
		FiscalDriveNumber:    receipt.FiscalDriveNumber,
		FiscalDocumentNumber: receipt.FiscalDocumentNumber,
		FiscalSign:           receipt.FiscalSign,
		Receipt:              receipt,
		Items:                []ImportItemInput{{Index: 0, CategoryID: &cat, Include: true}},
	}
	if _, err := Import(ctx, env.mgr.DB(), env.userID, in); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(ctx, env.mgr.DB(), env.userID, in); err != ErrDuplicate {
		t.Fatalf("expected ErrDuplicate, got %v", err)
	}
}

func TestImport_duplicateAfterAttach(t *testing.T) {
	env := seedReceiptEnv(t)
	ctx := context.Background()
	receipt := sampleParsedReceipt()
	cat := env.expenseID
	txRow, err := transaction.Create(ctx, env.mgr.DB(), env.userID, transaction.CreateInput{
		AccountID: env.accountID, Type: "expense", Amount: receipt.TotalSum,
		CategoryID: &cat, TransactionDate: receipt.DateTime,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Attach(ctx, env.mgr.DB(), env.userID, AttachInput{
		TransactionID: txRow.ID, FiscalDriveNumber: receipt.FiscalDriveNumber,
		FiscalDocumentNumber: receipt.FiscalDocumentNumber, FiscalSign: receipt.FiscalSign,
		Receipt: receipt, Items: attachItemsForReceipt(receipt, cat),
	}); err != nil {
		t.Fatal(err)
	}
	_, err = Import(ctx, env.mgr.DB(), env.userID, ImportInput{
		AccountID: env.accountID, FiscalDriveNumber: receipt.FiscalDriveNumber,
		FiscalDocumentNumber: receipt.FiscalDocumentNumber, FiscalSign: receipt.FiscalSign,
		Receipt: receipt,
		Items:   []ImportItemInput{{Index: 0, CategoryID: &cat, Include: true}, {Index: 1, CategoryID: &cat, Include: true}},
	})
	if err != ErrDuplicate {
		t.Fatalf("expected ErrDuplicate after attach, got %v", err)
	}
}

func TestAttach_linksReceiptToExpense(t *testing.T) {
	env := seedReceiptEnv(t)
	ctx := context.Background()
	receipt := sampleParsedReceipt()
	cat := env.expenseID
	amount := receipt.TotalSum
	txRow, err := transaction.Create(ctx, env.mgr.DB(), env.userID, transaction.CreateInput{
		AccountID:       env.accountID,
		Type:            "expense",
		Amount:          amount,
		CategoryID:      &cat,
		TransactionDate: receipt.DateTime,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := Attach(ctx, env.mgr.DB(), env.userID, AttachInput{
		TransactionID:        txRow.ID,
		FiscalDriveNumber:    receipt.FiscalDriveNumber,
		FiscalDocumentNumber: receipt.FiscalDocumentNumber,
		FiscalSign:           receipt.FiscalSign,
		Receipt:              receipt,
		Items:                attachItemsForReceipt(receipt, cat),
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Transaction.ReceiptImportID == nil || *result.Transaction.ReceiptImportID != result.ReceiptImportID {
		t.Fatalf("expected receipt_import_id on transaction, got %+v", result.Transaction)
	}
	if result.Transaction.MerchantID == nil || result.Transaction.MerchantName == nil || *result.Transaction.MerchantName != "Магнит" {
		t.Fatalf("expected merchant from receipt point, got %+v", result.Transaction)
	}
}

func TestImport_reusesMerchantByNameOrAlias(t *testing.T) {
	for _, storeName := range []string{"пятёрочка", "Магнит"} {
		t.Run(storeName, func(t *testing.T) {
			env := seedReceiptEnv(t)
			ctx := context.Background()
			if _, err := merchant.CreateWithAliases(ctx, env.mgr.DB(), env.userID, "Пятёрочка", "shopping", []string{"Магнит"}); err != nil {
				t.Fatal(err)
			}
			receipt := sampleParsedReceipt()
			receipt.StoreName = storeName
			cat := env.expenseID
			result, err := Import(ctx, env.mgr.DB(), env.userID, ImportInput{
				AccountID:            env.accountID,
				FiscalDriveNumber:    receipt.FiscalDriveNumber,
				FiscalDocumentNumber: receipt.FiscalDocumentNumber,
				FiscalSign:           receipt.FiscalSign,
				Receipt:              receipt,
				Items: []ImportItemInput{
					{Index: 0, CategoryID: &cat, Include: true},
					{Index: 1, CategoryID: &cat, Include: false},
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Transactions) != 1 {
				t.Fatalf("expected 1 included row, got %d", len(result.Transactions))
			}
			tx := result.Transactions[0]
			if tx.Amount != 10000 {
				t.Fatalf("expected included line sum 10000, got %d", tx.Amount)
			}
			if tx.MerchantName == nil || *tx.MerchantName != "Пятёрочка" {
				t.Fatalf("expected existing merchant, got %+v", tx)
			}
			merchants, err := merchant.List(ctx, env.mgr.DB(), env.userID)
			if err != nil {
				t.Fatal(err)
			}
			if len(merchants) != 1 || merchants[0].Icon != "shopping" {
				t.Fatalf("expected the original merchant only, got %+v", merchants)
			}
		})
	}
}

func TestImport_blankStoreNameSkipsMerchant(t *testing.T) {
	env := seedReceiptEnv(t)
	ctx := context.Background()
	receipt := sampleParsedReceipt()
	receipt.StoreName = "   "
	cat := env.expenseID
	result, err := Import(ctx, env.mgr.DB(), env.userID, ImportInput{
		AccountID:            env.accountID,
		FiscalDriveNumber:    receipt.FiscalDriveNumber,
		FiscalDocumentNumber: receipt.FiscalDocumentNumber,
		FiscalSign:           receipt.FiscalSign,
		Receipt:              receipt,
		Items:                []ImportItemInput{{Index: 0, CategoryID: &cat, Include: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx := result.Transactions[0]
	if tx.MerchantID != nil || tx.StoreID != nil {
		t.Fatalf("expected empty merchant and store, got %+v", tx)
	}
	if n := countRows(t, env.mgr.DB(), `SELECT COUNT(*) FROM merchants WHERE user_id = ?`, env.userID); n != 0 {
		t.Fatalf("expected no merchant, got %d", n)
	}
	if n := countRows(t, env.mgr.DB(), `SELECT COUNT(*) FROM stores WHERE user_id = ?`, env.userID); n != 0 {
		t.Fatalf("expected no store, got %d", n)
	}
}

func TestImport_merchantResolveErrorRollsBack(t *testing.T) {
	env := seedReceiptEnv(t)
	ctx := context.Background()
	if _, err := env.mgr.DB().ExecContext(ctx, `
		CREATE TRIGGER block_merchant_insert BEFORE INSERT ON merchants
		BEGIN
			SELECT RAISE(ABORT, 'block merchant');
		END`); err != nil {
		t.Fatal(err)
	}
	receipt := sampleParsedReceipt()
	cat := env.expenseID
	_, err := Import(ctx, env.mgr.DB(), env.userID, ImportInput{
		AccountID:            env.accountID,
		FiscalDriveNumber:    receipt.FiscalDriveNumber,
		FiscalDocumentNumber: receipt.FiscalDocumentNumber,
		FiscalSign:           receipt.FiscalSign,
		Receipt:              receipt,
		Items:                []ImportItemInput{{Index: 0, CategoryID: &cat, Include: true}},
	})
	if err == nil {
		t.Fatal("expected resolve error")
	}
	for _, table := range []string{"merchants", "stores", "receipt_imports", "transactions"} {
		if n := countRows(t, env.mgr.DB(), `SELECT COUNT(*) FROM `+table+` WHERE user_id = ?`, env.userID); n != 0 {
			t.Fatalf("expected rollback of %s, got %d rows", table, n)
		}
	}
}

func countRows(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
