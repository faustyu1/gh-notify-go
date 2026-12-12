package tg_test

import (
	"context"
	"testing"
	"time"

	"github.com/mymmrac/telego"
	"github.com/stretchr/testify/require"

	"github.com/faustyu/gh-notify-go/internal/tg"
)

type stubAdminAPI struct {
	members      []telego.ChatMember
	calls        int
	beforeReturn func()
}

func (s *stubAdminAPI) GetChatAdministrators(
	context.Context, *telego.GetChatAdministratorsParams,
) ([]telego.ChatMember, error) {
	s.calls++
	members := s.members
	if s.beforeReturn != nil {
		s.beforeReturn()
	}
	return members, nil
}

func TestAdminCheckerDoesNotCacheFetchInvalidatedInFlight(t *testing.T) {
	api := &stubAdminAPI{
		members: []telego.ChatMember{
			&telego.ChatMemberAdministrator{User: telego.User{ID: 42}},
		},
	}
	checker := tg.NewAdminChecker(api, time.Minute)
	api.beforeReturn = func() {
		checker.Invalidate(-100)
		api.members = nil
		api.beforeReturn = nil
	}

	_, err := checker.IsAdmin(context.Background(), -100, 42)
	require.NoError(t, err)
	ok, err := checker.IsAdmin(context.Background(), -100, 42)
	require.NoError(t, err)
	require.False(t, ok)
	require.Equal(t, 2, api.calls)
}

func TestAdminCheckerInvalidateForcesRefresh(t *testing.T) {
	api := &stubAdminAPI{
		members: []telego.ChatMember{
			&telego.ChatMemberAdministrator{User: telego.User{ID: 42}},
		},
	}
	checker := tg.NewAdminChecker(api, time.Minute)

	ok, err := checker.IsAdmin(context.Background(), -100, 42)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, 1, api.calls)

	// Cached before invalidation.
	api.members = nil
	ok, err = checker.IsAdmin(context.Background(), -100, 42)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, 1, api.calls)

	// After invalidation, removal is visible immediately.
	checker.Invalidate(-100)
	ok, err = checker.IsAdmin(context.Background(), -100, 42)
	require.NoError(t, err)
	require.False(t, ok)
	require.Equal(t, 2, api.calls)
}
