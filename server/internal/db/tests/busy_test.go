package db_test

import (
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/db"
)

func TestOpenRejectsMissingDatabaseURL(t *testing.T) {
	if _, err := db.Open("   "); err == nil {
		t.Fatal("expected error")
	}
}

func TestOpenRejectsUnreachablePostgres(t *testing.T) {
	if _, err := db.Open("postgres://buhgalter:buhgalter@127.0.0.1:1/buhgalter?sslmode=disable"); err == nil {
		t.Fatal("expected unreachable postgres error")
	}
}
