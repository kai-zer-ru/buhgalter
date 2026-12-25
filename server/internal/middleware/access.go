package middleware

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/settings_cache"
)

// ExternalAccess limits HTTP access by Host based on system_settings.external_url.
// Host localhost / 127.0.0.1 / ::1 is allowed only when the client IP is loopback.
// Otherwise: BUHGALTER_ALLOWED_HOSTS in .env; with external_url set — also the URL hostname.
// X-Forwarded-Host is ignored; reverse proxy must set Host (see docs/install/nginx.md).
func ExternalAccess(store *db.Handle, allowedHosts []string) func(http.Handler) http.Handler {
	allowed := AllowedHostSet(allowedHosts)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v2/health" && isLoopbackIP(directClientIP(r)) {
				next.ServeHTTP(w, r)
				return
			}

			ok, err := externalAccessAllowed(r.Context(), store.DB(), r, allowed)
			if err != nil {
				app_error.WriteInternal(w, r, err)
				return
			}
			if !ok {
				app_error.WriteR(w, r, http.StatusForbidden, app_error.Forbidden, "ERR_EXTERNAL_ACCESS_DENIED")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func AllowedHostSet(hosts []string) map[string]struct{} {
	allowed := make(map[string]struct{}, len(hosts))
	for _, host := range hosts {
		host = NormalizeHost(host)
		if host != "" {
			allowed[host] = struct{}{}
		}
	}
	return allowed
}

func IsConfiguredAllowedHost(host string, allowed map[string]struct{}) bool {
	_, ok := allowed[NormalizeHost(host)]
	return ok
}

func externalAccessAllowed(ctx context.Context, sqlDB *sql.DB, r *http.Request, allowed map[string]struct{}) (bool, error) {
	externalURL, err := settings_cache.ExternalURL(ctx, sqlDB)
	if err != nil {
		return false, err
	}

	configured := externalURL.Valid && strings.TrimSpace(externalURL.String) != ""
	host := RequestHost(r)

	if !configured {
		return IsAccessAllowedHost(r, host, allowed), nil
	}

	wantHost, err := HostnameFromExternalURL(externalURL.String)
	if err != nil {
		return false, err
	}
	if hostMatches(host, wantHost) || IsAccessAllowedHost(r, host, allowed) {
		return true, nil
	}
	return false, nil
}

func IsAccessAllowedHost(r *http.Request, host string, allowed map[string]struct{}) bool {
	if IsLocalHost(host) && isLoopbackIP(directClientIP(r)) {
		return true
	}
	return IsConfiguredAllowedHost(host, allowed)
}

func IsLocalHost(host string) bool {
	switch NormalizeHost(host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}

func RequestHost(r *http.Request) string {
	return NormalizeHost(r.Host)
}

func NormalizeHost(host string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	} else if i := strings.LastIndex(host, ":"); i > 0 && !strings.Contains(host, "]") {
		if strings.Count(host, ":") == 1 {
			host = host[:i]
		}
	}
	host = strings.Trim(host, "[]")
	return strings.ToLower(host)
}

func HostnameFromExternalURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	return NormalizeHost(u.Host), nil
}

func hostMatches(got, want string) bool {
	got = NormalizeHost(got)
	want = NormalizeHost(want)
	return got != "" && want != "" && got == want
}

func isLoopbackIP(ip string) bool {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	return parsed != nil && parsed.IsLoopback()
}

func directClientIP(r *http.Request) string {
	addr := strings.TrimSpace(r.RemoteAddr)
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return host
}
