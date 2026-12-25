package receipt_category_test

import (
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/receipt_category"
)

func TestAggregateDisplay_sameCategoryDifferentSubs(t *testing.T) {
	cat, sub := receipt_category.AggregateDisplay([]receipt_category.ResolvedLine{
		{CategoryName: "Еда", SubcategoryName: "Молочное"},
		{CategoryName: "Еда", SubcategoryName: "Хлеб"},
	})
	if cat != "Еда" || sub != nil {
		t.Fatalf("want category only, got %q sub=%v", cat, sub)
	}
}

func TestAggregateDisplay_multipleCategories(t *testing.T) {
	cat, sub := receipt_category.AggregateDisplay([]receipt_category.ResolvedLine{
		{CategoryName: "Еда", SubcategoryName: "Молочное"},
		{CategoryName: "Быт", SubcategoryName: ""},
	})
	if cat != "Быт, Еда" || sub != nil {
		t.Fatalf("want sorted category list, got %q sub=%v", cat, sub)
	}
}

func TestAggregateDisplay_sameCategorySameSub(t *testing.T) {
	cat, sub := receipt_category.AggregateDisplay([]receipt_category.ResolvedLine{
		{CategoryName: "Еда", SubcategoryName: "Молочное"},
		{CategoryName: "Еда", SubcategoryName: "Молочное"},
	})
	if cat != "Еда" || sub == nil || *sub != "Молочное" {
		t.Fatalf("want category+sub, got %q sub=%v", cat, sub)
	}
}
