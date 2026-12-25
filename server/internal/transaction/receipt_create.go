package transaction

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

type ReceiptCreateInput struct {
	WalletID         string
	Amount           int64
	Description      *string
	CategoryID       *string
	SubcategoryID    *string
	TransactionDate  time.Time
	StoreID          *string
	ShopID           *string
	ReceiptImportID  *string
	ReceiptItemIndex *int64
}

func CreateWithReceipt(ctx context.Context, db sqlcdb.DBTX, userID string, in ReceiptCreateInput) (string, error) {
	if in.Amount <= 0 {
		return "", ErrInvalidAmount
	}
	kind, err := resolveKindTx(ctx, db, userID, in.TransactionDate)
	if err != nil {
		return "", err
	}

	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	txDate := time_util.FormatUTC(in.TransactionDate)
	if err := queries(db).InsertTransaction(ctx, sqlcdb.InsertTransactionParams{
		ID:               id,
		UserID:           userID,
		WalletID:         in.WalletID,
		Type:             "expense",
		Kind:             kind,
		Amount:           in.Amount,
		Description:      in.Description,
		CategoryID:       in.CategoryID,
		SubcategoryID:    in.SubcategoryID,
		TransferGroupID:  nil,
		TransferWalletID: nil,
		StoreID:          in.StoreID,
		ReceiptImportID:  in.ReceiptImportID,
		ReceiptItemIndex: in.ReceiptItemIndex,
		TransactionDate:  txDate,
		AffectsBalance:   true,
		SubscriptionID:   nil,
		ShopID:           in.ShopID,
		CreatedAt:        now,
		UpdatedAt:        now,
	}); err != nil {
		return "", fmt.Errorf("insert transaction: %w", err)
	}
	return id, nil
}

func resolveKindTx(ctx context.Context, db sqlcdb.DBTX, userID string, txDate time.Time) (string, error) {
	tz, err := queries(db).GetUserTimezone(ctx, userID)
	if err != nil {
		return "", err
	}
	if tz == "" {
		tz = "Europe/Moscow"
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

func RefreshWalletBalances(ctx context.Context, db *sql.DB, userID string, walletIDs ...string) error {
	return refreshWalletBalances(ctx, db, userID, time_util.NowUTC(), walletIDs...)
}

func ValidateActiveWallet(ctx context.Context, db *sql.DB, userID, walletID string) error {
	return validateActiveWallet(ctx, db, userID, walletID)
}
