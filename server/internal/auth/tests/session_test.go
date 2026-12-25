package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
)

func TestSessionIdleExpiry(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	sqlDB := mgr.DB()

	userID, err := auth.CreateUser(context.Background(), sqlDB, "testuser", "hash", "Test", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}

	token, err := auth.CreateSession(context.Background(), sqlDB, userID, "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := auth.LookupSession(context.Background(), sqlDB, token); err != nil {
		t.Fatalf("expected valid session: %v", err)
	}

	hash := auth.HashToken(token)
	_, err = sqlDB.Exec(`
		UPDATE sessions
		SET last_activity = (utc_now_text()::timestamp + interval '-11 days')::text,
		    expires_at = (utc_now_text()::timestamp + interval '-1 day')::text
		WHERE token_hash = $1`, hash)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := auth.LookupSession(context.Background(), sqlDB, token); err == nil {
		t.Fatal("expected expired session")
	}
}

func TestVerifyTokenSessionAndAPI(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	sqlDB := mgr.DB()
	ctx := context.Background()

	userID, err := auth.CreateUser(ctx, sqlDB, "apiuser", "hash", "API", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}

	sessionToken, err := auth.CreateSession(ctx, sqlDB, userID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !auth.VerifyToken(ctx, sqlDB, sessionToken) {
		t.Fatal("session token should be valid")
	}

	raw := "bhg_testtoken123456789"
	hash := auth.HashToken(raw)
	_, err = sqlDB.Exec(`
		INSERT INTO api_tokens (id, user_id, name, token_hash, token_prefix)
		VALUES ('tok1', $1, 'test', $2, 'bhg_test')`, userID, hash)
	if err != nil {
		t.Fatal(err)
	}
	if !auth.VerifyToken(ctx, sqlDB, raw) {
		t.Fatal("api token should be valid")
	}

	_, err = sqlDB.Exec(`DELETE FROM api_tokens WHERE id = 'tok1'`)
	if err != nil {
		t.Fatal(err)
	}
	if auth.VerifyToken(ctx, sqlDB, raw) {
		t.Fatal("revoked api token should be invalid")
	}
}

func TestAPITokenExpiredRejected(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	sqlDB := mgr.DB()
	ctx := context.Background()

	userID, err := auth.CreateUser(ctx, sqlDB, "expuser", "hash", "Exp", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}

	raw := "bhg_expiredtoken123456"
	hash := auth.HashToken(raw)
	expired := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	_, err = sqlDB.Exec(`
		INSERT INTO api_tokens (id, user_id, name, token_hash, token_prefix, expires_at)
		VALUES ('tok-exp', $1, 'expired', $2, 'bhg_expi', $3)`, userID, hash, expired)
	if err != nil {
		t.Fatal(err)
	}
	if auth.VerifyToken(ctx, sqlDB, raw) {
		t.Fatal("expired api token should be invalid")
	}
	if _, err := auth.LookupAPIToken(ctx, sqlDB, raw); err == nil {
		t.Fatal("LookupAPIToken should reject expired token")
	}
}

func TestAPITokenExpired(t *testing.T) {
	future := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	past := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	empty := ""
	space := "  "
	tests := []struct {
		name string
		in   *string
		want bool
	}{
		{"nil never expires", nil, false},
		{"empty never expires", &empty, false},
		{"whitespace never expires", &space, false},
		{"future", &future, false},
		{"past", &past, true},
		{"garbage", ptr("not-a-date"), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := auth.ApiTokenExpired(tc.in); got != tc.want {
				t.Fatalf("apiTokenExpired = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAPITokenMalformedExpiresAtRejected(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	sqlDB := mgr.DB()
	ctx := context.Background()

	userID, err := auth.CreateUser(ctx, sqlDB, "badexp", "hash", "Bad", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	raw := "bhg_malformedexp123456"
	hash := auth.HashToken(raw)
	_, err = sqlDB.Exec(`
		INSERT INTO api_tokens (id, user_id, name, token_hash, token_prefix, expires_at)
		VALUES ('tok-bad', $1, 'bad', $2, 'bhg_malfo', 'not-a-date')`, userID, hash)
	if err != nil {
		t.Fatal(err)
	}
	if !auth.ApiTokenExpired(ptr("not-a-date")) {
		t.Fatal("malformed expires_at should be treated as expired")
	}
	if auth.VerifyToken(ctx, sqlDB, raw) {
		t.Fatal("token with malformed expires_at should be invalid")
	}
	if _, err := auth.LookupAPIToken(ctx, sqlDB, raw); err == nil {
		t.Fatal("LookupAPIToken should reject malformed expires_at")
	}
}

func ptr(s string) *string { return &s }

func TestSessionRefreshExtendsExpiry(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	sqlDB := mgr.DB()

	userID, _ := auth.CreateUser(context.Background(), sqlDB, "refresh", "hash", "R", false, auth.UserStatusActive)
	token, _ := auth.CreateSession(context.Background(), sqlDB, userID, "", "")

	s1, err := auth.LookupSession(context.Background(), sqlDB, token)
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(10 * time.Millisecond)
	s2, err := auth.LookupSession(context.Background(), sqlDB, token)
	if err != nil {
		t.Fatal(err)
	}
	if s2.LastActivity.Before(s1.LastActivity) {
		t.Fatal("expected last_activity to be updated")
	}
	_ = sqlDB
}

func TestDeleteAPITokensByUserID(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	sqlDB := mgr.DB()
	ctx := context.Background()

	userID, err := auth.CreateUser(ctx, sqlDB, "tokuser", "hash", "Tok", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	raw := "bhg_banrevoke123456789"
	hash := auth.HashToken(raw)
	_, err = sqlDB.Exec(`
		INSERT INTO api_tokens (id, user_id, name, token_hash, token_prefix)
		VALUES ('tok-ban', $1, 'test', $2, 'bhg_banr')`, userID, hash)
	if err != nil {
		t.Fatal(err)
	}
	if !auth.VerifyToken(ctx, sqlDB, raw) {
		t.Fatal("api token should be valid")
	}
	otherID, err := auth.CreateUser(ctx, sqlDB, "othertok", "hash", "Other", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	otherRaw := "bhg_keepother123456789"
	otherHash := auth.HashToken(otherRaw)
	_, err = sqlDB.Exec(`
		INSERT INTO api_tokens (id, user_id, name, token_hash, token_prefix)
		VALUES ('tok-keep', $1, 'keep', $2, 'bhg_keep')`, otherID, otherHash)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.DeleteAPITokensByUserID(ctx, sqlDB, userID); err != nil {
		t.Fatal(err)
	}
	if auth.VerifyToken(ctx, sqlDB, raw) {
		t.Fatal("api token should be invalid after DeleteAPITokensByUserID")
	}
	if !auth.VerifyToken(ctx, sqlDB, otherRaw) {
		t.Fatal("other user's api token should remain")
	}
}

func TestDeleteOtherSessions(t *testing.T) {
	mgr := db.OpenTestManager(t)
	defer mgr.Close()
	sqlDB := mgr.DB()
	ctx := context.Background()

	userID, err := auth.CreateUser(ctx, sqlDB, "sessuser", "hash", "Sess", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	keepTok, err := auth.CreateSession(ctx, sqlDB, userID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	otherTok, err := auth.CreateSession(ctx, sqlDB, userID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	keep, err := auth.LookupSession(ctx, sqlDB, keepTok)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.DeleteOtherSessions(ctx, sqlDB, userID, keep.ID); err != nil {
		t.Fatal(err)
	}
	if !auth.VerifyToken(ctx, sqlDB, keepTok) {
		t.Fatal("kept session should remain")
	}
	if auth.VerifyToken(ctx, sqlDB, otherTok) {
		t.Fatal("other session should be deleted")
	}

	if err := auth.DeleteOtherSessions(ctx, sqlDB, userID, ""); err != nil {
		t.Fatal(err)
	}
	if auth.VerifyToken(ctx, sqlDB, keepTok) {
		t.Fatal("empty keep id should delete remaining sessions")
	}
}
