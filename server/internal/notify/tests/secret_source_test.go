package notify_test

import (
	"context"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/notify"
)

func TestSecretKeyConfiguredFromDB(t *testing.T) {
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })

	ctx := context.Background()
	sqlDB := mgr.DB()
	if notify.SecretKeyConfigured(ctx, sqlDB) {
		t.Fatal("expected false before key is set")
	}

	secret := "12345678901234567890123456789012"
	if _, err := sqlDB.ExecContext(ctx, `UPDATE system_settings SET notification_secret_key = $1 WHERE id = 1`, secret); err != nil {
		t.Fatal(err)
	}
	if !notify.SecretKeyConfigured(ctx, sqlDB) {
		t.Fatal("expected true after key is set")
	}
}

func TestResolveSecretKeyIgnoresEnv(t *testing.T) {
	t.Setenv("BUHGALTER_SECRET_KEY", "12345678901234567890123456789012")

	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })

	ctx := context.Background()
	sqlDB := mgr.DB()

	secret, err := notify.ResolveSecretKey(ctx, sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if secret != "" {
		t.Fatalf("expected empty DB key, got %q", secret)
	}
	if notify.SecretKeyConfigured(ctx, sqlDB) {
		t.Fatal("env key must not enable encryption without DB key")
	}
}
