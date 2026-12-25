package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/store"
)

func TestList_doesNotCopyMerchants(t *testing.T) {
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })
	ctx := context.Background()
	sqlDB := mgr.DB()

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, sqlDB, "storeuser", hash, "Store User", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO shops (id, user_id, name, icon, created_at) VALUES
		($1, $2, 'Пятёрочка', 'default', $3),
		($4, $5, 'Лента', 'default', $6)`,
		uuid.NewString(), userID, now, uuid.NewString(), userID, now)
	if err != nil {
		t.Fatal(err)
	}

	stores, err := store.ListByScope(ctx, sqlDB, auth.Scope{UserID: userID}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(stores) != 0 {
		t.Fatalf("GET /stores copied shops: %+v", stores)
	}
}
