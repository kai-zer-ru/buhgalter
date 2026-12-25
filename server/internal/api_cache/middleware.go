package api_cache

import (
	"bytes"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
)

const (
	RefDataTTL = 5 * time.Minute
	DataTTL    = time.Minute
)

type responseRecorder struct {
	http.ResponseWriter
	status      int
	body        bytes.Buffer
	wroteHeader bool
}

func (rr *responseRecorder) WriteHeader(status int) {
	if !rr.wroteHeader {
		rr.status = status
		rr.wroteHeader = true
	}
}

func (rr *responseRecorder) Write(b []byte) (int, error) {
	if !rr.wroteHeader {
		rr.WriteHeader(http.StatusOK)
	}
	return rr.body.Write(b)
}

func (rr *responseRecorder) flush() {
	if !rr.wroteHeader {
		rr.WriteHeader(http.StatusOK)
	}
	// rr.Header() is the wrapped writer's map (embedded ResponseWriter), so headers set by
	// outer middleware (CORS, Vary) and the handler are already there. Copying them again
	// duplicated every value, and browsers reject a doubled Access-Control-Allow-Origin.
	if rr.Header().Get("Content-Type") == "" {
		rr.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	rr.ResponseWriter.WriteHeader(rr.status)
	_, _ = rr.ResponseWriter.Write(rr.body.Bytes())
}

func writeCached(w http.ResponseWriter, item Response) {
	if item.ContentType != "" {
		w.Header().Set("Content-Type", item.ContentType)
	} else {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	w.WriteHeader(item.Status)
	_, _ = w.Write(item.Body)
}

func isWebSocketUpgrade(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}

func Middleware(cache *Cache) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// WebSocket upgrade must use the raw ResponseWriter (Hijack).
			if isWebSocketUpgrade(r) {
				next.ServeHTTP(w, r)
				return
			}

			if r.Method == http.MethodGet {
				if key, ttl, ok := cacheKey(r); ok {
					if item, hit := cache.Get(key); hit {
						writeCached(w, item)
						return
					}
					epoch := cache.Epoch()
					rec := &responseRecorder{ResponseWriter: w}
					next.ServeHTTP(rec, r)
					if rec.status == http.StatusOK && rec.body.Len() > 0 {
						cache.SetIfEpoch(key, Response{
							Status:      rec.status,
							Body:        append([]byte(nil), rec.body.Bytes()...),
							ContentType: rec.Header().Get("Content-Type"),
						}, ttl, epoch)
					}
					rec.flush()
					return
				}
			}

			rec := &responseRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)
			if isMutating(r.Method) && shouldInvalidateAfterWrite(r.URL.Path) && isSuccessStatus(rec.status) {
				invalidateForRequest(cache, r)
			}
			rec.flush()
		})
	}
}

func isSuccessStatus(status int) bool {
	return status >= http.StatusOK && status < http.StatusMultipleChoices
}

func isMutating(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// POST /import/jobs only queues work; ledger changes happen in the background job.
func shouldInvalidateAfterWrite(path string) bool {
	return path != "/api/v2/import/jobs" &&
		path != "/api/v2/admin/backups/run" &&
		path != "/api/v2/admin/backups/restore" &&
		path != "/api/v2/setup/restore"
}

func invalidateForRequest(cache *Cache, r *http.Request) {
	path := r.URL.Path
	if path == "/api/v2/auth/register" {
		cache.DeleteContaining("/api/v2/admin/users")
		return
	}
	if strings.HasPrefix(path, "/api/v2/setup") {
		cache.DeletePrefix("g:setup:")
		cache.Clear()
		return
	}
	if info, ok := auth.FromContext(r.Context()); ok {
		ids := info.Scope.MemberIDs
		if len(ids) == 0 {
			ids = []string{info.User.ID}
		}
		hints := HintsForMutation(path)
		for _, id := range ids {
			cache.InvalidateUserHints(id, hints)
		}
		if strings.HasPrefix(path, "/api/v2/admin/settings") || strings.HasPrefix(path, "/api/v2/admin/features") {
			cache.DeletePrefix("g:setup:")
			cache.Clear()
		}
	}
}

func cacheKey(r *http.Request) (string, time.Duration, bool) {
	path := r.URL.Path
	query := normalizedQuery(r.URL.Query())

	switch path {
	case "/api/v2/banks":
		return "g:banks", RefDataTTL, true
	case "/api/v2/currencies":
		return "g:currencies", RefDataTTL, true
	case "/api/v2/setup/status":
		return "g:setup:status", DataTTL, true
	}

	if strings.HasPrefix(path, "/api/v2/health") ||
		path == "/api/v2/version/check" ||
		path == "/api/v2/export" ||
		path == "/api/v2/sync/transaction-changes" ||
		path == "/api/v2/realtime" ||
		path == "/api/v2/restore/ws" ||
		strings.Contains(path, "/preview") ||
		strings.HasPrefix(path, "/api/v2/import/jobs/") ||
		strings.HasPrefix(path, "/api/v2/admin/backups/jobs/") ||
		strings.HasPrefix(path, "/api/v2/restore/jobs/") {
		return "", 0, false
	}

	info, ok := auth.FromContext(r.Context())
	if !ok {
		return "", 0, false
	}

	key := "u:" + info.User.ID + ":" + path
	if query != "" {
		key += "?" + query
	}

	ttl := DataTTL
	if strings.HasPrefix(path, "/api/v2/categories") || path == "/api/v2/debtors" ||
		path == "/api/v2/shops" || path == "/api/v2/tags" ||
		path == "/api/v2/transaction-templates" || path == "/api/v2/category-rules" {
		ttl = RefDataTTL
	}
	return key, ttl, true
}

func normalizedQuery(values url.Values) string {
	if len(values) == 0 {
		return ""
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		vals := append([]string(nil), values[key]...)
		sort.Strings(vals)
		for _, val := range vals {
			parts = append(parts, url.QueryEscape(key)+"="+url.QueryEscape(val))
		}
	}
	return strings.Join(parts, "&")
}
