package category_seed_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/category"
	"github.com/kai-zer-ru/buhgalter/internal/category_seed"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

func transfersCategoryIDForTest(t *testing.T, ctx context.Context, sqlDB *sql.DB, userID string) (string, error) {
	t.Helper()
	if err := category_seed.EnsureTransfersCategory(ctx, sqlDB, userID); err != nil {
		return "", err
	}
	var id string
	err := sqlDB.QueryRowContext(ctx,
		`SELECT id FROM categories WHERE user_id = $1 AND name = $2 AND type = 'expense'`,
		userID, category_seed.TransfersCategoryName,
	).Scan(&id)
	return id, err
}

func TestNewUserTransferCategories(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()

	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "u-transfer", "hash", "User", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}

	var transferSystem bool
	var transferIcon string
	err = mgr.DB().QueryRow(`
		SELECT is_system, icon FROM categories
		WHERE user_id = $1 AND name = $2 AND type = 'expense'`,
		userID, category_seed.TransferCategoryName,
	).Scan(&transferSystem, &transferIcon)
	if err != nil {
		t.Fatal(err)
	}
	if !transferSystem || transferIcon != "transfer" {
		t.Fatalf("expected system transfer icon, got is_system=%v icon=%q", transferSystem, transferIcon)
	}

	var perevodySystem bool
	err = mgr.DB().QueryRow(`
		SELECT is_system FROM categories
		WHERE user_id = $1 AND name = $2 AND type = 'expense'`,
		userID, category_seed.TransfersCategoryName,
	).Scan(&perevodySystem)
	if err != nil {
		t.Fatal(err)
	}
	if perevodySystem {
		t.Fatalf("expected user Переводы, got is_system=%v", perevodySystem)
	}
}

func TestMigrateManualExpenseFromLegacyTransfer(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()

	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "u-migrate", "hash", "User", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB := mgr.DB()

	transferID, err := category_seed.TransferCategoryID(ctx, sqlDB, userID)
	if err != nil {
		t.Fatal(err)
	}
	perevodyID, err := transfersCategoryIDForTest(t, ctx, sqlDB, userID)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := sqlDB.ExecContext(ctx,
		`UPDATE categories SET is_system = FALSE, icon = 'default' WHERE id = $1 AND user_id = $2`,
		transferID, userID,
	); err != nil {
		t.Fatal(err)
	}

	walletID := uuid.NewString()
	if _, err := sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Cash', 'cash', 0, 'active', utc_now_text(), utc_now_text())`,
		walletID, userID,
	); err != nil {
		t.Fatal(err)
	}

	txID := uuid.NewString()
	past := time_util.NowUTC().Add(-time.Hour).Format(time.RFC3339)
	if _, err := sqlDB.ExecContext(ctx, `
		INSERT INTO transactions (
			id, user_id, wallet_id, type, kind, amount, category_id,
			transaction_date, affects_balance, created_at, updated_at
		) VALUES ($1, $2, $3, 'expense', 'manual', 5000, $4, $5, TRUE, $6, $7)`,
		txID, userID, walletID, transferID, past, past, past,
	); err != nil {
		t.Fatal(err)
	}

	if err := category_seed.EnsureTransferCategory(ctx, sqlDB, userID); err != nil {
		t.Fatal(err)
	}
	if err := category_seed.EnsureSystemCategories(ctx, sqlDB, userID); err != nil {
		t.Fatal(err)
	}

	var catID string
	var isSystem bool
	err = sqlDB.QueryRow(`SELECT category_id FROM transactions WHERE id = $1`, txID).Scan(&catID)
	if err != nil {
		t.Fatal(err)
	}
	if catID != perevodyID {
		t.Fatalf("expected tx in Переводы %q, got %q", perevodyID, catID)
	}
	err = sqlDB.QueryRow(`
		SELECT is_system FROM categories WHERE id = $1`, transferID,
	).Scan(&isSystem)
	if err != nil {
		t.Fatal(err)
	}
	if !isSystem {
		t.Fatalf("expected Перевод system, got %v", isSystem)
	}
}

