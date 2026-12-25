package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/features"
	appmw "github.com/kai-zer-ru/buhgalter/internal/middleware"
	"github.com/kai-zer-ru/buhgalter/internal/notify"
)

type Handler struct {
	Store                *db.Handle
	Audit                *audit.Logger
	Logger               *slog.Logger
	LoginLimiter         *appmw.IPRateLimiter
	PasswordResetLimiter *appmw.IPRateLimiter
}

type loginRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

type registerRequest struct {
	Login           string `json:"login"`
	Password        string `json:"password"`
	PasswordConfirm string `json:"password_confirm"`
	DisplayName     string `json:"display_name"`
}

type registerResponse struct {
	User User `json:"user"`
}

type VerifyResponse struct {
	Valid bool `json:"valid"`
}

type requestPasswordResetRequest struct {
	Login string `json:"login"`
}

func (h *Handler) RequestPasswordReset(w http.ResponseWriter, r *http.Request) {
	ip := ClientIP(r)
	if h.PasswordResetLimiter != nil && !h.PasswordResetLimiter.Allow(ip) {
		w.Header().Set("Retry-After", "60")
		app_error.WriteR(w, r, http.StatusTooManyRequests, app_error.RateLimited)
		return
	}

	var req requestPasswordResetRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}

	login := strings.TrimSpace(req.Login)
	if login == "" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_LOGIN_PASSWORD_REQUIRED")
		return
	}

	if err := RequestPasswordReset(r.Context(), h.Store.DB(), login); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	_ = h.Audit.Log("auth.password.reset.request", "", login, ip, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	ip := ClientIP(r)
	if !h.LoginLimiter.Allow(ip) {
		w.Header().Set("Retry-After", "60")
		app_error.WriteR(w, r, http.StatusTooManyRequests, app_error.RateLimited)
		return
	}

	var req loginRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}

	login := strings.TrimSpace(req.Login)
	if login == "" || req.Password == "" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_LOGIN_PASSWORD_REQUIRED")
		return
	}

	user, hash, err := LoadUserByLogin(r.Context(), h.Store.DB(), login)
	if err != nil {
		h.logFailedLogin(ip, login)
		app_error.WriteR(w, r, http.StatusUnauthorized, app_error.InvalidCredentials)
		return
	}

	ok, err := VerifyPassword(hash, req.Password)
	if err != nil || !ok {
		h.logFailedLogin(ip, login)
		app_error.WriteR(w, r, http.StatusUnauthorized, app_error.InvalidCredentials)
		return
	}

	if RejectIfNotActive(w, r, user.Status) {
		h.logFailedLogin(ip, login)
		return
	}

	token, err := CreateSession(r.Context(), h.Store.DB(), user.ID, ip, r.UserAgent())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	SetSessionCookie(w, r, token)
	_ = h.Audit.Log("auth.login.success", user.ID, user.Login, ip, nil)

	app_error.WriteJSON(w, http.StatusOK, LoginResponse{Token: token, User: *user})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	info, ok := FromContext(r.Context())
	ip := ClientIP(r)
	if ok && info.Token != "" {
		_ = DeleteSessionByToken(r.Context(), h.Store.DB(), info.Token)
		_ = h.Audit.Log("auth.logout", info.User.ID, info.User.Login, ip, nil)
	}
	ClearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	enabled, err := features.IsEnabled(r.Context(), h.Store.DB(), features.Registration)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if !enabled {
		app_error.WriteR(w, r, http.StatusForbidden, app_error.RegistrationDisabled)
		return
	}

	var req registerRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}

	login := strings.TrimSpace(req.Login)
	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		displayName = login
	}
	if len(login) < 3 || len(login) > 32 {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_LOGIN_LENGTH")
		return
	}
	if err := ValidatePassword(req.Password, login); err != nil {
		msgKey := app_error.PasswordTooWeak
		fallback := "пароль должен содержать минимум одну букву и одну цифру и не совпадать с логином"
		if errors.Is(err, ErrPasswordTooShort) {
			msgKey = app_error.PasswordTooShort
			fallback = "пароль должен быть не короче 8 символов"
		}
		app_error.WriteL(w, r, http.StatusBadRequest, app_error.ValidationError, msgKey, fallback)
		return
	}
	if req.Password != req.PasswordConfirm {
		app_error.WriteL(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.PasswordsMismatch, "пароли не совпадают")
		return
	}

	hash, err := HashPassword(req.Password)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	userID, err := CreateUser(r.Context(), h.Store.DB(), login, hash, displayName, false, UserStatusPending)
	if err != nil {
		if errors.Is(err, ErrReservedLogin) {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_LOGIN_RESERVED")
			return
		}
		if strings.Contains(err.Error(), "UNIQUE") {
			app_error.WriteR(w, r, http.StatusConflict, app_error.ValidationError, "CONFLICT_LOGIN_TAKEN")
			return
		}
		app_error.WriteInternal(w, r, err)
		return
	}

	user, err := LoadUser(r.Context(), h.Store.DB(), userID)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	_ = notify.NotifyAdminsOnUserRegistration(r.Context(), h.Store.DB(), user.ID, user.Login, user.DisplayName, time.Now().UTC().Format(time.RFC3339))

	app_error.WriteJSON(w, http.StatusCreated, registerResponse{User: *user})
}

func (h *Handler) Verify(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	valid := false
	if token != "" {
		valid = VerifyToken(r.Context(), h.Store.DB(), token)
	}
	app_error.WriteJSON(w, http.StatusOK, VerifyResponse{Valid: valid})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	info, ok := Require(w, r)
	if !ok {
		return
	}
	app_error.WriteJSON(w, http.StatusOK, info.User)
}

func (h *Handler) logFailedLogin(ip, login string) {
	h.Logger.Warn("login failed", "ip", ip, "login", login)
	_ = h.Audit.Log("auth.login.failed", "", login, ip, nil)
}
