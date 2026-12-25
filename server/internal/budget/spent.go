package budget

import (
	"context"
	"database/sql"
	"errors"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/money"
)

type SpentPreview struct {
	Spent        int64  `json:"spent"`
	SpentDisplay string `json:"spent_display"`
}

type SpentPreviewInput struct {
	Month         string
	Scope         string
	CategoryID    *string
	SubcategoryID *string
	WalletID      *string
	Currency      string
}

func PreviewSpent(ctx context.Context, db *sql.DB, userID string, in SpentPreviewInput) (SpentPreview, error) {
	month, err := resolveMonth(ctx, db, userID, in.Month)
	if err != nil {
		return SpentPreview{}, err
	}
	scopeIn := Input{
		Scope:         in.Scope,
		CategoryID:    in.CategoryID,
		SubcategoryID: in.SubcategoryID,
		WalletID:      in.WalletID,
		Month:         month,
		IsActive:      true,
	}
	scopeIn, err = resolveScopeRefs(ctx, db, userID, scopeIn)
	if err != nil {
		return SpentPreview{}, err
	}
	if err := validateSpentPreviewInput(ctx, db, userID, scopeIn); err != nil {
		return SpentPreview{}, err
	}
	periodStart, periodEnd, err := MonthBounds(ctx, db, userID, month)
	if err != nil {
		return SpentPreview{}, err
	}
	currency := in.Currency
	if scopeIn.WalletID != nil && *scopeIn.WalletID != "" {
		acc, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: *scopeIn.WalletID, OwnerIds: []string{userID}})
		if err != nil {
			return SpentPreview{}, err
		}
		currency = acc.Currency
	} else {
		profile, err := queries(db).GetUserFormatting(ctx, userID)
		if err != nil {
			return SpentPreview{}, err
		}
		currency, err = money.ParseQueryCurrency(currency, profile.Currency)
		if err != nil {
			return SpentPreview{}, ErrInvalidCurrency
		}
	}
	spent, err := spentForBudget(
		ctx, db, userID, scopeIn.Scope,
		scopeIn.CategoryID, scopeIn.SubcategoryID, scopeIn.WalletID,
		periodStart, periodEnd, currency,
	)
	if err != nil {
		return SpentPreview{}, err
	}
	return SpentPreview{
		Spent:        spent,
		SpentDisplay: money.FormatRubles(spent),
	}, nil
}

func validateSpentPreviewInput(ctx context.Context, db *sql.DB, userID string, in Input) error {
	switch in.Scope {
	case ScopeCategory, ScopeSubcategory, ScopeAllExpense:
	default:
		return ErrInvalidScope
	}
	if in.Scope == ScopeCategory {
		if in.CategoryID == nil || *in.CategoryID == "" {
			return ErrInvalidCategory
		}
		if err := validateExpenseCategory(ctx, db, userID, *in.CategoryID); err != nil {
			return err
		}
	}
	if in.Scope == ScopeSubcategory {
		if in.SubcategoryID == nil || *in.SubcategoryID == "" {
			return ErrInvalidSub
		}
		sub, err := queries(db).GetSubcategoryByID(ctx, sqlcdb.GetSubcategoryByIDParams{
			ID: *in.SubcategoryID, OwnerIds: []string{userID},
		})
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidSub
		}
		if err != nil {
			return err
		}
		if err := validateExpenseCategory(ctx, db, userID, sub.CategoryID); err != nil {
			return err
		}
	}
	if in.WalletID != nil && *in.WalletID != "" {
		acc, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: *in.WalletID, OwnerIds: []string{userID}})
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidWallet
		}
		if err != nil {
			return err
		}
		if acc.Status != "active" {
			return ErrWalletArchived
		}
	}
	return nil
}

func spentForBudget(
	ctx context.Context,
	db *sql.DB,
	userID string,
	scope string,
	categoryID, subcategoryID, walletID *string,
	periodStart, periodEndExclusive string,
	currency string,
) (int64, error) {
	accCol := ""
	accVal := ""
	if walletID != nil && *walletID != "" {
		accCol = *walletID
		accVal = *walletID
	}
	catCol := ""
	var catPtr *string
	subCol := ""
	var subPtr *string
	switch scope {
	case ScopeCategory:
		if categoryID != nil && *categoryID != "" {
			catCol = *categoryID
			catPtr = categoryID
		}
	case ScopeSubcategory:
		if subcategoryID != nil && *subcategoryID != "" {
			subCol = *subcategoryID
			subPtr = subcategoryID
		}
	case ScopeAllExpense:
	default:
		return 0, ErrInvalidScope
	}
	n, err := queries(db).BudgetSpent(ctx, sqlcdb.BudgetSpentParams{
		Currency:          money.ProfileOrDefault(currency),
		UserID:            userID,
		Column3:           accCol,
		WalletID:          accVal,
		Column5:           catCol,
		CategoryID:        catPtr,
		Column7:           subCol,
		SubcategoryID:     subPtr,
		TransactionDate:   periodStart,
		TransactionDate_2: periodEndExclusive,
	})
	return int64(n), err
}
