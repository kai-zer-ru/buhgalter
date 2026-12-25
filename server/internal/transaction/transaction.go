package transaction

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/budget_notify"
	"github.com/kai-zer-ru/buhgalter/internal/category"
	"github.com/kai-zer-ru/buhgalter/internal/category_rule"
	"github.com/kai-zer-ru/buhgalter/internal/credit"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/debt"
	"github.com/kai-zer-ru/buhgalter/internal/money"
	"github.com/kai-zer-ru/buhgalter/internal/realtime"
	"github.com/kai-zer-ru/buhgalter/internal/scope"
	"github.com/kai-zer-ru/buhgalter/internal/shop"
	"github.com/kai-zer-ru/buhgalter/internal/tag"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

type Transaction struct {
	ID                   string     `json:"id"`
	OwnerUserID          string     `json:"-"`
	Scope                string     `json:"scope,omitempty"`
	CreatedBy            *PersonRef `json:"created_by"`
	WalletID             string     `json:"wallet_id"`
	WalletName           string     `json:"wallet_name,omitempty"`
	WalletStatus         string     `json:"wallet_status,omitempty"`
	Currency             string     `json:"currency"`
	TransferWalletName   string     `json:"transfer_wallet_name,omitempty"`
	TransferWalletStatus string     `json:"transfer_wallet_status,omitempty"`
	Type                 string     `json:"type"`
	Kind                 string     `json:"kind"`
	Amount               int64      `json:"amount"`
	AmountDisplay        string     `json:"amount_display"`
	Commission           int64      `json:"commission,omitempty"`
	CommissionDisplay    string     `json:"commission_display,omitempty"`
	Description          *string    `json:"description"`
	CategoryID           *string    `json:"category_id"`
	CategoryName         *string    `json:"category_name,omitempty"`
	CategoryIcon         *string    `json:"category_icon,omitempty"`
	CategoryIsSystem     bool       `json:"category_is_system,omitempty"`
	SubcategoryID        *string    `json:"subcategory_id"`
	SubcategoryName      *string    `json:"subcategory_name,omitempty"`
	SubcategoryIcon      *string    `json:"subcategory_icon,omitempty"`
	StoreID              *string    `json:"store_id,omitempty"`
	StoreName            *string    `json:"store_name,omitempty"`
	ReceiptImportID      *string    `json:"receipt_import_id,omitempty"`
	TransferGroupID      *string    `json:"transfer_group_id,omitempty"`
	TransferWalletID     *string    `json:"transfer_wallet_id,omitempty"`
	TransferWalletMasked bool       `json:"transfer_wallet_masked,omitempty"`
	TransferWalletLabel  string     `json:"transfer_wallet_label,omitempty"`
	TransferIsOut        bool       `json:"transfer_is_out,omitempty"`
	CreditPaymentLinked  bool       `json:"credit_payment_linked,omitempty"`
	InterestAccrual      bool       `json:"interest_accrual,omitempty"`
	InterestPeriodFrom   string     `json:"interest_period_from,omitempty"`
	InterestPeriodTo     string     `json:"interest_period_to,omitempty"`
	InterestCalculated   *int64     `json:"interest_calculated_amount,omitempty"`
	SubscriptionID       *string    `json:"subscription_id,omitempty"`
	ShopID               *string    `json:"shop_id,omitempty"`
	ShopName             *string    `json:"shop_name,omitempty"`
	ShopIcon             *string    `json:"shop_icon,omitempty"`
	Tags                 []tag.Ref  `json:"tags"`
	TransactionDate      string     `json:"transaction_date"`
	CreatedAt            string     `json:"created_at"`
	UpdatedAt            string     `json:"updated_at"`
}

type ListFilters struct {
	WalletID   string
	Type       string
	CategoryID string
	StoreID    string
	Kind       string
	From       string
	To         string
	Search     string
	ShopID     string
	TagID      string
	Currency   string
	Sort       string
	Page       int
	Limit      int
}

type ListMeta struct {
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
	Total int64 `json:"total"`
}

type ListResult struct {
	Data                []Transaction `json:"data"`
	Meta                ListMeta      `json:"meta"`
	Currency            string        `json:"currency,omitempty"`
	AvailableCurrencies []string      `json:"available_currencies,omitempty"`
}

var (
	ErrNotFound                 = errors.New("transaction not found")
	ErrTransferNotFound         = errors.New("transfer not found")
	ErrInvalidType              = errors.New("invalid transaction type")
	ErrDepositOrdinary          = errors.New("deposit accepts transfers and interest only")
	ErrDepositBeforeOpen        = errors.New("operation before deposit opened_on")
	ErrInvalidWallet            = errors.New("invalid wallet")
	ErrWalletArchived           = errors.New("wallet is archived")
	ErrInvalidCategory          = errors.New("invalid category")
	ErrCategoryTypeMatch        = errors.New("category type mismatch")
	ErrInvalidSubcategory       = errors.New("invalid subcategory")
	ErrInvalidDate              = errors.New("invalid transaction date")
	ErrInvalidAmount            = errors.New("invalid amount")
	ErrSameWallet               = errors.New("same wallet for transfer")
	ErrSystemCategoryPlanned    = errors.New("system category cannot be planned")
	ErrTypeChange               = errors.New("transaction type cannot be changed")
	ErrUseTransfersEndpoint     = errors.New("use transfer endpoint to update transfers")
	ErrCommissionLinked         = errors.New("commission is linked to transfer")
	ErrInvalidMerchant          = errors.New("invalid shop")
	ErrInvalidTag               = errors.New("invalid tag")
	ErrTransferToAmountRequired = errors.New("to_amount is required for a cross-currency transfer")
	ErrTransferToAmountMismatch = errors.New("to_amount must equal amount for a same-currency transfer")
	ErrCurrencyMismatch         = money.ErrCurrencyMismatch
)

func isTransferCommission(tx Transaction) bool {
	return tx.Type == "expense" && tx.TransferGroupID != nil && *tx.TransferGroupID != ""
}

