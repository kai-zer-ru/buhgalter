package user

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/family"
	"github.com/kai-zer-ru/buhgalter/internal/money"
	"github.com/kai-zer-ru/buhgalter/internal/notification_intercept"
	"github.com/kai-zer-ru/buhgalter/internal/notify"
)

type Handler struct {
	Store *db.Handle
	Audit *audit.Logger
}

type settingsRequest struct {
	DisplayName string `json:"display_name"`
	Language    string `json:"language"`
	Currency    string `json:"currency"`
	Timezone    string `json:"timezone"`
	Theme       string `json:"theme"`
}

type passwordRequest struct {
	CurrentPassword    string `json:"current_password"`
	NewPassword        string `json:"new_password"`
	NewPasswordConfirm string `json:"new_password_confirm"`
	OldPassword        string `json:"old_password"`
}

type TokenListItem struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	TokenPrefix string  `json:"token_prefix"`
	ExpiresAt   *string `json:"expires_at"`
	LastUsedAt  *string `json:"last_used_at"`
	CreatedAt   string  `json:"created_at"`
}

type createTokenRequest struct {
	Name         string  `json:"name"`
	NeverExpires bool    `json:"never_expires"`
	ExpiresAt    *string `json:"expires_at"`
}

type CreateTokenResponse struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Token        string  `json:"token"`
	TokenPrefix  string  `json:"token_prefix"`
	NeverExpires bool    `json:"never_expires,omitempty"`
	ExpiresAt    *string `json:"expires_at"`
	CreatedAt    string  `json:"created_at"`
}

type notificationTestRequest struct {
	Channel string `json:"channel"`
}

type notificationPreviewRequest struct {
	TriggerType      string                 `json:"trigger_type"`
	Template         string                 `json:"template"`
	KeyboardTelegram *notify.InlineKeyboard `json:"keyboard_telegram,omitempty"`
	KeyboardMax      *notify.InlineKeyboard `json:"keyboard_max,omitempty"`
}

type notificationResetRequest struct {
	TriggerType *string `json:"trigger_type"`
}

func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	app_error.WriteJSON(w, http.StatusOK, map[string]string{
		"display_name": info.User.DisplayName,
		"language":     info.User.Language,
		"currency":     info.User.Currency,
		"timezone":     info.User.Timezone,
		"theme":        info.User.Theme,
	})
}

func (h *Handler) PutSettings(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	var req settingsRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}

	if req.Language != "" && req.Language != "ru" && req.Language != "en" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_LANGUAGE")
		return
	}
	req.Currency = money.Normalize(req.Currency)
	if req.Currency != "" && !money.Valid(req.Currency) {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CURRENCY")
		return
	}
	if req.Theme != "" && req.Theme != "light" && req.Theme != "dark" && req.Theme != "system" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_THEME")
		return
	}
	if req.Timezone != "" {
		if _, err := time.LoadLocation(req.Timezone); err != nil {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TIMEZONE")
			return
		}
	}

	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		displayName = info.User.DisplayName
	}
	language := req.Language
	if language == "" {
		language = info.User.Language
	}
	currency := req.Currency
	if currency == "" {
		currency = info.User.Currency
	}
	timezone := req.Timezone
	if timezone == "" {
		timezone = info.User.Timezone
	}
	theme := req.Theme
	if theme == "" {
		theme = info.User.Theme
	}

	if err := auth.UpdateUserProfile(r.Context(), h.Store.DB(), info.User.ID, displayName, language, currency, timezone, theme); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if info.Scope.IsOwner() && info.Scope.PrincipalID != "" {
		if err := family.SyncPrincipalLocale(r.Context(), h.Store.DB(), info.Scope.PrincipalID, language, timezone, currency); err != nil {
			app_error.WriteInternal(w, r, err)
			return
		}
	}

	app_error.WriteJSON(w, http.StatusOK, map[string]string{
		"display_name": displayName,
		"language":     language,
		"currency":     currency,
		"timezone":     timezone,
		"theme":        theme,
	})
}

