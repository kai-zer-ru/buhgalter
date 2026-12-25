package setup_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/setup"
)

func TestInstanceMarker(t *testing.T) {
	dir := t.TempDir()

	if setup.IsConfigured(dir) {
		t.Fatal("expected not configured")
	}

	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })

	if err := setup.SyncMarkerFromDB(dir, mgr.DB()); err != nil {
		t.Fatal(err)
	}
	if setup.IsConfigured(dir) {
		t.Fatal("marker should not exist before setup")
	}

	if err := setup.MarkConfigured(dir); err != nil {
		t.Fatal(err)
	}
	if !setup.IsConfigured(dir) {
		t.Fatal("expected configured after marker write")
	}

	if err := setup.SyncMarkerFromDB(dir, mgr.DB()); err != nil {
		t.Fatal(err)
	}
	if !setup.IsConfigured(dir) {
		t.Fatal("sync must not remove marker")
	}
}

func TestV1ConfiguredMarkerIgnored(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".configured"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if setup.IsConfigured(dir) {
		t.Fatal("v1 marker must not count as v2 configured")
	}

	if err := setup.MarkConfigured(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".configured.v2")); err != nil {
		t.Fatal("expected .configured.v2")
	}
	if !setup.IsConfigured(dir) {
		t.Fatal("expected configured after v2 marker write")
	}
}
