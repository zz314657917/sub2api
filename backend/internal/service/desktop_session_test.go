package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

type desktopFixtureUser struct{ u *User }

func (f desktopFixtureUser) GetByID(_ context.Context, id int64) (*User, error) {
	if id != f.u.ID {
		return nil, ErrUserNotFound
	}
	return f.u, nil
}
func TestDesktopConsentScopeValidation(t *testing.T) {
	r := DesktopConsent{Client: DesktopClient, Redirect: "http://127.0.0.1:53217/luoyeai/callback", Method: "S256", Challenge: desktopDigest(desktopRandom()), State: desktopRandom(), ResponseType: "code"}
	for _, scope := range []string{"profile", "model-key:provision ", " model-key:provision", "model-key:provision model-key:provision", "account-summary:read\tmodel-key:provision", "account-summary:read  model-key:provision", "model-key:provision unknown"} {
		r.Scope = scope
		_, ok := r.validate()
		require.False(t, ok, "scope %q", scope)
	}
	for _, scope := range []string{"", DesktopModelKeyScope, DesktopSummaryScope, DesktopModelKeyScope + " " + DesktopSummaryScope, DesktopSummaryScope + " " + DesktopModelKeyScope} {
		r.Scope = scope
		perms, ok := r.validate()
		require.True(t, ok)
		require.Equal(t, strings.Contains(scope, DesktopModelKeyScope), perms.ModelKey)
		require.Equal(t, strings.Contains(scope, DesktopSummaryScope), perms.Summary)
	}
}

func TestDesktopSessionLifecycle(t *testing.T) {
	mr := miniredis.RunT(t)
	db := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = db.Close() })
	user := &User{ID: 42, TokenVersion: 123, Status: "active"}
	s := DesktopSessions{db, desktopFixtureUser{user}}
	ctx := context.Background()
	v := desktopRandom()
	r := DesktopConsent{Client: DesktopClient, Redirect: "http://127.0.0.1:53217/luoyeai/callback", Method: "S256", Challenge: desktopDigest(v), State: desktopRandom(), ResponseType: "code"}
	authorize := func() string { code, err := s.Authorize(ctx, user.ID, r); require.NoError(t, err); return code }
	pair := func() *DesktopPair {
		p, err := s.Exchange(ctx, authorize(), r.Redirect, v)
		require.NoError(t, err)
		return p
	}
	for _, redirect := range []string{"http://localhost:53217/luoyeai/callback", r.Redirect + "?a=b", r.Redirect + "#", strings.Replace(r.Redirect, ":53217", ":80", 1), strings.Replace(r.Redirect, "127.0.0.1", "127.0.0.1@invalid.example", 1)} {
		bad := r
		bad.Redirect = redirect
		_, err := s.Authorize(ctx, user.ID, bad)
		require.ErrorIs(t, err, ErrDesktopRequest)
	}
	for _, change := range []func(*DesktopConsent){func(r *DesktopConsent) { r.Client = "wrong" }, func(r *DesktopConsent) { r.Method = "plain" }, func(r *DesktopConsent) { r.State = "" }, func(r *DesktopConsent) { r.Challenge = "abc" }, func(r *DesktopConsent) { r.ResponseType = "token" }} {
		bad := r
		change(&bad)
		_, err := s.Authorize(ctx, user.ID, bad)
		require.ErrorIs(t, err, ErrDesktopRequest)
	}
	code := authorize()
	_, err := s.Exchange(ctx, code, r.Redirect, desktopRandom())
	require.ErrorIs(t, err, ErrDesktopGrant)
	_, err = s.Exchange(ctx, code, strings.Replace(r.Redirect, "53217", "53218", 1), v)
	require.ErrorIs(t, err, ErrDesktopGrant)
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		go func() { _, err := s.Exchange(ctx, code, r.Redirect, v); results <- err }()
	}
	wins := 0
	for i := 0; i < 8; i++ {
		if err := <-results; err == nil {
			wins++
		} else {
			require.ErrorIs(t, err, ErrDesktopGrant)
		}
	}
	require.Equal(t, 1, wins)
	code = authorize()
	mr.FastForward(desktopCodeTTL)
	_, err = s.Exchange(ctx, code, r.Redirect, v)
	require.ErrorIs(t, err, ErrDesktopGrant)
	p := pair()
	u, err := s.Access(ctx, p.Access)
	require.NoError(t, err)
	require.Equal(t, user.ID, u.ID)
	require.Equal(t, DesktopScope, p.Scope)
	_, err = s.Access(ctx, p.Refresh)
	require.ErrorIs(t, err, ErrDesktopAccess)
	_, err = s.Refresh(ctx, p.Access)
	require.ErrorIs(t, err, ErrDesktopGrant)
	mr.FastForward(desktopAccessSeconds * time.Second)
	_, err = s.Access(ctx, p.Access)
	require.ErrorIs(t, err, ErrDesktopAccess)
	newPair, err := s.Refresh(ctx, p.Refresh)
	require.NoError(t, err)
	_, err = s.Access(ctx, newPair.Access)
	require.NoError(t, err)
	_, err = s.Refresh(ctx, p.Refresh)
	require.ErrorIs(t, err, ErrDesktopGrant)
	_, err = s.Access(ctx, newPair.Access)
	require.ErrorIs(t, err, ErrDesktopAccess)
	_, err = s.Refresh(ctx, newPair.Refresh)
	require.ErrorIs(t, err, ErrDesktopGrant)
	for _, byRefresh := range []bool{false, true} {
		p = pair()
		other := pair()
		token := p.Access
		if byRefresh {
			token = p.Refresh
		}
		require.NoError(t, s.Revoke(ctx, token))
		_, err = s.Access(ctx, p.Access)
		require.ErrorIs(t, err, ErrDesktopAccess)
		_, err = s.Refresh(ctx, p.Refresh)
		require.ErrorIs(t, err, ErrDesktopGrant)
		_, err = s.Access(ctx, other.Access)
		require.NoError(t, err)
	}
	p = pair()
	mr.FastForward(desktopRefreshSeconds * time.Second)
	_, err = s.Refresh(ctx, p.Refresh)
	require.ErrorIs(t, err, ErrDesktopGrant)
	p = pair()
	user.TokenVersion++
	_, err = s.Access(ctx, p.Access)
	require.ErrorIs(t, err, ErrDesktopAccess)
	_, err = s.Refresh(ctx, p.Refresh)
	require.ErrorIs(t, err, ErrDesktopGrant)
	p = pair()
	user.Status = "disabled"
	_, err = s.Access(ctx, p.Access)
	require.ErrorIs(t, err, ErrDesktopAccess)
	_, err = s.Authorize(ctx, user.ID, r)
	require.ErrorIs(t, err, ErrDesktopGrant)
}
