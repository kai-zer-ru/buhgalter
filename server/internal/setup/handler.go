package setup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/backup"
	"github.com/kai-zer-ru/buhgalter/internal/bank"
	"github.com/kai-zer-ru/buhgalter/internal/category_seed"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/features"
	"github.com/kai-zer-ru/buhgalter/internal/legacy"
	"github.com/kai-zer-ru/buhgalter/internal/settings_cache"
)

type Handler struct {
	DataDir   string
	BackupDir string
	DBPath    string
	Store     *db.Handle
	Audit     *audit.Logger
	Backup    *backup.Service
}

type statusResponse struct {
	Configured          bool               `json:"configured"`
	Database            string             `json:"database"`
	RegistrationEnabled bool               `json:"registration_enabled"`
	ExternalURL         string             `json:"external_url"`
	UserDataEmpty       bool               `json:"user_data_empty"`
	V1ImportCandidates  []legacy.OldDBFile `json:"v1_import_candidates"`
	RestoreRunning      bool               `json:"restore_running"`
	RestoreJob          *backup.RestoreJob `json:"restore_job,omitempty"`
}

type setupRequest struct {
	AdminLogin           string `json:"admin_login"`
	AdminDisplayName     string `json:"admin_display_name"`
	AdminPassword        string `json:"admin_password"`
	AdminPasswordConfirm string `json:"admin_password_confirm"`
	RegistrationEnabled  bool   `json:"registration_enabled"`
	ExternalURL          string `json:"external_url"`
}

type setupResponse struct {
	Message string `json:"message"`
}

func (h *Handler) Status(w http.ResponseWriter, r *http.Request) {
	sqlDB := h.Store.DB()
	resp := statusResponse{
		Database:           "PostgreSQL",
		V1ImportCandidates: []legacy.OldDBFile{},
	}
	if job, ok := h.activeRestoreJob(); ok {
		resp.RestoreRunning = true
		resp.RestoreJob = &job
	}
	if sqlDB == nil {
		resp.Configured = IsConfigured(h.DataDir)
		app_error.WriteJSON(w, http.StatusOK, resp)
		return
	}

	configured := syncConfiguredMarker(h.DataDir, sqlDB)
	externalURL, _ := sqlcdb.New(sqlDB).GetSetupStatus(r.Context())
	regEnabled, _ := features.IsEnabled(r.Context(), sqlDB, features.Registration)
	empty, _ := db.UserDataEmpty(r.Context(), sqlDB)
	resp.Configured = configured
	resp.RegistrationEnabled = regEnabled
	resp.UserDataEmpty = empty
	if empty && !configured {
		resp.V1ImportCandidates = oldDBCandidates(h)
	}
	if externalURL != nil {
		resp.ExternalURL = *externalURL
	}
	app_error.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) activeRestoreJob() (backup.RestoreJob, bool) {
	if h.Backup == nil {
		return backup.RestoreJob{}, false
	}
	return h.Backup.ActiveRestoreJob()
}

func (h *Handler) Setup(w http.ResponseWriter, r *http.Request) {
	if h.Backup != nil && h.Backup.RestoreRunning() {
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_RESTORE_RUNNING")
		return
	}
	if h.Store.DB() == nil {
		app_error.WriteUnavailable(w, r, errors.New("database unavailable"))
		return
	}
	if syncConfiguredMarker(h.DataDir, h.Store.DB()) {
		app_error.WriteR(w, r, http.StatusConflict, app_error.AlreadyConfigured)
		return
	}
	if hasAdmin, err := adminUserExists(r.Context(), h.Store.DB()); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	} else if hasAdmin {
		app_error.WriteR(w, r, http.StatusConflict, app_error.AlreadyConfigured)
		return
	}

	var req setupRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}

	login := strings.TrimSpace(req.AdminLogin)
	if len(login) < 3 || len(login) > 32 {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_LOGIN_LENGTH")
		return
	}
	displayName := strings.TrimSpace(req.AdminDisplayName)
	if displayName == "" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DISPLAY_NAME_REQUIRED")
		return
	}
	if len(displayName) > 64 {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DISPLAY_NAME_LENGTH")
		return
	}
	if err := auth.ValidatePassword(req.AdminPassword, login); err != nil {
		msgKey := app_error.PasswordTooWeak
		fallback := "пароль должен содержать минимум одну букву и одну цифру и не совпадать с логином"
		if errors.Is(err, auth.ErrPasswordTooShort) {
			msgKey = app_error.PasswordTooShort
			fallback = "пароль должен быть не короче 8 символов"
		}
		app_error.WriteL(w, r, http.StatusBadRequest, app_error.ValidationError, msgKey, fallback)
		return
	}
	if req.AdminPassword != req.AdminPasswordConfirm {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError)
		return
	}

	externalURL := strings.TrimSpace(req.ExternalURL)
	if externalURL != "" && !strings.HasPrefix(externalURL, "http://") && !strings.HasPrefix(externalURL, "https://") {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_EXTERNAL_URL")
		return
	}

	hash, err := auth.HashPassword(req.AdminPassword)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	userID := uuid.NewString()
	tx, err := h.Store.DB().Begin()
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	defer func() { _ = tx.Rollback() }()

	if err := sqlcdb.New(tx).InsertUser(r.Context(), sqlcdb.InsertUserParams{
		ID:           userID,
		Login:        login,
		PasswordHash: hash,
		DisplayName:  strPtr(displayName),
		IsAdmin:      true,
		Status:       string(auth.UserStatusActive),
	}); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	if err := category_seed.SeedDefaults(r.Context(), tx, userID); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	if err := sqlcdb.New(tx).CompleteSetup(r.Context(), strPtr(externalURL)); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if err := features.SetOne(r.Context(), tx, features.Registration, req.RegistrationEnabled); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	if err := tx.Commit(); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	if err := MarkConfigured(h.DataDir); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	if err := bank.SeedIfEmpty(r.Context(), h.Store.DB()); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	settings_cache.Invalidate()

	ip := r.RemoteAddr
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		ip = strings.Split(fwd, ",")[0]
	}
	_ = h.Audit.Log("setup.complete", userID, login, strings.TrimSpace(ip), map[string]any{
		"registration_enabled": req.RegistrationEnabled,
		"external_url_set":     externalURL != "",
	})

	app_error.WriteJSON(w, http.StatusCreated, setupResponse{Message: "setup_complete"})
}

