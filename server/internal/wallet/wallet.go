package wallet

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/bank"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/deposit"
	"github.com/kai-zer-ru/buhgalter/internal/features"
	"github.com/kai-zer-ru/buhgalter/internal/money"
	"github.com/kai-zer-ru/buhgalter/internal/scope"
	"github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

type PersonRef struct {
	UserID      string `json:"user_id"`
	DisplayName string `json:"display_name"`
}

type Wallet struct {
	ID                        string           `json:"id"`
	OwnerUserID               string           `json:"-"`
	Scope                     string           `json:"scope"`
	OriginalOwner             *PersonRef       `json:"original_owner"`
	Name                      string           `json:"name"`
	Type                      string           `json:"type"`
	BankID                    *string          `json:"bank_id"`
	BankName                  *string          `json:"bank_name,omitempty"`
	BankIcon                  *string          `json:"bank_icon,omitempty"`
	Currency                  string           `json:"currency"`
	InitialBalance            int64            `json:"initial_balance"`
	Balance                   int64            `json:"balance"`
	BalanceDisplay            string           `json:"balance_display"`
	CreditLimit               *int64           `json:"credit_limit,omitempty"`
	CreditLimitDisplay        *string          `json:"credit_limit_display,omitempty"`
	PaymentWalletID           *string          `json:"payment_wallet_id,omitempty"`
	AutoTopupEnabled          bool             `json:"auto_topup_enabled"`
	AutoTopupThreshold        *int64           `json:"auto_topup_threshold,omitempty"`
	AutoTopupThresholdDisplay *string          `json:"auto_topup_threshold_display,omitempty"`
	AutoTopupTarget           *int64           `json:"auto_topup_target,omitempty"`
	AutoTopupTargetDisplay    *string          `json:"auto_topup_target_display,omitempty"`
	AutoTopupSourceWalletID   *string          `json:"auto_topup_source_wallet_id,omitempty"`
	Status                    string           `json:"status"`
	IsPrimary                 bool             `json:"is_primary"`
	CreatedAt                 string           `json:"created_at"`
	UpdatedAt                 string           `json:"updated_at"`
	Deposit                   *deposit.Profile `json:"deposit,omitempty"`
}

func queries(db sqlcdb.DBTX) *sqlcdb.Queries {
	return sqlcdb.New(db)
}

func creditLimitDisplay(limit *int64) *string {
	if limit == nil {
		return nil
	}
	s := money.FormatRubles(*limit)
	return &s
}

func amountDisplayPtr(v *int64) *string {
	if v == nil {
		return nil
	}
	s := money.FormatRubles(*v)
	return &s
}

func originalOwnerRef(id *string, displayName string) *PersonRef {
	if id == nil || *id == "" {
		return nil
	}
	return &PersonRef{UserID: *id, DisplayName: displayName}
}

func decorateScope(a Wallet, viewer auth.Scope) Wallet {
	a.Scope = scope.WalletScope(viewer, a.OwnerUserID)
	return a
}

func walletFromRow(
	id, ownerUserID, name, accType, status, createdAt, updatedAt string,
	originalOwner *PersonRef,
	bankID *string,
	initialBalance, currentBalance int64,
	creditLimit *int64,
	paymentWalletID *string,
	autoTopupEnabled bool,
	autoTopupThreshold, autoTopupTarget *int64,
	autoTopupSourceWalletID *string,
	isPrimary bool,
	currency string,
	bankName, bankIcon *string,
) Wallet {
	a := Wallet{
		ID:                      id,
		OwnerUserID:             ownerUserID,
		OriginalOwner:           originalOwner,
		Name:                    name,
		Type:                    accType,
		BankID:                  bankID,
		BankName:                bankName,
		BankIcon:                bankIcon,
		Currency:                currency,
		InitialBalance:          initialBalance,
		Status:                  status,
		IsPrimary:               isPrimary,
		CreatedAt:               createdAt,
		UpdatedAt:               updatedAt,
		CreditLimit:             creditLimit,
		PaymentWalletID:         paymentWalletID,
		AutoTopupEnabled:        autoTopupEnabled,
		AutoTopupThreshold:      autoTopupThreshold,
		AutoTopupTarget:         autoTopupTarget,
		AutoTopupSourceWalletID: autoTopupSourceWalletID,
	}
	a.Balance = currentBalance
	a.BalanceDisplay = money.FormatRubles(currentBalance)
	a.CreditLimitDisplay = creditLimitDisplay(creditLimit)
	a.AutoTopupThresholdDisplay = amountDisplayPtr(autoTopupThreshold)
	a.AutoTopupTargetDisplay = amountDisplayPtr(autoTopupTarget)
	return a
}

