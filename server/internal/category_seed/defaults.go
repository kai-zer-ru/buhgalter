package category_seed

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
)

const DebtCategoryName = "Долги"
const CreditCategoryName = "Кредиты"
const CommissionCategoryName = "Комиссия"
const SubscriptionsCategoryName = "Подписки"
const InterestCategoryName = "Проценты"

type defaultCategory struct {
	Type      string
	Name      string
	Icon      string
	Sort      int
	IsPrimary bool
	IsSystem  bool
}

const DefaultCount = 16

var defaultCategories = []defaultCategory{
	{Type: "expense", Name: "Транспорт", Icon: "transport", Sort: 1, IsPrimary: true},
	{Type: "expense", Name: "Магазины", Icon: "food", Sort: 2},
	{Type: "expense", Name: "Связь", Icon: "phone", Sort: 3},
	{Type: "expense", Name: "Здоровье", Icon: "health", Sort: 4},
	{Type: "expense", Name: "Разное", Icon: "default", Sort: 5},
	{Type: "expense", Name: TransfersCategoryName, Icon: "default", Sort: 6},
	{Type: "income", Name: "Зарплата", Icon: "salary", Sort: 1, IsPrimary: true},
	{Type: "income", Name: "Прочие доходы", Icon: "default", Sort: 2},
}

var systemCategories = []defaultCategory{
	{Type: "expense", Name: TransferCategoryName, Icon: "transfer", Sort: 9995, IsSystem: true},
	{Type: "expense", Name: CommissionCategoryName, Icon: "percent", Sort: 9996, IsSystem: true},
	// «Подписки» — отдельно в EnsureSubscriptionsCategory (не захватываем пользовательскую с тем же именем).
	{Type: "expense", Name: CreditCategoryName, Icon: "loan", Sort: 9998, IsSystem: true},
	{Type: "income", Name: CreditCategoryName, Icon: "loan", Sort: 9998, IsSystem: true},
	{Type: "income", Name: InterestCategoryName, Icon: "percent", Sort: 9997, IsSystem: true},
	{Type: "expense", Name: DebtCategoryName, Icon: "loan", Sort: 9999, IsSystem: true},
	{Type: "income", Name: DebtCategoryName, Icon: "loan", Sort: 9999, IsSystem: true},
}

func SeedDefaults(ctx context.Context, db sqlcdb.DBTX, userID string) error {
	q := sqlcdb.New(db)
	now := time.Now().UTC().Format(time.RFC3339)
	for _, c := range defaultCategories {
		if err := insertCategory(ctx, q, userID, c, now); err != nil {
			return fmt.Errorf("seed category %q: %w", c.Name, err)
		}
	}
	if err := EnsureSystemCategories(ctx, db, userID); err != nil {
		return err
	}
	return EnsureSubscriptionsCategory(ctx, db, userID)
}

func EnsureInterestCategory(ctx context.Context, db sqlcdb.DBTX, userID string) error {
	return EnsureSystemCategories(ctx, db, userID)
}

