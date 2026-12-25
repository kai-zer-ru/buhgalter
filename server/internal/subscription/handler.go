package subscription

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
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

type upsertRequest struct {
	Name           string   `json:"name"`
	Amount         string   `json:"amount"`
	Description    *string  `json:"description"`
	Icon           *string  `json:"icon"`
	WebsiteURL     *string  `json:"website_url"`
	WalletID       string   `json:"wallet_id"`
	Period         string   `json:"period"`
	Weekday        *int64   `json:"weekday"`
	DayOfMonth     *int64   `json:"day_of_month"`
	StartDate      string   `json:"start_date"`
	TimeLocal      string   `json:"time_local"`
	Active         *bool    `json:"active"`
	UpcomingRunAts []string `json:"upcoming_run_ats"`
	AttachTxID     *string  `json:"attach_transaction_id"`
}

type convertRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Icon        *string `json:"icon"`
	WebsiteURL  *string `json:"website_url"`
}

type attachRequest struct {
	IDs []string `json:"ids"`
}

type previewUpcomingRequest struct {
	Period     string `json:"period"`
	Weekday    *int64 `json:"weekday"`
	DayOfMonth *int64 `json:"day_of_month"`
	StartDate  string `json:"start_date"`
	TimeLocal  string `json:"time_local"`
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

func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	days := 14
	if v := r.URL.Query().Get("upcoming_days"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			days = n
		}
	}
	sum, err := SummaryForUser(r.Context(), h.Store.DB(), info.User.ID, days)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, sum)
}

