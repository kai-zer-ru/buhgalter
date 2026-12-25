package backup

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
)

type Handler struct {
	Service    *Service
	Audit      *audit.Logger
	RestoreHub *RestoreHub
}

type settingsRequest struct {
	BackupEnabled   bool   `json:"backup_enabled"`
	BackupTime      string `json:"backup_time"`
	BackupRetention int    `json:"backup_retention"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	files, err := h.Service.List()
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, files)
}

func (h *Handler) DownloadCurrent(w http.ResponseWriter, r *http.Request) {
	path, err := h.Service.LatestPath()
	if err != nil {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	h.serveFile(w, r, path, filepath.Base(path))
}

func (h *Handler) Download(w http.ResponseWriter, r *http.Request) {
	filename := chi.URLParam(r, "filename")
	path, err := h.Service.PathFor(filename)
	if err != nil {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	h.serveFile(w, r, path, filename)
}

func (h *Handler) serveFile(w http.ResponseWriter, r *http.Request, path, filename string) {
	info, _ := auth.FromContext(r.Context())
	ip := auth.ClientIP(r)
	_ = h.Audit.Log("backup.download", info.User.ID, info.User.Login, ip, map[string]any{
		"filename": filename,
	})

	w.Header().Set("Content-Disposition", "attachment; filename="+filename)
	http.ServeFile(w, r, path)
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
	if req.BackupTime == "" {
		req.BackupTime = "03:00"
	}
	if _, err := time.Parse("15:04", req.BackupTime); err != nil {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_BACKUP_TIME")
		return
	}

	if err := h.Service.UpdateSettings(req.BackupEnabled, req.BackupTime, req.BackupRetention); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("backup.settings.update", info.User.ID, info.User.Login, ip, map[string]any{
		"backup_enabled":   req.BackupEnabled,
		"backup_time":      req.BackupTime,
		"backup_retention": req.BackupRetention,
	})

	settings, _ := h.Service.GetSettings()
	app_error.WriteJSON(w, http.StatusOK, settings)
}

func (h *Handler) Run(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	job, err := h.Service.StartManualJob(info.User.ID)
	if errors.Is(err, ErrBackupRunning) {
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_BACKUP_RUNNING")
		return
	}
	if errors.Is(err, ErrRestoreRunning) {
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_RESTORE_RUNNING")
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("backup.run", info.User.ID, info.User.Login, ip, map[string]any{
		"job_id": job.ID,
		"manual": true,
	})

	app_error.WriteJSON(w, http.StatusAccepted, job)
}

func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.Require(w, r); !ok {
		return
	}
	id := chi.URLParam(r, "id")
	job, ok := h.Service.GetJob(id)
	if !ok {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, job)
}

func (h *Handler) GetCurrentJob(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.Require(w, r); !ok {
		return
	}
	job, ok := h.Service.ActiveJob()
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, job)
}

func (h *Handler) Restore(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	if h.Service.RestoreRunning() {
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_RESTORE_RUNNING")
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

	file, header, err := r.FormFile("file")
	if err != nil {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_FILE_REQUIRED")
		return
	}
	defer func() { _ = file.Close() }()

	name := strings.ToLower(header.Filename)
	if strings.HasSuffix(name, ".db") {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DB_FILE_REQUIRED")
		return
	}
	if !strings.HasSuffix(name, ".dump") && !strings.HasSuffix(name, ".sql") {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DB_FILE_REQUIRED")
		return
	}

	tmpPath, err := h.Service.SaveRestoreUpload(file)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	filename := header.Filename
	userID := info.User.ID
	login := info.User.Login
	ip := auth.ClientIP(r)
	job, err := h.Service.StartRestoreJob(RestoreSourceAdmin, filename, func() (bool, error) {
		defer func() { _ = os.Remove(tmpPath) }()
		if err := h.Service.RestoreFile(tmpPath); err != nil {
			return false, err
		}
		_ = h.Audit.Log("backup.restore", userID, login, ip, map[string]any{
			"filename": filename,
		})
		return true, nil
	})
	if err != nil {
		_ = os.Remove(tmpPath)
		writeRestoreStartError(w, r, err)
		return
	}

	app_error.WriteJSON(w, http.StatusAccepted, job)
}

func (h *Handler) GetCurrentRestoreJob(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.Service == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	job, ok := h.Service.ActiveRestoreJob()
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, job)
}

func (h *Handler) GetRestoreJob(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.Service == nil {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	id := chi.URLParam(r, "id")
	job, ok := h.Service.GetRestoreJob(id)
	if !ok {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, job)
}

func (h *Handler) RestoreWS(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.RestoreHub == nil {
		app_error.WriteUnavailable(w, r, errors.New("restore hub is nil"))
		return
	}
	var snapshot *RestoreJob
	if h.Service != nil {
		if job, ok := h.Service.ActiveRestoreJob(); ok {
			snapshot = &job
		} else if job, ok := h.Service.LastRestoreJob(); ok {
			snapshot = &job
		}
	}
	h.RestoreHub.ServeHTTP(w, r, snapshot)
}

func writeRestoreStartError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrRestoreRunning) {
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_RESTORE_RUNNING")
		return
	}
	if errors.Is(err, ErrBackupRunning) {
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_BACKUP_RUNNING")
		return
	}
	app_error.WriteInternal(w, r, err)
}

func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.Service.GetSettings()
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, settings)
}
