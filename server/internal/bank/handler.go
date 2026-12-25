package bank

import (
	"net/http"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/db"
)

type Handler struct {
	Store *db.Handle
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	banks, err := ListAll(r.Context(), h.Store.DB())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if banks == nil {
		banks = []Bank{}
	}
	app_error.WriteJSON(w, http.StatusOK, banks)
}
