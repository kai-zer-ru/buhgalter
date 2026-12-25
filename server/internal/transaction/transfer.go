package transaction

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/category_seed"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/money"
	"github.com/kai-zer-ru/buhgalter/internal/scope"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
	"github.com/kai-zer-ru/buhgalter/internal/wallet"
)

type TransferInput struct {
	FromWalletID    string
	ToWalletID      string
	Amount          int64
	ToAmount        int64 // credited amount in the target currency; 0 = not passed
	Commission      int64
	Description     *string
	TransactionDate time.Time
	CreatedAt       time.Time // outgoing leg; zero = now
}

type Transfer struct {
	GroupID           string        `json:"group_id"`
	FromWalletID      string        `json:"from_wallet_id"`
	ToWalletID        string        `json:"to_wallet_id"`
	Amount            int64         `json:"amount"`
	AmountDisplay     string        `json:"amount_display"`
	ToAmount          int64         `json:"to_amount"`
	ToAmountDisplay   string        `json:"to_amount_display"`
	FromCurrency      string        `json:"from_currency"`
	ToCurrency        string        `json:"to_currency"`
	Rate              string        `json:"rate"`
	Commission        int64         `json:"commission"`
	CommissionDisplay string        `json:"commission_display"`
	Description       *string       `json:"description"`
	TransactionDate   string        `json:"transaction_date"`
	Kind              string        `json:"kind"`
	Legs              []Transaction `json:"legs"`
}

func CreateTransfer(ctx context.Context, db *sql.DB, userID string, in TransferInput) (Transfer, error) {
	return CreateTransferOwned(ctx, db, []string{userID}, userID, in)
}

