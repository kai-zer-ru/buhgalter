package category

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

type createCategoryRequest struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Icon      string `json:"icon"`
	SortOrder int    `json:"sort_order"`
	Scope     string `json:"scope"`
}

type updateCategoryRequest struct {
	Name      string `json:"name"`
	Icon      string `json:"icon"`
	SortOrder *int   `json:"sort_order"`
}

type subcategoryRequest struct {
	Name string `json:"name"`
	Icon string `json:"icon"`
}

type reorderCategoriesRequest struct {
	Type string   `json:"type"`
	IDs  []string `json:"ids"`
}

type reorderSubcategoriesRequest struct {
	IDs []string `json:"ids"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	catType := r.URL.Query().Get("type")
	cats, err := ListByScope(r.Context(), h.Store.DB(), info.Scope, r.URL.Query().Get("scope"), catType)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if cats == nil {
		cats = []Category{}
	}
	app_error.WriteJSON(w, http.StatusOK, cats)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req createCategoryRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	ownerID, err := scope.PrincipalForCreate(info.Scope, req.Scope)
	if writeScopeCreateError(w, r, err) {
		return
	}
	cat, err := Create(r.Context(), h.Store.DB(), ownerID, req.Name, req.Type, req.Icon, req.SortOrder)
	if writeCategoryError(w, r, err) {
		return
	}
	cat.Scope = scope.WalletScope(info.Scope, ownerID)
	_ = h.Audit.Log("category.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"category_id": cat.ID})
	app_error.WriteJSON(w, http.StatusCreated, cat)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req updateCategoryRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	cat, err := UpdateByScope(r.Context(), h.Store.DB(), info.Scope, id, req.Name, req.Icon, req.SortOrder)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if errors.Is(err, ErrSystemCategory) {
		app_error.WriteR(w, r, http.StatusForbidden, app_error.Forbidden, "ERR_CATEGORY_SYSTEM_READONLY")
		return
	}
	if writeCategoryError(w, r, err) {
		return
	}
	_ = h.Audit.Log("category.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"category_id": id})
	app_error.WriteJSON(w, http.StatusOK, cat)
}

func (h *Handler) Reorder(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req reorderCategoriesRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	if err := ReorderByScope(r.Context(), h.Store.DB(), info.Scope, req.Type, req.IDs); err != nil {
		if errors.Is(err, ErrInvalidReorder) {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_REORDER")
			return
		}
		app_error.WriteInternal(w, r, err)
		return
	}
	cats, err := ListByScope(r.Context(), h.Store.DB(), info.Scope, "", req.Type)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if cats == nil {
		cats = []Category{}
	}
	_ = h.Audit.Log("category.reorder", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"type": req.Type})
	app_error.WriteJSON(w, http.StatusOK, cats)
}

func (h *Handler) SetPrimary(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	cat, err := SetPrimaryByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	_ = h.Audit.Log("category.set_primary", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"category_id": id})
	app_error.WriteJSON(w, http.StatusOK, cat)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	err := DeleteByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if errors.Is(err, ErrSystemCategory) {
		app_error.WriteR(w, r, http.StatusForbidden, app_error.Forbidden, "ERR_CATEGORY_SYSTEM_DELETE")
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	_ = h.Audit.Log("category.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"category_id": id})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListSubcategories(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	categoryID := chi.URLParam(r, "id")
	parent, err := GetByScope(r.Context(), h.Store.DB(), info.Scope, categoryID)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	subs, err := ListSubcategories(r.Context(), h.Store.DB(), parent.OwnerUserID, categoryID)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if subs == nil {
		subs = []Subcategory{}
	}
	app_error.WriteJSON(w, http.StatusOK, subs)
}

func (h *Handler) CreateSubcategory(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	categoryID := chi.URLParam(r, "id")
	var req subcategoryRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	parent, err := GetByScope(r.Context(), h.Store.DB(), info.Scope, categoryID)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	sub, err := CreateSubcategory(r.Context(), h.Store.DB(), parent.OwnerUserID, categoryID, req.Name, req.Icon)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if writeSubcategoryError(w, r, err) {
		return
	}
	_ = h.Audit.Log("subcategory.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{
		"category_id": categoryID, "subcategory_id": sub.ID,
	})
	app_error.WriteJSON(w, http.StatusCreated, sub)
}

func (h *Handler) ReorderSubcategories(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	categoryID := chi.URLParam(r, "id")
	var req reorderSubcategoriesRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	parent, err := GetByScope(r.Context(), h.Store.DB(), info.Scope, categoryID)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	subs, err := ReorderSubcategories(r.Context(), h.Store.DB(), parent.OwnerUserID, categoryID, req.IDs)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if errors.Is(err, ErrInvalidReorder) {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_SUBCATEGORY_REORDER")
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if subs == nil {
		subs = []Subcategory{}
	}
	_ = h.Audit.Log("subcategory.reorder", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"category_id": categoryID})
	app_error.WriteJSON(w, http.StatusOK, subs)
}

func (h *Handler) UpdateSubcategory(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req subcategoryRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	sub, err := UpdateSubcategoryOwned(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id, req.Name, req.Icon)
	if errors.Is(err, ErrSubNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if writeSubcategoryError(w, r, err) {
		return
	}
	_ = h.Audit.Log("subcategory.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"subcategory_id": id})
	app_error.WriteJSON(w, http.StatusOK, sub)
}

func (h *Handler) DeleteSubcategory(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	err := DeleteSubcategoryOwned(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id)
	if errors.Is(err, ErrSubNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	_ = h.Audit.Log("subcategory.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"subcategory_id": id})
	w.WriteHeader(http.StatusNoContent)
}

func writeScopeCreateError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, scope.ErrNoFamily):
		app_error.WriteR(w, r, http.StatusConflict, "ERR_FAMILY_NOT_MEMBER")
	case errors.Is(err, scope.ErrInvalidScope):
		app_error.WriteR(w, r, http.StatusBadRequest, "ERR_SCOPE_MISMATCH")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}

func writeCategoryError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrInvalidName):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_NAME_LENGTH")
	case errors.Is(err, ErrNameTaken):
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_CATEGORY_NAME")
	case errors.Is(err, ErrSystemCategory):
		app_error.WriteR(w, r, http.StatusForbidden, app_error.Forbidden, "ERR_CATEGORY_SYSTEM_READONLY")
	default:
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_INVALID")
	}
	return true
}

func writeSubcategoryError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrInvalidName):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_SUBCATEGORY_NAME_LENGTH")
	case errors.Is(err, ErrSubNameTaken):
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_SUBCATEGORY_NAME")
	case errors.Is(err, ErrSystemCategory):
		app_error.WriteR(w, r, http.StatusForbidden, app_error.Forbidden, "ERR_SUBCATEGORY_SYSTEM")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}
