package admin

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
)

type updateUserStatusRequest struct {
	Status string `json:"status"`
}

func (h *Handler) UpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	targetID := chi.URLParam(r, "id")
	if targetID == info.User.ID {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CANNOT_CHANGE_OWN_STATUS")
		return
	}

	var req updateUserStatusRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}

	to := auth.UserStatus(strings.TrimSpace(req.Status))
	if !to.Valid() || to == auth.UserStatusPending {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.UserStatusInvalid)
		return
	}

	q := sqlcdb.New(h.Store.DB())
	current, err := q.GetUserLoginAndStatus(r.Context(), targetID)
	if err != nil {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}

	from := auth.UserStatus(current.Status)
	if !auth.CanTransition(from, to) {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.UserStatusTransition)
		return
	}

	if err := q.UpdateUserStatus(r.Context(), sqlcdb.UpdateUserStatusParams{
		Status: string(to),
		ID:     targetID,
	}); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	if to == auth.UserStatusBanned {
		_ = auth.DeleteSessionsByUserID(r.Context(), h.Store.DB(), targetID)
		_ = auth.DeleteAPITokensByUserID(r.Context(), h.Store.DB(), targetID)
	}

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("admin.user.status", info.User.ID, info.User.Login, ip, map[string]any{
		"target_id":    targetID,
		"target_login": current.Login,
		"from":         current.Status,
		"to":           string(to),
	})

	row, _ := q.GetUserAdminItem(r.Context(), targetID)
	app_error.WriteJSON(w, http.StatusOK, userItem{
		ID:          row.ID,
		Login:       row.Login,
		DisplayName: row.DisplayName,
		IsAdmin:     row.IsAdmin,
		Status:      row.Status,
		CreatedAt:   row.CreatedAt,
	})
}
