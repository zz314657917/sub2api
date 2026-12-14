package usdtgate

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestManagedUSDTDestination(t *testing.T) {
	require.True(t, ValidAddress("trc20", "TJRabPrwbZy45sbavfcjinPJC18kjpRTv8"))
	require.False(t, ValidAddress("trc20", "TJRabPrwbZy45sbavfcjinPJC18kjpRTv9"))
	require.True(t, ValidAddress("erc20", "0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed"))
	require.False(t, ValidAddress("bep20", "0x5Aaeb6053F3E94C9b9A09f33669435E7Ef1BeAed"))
	require.False(t, ValidAddress("bep20", "0x0000000000000000000000000000000000000000"))
	require.False(t, ValidAddress("eth", "0x1111111111111111111111111111111111111111"))
	for _, raw := range []string{"https://name@cash.example", "https://cash.example/extra", "https://cash.example?x", "https://*.example", "http://cash.example", "https://127.0.0.1", "https://cash.example:65536", "https://cash.example#"} {
		require.Empty(t, Origin(raw), raw)
	}
	cfg := map[string]string{"notifyUrl": "https://main.example" + CallbackPath, "returnOrigins": "https://alt.example"}
	for _, bad := range []string{"https://main.example.evil.example/payment/result", "https://alt.example:1234/payment/result", "https://main.example@evil.example/payment/result", "https://main.example/%70ayment/result", "http://alt.example/payment/result"} {
		_, err := ReturnURL(cfg, bad)
		require.Error(t, err)
	}
	url, err := ReturnURL(cfg, "https://ALT.example:443/payment/result?a=b")
	require.NoError(t, err)
	require.Equal(t, "https://alt.example/payment/result", url)
	url, err = ReturnURL(cfg, "")
	require.NoError(t, err)
	require.Equal(t, "https://main.example/payment/result", url)
}
