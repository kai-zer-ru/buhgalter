package app_error_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
)

func TestWriteInternalNotesCause(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v2/admin/backups/run", nil)
	req = req.WithContext(app_error.WithErrorSlot(req.Context()))
	rec := httptest.NewRecorder()

	app_error.WriteInternal(rec, req, errors.New(`pg_dump: exec: "pg_dump": executable file not found in $PATH`))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", rec.Code)
	}
	got := app_error.RequestError(req)
	if got == nil || got.Error() != `pg_dump: exec: "pg_dump": executable file not found in $PATH` {
		t.Fatalf("cause %v", got)
	}
}

func TestRedactLogHidesDatabasePassword(t *testing.T) {
	in := `pg_dump: error: connection failed: postgres://buhgalter:s3cret@192.168.1.10:5432/buhgalter password=s3cret`
	got := app_error.RedactLog(in)
	if got != `pg_dump: error: connection failed: postgres://buhgalter:[REDACTED]@192.168.1.10:5432/buhgalter password=[REDACTED]` {
		t.Fatalf("redacted %q", got)
	}
}
