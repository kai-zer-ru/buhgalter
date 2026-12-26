package transaction_template_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/category"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/shop"
	"github.com/kai-zer-ru/buhgalter/internal/tag"
	"github.com/kai-zer-ru/buhgalter/internal/transaction_template"
)

func seed(t *testing.T) (context.Context, *db.Handle, string, string, string, string) {
	t.Helper()
	mgr := db.OpenTestManager(t)
	ctx := context.Background()
	sqlDB := mgr.DB()

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, sqlDB, "tpluser", hash, "Tpl", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}

	acc1 := "acc-1"
	acc2 := "acc-2"
	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Наличные', 'cash', 0, 'active', utc_now_text(), utc_now_text()),
		       ($3, $4, 'Карта', 'bank', 0, 'active', utc_now_text(), utc_now_text())`,
		acc1, userID, acc2, userID)
	if err != nil {
		t.Fatal(err)
	}

	cats, err := category.ListByUser(ctx, sqlDB, userID, "expense")
	if err != nil || len(cats) == 0 {
		t.Fatalf("expense cats: %v", err)
	}
	return ctx, db.NewHandle(mgr), userID, acc1, acc2, cats[0].ID
}

func TestTemplateExpenseCRUDAndReorder(t *testing.T) {
	ctx, handle, userID, acc1, _, catID := seed(t)
	sqlDB := handle.DB()

	amount := int64(25000)
	desc := "обед"
	a, err := transaction_template.Create(ctx, sqlDB, userID, transaction_template.Input{
		Name:        "Обед",
		Type:        "expense",
		WalletID:    &acc1,
		CategoryID:  &catID,
		Amount:      &amount,
		Description: &desc,
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "Обед" || a.Amount == nil || *a.Amount != amount {
		t.Fatalf("created=%+v", a)
	}

	b, err := transaction_template.Create(ctx, sqlDB, userID, transaction_template.Input{
		Name:       "Бензин",
		Type:       "expense",
		WalletID:   &acc1,
		CategoryID: &catID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if b.Amount != nil {
		t.Fatalf("expected null amount, got %v", *b.Amount)
	}

	list, err := transaction_template.List(ctx, sqlDB, userID)
	if err != nil || len(list) != 2 {
		t.Fatalf("list=%v err=%v", list, err)
	}
	if list[0].ID != a.ID || list[1].ID != b.ID {
		t.Fatalf("order by create: %+v", list)
	}

	if err := transaction_template.Reorder(ctx, sqlDB, userID, []string{b.ID, a.ID}); err != nil {
		t.Fatal(err)
	}
	list, _ = transaction_template.List(ctx, sqlDB, userID)
	if list[0].ID != b.ID || list[1].ID != a.ID {
		t.Fatalf("after reorder: %+v", list)
	}

	updated, err := transaction_template.Update(ctx, sqlDB, userID, a.ID, transaction_template.Input{
		Name:       "Обед офис",
		Type:       "expense",
		WalletID:   &acc1,
		CategoryID: &catID,
		Amount:     &amount,
	})
	if err != nil || updated.Name != "Обед офис" {
		t.Fatalf("update=%+v err=%v", updated, err)
	}

	if err := transaction_template.Delete(ctx, sqlDB, userID, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := transaction_template.Get(ctx, sqlDB, userID, a.ID); !errors.Is(err, transaction_template.ErrNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

func TestTemplateTransferAndTags(t *testing.T) {
	ctx, handle, userID, acc1, acc2, _ := seed(t)
	sqlDB := handle.DB()

	_, err := transaction_template.Create(ctx, sqlDB, userID, transaction_template.Input{
		Name:     "Bad",
		Type:     "transfer",
		WalletID: &acc1,
	})
	if !errors.Is(err, transaction_template.ErrInvalidWallet) {
		t.Fatalf("want invalid wallet, got %v", err)
	}

	tg, err := tag.Create(ctx, sqlDB, userID, "еда")
	if err != nil {
		t.Fatal(err)
	}
	m, err := shop.Create(ctx, sqlDB, userID, "Столовая", "default")
	if err != nil {
		t.Fatal(err)
	}

	amount := int64(100000)
	tpl, err := transaction_template.Create(ctx, sqlDB, userID, transaction_template.Input{
		Name:       "Маме",
		Type:       "transfer",
		WalletID:   &acc1,
		ToWalletID: &acc2,
		Amount:     &amount,
	})
	if err != nil {
		t.Fatal(err)
	}
	if tpl.ToWalletID == nil || *tpl.ToWalletID != acc2 {
		t.Fatalf("transfer=%+v", tpl)
	}

	cats, _ := category.ListByUser(ctx, sqlDB, userID, "expense")
	catID := cats[0].ID
	withTags, err := transaction_template.Create(ctx, sqlDB, userID, transaction_template.Input{
		Name:       "Столовая",
		Type:       "expense",
		WalletID:   &acc1,
		CategoryID: &catID,
		ShopID:     &m.ID,
		TagIDs:     []string{tg.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(withTags.Tags) != 1 || withTags.Tags[0].ID != tg.ID {
		t.Fatalf("tags=%+v", withTags.Tags)
	}
	if withTags.ShopID == nil || *withTags.ShopID != m.ID {
		t.Fatalf("shop=%+v", withTags)
	}
}

func TestListByScopeTwoOwnerIDs(t *testing.T) {
	ctx, handle, userID, acc1, _, catID := seed(t)
	sqlDB := handle.DB()

	amount := int64(1500)
	created, err := transaction_template.Create(ctx, sqlDB, userID, transaction_template.Input{
		Name:       "Два владельца",
		Type:       "expense",
		WalletID:   &acc1,
		CategoryID: &catID,
		Amount:     &amount,
	})
	if err != nil {
		t.Fatal(err)
	}

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	principalID, err := auth.CreateUser(ctx, sqlDB, "tplprincipal", hash, "Principal", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}

	list, err := transaction_template.ListByScope(ctx, sqlDB, auth.Scope{
		UserID:      userID,
		FamilyID:    "hh-tpl",
		PrincipalID: principalID,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("list=%+v", list)
	}
}

func TestTemplateRejectsSystemCategory(t *testing.T) {
	ctx, handle, userID, acc1, _, _ := seed(t)
	sqlDB := handle.DB()
	cats, err := category.ListByUser(ctx, sqlDB, userID, "expense")
	if err != nil {
		t.Fatal(err)
	}
	var systemID string
	for _, c := range cats {
		if c.IsSystem {
			systemID = c.ID
			break
		}
	}
	if systemID == "" {
		t.Skip("no system expense category")
	}
	_, err = transaction_template.Create(ctx, sqlDB, userID, transaction_template.Input{
		Name:       "Sys",
		Type:       "expense",
		WalletID:   &acc1,
		CategoryID: &systemID,
	})
	if !errors.Is(err, transaction_template.ErrInvalidCategory) {
		t.Fatalf("want invalid category, got %v", err)
	}
}
