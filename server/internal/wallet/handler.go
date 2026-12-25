package wallet

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/deposit"
	"github.com/kai-zer-ru/buhgalter/internal/family"
	"github.com/kai-zer-ru/buhgalter/internal/money"
)

type Handler struct {
	Store *db.Handle
	Audit *audit.Logger
}

type createRequest struct {
	Name              string   `json:"name"`
	Type              string   `json:"type"`
	BankID            *string  `json:"bank_id"`
	InitialBalance    string   `json:"initial_balance"`
	CreditLimit       *string  `json:"credit_limit"`
	PaymentWalletID   *string  `json:"payment_wallet_id"`
	Currency          string   `json:"currency"`
	Shared            bool     `json:"shared"`
	OpenedOn          string   `json:"opened_on"`
	TargetAmount      *string  `json:"target_amount"`
	TargetDate        *string  `json:"target_date"`
	InterestRate      *float64 `json:"interest_rate"`
	InterestPeriod    *string  `json:"interest_period"`
	InterestAnchor    *string  `json:"interest_anchor"`
	InterestTimeLocal *string  `json:"interest_time_local"`
	AlertAtPercent    *int64   `json:"alert_at_percent"`
}

type UpdateRequest struct {
	Name                    string   `json:"name"`
	BankID                  *string  `json:"bank_id"`
	InitialBalance          *string  `json:"initial_balance"`
	CreditLimit             *string  `json:"credit_limit"`
	PaymentWalletID         *string  `json:"payment_wallet_id"`
	AutoTopupEnabled        *bool    `json:"auto_topup_enabled,omitempty"`
	AutoTopupThreshold      *string  `json:"auto_topup_threshold,omitempty"`
	AutoTopupTarget         *string  `json:"auto_topup_target,omitempty"`
	AutoTopupSourceWalletID *string  `json:"auto_topup_source_wallet_id,omitempty"`
	Currency                *string  `json:"currency,omitempty"`
	OpenedOn                *string  `json:"opened_on,omitempty"`
	TargetAmount            *string  `json:"target_amount,omitempty"`
	TargetDate              *string  `json:"target_date,omitempty"`
	InterestRate            *float64 `json:"interest_rate,omitempty"`
	InterestPeriod          *string  `json:"interest_period,omitempty"`
	InterestAnchor          *string  `json:"interest_anchor,omitempty"`
	InterestTimeLocal       *string  `json:"interest_time_local,omitempty"`
	AlertAtPercent          *int64   `json:"alert_at_percent,omitempty"`
	RateEffectiveFrom       *string  `json:"rate_effective_from,omitempty"`
	ClearTarget             bool     `json:"clear_target,omitempty"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	status := r.URL.Query().Get("status")
	wallets, err := ListByScope(r.Context(), h.Store.DB(), info.Scope, status)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if wallets == nil {
		wallets = []Wallet{}
	}
	app_error.WriteJSON(w, http.StatusOK, wallets)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	acc, err := GetByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, acc)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req createRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	balance, err := money.ParseRubles(req.InitialBalance)
	if err != nil {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_INVALID_BALANCE")
		return
	}
	creditLimit, err := parseOptionalRubles(req.CreditLimit)
	if err != nil {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_INVALID_CREDIT_LIMIT")
		return
	}
	ownerID := info.User.ID
	if req.Shared {
		if !info.Scope.InFamily() {
			app_error.WriteR(w, r, http.StatusConflict, "ERR_FAMILY_NOT_MEMBER")
			return
		}
		ownerID = info.Scope.PrincipalID
	}
	var dep *deposit.Input
	if req.Type == "deposit" {
		parsed, err := depositInputFromCreate(req)
		if err != nil {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DEPOSIT_FIELDS")
			return
		}
		dep = &parsed
	}
	acc, err := Create(r.Context(), h.Store.DB(), ownerID, CreateInput{
		Name:            strings.TrimSpace(req.Name),
		Type:            req.Type,
		BankID:          req.BankID,
		InitialBalance:  balance,
		CreditLimit:     creditLimit,
		PaymentWalletID: req.PaymentWalletID,
		Currency:        req.Currency,
		Shared:          req.Shared,
		Deposit:         dep,
	})
	if err := writeWalletError(w, r, err); err != nil {
		return
	}
	_ = h.Audit.Log("wallet.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"wallet_id": acc.ID})
	app_error.WriteJSON(w, http.StatusCreated, acc)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req UpdateRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	var balancePtr *int64
	if req.InitialBalance != nil {
		b, err := money.ParseRubles(*req.InitialBalance)
		if err != nil {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_INVALID_BALANCE")
			return
		}
		balancePtr = &b
	}
	creditLimit, err := parseOptionalRubles(req.CreditLimit)
	if err != nil {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_INVALID_CREDIT_LIMIT")
		return
	}
	autoTopup, err := ParseAutoTopupInput(req)
	if err != nil {
		_ = writeWalletError(w, r, err)
		return
	}
	var dep *deposit.Input
	existing, err := GetByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if existing.Type == "deposit" {
		parsed, err := depositInputFromUpdate(existing, req)
		if err != nil {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DEPOSIT_FIELDS")
			return
		}
		dep = &parsed
	}
	acc, err := UpdateByScope(r.Context(), h.Store.DB(), info.Scope, id, UpdateInput{
		Name:            strings.TrimSpace(req.Name),
		BankID:          req.BankID,
		InitialBalance:  balancePtr,
		CreditLimit:     creditLimit,
		PaymentWalletID: req.PaymentWalletID,
		AutoTopup:       autoTopup,
		Currency:        req.Currency,
		Deposit:         dep,
	})
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if err := writeWalletError(w, r, err); err != nil {
		return
	}
	if req.AutoTopupEnabled != nil && *req.AutoTopupEnabled && AfterAutoTopupConfigured != nil {
		AfterAutoTopupConfigured(r.Context(), h.Store.DB(), info.User.ID, id)
	}
	_ = h.Audit.Log("wallet.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"wallet_id": id})
	app_error.WriteJSON(w, http.StatusOK, acc)
}

func (h *Handler) ChangeCreditLimit(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req struct {
		CreditLimit string `json:"credit_limit"`
	}
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	limit, err := money.ParseRubles(req.CreditLimit)
	if err != nil {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_INVALID_CREDIT_LIMIT")
		return
	}
	acc, err := ChangeCreditLimitByScope(r.Context(), h.Store.DB(), info.Scope, id, limit)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if errors.Is(err, ErrCreditCardLimitDecreaseNotFullyPaid) {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_CARD_LIMIT_DECREASE_NOT_FULLY_PAID")
		return
	}
	if errors.Is(err, ErrInvalidCreditLimit) {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_INVALID_CREDIT_LIMIT")
		return
	}
	if err := writeWalletError(w, r, err); err != nil {
		return
	}
	_ = h.Audit.Log("wallet.change_credit_limit", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"wallet_id": id})
	app_error.WriteJSON(w, http.StatusOK, acc)
}

func (h *Handler) Unarchive(w http.ResponseWriter, r *http.Request) {
	h.setStatus(w, r, "active", "wallet.unarchive")
}

func (h *Handler) SetPrimary(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	acc, err := SetPrimaryByScope(r.Context(), h.Store.DB(), info.Scope, id)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if errors.Is(err, ErrSharedPrimary) {
		app_error.WriteR(w, r, http.StatusBadRequest, "ERR_WALLET_SHARED_PRIMARY")
		return
	}
	if errors.Is(err, ErrArchived) {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_PRIMARY_ARCHIVED")
		return
	}
	if errors.Is(err, ErrCreditCardPrimary) {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_PRIMARY_CREDIT_CARD")
		return
	}
	if errors.Is(err, ErrDepositPrimary) {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_PRIMARY_DEPOSIT")
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	_ = h.Audit.Log("wallet.set_primary", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"wallet_id": id})
	app_error.WriteJSON(w, http.StatusOK, acc)
}

func (h *Handler) Share(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	out, err := Share(r.Context(), h.Store.DB(), info.Scope, id)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if errors.Is(err, ErrNotFamilyMember) {
		app_error.WriteR(w, r, http.StatusConflict, "ERR_FAMILY_NOT_MEMBER")
		return
	}
	if IsLinkedPersonal(err) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error":   map[string]string{"code": "ERR_SHARE_LINKED_PERSONAL", "message": "ERR_SHARE_LINKED_PERSONAL"},
			"details": map[string]any{"links": LinkedPersonalLinks(err)},
		})
		return
	}
	if err := writeWalletError(w, r, err); err != nil {
		return
	}
	_ = h.Audit.Log("wallet.share", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{
		"wallet_id": id, "moved": out.Details.Moved,
	})
	app_error.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) Unshare(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	out, err := Unshare(r.Context(), h.Store.DB(), info.Scope, id)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if errors.Is(err, ErrNotFamilyMember) {
		app_error.WriteR(w, r, http.StatusConflict, "ERR_FAMILY_NOT_MEMBER")
		return
	}
	if errors.Is(err, family.ErrOwnerOnly) {
		app_error.WriteR(w, r, http.StatusForbidden, "ERR_FAMILY_OWNER_ONLY")
		return
	}
	if errors.Is(err, family.ErrNoOriginalOwner) {
		app_error.WriteR(w, r, http.StatusConflict, "ERR_UNSHARE_NO_ORIGINAL_OWNER")
		return
	}
	if IsLinkedPersonal(err) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error":   map[string]string{"code": "ERR_SHARE_LINKED_PERSONAL", "message": "ERR_SHARE_LINKED_PERSONAL"},
			"details": map[string]any{"links": LinkedPersonalLinks(err)},
		})
		return
	}
	if err := writeWalletError(w, r, err); err != nil {
		return
	}
	_ = h.Audit.Log("wallet.unshare", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{
		"wallet_id": id, "moved": out.Details.Moved,
	})
	app_error.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) setStatus(w http.ResponseWriter, r *http.Request, status, auditAction string) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	acc, err := SetStatusByScope(r.Context(), h.Store.DB(), info.Scope, id, status)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if errors.Is(err, ErrCreditCardArchiveNotFullyPaid) {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_CARD_ARCHIVE_NOT_FULLY_PAID")
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	_ = h.Audit.Log(auditAction, info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"wallet_id": id})
	app_error.WriteJSON(w, http.StatusOK, acc)
}

func writeWalletError(w http.ResponseWriter, r *http.Request, err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, ErrInvalidName):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_NAME_LENGTH")
	case errors.Is(err, ErrNameTaken):
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_WALLET_NAME")
	case errors.Is(err, ErrSavingsDisabled):
		app_error.WriteR(w, r, http.StatusNotFound, app_error.FeatureDisabled)
	case errors.Is(err, deposit.ErrBadPeriod), errors.Is(err, deposit.ErrFutureDate), errors.Is(err, deposit.ErrOpenedLocked), errors.Is(err, deposit.ErrTargetDate):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DEPOSIT_FIELDS")
	case errors.Is(err, ErrInvalidType):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_TYPE")
	case errors.Is(err, ErrBankRequired):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_BANK_REQUIRED")
	case errors.Is(err, ErrBankForbidden):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_BANK_FORBIDDEN")
	case errors.Is(err, ErrBankNotFound):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_BANK_NOT_FOUND")
	case errors.Is(err, ErrCreditLimitRequired):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_CREDIT_LIMIT_REQUIRED")
	case errors.Is(err, ErrInvalidCreditLimit):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_INVALID_CREDIT_LIMIT")
	case errors.Is(err, ErrCreditLimitForbidden):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_CREDIT_LIMIT_FORBIDDEN")
	case errors.Is(err, ErrCreditLimitImmutable):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_CREDIT_LIMIT_IMMUTABLE")
	case errors.Is(err, ErrCreditCardLimitDecreaseNotFullyPaid):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_CARD_LIMIT_DECREASE_NOT_FULLY_PAID")
	case errors.Is(err, ErrInvalidPaymentWallet):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_INVALID_PAYMENT_WALLET")
	case errors.Is(err, ErrAutoTopupNotAllowed):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_AUTO_TOPUP_NOT_ALLOWED")
	case errors.Is(err, ErrInvalidAutoTopupThreshold):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_AUTO_TOPUP_THRESHOLD")
	case errors.Is(err, ErrInvalidAutoTopupTarget):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_AUTO_TOPUP_TARGET")
	case errors.Is(err, ErrInvalidAutoTopupSource):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_AUTO_TOPUP_SOURCE")
	case errors.Is(err, ErrArchived):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_ARCHIVED_EDIT")
	case errors.Is(err, ErrInvalidCurrency):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CURRENCY")
	case errors.Is(err, ErrCurrencyLocked):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_CURRENCY_LOCKED")
	case errors.Is(err, ErrCurrencyMismatch):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CURRENCY_MISMATCH")
	case errors.Is(err, ErrNotFamilyMember):
		app_error.WriteR(w, r, http.StatusConflict, "ERR_FAMILY_NOT_MEMBER")
	case errors.Is(err, ErrSharedPrimary):
		app_error.WriteR(w, r, http.StatusBadRequest, "ERR_WALLET_SHARED_PRIMARY")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return err
}

func depositInputFromCreate(req createRequest) (deposit.Input, error) {
	opened := strings.TrimSpace(req.OpenedOn)
	if opened == "" {
		opened = timeNowDate()
	}
	in := deposit.Input{
		OpenedOn: opened, TargetDate: req.TargetDate, InterestRate: req.InterestRate,
		InterestPeriod: req.InterestPeriod, InterestAnchor: req.InterestAnchor,
		InterestTimeLocal: req.InterestTimeLocal, AlertAtPercent: req.AlertAtPercent,
		RateEffectiveFrom: opened,
	}
	if req.TargetAmount != nil && strings.TrimSpace(*req.TargetAmount) != "" {
		v, err := money.ParseRubles(*req.TargetAmount)
		if err != nil {
			return deposit.Input{}, err
		}
		in.TargetAmount = &v
	}
	if in.InterestRate != nil && *in.InterestRate > 0 && (in.InterestTimeLocal == nil || strings.TrimSpace(*in.InterestTimeLocal) == "") {
		t := "08:00"
		in.InterestTimeLocal = &t
	}
	if in.AlertAtPercent == nil && in.TargetAmount != nil {
		v := int64(90)
		in.AlertAtPercent = &v
	}
	return in, nil
}

func depositInputFromUpdate(existing Wallet, req UpdateRequest) (deposit.Input, error) {
	in := deposit.Input{}
	if existing.Deposit != nil {
		in.OpenedOn = existing.Deposit.OpenedOn
		in.TargetAmount = existing.Deposit.TargetAmount
		in.TargetDate = existing.Deposit.TargetDate
		in.InterestRate = existing.Deposit.InterestRate
		in.InterestPeriod = existing.Deposit.InterestPeriod
		in.InterestAnchor = existing.Deposit.InterestAnchor
		in.InterestTimeLocal = existing.Deposit.InterestTimeLocal
		in.AlertAtPercent = existing.Deposit.AlertAtPercent
	}
	if req.OpenedOn != nil && strings.TrimSpace(*req.OpenedOn) != "" {
		in.OpenedOn = strings.TrimSpace(*req.OpenedOn)
	}
	if req.ClearTarget {
		in.TargetAmount = nil
		in.TargetDate = nil
	}
	if req.TargetAmount != nil {
		if strings.TrimSpace(*req.TargetAmount) == "" {
			in.TargetAmount = nil
			in.TargetDate = nil
		} else {
			v, err := money.ParseRubles(*req.TargetAmount)
			if err != nil {
				return deposit.Input{}, err
			}
			in.TargetAmount = &v
		}
	}
	if req.TargetDate != nil {
		if strings.TrimSpace(*req.TargetDate) == "" {
			in.TargetDate = nil
		} else {
			in.TargetDate = req.TargetDate
		}
	}
	if req.InterestRate != nil {
		in.InterestRate = req.InterestRate
	}
	if req.InterestPeriod != nil {
		in.InterestPeriod = req.InterestPeriod
	}
	if req.InterestAnchor != nil {
		in.InterestAnchor = req.InterestAnchor
	}
	if req.InterestTimeLocal != nil {
		in.InterestTimeLocal = req.InterestTimeLocal
	}
	if req.AlertAtPercent != nil {
		in.AlertAtPercent = req.AlertAtPercent
	}
	if req.RateEffectiveFrom != nil {
		in.RateEffectiveFrom = strings.TrimSpace(*req.RateEffectiveFrom)
	}
	return in, nil
}

func timeNowDate() string {
	return time.Now().Format("2006-01-02")
}

func parseOptionalRubles(s *string) (*int64, error) {
	if s == nil || *s == "" {
		return nil, nil
	}
	v, err := money.ParseRubles(*s)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func ParseAutoTopupInput(req UpdateRequest) (*AutoTopupInput, error) {
	if req.AutoTopupEnabled == nil {
		return nil, nil
	}
	in := AutoTopupInput{Enabled: *req.AutoTopupEnabled}
	if req.AutoTopupThreshold != nil {
		v, err := money.ParseRubles(*req.AutoTopupThreshold)
		if err != nil {
			return nil, ErrInvalidAutoTopupThreshold
		}
		in.Threshold = v
	}
	if req.AutoTopupTarget != nil {
		v, err := money.ParseRubles(*req.AutoTopupTarget)
		if err != nil {
			return nil, ErrInvalidAutoTopupTarget
		}
		in.Target = v
	}
	if req.AutoTopupSourceWalletID != nil {
		in.SourceWalletID = strings.TrimSpace(*req.AutoTopupSourceWalletID)
	}
	return &in, nil
}
