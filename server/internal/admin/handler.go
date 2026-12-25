package admin

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/config"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/family"
	"github.com/kai-zer-ru/buhgalter/internal/notify"
	"github.com/kai-zer-ru/buhgalter/internal/receipt"
	"github.com/kai-zer-ru/buhgalter/internal/settings_cache"
)

type Handler struct {
	Store   *db.Handle
	Audit   *audit.Logger
	Config  config.Config
	Started time.Time
}

type settingsResponse struct {
	ExternalURL        string `json:"external_url"`
	SecretKeySet       bool   `json:"secret_key_set"`
	ReceiptAPITokenSet bool   `json:"receipt_api_token_set"`
}

type settingsRequest struct {
	ExternalURL string `json:"external_url"`
}

type notificationSecretKeyRequest struct {
	NotificationSecretKey string `json:"notification_secret_key"`
}

type receiptAPITokenRequest struct {
	ReceiptAPIToken string `json:"receipt_api_token"`
}

type userItem struct {
	ID          string `json:"id"`
	Login       string `json:"login"`
	DisplayName string `json:"display_name"`
	IsAdmin     bool   `json:"is_admin"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at"`
}

type createUserRequest struct {
	Login           string `json:"login"`
	Password        string `json:"password"`
	PasswordConfirm string `json:"password_confirm"`
	DisplayName     string `json:"display_name"`
	IsAdmin         bool   `json:"is_admin"`
}

type diagnosticsResponse struct {
	AppVersion         string            `json:"app_version"`
	BuildCommit        string            `json:"build_commit"`
	BuildTime          string            `json:"build_time"`
	DBMigrationVersion int64             `json:"db_migration_version"`
	InstallMethod      string            `json:"install_method"`
	PreviousAppVersion *string           `json:"previous_app_version"`
	GoVersion          string            `json:"go_version"`
	OS                 string            `json:"os"`
	Arch               string            `json:"arch"`
	UptimeSeconds      int64             `json:"uptime_seconds"`
	DBSizeBytes        int64             `json:"db_size_bytes"`
	UsersCount         int64             `json:"users_count"`
	DataDir            string            `json:"data_dir"`
	LogDir             string            `json:"log_dir"`
	Addr               string            `json:"addr"`
	StaticEmbed        bool              `json:"static_embed"`
	ExternalURL        string            `json:"external_url"`
	Env                map[string]string `json:"env"`
}

func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	row, err := sqlcdb.New(h.Store.DB()).GetAdminSettings(r.Context())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	resp := settingsResponse{}
	if row.ExternalUrl != nil {
		resp.ExternalURL = *row.ExternalUrl
	}
	resp.SecretKeySet = strings.TrimSpace(row.NotificationSecretKey) != ""
	tokenSet, err := receipt.APIConfigured(r.Context(), h.Store.DB())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	resp.ReceiptAPITokenSet = tokenSet
	app_error.WriteJSON(w, http.StatusOK, resp)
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

	externalURL := strings.TrimSpace(req.ExternalURL)
	if externalURL != "" && !strings.HasPrefix(externalURL, "http://") && !strings.HasPrefix(externalURL, "https://") {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_EXTERNAL_URL")
		return
	}

	q := sqlcdb.New(h.Store.DB())
	if err := q.UpdateAdminSettings(r.Context(), optionalExternalURL(externalURL)); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	settings_cache.Invalidate()

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("admin.settings.update", info.User.ID, info.User.Login, ip, map[string]any{
		"external_url_set": externalURL != "",
	})

	secretKey, _ := q.GetNotificationSecretKey(r.Context())
	app_error.WriteJSON(w, http.StatusOK, settingsResponse{
		ExternalURL:  externalURL,
		SecretKeySet: strings.TrimSpace(secretKey) != "",
	})
}

