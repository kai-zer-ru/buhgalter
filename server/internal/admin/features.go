package admin

import (
	"database/sql"
	"net/http"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/features"
	"github.com/kai-zer-ru/buhgalter/internal/receipt"
)

type adminFlagItem struct {
	Key            string `json:"key"`
	Enabled        bool   `json:"enabled"`
	TitleKey       string `json:"title_key"`
	DescriptionKey string `json:"description_key"`
	DefaultEnabled bool   `json:"default_enabled"`
}

func (h *Handler) GetFeaturesSnapshot(w http.ResponseWriter, r *http.Request) {
	snap, err := features.Snapshot(r.Context(), h.Store.DB())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if err := enrichReceiptScannerSnapshot(r, h.Store.DB(), snap); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, snap)
}

func enrichReceiptScannerSnapshot(r *http.Request, db *sql.DB, snap map[string]bool) error {
	configured, err := receipt.APIConfigured(r.Context(), db)
	if err != nil {
		return err
	}
	snap["receipt_api_token_set"] = configured
	return nil
}

func (h *Handler) GetFeatures(w http.ResponseWriter, r *http.Request) {
	snap, err := features.Snapshot(r.Context(), h.Store.DB())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	items := make([]adminFlagItem, 0, len(features.Registry))
	for _, f := range features.Registry {
		items = append(items, adminFlagItem{
			Key:            f.Key,
			Enabled:        snap[f.Key],
			TitleKey:       f.TitleKey,
			DescriptionKey: f.DescriptionKey,
			DefaultEnabled: f.DefaultEnabled,
		})
	}
	app_error.WriteJSON(w, http.StatusOK, items)
}

func (h *Handler) PutFeatures(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}

	var req map[string]bool
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	if len(req) == 0 {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_FEATURES_EMPTY")
		return
	}
	for key := range req {
		if !features.IsKnown(key) {
			app_error.WriteField(w, http.StatusBadRequest, app_error.ValidationError, "unknown feature flag", "features")
			return
		}
	}

	if err := features.SetMany(r.Context(), h.Store.DB(), req); err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	ip := auth.ClientIP(r)
	_ = h.Audit.Log("admin.features.update", info.User.ID, info.User.Login, ip, map[string]any{
		"updates": req,
	})

	snap, err := features.Snapshot(r.Context(), h.Store.DB())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, snap)
}
