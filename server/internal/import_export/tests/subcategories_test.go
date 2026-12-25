package import_export_test

import (
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/import_export"
)

func TestCollectFileSubcategories(t *testing.T) {
	rows := []import_export.MappedRow{
		{CubuxType: "Расходы", Category: "Food", Subcategory: "Lunch"},
		{CubuxType: "Доходы", Category: "Salary", Subcategory: "Bonus"},
	}
	subs := import_export.CollectFileSubcategories(rows)
	if len(subs) != 2 {
		t.Fatalf("subs %d", len(subs))
	}
}

func TestSubcategoryMapLookupKey(t *testing.T) {
	key := import_export.SubcategoryMapLookupKey(" Food ", "expense", " Lunch ")
	if key == "" {
		t.Fatal("expected key")
	}
}