func queries(db sqlcdb.DBTX) *sqlcdb.Queries {
	return sqlcdb.New(db)
}

func txFromGetRow(row sqlcdb.GetTransactionByIDRow) Transaction {
	return withRowMeta(txFromFields(
		row.ID, row.WalletID, row.Type, row.Kind, row.Amount, int64(row.Commission), row.Description,
		row.CategoryID, row.SubcategoryID, row.TransferGroupID, row.TransferWalletID, row.SubscriptionID, row.ShopID,
		row.StoreID, row.ReceiptImportID, row.StoreName,
		row.TransactionDate, row.CreatedAt, row.UpdatedAt,
		row.ShopName, row.ShopIcon, row.CategoryName, row.CategoryIcon, row.CategoryIsSystem, row.SubcategoryName, row.SubcategoryIcon, row.WalletName, row.WalletStatus, row.WalletCurrency, row.TransferWalletName, row.TransferWalletStatus,
		int64(row.TransferIsOut), int64(row.CreditPaymentLinked),
	), row.UserID, row.CreatedByUserID, row.CreatedByDisplayName)
}

func txFromListDesc(row sqlcdb.ListTransactionsFilteredDateDescRow) Transaction {
	return withRowMeta(txFromFields(
		row.ID, row.WalletID, row.Type, row.Kind, row.Amount, int64(row.Commission), row.Description,
		row.CategoryID, row.SubcategoryID, row.TransferGroupID, row.TransferWalletID, row.SubscriptionID, row.ShopID,
		row.StoreID, row.ReceiptImportID, row.StoreName,
		row.TransactionDate, row.CreatedAt, row.UpdatedAt,
		row.ShopName, row.ShopIcon, row.CategoryName, row.CategoryIcon, row.CategoryIsSystem, row.SubcategoryName, row.SubcategoryIcon, row.WalletName, row.WalletStatus, row.WalletCurrency, row.TransferWalletName, row.TransferWalletStatus,
		int64(row.TransferIsOut), int64(row.CreditPaymentLinked),
	), row.UserID, row.CreatedByUserID, row.CreatedByDisplayName)
}

func txFromListAsc(row sqlcdb.ListTransactionsFilteredDateAscRow) Transaction {
	return withRowMeta(txFromFields(
		row.ID, row.WalletID, row.Type, row.Kind, row.Amount, int64(row.Commission), row.Description,
		row.CategoryID, row.SubcategoryID, row.TransferGroupID, row.TransferWalletID, row.SubscriptionID, row.ShopID,
		row.StoreID, row.ReceiptImportID, row.StoreName,
		row.TransactionDate, row.CreatedAt, row.UpdatedAt,
		row.ShopName, row.ShopIcon, row.CategoryName, row.CategoryIcon, row.CategoryIsSystem, row.SubcategoryName, row.SubcategoryIcon, row.WalletName, row.WalletStatus, row.WalletCurrency, row.TransferWalletName, row.TransferWalletStatus,
		int64(row.TransferIsOut), int64(row.CreditPaymentLinked),
	), row.UserID, row.CreatedByUserID, row.CreatedByDisplayName)
}

func txFromInboxDesc(row sqlcdb.ListInboxTransactionsDateDescRow) Transaction {
	return withRowMeta(txFromFields(
		row.ID, row.WalletID, row.Type, row.Kind, row.Amount, int64(row.Commission), row.Description,
		row.CategoryID, row.SubcategoryID, row.TransferGroupID, row.TransferWalletID, row.SubscriptionID, row.ShopID,
		row.StoreID, row.ReceiptImportID, row.StoreName,
		row.TransactionDate, row.CreatedAt, row.UpdatedAt,
		row.ShopName, row.ShopIcon, row.CategoryName, row.CategoryIcon, row.CategoryIsSystem, row.SubcategoryName, row.SubcategoryIcon, row.WalletName, row.WalletStatus, row.WalletCurrency, row.TransferWalletName, row.TransferWalletStatus,
		int64(row.TransferIsOut), int64(row.CreditPaymentLinked),
	), row.UserID, row.CreatedByUserID, row.CreatedByDisplayName)
}

func txFromInboxAsc(row sqlcdb.ListInboxTransactionsDateAscRow) Transaction {
	return withRowMeta(txFromFields(
		row.ID, row.WalletID, row.Type, row.Kind, row.Amount, int64(row.Commission), row.Description,
		row.CategoryID, row.SubcategoryID, row.TransferGroupID, row.TransferWalletID, row.SubscriptionID, row.ShopID,
		row.StoreID, row.ReceiptImportID, row.StoreName,
		row.TransactionDate, row.CreatedAt, row.UpdatedAt,
		row.ShopName, row.ShopIcon, row.CategoryName, row.CategoryIcon, row.CategoryIsSystem, row.SubcategoryName, row.SubcategoryIcon, row.WalletName, row.WalletStatus, row.WalletCurrency, row.TransferWalletName, row.TransferWalletStatus,
		int64(row.TransferIsOut), int64(row.CreditPaymentLinked),
	), row.UserID, row.CreatedByUserID, row.CreatedByDisplayName)
}

func txFromRecent(row sqlcdb.ListRecentTransactionsRow) Transaction {
	return withRowMeta(txFromFields(
		row.ID, row.WalletID, row.Type, row.Kind, row.Amount, int64(row.Commission), row.Description,
		row.CategoryID, row.SubcategoryID, row.TransferGroupID, row.TransferWalletID, row.SubscriptionID, row.ShopID,
		row.StoreID, row.ReceiptImportID, row.StoreName,
		row.TransactionDate, row.CreatedAt, row.UpdatedAt,
		row.ShopName, row.ShopIcon, row.CategoryName, row.CategoryIcon, row.CategoryIsSystem, row.SubcategoryName, row.SubcategoryIcon, row.WalletName, row.WalletStatus, row.WalletCurrency, row.TransferWalletName, row.TransferWalletStatus,
		int64(row.TransferIsOut), int64(row.CreditPaymentLinked),
	), row.UserID, row.CreatedByUserID, row.CreatedByDisplayName)
}

