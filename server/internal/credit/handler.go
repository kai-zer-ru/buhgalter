package credit

import (
	"encoding/json"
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

type createCreditRequest struct {
	Name                      *string               `json:"name"`
	CreditKind                string                `json:"credit_kind"`
	PrincipalAmount           json.RawMessage       `json:"principal_amount"`
	PropertyPrice             json.RawMessage       `json:"property_price"`
	DownPayment               json.RawMessage       `json:"down_payment"`
	DownPaymentAffectsBalance *bool                 `json:"down_payment_affects_balance"`
	DownPaymentWalletID       *string               `json:"down_payment_wallet_id"`
	IssueDate                 string                `json:"issue_date"`
	TermMonths                int                   `json:"term_months"`
	InterestRate              float64               `json:"interest_rate"`
	PaymentInterval           string                `json:"payment_interval"`
	PaidAmount                json.RawMessage       `json:"paid_amount"`
	MonthlyPayment            json.RawMessage       `json:"monthly_payment"`
	DebitWalletID             string                `json:"debit_wallet_id"`
	DebitTimeLocal            *string               `json:"debit_time_local"`
	BankID                    *string               `json:"bank_id"`
	AddedRetroactively        *bool                 `json:"added_retroactively"`
	RetroactiveDebitCount     *int                  `json:"retroactive_debit_count"`
	CreateTransactions        *bool                 `json:"create_transactions"`
	PrincipalAffectsBalance   *bool                 `json:"principal_affects_balance"`
	ScheduleSeed              []scheduleSeedRequest `json:"schedule_seed"`
	FirstPaymentToday         *bool                 `json:"first_payment_today"`
}

type scheduleSeedRequest struct {
	PaymentDate string          `json:"payment_date"`
	Amount      json.RawMessage `json:"amount"`
}

type updateCreditRequest struct {
	Name           *string         `json:"name"`
	MonthlyPayment json.RawMessage `json:"monthly_payment"`
	DebitWalletID  *string         `json:"debit_wallet_id"`
	DebitTimeLocal *string         `json:"debit_time_local"`
	BankID         json.RawMessage `json:"bank_id"`
}

type payPaymentRequest struct {
	Amount        json.RawMessage `json:"amount"`
	PaymentDate   string          `json:"payment_date"`
	WalletID      *string         `json:"wallet_id"`
	TransactionID *string         `json:"transaction_id"`
}

type completeCreditRequest struct {
	AffectsBalance *bool  `json:"affects_balance"`
	PaymentDate    string `json:"payment_date"`
}

type updateScheduleRequest struct {
	Payments []scheduleAmountUpdateRequest `json:"payments"`
}

type scheduleAmountUpdateRequest struct {
	ID     string          `json:"id"`
	Amount json.RawMessage `json:"amount"`
}

type previewScheduleRequest struct {
	Principal         json.RawMessage       `json:"principal"`
	CreditKind        string                `json:"credit_kind"`
	TermMonths        int                   `json:"term"`
	InterestRate      float64               `json:"interest_rate"`
	PaymentInterval   string                `json:"payment_interval"`
	IssueDate         string                `json:"issue_date"`
	MonthlyPayment    json.RawMessage       `json:"monthly_payment"`
	SeedPayments      []scheduleSeedRequest `json:"seed_payments"`
	FirstPaymentToday *bool                 `json:"first_payment_today"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	status := r.URL.Query().Get("status")
	if status != "" && status != "active" && status != "closed" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_INVALID_STATUS")
		return
	}
	credits, err := ListForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), status)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if credits == nil {
		credits = []Credit{}
	}
	for i := range credits {
		credits[i].Scope = scope.WalletScope(info.Scope, credits[i].OwnerUserID)
	}
	app_error.WriteJSON(w, http.StatusOK, credits)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	c, err := GetByIDForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id, true)
	if writeCreditError(w, r, err) {
		return
	}
	c.Scope = scope.WalletScope(info.Scope, c.OwnerUserID)
	app_error.WriteJSON(w, http.StatusOK, c)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req createCreditRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	in, err := parseCreateInput(req)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	ownerID, err := scope.PrincipalForWallet(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), in.DebitWalletID)
	if err != nil {
		if errors.Is(err, scope.ErrNotFound) {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_WALLET")
			return
		}
		app_error.WriteInternal(w, r, err)
		return
	}
	c, err := Create(r.Context(), h.Store.DB(), ownerID, in)
	if writeCreditError(w, r, err) {
		return
	}
	c.Scope = scope.WalletScope(info.Scope, c.OwnerUserID)
	_ = h.Audit.Log("credit.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"credit_id": c.ID})
	app_error.WriteJSON(w, http.StatusCreated, c)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req updateCreditRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	in := UpdateInput{Name: req.Name, DebitWalletID: req.DebitWalletID, DebitTimeLocal: req.DebitTimeLocal}
	if len(req.MonthlyPayment) > 0 && string(req.MonthlyPayment) != "null" {
		amt, err := money.ParseAmount(req.MonthlyPayment)
		if err != nil {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_INVALID_PAYMENT")
			return
		}
		in.MonthlyPayment = &amt
	}
	if len(req.BankID) > 0 {
		in.BankIDSet = true
		if string(req.BankID) != "null" {
			var bankID string
			if err := json.Unmarshal(req.BankID, &bankID); err != nil {
				app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_INVALID_JSON")
				return
			}
			in.BankID = &bankID
		}
	}
	existing, err := GetByIDForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id, false)
	if writeCreditError(w, r, err) {
		return
	}
	c, err := Update(r.Context(), h.Store.DB(), existing.OwnerUserID, id, in)
	if writeCreditError(w, r, err) {
		return
	}
	c.Scope = scope.WalletScope(info.Scope, c.OwnerUserID)
	_ = h.Audit.Log("credit.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"credit_id": id})
	app_error.WriteJSON(w, http.StatusOK, c)
}

func (h *Handler) AddPayment(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req payPaymentRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	attachID := ""
	if req.TransactionID != nil {
		attachID = strings.TrimSpace(*req.TransactionID)
	}
	var amount int64
	if len(req.Amount) > 0 && string(req.Amount) != "null" {
		parsed, err := money.ParseAmount(req.Amount)
		if err != nil {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_INVALID_AMOUNT")
			return
		}
		amount = parsed
	} else if attachID == "" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_INVALID_AMOUNT")
		return
	}
	var payDate time.Time
	if strings.TrimSpace(req.PaymentDate) != "" {
		parsed, err := time_util.ParseUTC(req.PaymentDate)
		if err != nil {
			app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
			return
		}
		payDate = parsed
	} else if attachID == "" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_INVALID_JSON")
		return
	}
	walletID := ""
	if req.WalletID != nil {
		walletID = strings.TrimSpace(*req.WalletID)
	}
	existing, err := GetByIDForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id, false)
	if writeCreditError(w, r, err) {
		return
	}
	c, err := PayNextScheduled(r.Context(), h.Store.DB(), existing.OwnerUserID, id, PayPaymentInput{
		Amount: amount, PaymentDate: payDate, WalletID: walletID, TransactionID: attachID,
	})
	if writeCreditError(w, r, err) {
		return
	}
	c.Scope = scope.WalletScope(info.Scope, c.OwnerUserID)
	_ = h.Audit.Log("credit.pay", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{
		"credit_id": id, "amount": amount, "transaction_id": attachID,
	})
	app_error.WriteJSON(w, http.StatusOK, c)
}

func (h *Handler) DeletePayment(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	creditID := chi.URLParam(r, "id")
	paymentID := chi.URLParam(r, "paymentId")
	existing, err := GetByIDForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), creditID, false)
	if writeCreditError(w, r, err) {
		return
	}
	c, err := RemovePayment(r.Context(), h.Store.DB(), existing.OwnerUserID, creditID, paymentID)
	if writeCreditError(w, r, err) {
		return
	}
	_ = h.Audit.Log("credit.payment.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{
		"credit_id": creditID, "payment_id": paymentID,
	})
	app_error.WriteJSON(w, http.StatusOK, c)
}

func (h *Handler) Close(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req completeCreditRequest
	if r.ContentLength > 0 {
		if !app_error.DecodeJSON(w, r, &req) {
			return
		}
	}
	affectsBalance := true
	if req.AffectsBalance != nil {
		affectsBalance = *req.AffectsBalance
	}
	var payDate time.Time
	if req.PaymentDate != "" {
		parsed, err := time_util.ParseUTC(req.PaymentDate)
		if err != nil {
			app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
			return
		}
		payDate = parsed
	}
	existing, err := GetByIDForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id, false)
	if writeCreditError(w, r, err) {
		return
	}
	c, err := Complete(r.Context(), h.Store.DB(), existing.OwnerUserID, id, CompleteInput{
		AffectsBalance: affectsBalance,
		PaymentDate:    payDate,
	})
	if writeCreditError(w, r, err) {
		return
	}
	_ = h.Audit.Log("credit.complete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{
		"credit_id": id, "affects_balance": affectsBalance,
	})
	app_error.WriteJSON(w, http.StatusOK, c)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	mode := r.URL.Query().Get("mode")
	existing, err := GetByIDForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id, false)
	if writeCreditError(w, r, err) {
		return
	}
	if err := Delete(r.Context(), h.Store.DB(), existing.OwnerUserID, id, mode); writeCreditError(w, r, err) {
		return
	}
	_ = h.Audit.Log("credit.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"credit_id": id, "mode": mode})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Schedule(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	schedule, err := loadSchedule(r.Context(), h.Store.DB(), id)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if _, err := GetByIDForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id, false); writeCreditError(w, r, err) {
		return
	}
	if schedule == nil {
		schedule = []CreditPayment{}
	}
	app_error.WriteJSON(w, http.StatusOK, schedule)
}

func (h *Handler) UpdateSchedule(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req updateScheduleRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	updates := make([]ScheduleAmountUpdate, 0, len(req.Payments))
	for _, p := range req.Payments {
		if p.ID == "" {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_INVALID_JSON")
			return
		}
		amount, err := money.ParseAmount(p.Amount)
		if err != nil {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_INVALID_AMOUNT")
			return
		}
		updates = append(updates, ScheduleAmountUpdate{PaymentID: p.ID, Amount: amount})
	}
	existing, err := GetByIDForOwners(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), id, false)
	if writeCreditError(w, r, err) {
		return
	}
	c, err := UpdateScheduleAmounts(r.Context(), h.Store.DB(), existing.OwnerUserID, id, updates)
	if writeCreditError(w, r, err) {
		return
	}
	_ = h.Audit.Log("credit.schedule.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{
		"credit_id": id, "count": len(updates),
	})
	app_error.WriteJSON(w, http.StatusOK, c)
}

func (h *Handler) PreviewSchedule(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.Require(w, r); !ok {
		return
	}
	var req previewScheduleRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	in, err := parsePreviewInput(req)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	result, err := PreviewSchedule(in)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	app_error.WriteJSON(w, http.StatusOK, map[string]any{
		"schedule_preview":                   result.Schedule,
		"calculated_monthly_payment":         result.CalculatedMonthly,
		"calculated_monthly_payment_display": money.FormatRubles(result.CalculatedMonthly),
		"effective_monthly_payment":          result.EffectiveMonthly,
		"effective_monthly_payment_display":  money.FormatRubles(result.EffectiveMonthly),
		"user_set_monthly_payment":           result.UserSetPayment,
	})
}

func (h *Handler) E2EApplyDue(w http.ResponseWriter, r *http.Request) {
	if os.Getenv("BUHGALTER_E2E") != "1" {
		http.NotFound(w, r)
		return
	}
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	creditID := chi.URLParam(r, "id")
	ctx := r.Context()
	sqlDB := h.Store.DB()
	creditRow, err := GetByIDForOwners(ctx, sqlDB, info.Scope.OwnerIDs(), creditID, false)
	if err != nil {
		if writeCreditError(w, r, err) {
			return
		}
	}
	if creditRow.DebitTimeLocal == nil || strings.TrimSpace(*creditRow.DebitTimeLocal) == "" {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_INVALID_DEBIT_TIME")
		return
	}
	n, err := sqlcdb.New(sqlDB).BackdateFirstUnappliedScheduledPayment(ctx, creditID)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	if n == 0 {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	tz, err := userTimezone(ctx, sqlDB, info.User.ID)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	cutoff, err := TodayCutoffUTC(tz, time_util.NowUTC())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	applied, err := ApplyDuePayments(ctx, sqlDB, creditRow.OwnerUserID, cutoff, strings.TrimSpace(*creditRow.DebitTimeLocal))
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, map[string]any{"applied": applied})
}

func parseCreateInput(req createCreditRequest) (CreateInput, error) {
	principal, err := money.ParseAmount(req.PrincipalAmount)
	if err != nil {
		return CreateInput{}, errors.New("некорректная сумма кредита")
	}
	paid := int64(0)
	if len(req.PaidAmount) > 0 && string(req.PaidAmount) != "null" {
		paid, err = money.ParseAmount(req.PaidAmount)
		if err != nil {
			return CreateInput{}, errors.New("некорректная уплаченная сумма")
		}
	}
	issueDate, err := time_util.ParseUTC(req.IssueDate)
	if err != nil {
		return CreateInput{}, err
	}
	interval := PaymentInterval(req.PaymentInterval)
	if interval == "" {
		interval = IntervalMonth
	}
	if !interval.Valid() {
		return CreateInput{}, errors.New("некорректная периодичность платежей")
	}
	if req.TermMonths <= 0 {
		return CreateInput{}, errors.New("срок должен быть положительным")
	}
	if req.DebitWalletID == "" {
		return CreateInput{}, errors.New("укажите счёт списания")
	}

	createTx := true
	if req.CreateTransactions != nil {
		createTx = *req.CreateTransactions
	}

	in := CreateInput{
		Name: req.Name, CreditKind: req.CreditKind, PrincipalAmount: principal, IssueDate: issueDate,
		TermMonths: req.TermMonths, InterestRate: req.InterestRate,
		PaymentInterval: interval, PaidAmount: paid, DebitWalletID: req.DebitWalletID,
		DebitTimeLocal: req.DebitTimeLocal, BankID: req.BankID,
		AddedRetroactively: req.AddedRetroactively, CreateTransactions: createTx,
	}
	if len(req.PropertyPrice) > 0 && string(req.PropertyPrice) != "null" {
		propertyPrice, err := money.ParseAmount(req.PropertyPrice)
		if err != nil {
			return CreateInput{}, errors.New("некорректная цена объекта")
		}
		in.PropertyPrice = &propertyPrice
	}
	if len(req.DownPayment) > 0 && string(req.DownPayment) != "null" {
		downPayment, err := money.ParseAmount(req.DownPayment)
		if err != nil {
			return CreateInput{}, errors.New("некорректный первоначальный взнос")
		}
		in.DownPayment = downPayment
	}
	if req.DownPaymentAffectsBalance != nil {
		in.DownPaymentAffectsBalance = *req.DownPaymentAffectsBalance
	}
	if req.DownPaymentWalletID != nil {
		in.DownPaymentWalletID = req.DownPaymentWalletID
	}
	if req.RetroactiveDebitCount != nil {
		in.RetroactiveDebitCount = *req.RetroactiveDebitCount
	}
	if req.PrincipalAffectsBalance != nil {
		in.PrincipalAffectsBalance = *req.PrincipalAffectsBalance
	}
	if req.FirstPaymentToday != nil {
		in.FirstPaymentToday = *req.FirstPaymentToday
	}
	if len(req.MonthlyPayment) > 0 && string(req.MonthlyPayment) != "null" {
		mp, err := money.ParseAmount(req.MonthlyPayment)
		if err != nil {
			return CreateInput{}, errors.New("некорректный ежемесячный платёж")
		}
		in.MonthlyPayment = &mp
	}
	for _, seed := range req.ScheduleSeed {
		d, err := time_util.ParseUTC(seed.PaymentDate)
		if err != nil {
			return CreateInput{}, err
		}
		amt, err := money.ParseAmount(seed.Amount)
		if err != nil {
			return CreateInput{}, errors.New("некорректная сумма в графике")
		}
		if amt <= 0 {
			return CreateInput{}, errors.New("сумма в графике должна быть положительной")
		}
		in.ScheduleSeed = append(in.ScheduleSeed, ScheduleSeed{PaymentDate: d, Amount: amt})
	}
	if interval == IntervalManual && len(in.ScheduleSeed) != req.TermMonths {
		return CreateInput{}, errors.New("укажите даты и суммы для всех платежей")
	}
	return in, nil
}

func parsePreviewInput(req previewScheduleRequest) (PreviewInput, error) {
	principal, err := money.ParseAmount(req.Principal)
	if err != nil {
		return PreviewInput{}, errors.New("некорректная сумма")
	}
	issueDate, err := time_util.ParseUTC(req.IssueDate)
	if err != nil {
		return PreviewInput{}, err
	}
	interval := PaymentInterval(req.PaymentInterval)
	if interval == "" {
		interval = IntervalMonth
	}
	term := req.TermMonths
	if term <= 0 {
		return PreviewInput{}, errors.New("укажите срок")
	}
	in := PreviewInput{
		Principal: principal, CreditKind: req.CreditKind, TermMonths: req.TermMonths, InterestRate: req.InterestRate,
		PaymentInterval: interval, IssueDate: issueDate,
	}
	if req.FirstPaymentToday != nil {
		in.FirstPaymentToday = *req.FirstPaymentToday
	}
	if len(req.MonthlyPayment) > 0 && string(req.MonthlyPayment) != "null" {
		mp, err := money.ParseAmount(req.MonthlyPayment)
		if err != nil {
			return PreviewInput{}, errors.New("некорректный платёж")
		}
		in.MonthlyPayment = &mp
	}
	for _, seed := range req.SeedPayments {
		d, err := time_util.ParseUTC(seed.PaymentDate)
		if err != nil {
			return PreviewInput{}, err
		}
		amt, err := money.ParseAmount(seed.Amount)
		if err != nil {
			return PreviewInput{}, errors.New("некорректная сумма seed")
		}
		if amt <= 0 {
			return PreviewInput{}, errors.New("сумма seed должна быть положительной")
		}
		in.SeedPayments = append(in.SeedPayments, ScheduleSeed{PaymentDate: d, Amount: amt})
	}
	if interval == IntervalManual && len(in.SeedPayments) != term {
		return PreviewInput{}, errors.New("укажите даты и суммы для всех платежей")
	}
	return in, nil
}

func writeCreditError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
	case errors.Is(err, ErrInvalidAmount):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_INVALID_AMOUNT")
	case errors.Is(err, ErrInvalidTerm):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_INVALID_TERM")
	case errors.Is(err, ErrInvalidWallet):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_NOT_FOUND")
	case errors.Is(err, ErrCurrencyMismatch):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CURRENCY_MISMATCH")
	case errors.Is(err, ErrWalletArchived):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_ARCHIVED")
	case errors.Is(err, ErrAlreadyClosed):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_CLOSED")
	case errors.Is(err, ErrInvalidInterval):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_INVALID_INTERVAL")
	case errors.Is(err, ErrInvalidDebitTime):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_INVALID_DEBIT_TIME")
	case errors.Is(err, ErrInvalidBank):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_BANK_NOT_FOUND")
	case errors.Is(err, ErrPlannedNotAllowed):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_SYSTEM_CATEGORY_PLANNED")
	case errors.Is(err, ErrInvalidCreditKind):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_INVALID_KIND")
	case errors.Is(err, ErrInvalidMortgageFields):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_INVALID_MORTGAGE")
	case errors.Is(err, ErrPrincipalIncomePastPayment):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_PRINCIPAL_INCOME_PAST_PAYMENT")
	case errors.Is(err, ErrInvalidPrincipalIncome):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_INVALID_PRINCIPAL_INCOME")
	case errors.Is(err, ErrCreditBankLocked):
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "CONFLICT_CREDIT_BANK_LOCKED")
	case errors.Is(err, ErrNoPendingPayment):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_NO_PENDING_PAYMENT")
	case errors.Is(err, ErrAttachForbidden):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_ATTACH_FORBIDDEN")
	case errors.Is(err, ErrTransactionNotFound):
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound, "ERR_TRANSACTION_NOT_FOUND")
	case errors.Is(err, ErrCannotRemoveRetroactive):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_CANNOT_REMOVE_RETRO")
	case errors.Is(err, ErrOnlyLatestPaymentDelete):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_ONLY_LATEST_DELETE")
	case errors.Is(err, ErrInvalidRetroactiveDebit):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_INVALID_RETRO_DEBIT")
	case errors.Is(err, ErrCannotEditPayment):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_CANNOT_EDIT_PAYMENT")
	case errors.Is(err, ErrCompleteParamsRequired):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_COMPLETE_DATE")
	case errors.Is(err, ErrMonthlyPaymentTooLowForInterest):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_INVALID_PAYMENT")
	case errors.Is(err, ErrMonthlyPaymentTooHighForTerm):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_INVALID_PAYMENT")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}
