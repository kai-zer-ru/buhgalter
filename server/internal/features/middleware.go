package features

import (
	"net/http"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/db"
)

// Disabled modules respond with 404 FEATURE_DISABLED.
func RequireFeature(store *db.Handle, key string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			enabled, err := IsEnabled(r.Context(), store.DB(), key)
			if err != nil {
				app_error.WriteInternal(w, r, err)
				return
			}
			if !enabled {
				app_error.WriteR(w, r, http.StatusNotFound, app_error.FeatureDisabled)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