func txFromGroupRow(row sqlcdb.ListTransactionsByTransferGroupRow) Transaction {
	return withRowMeta(txFromFields(
		row.ID, row.WalletID, row.Type, row.Kind, row.Amount, 0, row.Description,
		row.CategoryID, row.SubcategoryID, row.TransferGroupID, row.TransferWalletID, row.SubscriptionID, row.ShopID,
		row.StoreID, row.ReceiptImportID, row.StoreName,
		row.TransactionDate, row.CreatedAt, row.UpdatedAt,
		row.ShopName, row.ShopIcon, row.CategoryName, row.CategoryIcon, row.CategoryIsSystem, row.SubcategoryName, row.SubcategoryIcon, row.WalletName, row.WalletStatus, row.WalletCurrency, row.TransferWalletName, row.TransferWalletStatus,
		int64(row.TransferIsOut), 0,
	), row.UserID, row.CreatedByUserID, row.CreatedByDisplayName)
}

func txFromFields(
	id, walletID, txType, kind string, amount, commission int64, description *string,
	categoryID, subcategoryID, transferGroupID, transferWalletID, subscriptionID, merchantID *string,
	storeID, receiptImportID, storeName *string,
	transactionDate, createdAt, updatedAt string,
	merchantName, merchantIcon, categoryName, categoryIcon *string, categoryIsSystem *bool, subcategoryName, subcategoryIcon, walletName, walletStatus, walletCurrency, transferWalletName, transferWalletStatus *string,
	transferIsOut, creditPaymentLinked int64,
) Transaction {
	t := Transaction{
		ID:               id,
		WalletID:         walletID,
		Type:             txType,
		Kind:             kind,
		Amount:           amount,
		AmountDisplay:    money.FormatRubles(amount),
		Description:      description,
		CategoryID:       categoryID,
		SubcategoryID:    subcategoryID,
		StoreID:          storeID,
		StoreName:        storeName,
		ReceiptImportID:  receiptImportID,
		TransferGroupID:  transferGroupID,
		TransferWalletID: transferWalletID,
		SubscriptionID:   subscriptionID,
		ShopID:           merchantID,
		ShopName:         merchantName,
		ShopIcon:         merchantIcon,
		Tags:             []tag.Ref{},
		TransactionDate:  transactionDate,
		CreatedAt:        createdAt,
		UpdatedAt:        updatedAt,
		CategoryName:     categoryName,
		CategoryIcon:     categoryIcon,
		SubcategoryName:  subcategoryName,
		SubcategoryIcon:  subcategoryIcon,
	}
	if categoryIsSystem != nil {
		t.CategoryIsSystem = *categoryIsSystem
	}
	if walletName != nil {
		t.WalletName = *walletName
	}
	if walletStatus != nil {
		t.WalletStatus = *walletStatus
	}
	if walletCurrency != nil {
		t.Currency = *walletCurrency
	}
	if transferWalletName != nil {
		t.TransferWalletName = *transferWalletName
	}
	if transferWalletStatus != nil {
		t.TransferWalletStatus = *transferWalletStatus
	}
	if txType == "transfer" {
		t.TransferIsOut = transferIsOut == 1
		if commission > 0 {
			t.Commission = commission
			t.CommissionDisplay = money.FormatRubles(commission)
		}
	}
	if creditPaymentLinked == 1 {
		t.CreditPaymentLinked = true
	}
	return t
}

func UserTimezone(ctx context.Context, db sqlcdb.DBTX, userID string) (string, error) {
	tz, err := queries(db).GetUserTimezone(ctx, userID)
	if err != nil {
		return "", err
	}
	if tz == "" {
		return "Europe/Moscow", nil
	}
	return tz, nil
}

func resolveKind(ctx context.Context, db sqlcdb.DBTX, userID string, txDate time.Time) (string, error) {
	tz, err := UserTimezone(ctx, db, userID)
	if err != nil {
		return "", err
	}
	future, err := time_util.IsFutureInTZ(txDate, time_util.NowUTC(), tz)
	if err != nil {
		return "", err
	}
	if future {
		return "future", nil
	}
	return "manual", nil
}

type CreateInput struct {
	WalletID           string
	Type               string
	Amount             int64
	Description        *string
	CategoryID         *string
	SubcategoryID      *string
	SubcategoryName    *string
	StoreID            *string
	ShopID             *string
	ShopName           *string
	TagIDs             []string
	TagNames           []string
	SetTags            bool // true if tag_ids/tag_names present in request (create always applies when set)
	TransactionDate    time.Time
	AllowDepositIncome bool
}

func Create(ctx context.Context, db *sql.DB, userID string, in CreateInput) (Transaction, error) {
	return CreateOwned(ctx, db, []string{userID}, userID, in)
}