func TestMigrateTransferSubcategories(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()

	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "u-subs", "hash", "User", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB := mgr.DB()

	transferID, err := category_seed.TransferCategoryID(ctx, sqlDB, userID)
	if err != nil {
		t.Fatal(err)
	}
	perevodyID, err := transfersCategoryIDForTest(t, ctx, sqlDB, userID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx,
		`UPDATE categories SET is_system = FALSE WHERE id = $1 AND user_id = $2`,
		transferID, userID,
	); err != nil {
		t.Fatal(err)
	}

	sub, err := category.CreateSubcategory(ctx, sqlDB, userID, transferID, "Родственники", "default")
	if err != nil {
		t.Fatal(err)
	}

	walletID := uuid.NewString()
	if _, err := sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Cash', 'cash', 0, 'active', utc_now_text(), utc_now_text())`,
		walletID, userID,
	); err != nil {
		t.Fatal(err)
	}

	txID := uuid.NewString()
	past := time_util.NowUTC().Add(-time.Hour).Format(time.RFC3339)
	subID := sub.ID
	if _, err := sqlDB.ExecContext(ctx, `
		INSERT INTO transactions (
			id, user_id, wallet_id, type, kind, amount, category_id, subcategory_id,
			transaction_date, affects_balance, created_at, updated_at
		) VALUES ($1, $2, $3, 'expense', 'manual', 5000, $4, $5, $6, TRUE, $7, $8)`,
		txID, userID, walletID, transferID, subID, past, past, past,
	); err != nil {
		t.Fatal(err)
	}

	if err := category_seed.EnsureTransferCategory(ctx, sqlDB, userID); err != nil {
		t.Fatal(err)
	}

	var subCatID string
	err = sqlDB.QueryRow(`SELECT category_id FROM subcategories WHERE id = $1`, subID).Scan(&subCatID)
	if err != nil {
		t.Fatal(err)
	}
	if subCatID != perevodyID {
		t.Fatalf("expected subcategory under Переводы, got %q", subCatID)
	}

	var txCat, txSub sql.NullString
	err = sqlDB.QueryRow(`SELECT category_id, subcategory_id FROM transactions WHERE id = $1`, txID).
		Scan(&txCat, &txSub)
	if err != nil {
		t.Fatal(err)
	}
	if txCat.String != perevodyID || txSub.String != subID {
		t.Fatalf("expected tx in Переводы with sub %q, got cat=%q sub=%q", subID, txCat.String, txSub.String)
	}

	var subsUnderTransfer int
	_ = sqlDB.QueryRow(`SELECT COUNT(*) FROM subcategories WHERE category_id = $1`, transferID).Scan(&subsUnderTransfer)
	if subsUnderTransfer != 0 {
		t.Fatalf("expected no subcategories under Перевод, got %d", subsUnderTransfer)
	}
}

func TestMigrateSubcategoryNameCollisionMerge(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()

	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "u-merge", "hash", "User", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB := mgr.DB()

	transferID, _ := category_seed.TransferCategoryID(ctx, sqlDB, userID)
	perevodyID, _ := transfersCategoryIDForTest(t, ctx, sqlDB, userID)
	_, _ = sqlDB.ExecContext(ctx, `UPDATE categories SET is_system = FALSE WHERE id = $1`, transferID)

	existing, err := category.CreateSubcategory(ctx, sqlDB, userID, perevodyID, "Друзья", "default")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := category.CreateSubcategory(ctx, sqlDB, userID, transferID, "Друзья", "default")
	if err != nil {
		t.Fatal(err)
	}

	walletID := uuid.NewString()
	_, _ = sqlDB.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, status, created_at, updated_at)
		VALUES ($1, $2, 'Cash', 'cash', 0, 'active', utc_now_text(), utc_now_text())`,
		walletID, userID,
	)
	txID := uuid.NewString()
	past := time_util.NowUTC().Add(-time.Hour).Format(time.RFC3339)
	_, _ = sqlDB.ExecContext(ctx, `
		INSERT INTO transactions (
			id, user_id, wallet_id, type, kind, amount, category_id, subcategory_id,
			transaction_date, affects_balance, created_at, updated_at
		) VALUES ($1, $2, $3, 'expense', 'manual', 1000, $4, $5, $6, TRUE, $7, $8)`,
		txID, userID, walletID, transferID, legacy.ID, past, past, past,
	)

	if err := category_seed.EnsureTransferCategory(ctx, sqlDB, userID); err != nil {
		t.Fatal(err)
	}

	var txSub string
	if err := sqlDB.QueryRow(`SELECT subcategory_id FROM transactions WHERE id = $1`, txID).Scan(&txSub); err != nil {
		t.Fatal(err)
	}
	if txSub != existing.ID {
		t.Fatalf("expected merged sub %q, got %q", existing.ID, txSub)
	}

	var legacyExists int
	_ = sqlDB.QueryRow(`SELECT COUNT(*) FROM subcategories WHERE id = $1`, legacy.ID).Scan(&legacyExists)
	if legacyExists != 0 {
		t.Fatal("expected legacy subcategory deleted after merge")
	}
}
