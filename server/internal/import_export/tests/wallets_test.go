package import_export_test

import (
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/import_export"
)

func TestBuildWalletMappings(t *testing.T) {
	existing := map[string]string{
		"наличные": "id-cash",
		"яндекс":   "id-ya",
	}
	names := map[string]string{
		"наличные": "Наличные",
		"яндекс":   "Яндекс",
	}
	file := map[string]struct{}{
		"Наличные": {},
		"Яндекс":   {},
		"Кредитка": {},
	}
	mappings := import_export.BuildWalletMappings(file, existing, names, nil)
	if len(mappings) != 3 {
		t.Fatalf("want 3 mappings, got %d", len(mappings))
	}
	byName := make(map[string]import_export.WalletMappingSuggestion)
	for _, m := range mappings {
		byName[m.FileName] = m
	}
	if byName["Наличные"].Mode != "existing" || byName["Наличные"].WalletID == nil {
		t.Fatal("Наличные should map to existing")
	}
	if byName["Яндекс"].Mode != "existing" {
		t.Fatal("Яндекс should map to existing")
	}
	if byName["Кредитка"].Mode != "create" {
		t.Fatal("Кредитка should default to create")
	}
}
