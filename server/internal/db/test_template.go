package db

import (
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestDatabaseURL() string {
	if v := strings.TrimSpace(os.Getenv("BUHGALTER_TEST_DATABASE_URL")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("BUHGALTER_DATABASE_URL")); v != "" {
		return v
	}
	return "postgres://buhgalter:buhgalter@127.0.0.1:5432/buhgalter?sslmode=disable"
}

func OpenTestManager(t *testing.T) *Manager {
	t.Helper()
	schema := "t" + strings.ReplaceAll(uuid.NewString(), "-", "")
	admin, err := sql.Open("pgx", TestDatabaseURL())
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	if _, err := admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
		_ = admin.Close()
		t.Fatalf("create test schema: %v", err)
	}
	_ = admin.Close()

	mgr, err := NewManager(withSearchPath(TestDatabaseURL(), schema))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() {
		_ = mgr.Close()
		admin, err := sql.Open("pgx", TestDatabaseURL())
		if err != nil {
			return
		}
		defer admin.Close()
		_, _ = admin.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`)
	})
	return mgr
}

func withSearchPath(databaseURL, schema string) string {
	u, err := url.Parse(databaseURL)
	if err != nil {
		return databaseURL
	}
	q := u.Query()
	q.Set("options", "-csearch_path="+schema)
	u.RawQuery = q.Encode()
	return u.String()
}
