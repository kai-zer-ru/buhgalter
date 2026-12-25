package api_cache_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/api_cache"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
)

func TestMiddlewareCachesGET(t *testing.T) {
	cache := api_cache.New()
	calls := 0
	handler := api_cache.Middleware(cache)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v2/banks", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || calls != 1 {
		t.Fatalf("first call: status=%d calls=%d", rec.Code, calls)
	}

	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/v2/banks", nil))
	if rec2.Code != http.StatusOK || calls != 1 {
		t.Fatalf("cached call: status=%d calls=%d body=%s", rec2.Code, calls, rec2.Body.String())
	}
	if rec2.Body.String() != `{"ok":true}` {
		t.Fatalf("body=%q", rec2.Body.String())
	}
}

func TestMiddlewareDoesNotInvalidateOnFailedWrite(t *testing.T) {
	cache := api_cache.New()
	calls := 0
	handler := api_cache.Middleware(cache)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"n":%d}`, calls)
	}))

	userID := "user-1"
	withUser := func(r *http.Request) *http.Request {
		ctx := context.WithValue(r.Context(), auth.AuthContextKey, auth.AuthInfo{
			User: auth.User{ID: userID},
		})
		return r.WithContext(ctx)
	}

	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/dashboard", nil)))
	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/dashboard", nil)))
	if calls != 1 {
		t.Fatalf("expected cache hit, calls=%d", calls)
	}

	postReq := withUser(httptest.NewRequest(http.MethodPost, "/api/v2/transactions", nil))
	handler.ServeHTTP(httptest.NewRecorder(), postReq)
	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/dashboard", nil)))
	if calls != 2 {
		t.Fatalf("failed write must not drop GET cache, calls=%d", calls)
	}
}

func TestMiddlewareInvalidatesUserCacheOnWrite(t *testing.T) {
	cache := api_cache.New()
	calls := 0
	handler := api_cache.Middleware(cache)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"n":%d}`, calls)
	}))

	userID := "user-1"
	withUser := func(r *http.Request) *http.Request {
		ctx := context.WithValue(r.Context(), auth.AuthContextKey, auth.AuthInfo{
			User: auth.User{ID: userID},
		})
		return r.WithContext(ctx)
	}

	getReq := withUser(httptest.NewRequest(http.MethodGet, "/api/v2/dashboard", nil))
	handler.ServeHTTP(httptest.NewRecorder(), getReq)
	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/dashboard", nil)))
	if calls != 1 {
		t.Fatalf("expected cache hit, calls=%d", calls)
	}

	postReq := withUser(httptest.NewRequest(http.MethodPost, "/api/v2/transactions", nil))
	handler.ServeHTTP(httptest.NewRecorder(), postReq)
	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/dashboard", nil)))
	if calls != 3 {
		t.Fatalf("expected cache miss after write, calls=%d", calls)
	}
}

func TestMiddlewareDoesNotInvalidateOnImportJobCreate(t *testing.T) {
	cache := api_cache.New()
	calls := 0
	handler := api_cache.Middleware(cache)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"n":%d}`, calls)
	}))

	userID := "user-1"
	withUser := func(r *http.Request) *http.Request {
		ctx := context.WithValue(r.Context(), auth.AuthContextKey, auth.AuthInfo{
			User: auth.User{ID: userID},
		})
		return r.WithContext(ctx)
	}

	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/dashboard", nil)))
	postReq := withUser(httptest.NewRequest(http.MethodPost, "/api/v2/import/jobs", nil))
	handler.ServeHTTP(httptest.NewRecorder(), postReq)
	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/dashboard", nil)))
	if calls != 2 {
		t.Fatalf("import job create should not drop GET cache, calls=%d", calls)
	}

	cache.InvalidateUser(userID)
	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/dashboard", nil)))
	if calls != 3 {
		t.Fatalf("expected miss after job-done invalidation, calls=%d", calls)
	}
}

func TestMiddlewareDoesNotInvalidateOnBackupRun(t *testing.T) {
	cache := api_cache.New()
	calls := 0
	handler := api_cache.Middleware(cache)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"n":%d}`, calls)
	}))

	userID := "user-1"
	withUser := func(r *http.Request) *http.Request {
		ctx := context.WithValue(r.Context(), auth.AuthContextKey, auth.AuthInfo{
			User: auth.User{ID: userID},
		})
		return r.WithContext(ctx)
	}

	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/admin/backups", nil)))
	postReq := withUser(httptest.NewRequest(http.MethodPost, "/api/v2/admin/backups/run", nil))
	handler.ServeHTTP(httptest.NewRecorder(), postReq)
	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/admin/backups", nil)))
	if calls != 2 {
		t.Fatalf("backup run should not drop GET cache, calls=%d", calls)
	}

	cache.InvalidateUser(userID)
	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/admin/backups", nil)))
	if calls != 3 {
		t.Fatalf("expected miss after job-done invalidation, calls=%d", calls)
	}
}

