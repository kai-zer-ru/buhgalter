package db_test

import (
	"database/sql"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/db"
)

func TestInitSchemaHasWalletCreditCardColumns(t *testing.T) {
	mgr := db.OpenTestManager(t)
	assertColumn(t, mgr.DB(), "wallets", "credit_limit")
	assertColumn(t, mgr.DB(), "wallets", "payment_wallet_id")
	var n int
	if err := mgr.DB().QueryRow(`
		SELECT COUNT(*) FROM information_schema.check_constraints cc
		JOIN information_schema.constraint_column_usage ccu
		  ON cc.constraint_name = ccu.constraint_name
		WHERE ccu.table_schema = current_schema()
		  AND ccu.table_name = 'wallets'
		  AND cc.check_clause ILIKE '%credit_card%'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("wallets type check is missing credit_card")
	}
	if err := mgr.DB().QueryRow(`
		SELECT COUNT(*) FROM information_schema.check_constraints cc
		JOIN information_schema.constraint_column_usage ccu
		  ON cc.constraint_name = ccu.constraint_name
		WHERE ccu.table_schema = current_schema()
		  AND ccu.table_name = 'wallets'
		  AND cc.check_clause ILIKE '%deposit%'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("wallets type check is missing deposit")
	}
}

func TestInitSchemaVersionAndReceiptColumns(t *testing.T) {
	mgr := db.OpenTestManager(t)
	assertMigrationChain(t, mgr.DB())
}

func TestBudgetUniqueIncludesCurrency(t *testing.T) {
	mgr := db.OpenTestManager(t)
	sqlDB := mgr.DB()

	if _, err := sqlDB.Exec(`
		INSERT INTO users (id, login, password_hash, currency) VALUES ('u', 'u', 'x', 'RUB');
		INSERT INTO budgets (id, user_id, name, scope, amount, month, currency, is_active) VALUES
			('b-rub', 'u', 'All RUB', 'all_expense', 1000, '2026-01', 'RUB', TRUE),
			('b-usd', 'u', 'All USD', 'all_expense', 1000, '2026-01', 'USD', TRUE);
	`); err != nil {
		t.Fatalf("two currencies should coexist: %v", err)
	}
	_, err := sqlDB.Exec(`
		INSERT INTO budgets (id, user_id, name, scope, amount, month, currency, is_active)
		VALUES ('b-usd-2', 'u', 'Dup', 'all_expense', 1, '2026-01', 'USD', TRUE)`)
	if err == nil {
		t.Fatal("expected unique conflict on same currency")
	}
}

func TestRejectLegacyWalletsTable(t *testing.T) {
	mgr := db.OpenTestManager(t)
	if _, err := mgr.DB().Exec(`CREATE TABLE accounts (id TEXT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Reopen(); err == nil {
		t.Fatal("expected reopen to reject v1 accounts table")
	}
}

func TestUserDataEmptyIgnoresServiceRows(t *testing.T) {
	mgr := db.OpenTestManager(t)
	empty, err := db.UserDataEmpty(t.Context(), mgr.DB())
	if err != nil {
		t.Fatal(err)
	}
	if !empty {
		t.Fatal("fresh schema should have no user records")
	}
}

func assertMigrationChain(t *testing.T, sqlDB *sql.DB) {
	t.Helper()
	var version int
	if err := sqlDB.QueryRow(`SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied = TRUE`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 4 {
		t.Fatalf("goose version %d, want 4", version)
	}
	for _, table := range []string{
		"wallets",
		"shops",
		"shop_aliases",
		"family",
		"family_members",
		"family_invites",
		"features",
		"import_keys",
		"budget_alerts",
		"stores",
		"receipt_imports",
		"receipt_fiscal_previews",
		"receipt_import_item_categories",
		"deposits",
		"deposit_rate_history",
		"deposit_interest_accruals",
	} {
		var n int
		if err := sqlDB.QueryRow(`
			SELECT COUNT(*) FROM information_schema.tables
			WHERE table_schema = current_schema() AND table_name = $1`, table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("table %s count %d", table, n)
		}
	}
	assertColumn(t, sqlDB, "system_settings", "receipt_api_token_encrypted")
	assertColumn(t, sqlDB, "receipt_imports", "check_url")
	var dbPath int
	if err := sqlDB.QueryRow(`
		SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'system_settings' AND column_name = 'db_path'`).Scan(&dbPath); err != nil {
		t.Fatal(err)
	}
	if dbPath != 0 {
		t.Fatal("system_settings.db_path must not exist in v2")
	}
	var feature string
	if err := sqlDB.QueryRow(`SELECT key FROM features WHERE key = 'shops_tags'`).Scan(&feature); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.QueryRow(`SELECT key FROM features WHERE key = 'savings_goals'`).Scan(&feature); err != nil {
		t.Fatal(err)
	}
}

func assertColumn(t *testing.T, sqlDB *sql.DB, table, column string) {
	t.Helper()
	var n int
	if err := sqlDB.QueryRow(`
		SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2`, table, column).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("%s.%s count %d", table, column, n)
	}
}
