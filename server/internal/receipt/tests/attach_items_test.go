package receipt_test

import (
	"github.com/kai-zer-ru/buhgalter/internal/receipt"
	"github.com/kai-zer-ru/buhgalter/internal/receipt/fiscal"
)

func attachItemsForReceipt(parsed fiscal.ParsedReceipt, categoryID string) []receipt.ImportItemInput {
	items := make([]receipt.ImportItemInput, len(parsed.Items))
	for i := range parsed.Items {
		cat := categoryID
		items[i] = receipt.ImportItemInput{Index: i, CategoryID: &cat, Include: true}
	}
	return items
}
