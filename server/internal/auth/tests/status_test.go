package auth_test

import (
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/stretchr/testify/require"
)

func TestUserStatusValid(t *testing.T) {
	require.True(t, auth.UserStatusActive.Valid())
	require.True(t, auth.UserStatusPending.Valid())
	require.True(t, auth.UserStatusBanned.Valid())
	require.False(t, auth.UserStatus("unknown").Valid())
}

func TestIsActive(t *testing.T) {
	require.True(t, auth.IsActive("active"))
	require.False(t, auth.IsActive("pending"))
	require.False(t, auth.IsActive("banned"))
}

func TestCanTransition(t *testing.T) {
	require.True(t, auth.CanTransition(auth.UserStatusPending, auth.UserStatusActive))
	require.True(t, auth.CanTransition(auth.UserStatusPending, auth.UserStatusBanned))
	require.True(t, auth.CanTransition(auth.UserStatusActive, auth.UserStatusBanned))
	require.True(t, auth.CanTransition(auth.UserStatusBanned, auth.UserStatusActive))

	require.False(t, auth.CanTransition(auth.UserStatusActive, auth.UserStatusPending))
	require.False(t, auth.CanTransition(auth.UserStatusBanned, auth.UserStatusPending))
	require.False(t, auth.CanTransition(auth.UserStatusActive, auth.UserStatusActive))
	require.False(t, auth.CanTransition(auth.UserStatusPending, auth.UserStatusPending))
}
