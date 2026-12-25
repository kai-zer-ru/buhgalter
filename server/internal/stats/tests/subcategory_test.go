package stats_test

import (
	"context"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/category"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/receipt"
	"github.com/kai-zer-ru/buhgalter/internal/receipt/fiscal"
	"github.com/kai-zer-ru/buhgalter/internal/stats"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
)

func TestBySubcategoryManualAndReceiptLines(t *testing.T) {
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })
	ctx := context.Background()
	sqlDB := mgr.DB()

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, sqlDB, "substats", hash, "Sub Stats", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, created_at, updated_at)
		VALUES ('acc-substats', $1, 'Кошелёк', 'cash', 100000, 'active', utc_now_text(), utc_now_text())`, userID)
	if err != nil {
		t.Fatal(err)
	}

	cat, err := category.Create(ctx, sqlDB, userID, "Еда тест", "expense", "food", 1)
	if err != nil {
		t.Fatal(err)
	}
	sub, err := category.CreateSubcategory(ctx, sqlDB, userID, cat.ID, "Молочка", "food")
	if err != nil {
		t.Fatal(err)
	}

	past := time.Now().UTC().Add(-2 * time.Hour)
	if _, err := transaction.Create(ctx, sqlDB, userID, transaction.CreateInput{
		WalletID: "acc-substats", Type: "expense", Amount: 2500,
		CategoryID: &cat.ID, SubcategoryID: &sub.ID, TransactionDate: past,
	}); err != nil {
		t.Fatal(err)
	}

	receiptAt := time.Date(2026, 1, 15, 10, 30, 0, 0, time.UTC)
	parsed := fiscal.ParsedReceipt{
		FiscalDriveNumber: "7288940700123999", FiscalDocumentNumber: "22345", FiscalSign: "9876543211",
		DateTime: receiptAt, TotalSum: 10000, StoreName: "Магнит",
		Items:    []fiscal.Item{{Name: "Молоко", Quantity: 1, Price: 10000, Sum: 10000}},
		CheckURL: "https://proverkacheka.nalog.ru/?fn=7288940700123999",
	}
	if _, err := receipt.Import(ctx, sqlDB, userID, receipt.ImportInput{
		WalletID: "acc-substats", FiscalDriveNumber: parsed.FiscalDriveNumber,
		FiscalDocumentNumber: parsed.FiscalDocumentNumber, FiscalSign: parsed.FiscalSign,
		Receipt: parsed,
		Items:   []receipt.ImportItemInput{{Index: 0, CategoryID: &cat.ID, SubcategoryID: &sub.ID, Include: true}},
	}); err != nil {
		t.Fatal(err)
	}

	rows, err := stats.New(sqlDB).BySubcategory(ctx, userID, stats.Filters{})
	if err != nil {
		t.Fatal(err)
	}
	var got int64
	for _, row := range rows {
		if row.SubcategoryID == sub.ID {
			got += row.Total
		}
	}
	if got != 12500 {
		t.Fatalf("subcategory total=%d rows=%+v", got, rows)
	}
}