func (h *Handler) PutNotificationSecretKey(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	var req notificationSecretKeyRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	secret := strings.TrimSpace(req.NotificationSecretKey)
	if secret == "" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_SECRET_KEY_EMPTY")
		return
	}
	if _, err := notify.NewSecretBox(secret); err != nil {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_SECRET_KEY_INVALID")
		return
	}

	if err := sqlcdb.New(h.Store.DB()).UpdateNotificationSecretKey(r.Context(), secret); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("admin.settings.secret_key.update", info.User.ID, info.User.Login, ip, map[string]any{
		"secret_key_set": true,
	})

	row, err := sqlcdb.New(h.Store.DB()).GetAdminSettings(r.Context())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	resp := settingsResponse{SecretKeySet: strings.TrimSpace(row.NotificationSecretKey) != ""}
	if row.ExternalUrl != nil {
		resp.ExternalURL = *row.ExternalUrl
	}
	app_error.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) PutReceiptAPIToken(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	var req receiptAPITokenRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	token := strings.TrimSpace(req.ReceiptAPIToken)
	if token == "" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_RECEIPT_API_TOKEN_EMPTY")
		return
	}
	if err := receipt.StoreAPIToken(r.Context(), h.Store.DB(), token); err != nil {
		if strings.Contains(err.Error(), "notification secret") {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_SECRET_KEY_EMPTY")
			return
		}
		app_error.WriteInternal(w, r, err)
		return
	}

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("admin.settings.receipt_api_token.update", info.User.ID, info.User.Login, ip, map[string]any{
		"receipt_api_token_set": true,
	})

	resp, err := h.buildSettingsResponse(r.Context())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) buildSettingsResponse(ctx context.Context) (settingsResponse, error) {
	row, err := sqlcdb.New(h.Store.DB()).GetAdminSettings(ctx)
	if err != nil {
		return settingsResponse{}, err
	}
	resp := settingsResponse{SecretKeySet: strings.TrimSpace(row.NotificationSecretKey) != ""}
	if row.ExternalUrl != nil {
		resp.ExternalURL = *row.ExternalUrl
	}
	tokenSet, err := receipt.APIConfigured(ctx, h.Store.DB())
	if err != nil {
		return settingsResponse{}, err
	}
	resp.ReceiptAPITokenSet = tokenSet
	return resp, nil
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := sqlcdb.New(h.Store.DB()).ListUsers(r.Context())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	users := make([]userItem, 0, len(rows))
	for _, row := range rows {
		users = append(users, userItem{
			ID:          row.ID,
			Login:       row.Login,
			DisplayName: row.DisplayName,
			IsAdmin:     row.IsAdmin,
			Status:      row.Status,
			CreatedAt:   row.CreatedAt,
		})
	}
	app_error.WriteJSON(w, http.StatusOK, users)
}

