package http_server

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
	"github.com/kai-zer-ru/buhgalter/internal/wallet"
	"github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

type transferToRequest struct {
	TransferToWalletID *string `json:"transfer_to_wallet_id"`
}

func parseTransferToWalletID(r *http.Request, req transferToRequest) string {
	toID := strings.TrimSpace(r.URL.Query().Get("transfer_to_wallet_id"))
	if toID == "" && req.TransferToWalletID != nil {
		toID = strings.TrimSpace(*req.TransferToWalletID)
	}
	return toID
}

func walletTransferAmount(ctx context.Context, db *sql.DB, userID string, acc wallet.Wallet) (int64, error) {
	if wallet.IsCreditCard(acc.Type) {
		return 0, nil
	}
	computed, err := wallet_balance.ComputeAll(ctx, db, userID)
	if err != nil {
		if acc.Status != "active" {
			return 0, nil
		}
		return acc.Balance, nil
	}
	if acc.Status != "active" {
		return computed[acc.ID], nil
	}
	return InactiveWalletTransferAmount(acc, computed), nil
}

func InactiveWalletTransferAmount(acc wallet.Wallet, computed map[string]int64) int64 {
	if wallet.IsCreditCard(acc.Type) {
		return 0
	}
	amount := computed[acc.ID]
	if acc.Balance > amount {
		return acc.Balance
	}
	return amount
}

func cashBankBalanceNeedsTransfer(acc wallet.Wallet, amount int64) bool {
	if wallet.IsCreditCard(acc.Type) {
		return false
	}
	return wallet.RequiresBalanceTransfer(acc) || amount > 0
}

var errTransferTargetRequired = errors.New("transfer target required")

func transferBalanceBeforeInactive(
	ctx context.Context,
	db sqlcdb.DBTX,
	userID, fromID, toID string,
	amount int64,
	description string,
) error {
	if amount <= 0 {
		return nil
	}
	if toID == "" {
		return errTransferTargetRequired
	}
	desc := description
	_, err := transaction.CreateTransferForWalletDeleteTx(ctx, db, userID, transaction.TransferInput{
		FromWalletID:    fromID,
		ToWalletID:      toID,
		Amount:          amount,
		Description:     &desc,
		TransactionDate: time.Now().UTC(),
	})
	return err
}

func inactivateWallet(
	ctx context.Context,
	db *sql.DB,
	sc auth.Scope,
	id, status, toID string,
) (wallet.Wallet, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return wallet.Wallet{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := wallet.LockRowByScope(ctx, tx, sc, id); err != nil {
		return wallet.Wallet{}, err
	}
	acc, err := wallet.GetByScope(ctx, tx, sc, id)
	if err != nil {
		return wallet.Wallet{}, err
	}
	userID := acc.OwnerUserID
	if acc.Status == "deleted" {
		return wallet.Wallet{}, wallet.ErrArchived
	}
	if acc.Status == status {
		return acc, nil
	}

	transferAmount, err := walletTransferAmount(ctx, db, userID, acc)
	if err != nil {
		return wallet.Wallet{}, err
	}

	transferDesc := wallet.ArchiveTransferDescription(acc.Name)
	if status == "deleted" {
		transferDesc = wallet.DeleteTransferDescription(acc.Name)
	}
	now := time.Now().UTC()
	transferredTo := ""
	if cashBankBalanceNeedsTransfer(acc, transferAmount) {
		if err := transferBalanceBeforeInactive(ctx, tx, userID, id, toID, transferAmount, transferDesc); err != nil {
			return wallet.Wallet{}, err
		}
		if transferAmount > 0 && toID != "" {
			transferredTo = toID
		}
	}

	updated, err := wallet.SetStatusByScope(ctx, tx, sc, id, status)
	if err != nil {
		return wallet.Wallet{}, err
	}
	if err := tx.Commit(); err != nil {
		return wallet.Wallet{}, err
	}
	if transferredTo != "" {
		if err := transaction.RefreshBalances(ctx, db, userID, now, id, transferredTo); err == nil {
			if fresh, err := wallet.GetByScope(ctx, db, sc, id); err == nil {
				updated = fresh
			}
		}
	}
	return updated, nil
}

func writeInactivateWalletError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, wallet.ErrNotFound) {
		app_error.WriteR(w, r, http.StatusNotFound, app_error.NotFound)
		return true
	}
	if errors.Is(err, wallet.ErrCreditCardArchiveNotFullyPaid) {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CREDIT_CARD_ARCHIVE_NOT_FULLY_PAID")
		return true
	}
	return writeWalletTransferError(w, r, err)
}

func writeWalletTransferError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errTransferTargetRequired) {
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_TRANSFER_REQUIRED")
		return true
	}
	switch {
	case errors.Is(err, transaction.ErrInvalidWallet):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_NOT_FOUND")
	case errors.Is(err, transaction.ErrWalletArchived):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_WALLET_ARCHIVED")
	case errors.Is(err, transaction.ErrSameWallet):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TRANSFER_SAME_WALLET")
	case errors.Is(err, transaction.ErrInvalidAmount):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_TX_AMOUNT_POSITIVE")
	case errors.Is(err, transaction.ErrCurrencyMismatch):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_CURRENCY_MISMATCH")
	case errors.Is(err, transaction.ErrTransferNotFound):
		app_error.WriteInternal(w, r, err)
	default:
		if strings.Contains(err.Error(), "invalid timezone") {
			app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_INVALID_TIMEZONE")
		} else {
			app_error.WriteInternal(w, r, err)
		}
	}
	return true
}
