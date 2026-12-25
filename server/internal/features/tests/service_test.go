package features_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/features"
)

func testDB(t *testing.T) *db.Handle {
	t.Helper()
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })
	features.Invalidate()
	return db.NewHandle(mgr)
}

func TestSnapshotDefaultsAndOverrides(t *testing.T) {
	store := testDB(t)
	ctx := context.Background()

	snap, err := features.Snapshot(ctx, store.DB())
	if err != nil {
		t.Fatal(err)
	}
	if snap[features.Registration] {
		t.Fatalf("registration default = true, want false")
	}
	if !snap[features.Budget] {
		t.Fatalf("budget default = false, want true")
	}

	if err := features.SetOne(ctx, store.DB(), features.Budget, false); err != nil {
		t.Fatal(err)
	}
	enabled, err := features.IsEnabled(ctx, store.DB(), features.Budget)
	if err != nil {
		t.Fatal(err)
	}
	if enabled {
		t.Fatal("budget still enabled after disable")
	}
}

func TestSetManyRejectsUnknownKey(t *testing.T) {
	store := testDB(t)
	err := features.SetMany(context.Background(), store.DB(), map[string]bool{"not_a_flag": true})
	if err == nil {
		t.Fatal("expected error for unknown key")
	}
}

func TestRequireFeatureDisabled(t *testing.T) {
	store := testDB(t)
	ctx := context.Background()
	if err := features.SetOne(ctx, store.DB(), features.Budget, false); err != nil {
		t.Fatal(err)
	}

	h := features.RequireFeature(store, features.Budget)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/budgets", nil))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rr.Code)
	}
	var body app_error.Response
	if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != app_error.FeatureDisabled {
		t.Fatalf("code = %s, want %s", body.Error.Code, app_error.FeatureDisabled)
	}
}

func TestRegistrationMigratedFromDefaults(t *testing.T) {
	store := testDB(t)
	ctx := context.Background()
	if err := features.SetOne(ctx, store.DB(), features.Registration, true); err != nil {
		t.Fatal(err)
	}
	enabled, err := features.IsEnabled(ctx, store.DB(), features.Registration)
	if err != nil {
		t.Fatal(err)
	}
	if !enabled {
		t.Fatal("expected registration enabled")
	}
	if !strings.Contains(features.Registration, "reg") {
		t.Fatal("sanity")
	}
}
