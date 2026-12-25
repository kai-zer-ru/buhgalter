package legacy_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/legacy"
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

func TestFindOldDB(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "buhgalter.db")
	writeMinimalV1(t, path)
	got := legacy.FindOldDB(dir, "", "")
	if len(got) != 1 || got[0].Filename != "buhgalter.db" {
		t.Fatalf("old_db = %+v", got)
	}
}

func TestImportSQLiteFileRenamesGlossary(t *testing.T) {
	src := filepath.Join(t.TempDir(), "v1.db")
	writeMinimalV1(t, src)

	mgr := db.OpenTestManager(t)
	if err := legacy.ImportSQLiteFile(t.Context(), mgr.DB(), src); err != nil {
		t.Fatal(err)
	}

	var kind, login string
	if err := mgr.DB().QueryRow(`SELECT kind, login FROM users WHERE id = 'prin'`).Scan(&kind, &login); err != nil {
		t.Fatal(err)
	}
	if kind != "family" || login != "family:fam1" {
		t.Fatalf("principal kind=%q login=%q", kind, login)
	}

	var wallets, shops, family int
	if err := mgr.DB().QueryRow(`SELECT COUNT(*) FROM wallets`).Scan(&wallets); err != nil {
		t.Fatal(err)
	}
	if err := mgr.DB().QueryRow(`SELECT COUNT(*) FROM shops`).Scan(&shops); err != nil {
		t.Fatal(err)
	}
	if err := mgr.DB().QueryRow(`SELECT COUNT(*) FROM family`).Scan(&family); err != nil {
		t.Fatal(err)
	}
	if wallets != 1 || shops != 1 || family != 1 {
		t.Fatalf("wallets=%d shops=%d family=%d", wallets, shops, family)
	}

	var feature string
	if err := mgr.DB().QueryRow(`SELECT key FROM features WHERE key = 'family'`).Scan(&feature); err != nil {
		t.Fatal(err)
	}
	if err := mgr.DB().QueryRow(`SELECT key FROM features WHERE key = 'shops_tags'`).Scan(&feature); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(src); err != nil {
		t.Fatal("source sqlite must stay on disk")
	}
}

func writeMinimalV1(t *testing.T, path string) {
	t.Helper()
	sqlDB, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()

	goose.SetBaseFS(legacy.V1MigrationsFS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(sqlDB, "v1_migrations"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(db.MigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}

	stmts := []string{
		`UPDATE system_settings SET is_configured = 1 WHERE id = 1`,
		`INSERT INTO users (id, login, password_hash, display_name, is_admin, kind, created_at, updated_at)
		 VALUES ('u1', 'admin', 'hash', 'Admin', 1, 'person', '2026-01-01 00:00:00', '2026-01-01 00:00:00'),
		        ('prin', 'household:fam1', 'hash', 'Family', 0, 'household', '2026-01-01 00:00:00', '2026-01-01 00:00:00')`,
		`INSERT INTO households (id, name, kind, owner_user_id, principal_user_id, created_at, updated_at)
		 VALUES ('fam1', 'Home', 'family', 'u1', 'prin', '2026-01-01 00:00:00', '2026-01-01 00:00:00')`,
		`INSERT INTO accounts (id, user_id, name, type, created_at, updated_at) VALUES ('w1', 'u1', 'Cash', 'cash', '2026-01-01 00:00:00', '2026-01-01 00:00:00')`,
		`INSERT INTO merchants (id, user_id, name, created_at) VALUES ('s1', 'u1', 'Shop', '2026-01-01 00:00:00')`,
	}
	for _, stmt := range stmts {
		if _, err := sqlDB.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
}