func CreateTransferOwned(ctx context.Context, db *sql.DB, ownerIDs []string, actorID string, in TransferInput) (Transfer, error) {
	if in.FromWalletID == in.ToWalletID {
		return Transfer{}, ErrSameWallet
	}
	if in.Amount <= 0 {
		return Transfer{}, ErrInvalidAmount
	}
	if in.Commission < 0 || in.ToAmount < 0 {
		return Transfer{}, ErrInvalidAmount
	}

	fromOwner, err := scope.PrincipalForWallet(ctx, db, ownerIDs, in.FromWalletID)
	if errors.Is(err, scope.ErrNotFound) {
		return Transfer{}, ErrInvalidWallet
	}
	if err != nil {
		return Transfer{}, err
	}
	toOwner, err := scope.PrincipalForWallet(ctx, db, ownerIDs, in.ToWalletID)
	if errors.Is(err, scope.ErrNotFound) {
		return Transfer{}, ErrInvalidWallet
	}
	if err != nil {
		return Transfer{}, err
	}

	kind, err := resolveKind(ctx, db, fromOwner, in.TransactionDate)
	if err != nil {
		return Transfer{}, err
	}
	if err := assertDepositTransferDate(ctx, db, in.FromWalletID, in.ToWalletID, in.TransactionDate); err != nil {
		return Transfer{}, err
	}

	catFrom, err := category_seed.TransferCategoryID(ctx, db, fromOwner)
	if err != nil {
		return Transfer{}, err
	}
	catTo, err := category_seed.TransferCategoryID(ctx, db, toOwner)
	if err != nil {
		return Transfer{}, err
	}
	commissionCatID, err := category_seed.CommissionCategoryID(ctx, db, fromOwner)
	if err != nil {
		return Transfer{}, err
	}

	groupID := uuid.NewString()
	outNow := transferCreatedAt(in)
	inNow := outNow.Add(time.Millisecond)
	commissionNow := inNow.Add(time.Millisecond)
	outCreated := outNow.Format(time.RFC3339Nano)
	inCreated := inNow.Format(time.RFC3339Nano)
	commissionCreated := commissionNow.Format(time.RFC3339Nano)
	updated := outCreated
	txDate := time_util.FormatUTC(in.TransactionDate)
	outID := uuid.NewString()
	inID := uuid.NewString()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Transfer{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := lockOwnedWallets(ctx, tx, map[string]string{
		in.FromWalletID: fromOwner,
		in.ToWalletID:   toOwner,
	}); err != nil {
		return Transfer{}, err
	}
	if err := validateWalletForTransfer(ctx, tx, ownerIDs, in.FromWalletID, true); err != nil {
		return Transfer{}, err
	}
	if err := validateWalletForTransfer(ctx, tx, ownerIDs, in.ToWalletID, true); err != nil {
		return Transfer{}, err
	}
	toAmount, err := resolveTransferToAmount(ctx, tx, ownerIDs, in)
	if err != nil {
		return Transfer{}, err
	}
	fromType, toType, err := walletTypes(ctx, tx, ownerIDs, in.FromWalletID, in.ToWalletID)
	if err != nil {
		return Transfer{}, err
	}
	commissionDesc := transferCommissionDescription(fromType, toType)

	q := queries(tx)
	createdBy := actorID
	if err := q.InsertTransaction(ctx, sqlcdb.InsertTransactionParams{
		ID: outID, UserID: fromOwner, WalletID: in.FromWalletID,
		Type: "transfer", Kind: kind, Amount: in.Amount, Description: in.Description,
		CategoryID: &catFrom, SubcategoryID: nil,
		TransferGroupID: &groupID, TransferWalletID: &in.ToWalletID,
		StoreID: nil, ReceiptImportID: nil, ReceiptItemIndex: nil,
		TransactionDate: txDate, AffectsBalance: true, CreatedByUserID: &createdBy, CreatedAt: outCreated, UpdatedAt: updated,
	}); err != nil {
		return Transfer{}, fmt.Errorf("insert transfer out: %w", err)
	}
	if err := q.InsertTransaction(ctx, sqlcdb.InsertTransactionParams{
		ID: inID, UserID: toOwner, WalletID: in.ToWalletID,
		Type: "transfer", Kind: kind, Amount: toAmount, Description: in.Description,
		CategoryID: &catTo, SubcategoryID: nil,
		TransferGroupID: &groupID, TransferWalletID: &in.FromWalletID,
		StoreID: nil, ReceiptImportID: nil, ReceiptItemIndex: nil,
		TransactionDate: txDate, AffectsBalance: true, CreatedByUserID: &createdBy, CreatedAt: inCreated, UpdatedAt: updated,
	}); err != nil {
		return Transfer{}, fmt.Errorf("insert transfer in: %w", err)
	}
	if err := insertTransferCommission(ctx, q, fromOwner, &createdBy, groupID, in.FromWalletID, commissionCatID, in.Commission, commissionDesc, kind, txDate, commissionCreated, updated); err != nil {
		return Transfer{}, err
	}
	if err := refreshBalancesOnTx(ctx, tx, fromOwner, in.FromWalletID); err != nil {
		return Transfer{}, err
	}
	if err := refreshBalancesOnTx(ctx, tx, toOwner, in.ToWalletID); err != nil {
		return Transfer{}, err
	}
	if err := tx.Commit(); err != nil {
		return Transfer{}, err
	}
	notifyBalancesAfterCommit(ctx, db, fromOwner, in.TransactionDate, in.FromWalletID)
	notifyBalancesAfterCommit(ctx, db, toOwner, in.TransactionDate, in.ToWalletID)
	return GetTransferOwned(ctx, db, ownerIDs, actorID, groupID)
}

func CreateTransferForWalletDeleteTx(ctx context.Context, db sqlcdb.DBTX, userID string, in TransferInput) (Transfer, error) {
	if in.FromWalletID == in.ToWalletID {
		return Transfer{}, ErrSameWallet
	}
	if in.Amount <= 0 {
		return Transfer{}, ErrInvalidAmount
	}
	if in.Commission != 0 {
		return Transfer{}, ErrInvalidAmount
	}
	if err := lockOwnedWallets(ctx, db, map[string]string{
		in.FromWalletID: userID,
		in.ToWalletID:   userID,
	}); err != nil {
		return Transfer{}, err
	}
	if err := validateWalletForTransfer(ctx, db, []string{userID}, in.FromWalletID, false); err != nil {
		return Transfer{}, err
	}
	if err := validateWalletForTransfer(ctx, db, []string{userID}, in.ToWalletID, true); err != nil {
		return Transfer{}, err
	}
	fromCur, toCur, err := transferCurrencies(ctx, db, []string{userID}, in.FromWalletID, in.ToWalletID)
	if err != nil {
		return Transfer{}, err
	}
	if fromCur != toCur {
		return Transfer{}, ErrCurrencyMismatch
	}
	toAmount := in.Amount

	kind, err := resolveKind(ctx, db, userID, in.TransactionDate)
	if err != nil {
		return Transfer{}, err
	}

	catID, err := category_seed.TransferCategoryID(ctx, db, userID)
	if err != nil {
		return Transfer{}, err
	}
	commissionCatID, err := category_seed.CommissionCategoryID(ctx, db, userID)
	if err != nil {
		return Transfer{}, err
	}
	fromType, toType, err := walletTypes(ctx, db, []string{userID}, in.FromWalletID, in.ToWalletID)
	if err != nil {
		return Transfer{}, err
	}
	commissionDesc := transferCommissionDescription(fromType, toType)

	groupID := uuid.NewString()
	outNow := time.Now().UTC()
	inNow := outNow.Add(time.Millisecond)
	commissionNow := inNow.Add(time.Millisecond)
	outCreated := outNow.Format(time.RFC3339Nano)
	inCreated := inNow.Format(time.RFC3339Nano)
	commissionCreated := commissionNow.Format(time.RFC3339Nano)
	updated := outCreated
	txDate := time_util.FormatUTC(in.TransactionDate)
	outID := uuid.NewString()
	inID := uuid.NewString()

	q := queries(db)
	createdBy := userID
	if err := q.InsertTransaction(ctx, sqlcdb.InsertTransactionParams{
		ID: outID, UserID: userID, WalletID: in.FromWalletID,
		Type: "transfer", Kind: kind, Amount: in.Amount, Description: in.Description,
		CategoryID: &catID, SubcategoryID: nil,
		TransferGroupID: &groupID, TransferWalletID: &in.ToWalletID,
		StoreID: nil, ReceiptImportID: nil, ReceiptItemIndex: nil,
		TransactionDate: txDate, AffectsBalance: true, CreatedByUserID: &createdBy, CreatedAt: outCreated, UpdatedAt: updated,
	}); err != nil {
		return Transfer{}, fmt.Errorf("insert transfer out: %w", err)
	}
	if err := q.InsertTransaction(ctx, sqlcdb.InsertTransactionParams{
		ID: inID, UserID: userID, WalletID: in.ToWalletID,
		Type: "transfer", Kind: kind, Amount: toAmount, Description: in.Description,
		CategoryID: &catID, SubcategoryID: nil,
		TransferGroupID: &groupID, TransferWalletID: &in.FromWalletID,
		StoreID: nil, ReceiptImportID: nil, ReceiptItemIndex: nil,
		TransactionDate: txDate, AffectsBalance: true, CreatedByUserID: &createdBy, CreatedAt: inCreated, UpdatedAt: updated,
	}); err != nil {
		return Transfer{}, fmt.Errorf("insert transfer in: %w", err)
	}
	if err := insertTransferCommission(ctx, q, userID, &createdBy, groupID, in.FromWalletID, commissionCatID, 0, commissionDesc, kind, txDate, commissionCreated, updated); err != nil {
		return Transfer{}, err
	}
	return Transfer{GroupID: groupID}, nil
}

func UpdateTransferOwned(ctx context.Context, db *sql.DB, ownerIDs []string, actorID, groupID string, in TransferInput) (Transfer, error) {
	if in.FromWalletID == in.ToWalletID {
		return Transfer{}, ErrSameWallet
	}
	if in.Amount <= 0 {
		return Transfer{}, ErrInvalidAmount
	}
	if in.Commission < 0 || in.ToAmount < 0 {
		return Transfer{}, ErrInvalidAmount
	}

	all, err := queries(db).ListTransferGroupRows(ctx, &groupID)
	if err != nil {
		return Transfer{}, err
	}
	if !transferGroupVisible(all, ownerIDs) {
		return Transfer{}, ErrTransferNotFound
	}
	accIDs := transferGroupWalletIDs(all, in.FromWalletID, in.ToWalletID)
	if err := requireVisibleWallets(ctx, db, ownerIDs, accIDs...); err != nil {
		return Transfer{}, err
	}
	legOwners := transferGroupOwners(all)
	rows, err := queries(db).ListTransactionsByTransferGroup(ctx, sqlcdb.ListTransactionsByTransferGroupParams{
		TransferGroupID: &groupID, OwnerIds: legOwners,
	})
	if err != nil {
		return Transfer{}, err
	}
	fromOwner, err := scope.PrincipalForWallet(ctx, db, ownerIDs, in.FromWalletID)
	if errors.Is(err, scope.ErrNotFound) {
		return Transfer{}, ErrInvalidWallet
	}
	if err != nil {
		return Transfer{}, err
	}
	commissionCatID, err := category_seed.CommissionCategoryID(ctx, db, fromOwner)
	if err != nil {
		return Transfer{}, err
	}
	transferLegs := filterTransferLegs(rows)
	commissionLeg := findCommissionLeg(rows, commissionCatID)
	if len(transferLegs) != 2 {
		return Transfer{}, ErrTransferNotFound
	}

	kind, err := resolveKind(ctx, db, fromOwner, in.TransactionDate)
	if err != nil {
		return Transfer{}, err
	}
	toOwner, err := scope.PrincipalForWallet(ctx, db, ownerIDs, in.ToWalletID)
	if errors.Is(err, scope.ErrNotFound) {
		return Transfer{}, ErrInvalidWallet
	}
	if err != nil {
		return Transfer{}, err
	}
	lockOwners := map[string]string{in.FromWalletID: fromOwner, in.ToWalletID: toOwner}
	for _, row := range all {
		lockOwners[row.WalletID] = row.UserID
	}

	now := time.Now().UTC().Format(time.RFC3339)
	txDate := time_util.FormatUTC(in.TransactionDate)

	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Transfer{}, err
	}
	defer func() { _ = dbTx.Rollback() }()

	if err := lockOwnedWallets(ctx, dbTx, lockOwners); err != nil {
		return Transfer{}, err
	}
	if err := validateWalletForTransfer(ctx, dbTx, ownerIDs, in.FromWalletID, true); err != nil {
		return Transfer{}, err
	}
	if err := validateWalletForTransfer(ctx, dbTx, ownerIDs, in.ToWalletID, true); err != nil {
		return Transfer{}, err
	}
	toAmount, err := resolveTransferToAmount(ctx, dbTx, ownerIDs, in)
	if err != nil {
		return Transfer{}, err
	}

	q := queries(dbTx)
	outCreated := time.Now().UTC().Format(time.RFC3339Nano)
	inCreated := time.Now().UTC().Add(time.Millisecond).Format(time.RFC3339Nano)
	for i, leg := range transferLegs {
		var walletID string
		var transferWalletID string
		var legCreated string
		legAmount := in.Amount
		if i == 0 {
			walletID = in.FromWalletID
			transferWalletID = in.ToWalletID
			legCreated = outCreated
		} else {
			walletID = in.ToWalletID
			transferWalletID = in.FromWalletID
			legCreated = inCreated
			legAmount = toAmount
		}
		if err := q.UpdateTransferLeg(ctx, sqlcdb.UpdateTransferLegParams{
			WalletID: walletID, Amount: legAmount, Description: in.Description,
			TransactionDate: txDate, Kind: kind, UpdatedAt: now,
			ID: leg.ID, UserID: leg.UserID,
		}); err != nil {
			return Transfer{}, err
		}
		if err := updateTransferWalletID(ctx, q, leg.ID, leg.UserID, transferWalletID, now); err != nil {
			return Transfer{}, err
		}
		if err := updateTransferCreatedAt(ctx, q, leg.ID, leg.UserID, legCreated); err != nil {
			return Transfer{}, err
		}
	}
	commissionCreated := time.Now().UTC().Add(2 * time.Millisecond).Format(time.RFC3339Nano)
	fromType, toType, err := walletTypes(ctx, db, ownerIDs, in.FromWalletID, in.ToWalletID)
	if err != nil {
		return Transfer{}, err
	}
	commissionDesc := transferCommissionDescription(fromType, toType)
	if err := syncTransferCommission(ctx, q, fromOwner, groupID, in.FromWalletID, commissionCatID, in.Commission, commissionDesc, kind, txDate, now, commissionCreated, commissionLeg); err != nil {
		return Transfer{}, err
	}
	walletIDs := uniqueWalletIDs(accIDs...)
	if err := refreshTransferBalances(ctx, dbTx, ownerIDs, walletIDs...); err != nil {
		return Transfer{}, err
	}
	if err := dbTx.Commit(); err != nil {
		return Transfer{}, err
	}
	for _, accID := range walletIDs {
		owner, err := scope.PrincipalForWallet(ctx, db, ownerIDs, accID)
		if err != nil {
			continue
		}
		notifyBalancesAfterCommit(ctx, db, owner, in.TransactionDate, accID)
	}
	return GetTransferOwned(ctx, db, ownerIDs, actorID, groupID)
}

