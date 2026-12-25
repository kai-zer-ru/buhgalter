package category_rule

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
	Kind            string  `json:"kind"`
	Pattern         *string `json:"pattern"`
	CategoryID      string  `json:"category_id"`
	SubcategoryID   *string `json:"subcategory_id"`
	DefaultWalletID *string `json:"default_wallet_id"`
	Scope           string  `json:"scope"`
}

type orderRequest struct {
	IDs []string `json:"ids"`
}

type evaluateRequest struct {
	Description   *string `json:"description"`
	CategoryID    *string `json:"category_id"`
	SubcategoryID *string `json:"subcategory_id"`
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
		items = []Rule{}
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
	ownerID, err := scope.PrincipalForCreate(info.Scope, req.Scope)
	if scope.WriteCreateError(w, r, err) {
		return
	}
	rule, err := Create(r.Context(), h.Store.DB(), ownerID, inputFromReq(req))
	if WriteError(w, r, err) {
		return
	}
	rule.Scope = scope.WalletScope(info.Scope, ownerID)
	_ = h.Audit.Log("category_rule.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"rule_id": rule.ID})
	app_error.WriteJSON(w, http.StatusCreated, rule)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	rule, err := GetByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if WriteError(w, r, err) {
		return
	}
	app_error.WriteJSON(w, http.StatusOK, rule)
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
	rule, err := Update(r.Context(), h.Store.DB(), existing.OwnerUserID, id, inputFromReq(req))
	if WriteError(w, r, err) {
		return
	}
	_ = h.Audit.Log("category_rule.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"rule_id": id})
	app_error.WriteJSON(w, http.StatusOK, rule)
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
	_ = h.Audit.Log("category_rule.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"rule_id": id})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Evaluate(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req evaluateRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	result, err := EvaluateOwned(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), EvaluateInput(req))
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if result.TextMatches == nil {
		result.TextMatches = []TextMatchRef{}
	}
	app_error.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) Reorder(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req orderRequest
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
		items = []Rule{}
	}
	app_error.WriteJSON(w, http.StatusOK, items)
}

func inputFromReq(req upsertRequest) Input {
	return Input{
		Kind:            req.Kind,
		Pattern:         req.Pattern,
		CategoryID:      req.CategoryID,
		SubcategoryID:   req.SubcategoryID,
		DefaultWalletID: req.DefaultWalletID,
	}
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
	case errors.Is(err, ErrLimitReached):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_RULE_LIMIT")
	case errors.Is(err, ErrInvalidKind):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_RULE_KIND")
	case errors.Is(err, ErrInvalidPattern):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_RULE_PATTERN")
	case errors.Is(err, ErrInvalidCategory):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_RULE_CATEGORY")
	case errors.Is(err, ErrInvalidSubcategory):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_RULE_SUBCATEGORY")
	case errors.Is(err, ErrInvalidWallet):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_RULE_WALLET")
	case errors.Is(err, ErrInvalidOrder):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_RULE_ORDER")
	case errors.Is(err, ErrSystemCategory):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_RULE_SYSTEM_CATEGORY")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}
