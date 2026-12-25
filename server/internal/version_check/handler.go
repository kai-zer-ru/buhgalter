package version_check

import (
	"net/http"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
)

type Handler struct {
	Checker *Checker
}

func (h *Handler) Check(w http.ResponseWriter, r *http.Request) {
	result := h.Checker.Check(r.Context())
	app_error.WriteJSON(w, http.StatusOK, result)
}