func CreateOwned(ctx context.Context, db *sql.DB, ownerIDs []string, actorID string, in CreateInput) (Transaction, error) {
	if in.Type != "income" && in.Type != "expense" {
		return Transaction{}, ErrInvalidType
	}
	if in.Amount <= 0 {
		return Transaction{}, ErrInvalidAmount
	}
	ownerID, err := scope.PrincipalForWallet(ctx, db, ownerIDs, in.WalletID)
	if errors.Is(err, scope.ErrNotFound) {
		return Transaction{}, ErrInvalidWallet
	}
	if err != nil {
		return Transaction{}, err
	}
	userID := ownerID
	if err := validateActiveWallet(ctx, db, userID, in.WalletID); err != nil {
		return Transaction{}, err
	}
	if !(in.AllowDepositIncome && in.Type == "income") {
		if err := rejectDepositOrdinary(ctx, db, in.WalletID); err != nil {
			return Transaction{}, err
		}
	}
	if in.CategoryID != nil {
		if err := assertCatalogOwner(ctx, db, userID, *in.CategoryID); err != nil {
			return Transaction{}, err
		}
	}
	if in.SubcategoryID != nil {
		if err := assertSubcategoryOwner(ctx, db, userID, *in.SubcategoryID); err != nil {
			return Transaction{}, err
		}
	}
	if in.ShopID != nil {
		if err := assertMerchantOwner(ctx, db, userID, *in.ShopID); err != nil {
			return Transaction{}, err
		}
	}
	for _, tid := range in.TagIDs {
		if err := assertTagOwner(ctx, db, userID, tid); err != nil {
			return Transaction{}, err
		}
	}
	if in.StoreID != nil {
		if err := assertStoreOwner(ctx, db, userID, *in.StoreID); err != nil {
			return Transaction{}, err
		}
	}
	catID := in.CategoryID
	subIDPtr := in.SubcategoryID
	if err := category_rule.ApplySilentTextCategory(ctx, db, userID, &catID, &subIDPtr, in.Description); err != nil {
		return Transaction{}, err
	}
	in.CategoryID = catID
	in.SubcategoryID = subIDPtr
	subID, err := resolveSubcategory(ctx, db, userID, in.CategoryID, in.SubcategoryID, in.SubcategoryName)
	if err != nil {
		return Transaction{}, err
	}
	if err := validateCategoryForType(ctx, db, userID, in.CategoryID, in.Type); err != nil {
		return Transaction{}, err
	}
	merchantID, err := resolveMerchant(ctx, db, userID, in.ShopID, in.ShopName)
	if err != nil {
		return Transaction{}, err
	}
	tagIDs, err := resolveTags(ctx, db, userID, in.TagIDs, in.TagNames)
	if err != nil {
		return Transaction{}, err
	}

	kind, err := resolveKind(ctx, db, userID, in.TransactionDate)
	if err != nil {
		return Transaction{}, err
	}
	if err := validatePlannedForCategory(ctx, db, userID, in.CategoryID, kind); err != nil {
		return Transaction{}, err
	}
	resolvedStoreID, err := resolveStoreIDForExpense(ctx, db, userID, in.Type, merchantID, in.StoreID, nil)
	if err != nil {
		return Transaction{}, err
	}
	if err := validateStoreForType(in.Type, resolvedStoreID); err != nil {
		return Transaction{}, err
	}
	if resolvedStoreID != nil && *resolvedStoreID != "" {
		if err := validateStoreOwner(ctx, db, userID, *resolvedStoreID); err != nil {
			return Transaction{}, err
		}
	}

	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	txDate := time_util.FormatUTC(in.TransactionDate)
	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Transaction{}, err
	}
	defer func() { _ = dbTx.Rollback() }()
	if err := queries(dbTx).InsertTransaction(ctx, sqlcdb.InsertTransactionParams{
		ID:               id,
		UserID:           userID,
		WalletID:         in.WalletID,
		Type:             in.Type,
		Kind:             kind,
		Amount:           in.Amount,
		Description:      in.Description,
		CategoryID:       in.CategoryID,
		SubcategoryID:    subID,
		TransferGroupID:  nil,
		TransferWalletID: nil,
		StoreID:          resolvedStoreID,
		ReceiptImportID:  nil,
		ReceiptItemIndex: nil,
		TransactionDate:  txDate,
		AffectsBalance:   true,
		SubscriptionID:   nil,
		ShopID:           merchantID,
		CreatedByUserID:  &actorID,
		CreatedAt:        now,
		UpdatedAt:        now,
	}); err != nil {
		return Transaction{}, fmt.Errorf("insert transaction: %w", err)
	}
	if err := tag.SetForTransaction(ctx, dbTx, id, tagIDs); err != nil {
		return Transaction{}, err
	}
	if err := refreshBalancesOnTx(ctx, dbTx, userID, in.WalletID); err != nil {
		return Transaction{}, err
	}
	if err := dbTx.Commit(); err != nil {
		return Transaction{}, err
	}
	notifyBalancesAfterCommit(ctx, db, userID, in.TransactionDate, in.WalletID)
	maybeNotifyBudget(ctx, db, userID, in.Type)
	return GetOwned(ctx, db, ownerIDs, actorID, id)
}

type UpdateInput struct {
	WalletID           string
	Type               string
	Amount             int64
	Description        *string
	CategoryID         *string
	SubcategoryID      *string
	SubcategoryName    *string
	StoreID            *string
	ShopID             *string
	ShopName           *string
	TagIDs             []string
	TagNames           []string
	SetTags            bool
	TransactionDate    time.Time
	AllowDepositIncome bool
}

