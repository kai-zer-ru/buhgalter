package db_test

import (
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/db"
)

func TestReopenKeepsHandleWhenOpenFails(t *testing.T) {
	mgr := db.OpenTestManager(t)

	if _, err := mgr.DB().Exec(`CREATE TABLE reopen_probe(v TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.DB().Exec(`INSERT INTO reopen_probe VALUES ('keep')`); err != nil {
		t.Fatal(err)
	}
	old := mgr.DB()

	orig := mgr.DatabaseURL()
	mgr.SetDatabaseURL("postgres://buhgalter:wrong@127.0.0.1:1/none?sslmode=disable")
	if err := mgr.Reopen(); err == nil {
		t.Fatal("expected Reopen error for unreachable postgres")
	}
	mgr.SetDatabaseURL(orig)
	if mgr.DB() != old {
		t.Fatal("failed Reopen must keep the previous handle")
	}
	if err := old.Ping(); err != nil {
		t.Fatalf("previous handle should stay live: %v", err)
	}
	var v string
	if err := mgr.DB().QueryRow(`SELECT v FROM reopen_probe`).Scan(&v); err != nil || v != "keep" {
		t.Fatalf("probe row: v=%q err=%v", v, err)
	}
}

func TestReopenReplacesHandleOnSuccess(t *testing.T) {
	mgr := db.OpenTestManager(t)

	if _, err := mgr.DB().Exec(`CREATE TABLE reopen_probe(v TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.DB().Exec(`INSERT INTO reopen_probe VALUES ('ok')`); err != nil {
		t.Fatal(err)
	}
	old := mgr.DB()
	if err := mgr.Reopen(); err != nil {
		t.Fatal(err)
	}
	if mgr.DB() == old {
		t.Fatal("successful Reopen must install a new handle")
	}
	if err := old.Ping(); err == nil {
		t.Fatal("old handle should be closed")
	}
	var v string
	if err := mgr.DB().QueryRow(`SELECT v FROM reopen_probe`).Scan(&v); err != nil || v != "ok" {
		t.Fatalf("probe row after reopen: v=%q err=%v", v, err)
	}
}

func TestOpenRequiresDatabaseURL(t *testing.T) {
	if _, err := db.Open(""); err == nil {
		t.Fatal("expected error for empty database url")
	}
}
