package auth_test

import (
	"errors"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := auth.VerifyPassword(hash, "secret123")
	if err != nil || !ok {
		t.Fatalf("expected valid password, ok=%v err=%v", ok, err)
	}
	ok, err = auth.VerifyPassword(hash, "wrong")
	if err != nil || ok {
		t.Fatalf("expected invalid password")
	}
}

func TestValidatePassword(t *testing.T) {
	t.Run("too short", func(t *testing.T) {
		if err := auth.ValidatePassword("pass1", "admin"); !errors.Is(err, auth.ErrPasswordTooShort) {
			t.Fatalf("expected ErrPasswordTooShort, got %v", err)
		}
	})

	t.Run("missing digit", func(t *testing.T) {
		if err := auth.ValidatePassword("abcdefgh", "admin"); !errors.Is(err, auth.ErrPasswordTooWeak) {
			t.Fatalf("expected ErrPasswordTooWeak, got %v", err)
		}
	})

	t.Run("missing letter", func(t *testing.T) {
		if err := auth.ValidatePassword("12345678", "admin"); !errors.Is(err, auth.ErrPasswordTooWeak) {
			t.Fatalf("expected ErrPasswordTooWeak, got %v", err)
		}
	})

	t.Run("same as login", func(t *testing.T) {
		if err := auth.ValidatePassword("admin", "admin"); !errors.Is(err, auth.ErrPasswordTooShort) {
			t.Fatalf("expected ErrPasswordTooShort for short login-like password, got %v", err)
		}
		if err := auth.ValidatePassword("Admin123", "admin123"); !errors.Is(err, auth.ErrPasswordSameAsLogin) {
			t.Fatalf("expected ErrPasswordSameAsLogin, got %v", err)
		}
	})

	t.Run("valid", func(t *testing.T) {
		if err := auth.ValidatePassword("Secret123", "admin"); err != nil {
			t.Fatalf("expected nil, got %v", err)
		}
	})
}
