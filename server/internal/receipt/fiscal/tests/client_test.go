package fiscal_test

import (
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/receipt/fiscal"
)

func TestParseReceiptDateTime_unix(t *testing.T) {
	t.Parallel()
	raw := []byte(`1595740860`)
	dt, err := fiscal.ParseReceiptDateTime(raw, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if dt.IsZero() {
		t.Fatal("expected parsed time")
	}
}
