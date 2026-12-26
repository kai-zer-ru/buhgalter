package category_rule_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/category"
	"github.com/kai-zer-ru/buhgalter/internal/category_rule"
	"github.com/kai-zer-ru/buhgalter/internal/db"
)

func seed(t *testing.T) (context.Context, *db.Handle, string, string, string, string, string) {
	t.Helper()
	mgr := db.OpenTestManager(t)
	ctx := context.Background()
	sqlDB := mgr.DB()

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, sqlDB, "rulesuser", hash, "Rules", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}

	cashID := "acc-cash"
	cardID := "acc-card"
	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Наличные', 'cash', 0, 'active', utc_now_text(), utc_now_text()),
		       ($3, $4, 'Карта', 'bank', 0, 'active', utc_now_text(), utc_now_text())`,
		cashID, userID, cardID, userID)
	if err != nil {
		t.Fatal(err)
	}

	cats, err := category.ListByUser(ctx, sqlDB, userID, "expense")
	if err != nil || len(cats) == 0 {
		t.Fatalf("expense cats: %v", err)
	}
	catID := cats[0].ID
	sub, err := category.CreateSubcategory(ctx, sqlDB, userID, catID, "Автобус", "")
	if err != nil {
		t.Fatal(err)
	}
	return ctx, db.NewHandle(mgr), userID, cashID, cardID, catID, sub.ID
}

func TestCategoryWalletCRUDReorderAndMatch(t *testing.T) {
	ctx, handle, userID, cashID, cardID, catID, subID := seed(t)
	sqlDB := handle.DB()

	rule, err := category_rule.Create(ctx, sqlDB, userID, category_rule.Input{
		Kind:            category_rule.KindCategoryWallet,
		CategoryID:      catID,
		SubcategoryID:   &subID,
		DefaultWalletID: &cashID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rule.Kind != category_rule.KindCategoryWallet || rule.DefaultWalletID == nil || *rule.DefaultWalletID != cashID {
		t.Fatalf("created=%+v", rule)
	}

	got, err := category_rule.Get(ctx, sqlDB, userID, rule.ID)
	if err != nil || got.ID != rule.ID {
		t.Fatalf("get: %v %+v", err, got)
	}

	broad, err := category_rule.Create(ctx, sqlDB, userID, category_rule.Input{
		Kind:            category_rule.KindCategoryWallet,
		CategoryID:      catID,
		DefaultWalletID: &cardID,
	})
	if err != nil {
		t.Fatal(err)
	}

	list, err := category_rule.List(ctx, sqlDB, userID)
	if err != nil || len(list) != 2 {
		t.Fatalf("list=%v err=%v", list, err)
	}

	if err := category_rule.Reorder(ctx, sqlDB, userID, []string{broad.ID, rule.ID}); err != nil {
		t.Fatal(err)
	}
	list, _ = category_rule.List(ctx, sqlDB, userID)
	if list[0].ID != broad.ID {
		t.Fatalf("order: %+v", list)
	}

	acc, err := category_rule.SuggestDefaultWallet(ctx, sqlDB, userID, catID, &subID)
	if err != nil || acc == nil || *acc != cardID {
		t.Fatalf("specific sub should lose to broad rule first: acc=%v err=%v", acc, err)
	}

	acc, err = category_rule.SuggestDefaultWallet(ctx, sqlDB, userID, catID, nil)
	if err != nil || acc == nil || *acc != cardID {
		t.Fatalf("nil sub: acc=%v err=%v", acc, err)
	}

	if err := category_rule.Reorder(ctx, sqlDB, userID, []string{rule.ID, broad.ID}); err != nil {
		t.Fatal(err)
	}
	acc, _ = category_rule.SuggestDefaultWallet(ctx, sqlDB, userID, catID, &subID)
	if acc == nil || *acc != cashID {
		t.Fatalf("after reorder specific wins: %v", acc)
	}

	updated, err := category_rule.Update(ctx, sqlDB, userID, rule.ID, category_rule.Input{
		Kind:            category_rule.KindCategoryWallet,
		CategoryID:      catID,
		SubcategoryID:   &subID,
		DefaultWalletID: &cardID,
	})
	if err != nil || updated.DefaultWalletID == nil || *updated.DefaultWalletID != cardID {
		t.Fatalf("update: %+v err=%v", updated, err)
	}

	if err := category_rule.Delete(ctx, sqlDB, userID, rule.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := category_rule.Get(ctx, sqlDB, userID, rule.ID); !errors.Is(err, category_rule.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestTextCategoryRejectsSystemCategory(t *testing.T) {
	ctx, handle, userID, _, _, catID, _ := seed(t)
	sqlDB := handle.DB()

	var systemID string
	err := sqlDB.QueryRowContext(ctx, `
		SELECT id FROM categories WHERE user_id = $1 AND is_system = TRUE LIMIT 1`, userID).Scan(&systemID)
	if err != nil {
		t.Fatal(err)
	}

	pat := "кофе"
	_, err = category_rule.Create(ctx, sqlDB, userID, category_rule.Input{
		Kind:       category_rule.KindTextCategory,
		CategoryID: systemID,
		Pattern:    &pat,
	})
	if !errors.Is(err, category_rule.ErrSystemCategory) {
		t.Fatalf("expected system err, got %v", err)
	}

	_, err = category_rule.Create(ctx, sqlDB, userID, category_rule.Input{
		Kind:       category_rule.KindTextCategory,
		CategoryID: catID,
		Pattern:    &pat,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCategoryWalletValidation(t *testing.T) {
	ctx, handle, userID, cashID, _, catID, _ := seed(t)
	sqlDB := handle.DB()

	_, err := category_rule.Create(ctx, sqlDB, userID, category_rule.Input{
		Kind:       category_rule.KindCategoryWallet,
		CategoryID: catID,
	})
	if !errors.Is(err, category_rule.ErrInvalidWallet) {
		t.Fatalf("expected wallet err, got %v", err)
	}

	pat := "x"
	_, err = category_rule.Create(ctx, sqlDB, userID, category_rule.Input{
		Kind:            category_rule.KindCategoryWallet,
		CategoryID:      catID,
		DefaultWalletID: &cashID,
		Pattern:         &pat,
	})
	if !errors.Is(err, category_rule.ErrInvalidPattern) {
		t.Fatalf("expected pattern err, got %v", err)
	}
}