func walletFromGetRow(row sqlcdb.GetWalletByIDRow) Wallet {
	return walletFromRow(
		row.ID, row.UserID, row.Name, row.Type, row.Status, row.CreatedAt, row.UpdatedAt,
		originalOwnerRef(row.OriginalOwnerUserID, row.OriginalOwnerDisplayName),
		row.BankID, row.InitialBalance, row.CurrentBalance,
		row.CreditLimit, row.PaymentWalletID,
		row.AutoTopupEnabled, row.AutoTopupThreshold, row.AutoTopupTarget, row.AutoTopupSourceWalletID,
		row.IsPrimary, row.Currency, row.BankName, row.BankIcon,
	)
}

func walletFromListActive(row sqlcdb.ListWalletsByUserActiveRow) Wallet {
	return walletFromRow(
		row.ID, row.UserID, row.Name, row.Type, row.Status, row.CreatedAt, row.UpdatedAt,
		originalOwnerRef(row.OriginalOwnerUserID, row.OriginalOwnerDisplayName),
		row.BankID, row.InitialBalance, row.CurrentBalance,
		row.CreditLimit, row.PaymentWalletID,
		row.AutoTopupEnabled, row.AutoTopupThreshold, row.AutoTopupTarget, row.AutoTopupSourceWalletID,
		row.IsPrimary, row.Currency, row.BankName, row.BankIcon,
	)
}

func walletFromListStatus(row sqlcdb.ListWalletsByUserAndStatusRow) Wallet {
	return walletFromRow(
		row.ID, row.UserID, row.Name, row.Type, row.Status, row.CreatedAt, row.UpdatedAt,
		originalOwnerRef(row.OriginalOwnerUserID, row.OriginalOwnerDisplayName),
		row.BankID, row.InitialBalance, row.CurrentBalance,
		row.CreditLimit, row.PaymentWalletID,
		row.AutoTopupEnabled, row.AutoTopupThreshold, row.AutoTopupTarget, row.AutoTopupSourceWalletID,
		row.IsPrimary, row.Currency, row.BankName, row.BankIcon,
	)
}

func ListByScope(ctx context.Context, db *sql.DB, sc auth.Scope, status string) ([]Wallet, error) {
	q := queries(db)
	ids := sc.OwnerIDs()
	if status != "" {
		rows, err := q.ListWalletsByUserAndStatus(ctx, sqlcdb.ListWalletsByUserAndStatusParams{
			OwnerIds: ids,
			Status:   status,
		})
		if err != nil {
			return nil, err
		}
		out := make([]Wallet, 0, len(rows))
		for _, row := range rows {
			out = append(out, decorateScope(walletFromListStatus(row), sc))
		}
		return attachDeposits(ctx, db, out)
	}

	rows, err := q.ListWalletsByUserActive(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Wallet, 0, len(rows))
	for _, row := range rows {
		out = append(out, decorateScope(walletFromListActive(row), sc))
	}
	return attachDeposits(ctx, db, out)
}

func GetByID(ctx context.Context, db sqlcdb.DBTX, userID, id string) (Wallet, error) {
	return GetByScope(ctx, db, auth.Scope{UserID: userID}, id)
}

func GetByScope(ctx context.Context, db sqlcdb.DBTX, sc auth.Scope, id string) (Wallet, error) {
	row, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: id, OwnerIds: sc.OwnerIDs()})
	if errors.Is(err, sql.ErrNoRows) {
		return Wallet{}, ErrNotFound
	}
	if err != nil {
		return Wallet{}, err
	}
	acc := decorateScope(walletFromGetRow(row), sc)
	if acc.Type == "deposit" {
		p, err := deposit.LoadOne(ctx, db, acc.ID, acc.Balance)
		if err != nil {
			return Wallet{}, err
		}
		acc.Deposit = p
	}
	return acc, nil
}

