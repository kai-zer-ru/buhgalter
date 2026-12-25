package shop

import (
	"errors"
	"net/http"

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
	Name    string    `json:"name"`
	Icon    string    `json:"icon"`
	Aliases *[]string `json:"aliases"`
	Scope   string    `json:"scope"`
}

type mergeRequest struct {
	SourceIDs []string `json:"source_ids"`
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
		items = []Shop{}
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
	var aliases []string
	if req.Aliases != nil {
		aliases = *req.Aliases
	}
	ownerID, err := scope.PrincipalForCreate(info.Scope, req.Scope)
	if scope.WriteCreateError(w, r, err) {
		return
	}
	m, err := CreateWithAliases(r.Context(), h.Store.DB(), ownerID, req.Name, req.Icon, aliases)
	if WriteError(w, r, err) {
		return
	}
	m.Scope = scope.WalletScope(info.Scope, ownerID)
	_ = h.Audit.Log("shop.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"shop_id": m.ID})
	app_error.WriteJSON(w, http.StatusCreated, m)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	m, err := GetByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if WriteError(w, r, err) {
		return
	}
	app_error.WriteJSON(w, http.StatusOK, m)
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
	m, err := Update(r.Context(), h.Store.DB(), existing.OwnerUserID, id, req.Name, req.Icon, req.Aliases)
	if WriteError(w, r, err) {
		return
	}
	_ = h.Audit.Log("shop.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"shop_id": id})
	app_error.WriteJSON(w, http.StatusOK, m)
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
	_ = h.Audit.Log("shop.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"shop_id": id})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Merge(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req mergeRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	existing, err := GetByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if WriteError(w, r, err) {
		return
	}
	m, err := Merge(r.Context(), h.Store.DB(), existing.OwnerUserID, id, req.SourceIDs)
	if WriteError(w, r, err) {
		return
	}
	_ = h.Audit.Log("shop.merge", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{
		"shop_id": id, "source_ids": req.SourceIDs,
	})
	app_error.WriteJSON(w, http.StatusOK, m)
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
	case errors.Is(err, ErrNameTaken):
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_MERCHANT_NAME")
	case errors.Is(err, ErrInvalidName):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_MERCHANT_NAME_REQUIRED")
	case errors.Is(err, ErrInvalidMerge):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_MERCHANT_MERGE")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}
