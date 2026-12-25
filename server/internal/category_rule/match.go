package category_rule

import (
	"context"
	"database/sql"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
)

func SuggestDefaultWallet(ctx context.Context, db *sql.DB, userID, categoryID string, subcategoryID *string) (*string, error) {
	rows, err := queries(db).ListCategoryRulesByUserAndKind(ctx, sqlcdb.ListCategoryRulesByUserAndKindParams{
		OwnerIds: []string{userID},
		Kind:     KindCategoryWallet,
	})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.CategoryID != categoryID {
			continue
		}
		if row.SubcategoryID != nil {
			if subcategoryID == nil || *row.SubcategoryID != *subcategoryID {
				continue
			}
		}
		if row.DefaultWalletID != nil && *row.DefaultWalletID != "" {
			id := *row.DefaultWalletID
			return &id, nil
		}
	}
	return nil, nil
}