func UpdateOwned(ctx context.Context, db *sql.DB, ownerIDs []string, actorID, id string, in UpdateInput) (Transaction, error) {
	existing, err := GetOwned(ctx, db, ownerIDs, actorID, id)
	if err != nil {
		return Transaction{}, err
	}
	userID := existing.OwnerUserID
	if err := credit.GuardTransactionUpdate(ctx, db, userID, id); err != nil {
		return Transaction{}, err
	}
	if err := guardDepositInterestUpdate(ctx, db, existing); err != nil {
		return Transaction{}, err
	}
	if isTransferCommission(existing) {
		return Transaction{}, ErrCommissionLinked
	}
	if existing.TransferGroupID != nil && *existing.TransferGroupID != "" {
		return Transaction{}, ErrUseTransfersEndpoint
	}
	if existing.Type != "income" && existing.Type != "expense" {
		return Transaction{}, ErrInvalidType
	}
	if in.Type != existing.Type {
		return Transaction{}, ErrTypeChange
	}
	in.Type = existing.Type
	if in.Amount <= 0 {
		return Transaction{}, ErrInvalidAmount
	}
	ownerID, err := scope.PrincipalForWallet(ctx, db, ownerIDs, in.WalletID)
	if errors.Is(err, scope.ErrNotFound) {
		return Transaction{}, ErrInvalidWallet
	}
	if err != nil {
		return Transaction{}, err
	}
	if ownerID != existing.OwnerUserID {
		return Transaction{}, ErrInvalidWallet
	}
	userID = existing.OwnerUserID
	if err := validateActiveWallet(ctx, db, userID, in.WalletID); err != nil {
		return Transaction{}, err
	}
	if existing.InterestAccrual {
		if in.WalletID != existing.WalletID {
			return Transaction{}, ErrDepositOrdinary
		}
		if !sameUTCDay(existing.TransactionDate, in.TransactionDate) {
			return Transaction{}, ErrInvalidDate
		}
	}
	if in.CategoryID != nil {
		if err := assertCatalogOwner(ctx, db, userID, *in.CategoryID); err != nil {
			return Transaction{}, err
		}
	}
	if in.SubcategoryID != nil {
		if err := assertSubcategoryOwner(ctx, db, userID, *in.SubcategoryID); err != nil {
			return Transaction{}, err
		}
	}
	if in.ShopID != nil {
		if err := assertMerchantOwner(ctx, db, userID, *in.ShopID); err != nil {
			return Transaction{}, err
		}
	}
	if in.SetTags {
		for _, tid := range in.TagIDs {
			if err := assertTagOwner(ctx, db, userID, tid); err != nil {
				return Transaction{}, err
			}
		}
	}
	if in.StoreID != nil {
		if err := assertStoreOwner(ctx, db, userID, *in.StoreID); err != nil {
			return Transaction{}, err
		}
	}
	subID, err := resolveSubcategory(ctx, db, userID, in.CategoryID, in.SubcategoryID, in.SubcategoryName)
	if err != nil {
		return Transaction{}, err
	}
	if err := validateCategoryForType(ctx, db, userID, in.CategoryID, in.Type); err != nil {
		return Transaction{}, err
	}
	merchantID, err := resolveMerchant(ctx, db, userID, in.ShopID, in.ShopName)
	if err != nil {
		return Transaction{}, err
	}
	var tagIDs []string
	if in.SetTags {
		tagIDs, err = resolveTags(ctx, db, userID, in.TagIDs, in.TagNames)
		if err != nil {
			return Transaction{}, err
		}
	}
	kind, err := resolveKind(ctx, db, userID, in.TransactionDate)
	if err != nil {
		return Transaction{}, err
	}
	if err := validatePlannedForCategory(ctx, db, userID, in.CategoryID, kind); err != nil {
		return Transaction{}, err
	}
	resolvedStoreID, err := resolveStoreIDForExpense(ctx, db, userID, in.Type, merchantID, in.StoreID, existing.ReceiptImportID)
	if err != nil {
		return Transaction{}, err
	}
	if err := validateStoreForType(in.Type, resolvedStoreID); err != nil {
		return Transaction{}, err
	}
	if resolvedStoreID != nil && *resolvedStoreID != "" {
		if err := validateStoreOwner(ctx, db, userID, *resolvedStoreID); err != nil {
			return Transaction{}, err
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Transaction{}, err
	}
	defer func() { _ = dbTx.Rollback() }()
	if err := queries(dbTx).UpdateTransaction(ctx, sqlcdb.UpdateTransactionParams{
		WalletID:        in.WalletID,
		Type:            in.Type,
		Kind:            kind,
		Amount:          in.Amount,
		Description:     in.Description,
		CategoryID:      in.CategoryID,
		SubcategoryID:   subID,
		ShopID:          merchantID,
		StoreID:         resolvedStoreID,
		TransactionDate: time_util.FormatUTC(in.TransactionDate),
		UpdatedAt:       now,
		ID:              id,
		UserID:          userID,
	}); err != nil {
		return Transaction{}, err
	}
	if in.SetTags {
		if err := tag.SetForTransaction(ctx, dbTx, id, tagIDs); err != nil {
			return Transaction{}, err
		}
	}
	if err := refreshBalancesOnTx(ctx, dbTx, userID, uniqueWalletIDs(existing.WalletID, in.WalletID)...); err != nil {
		return Transaction{}, err
	}
	if err := dbTx.Commit(); err != nil {
		return Transaction{}, err
	}
	notifyBalancesAfterCommit(ctx, db, userID, in.TransactionDate, uniqueWalletIDs(existing.WalletID, in.WalletID)...)
	maybeNotifyBudget(ctx, db, userID, in.Type)
	if acc, err := queries(db).GetDepositAccrualByTx(ctx, &id); err == nil {
		_ = queries(db).UpdateDepositAccrualPosted(ctx, sqlcdb.UpdateDepositAccrualPostedParams{PostedAmount: in.Amount, ID: acc.ID})
	}
	return GetOwned(ctx, db, ownerIDs, actorID, id)
}

func GetByID(ctx context.Context, db *sql.DB, userID, id string) (Transaction, error) {
	return GetOwned(ctx, db, []string{userID}, userID, id)
}

func GetOwned(ctx context.Context, db *sql.DB, ownerIDs []string, actorID, id string) (Transaction, error) {
	row, err := queries(db).GetTransactionByID(ctx, sqlcdb.GetTransactionByIDParams{ID: id, OwnerIds: ownerIDs})
	if errors.Is(err, sql.ErrNoRows) {
		return Transaction{}, ErrNotFound
	}
	if err != nil {
		return Transaction{}, err
	}
	tx := txFromGetRow(row)
	tags, err := tag.ListForTransaction(ctx, db, id)
	if err != nil {
		return Transaction{}, err
	}
	tx.Tags = tags
	enrichReceiptCategoryDisplay(ctx, db, actorID, &tx)
	decorateVisible(ctx, db, actorID, ownerIDs, &tx)
	items := []Transaction{tx}
	if err := attachInterestAccruals(ctx, db, items); err != nil {
		return Transaction{}, err
	}
	return items[0], nil
}

func DeleteOwned(ctx context.Context, db *sql.DB, ownerIDs []string, actorID, id string) error {
	existing, err := GetOwned(ctx, db, ownerIDs, actorID, id)
	if err != nil {
		return err
	}
	userID := existing.OwnerUserID
	if isTransferCommission(existing) {
		return ErrCommissionLinked
	}
	if existing.TransferGroupID != nil && *existing.TransferGroupID != "" {
		return DeleteTransferOwned(ctx, db, ownerIDs, actorID, *existing.TransferGroupID)
	}
	if err := debt.GuardTransactionDelete(ctx, db, userID, id); err != nil {
		return err
	}

	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = dbTx.Rollback() }()

	q := queries(dbTx)
	if err := debt.OnTransactionDelete(ctx, q, userID, id); err != nil {
		return err
	}
	if err := credit.OnTransactionDelete(ctx, q, userID, id); err != nil {
		return err
	}
	if err := markDepositInterestSkipped(ctx, q, id); err != nil {
		return err
	}
	n, err := q.DeleteTransaction(ctx, sqlcdb.DeleteTransactionParams{ID: id, UserID: userID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	if err := dbTx.Commit(); err != nil {
		return err
	}
	asOf, _ := time_util.ParseUTC(existing.TransactionDate)
	if err := refreshWalletBalances(ctx, db, userID, asOf, existing.WalletID); err != nil {
		return err
	}
	maybeNotifyBudget(ctx, db, userID, existing.Type)
	return nil
}

func Activate(ctx context.Context, db *sql.DB, userID, id string) (Transaction, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	n, err := queries(db).ActivateTransaction(ctx, sqlcdb.ActivateTransactionParams{
		UpdatedAt: now,
		ID:        id,
		UserID:    userID,
	})
	if err != nil {
		return Transaction{}, err
	}
	if n == 0 {
		return Transaction{}, ErrNotFound
	}
	tx, err := GetByID(ctx, db, userID, id)
	if err != nil {
		return Transaction{}, err
	}
	asOf, _ := time_util.ParseUTC(tx.TransactionDate)
	if err := refreshWalletBalances(ctx, db, userID, asOf, tx.WalletID); err != nil {
		return Transaction{}, err
	}
	return tx, nil
}

func ActivateDueFutureTransactions(ctx context.Context, db *sql.DB, userID string) (int64, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	asOf := time_util.NowUTC()
	cutoff := time_util.FormatUTC(asOf)
	q := queries(db)
	n1, err := q.ActivateAppliedCreditFutureTransactions(ctx, sqlcdb.ActivateAppliedCreditFutureTransactionsParams{
		UpdatedAt:       now,
		UserID:          userID,
		TransactionDate: cutoff,
	})
	if err != nil {
		return 0, err
	}
	n2, err := q.ActivateFutureTransactionsBefore(ctx, sqlcdb.ActivateFutureTransactionsBeforeParams{
		UpdatedAt:       now,
		UserID:          userID,
		TransactionDate: cutoff,
	})
	if err != nil {
		return 0, err
	}
	activated := n1 + n2
	if activated == 0 {
		return 0, nil
	}
	return activated, refreshWalletBalances(ctx, db, userID, asOf)
}

func ActivateAllDueFutureTransactions(ctx context.Context, db *sql.DB) (users int, transactions int64, err error) {
	cutoff := time_util.FormatUTC(time_util.NowUTC())
	userIDs, err := queries(db).ListUsersWithDueFutureTransactions(ctx, cutoff)
	if err != nil {
		return 0, 0, err
	}
	for _, userID := range userIDs {
		n, err := ActivateDueFutureTransactions(ctx, db, userID)
		if err != nil {
			return users, transactions, err
		}
		if n > 0 {
			users++
			transactions += n
			realtime.NotifyOwnerDataChanged(ctx, db, userID)
		}
	}
	return users, transactions, nil
}

func List(ctx context.Context, db *sql.DB, userID string, f ListFilters) (ListResult, error) {
	return ListOwned(ctx, db, []string{userID}, userID, f)
}

func ListOwned(ctx context.Context, db *sql.DB, ownerIDs []string, actorID string, f ListFilters) (ListResult, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.Limit < 1 || f.Limit > 200 {
		f.Limit = 50
	}
	if len(ownerIDs) == 0 {
		return ListResult{Data: []Transaction{}, Meta: ListMeta{Page: f.Page, Limit: f.Limit}}, nil
	}
	if err := validateDateFilter(f.From); err != nil {
		return ListResult{}, err
	}
	if err := validateDateFilter(f.To); err != nil {
		return ListResult{}, err
	}

	fp := buildFilterParams("", f)
	fp.ownerIDs = ownerIDs
	q := queries(db)
	total, err := q.CountTransactionsFiltered(ctx, fp.count())
	if err != nil {
		return ListResult{}, err
	}

	offset := int64((f.Page - 1) * f.Limit)
	limit := int64(f.Limit)
	var items []Transaction
	if f.Sort == "date_asc" {
		rows, err := q.ListTransactionsFilteredDateAsc(ctx, fp.listAsc(limit, offset))
		if err != nil {
			return ListResult{}, err
		}
		items = make([]Transaction, 0, len(rows))
		for _, row := range rows {
			items = append(items, txFromListAsc(row))
		}
	} else {
		rows, err := q.ListTransactionsFilteredDateDesc(ctx, fp.listDesc(limit, offset))
		if err != nil {
			return ListResult{}, err
		}
		items = make([]Transaction, 0, len(rows))
		for _, row := range rows {
			items = append(items, txFromListDesc(row))
		}
	}
	if items == nil {
		items = []Transaction{}
	}
	if err := attachTags(ctx, db, items); err != nil {
		return ListResult{}, err
	}
	enrichReceiptCategoryDisplayBatch(ctx, db, actorID, items)
	for i := range items {
		decorateVisible(ctx, db, actorID, ownerIDs, &items[i])
	}
	if err := attachInterestAccruals(ctx, db, items); err != nil {
		return ListResult{}, err
	}
	return ListResult{
		Data: items,
		Meta: ListMeta{Page: f.Page, Limit: f.Limit, Total: total},
	}, nil
}

func ListRecentOwned(ctx context.Context, db *sql.DB, ownerIDs []string, actorID string, limit int) ([]Transaction, error) {
	if limit < 1 {
		limit = 10
	}
	if len(ownerIDs) == 0 {
		return []Transaction{}, nil
	}
	rows, err := queries(db).ListRecentTransactions(ctx, sqlcdb.ListRecentTransactionsParams{
		OwnerIds: ownerIDs,
		Limit:    int64(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]Transaction, 0, len(rows))
	for _, row := range rows {
		out = append(out, txFromRecent(row))
	}
	if err := attachTags(ctx, db, out); err != nil {
		return nil, err
	}
	enrichReceiptCategoryDisplayBatch(ctx, db, actorID, out)
	if err := attachInterestAccruals(ctx, db, out); err != nil {
		return nil, err
	}
	return out, nil
}

func attachTags(ctx context.Context, db *sql.DB, items []Transaction) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
		if items[i].Tags == nil {
			items[i].Tags = []tag.Ref{}
		}
	}
	m, err := tag.MapForTransactions(ctx, db, ids)
	if err != nil {
		return err
	}
	for i := range items {
		if tags, ok := m[items[i].ID]; ok {
			items[i].Tags = tags
		}
	}
	return nil
}

type filterParams struct {
	ownerIDs   []string
	walletID   string
	txType     string
	categoryID string
	kind       string
	from       string
	to         string
	search     string
	merchantID string
	storeID    string
	tagID      string
	currency   string
}

func buildFilterParams(userID string, f ListFilters) filterParams {
	return filterParams{
		ownerIDs:   []string{userID},
		walletID:   f.WalletID,
		txType:     f.Type,
		categoryID: f.CategoryID,
		kind:       f.Kind,
		from:       f.From,
		to:         f.To,
		search:     f.Search,
		merchantID: f.ShopID,
		storeID:    f.StoreID,
		tagID:      f.TagID,
		currency:   f.Currency,
	}
}

func (fp filterParams) count() sqlcdb.CountTransactionsFilteredParams {
	searchPtr := StrPtr(fp.search)
	catPtr := StrPtr(fp.categoryID)
	merchantPtr := StrPtr(fp.merchantID)
	storePtr := StrPtr(fp.storeID)
	return sqlcdb.CountTransactionsFilteredParams{
		OwnerIds:          fp.ownerIDs,
		Column1:           fp.walletID,
		WalletID:          fp.walletID,
		Column3:           fp.txType,
		Type:              fp.txType,
		Column5:           fp.categoryID,
		CategoryID:        catPtr,
		Column7:           fp.kind,
		Kind:              fp.kind,
		Column9:           fp.from,
		TransactionDate:   fp.from,
		Column11:          fp.to,
		TransactionDate_2: fp.to,
		Column13:          fp.search,
		Column14:          searchPtr,
		Column15:          fp.merchantID,
		ShopID:            merchantPtr,
		Column17:          fp.storeID,
		StoreID:           storePtr,
		Column19:          fp.tagID,
		TagID:             fp.tagID,
		Column21:          fp.walletID,
		Column22:          fp.currency,
		Currency:          fp.currency,
	}
}

func (fp filterParams) listDesc(limit, offset int64) sqlcdb.ListTransactionsFilteredDateDescParams {
	p := fp.count()
	return sqlcdb.ListTransactionsFilteredDateDescParams{
		OwnerIds:          p.OwnerIds,
		Column1:           p.Column1,
		WalletID:          p.WalletID,
		Column3:           p.Column3,
		Type:              p.Type,
		Column5:           p.Column5,
		CategoryID:        p.CategoryID,
		Column7:           p.Column7,
		Kind:              p.Kind,
		Column9:           p.Column9,
		TransactionDate:   p.TransactionDate,
		Column11:          p.Column11,
		TransactionDate_2: p.TransactionDate_2,
		Column13:          p.Column13,
		Column14:          p.Column14,
		Column15:          p.Column15,
		ShopID:            p.ShopID,
		Column17:          p.Column17,
		StoreID:           p.StoreID,
		Column19:          p.Column19,
		TagID:             p.TagID,
		Column21:          p.Column21,
		Column22:          p.Column22,
		Currency:          p.Currency,
		Limit:             limit,
		Offset:            offset,
	}
}

func (fp filterParams) listAsc(limit, offset int64) sqlcdb.ListTransactionsFilteredDateAscParams {
	p := fp.count()
	return sqlcdb.ListTransactionsFilteredDateAscParams{
		OwnerIds:          p.OwnerIds,
		Column1:           p.Column1,
		WalletID:          p.WalletID,
		Column3:           p.Column3,
		Type:              p.Type,
		Column5:           p.Column5,
		CategoryID:        p.CategoryID,
		Column7:           p.Column7,
		Kind:              p.Kind,
		Column9:           p.Column9,
		TransactionDate:   p.TransactionDate,
		Column11:          p.Column11,
		TransactionDate_2: p.TransactionDate_2,
		Column13:          p.Column13,
		Column14:          p.Column14,
		Column15:          p.Column15,
		ShopID:            p.ShopID,
		Column17:          p.Column17,
		StoreID:           p.StoreID,
		Column19:          p.Column19,
		TagID:             p.TagID,
		Column21:          p.Column21,
		Column22:          p.Column22,
		Currency:          p.Currency,
		Limit:             limit,
		Offset:            offset,
	}
}

func StrPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func validateDateFilter(s string) error {
	if s == "" {
		return nil
	}
	_, err := time_util.ParseUTC(s)
	if err != nil {
		return ErrInvalidDate
	}
	return nil
}

func attachInterestAccruals(ctx context.Context, db *sql.DB, items []Transaction) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	rows, err := queries(db).ListDepositAccrualsByTxIDs(ctx, ids)
	if err != nil {
		return err
	}
	byTx := map[string]sqlcdb.DepositInterestAccrual{}
	for _, row := range rows {
		if row.TransactionID != nil {
			byTx[*row.TransactionID] = row
		}
	}
	for i := range items {
		row, ok := byTx[items[i].ID]
		if !ok {
			continue
		}
		items[i].InterestAccrual = true
		items[i].InterestPeriodFrom = row.PeriodFrom
		items[i].InterestPeriodTo = row.PeriodTo
		calc := row.CalculatedAmount
		items[i].InterestCalculated = &calc
	}
	return nil
}

