package recurring

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/money"
	"github.com/kai-zer-ru/buhgalter/internal/scope"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

type Handler struct {
	Store *db.Handle
	Audit *audit.Logger
}

type CreateRequest struct {
	Type          string  `json:"type"`
	Amount        string  `json:"amount"`
	Description   *string `json:"description"`
	WalletID      string  `json:"wallet_id"`
	CategoryID    string  `json:"category_id"`
	SubcategoryID *string `json:"subcategory_id"`
	Period        string  `json:"period"`
	Weekday       *int64  `json:"weekday"`
	DayOfMonth    *int64  `json:"day_of_month"`
	StartDate     string  `json:"start_date"`
	TimeLocal     string  `json:"time_local"`
	Active        *bool   `json:"active"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	items, err := ListForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	for i := range items {
		items[i].Scope = scope.WalletScope(info.Scope, items[i].OwnerUserID)
	}
	app_error.WriteJSON(w, http.StatusOK, items)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req CreateRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	in, err := ParseInput(req)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	ownerID, err := scope.PrincipalForWallet(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), in.WalletID)
	if err != nil {
		if errors.Is(err, scope.ErrNotFound) {
			writeRecurringError(w, r, ErrInvalidWallet)
			return
		}
		app_error.WriteInternal(w, r, err)
		return
	}
	item, err := Create(r.Context(), h.Store.DB(), ownerID, in)
	if writeRecurringError(w, r, err) {
		return
	}
	_ = h.Audit.Log("recurring.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"id": item.ID})
	app_error.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req CreateRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	in, err := ParseInput(req)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	existing, err := getByIDForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id)
	if writeRecurringError(w, r, err) {
		return
	}
	item, err := Update(r.Context(), h.Store.DB(), existing.OwnerUserID, id, in)
	if writeRecurringError(w, r, err) {
		return
	}
	_ = h.Audit.Log("recurring.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"id": item.ID})
	app_error.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	existing, err := getByIDForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	} else if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if err := Delete(r.Context(), h.Store.DB(), existing.OwnerUserID, id); errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	} else if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	_ = h.Audit.Log("recurring.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"id": id})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) E2ERunNow(w http.ResponseWriter, r *http.Request) {
	if os.Getenv("BUHGALTER_E2E") != "1" {
		http.NotFound(w, r)
		return
	}
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	ctx := r.Context()
	past := time_util.FormatUTC(time_util.NowUTC().Add(-time.Hour))
	n, err := sqlcdb.New(h.Store.DB()).SetRecurringOperationNextRunAt(ctx, sqlcdb.SetRecurringOperationNextRunAtParams{
		NextRunAt: past,
		ID:        id,
		UserID:    info.User.ID,
	})
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if n == 0 {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	tz, err := userTimezone(ctx, h.Store.DB(), info.User.ID)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	applied, err := ApplyDue(ctx, h.Store.DB(), info.User.ID, time_util.NowUTC(), tz)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, map[string]any{"applied": applied})
}

func ParseInput(req CreateRequest) (Input, error) {
	amount, err := money.ParseRubles(req.Amount)
	if err != nil || amount <= 0 {
		return Input{}, errors.New("некорректная сумма")
	}
	startDate, err := time_util.ParseUTC(req.StartDate)
	if err != nil {
		return Input{}, errors.New("некорректная дата старта")
	}
	timeLocal := strings.TrimSpace(req.TimeLocal)
	if timeLocal == "" {
		timeLocal = "08:00"
	}
	active := true
	if req.Active != nil {
		active = *req.Active
	}
	return Input{
		Type:          req.Type,
		Amount:        amount,
		Description:   req.Description,
		WalletID:      req.WalletID,
		CategoryID:    req.CategoryID,
		SubcategoryID: req.SubcategoryID,
		Period:        req.Period,
		Weekday:       req.Weekday,
		DayOfMonth:    req.DayOfMonth,
		StartDate:     startDate,
		TimeLocal:     timeLocal,
		Active:        active,
	}, nil
}

func writeRecurringError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
	case errors.Is(err, ErrInvalidType):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TX_TYPE")
	case errors.Is(err, ErrInvalidAmount):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TX_AMOUNT_POSITIVE")
	case errors.Is(err, ErrInvalidPeriod), errors.Is(err, ErrInvalidWeekday), errors.Is(err, ErrInvalidDay), errors.Is(err, ErrInvalidTime):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "VALIDATION_ERROR")
	case errors.Is(err, ErrInvalidWallet):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_NOT_FOUND")
	case errors.Is(err, ErrWalletArchived):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_ARCHIVED")
	case errors.Is(err, ErrInvalidCategory):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_NOT_FOUND")
	case errors.Is(err, ErrInvalidSub):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_SUBCATEGORY_NOT_FOUND")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}
