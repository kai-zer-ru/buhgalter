package receipt_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/receipt"
	"github.com/kai-zer-ru/buhgalter/internal/shop"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
)

func TestAttach_sumMismatch(t *testing.T) {
	env := seedReceiptEnv(t)
	ctx := context.Background()
	parsed := sampleParsedReceipt()
	cat := env.expenseID
	txRow, err := transaction.Create(ctx, env.mgr.DB(), env.userID, transaction.CreateInput{
		WalletID:        env.walletID,
		Type:            "expense",
		Amount:          parsed.TotalSum + 100,
		CategoryID:      &cat,
		TransactionDate: parsed.DateTime,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = receipt.Attach(ctx, env.mgr.DB(), env.userID, receipt.AttachInput{
		TransactionID:        txRow.ID,
		FiscalDriveNumber:    parsed.FiscalDriveNumber,
		FiscalDocumentNumber: parsed.FiscalDocumentNumber,
		FiscalSign:           parsed.FiscalSign,
		Receipt:              parsed,
		Items:                attachItemsForReceipt(parsed, cat),
	})
	var mismatch *receipt.SumMismatchError
	if !errors.As(err, &mismatch) {
		t.Fatalf("expected SumMismatchError, got %v", err)
	}
	if mismatch.TransactionAmount != txRow.Amount || mismatch.ReceiptTotalSum != parsed.TotalSum {
		t.Fatalf("unexpected amounts: %+v", mismatch)
	}

	result, err := receipt.Attach(ctx, env.mgr.DB(), env.userID, receipt.AttachInput{
		TransactionID:          txRow.ID,
		FiscalDriveNumber:      parsed.FiscalDriveNumber,
		FiscalDocumentNumber:   parsed.FiscalDocumentNumber,
		FiscalSign:             parsed.FiscalSign,
		Receipt:                parsed,
		Items:                  attachItemsForReceipt(parsed, cat),
		AcknowledgeSumMismatch: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Transaction.ReceiptImportID == nil {
		t.Fatal("expected receipt_import_id")
	}
}

func TestAttach_rejectsSecondTransaction(t *testing.T) {
	env := seedReceiptEnv(t)
	ctx := context.Background()
	parsed := sampleParsedReceipt()
	cat := env.expenseID

	first, err := transaction.Create(ctx, env.mgr.DB(), env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "expense", Amount: parsed.TotalSum,
		CategoryID: &cat, TransactionDate: parsed.DateTime,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = receipt.Attach(ctx, env.mgr.DB(), env.userID, receipt.AttachInput{
		TransactionID: first.ID, FiscalDriveNumber: parsed.FiscalDriveNumber,
		FiscalDocumentNumber: parsed.FiscalDocumentNumber, FiscalSign: parsed.FiscalSign,
		Receipt: parsed, Items: attachItemsForReceipt(parsed, cat),
	})
	if err != nil {
		t.Fatal(err)
	}

	second, err := transaction.Create(ctx, env.mgr.DB(), env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "expense", Amount: parsed.TotalSum,
		CategoryID: &cat, TransactionDate: parsed.DateTime.Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = receipt.Attach(ctx, env.mgr.DB(), env.userID, receipt.AttachInput{
		TransactionID: second.ID, FiscalDriveNumber: parsed.FiscalDriveNumber,
		FiscalDocumentNumber: parsed.FiscalDocumentNumber, FiscalSign: parsed.FiscalSign,
		Receipt: parsed, Items: attachItemsForReceipt(parsed, cat),
	})
	if !errors.Is(err, receipt.ErrDuplicate) {
		t.Fatalf("expected ErrDuplicate on second attach, got %v", err)
	}
}

func TestAttach_setsMerchantWhenMissing(t *testing.T) {
	env := seedReceiptEnv(t)
	ctx := context.Background()
	parsed := sampleParsedReceipt()
	cat := env.expenseID
	txRow, err := transaction.Create(ctx, env.mgr.DB(), env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "expense", Amount: parsed.TotalSum,
		CategoryID: &cat, TransactionDate: parsed.DateTime,
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := receipt.Attach(ctx, env.mgr.DB(), env.userID, receipt.AttachInput{
		TransactionID: txRow.ID, FiscalDriveNumber: parsed.FiscalDriveNumber,
		FiscalDocumentNumber: parsed.FiscalDocumentNumber, FiscalSign: parsed.FiscalSign,
		Receipt: parsed, Items: attachItemsForReceipt(parsed, cat),
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Transaction.ShopName == nil || *result.Transaction.ShopName != "Магнит" || result.Transaction.StoreID == nil {
		t.Fatalf("expected point shop and store, got %+v", result.Transaction)
	}
}

func TestAttach_keepsExistingMerchant(t *testing.T) {
	env := seedReceiptEnv(t)
	ctx := context.Background()
	parsed := sampleParsedReceipt()
	cat := env.expenseID
	name := "Лента"
	txRow, err := transaction.Create(ctx, env.mgr.DB(), env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "expense", Amount: parsed.TotalSum,
		CategoryID: &cat, ShopName: &name, TransactionDate: parsed.DateTime,
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := receipt.Attach(ctx, env.mgr.DB(), env.userID, receipt.AttachInput{
		TransactionID: txRow.ID, FiscalDriveNumber: parsed.FiscalDriveNumber,
		FiscalDocumentNumber: parsed.FiscalDocumentNumber, FiscalSign: parsed.FiscalSign,
		Receipt: parsed, Items: attachItemsForReceipt(parsed, cat),
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Transaction.ShopID == nil || result.Transaction.ShopName == nil ||
		*result.Transaction.ShopID != *txRow.ShopID || *result.Transaction.ShopName != "Лента" {
		t.Fatalf("shop overwritten: before %v after %+v", txRow.ShopID, result.Transaction)
	}
	shops, err := shop.List(ctx, env.mgr.DB(), env.userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(shops) != 1 || shops[0].Name != "Лента" {
		t.Fatalf("expected not to create the receipt point, got %+v", shops)
	}
}

func TestAttach_blankStoreNameLeavesMerchant(t *testing.T) {
	env := seedReceiptEnv(t)
	ctx := context.Background()
	parsed := sampleParsedReceipt()
	parsed.StoreName = "  "
	cat := env.expenseID
	name := "Лента"
	txRow, err := transaction.Create(ctx, env.mgr.DB(), env.userID, transaction.CreateInput{
		WalletID: env.walletID, Type: "expense", Amount: parsed.TotalSum,
		CategoryID: &cat, ShopName: &name, TransactionDate: parsed.DateTime,
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := receipt.Attach(ctx, env.mgr.DB(), env.userID, receipt.AttachInput{
		TransactionID: txRow.ID, FiscalDriveNumber: parsed.FiscalDriveNumber,
		FiscalDocumentNumber: parsed.FiscalDocumentNumber, FiscalSign: parsed.FiscalSign,
		Receipt: parsed, Items: attachItemsForReceipt(parsed, cat),
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Transaction.ShopID == nil || *result.Transaction.ShopID != *txRow.ShopID {
		t.Fatalf("expected shop unchanged, got %+v", result.Transaction)
	}
	if n := countRows(t, env.mgr.DB(), `SELECT COUNT(*) FROM shops WHERE user_id = $1`, env.userID); n != 1 {
		t.Fatalf("expected the original shop only, got %d", n)
	}
}
