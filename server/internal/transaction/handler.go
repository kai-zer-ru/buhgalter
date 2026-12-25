package transaction

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/credit"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/debt"
	"github.com/kai-zer-ru/buhgalter/internal/money"
	"github.com/kai-zer-ru/buhgalter/internal/scope"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

type Handler struct {
	Store *db.Handle
	Audit *audit.Logger
}

type createRequest struct {
	WalletID        string    `json:"wallet_id"`
	Type            string    `json:"type"`
	Amount          string    `json:"amount"`
	Description     *string   `json:"description"`
	CategoryID      *string   `json:"category_id"`
	SubcategoryID   *string   `json:"subcategory_id"`
	SubcategoryName *string   `json:"subcategory_name"`
	StoreID         *string   `json:"store_id"`
	ShopID          *string   `json:"shop_id"`
	ShopName        *string   `json:"shop_name"`
	TagIDs          *[]string `json:"tag_ids"`
	TagNames        *[]string `json:"tag_names"`
	TransactionDate string    `json:"transaction_date"`
}

type TransferRequest struct {
	FromWalletID    string  `json:"from_wallet_id"`
	ToWalletID      string  `json:"to_wallet_id"`
	Amount          string  `json:"amount"`
	ToAmount        *string `json:"to_amount,omitempty"`
	Commission      *string `json:"commission,omitempty"`
	Description     *string `json:"description"`
	TransactionDate string  `json:"transaction_date"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	result, err := ListOwned(r.Context(), h.Store.DB(), scope.FilterOwnerIDs(info.Scope, q.Get("scope")), info.User.ID, ListFilters{
		WalletID:   q.Get("wallet_id"),
		Type:       q.Get("type"),
		CategoryID: q.Get("category_id"),
		StoreID:    q.Get("store_id"),
		Kind:       q.Get("kind"),
		From:       q.Get("from"),
		To:         q.Get("to"),
		Search:     q.Get("search"),
		ShopID:     q.Get("shop_id"),
		TagID:      q.Get("tag_id"),
		Sort:       q.Get("sort"),
		Page:       page,
		Limit:      limit,
	})
	if errors.Is(err, ErrInvalidDate) {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_PERIOD_DATE")
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) Inbox(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	result, err := ListInboxOwned(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), page, limit, q.Get("sort"))
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) InboxCount(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	n, err := CountInboxOwned(r.Context(), h.Store.DB(), info.Scope.OwnerIDs())
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, map[string]int64{"count": n})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	tx, err := GetOwned(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), info.User.ID, id)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, tx)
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
	in, err := parseCreateInput(req)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	tx, err := CreateOwned(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), info.User.ID, in)
	if writeTxError(w, r, err) {
		return
	}
	_ = h.Audit.Log("transaction.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"transaction_id": tx.ID})
	app_error.WriteJSON(w, http.StatusCreated, tx)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req createRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	in, err := parseCreateInput(req)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	tx, err := UpdateOwned(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), info.User.ID, id, UpdateInput(in))
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if writeTxError(w, r, err) {
		return
	}
	_ = h.Audit.Log("transaction.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"transaction_id": id})
	app_error.WriteJSON(w, http.StatusOK, tx)
}

type clockRequest struct {
	Time string `json:"time"`
}

func (h *Handler) UpdateClock(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	var req clockRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	hour, minute, err := parseClock(req.Time)
	if err != nil {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TX_CLOCK_INVALID")
		return
	}
	tx, err := UpdateCreditPaymentClock(r.Context(), h.Store.DB(), info.User.ID, id, hour, minute)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if writeTxError(w, r, err) {
		return
	}
	_ = h.Audit.Log("transaction.update_clock", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"transaction_id": id})
	app_error.WriteJSON(w, http.StatusOK, tx)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	err := DeleteOwned(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), info.User.ID, id)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if errors.Is(err, debt.ErrLinkedTransactionProtected) {
		app_error.WriteR(w, r, http.StatusConflict, app_error.Conflict, "ERR_LINKED_TX_DELETE")
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	_ = h.Audit.Log("transaction.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"transaction_id": id})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Activate(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	tx, err := Activate(r.Context(), h.Store.DB(), info.User.ID, id)
	if errors.Is(err, ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, tx)
}

func (h *Handler) CreateTransfer(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req TransferRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	in, err := ParseTransferInput(req)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	tr, err := CreateTransferOwned(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), info.User.ID, in)
	if writeTxError(w, r, err) {
		return
	}
	_ = h.Audit.Log("transfer.create", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"group_id": tr.GroupID})
	app_error.WriteJSON(w, http.StatusCreated, tr)
}

func (h *Handler) UpdateTransfer(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	groupID := chi.URLParam(r, "group_id")
	var req TransferRequest
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	in, err := ParseTransferInput(req)
	if err != nil {
		app_error.WriteDetail(w, r, http.StatusBadRequest, app_error.ValidationError, app_error.ValidationError, err.Error())
		return
	}
	tr, err := UpdateTransferOwned(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), info.User.ID, groupID, in)
	if errors.Is(err, ErrTransferNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if writeTxError(w, r, err) {
		return
	}
	_ = h.Audit.Log("transfer.update", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"group_id": groupID})
	app_error.WriteJSON(w, http.StatusOK, tr)
}

func (h *Handler) DeleteTransfer(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	groupID := chi.URLParam(r, "group_id")
	err := DeleteTransferOwned(r.Context(), h.Store.DB(), info.Scope.OwnerIDs(), info.User.ID, groupID)
	if errors.Is(err, ErrTransferNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if writeTxError(w, r, err) {
		return
	}
	_ = h.Audit.Log("transfer.delete", info.User.ID, info.User.Login, auth.ClientIP(r), map[string]any{"group_id": groupID})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) WalletBalance(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	row, err := queries(h.Store.DB()).GetWalletByID(r.Context(), sqlcdb.GetWalletByIDParams{ID: id, OwnerIds: info.Scope.OwnerIDs()})
	if errors.Is(err, sql.ErrNoRows) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return
	}
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	ab, err := EnrichWalletBalance(r.Context(), h.Store.DB(), row.UserID, row.ID, row.Name, row.Type, row.BankIcon, row.InitialBalance, row.CreditLimit)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, ab)
}

func (h *Handler) WalletsSummary(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	ownerIDs := scope.FilterOwnerIDs(info.Scope, r.URL.Query().Get("scope"))
	summary, err := WalletsSummaryForOwners(r.Context(), h.Store.DB(), info.User.ID, ownerIDs)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, summary)
}

func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	ownerIDs := scope.FilterOwnerIDs(info.Scope, r.URL.Query().Get("scope"))
	dash, err := DashboardForOwners(r.Context(), h.Store.DB(), info.User.ID, ownerIDs)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	app_error.WriteJSON(w, http.StatusOK, dash)
}

func parseCreateInput(req createRequest) (CreateInput, error) {
	amount, err := money.ParseRubles(req.Amount)
	if err != nil || amount <= 0 {
		return CreateInput{}, errors.New("некорректная сумма")
	}
	txDate, err := time_util.ParseUTC(req.TransactionDate)
	if err != nil {
		return CreateInput{}, errors.New("некорректная дата операции")
	}
	in := CreateInput{
		WalletID:        req.WalletID,
		Type:            req.Type,
		Amount:          amount,
		Description:     req.Description,
		CategoryID:      req.CategoryID,
		SubcategoryID:   req.SubcategoryID,
		SubcategoryName: req.SubcategoryName,
		StoreID:         req.StoreID,
		ShopID:          req.ShopID,
		ShopName:        req.ShopName,
		TransactionDate: txDate,
	}
	if req.TagIDs != nil {
		in.TagIDs = *req.TagIDs
		in.SetTags = true
	}
	if req.TagNames != nil {
		in.TagNames = *req.TagNames
		in.SetTags = true
	}
	return in, nil
}

func ParseTransferInput(req TransferRequest) (TransferInput, error) {
	amount, err := money.ParseRubles(req.Amount)
	if err != nil || amount <= 0 {
		return TransferInput{}, errors.New("некорректная сумма")
	}
	var commission int64
	if req.Commission != nil && strings.TrimSpace(*req.Commission) != "" {
		commission, err = money.ParseRubles(*req.Commission)
		if err != nil || commission < 0 {
			return TransferInput{}, errors.New("некорректная комиссия")
		}
	}
	var toAmount int64
	if req.ToAmount != nil && strings.TrimSpace(*req.ToAmount) != "" {
		toAmount, err = money.ParseRubles(*req.ToAmount)
		if err != nil || toAmount <= 0 {
			return TransferInput{}, errors.New("некорректная сумма зачисления")
		}
	}
	txDate, err := time_util.ParseUTC(req.TransactionDate)
	if err != nil {
		return TransferInput{}, errors.New("некорректная дата операции")
	}
	return TransferInput{
		FromWalletID:    req.FromWalletID,
		ToWalletID:      req.ToWalletID,
		Amount:          amount,
		ToAmount:        toAmount,
		Commission:      commission,
		Description:     req.Description,
		TransactionDate: txDate,
	}, nil
}

func writeTxError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrInvalidType):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TX_TYPE")
	case errors.Is(err, ErrTypeChange):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TX_TYPE_CHANGE")
	case errors.Is(err, ErrInvalidAmount):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TX_AMOUNT_POSITIVE")
	case errors.Is(err, ErrScopeMismatch):
		app_error.WriteR(w, r, http.StatusBadRequest, "ERR_SCOPE_MISMATCH")
	case errors.Is(err, ErrTransferForeign):
		app_error.WriteR(w, r, http.StatusForbidden, "ERR_TRANSFER_FOREIGN_WALLET")
	case errors.Is(err, ErrInvalidWallet):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_NOT_FOUND")
	case errors.Is(err, ErrWalletArchived):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_ARCHIVED")
	case errors.Is(err, ErrInvalidCategory):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_NOT_FOUND")
	case errors.Is(err, ErrCategoryTypeMatch):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CATEGORY_TYPE_MISMATCH")
	case errors.Is(err, ErrSystemCategoryPlanned):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_SYSTEM_CATEGORY_PLANNED")
	case errors.Is(err, credit.ErrCannotEditPayment):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_CANNOT_EDIT_PAYMENT")
	case errors.Is(err, ErrInvalidClock):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TX_CLOCK_INVALID")
	case errors.Is(err, ErrClockNotCreditPayment):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TX_CLOCK_NOT_CREDIT")
	case errors.Is(err, ErrInvalidSubcategory):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_SUBCATEGORY_NOT_FOUND")
	case errors.Is(err, ErrInvalidMerchant):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_MERCHANT_NOT_FOUND")
	case errors.Is(err, ErrStoreExpenseOnly):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_STORE_EXPENSE_ONLY")
	case errors.Is(err, ErrInvalidTag):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TAG_NOT_FOUND")
	case errors.Is(err, ErrSameWallet):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TRANSFER_SAME_WALLET")
	case errors.Is(err, ErrUseTransfersEndpoint):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_USE_TRANSFERS_ENDPOINT")
	case errors.Is(err, ErrTransferToAmountRequired):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TRANSFER_TO_AMOUNT_REQUIRED")
	case errors.Is(err, ErrTransferToAmountMismatch):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TRANSFER_TO_AMOUNT_MISMATCH")
	case errors.Is(err, ErrCurrencyMismatch):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CURRENCY_MISMATCH")
	case errors.Is(err, ErrCommissionLinked):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_COMMISSION_LINKED")
	case errors.Is(err, ErrDepositOrdinary):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DEPOSIT_ORDINARY")
	case errors.Is(err, ErrDepositBeforeOpen):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_DEPOSIT_BEFORE_OPEN")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}
