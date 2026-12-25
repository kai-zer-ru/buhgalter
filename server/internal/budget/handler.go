package budget

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/money"
	"github.com/kai-zer-ru/buhgalter/internal/scope"
	"github.com/kai-zer-ru/buhgalter/internal/wallet"
)

type Handler struct {
	Store *db.Handle
	Audit *audit.Logger
}

type upsertRequest struct {
	Name           string  `json:"name"`
	Scope          string  `json:"scope"`
	CategoryID     *string `json:"category_id"`
	SubcategoryID  *string `json:"subcategory_id"`
	Amount         string  `json:"amount"`
	WalletID       *string `json:"wallet_id"`
	AlertAtPercent *int64  `json:"alert_at_percent"`
	IsActive       *bool   `json:"is_active"`
	CopyForward    *bool   `json:"copy_forward"`
	Currency       *string `json:"currency,omitempty"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	month := r.URL.Query().Get("month")
	items, err := ListForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), month)
	if writeBudgetError(w, r, err) {
		return
	}
	app_error.WriteJSON(w, http.StatusOK, items)
}

func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	month := r.URL.Query().Get("month")
	result, err := SummaryForOwners(r.Context(), h.Store.DB(), info.User.ID, info.Scope.OwnerIDs(), month)
	if writeBudgetError(w, r, err) {
		return
	}
	available, err := wallet.ActiveCurrenciesOwned(r.Context(), h.Store.DB(), info.User.ID, info.Scope.OwnerIDs())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	result.AvailableCurrencies = available
	if raw := strings.TrimSpace(r.URL.Query().Get("currency")); raw != "" {
		code, err := money.ParseQueryCurrency(raw, "")
		if err != nil {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CURRENCY")
			return
		}
		filtered := make([]SummaryItem, 0, len(result.Items))
		for _, item := range result.Items {
			if item.Currency == code {
				filtered = append(filtered, item)
			}
		}
		result.Items = filtered
	}
	app_error.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) SpentPreview(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	result, err := PreviewSpent(r.Context(), h.Store.DB(), info.User.ID, SpentPreviewInput{
		Month:         q.Get("month"),
		Scope:         q.Get("scope"),
		CategoryID:    optionalQuery(q.Get("category_id")),
		SubcategoryID: optionalQuery(q.Get("subcategory_id")),
		WalletID:      optionalQuery(q.Get("wallet_id")),
		Currency:      q.Get("currency"),
	})
	if writeBudgetError(w, r, err) {
		return
	}
	app_error.WriteJSON(w, http.StatusOK, result)
}

func optionalQuery(v string) *string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	return &v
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
	month, err := resolveMonth(r.Context(), h.Store.DB(), info.User.ID, r.URL.Query().Get("month"))
	if err != nil {
		writeBudgetError(w, r, err)
		return
	}
	in.Month = month
	ownerID := info.User.ID
	if in.WalletID != nil && strings.TrimSpace(*in.WalletID) != "" {
		oid, err := scope.PrincipalForWallet(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), strings.TrimSpace(*in.WalletID))
		if err != nil {
			if errors.Is(err, scope.ErrNotFound) {
				writeBudgetError(w, r, ErrInvalidWallet)
				return
			}
			app_error.WriteInternal(w, r, err)
			return
		}
		ownerID = oid
	}
	item, err := Create(r.Context(), h.Store.DB(), ownerID, in)
	if writeBudgetError(w, r, err) {
		return
	}
	_ = h.Audit.Log("budget.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"id": item.ID})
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
	month := r.URL.Query().Get("month")
	existing, err := GetForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id)
	if writeBudgetError(w, r, err) {
		return
	}
	item, err := Update(r.Context(), h.Store.DB(), existing.OwnerUserID, id, in, month)
	if writeBudgetError(w, r, err) {
		return
	}
	_ = h.Audit.Log("budget.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"id": item.ID})
	app_error.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	existing, err := GetForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id)
	if writeBudgetError(w, r, err) {
		return
	}
	if err := Delete(r.Context(), h.Store.DB(), existing.OwnerUserID, id); writeBudgetError(w, r, err) {
		return
	}
	_ = h.Audit.Log("budget.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"id": id})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) CopyNext(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	existing, err := GetForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id)
	if writeBudgetError(w, r, err) {
		return
	}
	item, err := CopyToNextMonth(r.Context(), h.Store.DB(), existing.OwnerUserID, id)
	if writeBudgetError(w, r, err) {
		return
	}
	_ = h.Audit.Log("budget.copy_next", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"id": item.ID, "from": id})
	app_error.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) CopyFromPrevious(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	month := r.URL.Query().Get("month")
	items, err := CopyFromPreviousMonth(r.Context(), h.Store.DB(), info.User.ID, month)
	if writeBudgetError(w, r, err) {
		return
	}
	_ = h.Audit.Log("budget.copy_from_previous", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"month": month, "count": len(items)})
	app_error.WriteJSON(w, http.StatusCreated, map[string]any{"items": items})
}

func parseInput(req upsertRequest) (Input, error) {
	amount, err := money.ParseRubles(req.Amount)
	if err != nil || amount <= 0 {
		return Input{}, errors.New("некорректная сумма")
	}
	alertAt := int64(90)
	if req.AlertAtPercent != nil {
		alertAt = *req.AlertAtPercent
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	copyForward := false
	if req.CopyForward != nil {
		copyForward = *req.CopyForward
	}
	name := strings.TrimSpace(req.Name)
	currency := ""
	if req.Currency != nil {
		currency = money.Normalize(*req.Currency)
	}
	return Input{
		Name:           name,
		Scope:          req.Scope,
		CategoryID:     req.CategoryID,
		SubcategoryID:  req.SubcategoryID,
		Amount:         amount,
		WalletID:       req.WalletID,
		CopyForward:    copyForward,
		AlertAtPercent: alertAt,
		IsActive:       active,
		Currency:       currency,
	}, nil
}

func writeBudgetError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
	case errors.Is(err, ErrDuplicateActive):
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "ERR_BUDGET_DUPLICATE")
	case errors.Is(err, ErrNothingToCopy):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_BUDGET_NOTHING_TO_COPY")
	case errors.Is(err, ErrInvalidScope):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_BUDGET_SCOPE")
	case errors.Is(err, ErrInvalidAmount):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TX_AMOUNT_POSITIVE")
	case errors.Is(err, ErrInvalidMonth):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_BUDGET_MONTH")
	case errors.Is(err, ErrInvalidCategory):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_NOT_FOUND")
	case errors.Is(err, ErrInvalidSub):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_SUBCATEGORY_NOT_FOUND")
	case errors.Is(err, ErrInvalidWallet):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_NOT_FOUND")
	case errors.Is(err, ErrWalletArchived):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_ARCHIVED")
	case errors.Is(err, ErrInvalidCurrency):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CURRENCY")
	case errors.Is(err, ErrCurrencyImmutable):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_BUDGET_CURRENCY_IMMUTABLE")
	case errors.Is(err, ErrCurrencyMismatch):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CURRENCY_MISMATCH")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}
