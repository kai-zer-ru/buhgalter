package scope

import (
	"errors"
	"net/http"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
)

func WriteCreateError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNoFamily):
		app_error.WriteR(w, r, http.StatusConflict, "ERR_FAMILY_NOT_MEMBER")
	case errors.Is(err, ErrInvalidScope):
		app_error.WriteR(w, r, http.StatusBadRequest, "ERR_SCOPE_MISMATCH")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}
