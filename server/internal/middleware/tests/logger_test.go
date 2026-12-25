package middleware_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/middleware"
)

func TestLoggerIncludesInternalCause(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	handler := middleware.RequestID(middleware.RequestIDToContext(middleware.Logger(logger, false)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app_error.WriteInternal(w, r, errors.New(`pg_dump: exec: "pg_dump": executable file not found in $PATH`))
	}))))

	req := httptest.NewRequest(http.MethodPost, "/api/v2/admin/backups/run", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", rec.Code)
	}
	var line map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &line); err != nil {
		t.Fatalf("log json: %v (%s)", err, buf.String())
	}
	if line["status"] != float64(http.StatusInternalServerError) {
		t.Fatalf("logged status %#v", line["status"])
	}
	errText, _ := line["err"].(string)
	if !strings.Contains(errText, "pg_dump") {
		t.Fatalf("logged err %q", errText)
	}
}

func TestLoggerRedactsDatabasePassword(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	handler := middleware.RequestID(middleware.RequestIDToContext(middleware.Logger(logger, false)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app_error.WriteInternal(w, r, errors.New("connect postgres://buhgalter:s3cret@127.0.0.1:5432/buhgalter"))
	}))))

	req := httptest.NewRequest(http.MethodGet, "/api/v2/health", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if strings.Contains(buf.String(), "s3cret") {
		t.Fatalf("password leaked in log: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "[REDACTED]") {
		t.Fatalf("expected redacted password in log: %s", buf.String())
	}
}