func DeleteTransferOwned(ctx context.Context, db *sql.DB, ownerIDs []string, actorID, groupID string) error {
	_ = actorID
	gid := groupID
	all, err := queries(db).ListTransferGroupRows(ctx, &gid)
	if err != nil {
		return err
	}
	if !transferGroupVisible(all, ownerIDs) {
		return ErrTransferNotFound
	}
	accIDs := transferGroupWalletIDs(all)
	if err := requireVisibleWallets(ctx, db, ownerIDs, accIDs...); err != nil {
		return err
	}
	legOwners := transferGroupOwners(all)
	rows, err := queries(db).ListTransactionsByTransferGroup(ctx, sqlcdb.ListTransactionsByTransferGroupParams{
		TransferGroupID: &gid, OwnerIds: legOwners,
	})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return ErrTransferNotFound
	}
	var asOf time.Time
	for i, row := range rows {
		if i == 0 {
			asOf, _ = time_util.ParseUTC(row.TransactionDate)
		}
	}
	q := queries(db)
	for _, row := range all {
		n, err := q.DeleteTransaction(ctx, sqlcdb.DeleteTransactionParams{ID: row.ID, UserID: row.UserID})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrTransferNotFound
		}
	}
	return refreshTransferWalletBalances(ctx, db, ownerIDs, asOf, accIDs...)
}

