package wallet

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/balance_hooks"
	"github.com/kai-zer-ru/buhgalter/internal/family"
	"github.com/kai-zer-ru/buhgalter/internal/realtime"
	"github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

type ShareResult struct {
	Wallet
	Details ShareDetails `json:"details"`
}

type ShareDetails struct {
	Moved family.MovedCounts `json:"moved"`
}

func Share(ctx context.Context, db *sql.DB, sc auth.Scope, id string) (ShareResult, error) {
	if !sc.InFamily() {
		return ShareResult{}, ErrNotFamilyMember
	}
	acc, err := GetByScope(ctx, db, sc, id)
	if err != nil {
		return ShareResult{}, err
	}
	if acc.OwnerUserID != sc.UserID {
		return ShareResult{}, ErrNotFound
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ShareResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	from := sc.UserID
	moved, err := family.MoveWallet(ctx, tx, id, sc.UserID, sc.PrincipalID, family.MoveOpts{OriginalOwner: &from})
	if errors.Is(err, sql.ErrNoRows) {
		return ShareResult{}, ErrNotFound
	}
	if err != nil {
		return ShareResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return ShareResult{}, err
	}
	_ = wallet_balance.Refresh(ctx, db, sc.UserID, id)
	_ = wallet_balance.Refresh(ctx, db, sc.PrincipalID, id)
	balance_hooks.NotifyRefresh(ctx, db, sc.PrincipalID, time.Time{}, id)
	realtime.NotifyOwnerDataChanged(ctx, db, sc.PrincipalID)
	out, err := GetByScope(ctx, db, sc, id)
	if err != nil {
		return ShareResult{}, err
	}
	return ShareResult{Wallet: out, Details: ShareDetails{Moved: moved}}, nil
}

func Unshare(ctx context.Context, db *sql.DB, sc auth.Scope, id string) (ShareResult, error) {
	if !sc.InFamily() {
		return ShareResult{}, ErrNotFamilyMember
	}
	if !sc.IsOwner() {
		return ShareResult{}, family.ErrOwnerOnly
	}
	acc, err := GetByScope(ctx, db, sc, id)
	if err != nil {
		return ShareResult{}, err
	}
	if acc.OwnerUserID != sc.PrincipalID {
		return ShareResult{}, ErrNotFound
	}
	if acc.OriginalOwner == nil || acc.OriginalOwner.UserID == "" {
		return ShareResult{}, family.ErrNoOriginalOwner
	}
	orig := acc.OriginalOwner.UserID
	if _, err := family.GetMember(ctx, db, sc.FamilyID, orig); err != nil {
		return ShareResult{}, family.ErrNoOriginalOwner
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ShareResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	moved, err := family.MoveWallet(ctx, tx, id, sc.PrincipalID, orig, family.MoveOpts{})
	if errors.Is(err, sql.ErrNoRows) {
		return ShareResult{}, ErrNotFound
	}
	if err != nil {
		return ShareResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return ShareResult{}, err
	}
	_ = wallet_balance.Refresh(ctx, db, orig, id)
	_ = wallet_balance.Refresh(ctx, db, sc.PrincipalID, id)
	balance_hooks.NotifyRefresh(ctx, db, orig, time.Time{}, id)
	realtime.NotifyOwnerDataChanged(ctx, db, sc.PrincipalID)
	realtime.NotifyOwnerDataChanged(ctx, db, orig)
	out, err := GetByScope(ctx, db, auth.Scope{UserID: orig}, id)
	if err != nil {
		return ShareResult{}, err
	}
	return ShareResult{Wallet: out, Details: ShareDetails{Moved: moved}}, nil
}

func IsLinkedPersonal(err error) bool {
	return errors.Is(err, family.ErrLinkedPersonal)
}

func LinkedPersonalLinks(err error) []family.ShareLink {
	if linked, ok := errors.AsType[*family.LinkedPersonalError](err); ok {
		return linked.Links
	}
	return nil
}
