package backup_test

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/backup"
	"github.com/kai-zer-ru/buhgalter/internal/db"
)

func testBackupService(t *testing.T) *backup.Service {
	t.Helper()
	dir := t.TempDir()
	mgr := db.OpenTestManager(t)
	return &backup.Service{Manager: mgr, BackupDir: filepath.Join(dir, "backups")}
}

func TestCreateAndRestoreDump(t *testing.T) {
	svc := testBackupService(t)
	if _, err := svc.Manager.DB().Exec(`CREATE TABLE restore_probe(v TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Manager.DB().Exec(`INSERT INTO restore_probe VALUES ('orig')`); err != nil {
		t.Fatal(err)
	}

	name, err := svc.Create()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(name) != ".dump" {
		t.Fatalf("backup name %q", name)
	}
	if _, err := svc.Manager.DB().Exec(`INSERT INTO restore_probe VALUES ('after')`); err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(filepath.Join(svc.BackupDir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := svc.Restore(f); err != nil {
		t.Fatal(err)
	}

	var orig string
	if err := svc.Manager.DB().QueryRow(`SELECT v FROM restore_probe WHERE v = 'orig'`).Scan(&orig); err != nil {
		t.Fatalf("orig row: %v", err)
	}
	err = svc.Manager.DB().QueryRow(`SELECT v FROM restore_probe WHERE v = 'after'`).Scan(new(string))
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("after-row want ErrNoRows, got %v", err)
	}
}

func TestRestoreRejectsGarbageDump(t *testing.T) {
	svc := testBackupService(t)
	if _, err := svc.Manager.DB().Exec(`CREATE TABLE restore_probe(v TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Manager.DB().Exec(`INSERT INTO restore_probe VALUES ('keep')`); err != nil {
		t.Fatal(err)
	}

	err := svc.Restore(bytes.NewReader([]byte("this is not a postgres dump")))
	if err == nil {
		t.Fatal("expected restore error for garbage dump")
	}

	var keep string
	if qerr := svc.Manager.DB().QueryRow(`SELECT v FROM restore_probe WHERE v = 'keep'`).Scan(&keep); qerr != nil {
		t.Fatalf("previous db should still open after failed restore: %v (restore err: %v)", qerr, err)
	}
}

func TestListIgnoresSQLiteBackups(t *testing.T) {
	svc := testBackupService(t)
	if err := svc.EnsureDir(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(svc.BackupDir, "buhgalter_20260101_030000.db"), []byte("sqlite"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := svc.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("sqlite backups must not appear in v2 list: %+v", files)
	}
}
