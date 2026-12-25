package transaction_template

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/scope"
)

type Handler struct {
	Store *db.Handle
	Audit *audit.Logger
}

type upsertRequest struct {
	Name          string   `json:"name"`
	Type          string   `json:"type"`
	WalletID      *string  `json:"wallet_id"`
	ToWalletID    *string  `json:"to_wallet_id"`
	CategoryID    *string  `json:"category_id"`
	SubcategoryID *string  `json:"subcategory_id"`
	Amount        *int64   `json:"amount"`
	Description   *string  `json:"description"`
	ShopID        *string  `json:"shop_id"`
	Icon          *string  `json:"icon"`
	TagIDs        []string `json:"tag_ids"`
}

type reorderRequest struct {
	IDs []string `json:"ids"`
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
	if items == nil {
		items = []Template{}
	}
	app_error.WriteJSON(w, http.StatusOK, items)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req upsertRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	ownerID := info.User.ID
	if req.WalletID != nil && strings.TrimSpace(*req.WalletID) != "" {
		oid, err := scope.PrincipalForWallet(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), strings.TrimSpace(*req.WalletID))
		if err != nil {
			if errors.Is(err, scope.ErrNotFound) {
				app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
				return
			}
			app_error.WriteInternal(w, r, err)
			return
		}
		ownerID = oid
	}
	t, err := Create(r.Context(), h.Store.DB(), ownerID, inputFromReq(req))
	if WriteError(w, r, err) {
		return
	}
	t.Scope = scope.WalletScope(info.Scope, ownerID)
	_ = h.Audit.Log("transaction_template.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"template_id": t.ID})
	app_error.WriteJSON(w, http.StatusCreated, t)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	t, err := GetByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if WriteError(w, r, err) {
		return
	}
	app_error.WriteJSON(w, http.StatusOK, t)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req upsertRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	existing, err := GetByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if WriteError(w, r, err) {
		return
	}
	t, err := Update(r.Context(), h.Store.DB(), existing.OwnerUserID, id, inputFromReq(req))
	if WriteError(w, r, err) {
		return
	}
	_ = h.Audit.Log("transaction_template.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"template_id": id})
	app_error.WriteJSON(w, http.StatusOK, t)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	existing, err := GetByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if WriteError(w, r, err) {
		return
	}
	if err := Delete(r.Context(), h.Store.DB(), existing.OwnerUserID, id); err != nil {
		if WriteError(w, r, err) {
			return
		}
		app_error.WriteInternal(w, r, err)
		return
	}
	_ = h.Audit.Log("transaction_template.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"template_id": id})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Reorder(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req reorderRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	if err := Reorder(r.Context(), h.Store.DB(), info.User.ID, req.IDs); err != nil {
		if WriteError(w, r, err) {
			return
		}
		app_error.WriteInternal(w, r, err)
		return
	}
	items, err := List(r.Context(), h.Store.DB(), info.User.ID)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if items == nil {
		items = []Template{}
	}
	app_error.WriteJSON(w, http.StatusOK, items)
}

func inputFromReq(req upsertRequest) Input {
	return Input(req)
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
	case errors.Is(err, ErrLimitReached):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TEMPLATE_LIMIT")
	case errors.Is(err, ErrInvalidName):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TEMPLATE_NAME")
	case errors.Is(err, ErrInvalidType):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TEMPLATE_TYPE")
	case errors.Is(err, ErrInvalidAmount):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TEMPLATE_AMOUNT")
	case errors.Is(err, ErrInvalidWallet):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TEMPLATE_WALLET")
	case errors.Is(err, ErrInvalidCategory):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TEMPLATE_CATEGORY")
	case errors.Is(err, ErrInvalidMerchant):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TEMPLATE_MERCHANT")
	case errors.Is(err, ErrInvalidTag):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TEMPLATE_TAG")
	case errors.Is(err, ErrInvalidReorder):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TEMPLATE_REORDER")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}