func attachDeposits(ctx context.Context, db *sql.DB, wallets []Wallet) ([]Wallet, error) {
	ids := make([]string, 0)
	balances := map[string]int64{}
	for _, w := range wallets {
		if w.Type == "deposit" {
			ids = append(ids, w.ID)
			balances[w.ID] = w.Balance
		}
	}
	profiles, err := deposit.LoadProfiles(ctx, db, ids, balances)
	if err != nil {
		return nil, err
	}
	enabled, err := features.IsEnabled(ctx, db, features.SavingsGoals)
	if err != nil {
		return nil, err
	}
	out := wallets[:0]
	for _, w := range wallets {
		if w.Type == "deposit" && !enabled {
			continue
		}
		if p, ok := profiles[w.ID]; ok {
			cp := p
			w.Deposit = &cp
		}
		out = append(out, w)
	}
	return out, nil
}

// Write lock: SQLite deferred tx → reserved.
func LockRow(ctx context.Context, db sqlcdb.DBTX, userID, id string) error {
	n, err := queries(db).LockWalletRow(ctx, sqlcdb.LockWalletRowParams{ID: id, UserID: userID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func LockRowByScope(ctx context.Context, db sqlcdb.DBTX, sc auth.Scope, id string) error {
	acc, err := GetByScope(ctx, db, sc, id)
	if err != nil {
		return err
	}
	return LockRow(ctx, db, acc.OwnerUserID, id)
}

var ErrNotFound = errors.New("wallet not found")
var ErrArchived = errors.New("wallet is archived")
var ErrCreditCardPrimary = errors.New("credit card cannot be primary")
var ErrDepositPrimary = errors.New("deposit cannot be primary")
var ErrSavingsDisabled = errors.New("savings goals disabled")
var ErrCreditCardArchiveNotFullyPaid = errors.New("credit card must be fully paid before archive")
var ErrCreditLimitImmutable = errors.New("credit limit cannot be changed via wallet update")
var ErrCreditCardLimitDecreaseNotFullyPaid = errors.New("credit card must be fully paid before decreasing limit")
var ErrInvalidCurrency = errors.New("invalid currency")
var ErrCurrencyLocked = errors.New("wallet currency cannot be changed: wallet is in use")
var ErrCurrencyMismatch = money.ErrCurrencyMismatch
var ErrNotFamilyMember = errors.New("not family member")
var ErrSharedPrimary = errors.New("shared wallet cannot be primary")

type CreateInput struct {
	Name            string
	Type            string
	BankID          *string
	InitialBalance  int64
	CreditLimit     *int64
	PaymentWalletID *string
	// Currency is optional; empty means the owner's profile currency.
	Currency string
	Shared   bool
	Deposit  *deposit.Input
}

func Create(ctx context.Context, db *sql.DB, userID string, in CreateInput) (Wallet, error) {
	if err := validateNameUnique(ctx, db, userID, in.Name, ""); err != nil {
		return Wallet{}, err
	}
	currency, err := resolveCreateCurrency(ctx, db, userID, in.Currency)
	if err != nil {
		return Wallet{}, err
	}
	creditLimit, paymentWalletID, err := validateWalletFields(ctx, db, userID, "", in.Type, currency, in.BankID, in.CreditLimit, in.PaymentWalletID)
	if err != nil {
		return Wallet{}, err
	}
	if in.Type == "deposit" {
		enabled, err := features.IsEnabled(ctx, db, features.SavingsGoals)
		if err != nil {
			return Wallet{}, err
		}
		if !enabled {
			return Wallet{}, ErrSavingsDisabled
		}
		if in.Deposit == nil {
			return Wallet{}, deposit.ErrBadPeriod
		}
	}

	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	q := queries(db)
	isPrimary := false
	if !in.Shared && !IsCreditCard(in.Type) && !IsDeposit(in.Type) {
		count, err := q.CountActivePrimaryEligibleWalletsByUser(ctx, userID)
		if err != nil {
			return Wallet{}, err
		}
		if count == 0 {
			isPrimary = true
		}
	}
	if err := q.InsertWallet(ctx, sqlcdb.InsertWalletParams{
		ID:              id,
		UserID:          userID,
		Name:            in.Name,
		Type:            in.Type,
		BankID:          in.BankID,
		InitialBalance:  in.InitialBalance,
		CurrentBalance:  in.InitialBalance,
		CreditLimit:     creditLimit,
		PaymentWalletID: paymentWalletID,
		IsPrimary:       isPrimary,
		Currency:        currency,
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		return Wallet{}, fmt.Errorf("insert wallet: %w", err)
	}
	if in.Type == "deposit" {
		if err := deposit.Save(ctx, db, id, *in.Deposit, time.Now().UTC()); err != nil {
			return Wallet{}, err
		}
	}
	acc, err := GetByID(ctx, db, userID, id)
	if err != nil {
		return Wallet{}, err
	}
	if in.Shared {
		acc.Scope = scope.Family
	}
	return acc, nil
}

type UpdateInput struct {
	Name            string
	BankID          *string
	InitialBalance  *int64
	CreditLimit     *int64
	PaymentWalletID *string
	AutoTopup       *AutoTopupInput
	// Currency nil (old clients) keeps the current currency.
	Currency *string
	Deposit  *deposit.Input
}

type AutoTopupInput struct {
	Enabled        bool
	Threshold      int64
	Target         int64
	SourceWalletID string
}

func Update(ctx context.Context, db *sql.DB, userID, id string, in UpdateInput) (Wallet, error) {
	return UpdateByScope(ctx, db, auth.Scope{UserID: userID}, id, in)
}

func UpdateByScope(ctx context.Context, db *sql.DB, sc auth.Scope, id string, in UpdateInput) (Wallet, error) {
	existing, err := GetByScope(ctx, db, sc, id)
	if err != nil {
		return Wallet{}, err
	}
	userID := existing.OwnerUserID
	if existing.Status != "active" {
		return Wallet{}, ErrArchived
	}
	if err := validateNameUnique(ctx, db, userID, in.Name, id); err != nil {
		return Wallet{}, err
	}
	newCurrency, err := resolveUpdateCurrency(ctx, db, userID, existing, in.Currency)
	if err != nil {
		return Wallet{}, err
	}
	currency := existing.Currency
	if newCurrency != "" {
		currency = newCurrency
	}
	if err := validateAutoTopupCurrency(ctx, db, userID, existing, currency, in.AutoTopup); err != nil {
		return Wallet{}, err
	}

	bankID := existing.BankID
	creditLimit := existing.CreditLimit
	paymentWalletID := existing.PaymentWalletID

	switch existing.Type {
	case "bank", "credit_card":
		if err := validateBankID(ctx, db, in.BankID); err != nil {
			return Wallet{}, err
		}
		bankID = in.BankID
	case "deposit":
		if in.BankID != nil && strings.TrimSpace(*in.BankID) != "" {
			if err := validateBankID(ctx, db, in.BankID); err != nil {
				return Wallet{}, err
			}
			bankID = in.BankID
		} else if in.BankID != nil {
			bankID = nil
		}
	}
	if existing.Type == "credit_card" {
		if in.CreditLimit != nil {
			if existing.CreditLimit == nil || *in.CreditLimit != *existing.CreditLimit {
				return Wallet{}, ErrCreditLimitImmutable
			}
		}
		pa := paymentWalletID
		if in.PaymentWalletID != nil {
			if *in.PaymentWalletID == "" {
				pa = nil
			} else {
				pa = in.PaymentWalletID
			}
		}
		var validatedCL *int64
		var validatedPA *string
		validatedCL, validatedPA, err = validateWalletFields(ctx, db, userID, id, existing.Type, currency, bankID, creditLimit, pa)
		if err != nil {
			return Wallet{}, err
		}
		creditLimit = validatedCL
		paymentWalletID = validatedPA
	}

	balance := existing.InitialBalance
	if in.InitialBalance != nil {
		balance = *in.InitialBalance
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if err := queries(db).UpdateWallet(ctx, sqlcdb.UpdateWalletParams{
		Name:            in.Name,
		BankID:          bankID,
		InitialBalance:  balance,
		CreditLimit:     creditLimit,
		PaymentWalletID: paymentWalletID,
		UpdatedAt:       now,
		ID:              id,
		UserID:          userID,
	}); err != nil {
		return Wallet{}, err
	}
	if newCurrency != "" {
		if err := queries(db).UpdateWalletCurrency(ctx, sqlcdb.UpdateWalletCurrencyParams{
			Currency:  newCurrency,
			UpdatedAt: now,
			ID:        id,
			UserID:    userID,
		}); err != nil {
			return Wallet{}, err
		}
	}
	if err := wallet_balance.Refresh(ctx, db, userID, id); err != nil {
		return Wallet{}, err
	}
	if in.AutoTopup != nil {
		if err := applyAutoTopupSettings(ctx, db, userID, id, existing.Type, *in.AutoTopup); err != nil {
			return Wallet{}, err
		}
	}
	if existing.Type == "deposit" && in.Deposit != nil {
		if err := deposit.Save(ctx, db, id, *in.Deposit, time.Now().UTC()); err != nil {
			return Wallet{}, err
		}
	}
	acc, err := GetByID(ctx, db, userID, id)
	if err != nil {
		return Wallet{}, err
	}
	return decorateScope(acc, sc), nil
}

func resolveCreateCurrency(ctx context.Context, db sqlcdb.DBTX, userID, code string) (string, error) {
	code = money.Normalize(code)
	if code != "" {
		if !money.Valid(code) {
			return "", ErrInvalidCurrency
		}
		return code, nil
	}
	row, err := queries(db).GetUserFormatting(ctx, userID)
	if err != nil {
		return "", err
	}
	if c := money.Normalize(row.Currency); money.Valid(c) {
		return c, nil
	}
	return money.DefaultCurrency, nil
}

func ProfileCurrency(ctx context.Context, db sqlcdb.DBTX, userID string) (string, error) {
	row, err := queries(db).GetUserFormatting(ctx, userID)
	if err != nil {
		return "", err
	}
	return money.ProfileOrDefault(row.Currency), nil
}

func ActiveCurrenciesOwned(ctx context.Context, db sqlcdb.DBTX, tzUserID string, ownerIDs []string) ([]string, error) {
	profile, err := ProfileCurrency(ctx, db, tzUserID)
	if err != nil {
		return nil, err
	}
	if len(ownerIDs) == 0 {
		return money.OrderWithProfileFirst(profile, nil), nil
	}
	rows, err := queries(db).ListWalletsByUserActive(ctx, ownerIDs)
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(rows))
	for _, row := range rows {
		codes = append(codes, row.Currency)
	}
	return money.OrderWithProfileFirst(profile, codes), nil
}

func resolveUpdateCurrency(ctx context.Context, db sqlcdb.DBTX, userID string, existing Wallet, code *string) (string, error) {
	if code == nil {
		return "", nil
	}
	c := money.Normalize(*code)
	if c == "" || c == existing.Currency {
		return "", nil
	}
	if !money.Valid(c) {
		return "", ErrInvalidCurrency
	}
	inUse, err := queries(db).WalletCurrencyInUse(ctx, sqlcdb.WalletCurrencyInUseParams{
		UserID:   userID,
		WalletID: existing.ID,
	})
	if err != nil {
		return "", err
	}
	if inUse != 0 {
		return "", ErrCurrencyLocked
	}
	return c, nil
}

// ChangeCreditLimitByScope sets a new credit_limit and adjusts initial_balance by the same delta
// so debt (limit − balance) stays unchanged on increase. Decrease is allowed only when
// the card is fully paid (balance >= current credit_limit).
func ChangeCreditLimitByScope(ctx context.Context, db *sql.DB, sc auth.Scope, id string, newLimit int64) (Wallet, error) {
	existing, err := GetByScope(ctx, db, sc, id)
	if err != nil {
		return Wallet{}, err
	}
	if existing.Status != "active" {
		return Wallet{}, ErrArchived
	}
	if !IsCreditCard(existing.Type) {
		return Wallet{}, ErrInvalidType
	}
	if newLimit <= 0 {
		return Wallet{}, ErrInvalidCreditLimit
	}
	if existing.CreditLimit == nil {
		return Wallet{}, ErrCreditLimitRequired
	}
	oldLimit := *existing.CreditLimit
	if newLimit == oldLimit {
		return existing, nil
	}
	delta := newLimit - oldLimit
	if delta < 0 && existing.Balance < oldLimit {
		return Wallet{}, ErrCreditCardLimitDecreaseNotFullyPaid
	}
	newCL := newLimit
	now := time.Now().UTC().Format(time.RFC3339)
	owner := existing.OwnerUserID
	if err := queries(db).UpdateWallet(ctx, sqlcdb.UpdateWalletParams{
		Name:            existing.Name,
		BankID:          existing.BankID,
		InitialBalance:  existing.InitialBalance + delta,
		CreditLimit:     &newCL,
		PaymentWalletID: existing.PaymentWalletID,
		UpdatedAt:       now,
		ID:              id,
		UserID:          owner,
	}); err != nil {
		return Wallet{}, err
	}
	if err := wallet_balance.Refresh(ctx, db, owner, id); err != nil {
		return Wallet{}, err
	}
	return GetByScope(ctx, db, sc, id)
}

func RequiresBalanceTransfer(acc Wallet) bool {
	return !IsCreditCard(acc.Type) && acc.Balance > 0
}

func DeleteTransferDescription(walletName string) string {
	return fmt.Sprintf("Удаление счёта \"%s\"", walletName)
}

func ArchiveTransferDescription(walletName string) string {
	return fmt.Sprintf("Архивация счёта \"%s\"", walletName)
}

func ValidateCreditCardFullyPaid(acc Wallet) error {
	if !IsCreditCard(acc.Type) {
		return nil
	}
	if acc.CreditLimit == nil || acc.Balance < *acc.CreditLimit {
		return ErrCreditCardArchiveNotFullyPaid
	}
	return nil
}

func SetStatus(ctx context.Context, db sqlcdb.DBTX, userID, id, status string) (Wallet, error) {
	return SetStatusByScope(ctx, db, auth.Scope{UserID: userID}, id, status)
}

func SetStatusByScope(ctx context.Context, db sqlcdb.DBTX, sc auth.Scope, id, status string) (Wallet, error) {
	existing, err := GetByScope(ctx, db, sc, id)
	if err != nil {
		return Wallet{}, err
	}
	userID := existing.OwnerUserID
	if existing.Status == "deleted" {
		return Wallet{}, ErrArchived
	}
	if existing.Status == status {
		return existing, nil
	}
	if status == "archived" || status == "deleted" {
		if err := ValidateCreditCardFullyPaid(existing); err != nil {
			return Wallet{}, err
		}
	}
	inactiveTarget := status == "archived" || status == "deleted"
	wasPrimary := existing.IsPrimary && existing.Status == "active" && inactiveTarget
	now := time.Now().UTC().Format(time.RFC3339)
	q := queries(db)
	if inactiveTarget && existing.IsPrimary {
		if err := q.ClearWalletPrimaryFlag(ctx, sqlcdb.ClearWalletPrimaryFlagParams{ID: id, UserID: userID}); err != nil {
			return Wallet{}, err
		}
	}
	n, err := q.UpdateWalletStatus(ctx, sqlcdb.UpdateWalletStatusParams{
		Status:    status,
		UpdatedAt: now,
		ID:        id,
		UserID:    userID,
	})
	if err != nil {
		return Wallet{}, err
	}
	if n == 0 {
		return Wallet{}, ErrNotFound
	}
	if wasPrimary {
		if err := promoteNextPrimary(ctx, db, userID); err != nil {
			return Wallet{}, err
		}
	}
	if inactiveTarget {
		if err := disableAutoTopupForInactive(ctx, db, userID, id); err != nil {
			return Wallet{}, err
		}
	}
	return GetByScope(ctx, db, sc, id)
}

func SetPrimary(ctx context.Context, db *sql.DB, userID, id string) (Wallet, error) {
	return SetPrimaryByScope(ctx, db, auth.Scope{UserID: userID}, id)
}

func SetPrimaryByScope(ctx context.Context, db *sql.DB, sc auth.Scope, id string) (Wallet, error) {
	acc, err := GetByScope(ctx, db, sc, id)
	if err != nil {
		return Wallet{}, err
	}
	if acc.Scope == scope.Family || (sc.PrincipalID != "" && acc.OwnerUserID == sc.PrincipalID) {
		return Wallet{}, ErrSharedPrimary
	}
	if acc.Status != "active" {
		return Wallet{}, ErrArchived
	}
	if IsCreditCard(acc.Type) {
		return Wallet{}, ErrCreditCardPrimary
	}
	if acc.Type == "deposit" {
		return Wallet{}, ErrDepositPrimary
	}

	userID := sc.UserID
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Wallet{}, err
	}
	defer func() { _ = tx.Rollback() }()

	q := sqlcdb.New(tx)
	if err := q.ClearPrimaryWallets(ctx, userID); err != nil {
		return Wallet{}, err
	}
	if err := q.SetWalletPrimary(ctx, sqlcdb.SetWalletPrimaryParams{ID: id, UserID: userID}); err != nil {
		return Wallet{}, err
	}
	if err := tx.Commit(); err != nil {
		return Wallet{}, err
	}
	return GetByScope(ctx, db, sc, id)
}

func promoteNextPrimary(ctx context.Context, db sqlcdb.DBTX, userID string) error {
	q := queries(db)
	nextID, err := q.FirstActiveWalletID(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := q.ClearPrimaryWallets(ctx, userID); err != nil {
		return err
	}
	return q.SetWalletPrimary(ctx, sqlcdb.SetWalletPrimaryParams{ID: nextID, UserID: userID})
}

func IsCreditCard(accType string) bool {
	return accType == "credit_card"
}

func IsDeposit(accType string) bool {
	return accType == "deposit"
}

func validateNameUnique(ctx context.Context, db *sql.DB, userID, name, excludeID string) error {
	name = strings.TrimSpace(name)
	if len(name) < 1 || len(name) > 64 {
		return ErrInvalidName
	}
	q := queries(db)
	var n int64
	var err error
	if excludeID != "" {
		n, err = q.CountActiveWalletsByNameExcluding(ctx, sqlcdb.CountActiveWalletsByNameExcludingParams{
			UserID: userID,
			Name:   name,
			ID:     excludeID,
		})
	} else {
		n, err = q.CountActiveWalletsByName(ctx, sqlcdb.CountActiveWalletsByNameParams{
			UserID: userID,
			Name:   name,
		})
	}
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrNameTaken
	}
	return nil
}

var (
	ErrInvalidName               = errors.New("invalid wallet name")
	ErrNameTaken                 = errors.New("wallet name already exists")
	ErrInvalidType               = errors.New("invalid wallet type")
	ErrBankRequired              = errors.New("bank_id required for bank wallet")
	ErrBankForbidden             = errors.New("bank_id not allowed for cash wallet")
	ErrBankNotFound              = errors.New("bank not found")
	ErrCreditLimitRequired       = errors.New("credit_limit required for credit card")
	ErrCreditLimitForbidden      = errors.New("credit_limit not allowed for this wallet type")
	ErrInvalidCreditLimit        = errors.New("credit_limit must be positive")
	ErrInvalidPaymentWallet      = errors.New("invalid payment wallet")
	ErrAutoTopupNotAllowed       = errors.New("auto topup not allowed for this wallet type")
	ErrInvalidAutoTopupThreshold = errors.New("invalid auto topup threshold")
	ErrInvalidAutoTopupTarget    = errors.New("invalid auto topup target")
	ErrInvalidAutoTopupSource    = errors.New("invalid auto topup source wallet")
)

func validateBankID(ctx context.Context, db *sql.DB, bankID *string) error {
	if bankID == nil || *bankID == "" {
		return ErrBankRequired
	}
	ok, err := bank.Exists(ctx, db, *bankID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrBankNotFound
	}
	return nil
}

func validatePaymentWallet(ctx context.Context, db *sql.DB, userID, selfID, cardCurrency string, paymentWalletID *string) (*string, error) {
	if paymentWalletID == nil || *paymentWalletID == "" {
		return nil, nil
	}
	if selfID != "" && *paymentWalletID == selfID {
		return nil, ErrInvalidPaymentWallet
	}
	acc, err := GetByID(ctx, db, userID, *paymentWalletID)
	if errors.Is(err, ErrNotFound) {
		return nil, ErrInvalidPaymentWallet
	}
	if err != nil {
		return nil, err
	}
	if acc.Status != "active" || acc.Type == "credit_card" || acc.Type == "deposit" {
		return nil, ErrInvalidPaymentWallet
	}
	if acc.Currency != cardCurrency {
		return nil, ErrCurrencyMismatch
	}
	id := *paymentWalletID
	return &id, nil
}

func validateWalletFields(
	ctx context.Context,
	db *sql.DB,
	userID, selfID, accType, currency string,
	bankID *string,
	creditLimit *int64,
	paymentWalletID *string,
) (*int64, *string, error) {
	switch accType {
	case "cash":
		if bankID != nil && *bankID != "" {
			return nil, nil, ErrBankForbidden
		}
		if creditLimit != nil {
			return nil, nil, ErrCreditLimitForbidden
		}
		if paymentWalletID != nil && *paymentWalletID != "" {
			return nil, nil, ErrInvalidPaymentWallet
		}
		return nil, nil, nil
	case "bank", "deposit":
		if accType == "bank" {
			if err := validateBankID(ctx, db, bankID); err != nil {
				return nil, nil, err
			}
		} else if bankID != nil && *bankID != "" {
			if err := validateBankID(ctx, db, bankID); err != nil {
				return nil, nil, err
			}
		}
		if creditLimit != nil {
			return nil, nil, ErrCreditLimitForbidden
		}
		if paymentWalletID != nil && *paymentWalletID != "" {
			return nil, nil, ErrInvalidPaymentWallet
		}
		return nil, nil, nil
	case "credit_card":
		if err := validateBankID(ctx, db, bankID); err != nil {
			return nil, nil, err
		}
		if creditLimit == nil || *creditLimit <= 0 {
			return nil, nil, ErrCreditLimitRequired
		}
		pa, err := validatePaymentWallet(ctx, db, userID, selfID, currency, paymentWalletID)
		if err != nil {
			return nil, nil, err
		}
		cl := *creditLimit
		return &cl, pa, nil
	default:
		return nil, nil, ErrInvalidType
	}
}

func applyAutoTopupSettings(ctx context.Context, db *sql.DB, userID, walletID, accType string, in AutoTopupInput) error {
	if accType != "bank" {
		return ErrAutoTopupNotAllowed
	}
	enabled := false
	var threshold, target *int64
	var sourceID *string
	if in.Enabled {
		if ok, err := features.IsEnabled(ctx, db, features.BalanceMaintenance); err != nil {
			return err
		} else if !ok {
			return ErrAutoTopupNotAllowed
		}
		if err := validateAutoTopupAmounts(in.Threshold, in.Target); err != nil {
			return err
		}
		src, err := validateAutoTopupSource(ctx, db, userID, walletID, in.SourceWalletID)
		if err != nil {
			return err
		}
		enabled = true
		threshold = &in.Threshold
		target = &in.Target
		sourceID = src
	}
	now := time.Now().UTC().Format(time.RFC3339)
	return queries(db).UpdateWalletAutoTopup(ctx, sqlcdb.UpdateWalletAutoTopupParams{
		AutoTopupEnabled:        enabled,
		AutoTopupThreshold:      threshold,
		AutoTopupTarget:         target,
		AutoTopupSourceWalletID: sourceID,
		UpdatedAt:               now,
		ID:                      walletID,
		UserID:                  userID,
	})
}

func validateAutoTopupAmounts(threshold, target int64) error {
	if threshold < 0 {
		return ErrInvalidAutoTopupThreshold
	}
	if target <= 0 {
		return ErrInvalidAutoTopupTarget
	}
	if threshold >= target {
		return ErrInvalidAutoTopupTarget
	}
	return nil
}

func validateAutoTopupSource(ctx context.Context, db *sql.DB, userID, beneficiaryID, sourceID string) (*string, error) {
	sourceID = strings.TrimSpace(sourceID)
	if sourceID == "" || sourceID == beneficiaryID {
		return nil, ErrInvalidAutoTopupSource
	}
	acc, err := GetByID(ctx, db, userID, sourceID)
	if errors.Is(err, ErrNotFound) {
		return nil, ErrInvalidAutoTopupSource
	}
	if err != nil {
		return nil, err
	}
	if acc.Status != "active" || acc.Type != "bank" {
		return nil, ErrInvalidAutoTopupSource
	}
	beneficiary, err := GetByID(ctx, db, userID, beneficiaryID)
	if err != nil {
		return nil, err
	}
	if acc.Currency != beneficiary.Currency {
		return nil, ErrCurrencyMismatch
	}
	return &sourceID, nil
}

// validateAutoTopupCurrency rejects, before any write, an auto top-up source whose currency
// differs from the beneficiary's (new or kept) currency.
func validateAutoTopupCurrency(ctx context.Context, db *sql.DB, userID string, existing Wallet, currency string, in *AutoTopupInput) error {
	var sourceID string
	switch {
	case in != nil && in.Enabled:
		sourceID = strings.TrimSpace(in.SourceWalletID)
	case in == nil && existing.AutoTopupEnabled && existing.AutoTopupSourceWalletID != nil:
		sourceID = *existing.AutoTopupSourceWalletID
	}
	if sourceID == "" || sourceID == existing.ID {
		return nil
	}
	src, err := GetByID(ctx, db, userID, sourceID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if src.Currency != currency {
		return ErrCurrencyMismatch
	}
	return nil
}

func disableAutoTopupForInactive(ctx context.Context, db sqlcdb.DBTX, userID, walletID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	q := queries(db)
	if err := q.DisableAutoTopupForBeneficiary(ctx, sqlcdb.DisableAutoTopupForBeneficiaryParams{
		UpdatedAt: now,
		ID:        walletID,
		UserID:    userID,
	}); err != nil {
		return err
	}
	src := walletID
	return q.DisableAutoTopupUsingSource(ctx, sqlcdb.DisableAutoTopupUsingSourceParams{
		UpdatedAt:               now,
		UserID:                  userID,
		AutoTopupSourceWalletID: &src,
	})
}
