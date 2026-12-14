package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/require"
)

func TestBEpusdtNativeCreate(t *testing.T) {
	for _, invalidURL := range []string{"http://gateway.example", "ftp://gateway.example", "https://user:pass@gateway.example"} {
		_, err := NewBEpusdt("1", map[string]string{"gatewayUrl": invalidURL, "notifyUrl": "https://merchant.example/api/v1/payment/webhook/bepusdt", BEpusdtTokenKey: "42"})
		require.Error(t, err)
	}
	for _, mode := range []string{"success", "http", "business", "amount", "fiat", "order", "trade", "status", "foreign-url", "redirect"} {
		t.Run(mode, func(t *testing.T) {
			var gateway *httptest.Server
			gateway = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/api/v1/order/create-order" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				var req map[string]any
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				if req["amount"] != 28.8 || req["fiat"] != "CNY" || req["currencies"] != "USDT" || req["name"] != "Credits" || req["order_id"] != "sub2_example" || req["notify_url"] != "https://merchant.example/api/v1/payment/webhook/bepusdt" || req["redirect_url"] != "https://merchant.example/payment/result" || req["signature"] != signBEpusdt(req, "42") {
					t.Error("unexpected native request")
				}
				d := map[string]any{"status": 1, "order_id": "sub2_example", "trade_id": "ExampleTrade18", "fiat": "CNY", "amount": "28.8", "payment_url": gateway.URL + "/pay/checkout/ExampleTrade18"}
				code := 200
				switch mode {
				case "http":
					w.WriteHeader(502)
				case "business":
					code = 400
				case "amount":
					d["amount"] = "28.8001"
				case "fiat":
					d["fiat"] = "USD"
				case "order":
					d["order_id"] = "wrong"
				case "trade":
					d["trade_id"] = ""
				case "status":
					d["status"] = 2
				case "foreign-url":
					d["payment_url"] = "https://foreign.example/pay/checkout/ExampleTrade18"
				case "redirect":
					http.Redirect(w, r, "/redirected", http.StatusTemporaryRedirect)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"status_code": code, "data": d})
			}))
			defer gateway.Close()
			p, err := NewBEpusdt("1", map[string]string{"gatewayUrl": gateway.URL, "notifyUrl": "https://merchant.example/api/v1/payment/webhook/bepusdt", BEpusdtTokenKey: "42"})
			require.NoError(t, err)
			p.client.Transport = gateway.Client().Transport
			res, err := p.CreatePayment(context.Background(), payment.CreatePaymentRequest{OrderID: "sub2_example", PaymentType: "usdt", Subject: "Credits", Amount: "28.80", ReturnURL: "https://merchant.example/payment/result", NotifyURL: "https://untrusted.example"})
			if mode != "success" {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "ExampleTrade18", res.TradeNo)
			require.Equal(t, gateway.URL+"/pay/checkout/ExampleTrade18", res.PayURL)
			q, err := p.QueryOrder(context.Background(), res.TradeNo)
			require.NoError(t, err)
			require.Equal(t, payment.ProviderStatusPending, q.Status)
			_, err = p.Refund(context.Background(), payment.RefundRequest{})
			require.Error(t, err)
		})
	}
}

func TestBEpusdtCallbackWireSignatureAndExactDecimals(t *testing.T) {
	// Independent digest of Flag=false&Zero=0&actual_amount=1.230000&amount=1e+06&order_id=sub2_example&status=2&trade_id=someTrade42.
	raw := `{"actual_amount":"1.230000","Flag":false,"Zero":0,"amount":1000000.00,"order_id":"sub2_example","status":2,"trade_id":"someTrade","empty":"","nil":null,"signature":"3bc68a53ea754877c785979035503317"}`
	n, err := VerifyBEpusdtNotification(raw, "42")
	require.NoError(t, err)
	require.Equal(t, payment.NotificationStatusSuccess, n.Status)
	require.Equal(t, "1000000.00", n.Metadata[BEpusdtInvoiceMetadata])
	require.Empty(t, n.RawData)
	require.True(t, BEpusdtEqualInvoice(n.Metadata[BEpusdtInvoiceMetadata], "1000000"))
	require.False(t, BEpusdtEqualInvoice("1000000.00000000000001", "1000000"))
	for _, invalid := range []string{
		strings.Replace(raw, `"Zero":0`, `"Zero":1`, 1),
		strings.Replace(raw, `"Flag":false`, `"flag":false`, 1),
		strings.Replace(raw, `"Zero":0`, `"Zero":0,"Zero":0`, 1),
		strings.Replace(raw, `"nil":null`, `"nil":{}`, 1),
		raw + `{}`, raw[:len(raw)-1], strings.Replace(raw, "1.230000", "1.23", 1),
		strings.Replace(raw, "1000000.00", "1000000.00000000000001", 1),
	} {
		_, err := VerifyBEpusdtNotification(invalid, "42")
		require.Error(t, err)
	}
	_, err = VerifyBEpusdtNotification(raw, "wrong-instance")
	require.Error(t, err)
	for _, status := range []int{1, 3, 4, 5, 6} {
		fields := map[string]any{"order_id": "sub2_example", "trade_id": "someTrade", "status": status, "amount": 28.8, "actual_amount": "0"}
		fields["signature"] = signBEpusdt(fields, "42")
		body, _ := json.Marshal(fields)
		n, err := VerifyBEpusdtNotification(string(body), "42")
		require.NoError(t, err, fmt.Sprintf("status %d", status))
		require.NotEqual(t, payment.NotificationStatusSuccess, n.Status)
	}
}