func EnsureSystemCategories(ctx context.Context, db sqlcdb.DBTX, userID string) error {
	q := sqlcdb.New(db)
	now := time.Now().UTC().Format(time.RFC3339)
	for _, c := range systemCategories {
		row, err := q.GetCategoryByNameAndType(ctx, sqlcdb.GetCategoryByNameAndTypeParams{
			UserID: userID, Name: c.Name, Type: c.Type,
		})
		if err == nil {
			if !row.IsSystem {
				if err := q.SetCategorySystem(ctx, sqlcdb.SetCategorySystemParams{
					IsSystem: true, ID: row.ID, UserID: userID,
				}); err != nil {
					return err
				}
			}
			if row.Icon != c.Icon {
				if err := q.UpdateSystemCategoryIcon(ctx, sqlcdb.UpdateSystemCategoryIconParams{
					Icon: c.Icon, ID: row.ID, UserID: userID,
				}); err != nil {
					return err
				}
			}
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := insertCategory(ctx, q, userID, c, now); err != nil {
			return fmt.Errorf("seed system category %q: %w", c.Name, err)
		}
	}
	return nil
}

func BackfillSystemCategories(ctx context.Context, db *sql.DB) error {
	userIDs, err := sqlcdb.New(db).ListUserIDs(ctx)
	if err != nil {
		return err
	}
	for _, userID := range userIDs {
		if err := EnsureTransfersCategory(ctx, db, userID); err != nil {
			return err
		}
		if err := EnsureTransferCategory(ctx, db, userID); err != nil {
			return err
		}
		if err := EnsureSystemCategories(ctx, db, userID); err != nil {
			return err
		}
		if err := EnsureSubscriptionsCategory(ctx, db, userID); err != nil {
			return err
		}
	}
	return nil
}

func DebtCategoryID(ctx context.Context, db sqlcdb.DBTX, userID, catType string) (string, error) {
	if err := EnsureSystemCategories(ctx, db, userID); err != nil {
		return "", err
	}
	row, err := sqlcdb.New(db).GetCategoryByNameAndType(ctx, sqlcdb.GetCategoryByNameAndTypeParams{
		UserID: userID, Name: DebtCategoryName, Type: catType,
	})
	if err != nil {
		return "", err
	}
	return row.ID, nil
}

func CommissionCategoryID(ctx context.Context, db sqlcdb.DBTX, userID string) (string, error) {
	if err := EnsureSystemCategories(ctx, db, userID); err != nil {
		return "", err
	}
	row, err := sqlcdb.New(db).GetCategoryByNameAndType(ctx, sqlcdb.GetCategoryByNameAndTypeParams{
		UserID: userID, Name: CommissionCategoryName, Type: "expense",
	})
	if err != nil {
		return "", err
	}
	return row.ID, nil
}

func CreditCategoryID(ctx context.Context, db sqlcdb.DBTX, userID string) (string, error) {
	if err := EnsureSystemCategories(ctx, db, userID); err != nil {
		return "", err
	}
	row, err := sqlcdb.New(db).GetCategoryByNameAndType(ctx, sqlcdb.GetCategoryByNameAndTypeParams{
		UserID: userID, Name: CreditCategoryName, Type: "expense",
	})
	if err != nil {
		return "", err
	}
	return row.ID, nil
}

func CreditIncomeCategoryID(ctx context.Context, db sqlcdb.DBTX, userID string) (string, error) {
	if err := EnsureSystemCategories(ctx, db, userID); err != nil {
		return "", err
	}
	row, err := sqlcdb.New(db).GetCategoryByNameAndType(ctx, sqlcdb.GetCategoryByNameAndTypeParams{
		UserID: userID, Name: CreditCategoryName, Type: "income",
	})
	if err != nil {
		return "", err
	}
	return row.ID, nil
}

func SubscriptionsCategoryID(ctx context.Context, db sqlcdb.DBTX, userID string) (string, error) {
	if err := EnsureSubscriptionsCategory(ctx, db, userID); err != nil {
		return "", err
	}
	row, err := sqlcdb.New(db).GetCategoryByNameAndType(ctx, sqlcdb.GetCategoryByNameAndTypeParams{
		UserID: userID, Name: SubscriptionsCategoryName, Type: "expense",
	})
	if err != nil {
		return "", err
	}
	return row.ID, nil
}

func insertCategory(ctx context.Context, q *sqlcdb.Queries, userID string, c defaultCategory, now string) error {
	return q.InsertCategory(ctx, sqlcdb.InsertCategoryParams{
		ID:        uuid.NewString(),
		UserID:    userID,
		Name:      c.Name,
		Type:      c.Type,
		Icon:      c.Icon,
		SortOrder: int64(c.Sort),
		IsPrimary: c.IsPrimary,
		IsSystem:  c.IsSystem,
		CreatedAt: now,
	})
}
