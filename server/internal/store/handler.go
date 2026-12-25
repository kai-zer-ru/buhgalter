package store

import (
	"net/http"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
)

type Handler struct {
	Store *db.Handle
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	items, err := ListByScope(r.Context(), h.Store.DB(), info.Scope, r.URL.Query().Get("scope"))
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, items)
}
