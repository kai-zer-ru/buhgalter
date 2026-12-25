package transaction_template_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/transaction_template"
)

func TestWriteErrorUnmapped(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/transaction-templates", nil)
	if !transaction_template.WriteError(rec, req, errors.New("unexpected")) {
		t.Fatal("expected handled error")
	}
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
