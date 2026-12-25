package debt

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/balance_hooks"
	"github.com/kai-zer-ru/buhgalter/internal/category_seed"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/money"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
	"github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

type Debt struct {
	ID             string  `json:"id"`
	DebtorID       string  `json:"debtor_id"`
	DebtorName     string  `json:"debtor_name"`
	Direction      string  `json:"direction"`
	Amount         int64   `json:"amount"`
	AmountDisplay  string  `json:"amount_display"`
	Currency       string  `json:"currency"`
	AffectsBalance bool    `json:"affects_balance"`
	DebtDate       string  `json:"debt_date"`
	DueDate        string  `json:"due_date"`
	Description    *string `json:"description"`
	TransactionID  *string `json:"transaction_id"`
	IsSettled      bool    `json:"is_settled"`
	SettledAt      *string `json:"settled_at"`
	IsOverdue      bool    `json:"is_overdue"`
	CreatedAt      string  `json:"created_at"`
	WalletID       *string `json:"wallet_id,omitempty"`
	WalletName     *string `json:"wallet_name,omitempty"`
}

type CreateInput struct {
	DebtorID       *string
	DebtorName     *string
	Direction      string
	Amount         int64
	DebtDate       time.Time
	DueDate        time.Time
	AffectsBalance bool
	Description    *string
	WalletID       string
}

type SettleInput struct {
	Amount         int64 // 0 = погасить весь остаток
	SettledAt      time.Time
	AffectsBalance bool
	WalletID       string
}

var (
	ErrNotFound               = errors.New("debt not found")
	ErrInvalidDirection       = errors.New("invalid direction")
	ErrInvalidAmount          = errors.New("invalid amount")
	ErrInvalidDueDate         = errors.New("invalid due date")
	ErrInvalidDebtDate        = errors.New("invalid debt date")
	ErrWalletRequired         = errors.New("wallet required when affects balance")
	ErrInvalidWallet          = errors.New("invalid wallet")
	ErrWalletArchived         = errors.New("wallet is archived")
	ErrAlreadySettled         = errors.New("debt already settled")
	ErrInvalidSettleAmount    = errors.New("invalid settle amount")
	ErrCannotBorrowFromDebtor = errors.New("cannot borrow from debtor who owes you")
	ErrCannotLendToCreditor   = errors.New("cannot lend to creditor you owe")
	ErrPlannedNotAllowed      = errors.New("planned operation is not allowed for debt transactions")
	ErrCurrencyMismatch       = money.ErrCurrencyMismatch
)

func queries(db sqlcdb.DBTX) *sqlcdb.Queries {
	return sqlcdb.New(db)
}

func List(ctx context.Context, db *sql.DB, userID string, settledFilter string) ([]Debt, error) {
	return ListForOwners(ctx, db, []string{userID}, userID, settledFilter)
}

func ListForOwners(ctx context.Context, db *sql.DB, ownerIDs []string, tzUserID, settledFilter string) ([]Debt, error) {
	if len(ownerIDs) == 0 {
		return []Debt{}, nil
	}
	tz, err := userTimezone(ctx, db, tzUserID)
	if err != nil {
		return nil, err
	}
	now := time_util.NowUTC()

	var rows interface{}
	switch settledFilter {
	case "true", "1":
		rows, err = queries(db).ListSettledDebtsByUser(ctx, ownerIDs)
	case "false", "0":
		rows, err = queries(db).ListActiveDebtsByUser(ctx, ownerIDs)
	default:
		rows, err = queries(db).ListAllDebtsByUser(ctx, ownerIDs)
	}
	if err != nil {
		return nil, err
	}

	return debtsFromRows(rows, tz, now)
}

func debtsFromRows(rows interface{}, tz string, now time.Time) ([]Debt, error) {
	switch list := rows.(type) {
	case []sqlcdb.ListActiveDebtsByUserRow:
		return mapDebtRows(list, tz, now, func(i int) debtRowFields { return debtRowFromActive(list[i]) })
	case []sqlcdb.ListSettledDebtsByUserRow:
		return mapDebtRows(list, tz, now, func(i int) debtRowFields { return debtRowFromSettled(list[i]) })
	case []sqlcdb.ListAllDebtsByUserRow:
		return mapDebtRows(list, tz, now, func(i int) debtRowFields { return debtRowFromAll(list[i]) })
	default:
		return nil, fmt.Errorf("unexpected debt row type %T", rows)
	}
}

