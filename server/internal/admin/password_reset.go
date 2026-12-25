package admin

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
)

type resetUserPasswordRequest struct {
	NewPassword        string `json:"new_password"`
	NewPasswordConfirm string `json:"new_password_confirm"`
}

func (h *Handler) ListPasswordResetRequests(w http.ResponseWriter, r *http.Request) {
	items, err := auth.ListPendingPasswordResetRequests(r.Context(), h.Store.DB())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if items == nil {
		items = []auth.PasswordResetRequest{}
	}
	app_error.WriteJSON(w, http.StatusOK, items)
}

func (h *Handler) AckPasswordResetRequest(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	requestID := chi.URLParam(r, "id")
	if err := auth.DismissPasswordResetRequest(r.Context(), h.Store.DB(), requestID); err != nil {
		if err.Error() == "request not found" {
			app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
			return
		}
		app_error.WriteInternal(w, r, err)
		return
	}

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("admin.password_reset.ack", info.User.ID, info.User.Login, ip, map[string]any{
		"request_id": requestID,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ResetUserPassword(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	targetID := chi.URLParam(r, "id")
	var req resetUserPasswordRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}

	targetLogin, err := sqlcdb.New(h.Store.DB()).GetUserLogin(r.Context(), targetID)
	if err != nil {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}

	if err := auth.ValidatePassword(req.NewPassword, targetLogin); err != nil {
		msgKey := app_error.PasswordTooWeak
		fallback := "пароль должен содержать минимум одну букву и одну цифру и не совпадать с логином"
		if errors.Is(err, auth.ErrPasswordTooShort) {
			msgKey = app_error.PasswordTooShort
			fallback = "пароль должен быть не короче 8 символов"
		}
		app_error.WriteL(w, r, http.StatusBadRequest, app_error.ValidationError, msgKey, fallback)
		return
	}
	if req.NewPassword != req.NewPasswordConfirm {
		app_error.WriteL(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.PasswordsMismatch, "пароли не совпадают")
		return
	}

	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	ctx := r.Context()
	if err := auth.SetUserPassword(ctx, h.Store.DB(), targetID, hash); err != nil {
		if err.Error() == "user not found" {
			app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
			return
		}
		app_error.WriteInternal(w, r, err)
		return
	}
	_ = auth.DeleteSessionsByUserID(ctx, h.Store.DB(), targetID)
	_ = auth.DismissPasswordResetRequestsForUser(ctx, h.Store.DB(), targetID)

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("admin.user.password.reset", info.User.ID, info.User.Login, ip, map[string]any{
		"target_login": strings.TrimSpace(targetLogin),
	})

	w.WriteHeader(http.StatusNoContent)
}
