package category_seed_test

import (
	"context"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/category_seed"
	"github.com/kai-zer-ru/buhgalter/internal/db"
)

func TestSeedDefaults(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()

	ctx := context.Background()
	userID, err := auth.CreateUser(ctx, mgr.DB(), "u1", "hash", "User", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}

	var count int
	err = mgr.DB().QueryRow(`SELECT COUNT(*) FROM categories WHERE user_id = $1`, userID).Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	if count != category_seed.DefaultCount {
		t.Fatalf("expected %d categories, got %d", category_seed.DefaultCount, count)
	}

	var expense, income int
	_ = mgr.DB().QueryRow(`SELECT COUNT(*) FROM categories WHERE user_id = $1 AND type = 'expense'`, userID).Scan(&expense)
	_ = mgr.DB().QueryRow(`SELECT COUNT(*) FROM categories WHERE user_id = $1 AND type = 'income'`, userID).Scan(&income)
	if expense != 11 || income != 5 {
		t.Fatalf("expected 11 expense and 5 income, got %d/%d", expense, income)
	}

	var systemCount int
	_ = mgr.DB().QueryRow(`SELECT COUNT(*) FROM categories WHERE user_id = $1 AND is_system = TRUE`, userID).Scan(&systemCount)
	if systemCount != 8 {
		t.Fatalf("expected 8 system categories, got %d", systemCount)
	}
}