func (h *Handler) PreviewUpcoming(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req previewUpcomingRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	startDate, err := time_util.ParseUTC(req.StartDate)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, "некорректная дата старта")
		return
	}
	timeLocal := strings.TrimSpace(req.TimeLocal)
	if timeLocal == "" {
		timeLocal = "08:00"
	}
	tz, err := userTimezone(r.Context(), h.Store.DB(), info.User.ID)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	dates, err := ComputeUpcomingPreview(Input{
		Period: req.Period, Weekday: req.Weekday, DayOfMonth: req.DayOfMonth,
		StartDate: startDate, TimeLocal: timeLocal,
	}, tz, time_util.NowUTC())
	if writeSubError(w, r, err) {
		return
	}
	app_error.WriteJSON(w, http.StatusOK, map[string]any{"upcoming_run_ats": dates})
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req upsertRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	in, err := parseInput(req)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	ownerID, err := scope.PrincipalForWallet(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), in.WalletID)
	if err != nil {
		if errors.Is(err, scope.ErrNotFound) {
			writeSubError(w, r, ErrInvalidWallet)
			return
		}
		app_error.WriteInternal(w, r, err)
		return
	}
	item, err := Create(r.Context(), h.Store.DB(), ownerID, in)
	if writeSubError(w, r, err) {
		return
	}
	if req.AttachTxID != nil && *req.AttachTxID != "" {
		_, _ = AttachTransactions(r.Context(), h.Store.DB(), ownerID, item.ID, []string{*req.AttachTxID})
		item, _ = getByID(r.Context(), h.Store.DB(), ownerID, item.ID)
	}
	_ = h.Audit.Log("subscription.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"id": item.ID})
	app_error.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req upsertRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	in, err := parseInput(req)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	existing, err := getByIDForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id)
	if writeSubError(w, r, err) {
		return
	}
	item, err := Update(r.Context(), h.Store.DB(), existing.OwnerUserID, id, in)
	if writeSubError(w, r, err) {
		return
	}
	_ = h.Audit.Log("subscription.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"id": id})
	app_error.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	existing, err := getByIDForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id)
	if writeSubError(w, r, err) {
		return
	}
	if writeSubError(w, r, Delete(r.Context(), h.Store.DB(), existing.OwnerUserID, id)) {
		return
	}
	_ = h.Audit.Log("subscription.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"id": id})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Attach(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req attachRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	if len(req.IDs) == 0 {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_INVALID_JSON")
		return
	}
	existing, err := getByIDForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id)
	if writeSubError(w, r, err) {
		return
	}
	res, err := AttachTransactions(r.Context(), h.Store.DB(), existing.OwnerUserID, id, req.IDs)
	if writeSubError(w, r, err) {
		return
	}
	app_error.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) Candidates(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	q := r.URL.Query()
	f := CandidateFilter{
		Mode:  q.Get("mode"),
		Query: q.Get("q"),
	}
	if v := q.Get("wallet_id"); v != "" {
		f.WalletID = &v
	}
	if v := q.Get("amount_min"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			f.AmountMin = &n
		}
	}
	if v := q.Get("amount_max"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			f.AmountMax = &n
		}
	}
	if v := q.Get("date_from"); v != "" {
		f.DateFrom = &v
	}
	if v := q.Get("date_to"); v != "" {
		f.DateTo = &v
	}
	if v := q.Get("min_score"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			f.MinScore = n
		}
	}
	if v := q.Get("ref_description"); v != "" {
		f.RefDescription = &v
	}
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			f.Limit = n
		}
	}
	if v := q.Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			f.Offset = n
		}
	}
	res, err := ListCandidates(r.Context(), h.Store.DB(), info.User.ID, id, f)
	if writeSubError(w, r, err) {
		return
	}
	app_error.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) ConvertFromRecurring(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	recurringID := chi.URLParam(r, "recurring_id")
	var req convertRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	res, err := ConvertFromRecurring(r.Context(), h.Store.DB(), info.User.ID, recurringID, req.Name, req.Description, req.Icon, req.WebsiteURL)
	if writeSubError(w, r, err) {
		return
	}
	_ = h.Audit.Log("subscription.convert_recurring", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{
		"subscription_id": res.Subscription.ID, "recurring_id": recurringID,
	})
	app_error.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) E2ERunNow(w http.ResponseWriter, r *http.Request) {
	if os.Getenv("BUHGALTER_E2E") != "1" {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	ctx := r.Context()
	past := time_util.FormatUTC(time_util.NowUTC().Add(-time.Minute))
	sub, err := getByID(ctx, h.Store.DB(), info.User.ID, id)
	if err != nil {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	t0 := time_util.NowUTC().Add(-time.Minute)
	upcoming := []string{
		time_util.FormatUTC(t0),
		time_util.FormatUTC(t0.Add(24 * time.Hour)),
		time_util.FormatUTC(t0.Add(48 * time.Hour)),
	}
	encoded, err := encodeUpcoming(upcoming)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	_, _ = sqlcdb.New(h.Store.DB()).MarkSubscriptionRan(ctx, sqlcdb.MarkSubscriptionRanParams{
		NextRunAt: past, UpcomingRunAts: encoded, LastRunAt: sub.LastRunAt,
		SubcategoryID: sub.SubcategoryID, UpdatedAt: time_util.FormatUTC(time_util.NowUTC()),
		ID: id, UserID: info.User.ID,
	})
	tz, err := sqlcdb.New(h.Store.DB()).GetUserTimezone(ctx, info.User.ID)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if tz == "" {
		tz = "Europe/Moscow"
	}
	applied, err := ApplyDue(ctx, h.Store.DB(), info.User.ID, time_util.NowUTC(), tz)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, map[string]any{"applied": applied})
}

func parseInput(req upsertRequest) (Input, error) {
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
		Name: req.Name, Amount: amount, Description: req.Description, Icon: req.Icon,
		WebsiteURL: req.WebsiteURL, WalletID: req.WalletID, Period: req.Period,
		Weekday: req.Weekday, DayOfMonth: req.DayOfMonth, StartDate: startDate,
		TimeLocal: timeLocal, Active: active, UpcomingRunAts: req.UpcomingRunAts,
	}, nil
}

func writeSubError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrRecurringNotFound):
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
	case errors.Is(err, ErrInvalidName), errors.Is(err, ErrInvalidAmount), errors.Is(err, ErrInvalidPeriod),
		errors.Is(err, ErrInvalidWeekday), errors.Is(err, ErrInvalidDay), errors.Is(err, ErrInvalidTime),
		errors.Is(err, ErrInvalidURL), errors.Is(err, ErrInvalidType), errors.Is(err, ErrInvalidUpcoming):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "VALIDATION_ERROR")
	case errors.Is(err, ErrInvalidWallet):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_NOT_FOUND")
	case errors.Is(err, ErrWalletArchived):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_ARCHIVED")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}