func TestMiddlewareDoesNotCacheGETStartedBeforeWrite(t *testing.T) {
	cache := api_cache.New()
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	var blockGet atomic.Bool
	blockGet.Store(true)
	handler := api_cache.Middleware(cache)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if r.Method == http.MethodGet && blockGet.CompareAndSwap(true, false) {
			close(started)
			<-release
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"n":%d}`, n)
	}))

	userID := "user-1"
	withUser := func(r *http.Request) *http.Request {
		ctx := context.WithValue(r.Context(), auth.AuthContextKey, auth.AuthInfo{
			User: auth.User{ID: userID},
		})
		return r.WithContext(ctx)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/dashboard", nil)))
	}()
	<-started
	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodPost, "/api/v2/transactions", nil)))
	close(release)
	<-done

	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/dashboard", nil)))
	if got := calls.Load(); got != 3 {
		t.Fatalf("stale GET must not refill cache after write, calls=%d", got)
	}
}

func TestCacheExpires(t *testing.T) {
	cache := api_cache.New()
	cache.SetIfEpoch("k", api_cache.Response{Status: http.StatusOK, Body: []byte("x")}, time.Millisecond, cache.Epoch())
	time.Sleep(2 * time.Millisecond)
	if _, ok := cache.Get("k"); ok {
		t.Fatal("expected expired entry")
	}
}

func TestMiddlewareInvalidatesSetupStatusOnAdminSettingsWrite(t *testing.T) {
	cache := api_cache.New()
	calls := 0
	handler := api_cache.Middleware(cache)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"n":%d}`, calls)
	}))

	userID := "user-1"
	withUser := func(r *http.Request) *http.Request {
		ctx := context.WithValue(r.Context(), auth.AuthContextKey, auth.AuthInfo{
			User: auth.User{ID: userID},
		})
		return r.WithContext(ctx)
	}

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v2/setup/status", nil))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v2/setup/status", nil))
	if calls != 1 {
		t.Fatalf("expected setup status cache hit, calls=%d", calls)
	}

	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodPut, "/api/v2/admin/settings", nil)))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v2/setup/status", nil))
	if calls != 3 {
		t.Fatalf("expected setup status cache miss after admin settings write, calls=%d", calls)
	}
}

func TestMiddlewareInvalidatesAdminUsersOnRegister(t *testing.T) {
	cache := api_cache.New()
	calls := 0
	handler := api_cache.Middleware(cache)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"n":%d}`, calls)
	}))

	userID := "admin-1"
	withUser := func(r *http.Request) *http.Request {
		ctx := context.WithValue(r.Context(), auth.AuthContextKey, auth.AuthInfo{
			User: auth.User{ID: userID},
		})
		return r.WithContext(ctx)
	}

	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/admin/users", nil)))
	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/admin/users", nil)))
	if calls != 1 {
		t.Fatalf("expected admin users cache hit, calls=%d", calls)
	}

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v2/auth/register", nil))
	handler.ServeHTTP(httptest.NewRecorder(), withUser(httptest.NewRequest(http.MethodGet, "/api/v2/admin/users", nil)))
	if calls != 3 {
		t.Fatalf("expected admin users cache miss after register, calls=%d", calls)
	}
}

func TestMiddlewareDoesNotDuplicateHeaders(t *testing.T) {
	cache := api_cache.New()
	inner := api_cache.Middleware(cache)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Handler", "1")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	// Outer middleware (CORS) sets headers before the cache layer runs.
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:5174")
		w.Header().Add("Vary", "Origin")
		inner.ServeHTTP(w, r)
	})

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v2/wallets"},
		{http.MethodPost, "/api/v2/wallets"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req = req.WithContext(context.WithValue(req.Context(), auth.AuthContextKey, auth.AuthInfo{
			User: auth.User{ID: "u1"},
		}))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		for _, h := range []string{"Access-Control-Allow-Origin", "Vary", "X-Handler", "Content-Type"} {
			if got := rec.Header().Values(h); len(got) != 1 {
				t.Fatalf("%s %s: header %s = %q, want one value", tc.method, tc.path, h, got)
			}
		}
	}
}