func sameUTCDay(apiDate string, when time.Time) bool {
	parsed, err := time_util.ParseUTC(apiDate)
	if err != nil {
		return false
	}
	y1, m1, d1 := parsed.UTC().Date()
	y2, m2, d2 := when.UTC().Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}

func rejectDepositOrdinary(ctx context.Context, db sqlcdb.DBTX, walletID string) error {
	row, err := queries(db).GetDepositWallet(ctx, walletID)
	if err != nil {
		return nil
	}
	if row.Type == "deposit" {
		return ErrDepositOrdinary
	}
	return nil
}

func assertDepositTransferDate(ctx context.Context, db sqlcdb.DBTX, fromID, toID string, when time.Time) error {
	day := when.UTC().Format("2006-01-02")
	for _, id := range []string{fromID, toID} {
		dep, err := queries(db).GetDeposit(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if day < dep.OpenedOn {
			return ErrDepositBeforeOpen
		}
	}
	return nil
}

func guardDepositInterestUpdate(ctx context.Context, db sqlcdb.DBTX, existing Transaction) error {
	_, err := queries(db).GetDepositAccrualByTx(ctx, &existing.ID)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return rejectDepositOrdinary(ctx, db, existing.WalletID)
}

func markDepositInterestSkipped(ctx context.Context, q *sqlcdb.Queries, txID string) error {
	row, err := q.GetDepositAccrualByTx(ctx, &txID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return q.MarkDepositAccrualSkipped(ctx, row.ID)
}

func validateActiveWallet(ctx context.Context, db sqlcdb.DBTX, userID, walletID string) error {
	return validateWalletForTransfer(ctx, db, []string{userID}, walletID, true)
}

func validateWalletForTransfer(ctx context.Context, db sqlcdb.DBTX, ownerIDs []string, walletID string, activeOnly bool) error {
	row, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: walletID, OwnerIds: ownerIDs})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidWallet
	}
	if err != nil {
		return err
	}
	if row.Status == "deleted" {
		return ErrInvalidWallet
	}
	if activeOnly {
		if row.Status != "active" {
			return ErrWalletArchived
		}
		return nil
	}
	if row.Status != "active" && row.Status != "archived" {
		return ErrWalletArchived
	}
	return nil
}

