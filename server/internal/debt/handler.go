package debt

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
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

type Handler struct {
	Store *db.Handle
	Audit *audit.Logger
}

type createDebtorRequest struct {
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

type updateDebtorRequest struct {
	Name string `json:"name"`
}

type createDebtRequest struct {
	DebtorID       *string `json:"debtor_id"`
	DebtorName     *string `json:"debtor_name"`
	Direction      string  `json:"direction"`
	Amount         string  `json:"amount"`
	DebtDate       string  `json:"debt_date"`
	DueDate        string  `json:"due_date"`
	AffectsBalance bool    `json:"affects_balance"`
	Description    *string `json:"description"`
	WalletID       string  `json:"wallet_id"`
}

type settleDebtRequest struct {
	Amount         string `json:"amount"`
	SettledAt      string `json:"settled_at"`
	AffectsBalance bool   `json:"affects_balance"`
	WalletID       string `json:"wallet_id"`
}

func (h *Handler) GetDebtor(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	detail, err := GetDebtorDetailByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if WriteDebtorError(w, r, err) {
		return
	}
	if detail.Debts == nil {
		detail.Debts = []Debt{}
	}
	if detail.Transactions == nil {
		detail.Transactions = []DebtTransaction{}
	}
	app_error.WriteJSON(w, http.StatusOK, detail)
}

func (h *Handler) ListDebtors(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	debtors, err := ListDebtorsByScope(r.Context(), h.Store.DB(), info.Scope, r.URL.Query().Get("scope"))
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if debtors == nil {
		debtors = []Debtor{}
	}
	app_error.WriteJSON(w, http.StatusOK, debtors)
}

func (h *Handler) CreateDebtor(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req createDebtorRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	ownerID, err := scope.PrincipalForCreate(info.Scope, req.Scope)
	if scope.WriteCreateError(w, r, err) {
		return
	}
	debtor, err := CreateDebtor(r.Context(), h.Store.DB(), ownerID, req.Name)
	if WriteDebtorError(w, r, err) {
		return
	}
	debtor.Scope = scope.WalletScope(info.Scope, ownerID)
	_ = h.Audit.Log("debtor.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"debtor_id": debtor.ID})
	app_error.WriteJSON(w, http.StatusCreated, debtor)
}

func (h *Handler) UpdateDebtor(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req updateDebtorRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	existing, err := GetDebtorByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if WriteDebtorError(w, r, err) {
		return
	}
	debtor, err := UpdateDebtor(r.Context(), h.Store.DB(), existing.OwnerUserID, id, req.Name)
	if WriteDebtorError(w, r, err) {
		return
	}
	_ = h.Audit.Log("debtor.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"debtor_id": id})
	app_error.WriteJSON(w, http.StatusOK, debtor)
}

func (h *Handler) DeleteDebtor(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	existing, err := GetDebtorByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if WriteDebtorError(w, r, err) {
		return
	}
	if err := DeleteDebtor(r.Context(), h.Store.DB(), existing.OwnerUserID, id); err != nil {
		if WriteDebtorError(w, r, err) {
			return
		}
		app_error.WriteInternal(w, r, err)
		return
	}
	_ = h.Audit.Log("debtor.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"debtor_id": id})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListDebts(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	debts, err := ListForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), info.User.ID, r.URL.Query().Get("settled"))
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if debts == nil {
		debts = []Debt{}
	}
	app_error.WriteJSON(w, http.StatusOK, debts)
}

func (h *Handler) GetDebt(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	debt, err := GetByIDForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), info.User.ID, id)
	if WriteDebtError(w, r, err) {
		return
	}
	app_error.WriteJSON(w, http.StatusOK, debt)
}

func (h *Handler) CreateDebt(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req createDebtRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	in, err := parseCreateInput(req)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	ownerID := info.User.ID
	if strings.TrimSpace(in.WalletID) != "" {
		oid, err := scope.PrincipalForWallet(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), in.WalletID)
		if err != nil {
			if errors.Is(err, scope.ErrNotFound) {
				WriteDebtError(w, r, ErrInvalidWallet)
				return
			}
			app_error.WriteInternal(w, r, err)
			return
		}
		ownerID = oid
	}
	debt, err := Create(r.Context(), h.Store.DB(), ownerID, in)
	if WriteDebtError(w, r, err) {
		return
	}
	_ = h.Audit.Log("debt.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"debt_id": debt.ID})
	app_error.WriteJSON(w, http.StatusCreated, debt)
}

func (h *Handler) SettleDebt(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req settleDebtRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	in, err := parseSettleInput(req)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	debt, err := Settle(r.Context(), h.Store.DB(), info.User.ID, id, in)
	if WriteDebtError(w, r, err) {
		return
	}
	_ = h.Audit.Log("debt.settle", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"debt_id": id})
	app_error.WriteJSON(w, http.StatusOK, debt)
}

func (h *Handler) DeleteDebt(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	if err := Delete(r.Context(), h.Store.DB(), info.User.ID, id); err != nil {
		if WriteDebtError(w, r, err) {
			return
		}
		app_error.WriteInternal(w, r, err)
		return
	}
	_ = h.Audit.Log("debt.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"debt_id": id})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	summary, err := SummaryForOwners(r.Context(), h.Store.DB(), info.User.ID, info.Scope.OwnerIDs())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, summary)
}

func parseCreateInput(req createDebtRequest) (CreateInput, error) {
	amount, err := money.ParseRubles(req.Amount)
	if err != nil || amount <= 0 {
		return CreateInput{}, errors.New("некорректная сумма")
	}
	dueDate, err := time_util.ParseUTC(req.DueDate)
	if err != nil {
		return CreateInput{}, errors.New("некорректная дата возврата")
	}
	debtDate, err := time_util.ParseUTC(req.DebtDate)
	if err != nil {
		return CreateInput{}, errors.New("некорректная дата операции")
	}
	if req.Direction != "lent" && req.Direction != "borrowed" {
		return CreateInput{}, errors.New("направление: lent или borrowed")
	}
	return CreateInput{
		DebtorID:       req.DebtorID,
		DebtorName:     req.DebtorName,
		Direction:      req.Direction,
		Amount:         amount,
		DebtDate:       debtDate,
		DueDate:        dueDate,
		AffectsBalance: req.AffectsBalance,
		Description:    req.Description,
		WalletID:       req.WalletID,
	}, nil
}

func parseSettleInput(req settleDebtRequest) (SettleInput, error) {
	settledAt, err := time_util.ParseUTC(req.SettledAt)
	if err != nil {
		return SettleInput{}, errors.New("некорректная дата закрытия")
	}
	var amount int64
	if strings.TrimSpace(req.Amount) != "" {
		amount, err = money.ParseRubles(req.Amount)
		if err != nil || amount <= 0 {
			return SettleInput{}, errors.New("некорректная сумма погашения")
		}
	}
	return SettleInput{
		Amount:         amount,
		SettledAt:      settledAt,
		AffectsBalance: req.AffectsBalance,
		WalletID:       req.WalletID,
	}, nil
}

func WriteDebtorError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrDebtorNotFound):
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
	case errors.Is(err, ErrDebtorNameTaken):
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_DEBTOR_NAME")
	case errors.Is(err, ErrDebtorHasActiveDebt):
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_DEBTOR_ACTIVE_DEBTS")
	case errors.Is(err, ErrInvalidDebtorName):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DEBTOR_NAME_REQUIRED")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}

func WriteDebtError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrDebtorNotFound):
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
	case errors.Is(err, ErrInvalidDirection):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DEBT_DIRECTION")
	case errors.Is(err, ErrInvalidAmount):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_INVALID_AMOUNT")
	case errors.Is(err, ErrInvalidDueDate):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_INVALID_DUE_DATE")
	case errors.Is(err, ErrInvalidDebtDate):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_INVALID_DEBT_DATE")
	case errors.Is(err, ErrWalletRequired):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DEBT_WALLET_REQUIRED")
	case errors.Is(err, ErrInvalidWallet):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_NOT_FOUND")
	case errors.Is(err, ErrWalletArchived):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_ARCHIVED")
	case errors.Is(err, ErrCurrencyMismatch):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CURRENCY_MISMATCH")
	case errors.Is(err, ErrAlreadySettled):
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_DEBT_CLOSED")
	case errors.Is(err, ErrInvalidSettleAmount):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_SETTLE_AMOUNT")
	case errors.Is(err, ErrPlannedNotAllowed):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_SYSTEM_CATEGORY_PLANNED")
	case errors.Is(err, ErrInvalidDebtorName):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DEBTOR_REQUIRED")
	case errors.Is(err, ErrCannotBorrowFromDebtor):
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_DEBT_CANNOT_BORROW")
	case errors.Is(err, ErrCannotLendToCreditor):
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_DEBT_CANNOT_LEND")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}
