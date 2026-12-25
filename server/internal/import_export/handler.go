package import_export

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/kai-zer-ru/buhgalter/internal/api_cache"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
)

type Handler struct {
	Store  *db.Handle
	Audit  *audit.Logger
	Logger *slog.Logger
	Cache  *api_cache.Cache
}

func (h *Handler) Headers(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.Require(w, r); !ok {
		return
	}
	_, filename, data, err := parseImportRequest(r)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	table, err := ParseFile(filename, data)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	app_error.WriteJSON(w, http.StatusOK, map[string]any{"headers": table.Headers})
}

func (h *Handler) Preview(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	opts, filename, data, err := parseImportRequest(r)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	opts.Confirm = false

	report, err := Preview(r.Context(), h.Store.DB(), info.User.ID, filename, data, opts)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	app_error.WriteJSON(w, http.StatusOK, report)
}

func (h *Handler) Import(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	opts, filename, data, err := parseImportRequest(r)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	if !opts.Confirm {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_IMPORT_CONFIRM")
		return
	}
	opts.IdempotencyKey = strings.TrimSpace(r.Header.Get("Idempotency-Key"))

	report, err := Import(r.Context(), h.Store.DB(), info.User.ID, filename, data, opts)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("import.commit", info.User.ID, info.User.Login, ip, map[string]any{
		"filename":             filename,
		"total_rows":           report.TotalRows,
		"created_transactions": report.CreatedTransactions,
		"skipped_duplicates":   report.SkippedDuplicates,
	})

	app_error.WriteJSON(w, http.StatusOK, report)
}

func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	filters := ExportFilters{
		From:       strings.TrimSpace(q.Get("from")),
		To:         strings.TrimSpace(q.Get("to")),
		WalletID:   strings.TrimSpace(q.Get("wallet_id")),
		CategoryID: strings.TrimSpace(q.Get("category_id")),
		Format:     strings.TrimSpace(q.Get("format")),
	}

	displayName := info.User.DisplayName
	if displayName == "" {
		displayName = info.User.Login
	}

	data, filename, err := ExportCSV(r.Context(), h.Store.DB(), info.User.ID, displayName, filters)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("export.csv", info.User.ID, info.User.Login, ip, map[string]any{
		"from": filters.From, "to": filters.To, "wallet_id": filters.WalletID, "format": filters.Format,
	})

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func parseImportRequest(r *http.Request) (ImportOptions, string, []byte, error) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		return ImportOptions{}, "", nil, err
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return ImportOptions{}, "", nil, err
	}
	defer func() { _ = file.Close() }()

	data, err := ReadAll(file, 32<<20)
	if err != nil {
		return ImportOptions{}, "", nil, err
	}

	opts := ImportOptions{
		Preset:          strings.TrimSpace(r.FormValue("preset")),
		Deduplicate:     parseBool(r.FormValue("deduplicate"), true),
		AutoSubcategory: parseBool(r.FormValue("auto_subcategory"), true),
		Confirm:         parseBool(r.FormValue("confirm"), false),
	}
	if opts.Preset == "" {
		opts.Preset = "cubux"
	}
	if cm := strings.TrimSpace(r.FormValue("column_map")); cm != "" {
		if err := json.Unmarshal([]byte(cm), &opts.ColumnMap); err != nil {
			return ImportOptions{}, "", nil, err
		}
	}
	if am := strings.TrimSpace(r.FormValue("wallet_map")); am != "" {
		if err := json.Unmarshal([]byte(am), &opts.WalletMap); err != nil {
			return ImportOptions{}, "", nil, err
		}
	}
	if cm := strings.TrimSpace(r.FormValue("category_map")); cm != "" {
		if err := json.Unmarshal([]byte(cm), &opts.CategoryMap); err != nil {
			return ImportOptions{}, "", nil, err
		}
	}
	if sm := strings.TrimSpace(r.FormValue("subcategory_map")); sm != "" {
		if err := json.Unmarshal([]byte(sm), &opts.SubcategoryMap); err != nil {
			return ImportOptions{}, "", nil, err
		}
	}
	return opts, header.Filename, data, nil
}

func parseBool(s string, def bool) bool {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return def
	}
	v, err := strconv.ParseBool(s)
	if err != nil {
		return def
	}
	return v
}
