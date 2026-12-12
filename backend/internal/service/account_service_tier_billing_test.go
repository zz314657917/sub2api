package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServiceTierBillingAdminSettings(t *testing.T) {
	const key = OpenAIIgnoreDefaultServiceTierDowngradeExtraKey
	ctx := context.Background()
	repo := &upstreamBillingProbeAccountRepo{}
	svc := &adminServiceImpl{accountRepo: repo}
	create := func(baseURL string, flag any) (*Account, error) {
		return svc.CreateAccount(ctx, &CreateAccountInput{
			Platform: PlatformOpenAI, Type: AccountTypeAPIKey, SkipDefaultGroupBind: true,
			Credentials: map[string]any{"base_url": baseURL}, Extra: map[string]any{key: flag},
		})
	}
	for _, url := range []string{"", "https://API.OpenAI.com.:443/v1", "ftp://relay.test", "relay.test", "http:///missing"} {
		_, err := create(url, true)
		require.Error(t, err)
	}
	for _, flag := range []any{"true", nil, 1, []any{true}} {
		_, err := create("https://relay.test", flag)
		require.Error(t, err)
	}
	require.Empty(t, repo.accounts)
	a, err := create("https://relay.test", true)
	require.NoError(t, err)
	require.True(t, a.IsOpenAIIgnoreDefaultServiceTierDowngradeEnabled())
	a, err = svc.UpdateAccount(ctx, a.ID, &UpdateAccountInput{Name: "new"})
	require.NoError(t, err)
	require.True(t, a.IsOpenAIIgnoreDefaultServiceTierDowngradeEnabled())
	a, err = svc.UpdateAccount(ctx, a.ID, &UpdateAccountInput{Credentials: map[string]any{"base_url": "http://new.test"}})
	require.NoError(t, err)
	require.NotContains(t, a.Extra, key)
	_, err = svc.UpdateAccount(ctx, a.ID, &UpdateAccountInput{Extra: map[string]any{key: true}, Credentials: map[string]any{"base_url": "https://api.openai.com"}})
	require.Error(t, err)
	require.NotContains(t, repo.accounts[a.ID].Extra, key)
	a, err = svc.UpdateAccount(ctx, a.ID, &UpdateAccountInput{Extra: map[string]any{key: true}, Credentials: map[string]any{"base_url": "https://another.test"}})
	require.NoError(t, err)
	require.True(t, a.IsOpenAIIgnoreDefaultServiceTierDowngradeEnabled())
	a, err = svc.UpdateAccount(ctx, a.ID, &UpdateAccountInput{Type: AccountTypeOAuth})
	require.NoError(t, err)
	require.NotContains(t, a.Extra, key)
	require.Error(t, svc.UpdateAccountExtra(ctx, a.ID, map[string]any{key: true}))
	public, err := create("", false)
	require.NoError(t, err)
	require.NotContains(t, public.Extra, key)
	require.Error(t, svc.UpdateAccountExtra(ctx, public.ID, map[string]any{key: true}))
	require.Error(t, svc.UpdateAccountExtra(ctx, public.ID, map[string]any{key: "false"}))
}

func TestServiceTierBillingBulkEffectiveAddress(t *testing.T) {
	const key = OpenAIIgnoreDefaultServiceTierDowngradeExtraKey
	repo := &upstreamBillingProbeAccountRepo{accounts: map[int64]*Account{
		1: {ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://relay.test"}},
		2: {ID: 2, Platform: PlatformOpenAI, Type: AccountTypeAPIKey},
		3: {ID: 3, Platform: PlatformOpenAI, Type: AccountTypeOAuth},
		4: {ID: 4, Platform: PlatformAnthropic, Type: AccountTypeAPIKey},
	}}
	svc := &adminServiceImpl{accountRepo: repo}
	bulk := func(ids []int64, creds map[string]any, flag any) error {
		_, err := svc.BulkUpdateAccounts(context.Background(), &BulkUpdateAccountsInput{AccountIDs: ids, Credentials: creds, Extra: map[string]any{key: flag}})
		return err
	}
	require.Error(t, bulk([]int64{1}, nil, "true"))
	require.Error(t, bulk([]int64{1}, map[string]any{"base_url": "https://api.openai.com/v1"}, true))
	for _, id := range []int64{2, 3, 4, 5} {
		require.Error(t, bulk([]int64{1, id}, nil, true))
	}
	require.Empty(t, repo.bulkUpdates)
	require.NoError(t, bulk([]int64{1, 2}, map[string]any{"base_url": "http://new.test"}, true))
	require.NoError(t, bulk([]int64{1}, map[string]any{"other": 1}, true))
	require.NoError(t, bulk([]int64{2}, nil, false))
	require.Len(t, repo.bulkUpdates, 3)
}

func TestServiceTierBillingCRSMerge(t *testing.T) {
	const key = OpenAIIgnoreDefaultServiceTierDowngradeExtraKey
	a := &Account{Credentials: map[string]any{"base_url": "https://old.test"}, Extra: map[string]any{key: true}}
	for _, tc := range []struct {
		kind, url string
		updates   map[string]any
		want      bool
	}{
		{AccountTypeAPIKey, "https://old.test", nil, true},
		{AccountTypeAPIKey, "https://new.test", nil, false},
		{AccountTypeAPIKey, "https://new.test", map[string]any{key: true}, true},
		{AccountTypeAPIKey, "https://api.openai.com", map[string]any{key: true}, false},
		{AccountTypeAPIKey, "https://old.test", map[string]any{key: false}, false},
		{AccountTypeOAuth, "https://old.test", map[string]any{key: true}, false},
	} {
		_, explicit := tc.updates[key]
		got, err := mergeCRSOpenAIExtra(tc.kind, a, map[string]any{"base_url": tc.url}, tc.updates, explicit)
		require.NoError(t, err)
		_, present := got[key]
		require.Equal(t, tc.want, present)
	}
	_, err := mergeCRSOpenAIExtra(AccountTypeAPIKey, a, a.Credentials, map[string]any{key: "true"}, true)
	require.Error(t, err)
}