func GetTransferOwned(ctx context.Context, db *sql.DB, ownerIDs []string, actorID, groupID string) (Transfer, error) {
	gid := groupID
	rows, err := queries(db).ListTransactionsByTransferGroup(ctx, sqlcdb.ListTransactionsByTransferGroupParams{
		TransferGroupID: &gid, OwnerIds: ownerIDs,
	})
	if err != nil {
		return Transfer{}, err
	}
	if len(rows) == 0 {
		return Transfer{}, ErrTransferNotFound
	}

	commissionCatID, err := category_seed.CommissionCategoryID(ctx, db, rows[0].UserID)
	if err != nil {
		return Transfer{}, err
	}
	transferLegs := filterTransferLegs(rows)
	commissionLeg := findCommissionLeg(rows, commissionCatID)
	if len(transferLegs) == 0 {
		return Transfer{}, ErrTransferNotFound
	}

	legs := make([]Transaction, 0, len(transferLegs))
	var fromID, toID string
	for i, row := range transferLegs {
		leg := txFromGroupRow(row)
		decorateVisible(ctx, db, actorID, ownerIDs, &leg)
		legs = append(legs, leg)
		if i == 0 {
			fromID = row.WalletID
			if row.TransferWalletID != nil {
				toID = *row.TransferWalletID
			}
		}
	}

	first := transferLegs[0]
	fromCurrency := legCurrency(first)
	toAmount := first.Amount
	toCurrency := fromCurrency
	if len(transferLegs) > 1 {
		toAmount = transferLegs[1].Amount
		toCurrency = legCurrency(transferLegs[1])
	}
	var commission int64
	if commissionLeg != nil {
		commission = commissionLeg.Amount
	}
	return Transfer{
		GroupID:           groupID,
		FromWalletID:      fromID,
		ToWalletID:        toID,
		Amount:            first.Amount,
		AmountDisplay:     money.FormatRubles(first.Amount),
		ToAmount:          toAmount,
		ToAmountDisplay:   money.FormatRubles(toAmount),
		FromCurrency:      fromCurrency,
		ToCurrency:        toCurrency,
		Rate:              money.Rate(first.Amount, toAmount),
		Commission:        commission,
		CommissionDisplay: money.FormatRubles(commission),
		Description:       first.Description,
		TransactionDate:   first.TransactionDate,
		Kind:              first.Kind,
		Legs:              legs,
	}, nil
}

