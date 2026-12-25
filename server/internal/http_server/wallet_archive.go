package http_server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
)

type walletArchiveHandler struct {
	store *db.Handle
	audit *audit.Logger
}

func (h *walletArchiveHandler) archiveWallet(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req transferToRequest
	if !app_error.DecodeJSONOptional(w, r, &req) {
		return
	}

	updated, err := inactivateWallet(r.Context(), h.store.DB(), info.Scope, id, "archived", parseTransferToWalletID(r, req))
	if writeInactivateWalletError(w, r, err) {
		return
	}

	_ = h.audit.Log("wallet.archive", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"wallet_id": id})
	app_error.WriteJSON(w, http.StatusOK, updated)
}
