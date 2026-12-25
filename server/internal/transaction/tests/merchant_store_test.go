package transaction_test

import (
	"context"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/store"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
)

func TestCreate_merchantDoesNotCreateStore(t *testing.T) {
	handle, env := seedEnvFull(t)
	database := handle.DB()
	ctx := context.Background()
	name := "Пятёрочка"
	tx, err := transaction.Create(ctx, database, env.userID, transaction.CreateInput{
		WalletID:        env.walletID,
		Type:            "expense",
		Amount:          2500,
		CategoryID:      &env.expenseID,
		ShopName:        &name,
		TransactionDate: time.Now().UTC().Add(-time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if tx.ShopID == nil || tx.StoreID != nil {
		t.Fatalf("expected shop without store, got shop %v store %v", tx.ShopID, tx.StoreID)
	}
	stores, err := store.ListByScope(ctx, database, auth.Scope{UserID: env.userID}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(stores) != 0 {
		t.Fatalf("saving an expense created a store: %+v", stores)
	}
}