type debtRowFields struct {
	id, debtorID, debtorName, direction, debtDate, dueDate, createdAt string
	amount                                                            int64
	affectsBalance, isSettled                                         bool
	description, transactionID, settledAt                             *string
	walletID, walletName                                              *string
	currency                                                          string
}

func mapDebtRows[T any](list []T, tz string, now time.Time, at func(int) debtRowFields) ([]Debt, error) {
	out := make([]Debt, 0, len(list))
	for i := range list {
		d, err := debtFromFields(at(i), tz, now)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func debtRowFromActive(r sqlcdb.ListActiveDebtsByUserRow) debtRowFields {
	return debtRowFields{
		id: r.ID, debtorID: r.DebtorID, debtorName: r.DebtorName, direction: r.Direction,
		amount: r.Amount, affectsBalance: r.AffectsBalance, debtDate: r.DebtDate, dueDate: r.DueDate,
		description: r.Description, transactionID: r.TransactionID, isSettled: r.IsSettled,
		settledAt: r.SettledAt, createdAt: r.CreatedAt,
		walletID: r.OpenWalletID, walletName: r.OpenWalletName,
		currency: r.Currency,
	}
}

func debtRowFromSettled(r sqlcdb.ListSettledDebtsByUserRow) debtRowFields {
	return debtRowFields{
		id: r.ID, debtorID: r.DebtorID, debtorName: r.DebtorName, direction: r.Direction,
		amount: r.Amount, affectsBalance: r.AffectsBalance, debtDate: r.DebtDate, dueDate: r.DueDate,
		description: r.Description, transactionID: r.TransactionID, isSettled: r.IsSettled,
		settledAt: r.SettledAt, createdAt: r.CreatedAt,
		walletID: r.OpenWalletID, walletName: r.OpenWalletName,
		currency: r.Currency,
	}
}

func debtRowFromAll(r sqlcdb.ListAllDebtsByUserRow) debtRowFields {
	return debtRowFields{
		id: r.ID, debtorID: r.DebtorID, debtorName: r.DebtorName, direction: r.Direction,
		amount: r.Amount, affectsBalance: r.AffectsBalance, debtDate: r.DebtDate, dueDate: r.DueDate,
		description: r.Description, transactionID: r.TransactionID, isSettled: r.IsSettled,
		settledAt: r.SettledAt, createdAt: r.CreatedAt,
		walletID: r.OpenWalletID, walletName: r.OpenWalletName,
		currency: r.Currency,
	}
}

func debtFromGetRow(row sqlcdb.GetDebtByIDRow, tz string, now time.Time) (Debt, error) {
	return debtFromFields(debtRowFields{
		id: row.ID, debtorID: row.DebtorID, debtorName: row.DebtorName, direction: row.Direction,
		amount: row.Amount, affectsBalance: row.AffectsBalance, debtDate: row.DebtDate, dueDate: row.DueDate,
		description: row.Description, transactionID: row.TransactionID, isSettled: row.IsSettled,
		settledAt: row.SettledAt, createdAt: row.CreatedAt,
		walletID: row.OpenWalletID, walletName: row.OpenWalletName,
		currency: row.Currency,
	}, tz, now)
}

func debtFromFields(f debtRowFields, tz string, now time.Time) (Debt, error) {
	overdue := false
	if !f.isSettled {
		due, err := time_util.ParseUTC(f.dueDate)
		if err != nil {
			return Debt{}, err
		}
		overdue, err = time_util.IsOverdueInTZ(due, now, tz)
		if err != nil {
			return Debt{}, err
		}
	}
	return Debt{
		ID:             f.id,
		DebtorID:       f.debtorID,
		DebtorName:     f.debtorName,
		Direction:      f.direction,
		Amount:         f.amount,
		AmountDisplay:  money.FormatRubles(f.amount),
		Currency:       f.currency,
		AffectsBalance: f.affectsBalance,
		DebtDate:       f.debtDate,
		DueDate:        f.dueDate,
		Description:    f.description,
		TransactionID:  f.transactionID,
		IsSettled:      f.isSettled,
		SettledAt:      f.settledAt,
		IsOverdue:      overdue,
		CreatedAt:      f.createdAt,
		WalletID:       f.walletID,
		WalletName:     f.walletName,
	}, nil
}

func GetByID(ctx context.Context, db *sql.DB, userID, id string) (Debt, error) {
	return GetByIDForOwners(ctx, db, []string{userID}, userID, id)
}

func GetByIDForOwners(ctx context.Context, db *sql.DB, ownerIDs []string, tzUserID, id string) (Debt, error) {
	if len(ownerIDs) == 0 {
		return Debt{}, ErrNotFound
	}
	row, err := queries(db).GetDebtByID(ctx, sqlcdb.GetDebtByIDParams{ID: id, OwnerIds: ownerIDs})
	if errors.Is(err, sql.ErrNoRows) {
		return Debt{}, ErrNotFound
	}
	if err != nil {
		return Debt{}, err
	}
	tz, err := userTimezone(ctx, db, tzUserID)
	if err != nil {
		return Debt{}, err
	}
	return debtFromGetRow(row, tz, time_util.NowUTC())
}

func Create(ctx context.Context, db *sql.DB, userID string, in CreateInput) (Debt, error) {
	if in.Direction != "lent" && in.Direction != "borrowed" {
		return Debt{}, ErrInvalidDirection
	}
	if in.Amount <= 0 {
		return Debt{}, ErrInvalidAmount
	}
	debtorID, err := resolveDebtor(ctx, db, userID, in.DebtorID, in.DebtorName)
	if err != nil {
		return Debt{}, err
	}
	if err := validateDebtDirection(ctx, db, userID, debtorID, in.Direction); err != nil {
		return Debt{}, err
	}
	if in.AffectsBalance {
		if in.WalletID == "" {
			return Debt{}, ErrWalletRequired
		}
		if err := validateActiveWallet(ctx, db, userID, in.WalletID); err != nil {
			return Debt{}, err
		}
	}
	currency, err := openDebtCurrency(ctx, db, userID, in)
	if err != nil {
		return Debt{}, err
	}

	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	debtDate := time_util.FormatUTC(in.DebtDate)
	dueDate := time_util.FormatUTC(in.DueDate)
	affects := in.AffectsBalance

	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Debt{}, err
	}
	defer func() { _ = dbTx.Rollback() }()

	q := queries(dbTx)
	var txID *string
	if in.AffectsBalance {
		created, err := insertDebtTransaction(ctx, dbTx, userID, in, debtorID)
		if err != nil {
			return Debt{}, err
		}
		txID = &created
	}

	if err := q.InsertDebt(ctx, sqlcdb.InsertDebtParams{
		ID: id, UserID: userID, DebtorID: debtorID, Direction: in.Direction,
		Amount: in.Amount, AffectsBalance: affects, DebtDate: debtDate, DueDate: dueDate,
		Description: in.Description, TransactionID: txID,
		IsSettled: false, SettledAt: nil, CreatedAt: now, Currency: currency,
	}); err != nil {
		return Debt{}, err
	}
	if txID != nil {
		if err := q.InsertDebtTransactionLink(ctx, sqlcdb.InsertDebtTransactionLinkParams{
			DebtID: id, TransactionID: *txID, Role: "open",
		}); err != nil {
			return Debt{}, err
		}
	}
	if err := dbTx.Commit(); err != nil {
		return Debt{}, err
	}
	if in.AffectsBalance {
		if err := wallet_balance.Refresh(ctx, db, userID, in.WalletID); err != nil {
			return Debt{}, err
		}
		balance_hooks.NotifyRefresh(ctx, db, userID, in.DebtDate, in.WalletID)
	}
	return GetByID(ctx, db, userID, id)
}

func Settle(ctx context.Context, db *sql.DB, userID, id string, in SettleInput) (Debt, error) {
	existing, err := GetByID(ctx, db, userID, id)
	if err != nil {
		return Debt{}, err
	}
	if existing.IsSettled {
		return Debt{}, ErrAlreadySettled
	}

	settleAmount := in.Amount
	if settleAmount == 0 {
		settleAmount = existing.Amount
	}
	if settleAmount <= 0 || settleAmount > existing.Amount {
		return Debt{}, ErrInvalidSettleAmount
	}

	if in.AffectsBalance {
		if in.WalletID == "" {
			return Debt{}, ErrWalletRequired
		}
		if err := validateActiveWallet(ctx, db, userID, in.WalletID); err != nil {
			return Debt{}, err
		}
		acc, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: in.WalletID, OwnerIds: []string{userID}})
		if err != nil {
			return Debt{}, err
		}
		if existing.Currency != "" && acc.Currency != existing.Currency {
			return Debt{}, ErrCurrencyMismatch
		}
	}

	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Debt{}, err
	}
	defer func() { _ = dbTx.Rollback() }()

	q := queries(dbTx)
	if in.AffectsBalance {
		settleTxID, err := insertSettleTransaction(ctx, dbTx, userID, existing, in, settleAmount)
		if err != nil {
			return Debt{}, err
		}
		if err := q.InsertDebtTransactionLink(ctx, sqlcdb.InsertDebtTransactionLinkParams{
			DebtID: id, TransactionID: settleTxID, Role: "settle",
		}); err != nil {
			return Debt{}, err
		}
	}

	remaining := existing.Amount - settleAmount
	if remaining == 0 {
		settledAt := time_util.FormatUTC(in.SettledAt)
		n, err := q.SettleDebt(ctx, sqlcdb.SettleDebtParams{
			SettledAt: &settledAt, ID: id, UserID: userID,
		})
		if err != nil {
			return Debt{}, err
		}
		if n == 0 {
			return Debt{}, ErrNotFound
		}
	} else {
		n, err := q.ReduceDebtAmount(ctx, sqlcdb.ReduceDebtAmountParams{
			Amount: remaining, ID: id, UserID: userID,
		})
		if err != nil {
			return Debt{}, err
		}
		if n == 0 {
			return Debt{}, ErrNotFound
		}
	}

	if err := dbTx.Commit(); err != nil {
		return Debt{}, err
	}
	if in.AffectsBalance {
		if err := wallet_balance.Refresh(ctx, db, userID, in.WalletID); err != nil {
			return Debt{}, err
		}
		balance_hooks.NotifyRefresh(ctx, db, userID, in.SettledAt, in.WalletID)
	}
	return GetByID(ctx, db, userID, id)
}

