package scope

import (
	"context"
	"database/sql"
	"errors"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
)

var ErrNotFound = errors.New("not found")
var ErrNoFamily = errors.New("not in family")
var ErrInvalidScope = errors.New("invalid scope")

func PrincipalForCreate(sc auth.Scope, catalog string) (string, error) {
	switch catalog {
	case "", Personal:
		if sc.UserID == "" {
			return "", ErrNotFound
		}
		return sc.UserID, nil
	case Family:
		if sc.PrincipalID == "" {
			return "", ErrNoFamily
		}
		return sc.PrincipalID, nil
	default:
		return "", ErrInvalidScope
	}
}

const (
	Personal = "personal"
	Family   = "family"
	All      = "all"
)

// family without a group yields an empty slice (callers skip the query).
func FilterOwnerIDs(s auth.Scope, view string) []string {
	switch view {
	case Personal:
		if s.UserID == "" {
			return nil
		}
		return []string{s.UserID}
	case Family:
		if s.PrincipalID == "" {
			return nil
		}
		return []string{s.PrincipalID}
	default:
		return s.OwnerIDs()
	}
}

func WalletScope(viewer auth.Scope, ownerUserID string) string {
	if viewer.PrincipalID != "" && ownerUserID == viewer.PrincipalID {
		return Family
	}
	return Personal
}

func PrincipalForWallet(ctx context.Context, db sqlcdb.DBTX, ownerIDs []string, walletID string) (string, error) {
	if len(ownerIDs) == 0 {
		return "", ErrNotFound
	}
	row, err := sqlcdb.New(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{
		ID:       walletID,
		OwnerIds: ownerIDs,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return row.UserID, nil
}

func AffectedUsers(ctx context.Context, db sqlcdb.DBTX, ownerID string) ([]string, error) {
	if ownerID == "" {
		return nil, nil
	}
	ids, err := sqlcdb.New(db).ListFamilyMemberIDsByPrincipal(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []string{ownerID}, nil
	}
	return ids, nil
}
