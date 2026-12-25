package wallet

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/deposit"
	"github.com/kai-zer-ru/buhgalter/internal/features"
	"github.com/kai-zer-ru/buhgalter/internal/money"
)

func (h *Handler) requireSavings(w http.ResponseWriter, r *http.Request) bool {
	ok, err := features.IsEnabled(r.Context(), h.Store.DB(), features.SavingsGoals)
	if err != nil || !ok {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.FeatureDisabled)
		return false
	}
	return true
}

func (h *Handler) RateHistory(w http.ResponseWriter, r *http.Request) {
	if !h.requireSavings(w, r) {
		return
	}
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	if _, err := GetByScope(r.Context(), h.Store.DB(), info.Scope, id); err != nil {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	rows, err := deposit.ListHistory(r.Context(), h.Store.DB(), id)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, rows)
}

type interestRequest struct {
	From   string  `json:"from"`
	To     string  `json:"to"`
	Amount *string `json:"amount"`
}

func (h *Handler) InterestPreview(w http.ResponseWriter, r *http.Request) {
	h.postInterest(w, r, true)
}

func (h *Handler) InterestPost(w http.ResponseWriter, r *http.Request) {
	h.postInterest(w, r, false)
}

func (h *Handler) postInterest(w http.ResponseWriter, r *http.Request, preview bool) {
	if !h.requireSavings(w, r) {
		return
	}
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	acc, err := GetByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if err != nil {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	var req interestRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	if preview {
		res, err := deposit.Preview(r.Context(), h.Store.DB(), id, req.From, req.To)
		writeInterestError(w, r, err, res)
		return
	}
	var override *int64
	if req.Amount != nil && *req.Amount != "" {
		v, err := money.ParseRubles(*req.Amount)
		if err != nil {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TX_AMOUNT_POSITIVE")
			return
		}
		override = &v
	}
	res, err := deposit.PostManual(r.Context(), h.Store.DB(), acc.OwnerUserID, id, req.From, req.To, override, deposit.DefaultCalendar())
	writeInterestError(w, r, err, res)
}

func writeInterestError(w http.ResponseWriter, r *http.Request, err error, res deposit.PostResult) {
	if err == nil {
		app_error.WriteJSON(w, http.StatusOK, res)
		return
	}
	switch {
	case errors.Is(err, deposit.ErrNotDeposit), errors.Is(err, deposit.ErrNoInterest):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DEPOSIT_NO_INTEREST")
	case errors.Is(err, deposit.ErrOverlap):
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "ERR_DEPOSIT_INTEREST_OVERLAP")
	case errors.Is(err, deposit.ErrBadPeriod), errors.Is(err, deposit.ErrBeforeOpen):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DEPOSIT_INTEREST_PERIOD")
	default:
		app_error.WriteInternal(w, r, err)
	}
}
