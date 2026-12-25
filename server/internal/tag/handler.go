package tag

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

type nameRequest struct {
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	items, err := ListByScope(r.Context(), h.Store.DB(), info.Scope, r.URL.Query().Get("scope"), r.URL.Query().Get("q"))
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if items == nil {
		items = []Tag{}
	}
	app_error.WriteJSON(w, http.StatusOK, items)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req nameRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	ownerID, err := scope.PrincipalForCreate(info.Scope, req.Scope)
	if scope.WriteCreateError(w, r, err) {
		return
	}
	t, err := Create(r.Context(), h.Store.DB(), ownerID, req.Name)
	if WriteError(w, r, err) {
		return
	}
	t.Scope = scope.WalletScope(info.Scope, ownerID)
	_ = h.Audit.Log("tag.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"tag_id": t.ID})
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
	var req nameRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	existing, err := GetByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if WriteError(w, r, err) {
		return
	}
	t, err := Update(r.Context(), h.Store.DB(), existing.OwnerUserID, id, req.Name)
	if WriteError(w, r, err) {
		return
	}
	_ = h.Audit.Log("tag.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"tag_id": id})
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
	_ = h.Audit.Log("tag.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"tag_id": id})
	w.WriteHeader(http.StatusNoContent)
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
	case errors.Is(err, ErrNameTaken):
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_TAG_NAME")
	case errors.Is(err, ErrInvalidName):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TAG_NAME_REQUIRED")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}
