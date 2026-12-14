package provider

import (
	"bytes"
	"context"
	"crypto/md5" // BEpusdt v1.24.4 wire compatibility, not a general-purpose MAC.
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/usdtgate"
	"github.com/shopspring/decimal"
)

const (
	BEpusdtTokenKey        = "apiToken"
	BEpusdtInvoiceMetadata = "bepusdt_invoice_cny"
	beCreatePath           = "/api/v1/order/create-order"
	beCheckoutPath         = "/pay/checkout/"
	beNotifyPath           = "/api/v1/payment/webhook/bepusdt"
	beWaiting              = 1
	bePaid                 = 2
)

var beTradeID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

// ValidBEpusdtTradeID reports whether an upstream trade ID matches the gateway's
// bounded identifier format.
func ValidBEpusdtTradeID(value string) bool {
	return beTradeID.MatchString(value)
}

// ValidBEpusdtToken reports whether a configured API token is structurally valid.
func ValidBEpusdtToken(value string) bool {
	return value != "" && strings.TrimSpace(value) == value
}

// BEpusdt implements the native merchant API, not the EasyPay compatibility API.
type BEpusdt struct {
	baseURL, token, notifyURL string
	client                    *http.Client
	managed                   map[string]string
}

func NewBEpusdt(_ string, config map[string]string) (*BEpusdt, error) {
	base, err := parseBEpusdtURL(config["gatewayUrl"])
	if err != nil || (base.Path != "" && base.Path != "/") || base.RawQuery != "" || base.ForceQuery {
		return nil, beInvalidConfig("gatewayUrl must be the public gateway origin")
	}
	notify, err := parseBEpusdtURL(config["notifyUrl"])
	if err != nil || notify.EscapedPath() != beNotifyPath || notify.RawQuery != "" || notify.ForceQuery {
		return nil, beInvalidConfig("notifyUrl must be the absolute BEpusdt webhook URL")
	}
	token := config[BEpusdtTokenKey]
	if !ValidBEpusdtToken(token) {
		return nil, beInvalidConfig("API token is required")
	}
	p := &BEpusdt{
		baseURL: strings.TrimRight(base.String(), "/"), token: token, notifyURL: notify.String(),
		client: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	if config["managed"] == "1" {
		if usdtgate.Origin(p.baseURL) != p.baseURL || usdtgate.Origin(strings.TrimSuffix(p.notifyURL, beNotifyPath))+beNotifyPath != p.notifyURL || !usdtgate.ValidAddress(config["network"], config["address"]) {
			return nil, beInvalidConfig("invalid managed gateway configuration")
		}
		p.managed = config
		p.client = usdtgate.PrivateClient()
	}
	return p, nil
}

// SetHTTPTransportForTest limits custom trust roots to the caller's isolated test instance.
func (p *BEpusdt) SetHTTPTransportForTest(transport http.RoundTripper) {
	if p != nil && transport != nil {
		p.client.Transport = transport
	}
}

func beInvalidConfig(message string) error {
	return infraerrors.BadRequest("BEPUSDT_INVALID_CONFIG", message)
}

func parseBEpusdtURL(value string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || strings.ContainsAny(value, "#\\\r\n\t") {
		return nil, errors.New("invalid BEpusdt URL")
	}
	return u, nil
}

func (*BEpusdt) Name() string        { return "BEpusdt" }
func (*BEpusdt) ProviderKey() string { return payment.TypeBEpusdt }
func (*BEpusdt) SupportedTypes() []payment.PaymentType {
	return []payment.PaymentType{payment.TypeUSDT}
}

func (p *BEpusdt) CreatePayment(ctx context.Context, req payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	amount, err := parseBEpusdtDecimal(req.Amount)
	if err != nil || !amount.IsPositive() || !amount.Equal(amount.Truncate(2)) || req.PaymentType != payment.TypeUSDT || req.OrderID == "" {
		return nil, errors.New("invalid BEpusdt order")
	}
	if _, err := parseBEpusdtURL(req.ReturnURL); err != nil {
		return nil, errors.New("invalid BEpusdt return URL")
	}
	numericAmount, _ := amount.Float64()
	payload := map[string]any{
		"order_id": req.OrderID, "name": req.Subject, "amount": numericAmount,
		"notify_url": p.notifyURL, "redirect_url": req.ReturnURL, "fiat": "CNY", "currencies": "USDT",
	}
	endpoint := p.baseURL + beCreatePath
	if p.managed != nil {
		if _, err := usdtgate.ReturnURL(p.managed, req.ReturnURL); err != nil {
			return nil, errors.New("unapproved BEpusdt return URL")
		}
		endpoint = usdtgate.PrivateOrigin + "/api/v1/order/create-transaction"
		delete(payload, "currencies")
		payload["trade_type"] = "usdt." + p.managed["network"]
		payload["address"] = p.managed["address"]
	}
	payload["signature"] = signBEpusdt(payload, p.token)
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, errors.New("encode BEpusdt order failed")
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("prepare BEpusdt order failed")
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, errors.New("BEpusdt order request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("BEpusdt order HTTP status %d", resp.StatusCode)
	}
	const responseLimit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, responseLimit+1))
	if err != nil || len(data) > responseLimit {
		return nil, errors.New("invalid BEpusdt order response")
	}
	var envelope struct {
		StatusCode int `json:"status_code"`
		Data       struct {
			OrderID    string `json:"order_id"`
			TradeID    string `json:"trade_id"`
			Fiat       string `json:"fiat"`
			Amount     string `json:"amount"`
			PaymentURL string `json:"payment_url"`
			TradeType  string `json:"trade_type"`
			Token      string `json:"token"`
			Actual     string `json:"actual_amount"`
			Status     int    `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil || envelope.StatusCode != 200 {
		return nil, errors.New("BEpusdt rejected order or returned invalid JSON")
	}
	d := envelope.Data
	if p.managed != nil {
		if !usdtgate.ValidTradeID(d.TradeID) {
			return nil, errors.New("invalid managed BEpusdt trade ID")
		}
		actual, err := parseBEpusdtDecimal(d.Actual)
		destination := p.managed["address"]
		if p.managed["network"] != "trc20" {
			destination = strings.ToLower(destination)
		} // upstream GetPaymentAddr uses match_addr
		if err != nil || !actual.IsPositive() || d.TradeType != "usdt."+p.managed["network"] || d.Token != destination {
			return nil, errors.New("BEpusdt payment destination mismatch")
		}
	}
	payURL, err := parseBEpusdtURL(d.PaymentURL)
	expectedURL := p.baseURL + beCheckoutPath + d.TradeID
	if err != nil || payURL.String() != expectedURL || !beTradeID.MatchString(d.TradeID) || d.OrderID != req.OrderID || d.Fiat != "CNY" || d.Status != beWaiting || !BEpusdtEqualInvoice(d.Amount, req.Amount) {
		return nil, errors.New("BEpusdt order response does not match request")
	}
	return &payment.CreatePaymentResponse{TradeNo: d.TradeID, PayURL: expectedURL, Currency: "CNY", ResultType: payment.CreatePaymentResultOrderCreated}, nil
}

func (*BEpusdt) QueryOrder(context.Context, string) (*payment.QueryOrderResponse, error) {
	// pay/info is public cashier state; it must never be a payment authority.
	return &payment.QueryOrderResponse{Status: payment.ProviderStatusPending}, nil
}

func (*BEpusdt) Refund(context.Context, payment.RefundRequest) (*payment.RefundResponse, error) {
	return nil, infraerrors.BadRequest("BEPUSDT_MANUAL_REFUND", "BEpusdt refunds are handled manually outside the payment system")
}

func (p *BEpusdt) VerifyNotification(_ context.Context, raw string, _ map[string]string) (*payment.PaymentNotification, error) {
	return VerifyBEpusdtNotification(raw, p.token)
}

// BEpusdtNotificationOrderID extracts an untrusted lookup key; it does not authorize payment.
func BEpusdtNotificationOrderID(raw string) (string, error) {
	_, values, err := decodeBEpusdtScalars(raw)
	if err != nil {
		return "", err
	}
	orderID, _ := values["order_id"].(string)
	if orderID == "" || len(orderID) > 128 || strings.TrimSpace(orderID) != orderID {
		return "", errors.New("invalid BEpusdt order ID")
	}
	return orderID, nil
}

func VerifyBEpusdtNotification(raw, token string) (*payment.PaymentNotification, error) {
	fields, values, err := decodeBEpusdtScalars(raw)
	if err != nil {
		return nil, err
	}
	signature, _ := values["signature"].(string)
	if token == "" || subtle.ConstantTimeCompare([]byte(signature), []byte(signBEpusdt(values, token))) != 1 {
		return nil, errors.New("invalid BEpusdt signature")
	}
	orderID, _ := values["order_id"].(string)
	tradeID, _ := values["trade_id"].(string)
	if orderID == "" || len(orderID) > 128 || strings.TrimSpace(orderID) != orderID || !beTradeID.MatchString(tradeID) {
		return nil, errors.New("invalid BEpusdt notification IDs")
	}
	status, ok := values["status"].(float64)
	if !ok {
		return nil, errors.New("invalid BEpusdt notification status")
	}
	statusDecimal, err := parseBEpusdtDecimal(string(fields["status"]))
	if err != nil || !statusDecimal.Equal(decimal.NewFromFloat(status)) {
		return nil, errors.New("invalid BEpusdt notification status")
	}
	n := &payment.PaymentNotification{OrderID: orderID, TradeNo: tradeID, Status: payment.ProviderStatusPending}
	switch status {
	case 1, 3, 4, 5, 6:
		return n, nil
	case bePaid:
		if _, ok := values["amount"].(float64); !ok {
			return nil, errors.New("invalid BEpusdt invoice amount")
		}
		invoice := string(fields["amount"])
		if !BEpusdtEqualInvoice(invoice, invoice) {
			return nil, errors.New("invalid BEpusdt invoice amount")
		}
		actual, ok := values["actual_amount"].(string)
		if !ok {
			if _, ok := values["actual_amount"].(float64); !ok {
				return nil, errors.New("invalid BEpusdt crypto amount")
			}
			actual = string(fields["actual_amount"])
		}
		paid, err := parseBEpusdtDecimal(actual)
		if err != nil || !paid.IsPositive() {
			return nil, errors.New("invalid BEpusdt crypto amount")
		}
		n.Status = payment.NotificationStatusSuccess
		n.Metadata = map[string]string{BEpusdtInvoiceMetadata: invoice}
		return n, nil
	default:
		return nil, errors.New("invalid BEpusdt notification status")
	}
}

// Keep monetary comparison exact and separate from the historical float64 signer.
func BEpusdtEqualInvoice(value, expected string) bool {
	a, err := parseBEpusdtDecimal(value)
	if err != nil || !a.IsPositive() || !a.Equal(a.Truncate(2)) {
		return false
	}
	b, err := parseBEpusdtDecimal(expected)
	return err == nil && a.Equal(b)
}

func parseBEpusdtDecimal(value string) (decimal.Decimal, error) {
	if len(value) == 0 || len(value) > 100 || strings.TrimSpace(value) != value {
		return decimal.Zero, errors.New("invalid BEpusdt decimal")
	}
	d, err := decimal.NewFromString(value)
	if err != nil || d.Exponent() < -100 || d.Exponent() > 100 {
		return decimal.Zero, errors.New("invalid BEpusdt decimal")
	}
	return d, nil
}

// decodeBEpusdtScalars retains raw number lexemes and checks for duplicate keys,
// unsupported compound values and ambiguous delimiters in the signing format.
func decodeBEpusdtScalars(raw string) (map[string]json.RawMessage, map[string]any, error) {
	invalid := errors.New("invalid BEpusdt notification JSON")
	d := json.NewDecoder(strings.NewReader(raw))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, nil, invalid
	}
	fields := map[string]json.RawMessage{}
	values := map[string]any{}
	for d.More() {
		t, err := d.Token()
		key, ok := t.(string)
		if err != nil || !ok || key == "" || strings.ContainsAny(key, "&=") {
			return nil, nil, invalid
		}
		if _, exists := fields[key]; exists {
			return nil, nil, invalid
		}
		var data json.RawMessage
		var value any
		if d.Decode(&data) != nil || json.Unmarshal(data, &value) != nil {
			return nil, nil, invalid
		}
		switch v := value.(type) {
		case string:
			if strings.Contains(v, "&") {
				return nil, nil, invalid
			}
		case nil, bool, float64:
		default:
			return nil, nil, invalid
		}
		fields[key], values[key] = data, value
	}
	if t, err := d.Token(); err != nil || t != json.Delim('}') {
		return nil, nil, invalid
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, nil, invalid
	}
	return fields, values, nil
}

func signBEpusdt(fields map[string]any, token string) string {
	keys := make([]string, 0, len(fields))
	for k, v := range fields {
		if k != "signature" && v != nil && v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, key := range keys {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(key)
		b.WriteByte('=')
		b.WriteString(fmt.Sprint(fields[key]))
	}
	sum := md5.Sum([]byte(strings.TrimRight(b.String(), "&") + token))
	return hex.EncodeToString(sum[:])
}