func validateCategoryForType(ctx context.Context, db *sql.DB, userID string, categoryID *string, txType string) error {
	if categoryID == nil || *categoryID == "" {
		return nil
	}
	cat, err := category.GetByID(ctx, db, userID, *categoryID)
	if errors.Is(err, category.ErrNotFound) {
		return ErrInvalidCategory
	}
	if err != nil {
		return err
	}
	if cat.Type != txType {
		return ErrCategoryTypeMatch
	}
	return nil
}

func validatePlannedForCategory(ctx context.Context, db *sql.DB, userID string, categoryID *string, kind string) error {
	if kind != "future" || categoryID == nil || *categoryID == "" {
		return nil
	}
	cat, err := category.GetByID(ctx, db, userID, *categoryID)
	if errors.Is(err, category.ErrNotFound) {
		return ErrInvalidCategory
	}
	if err != nil {
		return err
	}
	if cat.IsSystem {
		return ErrSystemCategoryPlanned
	}
	return nil
}

func resolveMerchant(ctx context.Context, db *sql.DB, userID string, merchantID, merchantName *string) (*string, error) {
	id, err := shop.Resolve(ctx, db, userID, merchantID, merchantName)
	if errors.Is(err, shop.ErrNotFound) || errors.Is(err, shop.ErrInvalidName) {
		return nil, ErrInvalidMerchant
	}
	return id, err
}

