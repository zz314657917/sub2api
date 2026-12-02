package service

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"
)

type apimartBalance struct {
	Success       bool     `json:"success"`
	RemainCredits *float64 `json:"remain_credits"`
	Unlimited     bool     `json:"unlimited_quota"`
}

func (c *APIMartBillingClient) balance(ctx context.Context, a *Account, path string) (*apimartBalance, error) {
	var b apimartBalance
	if err := c.get(ctx, a, path, nil, &b); err != nil {
		return nil, err
	}
	// *_balance is deployment-unit dependent; *_credits has an explicit unit.
	if !b.Success || b.RemainCredits == nil || b.Unlimited && (path != "/v1/balance" || *b.RemainCredits != -1) || !b.Unlimited && *b.RemainCredits < 0 {
		return nil, errors.New("invalid APIMart balance")
	}
	return &b, nil
}
func (c *APIMartBillingClient) usageUSD(ctx context.Context, a *Account, start, end time.Time) (float64, error) {
	var response struct {
		Success *bool `json:"success"`
		Data    struct {
			Total struct {
				CostUSD *float64 `json:"cost_usd"`
			} `json:"total"`
		} `json:"data"`
	}
	q := url.Values{"scope": {"key"}, "group_by": {"none"}, "start": {start.Format(time.RFC3339)}, "end": {end.Format(time.RFC3339)}}
	if err := c.get(ctx, a, "/v1/usage", q, &response); err != nil {
		return 0, err
	}
	usd := response.Data.Total.CostUSD
	if response.Success != nil && !*response.Success || usd == nil || *usd < 0 {
		return 0, errors.New("invalid APIMart usage total")
	}
	return *usd, nil
}

func (s *UpstreamBillingProbeService) probeAPIMartAccount(ctx context.Context, a *Account, now time.Time, interval int) (*UpstreamBillingProbeSnapshot, error) {
	client := NewAPIMartBillingClient(s.accountTestService.httpUpstream)
	start := now.Add(-24 * time.Hour)
	data := map[string]any{"object": "apimart.account_billing"}
	previous := decodeUpstreamBillingProbeSnapshot(a.Extra)
	var prev map[string]any
	if previous != nil && previous.Data["object"] == "apimart.account_billing" {
		prev = previous.Data
	}
	// Each source has its own last success. A failed read never fabricates a zero or erases a good reading.
	failed := false
	keep := func(fields ...string) {
		failed = true
		for _, f := range fields {
			if v, ok := prev[f]; ok {
				data[f] = v
			}
		}
	}
	if key, err := client.balance(ctx, a, "/v1/balance"); err == nil {
		data["key_unlimited"] = key.Unlimited
		if !key.Unlimited {
			data["key_balance_credits"] = *key.RemainCredits
		}
		data["key_observed_at"] = now
	} else {
		keep("key_unlimited", "key_balance_credits", "key_observed_at")
	}
	if acct, err := client.balance(ctx, a, "/v1/user/balance"); err == nil {
		data["account_balance_credits"] = *acct.RemainCredits
		data["account_observed_at"] = now
	} else {
		keep("account_balance_credits", "account_observed_at")
	}
	if usd, err := client.usageUSD(ctx, a, start, now); err == nil {
		data["usage_usd"] = usd
		data["usage_start"] = start
		data["usage_end"] = now
	} else {
		keep("usage_usd", "usage_start", "usage_end")
	}
	snapshot := &UpstreamBillingProbeSnapshot{Status: UpstreamBillingProbeStatusOK, Data: data, ReceivedAt: probeTimePtr(now), FreshUntil: probeTimePtr(now.Add(2 * time.Duration(interval) * time.Minute)), LastAttemptAt: now, NextProbeAt: now.Add(nextProbeDelay(interval, 0)), HTTPStatus: http.StatusOK}
	if failed {
		snapshot.Status = UpstreamBillingProbeStatusFailed
		snapshot.LastError = "apimart_report_unavailable"
		snapshot.HTTPStatus = 0
		snapshot.FailureCount = 1
		if previous != nil {
			snapshot.FailureCount += previous.FailureCount
		}
	}
	if err := s.updateSnapshot(ctx, a, snapshot, nil); err != nil {
		return nil, err
	}
	return snapshot, nil
}

func (s *UpstreamBillingProbeService) ListAPIMartActuals(ctx context.Context, id, before int64, limit int) ([]APIMartAdminRow, error) {
	if s == nil {
		return nil, ErrUpstreamBillingProbeUnavailable
	}
	reader, ok := s.accountRepo.(APIMartAdminReader)
	if !ok {
		return nil, ErrUpstreamBillingProbeUnavailable
	}
	return reader.ListAPIMartActuals(ctx, id, before, limit)
}
