package auth

import (
	"net/http"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
)

func isAuthFailure(err error) bool {
	if err == nil {
		return false
	}
	switch err.Error() {
	case "session not found", "session expired", "empty token", "user not found", "api token not found", "api token expired":
		return true
	default:
		return false
	}
}

func writeUserLoadError(w http.ResponseWriter, r *http.Request, err error) {
	if isAuthFailure(err) {
		app_error.WriteR(w, r, http.StatusUnauthorized, app_error.Unauthorized, "ERR_USER_NOT_FOUND")
		return
	}
	app_error.WriteUnavailable(w, r, err)
}
