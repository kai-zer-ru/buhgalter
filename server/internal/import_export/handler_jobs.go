package import_export

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/api_cache"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/realtime"
)

func (h *Handler) CreateJob(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	opts, filename, data, err := parseImportRequest(r)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	opts.Confirm = true
	opts.IdempotencyKey = strings.TrimSpace(r.Header.Get("Idempotency-Key"))

	job, err := CreateImportJobRecord(r.Context(), h.Store.DB(), info.User.ID, filename)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("import.job.create", info.User.ID, info.User.Login, ip, map[string]any{
		"filename": filename,
		"job_id":   job.ID,
	})

	go h.RunImportJob(job.ID, info.User.ID, info.User.Login, ip, filename, data, opts)

	app_error.WriteJSON(w, http.StatusAccepted, job)
}

func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	jobID := strings.TrimSpace(chi.URLParam(r, "id"))
	if jobID == "" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_JOB_ID")
		return
	}

	job, err := GetImportJobRecord(r.Context(), h.Store.DB(), info.User.ID, jobID)
	if IsNotFound(err) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if isSQLiteBusyError(err) {
		app_error.WriteUnavailable(w, r, err)
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, job)
}

func (h *Handler) RunImportJob(
	jobID string,
	userID string,
	login string,
	ip string,
	filename string,
	data []byte,
	opts ImportOptions,
) {
	ctx := context.Background()
	if err := SetImportJobRunning(ctx, h.Store.DB(), userID, jobID); err != nil {
		if h.Logger != nil {
			h.Logger.Error("import job set running failed", "job_id", jobID, "err", err)
		}
	}

	report, err := ImportWithProgress(
		ctx,
		h.Store.DB(),
		userID,
		filename,
		data,
		opts,
		func(progress Report) {
			if err := SetImportJobProgress(ctx, h.Store.DB(), userID, jobID, progress); err != nil && h.Logger != nil {
				h.Logger.Warn("import job progress update failed", "job_id", jobID, "err", err)
			}
			publishImportProgress(userID, jobID, progress)
		},
	)
	if err != nil {
		_ = SetImportJobFailed(ctx, h.Store.DB(), userID, jobID, err)
		errMsg := err.Error()
		realtime.Publish(userID, realtime.NewImportFailed(jobID, errMsg))
		if h.Cache != nil {
			h.Cache.InvalidateUserHints(userID, api_cache.LedgerHints())
		}
		_ = h.Audit.Log("import.job.failed", userID, login, ip, map[string]any{
			"filename": filename,
			"job_id":   jobID,
			"error":    errMsg,
		})
		if h.Logger != nil {
			h.Logger.Warn("import job failed", "job_id", jobID, "err", err)
		}
		return
	}

	if err := SetImportJobDone(ctx, h.Store.DB(), userID, jobID, report); err != nil {
		if h.Logger != nil {
			h.Logger.Error("import job set done failed", "job_id", jobID, "err", err)
		}
		return
	}
	publishImportDone(userID, jobID, report)
	if h.Cache != nil {
		h.Cache.InvalidateUserHints(userID, api_cache.LedgerHints())
	}
	_ = h.Audit.Log("import.job.done", userID, login, ip, map[string]any{
		"filename":             filename,
		"job_id":               jobID,
		"total_rows":           report.TotalRows,
		"created_transactions": report.CreatedTransactions,
		"skipped_duplicates":   report.SkippedDuplicates,
	})
}

func publishImportProgress(userID, jobID string, report Report) {
	raw, err := json.Marshal(report)
	if err != nil {
		return
	}
	realtime.Publish(userID, realtime.NewImportProgress(jobID, raw))
}

func publishImportDone(userID, jobID string, report Report) {
	raw, err := json.Marshal(report)
	if err != nil {
		realtime.Publish(userID, realtime.NewImportDone(jobID, nil))
		return
	}
	realtime.Publish(userID, realtime.NewImportDone(jobID, raw))
}
