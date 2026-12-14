package main

import (
	"database/sql"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/usdtgate"
	"github.com/stretchr/testify/require"
)

func TestManagedUSDTGuard(t *testing.T) {
	dir, key, site := t.TempDir(), filepath.Join(t.TempDir(), "credentials.json"), secret()
	require.Error(t, provision(dir, key, site, false))
	require.NoError(t, provision(dir, key, site, true))
	c, err := usdtgate.ReadCredentials(key)
	require.NoError(t, err)
	require.NoError(t, provision(dir, key, site, false))
	require.Error(t, provision(dir, key, site, true))
	require.Error(t, provision(dir, key, secret(), false))
	again, err := usdtgate.ReadCredentials(key)
	require.NoError(t, err)
	require.True(t, c == again)
	db, err := sql.Open("sqlite", filepath.Join(dir, "sqlite.db"))
	require.NoError(t, err)
	_, err = db.Exec("DELETE FROM bep_conf WHERE k='api_auth_token'")
	require.NoError(t, err)
	db.Close()
	require.Error(t, provision(dir, key, site, false))
	require.Error(t, provision(dir, key, site, true))
	require.NoError(t, os.Remove(key))
	require.Error(t, provision(dir, key, site, true))
	require.NoFileExists(t, key)
	foreign := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(foreign, "sqlite.db"), nil, 0600))
	require.Error(t, provision(foreign, key, site, true))
}

func TestManagedUSDTCashierWhitelist(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		allowed      bool
	}{
		{"GET", "/pay/checkout/Abc123Def456Ghi789", true},
		{"GET", "/pay/checkout/Abc123Def456Ghi78", false},
		{"GET", "/pay/checkout/Abc123Def456Ghi7890", false},
		{"GET", "/pay/checkout/Abc123Def456Ghi78_", false},
		{"GET", "/pay/checkout/Abc123Def456Ghi78-", false},
		{"GET", "/pay/checkout/health", false},
		{"GET", "/pay/checkout/%41bc123Def456Ghi789", false},
		{"GET", "/pay/checkout/abc_123-45", false}, {"GET", "/checkout/official/assets/a.b123.js", true}, {"POST", "/api/v1/pay/info", true},
		{"POST", "/api/v1/pay/update-order", false}, {"GET", "/api/conf/gets", false}, {"GET", "/", false}, {"POST", "/api/auth/login", false}, {"GET", "/checkout/official/assets/%2e%2e/admin", false}, {"POST", "/api/v1/order/create-transaction", false}, {"GET", "/api/v1/pay/info", false},
	} {
		require.Equal(t, tc.allowed, cashierAllowed(httptest.NewRequest(tc.method, tc.path, nil)), tc.path)
	}
}
