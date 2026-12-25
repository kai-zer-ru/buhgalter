package http_server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
)

type walletDeleteHandler struct {
	store *db.Handle
	audit *audit.Logger
}

func (h *walletDeleteHandler) deleteWallet(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req transferToRequest
	if !app_error.DecodeJSONOptional(w, r, &req) {
		return
	}

	_, err := inactivateWallet(r.Context(), h.store.DB(), info.Scope, id, "deleted", parseTransferToWalletID(r, req))
	if writeInactivateWalletError(w, r, err) {
		return
	}

	_ = h.audit.Log("wallet.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"wallet_id": id})
	w.WriteHeader(http.StatusNoContent)
}