func insertTransferCommission(
	ctx context.Context,
	q *sqlcdb.Queries,
	userID string,
	createdBy *string,
	groupID, fromWalletID, commissionCatID string,
	commission int64,
	description *string,
	kind, txDate, createdAt, updatedAt string,
) error {
	if commission <= 0 {
		return nil
	}
	id := uuid.NewString()
	return q.InsertTransaction(ctx, sqlcdb.InsertTransactionParams{
		ID: id, UserID: userID, WalletID: fromWalletID,
		Type: "expense", Kind: kind, Amount: commission, Description: description,
		CategoryID: &commissionCatID, SubcategoryID: nil,
		TransferGroupID: &groupID, TransferWalletID: nil,
		StoreID: nil, ReceiptImportID: nil, ReceiptItemIndex: nil,
		TransactionDate: txDate, AffectsBalance: true, CreatedByUserID: createdBy, CreatedAt: createdAt, UpdatedAt: updatedAt,
	})
}

func syncTransferCommission(
	ctx context.Context,
	q *sqlcdb.Queries,
	userID, groupID, fromWalletID, commissionCatID string,
	commission int64,
	description *string,
	kind, txDate, updatedAt, createdAt string,
	existing *sqlcdb.ListTransactionsByTransferGroupRow,
) error {
	if commission <= 0 {
		if existing == nil {
			return nil
		}
		n, err := q.DeleteTransaction(ctx, sqlcdb.DeleteTransactionParams{ID: existing.ID, UserID: userID})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return nil
	}
	if existing != nil {
		return q.UpdateTransaction(ctx, sqlcdb.UpdateTransactionParams{
			WalletID: fromWalletID, Type: "expense", Kind: kind, Amount: commission, Description: description,
			CategoryID: &commissionCatID, SubcategoryID: nil, StoreID: nil, TransactionDate: txDate, UpdatedAt: updatedAt,
			ID: existing.ID, UserID: userID,
		})
	}
	createdBy := userID
	return q.InsertTransaction(ctx, sqlcdb.InsertTransactionParams{
		ID: uuid.NewString(), UserID: userID, WalletID: fromWalletID,
		Type: "expense", Kind: kind, Amount: commission, Description: description,
		CategoryID: &commissionCatID, SubcategoryID: nil,
		TransferGroupID: &groupID, TransferWalletID: nil,
		StoreID: nil, ReceiptImportID: nil, ReceiptItemIndex: nil,
		TransactionDate: txDate, AffectsBalance: true, CreatedByUserID: &createdBy, CreatedAt: createdAt, UpdatedAt: updatedAt,
	})
}

