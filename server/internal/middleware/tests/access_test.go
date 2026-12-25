package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/middleware"
	"github.com/kai-zer-ru/buhgalter/internal/settings_cache"
)

func TestNormalizeHost(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"localhost:8765", "localhost"},
		{"127.0.0.1:8765", "127.0.0.1"},
		{"Buhgalter.Example.COM", "buhgalter.example.com"},
		{"[::1]:8765", "::1"},
	}
	for _, tc := range tests {
		if got := middleware.NormalizeHost(tc.in); got != tc.want {
			t.Fatalf("normalizeHost(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRequestHostIgnoresForwardedHost(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8765/api/v2/health", nil)
	r.Host = "203.0.113.10:8765"
	r.Header.Set("X-Forwarded-Host", "buhgalter.example.com")

	if got := middleware.RequestHost(r); got != "203.0.113.10" {
		t.Fatalf("host = %q, want 203.0.113.10 (X-Forwarded-Host ignored)", got)
	}
}

func TestExternalAccessDeniesSpoofedLocalHostFromRemote(t *testing.T) {
	settings_cache.Invalidate()
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })

	h := middleware.ExternalAccess(db.NewHandle(mgr), nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v2/setup/status", nil)
	req.Host = "localhost"
	req.RemoteAddr = "203.0.113.10:54321"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}

	okReq := httptest.NewRequest(http.MethodGet, "/api/v2/setup/status", nil)
	okReq.Host = "localhost"
	okReq.RemoteAddr = "127.0.0.1:54321"
	okRec := httptest.NewRecorder()
	h.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusNoContent {
		t.Fatalf("loopback status = %d, want 204", okRec.Code)
	}
}

func TestExternalAccessIgnoresSpoofedForwardedHost(t *testing.T) {
	settings_cache.Invalidate()
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })

	ext := "https://buhgalter.example.com"
	if err := sqlcdb.New(mgr.DB()).UpdateAdminSettings(context.Background(), &ext); err != nil {
		t.Fatalf("set external_url: %v", err)
	}
	settings_cache.Invalidate()

	h := middleware.ExternalAccess(db.NewHandle(mgr), nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	spoof := httptest.NewRequest(http.MethodGet, "/api/v2/setup/status", nil)
	spoof.Host = "203.0.113.10"
	spoof.Header.Set("X-Forwarded-Host", "buhgalter.example.com")
	spoof.RemoteAddr = "203.0.113.10:54321"
	spoofRec := httptest.NewRecorder()
	h.ServeHTTP(spoofRec, spoof)
	if spoofRec.Code != http.StatusForbidden {
		t.Fatalf("spoofed X-Forwarded-Host status = %d, want 403", spoofRec.Code)
	}

	okReq := httptest.NewRequest(http.MethodGet, "/api/v2/setup/status", nil)
	okReq.Host = "buhgalter.example.com"
	okReq.Header.Set("X-Forwarded-Host", "evil.example")
	okReq.RemoteAddr = "127.0.0.1:54321"
	okRec := httptest.NewRecorder()
	h.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusNoContent {
		t.Fatalf("Host match status = %d, want 204", okRec.Code)
	}
}

func TestIsAccessAllowedHostRequiresLoopbackForLocalHost(t *testing.T) {
	allowed := middleware.AllowedHostSet(nil)
	localReq := httptest.NewRequest(http.MethodGet, "http://localhost/api/v2/setup/status", nil)
	localReq.Host = "localhost:8765"
	localReq.RemoteAddr = "127.0.0.1:54321"
	if !middleware.IsAccessAllowedHost(localReq, "localhost:8765", allowed) {
		t.Fatal("expected loopback client with Host localhost to be allowed")
	}
	if !middleware.IsAccessAllowedHost(localReq, "127.0.0.1", allowed) {
		t.Fatal("expected loopback client with Host 127.0.0.1 to be allowed")
	}

	v6Req := httptest.NewRequest(http.MethodGet, "http://localhost/api/v2/setup/status", nil)
	v6Req.Host = "[::1]:8765"
	v6Req.RemoteAddr = "[::1]:54321"
	if !middleware.IsAccessAllowedHost(v6Req, "[::1]:8765", allowed) {
		t.Fatal("expected IPv6 loopback client with Host ::1 to be allowed")
	}

	remoteReq := httptest.NewRequest(http.MethodGet, "http://localhost/api/v2/setup/status", nil)
	remoteReq.Host = "localhost"
	remoteReq.RemoteAddr = "203.0.113.10:54321"
	if middleware.IsAccessAllowedHost(remoteReq, "localhost", allowed) {
		t.Fatal("expected remote client with spoofed Host localhost to be denied")
	}
	if middleware.IsAccessAllowedHost(remoteReq, "127.0.0.1", allowed) {
		t.Fatal("expected remote client with spoofed Host 127.0.0.1 to be denied")
	}
	if middleware.IsAccessAllowedHost(remoteReq, "::1", allowed) {
		t.Fatal("expected remote client with spoofed Host ::1 to be denied")
	}

	allowedLocal := middleware.AllowedHostSet([]string{"localhost"})
	if !middleware.IsAccessAllowedHost(remoteReq, "localhost", allowedLocal) {
		t.Fatal("expected remote client with Host localhost when listed in ALLOWED_HOSTS")
	}
}

func TestIsLocalHost(t *testing.T) {
	for _, host := range []string{"localhost", "localhost:8765", "127.0.0.1", "[::1]:8765"} {
		if !middleware.IsLocalHost(host) {
			t.Fatalf("expected local host for %q", host)
		}
	}
	if middleware.IsLocalHost("203.0.113.10") || middleware.IsLocalHost("buhgalter.example.com") {
		t.Fatal("expected public host to be non-local")
	}
}

func TestIsConfiguredAllowedHost(t *testing.T) {
	allowed := middleware.AllowedHostSet([]string{"203.0.113.10", "Buhgalter.Example.COM:443"})
	if !middleware.IsConfiguredAllowedHost("203.0.113.10:8765", allowed) {
		t.Fatal("expected configured host to match")
	}
	if middleware.IsConfiguredAllowedHost("8.8.8.8", allowed) {
		t.Fatal("expected unknown host to be denied")
	}
}

func TestHostnameFromExternalURL(t *testing.T) {
	host, err := middleware.HostnameFromExternalURL("https://Buhgalter.Example.COM:443/app")
	if err != nil {
		t.Fatal(err)
	}
	if host != "buhgalter.example.com" {
		t.Fatalf("host = %q", host)
	}
}