func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	var req createUserRequest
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
	if err := auth.ValidatePassword(req.Password, login); err != nil {
		msgKey := app_error.PasswordTooWeak
		fallback := "пароль должен содержать минимум одну букву и одну цифру и не совпадать с логином"
		if errors.Is(err, auth.ErrPasswordTooShort) {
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

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	userID, err := auth.CreateUser(r.Context(), h.Store.DB(), login, hash, displayName, req.IsAdmin, auth.UserStatusActive)
	if err != nil {
		if errors.Is(err, auth.ErrReservedLogin) {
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

	var createdAt, status string
	created, err := sqlcdb.New(h.Store.DB()).GetUserCreatedAtAndStatus(r.Context(), userID)
	if err == nil {
		createdAt = created.CreatedAt
		status = created.Status
	}

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("admin.user.create", info.User.ID, info.User.Login, ip, map[string]any{
		"target_login": login,
	})

	app_error.WriteJSON(w, http.StatusCreated, userItem{
		ID:          userID,
		Login:       login,
		DisplayName: displayName,
		IsAdmin:     req.IsAdmin,
		Status:      status,
		CreatedAt:   createdAt,
	})
}

func (h *Handler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	targetID := chi.URLParam(r, "id")
	if targetID == info.User.ID {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CANNOT_DELETE_SELF")
		return
	}

	q := sqlcdb.New(h.Store.DB())
	login, err := q.GetUserLogin(r.Context(), targetID)
	if err != nil {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}

	if err := family.PrepareAdminDelete(r.Context(), h.Store.DB(), targetID); errors.Is(err, family.ErrOwnerDeleteBlocked) {
		app_error.WriteR(w, r, http.StatusConflict, "ERR_FAMILY_OWNER_DELETE")
		return
	} else if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	if err := q.DeleteUser(r.Context(), targetID); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("admin.user.delete", info.User.ID, info.User.Login, ip, map[string]any{
		"target_login": login,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) GetDiagnostics(w http.ResponseWriter, r *http.Request) {
	diag, err := sqlcdb.New(h.Store.DB()).GetDiagnosticsSettings(r.Context())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	usersCount, err := sqlcdb.New(h.Store.DB()).CountUsers(r.Context())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	dbMigrationVersion, err := h.loadMigrationVersion(r.Context())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	resp := diagnosticsResponse{
		AppVersion:         h.Config.Version,
		BuildCommit:        strings.TrimSpace(h.Config.BuildCommit),
		BuildTime:          strings.TrimSpace(h.Config.BuildTime),
		DBMigrationVersion: dbMigrationVersion,
		InstallMethod:      h.resolveInstallMethod(),
		GoVersion:          runtime.Version(),
		OS:                 runtime.GOOS,
		Arch:               runtime.GOARCH,
		UptimeSeconds:      h.uptimeSeconds(),
		DBSizeBytes:        h.dbSizeBytes(),
		UsersCount:         usersCount,
		DataDir:            h.Config.DataDir,
		LogDir:             h.Config.LogDir,
		Addr:               h.Config.Addr,
		StaticEmbed:        h.Config.StaticEmbed,
		Env:                h.publicEnv(),
	}
	if diag.ExternalUrl != nil {
		resp.ExternalURL = *diag.ExternalUrl
	}
	if diag.PreviousAppVersion != nil && strings.TrimSpace(*diag.PreviousAppVersion) != "" {
		v := strings.TrimSpace(*diag.PreviousAppVersion)
		resp.PreviousAppVersion = &v
	}

	app_error.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) loadMigrationVersion(ctx context.Context) (int64, error) {
	var version int64
	err := h.Store.DB().QueryRowContext(ctx, `
		SELECT COALESCE(MAX(version_id), 0)
		FROM goose_db_version
		WHERE is_applied = TRUE`,
	).Scan(&version)
	return version, err
}

func (h *Handler) resolveInstallMethod() string {
	method := strings.TrimSpace(h.Config.InstallMethod)
	if method == "" {
		return "dev"
	}
	return method
}

func (h *Handler) uptimeSeconds() int64 {
	if h.Started.IsZero() {
		return 0
	}
	return int64(time.Since(h.Started).Seconds())
}

func (h *Handler) dbSizeBytes() int64 {
	var size int64
	if err := h.Store.DB().QueryRow(`SELECT pg_database_size(current_database())`).Scan(&size); err != nil {
		return 0
	}
	return size
}

func (h *Handler) publicEnv() map[string]string {
	return map[string]string{
		"BUHGALTER_ADDR":          h.Config.Addr,
		"BUHGALTER_DATABASE_URL":  "set",
		"BUHGALTER_DATA_DIR":      filepath.Clean(h.Config.DataDir),
		"BUHGALTER_LOG_DIR":       filepath.Clean(h.Config.LogDir),
		"BUHGALTER_CORS_ORIGINS":  strings.Join(h.Config.CORSOrigins, ","),
		"BUHGALTER_ENV_FILE":      h.Config.EnvFilePath,
		"BUHGALTER_ALLOWED_HOSTS": strings.Join(h.Config.AllowedHosts, ","),
		"BUHGALTER_STATIC_EMBED":  strconv.FormatBool(h.Config.StaticEmbed),
	}
}

func optionalExternalURL(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}
