package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/category_seed"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
)

const FamilyLoginPrefix = "family:"

var ErrReservedLogin = errors.New("reserved login prefix")

func IsReservedLogin(login string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(login)), FamilyLoginPrefix)
}

func CreateUser(ctx context.Context, db sqlcdb.DBTX, login, passwordHash, displayName string, isAdmin bool, status UserStatus) (string, error) {
	if IsReservedLogin(login) {
		return "", ErrReservedLogin
	}
	if !status.Valid() {
		status = UserStatusActive
	}
	id := uuid.NewString()
	if err := queries(db).InsertUser(ctx, sqlcdb.InsertUserParams{
		ID:           id,
		Login:        login,
		PasswordHash: passwordHash,
		DisplayName:  optionalString(displayName),
		IsAdmin:      isAdmin,
		Status:       string(status),
	}); err != nil {
		return "", fmt.Errorf("insert user: %w", err)
	}
	if err := category_seed.SeedDefaults(ctx, db, id); err != nil {
		return "", fmt.Errorf("seed categories: %w", err)
	}
	return id, nil
}
