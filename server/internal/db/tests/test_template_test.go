package db_test

import (
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/db"
)

func TestOpenTestManagerUsesIsolatedSchema(t *testing.T) {
	a := db.OpenTestManager(t)
	b := db.OpenTestManager(t)

	if _, err := a.DB().Exec(`INSERT INTO users (id, login, password_hash) VALUES ('u1', 'schema-a', 'x')`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := b.DB().QueryRow(`SELECT COUNT(*) FROM users WHERE login = 'schema-a'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("schemas must be isolated")
	}
}
