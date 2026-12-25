package ui

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	uilocales "github.com/kai-zer-ru/buhgalter/ui_locales"
)

type I18nResponse struct {
	Version  string            `json:"version"`
	Lang     string            `json:"lang"`
	Messages map[string]string `json:"messages"`
}

var (
	catalogOnce sync.Once
	catalogs    map[string]map[string]string
	catalogErr  error
)

func loadCatalogs() {
	catalogOnce.Do(func() {
		catalogs = make(map[string]map[string]string, 2)
		for _, lang := range []string{"ru", "en"} {
			raw, err := uilocales.Files.ReadFile(lang + ".json")
			if err != nil {
				catalogErr = err
				return
			}
			var messages map[string]string
			if err := json.Unmarshal(raw, &messages); err != nil {
				catalogErr = err
				return
			}
			catalogs[lang] = messages
		}
	})
}

func (h *Handler) I18n(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.Require(w, r); !ok {
		return
	}

	lang := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "lang")))
	if lang != "ru" && lang != "en" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_LANGUAGE")
		return
	}

	loadCatalogs()
	if catalogErr != nil {
		app_error.WriteInternal(w, r, catalogErr)
		return
	}
	messages := catalogs[lang]
	if messages == nil {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}

	version := h.Version
	if version == "" {
		version = "0.0.0"
	}
	app_error.WriteJSON(w, http.StatusOK, I18nResponse{
		Version:  version,
		Lang:     lang,
		Messages: messages,
	})
}
