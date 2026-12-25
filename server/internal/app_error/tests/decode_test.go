package app_error_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
)

func TestDecodeJSON(t *testing.T) {
	var dst struct {
		Name string `json:"name"`
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{"name":"cash"}`))
	if !app_error.DecodeJSON(rec, req, &dst) {
		t.Fatal("decode")
	}
	if dst.Name != "cash" {
		t.Fatalf("name %q", dst.Name)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{`))
	if app_error.DecodeJSON(rec, req, &dst) {
		t.Fatal("expected invalid json")
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rec.Code)
	}
	var body app_error.Response
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != app_error.ValidationError {
		t.Fatalf("code %q", body.Error.Code)
	}
}

func TestDecodeJSONOptionalEmptyBody(t *testing.T) {
	var dst struct {
		Name string `json:"name"`
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	if !app_error.DecodeJSONOptional(rec, req, &dst) {
		t.Fatal("empty body")
	}
	if dst.Name != "" {
		t.Fatalf("name %q", dst.Name)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{"name":"bank"}`))
	if !app_error.DecodeJSONOptional(rec, req, &dst) {
		t.Fatal("decode")
	}
	if dst.Name != "bank" {
		t.Fatalf("name %q", dst.Name)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`nope`))
	if app_error.DecodeJSONOptional(rec, req, &dst) {
		t.Fatal("expected invalid json")
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestWriteJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	app_error.WriteJSON(rec, http.StatusCreated, map[string]string{"ok": "1"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("content-type %q", ct)
	}
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["ok"] != "1" {
		t.Fatalf("body %+v", body)
	}
}
