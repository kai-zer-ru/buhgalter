package auth_test

import (
	"context"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
)

func TestPasswordResetRequestFlow(t *testing.T) {
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })

	sqlDB := mgr.DB()
	ctx := context.Background()

	if err := auth.RequestPasswordReset(ctx, sqlDB, "nobody"); err != nil {
		t.Fatal(err)
	}
	pending, err := auth.ListPendingPasswordResetRequests(ctx, sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("unknown login should not create request, got %d", len(pending))
	}

	hash, err := auth.HashPassword("userpass1")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := auth.CreateUser(ctx, sqlDB, "alice", hash, "Alice", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}

	if err := auth.RequestPasswordReset(ctx, sqlDB, "alice"); err != nil {
		t.Fatal(err)
	}
	pending, err = auth.ListPendingPasswordResetRequests(ctx, sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].UserID != userID {
		t.Fatalf("pending %+v", pending)
	}

	if err := auth.DismissPasswordResetRequest(ctx, sqlDB, pending[0].ID); err != nil {
		t.Fatal(err)
	}
	pending, err = auth.ListPendingPasswordResetRequests(ctx, sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatal("expected dismissed request hidden")
	}

	if err := auth.RequestPasswordReset(ctx, sqlDB, "alice"); err != nil {
		t.Fatal(err)
	}
	newHash, err := auth.HashPassword("newpass12")
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.SetUserPassword(ctx, sqlDB, userID, newHash); err != nil {
		t.Fatal(err)
	}
	if err := auth.DismissPasswordResetRequestsForUser(ctx, sqlDB, userID); err != nil {
		t.Fatal(err)
	}
	pending, err = auth.ListPendingPasswordResetRequests(ctx, sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatal("reset password should dismiss pending request")
	}
}