func (h *Handler) Restore(w http.ResponseWriter, r *http.Request) {
	if h.Backup == nil {
		app_error.WriteInternal(w, r, errors.New("backup service is nil"))
		return
	}
	if h.Backup.RestoreRunning() {
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_RESTORE_RUNNING")
		return
	}
	if h.Store.DB() == nil {
		app_error.WriteUnavailable(w, r, errors.New("database unavailable"))
		return
	}
	if syncConfiguredMarker(h.DataDir, h.Store.DB()) {
		app_error.WriteR(w, r, http.StatusConflict, app_error.AlreadyConfigured)
		return
	}
	if hasAdmin, err := adminUserExists(r.Context(), h.Store.DB()); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	} else if hasAdmin {
		app_error.WriteR(w, r, http.StatusConflict, app_error.AlreadyConfigured)
		return
	}

	if err := r.ParseMultipartForm(64 << 20); err != nil {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_MULTIPART")
		return
	}
	if strings.TrimSpace(r.FormValue("confirm")) != "RESTORE" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_RESTORE_CONFIRM")
		return
	}

	oldDBName := strings.TrimSpace(r.FormValue("old_db"))
	filename := oldDBName
	var (
		tmpPath    string
		oldDBPath  string
		uploadName string
	)
	if oldDBName != "" {
		path, ok := legacy.ResolveOldDB(h.DataDir, h.BackupDir, h.DBPath, oldDBName)
		if !ok {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_FILE_REQUIRED")
			return
		}
		oldDBPath = path
	} else {
		file, header, err := r.FormFile("file")
		if err != nil {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_FILE_REQUIRED")
			return
		}
		defer func() { _ = file.Close() }()
		filename = header.Filename
		uploadName = header.Filename
		saved, err := h.Backup.SaveRestoreUpload(file)
		if err != nil {
			app_error.WriteInternal(w, r, err)
			return
		}
		tmpPath = saved
	}

	ip := auth.ClientIP(r)
	job, err := h.Backup.StartRestoreJob(backup.RestoreSourceSetup, filename, func() (bool, error) {
		if tmpPath != "" {
			defer func() { _ = os.Remove(tmpPath) }()
		}
		var restoreErr error
		if oldDBPath != "" {
			restoreErr = legacy.ImportSQLiteFile(context.Background(), h.Store.DB(), oldDBPath)
		} else {
			restoreErr = restoreSaved(h, tmpPath, uploadName)
		}
		if restoreErr != nil {
			return false, restoreErr
		}
		configured := syncConfiguredMarker(h.DataDir, h.Store.DB())
		_ = h.Audit.Log("setup.restore", "", "", ip, map[string]any{
			"filename":   filename,
			"configured": configured,
		})
		return configured, nil
	})
	if err != nil {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
		if errors.Is(err, backup.ErrRestoreRunning) {
			app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_RESTORE_RUNNING")
			return
		}
		if errors.Is(err, backup.ErrBackupRunning) {
			app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_BACKUP_RUNNING")
			return
		}
		app_error.WriteInternal(w, r, err)
		return
	}

	app_error.WriteJSON(w, http.StatusAccepted, job)
}

// If PostgreSQL is already configured but the v2 marker is missing (e.g. setup
// failed after commit), the marker is recreated — same as SyncMarkerFromDB on startup.
func syncConfiguredMarker(dataDir string, sqlDB *sql.DB) bool {
	if IsConfigured(dataDir) {
		return true
	}
	configured, err := db.IsConfigured(sqlDB)
	if err != nil || !configured {
		return false
	}
	_ = MarkConfigured(dataDir)
	return true
}

func adminUserExists(ctx context.Context, sqlDB *sql.DB) (bool, error) {
	n, err := sqlcdb.New(sqlDB).CountAdminUsers(ctx)
	return n > 0, err
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func oldDBCandidates(h *Handler) []legacy.OldDBFile {
	files := legacy.FindOldDB(h.DataDir, h.BackupDir, h.DBPath)
	out := make([]legacy.OldDBFile, 0, len(files))
	for _, f := range files {
		out = append(out, legacy.OldDBFile{Filename: f.Filename})
	}
	return out
}

func restoreSaved(h *Handler, tmpPath, filename string) error {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".db":
		return legacy.ImportSQLiteFile(context.Background(), h.Store.DB(), tmpPath)
	case ".dump", ".sql":
		return h.Backup.RestoreFile(tmpPath)
	default:
		return fmt.Errorf("unsupported restore file")
	}
}
