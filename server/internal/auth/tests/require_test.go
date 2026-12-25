package auth_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
)

func TestRequireUnauthorized(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	info, ok := auth.Require(rec, req)
	if ok {
		t.Fatal("expected missing auth")
	}
	if info.User.ID != "" {
		t.Fatalf("info %+v", info)
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", rec.Code)
	}
	var body app_error.Response
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != app_error.Unauthorized {
		t.Fatalf("code %q", body.Error.Code)
	}
}

func TestRequireOK(t *testing.T) {
	want := auth.AuthInfo{User: auth.User{ID: "u1", Login: "max"}}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.AuthContextKey, want))
	rec := httptest.NewRecorder()
	got, ok := auth.Require(rec, req)
	if !ok {
		t.Fatal("expected auth")
	}
	if got.User.ID != want.User.ID || got.User.Login != want.User.Login {
		t.Fatalf("got %+v", got)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}