func (h *Handler) DeleteData(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	if err := ResetUserData(r.Context(), h.Store.DB(), info.User.ID); err != nil {
		if db.IsBusy(err) {
			slog.Warn("delete user data: database busy", "user_id", info.User.ID, "err", err)
			app_error.WriteUnavailable(w, r, err)
			return
		}
		slog.Warn("delete user data failed", "user_id", info.User.ID, "err", err)
		app_error.WriteInternal(w, r, err)
		return
	}

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("user.data.delete", info.User.ID, info.User.Login, ip, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) GetNotifications(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	view, err := notify.GetSettings(r.Context(), h.Store.DB(), info.User.ID)
	if err != nil {
		if db.IsBusy(err) {
			slog.Warn("get notifications: database busy", "user_id", info.User.ID, "err", err)
			app_error.WriteUnavailable(w, r, err)
			return
		}
		slog.Warn("get notifications failed", "user_id", info.User.ID, "err", err)
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, view)
}

func (h *Handler) PutNotifications(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req notify.UpdateSettingsInput
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	box, err := h.secretBoxForUpdate(r.Context(), req)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	view, err := notify.UpdateSettings(r.Context(), h.Store.DB(), info.User.ID, req, box)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	app_error.WriteJSON(w, http.StatusOK, view)
}

func (h *Handler) SendNotificationTest(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req notificationTestRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	channel := strings.TrimSpace(req.Channel)
	if channel != notify.ChannelTelegram && channel != notify.ChannelMax {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CHANNEL")
		return
	}
	box, err := h.mustSecretBox(r.Context())
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	if err := notify.SendTest(r.Context(), h.Store.DB(), info.User.ID, channel, box); err != nil {
		if errors.Is(err, notify.ErrInvalidConfig) {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_NOTIFICATION_CHANNEL")
			return
		}
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	app_error.WriteJSON(w, http.StatusOK, map[string]string{"status": "sent"})
}

func (h *Handler) PreviewNotificationTemplate(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req notificationPreviewRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	result, err := notify.PreviewTemplate(r.Context(), h.Store.DB(), info.User.ID, notify.PreviewInput{
		TriggerType:      req.TriggerType,
		Template:         req.Template,
		KeyboardTelegram: req.KeyboardTelegram,
		KeyboardMax:      req.KeyboardMax,
	})
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	app_error.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) ResetNotificationTemplates(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req notificationResetRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if err := notify.ResetTemplates(r.Context(), h.Store.DB(), info.User.ID, req.TriggerType); err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	view, err := notify.GetSettings(r.Context(), h.Store.DB(), info.User.ID)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, view)
}

func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	var req passwordRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	if err := auth.ValidatePassword(req.NewPassword, info.User.Login); err != nil {
		msgKey := app_error.PasswordTooWeak
		fallback := "пароль должен содержать минимум одну букву и одну цифру и не совпадать с логином"
		if errors.Is(err, auth.ErrPasswordTooShort) {
			msgKey = app_error.PasswordTooShort
			fallback = "новый пароль должен быть не короче 8 символов"
		}
		app_error.WriteL(w, r, http.StatusBadRequest, app_error.ValidationError, msgKey, fallback)
		return
	}
	if req.NewPassword != req.NewPasswordConfirm {
		app_error.WriteL(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.PasswordsMismatch, "пароли не совпадают")
		return
	}

	currentPassword := req.CurrentPassword
	if currentPassword == "" {
		currentPassword = req.OldPassword
	}

	_, hash, err := auth.LoadUserByLogin(r.Context(), h.Store.DB(), info.User.Login)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	okPass, err := auth.VerifyPassword(hash, currentPassword)
	if err != nil || !okPass {
		app_error.WriteL(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.InvalidCurrentPassword, "неверный текущий пароль")
		return
	}

	samePassword, err := auth.VerifyPassword(hash, req.NewPassword)
	if err == nil && samePassword {
		app_error.WriteL(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.PasswordUnchanged, "новый пароль должен отличаться от текущего")
		return
	}

	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	if err := auth.SetUserPassword(r.Context(), h.Store.DB(), info.User.ID, newHash); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	keepSessionID := info.SessionID
	if info.APIToken {
		keepSessionID = ""
	}
	_ = auth.DeleteOtherSessions(r.Context(), h.Store.DB(), info.User.ID, keepSessionID)

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("user.password.change", info.User.ID, info.User.Login, ip, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListTokens(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	rows, err := sqlcdb.New(h.Store.DB()).ListAPITokensByUser(r.Context(), info.User.ID)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	items := make([]TokenListItem, 0, len(rows))
	for _, row := range rows {
		item := TokenListItem{
			ID:          row.ID,
			Name:        row.Name,
			TokenPrefix: row.TokenPrefix,
			CreatedAt:   row.CreatedAt,
		}
		if row.ExpiresAt != nil {
			item.ExpiresAt = row.ExpiresAt
		}
		if row.LastUsedAt != nil {
			item.LastUsedAt = row.LastUsedAt
		}
		items = append(items, item)
	}
	app_error.WriteJSON(w, http.StatusOK, items)
}

func (h *Handler) CreateToken(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	var req createTokenRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TOKEN_NAME_REQUIRED")
		return
	}

	_, expiresPtr, perpetual, err := ResolveTokenExpiry(req.NeverExpires, req.ExpiresAt, time.Now())
	if err != nil {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TOKEN_EXPIRES")
		return
	}

	raw, hash, prefix, err := GenerateAPIToken()
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	id := uuid.NewString()
	if err := sqlcdb.New(h.Store.DB()).InsertAPIToken(r.Context(), sqlcdb.InsertAPITokenParams{
		ID:          id,
		UserID:      info.User.ID,
		Name:        name,
		TokenHash:   hash,
		TokenPrefix: prefix,
		ExpiresAt:   expiresPtr,
	}); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	createdAt, _ := sqlcdb.New(h.Store.DB()).GetAPITokenCreatedAt(r.Context(), id)

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("user.token.create", info.User.ID, info.User.Login, ip, map[string]any{
		"token_name":   name,
		"token_prefix": prefix,
	})

	app_error.WriteJSON(w, http.StatusCreated, CreateTokenResponse{
		ID:           id,
		Name:         name,
		Token:        raw,
		TokenPrefix:  prefix,
		NeverExpires: perpetual,
		ExpiresAt:    expiresPtr,
		CreatedAt:    createdAt,
	})
}

func (h *Handler) DeleteToken(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	id := chi.URLParam(r, "id")
	q := sqlcdb.New(h.Store.DB())
	meta, err := q.GetAPITokenMeta(r.Context(), sqlcdb.GetAPITokenMetaParams{ID: id, UserID: info.User.ID})
	if err != nil {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}

	if err := q.DeleteAPIToken(r.Context(), sqlcdb.DeleteAPITokenParams{ID: id, UserID: info.User.ID}); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("user.token.revoke", info.User.ID, info.User.Login, ip, map[string]any{
		"token_name":   meta.Name,
		"token_prefix": meta.TokenPrefix,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) secretBoxForUpdate(ctx context.Context, req notify.UpdateSettingsInput) (*notify.SecretBox, error) {
	if req.TelegramBotToken == nil && req.MaxToken == nil {
		return nil, nil
	}
	telegramTokenChanged := req.TelegramBotToken != nil && strings.TrimSpace(*req.TelegramBotToken) != ""
	maxTokenChanged := req.MaxToken != nil && strings.TrimSpace(*req.MaxToken) != ""
	if !telegramTokenChanged && !maxTokenChanged {
		return nil, nil
	}
	return h.mustSecretBox(ctx)
}

func (h *Handler) GetNotificationInterceptBindings(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	view, err := notification_intercept.GetSettings(r.Context(), h.Store.DB(), info.User.ID)
	if err != nil {
		if db.IsBusy(err) {
			slog.Warn("get notification intercept bindings: database busy", "user_id", info.User.ID, "err", err)
			app_error.WriteUnavailable(w, r, err)
			return
		}
		slog.Warn("get notification intercept bindings failed", "user_id", info.User.ID, "err", err)
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, view)
}

func (h *Handler) PutNotificationInterceptBindings(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req notification_intercept.UpdateInput
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	view, err := notification_intercept.ReplaceSettingsOwned(r.Context(), h.Store.DB(), info.User.ID, info.Scope.OwnerIDs(), req)
	if err != nil {
		msg := err.Error()
		switch msg {
		case "ERR_NOTIFICATION_INTERCEPT_BINDING_INVALID",
			"ERR_NOTIFICATION_INTERCEPT_BANK_UNKNOWN",
			"ERR_NOTIFICATION_INTERCEPT_WALLET_TYPE",
			"ERR_WALLET_NOT_FOUND",
			"ERR_WALLET_ARCHIVED":
			app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, msg)
			return
		}
		if db.IsBusy(err) {
			slog.Warn("put notification intercept bindings: database busy", "user_id", info.User.ID, "err", err)
			app_error.WriteUnavailable(w, r, err)
			return
		}
		slog.Warn("put notification intercept bindings failed", "user_id", info.User.ID, "err", err)
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, view)
}

func (h *Handler) mustSecretBox(ctx context.Context) (*notify.SecretBox, error) {
	secret, err := notify.ResolveSecretKey(ctx, h.Store.DB())
	if err != nil {
		return nil, err
	}
	return notify.NewSecretBox(secret)
}