func Delete(ctx context.Context, db *sql.DB, userID, id string) error {
	if _, err := GetByID(ctx, db, userID, id); err != nil {
		return err
	}

	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = dbTx.Rollback() }()

	q := queries(dbTx)

	txIDs, err := q.ListTransactionIDsByDebt(ctx, id)
	if err != nil {
		return err
	}
	if err := q.ClearDebtTransactionLinkByDebtID(ctx, sqlcdb.ClearDebtTransactionLinkByDebtIDParams{
		ID: id, UserID: userID,
	}); err != nil {
		return err
	}
	n, err := q.DeleteDebt(ctx, sqlcdb.DeleteDebtParams{ID: id, UserID: userID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	for _, txID := range txIDs {
		if _, err := q.DeleteTransaction(ctx, sqlcdb.DeleteTransactionParams{
			ID: txID, UserID: userID,
		}); err != nil {
			return err
		}
	}
	if err := dbTx.Commit(); err != nil {
		return err
	}
	_ = wallet_balance.Refresh(ctx, db, userID)
	balance_hooks.NotifyAllRefresh(ctx, db, userID, time.Time{})
	return nil
}

func insertDebtTransaction(ctx context.Context, db sqlcdb.DBTX, userID string, in CreateInput, debtorID string) (string, error) {
	txType := "expense"
	if in.Direction == "borrowed" {
		txType = "income"
	}
	catID, err := category_seed.DebtCategoryID(ctx, db, userID, txType)
	if err != nil {
		return "", err
	}
	q := queries(db)
	kind, err := resolveTransactionKind(ctx, db, userID, in.DebtDate)
	if err != nil {
		return "", err
	}
	debtor, err := q.GetDebtorByID(ctx, sqlcdb.GetDebtorByIDParams{ID: debtorID, OwnerIds: []string{userID}})
	if err != nil {
		return "", err
	}
	desc := debtTxDescription(in.Description, debtor.Name, in.Direction, false, false)

	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	txDate := time_util.FormatUTC(in.DebtDate)
	if err := q.InsertTransaction(ctx, sqlcdb.InsertTransactionParams{
		ID: id, UserID: userID, WalletID: in.WalletID,
		Type: txType, Kind: kind, Amount: in.Amount, Description: &desc,
		CategoryID: &catID, SubcategoryID: nil,
		TransferGroupID: nil, TransferWalletID: nil,
		StoreID: nil, ReceiptImportID: nil, ReceiptItemIndex: nil,
		TransactionDate: txDate, AffectsBalance: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return "", err
	}
	return id, nil
}

func insertSettleTransaction(ctx context.Context, db sqlcdb.DBTX, userID string, d Debt, in SettleInput, amount int64) (string, error) {
	txType := "income"
	if d.Direction == "borrowed" {
		txType = "expense"
	}
	catID, err := category_seed.DebtCategoryID(ctx, db, userID, txType)
	if err != nil {
		return "", err
	}
	q := queries(db)
	kind, err := resolveTransactionKind(ctx, db, userID, in.SettledAt)
	if err != nil {
		return "", err
	}
	partial := amount < d.Amount
	desc := debtTxDescription(d.Description, d.DebtorName, d.Direction, true, partial)

	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	txDate := time_util.FormatUTC(in.SettledAt)
	if err := q.InsertTransaction(ctx, sqlcdb.InsertTransactionParams{
		ID: id, UserID: userID, WalletID: in.WalletID,
		Type: txType, Kind: kind, Amount: amount, Description: &desc,
		CategoryID: &catID, SubcategoryID: nil,
		TransferGroupID: nil, TransferWalletID: nil,
		StoreID: nil, ReceiptImportID: nil, ReceiptItemIndex: nil,
		TransactionDate: txDate, AffectsBalance: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return "", err
	}
	return id, nil
}

func debtTxDescription(userDesc *string, debtorName, direction string, settle, partial bool) string {
	var action string
	switch direction {
	case "lent":
		switch {
		case !settle:
			action = "Дал в долг"
		case partial:
			action = "Частичный возврат долга"
		default:
			action = "Возврат долга"
		}
	case "borrowed":
		switch {
		case !settle:
			action = "Взял в долг"
		case partial:
			action = "Частичное погашение долга"
		default:
			action = "Погашение долга"
		}
	}
	base := fmt.Sprintf("%s: %s", action, debtorName)
	if userDesc != nil && strings.TrimSpace(*userDesc) != "" {
		return base + " — " + strings.TrimSpace(*userDesc)
	}
	return base
}

func validateDebtDirection(ctx context.Context, db sqlcdb.DBTX, userID, debtorID, direction string) error {
	var opposite string
	switch direction {
	case "lent":
		opposite = "borrowed"
	case "borrowed":
		opposite = "lent"
	default:
		return ErrInvalidDirection
	}
	count, err := queries(db).CountActiveDebtsByDebtorAndDirection(ctx, sqlcdb.CountActiveDebtsByDebtorAndDirectionParams{
		DebtorID:  debtorID,
		UserID:    userID,
		Direction: opposite,
	})
	if err != nil {
		return err
	}
	if count == 0 {
		return nil
	}
	if direction == "borrowed" {
		return ErrCannotBorrowFromDebtor
	}
	return ErrCannotLendToCreditor
}

func validateActiveWallet(ctx context.Context, db sqlcdb.DBTX, userID, walletID string) error {
	row, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: walletID, OwnerIds: []string{userID}})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidWallet
	}
	if err != nil {
		return err
	}
	if row.Status != "active" {
		return ErrWalletArchived
	}
	return nil
}