func resolveTags(ctx context.Context, db *sql.DB, userID string, tagIDs, tagNames []string) ([]string, error) {
	ids, err := tag.ResolveIDs(ctx, db, userID, tagIDs, tagNames)
	if errors.Is(err, tag.ErrNotFound) || errors.Is(err, tag.ErrInvalidName) {
		return nil, ErrInvalidTag
	}
	return ids, err
}

func resolveSubcategory(ctx context.Context, db *sql.DB, userID string, categoryID, subcategoryID, subcategoryName *string) (*string, error) {
	if subcategoryID != nil && *subcategoryID != "" {
		sub, err := category.GetSubcategory(ctx, db, userID, *subcategoryID)
		if errors.Is(err, category.ErrSubNotFound) {
			return nil, ErrInvalidSubcategory
		}
		if err != nil {
			return nil, err
		}
		if categoryID != nil && *categoryID != "" && sub.CategoryID != *categoryID {
			return nil, ErrInvalidSubcategory
		}
		return subcategoryID, nil
	}
	if subcategoryName != nil && strings.TrimSpace(*subcategoryName) != "" {
		if categoryID == nil || *categoryID == "" {
			return nil, ErrInvalidCategory
		}
		sub, err := category.CreateSubcategory(ctx, db, userID, *categoryID, *subcategoryName, "")
		if err != nil {
			return nil, err
		}
		return &sub.ID, nil
	}
	return nil, nil
}

func ResolveKindForDate(ctx context.Context, db *sql.DB, userID string, txDate time.Time) (string, error) {
	return resolveKind(ctx, db, userID, txDate)
}

func maybeNotifyBudget(ctx context.Context, db *sql.DB, userID, txType string) {
	if txType == "expense" {
		budget_notify.CheckThresholdsAfterTx(ctx, db, userID)
	}
}