func filterTransferLegs(rows []sqlcdb.ListTransactionsByTransferGroupRow) []sqlcdb.ListTransactionsByTransferGroupRow {
	out := make([]sqlcdb.ListTransactionsByTransferGroupRow, 0, 2)
	for _, row := range rows {
		if row.Type == "transfer" {
			out = append(out, row)
		}
	}
	return out
}

func findCommissionLeg(rows []sqlcdb.ListTransactionsByTransferGroupRow, commissionCatID string) *sqlcdb.ListTransactionsByTransferGroupRow {
	for i := range rows {
		row := &rows[i]
		if row.Type != "expense" || row.CategoryID == nil || *row.CategoryID != commissionCatID {
			continue
		}
		return row
	}
	return nil
}

func updateTransferCreatedAt(ctx context.Context, q *sqlcdb.Queries, id, userID, createdAt string) error {
	return q.UpdateTransferCreatedAt(ctx, sqlcdb.UpdateTransferCreatedAtParams{
		CreatedAt: createdAt,
		ID:        id,
		UserID:    userID,
	})
}

func updateTransferWalletID(ctx context.Context, q *sqlcdb.Queries, id, userID, transferWalletID, updatedAt string) error {
	return q.UpdateTransferWalletID(ctx, sqlcdb.UpdateTransferWalletIDParams{
		TransferWalletID: &transferWalletID,
		UpdatedAt:        updatedAt,
		ID:               id,
		UserID:           userID,
	})
}

func transferCreatedAt(in TransferInput) time.Time {
	if !in.CreatedAt.IsZero() {
		return in.CreatedAt.UTC()
	}
	return time.Now().UTC()
}

