package usdtgate

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"time"
)

// BEpusdt has one active admin token. The caller serializes sessions, including
// reads. Cookies and Authorization live only in this short-lived client.
type session struct {
	client *http.Client
	auth   string
}

func PrivateClient() *http.Client {
	return &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func login(ctx context.Context, c Credentials, transport http.RoundTripper) (*session, error) {
	s := &session{client: PrivateClient()}
	if transport != nil {
		s.client.Transport = transport
	}
	s.client.Jar, _ = cookiejar.New(nil)
	entry, err := http.NewRequestWithContext(ctx, http.MethodGet, PrivateOrigin+c.Secure, nil)
	if err != nil {
		return nil, ErrUnavailable
	}
	response, err := s.client.Do(entry)
	if err != nil {
		return nil, ErrUnavailable
	}
	response.Body.Close()
	if response.StatusCode != 302 || response.Header.Get("Location") != "/#/login" || len(s.client.Jar.Cookies(entry.URL)) == 0 {
		return nil, ErrUnavailable
	}
	var data struct {
		Token string `json:"token"`
	}
	if _, err = s.post(ctx, "/api/auth/login", map[string]string{"username": c.Username, "password": c.Password}, &data); err != nil || data.Token == "" {
		return nil, ErrUnavailable
	}
	s.auth = data.Token
	return s, nil
}

func (s *session) post(ctx context.Context, path string, payload, out any) (int, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, ErrUnavailable
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, PrivateOrigin+path, bytes.NewReader(data))
	if err != nil {
		return 0, ErrUnavailable
	}
	r.Header.Set("Content-Type", "application/json")
	if s.auth != "" {
		r.Header.Set("Authorization", s.auth)
	}
	resp, err := s.client.Do(r)
	if err != nil {
		return 0, ErrUnavailable
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20+1))
	var envelope struct {
		Code  int             `json:"code"`
		Data  json.RawMessage `json:"data"`
		Total int             `json:"total"`
	}
	if err != nil || len(raw) > 1<<20 || resp.StatusCode != 200 || json.Unmarshal(raw, &envelope) != nil || envelope.Code != 200 {
		return 0, ErrUnavailable
	}
	if out != nil && (bytes.Equal(envelope.Data, []byte("null")) || json.Unmarshal(envelope.Data, out) != nil) {
		return 0, ErrUnavailable
	}
	return envelope.Total, nil
}

const walletName = "sub2api-managed-v1"

type wallet struct {
	ID          int64  `json:"id,omitempty"`
	Name        string `json:"name"`
	Status      int    `json:"status"`
	Address     string `json:"address"`
	TradeType   string `json:"trade_type"`
	OtherNotify int    `json:"other_notify"`
	MatchAddr   string `json:"match_addr,omitempty"`
}

func (s *session) inspect(ctx context.Context, c Credentials) (wallet, string, error) {
	var conf map[string]string
	_, err := s.post(ctx, "/api/conf/gets", map[string]any{"keys": []string{"api_auth_token", "api_app_uri", "system_install_lock", "payment_checkout"}}, &conf)
	if _, ok := conf["api_app_uri"]; !ok || err != nil || conf["system_install_lock"] != "1" || conf["api_auth_token"] != c.Token || conf["payment_checkout"] != "official" {
		return wallet{}, "", ErrUnavailable
	}
	var wallets []wallet
	total, err := s.post(ctx, "/api/wallet/list", map[string]any{"page": 1, "size": 2, "sort": "asc"}, &wallets)
	if err != nil || total != len(wallets) || total > 1 {
		return wallet{}, "", ErrUnavailable
	}
	if total == 0 {
		return wallet{}, conf["api_app_uri"], nil
	}
	w := wallets[0]
	match := w.Address
	if w.TradeType != "usdt.trc20" {
		match = strings.ToLower(match)
	}
	if w.ID <= 0 || w.Status != 1 || w.OtherNotify != 0 || w.Name != walletName || !strings.HasPrefix(w.TradeType, "usdt.") || !ValidAddress(strings.TrimPrefix(w.TradeType, "usdt."), w.Address) || w.MatchAddr != match {
		return wallet{}, "", ErrUnavailable
	}
	return w, conf["api_app_uri"], nil
}

// Sync never touches an unrelated wallet, resets a token, creates an order,
// or accepts an upstream acknowledgement without an independent readback.
func Sync(ctx context.Context, c Credentials, cfg map[string]string, write bool, transport http.RoundTripper) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	s, err := login(ctx, c, transport)
	if err != nil {
		return err
	}
	current, origin, err := s.inspect(ctx, c)
	if err != nil {
		return err
	}
	if cfg == nil {
		if current.ID != 0 || origin != "" {
			return ErrUnavailable
		}
		return nil
	}
	target := wallet{ID: current.ID, Name: walletName, Status: 1, TradeType: "usdt." + cfg["network"], Address: cfg["address"]}
	matches := func(w wallet, uri string) bool {
		return w.ID > 0 && w.Address == target.Address && w.TradeType == target.TradeType && uri == cfg["gatewayUrl"]
	}
	if matches(current, origin) {
		return nil
	}
	if !write {
		return ErrUnavailable
	}
	for _, status := range []int{1, 5} {
		var orders []json.RawMessage
		total, err := s.post(ctx, "/api/order/list", map[string]any{"page": 1, "size": 1, "sort": "asc", "status": status}, &orders)
		if err != nil || total < 0 {
			return ErrUnavailable
		}
		if total != 0 || len(orders) > 0 {
			return ErrPending
		}
	}
	if origin != cfg["gatewayUrl"] {
		if _, err = s.post(ctx, "/api/conf/set", map[string]string{"key": "api_app_uri", "value": cfg["gatewayUrl"]}, nil); err != nil {
			return err
		}
	}
	if current.Address != target.Address || current.TradeType != target.TradeType {
		path := "/api/wallet/add"
		if current.ID != 0 {
			path = "/api/wallet/mod"
		}
		if _, err = s.post(ctx, path, target, nil); err != nil {
			return err
		}
	}
	after, uri, err := s.inspect(ctx, c)
	if err != nil || !matches(after, uri) || current.ID != 0 && after.ID != current.ID {
		return ErrUnavailable
	}
	return nil
}
