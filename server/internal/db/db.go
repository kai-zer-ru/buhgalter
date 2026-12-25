package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/kai-zer-ru/buhgalter/internal/category_seed"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var MigrationsFS embed.FS

func Open(databaseURL string) (*sql.DB, error) {
	databaseURL = strings.TrimSpace(databaseURL)
	if databaseURL == "" {
		return nil, fmt.Errorf("BUHGALTER_DATABASE_URL is required")
	}

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("postgres unavailable: %w", err)
	}

	if err := rejectLegacySchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}

	if err := Migrate(db); err != nil {
		_ = db.Close()
		return nil, err
	}

	if err := category_seed.BackfillSystemCategories(context.Background(), db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("backfill system categories: %w", err)
	}

	if err := runOpenHooks(context.Background(), db); err != nil {
		_ = db.Close()
		return nil, err
	}

	return db, nil
}

func Migrate(db *sql.DB) error {
	goose.SetBaseFS(MigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	if err := goose.Up(db, "migrations"); err != nil {
		return fmt.Errorf("migrate postgres: %w", err)
	}
	return nil
}

func rejectLegacySchema(db *sql.DB) error {
	var n int
	err := db.QueryRow(`
		SELECT COUNT(*) FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_name = 'accounts'`).Scan(&n)
	if err != nil {
		return fmt.Errorf("inspect schema: %w", err)
	}
	if n > 0 {
		return fmt.Errorf("database has v1 table accounts; v2 requires wallets")
	}
	return nil
}

func IsConfigured(db *sql.DB) (bool, error) {
	return sqlcdb.New(db).GetIsConfigured(context.Background())
}

// UserDataEmpty reports whether the instance has no user records yet.
// Service rows (settings, features, banks) do not count.
func UserDataEmpty(ctx context.Context, db *sql.DB) (bool, error) {
	var users, wallets, txs, family int
	err := db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM users),
			(SELECT COUNT(*) FROM wallets),
			(SELECT COUNT(*) FROM transactions),
			(SELECT COUNT(*) FROM family)`).Scan(&users, &wallets, &txs, &family)
	if err != nil {
		return false, err
	}
	return users == 0 && wallets == 0 && txs == 0 && family == 0, nil
}
