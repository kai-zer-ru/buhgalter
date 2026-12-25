package import_export_test

import (
	"bytes"
	"context"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/import_export"
)

func seedImportHandle(t *testing.T) (context.Context, *db.Handle, string) {
	t.Helper()
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })
	ctx := context.Background()
	sqlDB := mgr.DB()
	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, sqlDB, "importuser", hash, "Import", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	return ctx, db.NewHandle(mgr), userID
}

func importAuthRequest(userID string, req *http.Request) *http.Request {
	user := auth.User{ID: userID, Login: "importuser", DisplayName: "Import"}
	ctx := context.WithValue(req.Context(), auth.AuthContextKey, auth.AuthInfo{User: user})
	return req.WithContext(ctx)
}

func TestHandlerExport(t *testing.T) {
	ctx, handle, userID := seedImportHandle(t)
	data := sampleCSVRows()
	_, err := import_export.Import(ctx, handle.DB(), userID, "sample.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	h := &import_export.Handler{Store: handle, Audit: audit.New(filepath.Join(t.TempDir(), "audit")), Logger: slog.Default()}
	req := importAuthRequest(userID, httptest.NewRequest(http.MethodGet, "/export", nil))
	rec := httptest.NewRecorder()
	h.Export(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("export %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Fatalf("content-type %q", ct)
	}
	body := rec.Body.Bytes()
	if !bytes.HasPrefix(body, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("expected UTF-8 BOM")
	}
	if !bytes.Contains(body, []byte("#BUHGALTER")) || !bytes.Contains(body, []byte("#SECTION")) {
		t.Fatalf("expected native sections, got %s", rec.Body.String()[:import_export.Min(180, rec.Body.Len())])
	}
}

func TestHandlerExportFormatQuery(t *testing.T) {
	ctx, handle, userID := seedImportHandle(t)
	if _, err := import_export.Import(ctx, handle.DB(), userID, "sample.csv", sampleCSVRows(), import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true,
	}); err != nil {
		t.Fatal(err)
	}
	h := &import_export.Handler{Store: handle, Audit: audit.New(filepath.Join(t.TempDir(), "audit")), Logger: slog.Default()}

	cases := []struct {
		raw    string
		native bool
	}{
		{raw: "/export?format=", native: true},
		{raw: "/export?format=%20%20", native: true},
		{raw: "/export?format=foo", native: false},
		{raw: "/export?format=CUBUX", native: false},
	}
	for _, tc := range cases {
		req := importAuthRequest(userID, httptest.NewRequest(http.MethodGet, tc.raw, nil))
		rec := httptest.NewRecorder()
		h.Export(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", tc.raw, rec.Code)
		}
		body := rec.Body.Bytes()
		hasNative := bytes.Contains(body, []byte("#BUHGALTER"))
		if hasNative != tc.native {
			t.Fatalf("%s: native=%v want %v", tc.raw, hasNative, tc.native)
		}
	}
}

func TestHandlerExportBuhgalterFormat(t *testing.T) {
	ctx, handle, userID := seedImportHandle(t)
	data := sampleCSVRows()
	if _, err := import_export.Import(ctx, handle.DB(), userID, "sample.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true,
	}); err != nil {
		t.Fatal(err)
	}

	h := &import_export.Handler{Store: handle, Audit: audit.New(filepath.Join(t.TempDir(), "audit")), Logger: slog.Default()}
	req := importAuthRequest(userID, httptest.NewRequest(http.MethodGet, "/export?format=buhgalter", nil))
	rec := httptest.NewRecorder()
	h.Export(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("export %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "#BUHGALTER") || !strings.Contains(body, "Время") || !strings.Contains(body, "Магазин") {
		t.Fatalf("expected buhgalter headers: %s", body[:import_export.Min(180, len(body))])
	}
}

func TestHandlerPreviewMultipart(t *testing.T) {
	ctx, handle, userID := seedImportHandle(t)
	_ = ctx
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("preset", "cubux")
	_ = mw.WriteField("deduplicate", "true")
	part, _ := mw.CreateFormFile("file", "sample.csv")
	_, _ = part.Write(sampleCSVRows())
	_ = mw.Close()

	h := &import_export.Handler{Store: handle, Audit: audit.New(filepath.Join(t.TempDir(), "audit")), Logger: slog.Default()}
	req := importAuthRequest(userID, httptest.NewRequest(http.MethodPost, "/import/preview", &buf))
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.Preview(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandlerImportMultipart(t *testing.T) {
	_, handle, userID := seedImportHandle(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("preset", "cubux")
	_ = mw.WriteField("deduplicate", "true")
	_ = mw.WriteField("confirm", "true")
	part, _ := mw.CreateFormFile("file", "sample.csv")
	_, _ = part.Write(sampleCSVRows())
	_ = mw.Close()

	h := &import_export.Handler{Store: handle, Audit: audit.New(filepath.Join(t.TempDir(), "audit")), Logger: slog.Default()}
	req := importAuthRequest(userID, httptest.NewRequest(http.MethodPost, "/import", &buf))
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Idempotency-Key", "handler-idem-1")
	rec := httptest.NewRecorder()
	h.Import(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandlerHeadersMultipart(t *testing.T) {
	_, handle, userID := seedImportHandle(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile("file", "sample.csv")
	_, _ = part.Write(sampleCSVRows())
	_ = mw.Close()

	h := &import_export.Handler{Store: handle, Audit: audit.New(filepath.Join(t.TempDir(), "audit")), Logger: slog.Default()}
	req := importAuthRequest(userID, httptest.NewRequest(http.MethodPost, "/import/headers", &buf))
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.Headers(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("headers %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandlerImportWithoutConfirm(t *testing.T) {
	_, handle, userID := seedImportHandle(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("preset", "cubux")
	part, _ := mw.CreateFormFile("file", "sample.csv")
	_, _ = part.Write(sampleCSVRows())
	_ = mw.Close()

	h := &import_export.Handler{Store: handle, Audit: audit.New(filepath.Join(t.TempDir(), "audit")), Logger: slog.Default()}
	req := importAuthRequest(userID, httptest.NewRequest(http.MethodPost, "/import", &buf))
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.Import(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestHandlerExportUnauthorized(t *testing.T) {
	_, handle, _ := seedImportHandle(t)
	h := &import_export.Handler{Store: handle, Audit: audit.New(t.TempDir()), Logger: slog.Default()}
	rec := httptest.NewRecorder()
	h.Export(rec, httptest.NewRequest(http.MethodGet, "/export", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", rec.Code)
	}
}
