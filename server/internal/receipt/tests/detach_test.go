package receipt_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/receipt"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
)

func TestDetach_clearsReceiptLink(t *testing.T) {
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
	attached, err := receipt.Attach(ctx, env.mgr.DB(), env.userID, receipt.AttachInput{
		TransactionID: txRow.ID, FiscalDriveNumber: parsed.FiscalDriveNumber,
		FiscalDocumentNumber: parsed.FiscalDocumentNumber, FiscalSign: parsed.FiscalSign,
		Receipt: parsed, Items: attachItemsForReceipt(parsed, cat),
	})
	if err != nil {
		t.Fatal(err)
	}
	if attached.Transaction.ReceiptImportID == nil {
		t.Fatal("expected attach")
	}

	result, err := receipt.Detach(ctx, env.mgr.DB(), env.userID, txRow.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Transaction.ReceiptImportID != nil && *result.Transaction.ReceiptImportID != "" {
		t.Fatalf("expected cleared receipt_import_id, got %v", result.Transaction.ReceiptImportID)
	}
	if result.Transaction.ShopID == nil || attached.Transaction.ShopID == nil ||
		*result.Transaction.ShopID != *attached.Transaction.ShopID {
		t.Fatalf("detach cleared shop: attached %v detached %v", attached.Transaction.ShopID, result.Transaction.ShopID)
	}
	if result.Transaction.StoreID == nil || attached.Transaction.StoreID == nil ||
		*result.Transaction.StoreID != *attached.Transaction.StoreID {
		t.Fatalf("detach cleared store: attached %v detached %v", attached.Transaction.StoreID, result.Transaction.StoreID)
	}

	_, err = receipt.Detach(ctx, env.mgr.DB(), env.userID, txRow.ID)
	if !errors.Is(err, receipt.ErrNotAttached) {
		t.Fatalf("expected ErrNotAttached, got %v", err)
	}
}