func walletTypes(ctx context.Context, db sqlcdb.DBTX, ownerIDs []string, fromID, toID string) (string, string, error) {
	fromRow, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: fromID, OwnerIds: ownerIDs})
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrInvalidWallet
	}
	if err != nil {
		return "", "", err
	}
	toRow, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: toID, OwnerIds: ownerIDs})
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrInvalidWallet
	}
	if err != nil {
		return "", "", err
	}
	return fromRow.Type, toRow.Type, nil
}

func legCurrency(row sqlcdb.ListTransactionsByTransferGroupRow) string {
	if row.WalletCurrency != nil {
		return *row.WalletCurrency
	}
	return ""
}

func transferCurrencies(ctx context.Context, db sqlcdb.DBTX, ownerIDs []string, fromID, toID string) (string, string, error) {
	fromRow, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: fromID, OwnerIds: ownerIDs})
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrInvalidWallet
	}
	if err != nil {
		return "", "", err
	}
	toRow, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: toID, OwnerIds: ownerIDs})
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrInvalidWallet
	}
	if err != nil {
		return "", "", err
	}
	return fromRow.Currency, toRow.Currency, nil
}

func resolveTransferToAmount(ctx context.Context, db sqlcdb.DBTX, ownerIDs []string, in TransferInput) (int64, error) {
	fromCur, toCur, err := transferCurrencies(ctx, db, ownerIDs, in.FromWalletID, in.ToWalletID)
	if err != nil {
		return 0, err
	}
	return TransferToAmount(fromCur, toCur, in.Amount, in.ToAmount)
}

func TransferToAmount(fromCur, toCur string, amount, toAmount int64) (int64, error) {
	if fromCur == toCur {
		if toAmount != 0 && toAmount != amount {
			return 0, ErrTransferToAmountMismatch
		}
		return amount, nil
	}
	if toAmount <= 0 {
		return 0, ErrTransferToAmountRequired
	}
	return toAmount, nil
}

func transferCommissionDescription(fromType, toType string) *string {
	if fromType == "credit_card" {
		s := "Комиссия за перевод"
		return &s
	}
	if toType == "credit_card" {
		s := "Комиссия за использование карты"
		return &s
	}
	return nil
}

func lockOwnedWallets(ctx context.Context, db sqlcdb.DBTX, owners map[string]string) error {
	ids := make([]string, 0, len(owners))
	for id := range owners {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		owner := owners[id]
		if err := wallet.LockRow(ctx, db, owner, id); err != nil {
			if errors.Is(err, wallet.ErrNotFound) {
				return ErrInvalidWallet
			}
			return err
		}
	}
	return nil
}

func transferGroupVisible(rows []sqlcdb.ListTransferGroupRowsRow, ownerIDs []string) bool {
	vis := make(map[string]struct{}, len(ownerIDs))
	for _, id := range ownerIDs {
		vis[id] = struct{}{}
	}
	for _, row := range rows {
		if _, ok := vis[row.UserID]; ok {
			return true
		}
	}
	return false
}

func transferGroupWalletIDs(rows []sqlcdb.ListTransferGroupRowsRow, extra ...string) []string {
	ids := extra
	for _, row := range rows {
		ids = append(ids, row.WalletID)
	}
	return uniqueWalletIDs(ids...)
}

func transferGroupOwners(rows []sqlcdb.ListTransferGroupRowsRow) []string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.UserID)
	}
	return uniqueWalletIDs(ids...)
}

func refreshTransferBalances(ctx context.Context, db sqlcdb.DBTX, ownerIDs []string, walletIDs ...string) error {
	for _, id := range uniqueWalletIDs(walletIDs...) {
		owner, err := scope.PrincipalForWallet(ctx, db, ownerIDs, id)
		if err != nil {
			return err
		}
		if err := refreshBalancesOnTx(ctx, db, owner, id); err != nil {
			return err
		}
	}
	return nil
}

func refreshTransferWalletBalances(ctx context.Context, db *sql.DB, ownerIDs []string, asOf time.Time, walletIDs ...string) error {
	for _, id := range uniqueWalletIDs(walletIDs...) {
		owner, err := scope.PrincipalForWallet(ctx, db, ownerIDs, id)
		if err != nil {
			return err
		}
		if err := refreshWalletBalances(ctx, db, owner, asOf, id); err != nil {
			return err
		}
	}
	return nil
}
