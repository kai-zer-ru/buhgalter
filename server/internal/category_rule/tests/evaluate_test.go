package category_rule_test

import (
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/category"
	"github.com/kai-zer-ru/buhgalter/internal/category_rule"
)

func TestMatchTextCategoryAndSilentApply(t *testing.T) {
	ctx, handle, userID, cashID, _, catID, _ := seed(t)
	sqlDB := handle.DB()

	p1 := "кофе"
	_, err := category_rule.Create(ctx, sqlDB, userID, category_rule.Input{
		Kind:       category_rule.KindTextCategory,
		CategoryID: catID,
		Pattern:    &p1,
	})
	if err != nil {
		t.Fatal(err)
	}
	p2 := "утром"
	_, err = category_rule.Create(ctx, sqlDB, userID, category_rule.Input{
		Kind:       category_rule.KindTextCategory,
		CategoryID: catID,
		Pattern:    &p2,
	})
	if err != nil {
		t.Fatal(err)
	}

	desc := "Купил кофе утром"
	ev, err := category_rule.Evaluate(ctx, sqlDB, userID, category_rule.EvaluateInput{Description: &desc})
	if err != nil {
		t.Fatal(err)
	}
	if !ev.Ambiguous || len(ev.TextMatches) != 2 {
		t.Fatalf("expected ambiguous 2 matches, got %+v", ev)
	}

	_ = category_rule.Delete(ctx, sqlDB, userID, ev.TextMatches[1].RuleID)

	ev, err = category_rule.Evaluate(ctx, sqlDB, userID, category_rule.EvaluateInput{Description: &desc})
	if err != nil || ev.Ambiguous || len(ev.TextMatches) != 1 {
		t.Fatalf("single match: %+v err=%v", ev, err)
	}

	catPtr := (*string)(nil)
	subPtr := (*string)(nil)
	if err := category_rule.ApplySilentTextCategory(ctx, sqlDB, userID, &catPtr, &subPtr, &desc); err != nil {
		t.Fatal(err)
	}
	if catPtr == nil || *catPtr != catID {
		t.Fatalf("applied category=%v", catPtr)
	}

	_, err = category_rule.Create(ctx, sqlDB, userID, category_rule.Input{
		Kind:            category_rule.KindCategoryWallet,
		CategoryID:      catID,
		DefaultWalletID: &cashID,
	})
	if err != nil {
		t.Fatal(err)
	}
	cid := catID
	ev, err = category_rule.Evaluate(ctx, sqlDB, userID, category_rule.EvaluateInput{CategoryID: &cid})
	if err != nil || ev.WalletSuggestion == nil || ev.WalletSuggestion.WalletID != cashID {
		t.Fatalf("wallet suggestion: %+v err=%v", ev, err)
	}
}

func TestEvaluateWalletSuggestionRequiresSubcategoryWhenRuleHasOne(t *testing.T) {
	ctx, handle, userID, cashID, _, catID, subID := seed(t)
	sqlDB := handle.DB()

	_, err := category_rule.Create(ctx, sqlDB, userID, category_rule.Input{
		Kind:            category_rule.KindCategoryWallet,
		CategoryID:      catID,
		SubcategoryID:   &subID,
		DefaultWalletID: &cashID,
	})
	if err != nil {
		t.Fatal(err)
	}
	cid := catID
	ev, err := category_rule.Evaluate(ctx, sqlDB, userID, category_rule.EvaluateInput{CategoryID: &cid})
	if err != nil {
		t.Fatal(err)
	}
	if ev.WalletSuggestion != nil {
		t.Fatalf("category only should not match sub-specific rule: %+v", ev)
	}
	sid := subID
	ev, err = category_rule.Evaluate(ctx, sqlDB, userID, category_rule.EvaluateInput{CategoryID: &cid, SubcategoryID: &sid})
	if err != nil || ev.WalletSuggestion == nil || ev.WalletSuggestion.WalletID != cashID {
		t.Fatalf("with subcategory: %+v err=%v", ev, err)
	}
}

func TestApplySilentSkipsWhenCategorySet(t *testing.T) {
	ctx, handle, userID, _, _, catID, _ := seed(t)
	sqlDB := handle.DB()
	pat := "test"
	_, err := category_rule.Create(ctx, sqlDB, userID, category_rule.Input{Kind: category_rule.KindTextCategory, CategoryID: catID, Pattern: &pat})
	if err != nil {
		t.Fatal(err)
	}
	other := "other-cat"
	cats, _ := category.ListByUser(ctx, sqlDB, userID, "expense")
	if len(cats) > 1 {
		other = cats[1].ID
	}
	otherCat := other
	catPtr := &otherCat
	desc := "test payment"
	if err := category_rule.ApplySilentTextCategory(ctx, sqlDB, userID, &catPtr, nil, &desc); err != nil {
		t.Fatal(err)
	}
	if catPtr == nil || *catPtr != other {
		t.Fatalf("should not override explicit category")
	}
}