func openDebtCurrency(ctx context.Context, db *sql.DB, userID string, in CreateInput) (string, error) {
	if in.AffectsBalance && in.WalletID != "" {
		acc, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: in.WalletID, OwnerIds: []string{userID}})
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrInvalidWallet
		}
		if err != nil {
			return "", err
		}
		return acc.Currency, nil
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

func userTimezone(ctx context.Context, db *sql.DB, userID string) (string, error) {
	tz, err := queries(db).GetUserTimezone(ctx, userID)
	if err != nil {
		return "", err
	}
	if tz == "" {
		return "Europe/Moscow", nil
	}
	return tz, nil
}

func userTimezoneDBTX(ctx context.Context, db sqlcdb.DBTX, userID string) (string, error) {
	tz, err := sqlcdb.New(db).GetUserTimezone(ctx, userID)
	if err != nil {
		return "", err
	}
	if tz == "" {
		return "Europe/Moscow", nil
	}
	return tz, nil
}

func resolveTransactionKind(ctx context.Context, db sqlcdb.DBTX, userID string, txDate time.Time) (string, error) {
	tz, err := userTimezoneDBTX(ctx, db, userID)
	if err != nil {
		return "", err
	}
	future, err := time_util.IsFutureInTZ(txDate, time_util.NowUTC(), tz)
	if err != nil {
		return "", err
	}
	if future {
		return "", ErrPlannedNotAllowed
	}
	return "manual", nil
}
