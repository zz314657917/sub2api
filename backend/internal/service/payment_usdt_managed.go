package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	pi "github.com/Wei-Shaw/sub2api/ent/paymentproviderinstance"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/usdtgate"
)

type ManagedUSDT struct {
	Available      bool     `json:"available"`
	Configured     bool     `json:"configured"`
	Enabled        bool     `json:"enabled"`
	Ready          bool     `json:"ready"`
	Reason         string   `json:"reason"`
	Revision       string   `json:"revision"`
	GatewayOrigin  string   `json:"gateway_origin"`
	CallbackOrigin string   `json:"callback_origin"`
	ReturnOrigins  []string `json:"return_origins"`
	Network        string   `json:"network"`
	Address        string   `json:"address"`
	ProviderID     int64    `json:"provider_id,omitempty"`
}

type ManagedUSDTRequest struct {
	Revision        string   `json:"revision"`
	Enabled         *bool    `json:"enabled"`
	GatewayOrigin   string   `json:"gateway_origin"`
	CallbackOrigin  string   `json:"callback_origin"`
	ReturnOrigins   []string `json:"return_origins"`
	Network         string   `json:"network"`
	Address         string   `json:"address"`
	Confirmed       bool     `json:"usdt_only_confirmed"`
	ChangeConfirmed bool     `json:"address_change_confirmed"`
}

type managedUSDTGateway struct {
	credentials usdtgate.Credentials
	transport   http.RoundTripper
}

func (s *PaymentConfigService) managedClient() *managedUSDTGateway {
	if s.managedGateway != nil {
		return s.managedGateway
	}
	if os.Getenv("USDT_MANAGED") != "1" {
		return nil
	}
	c, err := usdtgate.ReadCredentials(usdtgate.SecretPath)
	if err != nil {
		return nil
	}
	return &managedUSDTGateway{credentials: c}
}

// USDTCheckoutSources restricts embedded cashiers to confirmed, enabled providers.
func (s *PaymentConfigService) USDTCheckoutSources(ctx context.Context) []string {
	instances, err := s.entClient.PaymentProviderInstance.Query().Where(pi.ProviderKeyEQ(payment.TypeBEpusdt), pi.Enabled(true)).All(ctx)
	if err != nil {
		return nil
	}
	var sources []string
	seen := map[string]bool{}
	for _, inst := range instances {
		cfg, err := s.decryptConfig(inst.Config)
		if err != nil || cfg["_usdtOnlyConfirmedGateway"] != cfg["gatewayUrl"] {
			continue
		}
		origin := usdtgate.Origin(cfg["gatewayUrl"])
		if origin != "" && !seen[origin] {
			sources = append(sources, origin+"/pay/checkout/")
			seen[origin] = true
		}
	}
	return sources
}

func isManagedUSDT(inst *dbent.PaymentProviderInstance) bool {
	return inst != nil && inst.ProviderKey == payment.TypeBEpusdt && strings.HasPrefix(inst.Config, usdtgate.ConfigPrefix)
}
func managedProtected() error {
	return infraerrors.Conflict("USDT_MANAGED_CONFLICT", "请在 USDT 托管设置中操作此实例")
}
func managedUnavailable() error {
	return infraerrors.ServiceUnavailable("USDT_MANAGED_UNAVAILABLE", usdtgate.ErrUnavailable.Error())
}
func managedConflict() error {
	return infraerrors.Conflict("USDT_MANAGED_CONFLICT", "设置已变更，请刷新后重试")
}
func managedInvalid() error {
	return infraerrors.BadRequest("USDT_MANAGED_INVALID", "请检查 HTTPS 域名、网络、收款地址及确认项")
}
func managedPending() error {
	return infraerrors.Conflict("USDT_MANAGED_PENDING", usdtgate.ErrPending.Error())
}

func (r ManagedUSDTRequest) config(token string) (map[string]string, error) {
	gateway, main := usdtgate.Origin(r.GatewayOrigin), usdtgate.Origin(r.CallbackOrigin)
	hostname := func(origin string) string {
		host, _, _ := strings.Cut(strings.TrimPrefix(origin, "https://"), ":")
		return host
	}
	if !r.Confirmed || gateway == "" || main == "" || hostname(gateway) == hostname(main) || r.ReturnOrigins == nil || len(r.ReturnOrigins) > 32 || !usdtgate.ValidAddress(r.Network, r.Address) {
		return nil, managedInvalid()
	}
	origins := []string{}
	seen := map[string]bool{main: true}
	for _, raw := range r.ReturnOrigins {
		o := usdtgate.Origin(raw)
		if o == "" || hostname(o) == hostname(gateway) {
			return nil, managedInvalid()
		}
		if !seen[o] {
			origins = append(origins, o)
			seen[o] = true
		}
	}
	return map[string]string{"managed": "1", "gatewayUrl": gateway, "notifyUrl": main + usdtgate.CallbackPath, "returnOrigins": strings.Join(origins, ","), "network": r.Network, "address": r.Address, "apiToken": token, "_usdtOnlyConfirmedGateway": gateway}, nil
}

// One admin session exists per gateway. Take this same transaction-scoped
// lock before the order reservation, including when an instance was selected
// before a concurrent disable/address change. SQLite tests serialize locally.
var managedLocal sync.Mutex

func managedLock(ctx context.Context, tx *dbent.Tx) error {
	d := tx.Client().Driver()
	if d.Dialect() != dialect.Postgres {
		return nil
	}
	var rows entsql.Rows
	if err := d.Query(ctx, "SELECT pg_advisory_xact_lock($1)", []any{int64(0x555344544245)}, &rows); err != nil {
		return err
	}
	return rows.Close()
}

func (s *PaymentConfigService) withManualUSDTLock(ctx context.Context, save func(*PaymentConfigService) (*dbent.PaymentProviderInstance, error)) (*dbent.PaymentProviderInstance, error) {
	managedLocal.Lock()
	defer managedLocal.Unlock()
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = managedLock(ctx, tx); err != nil {
		return nil, managedUnavailable()
	}
	exists, err := tx.PaymentProviderInstance.Query().Where(pi.ProviderKeyEQ(payment.TypeBEpusdt), pi.Enabled(true), pi.ConfigHasPrefix(usdtgate.ConfigPrefix)).Exist(ctx)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, infraerrors.Conflict("USDT_MANAGED_MODE_CONFLICT", "请先停用托管钱包，再启用手动 BEpusdt 实例")
	}
	scoped := *s
	scoped.entClient = tx.Client()
	instance, err := save(&scoped)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return instance.Unwrap(), nil
}

func (s *PaymentConfigService) lockManagedOrder(ctx context.Context, tx *dbent.Tx, sel *payment.InstanceSelection, raw string) error {
	if _, err := usdtgate.ReturnURL(sel.Config, raw); err != nil {
		return infraerrors.BadRequest("INVALID_RETURN_URL", "请从已授权的 HTTPS 站点发起充值")
	}
	if err := managedLock(ctx, tx); err != nil {
		return managedUnavailable()
	}
	id, err := strconv.ParseInt(sel.InstanceID, 10, 64)
	if err != nil {
		return managedUnavailable()
	}
	current, err := tx.PaymentProviderInstance.Get(ctx, id)
	if err != nil || !isManagedUSDT(current) || !current.Enabled {
		return managedUnavailable()
	}
	config, _ := s.decryptConfig(current.Config)
	for k, v := range config {
		if sel.Config[k] != v {
			return managedUnavailable()
		}
	}
	g := s.managedClient()
	if g == nil || config["managed"] != "1" || config["apiToken"] != g.credentials.Token {
		return managedUnavailable()
	}
	return nil
}

// Reservation commits before dispatch. A local cancellation can remove the
// pending-order guard in between, so serialize dispatch with wallet changes.
func (s *PaymentConfigService) createManagedPayment(ctx context.Context, orderID int64, sel *payment.InstanceSelection, prov payment.Provider, req payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	managedLocal.Lock()
	defer managedLocal.Unlock()
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, managedUnavailable()
	}
	defer tx.Rollback()
	if err := s.lockManagedOrder(ctx, tx, sel, req.ReturnURL); err != nil {
		return nil, err
	}
	g := s.managedClient()
	if g == nil || g.credentials.Token != sel.Config["apiToken"] || usdtgate.Sync(ctx, g.credentials, sel.Config, false, g.transport) != nil {
		return nil, managedUnavailable()
	}
	pending, err := tx.PaymentOrder.Query().Where(
		paymentorder.IDEQ(orderID), paymentorder.OutTradeNoEQ(req.OrderID),
		paymentorder.ProviderInstanceIDEQ(sel.InstanceID), paymentorder.StatusEQ(OrderStatusPending),
		paymentorder.PaymentTradeNoEQ(""),
	).Exist(ctx)
	if err != nil || !pending {
		return nil, managedUnavailable()
	}
	return prov.CreatePayment(ctx, req)
}

func (s *PaymentConfigService) managedState(inst *dbent.PaymentProviderInstance, g *managedUSDTGateway) (*ManagedUSDT, map[string]string) {
	state := &ManagedUSDT{Revision: "0", ReturnOrigins: []string{}, Network: "trc20", Available: g != nil && len(s.encryptionKey) == payment.AES256KeySize}
	if !state.Available {
		state.Reason = usdtgate.ErrUnavailable.Error()
	}
	if inst == nil {
		return state, nil
	}
	state.Configured = true
	state.ProviderID = inst.ID
	state.Enabled = inst.Enabled
	state.Revision = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d/%t/%s", inst.ID, inst.Enabled, inst.Config))))
	cfg, _ := s.decryptConfig(inst.Config)
	if cfg["managed"] != "1" || g != nil && g.credentials.Token != cfg["apiToken"] {
		state.Available = false
		state.Reason = "托管凭据不匹配，请恢复原密钥和数据卷"
		return state, nil
	}
	state.GatewayOrigin = cfg["gatewayUrl"]
	state.CallbackOrigin = strings.TrimSuffix(cfg["notifyUrl"], usdtgate.CallbackPath)
	if cfg["returnOrigins"] != "" {
		state.ReturnOrigins = strings.Split(cfg["returnOrigins"], ",")
	}
	state.Network = cfg["network"]
	state.Address = cfg["address"]
	return state, cfg
}

// ManagedUSDT serializes POST-login inspection and writes across replicas. A
// disable only needs the public revision, never the gateway or decryption key.
func (s *PaymentConfigService) ManagedUSDT(ctx context.Context, req *ManagedUSDTRequest) (*ManagedUSDT, error) {
	managedLocal.Lock()
	defer managedLocal.Unlock()
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, managedUnavailable()
	}
	defer tx.Rollback()
	if err = managedLock(ctx, tx); err != nil {
		return nil, managedUnavailable()
	}
	inst, err := tx.PaymentProviderInstance.Query().Where(pi.ProviderKeyEQ(payment.TypeBEpusdt), pi.ConfigHasPrefix(usdtgate.ConfigPrefix)).Only(ctx)
	if err != nil && !dbent.IsNotFound(err) {
		return nil, managedUnavailable()
	}
	g := s.managedClient()
	state, old := s.managedState(inst, g)
	if req == nil {
		if state.Available {
			if err = usdtgate.Sync(ctx, g.credentials, old, false, g.transport); err != nil {
				state.Reason = usdtgate.ErrUnavailable.Error()
			} else if inst != nil {
				state.Ready = true
			} else {
				state.Reason = "请先配置专用收款钱包"
			}
		}
		return state, nil
	}
	if req.Enabled == nil || req.Revision == "" {
		return nil, managedInvalid()
	}
	if req.Revision != state.Revision {
		return nil, managedConflict()
	}
	if !*req.Enabled {
		if inst == nil || !inst.Enabled {
			return state, nil
		}
		inst, err = tx.PaymentProviderInstance.UpdateOne(inst).SetEnabled(false).Save(ctx)
		if err != nil || tx.Commit() != nil {
			return nil, managedUnavailable()
		}
		state, _ = s.managedState(inst, g)
		return state, nil
	}
	if !state.Available {
		return nil, managedUnavailable()
	}
	cfg, err := req.config(g.credentials.Token)
	if err != nil {
		return nil, err
	}
	if inst != nil && (state.Address != cfg["address"] || state.Network != cfg["network"]) && !req.ChangeConfirmed {
		return nil, managedInvalid()
	}
	if inst != nil {
		pending, err := tx.PaymentOrder.Query().Where(paymentorder.ProviderInstanceIDEQ(strconv.FormatInt(inst.ID, 10)), paymentorder.StatusIn(pendingOrderStatuses...)).Exist(ctx)
		if err != nil {
			return nil, managedUnavailable()
		}
		if pending {
			return nil, managedPending()
		}
	}
	other, err := tx.PaymentProviderInstance.Query().Where(pi.ProviderKeyEQ(payment.TypeBEpusdt), pi.Enabled(true), pi.IDNEQ(state.ProviderID)).Exist(ctx)
	if err != nil {
		return nil, managedUnavailable()
	}
	if other {
		return nil, infraerrors.Conflict("USDT_MANAGED_MODE_CONFLICT", "请先停用手动 BEpusdt 实例，再启用托管钱包")
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return nil, managedUnavailable()
	}
	encrypted, err := payment.Encrypt(string(data), s.encryptionKey)
	if err != nil {
		return nil, managedUnavailable()
	}
	// No enabled configuration is ever written before readback. If upstream
	// partially applied, leave the previous binding disabled, allowing a retry.
	if err = usdtgate.Sync(ctx, g.credentials, cfg, true, g.transport); err != nil {
		if errors.Is(err, usdtgate.ErrPending) {
			return nil, managedPending()
		}
		if inst != nil && inst.Enabled {
			if _, e := tx.PaymentProviderInstance.UpdateOne(inst).SetEnabled(false).Save(ctx); e == nil {
				_ = tx.Commit()
			}
		}
		return nil, managedUnavailable()
	}
	stored := usdtgate.ConfigPrefix + encrypted
	if inst == nil {
		inst, err = tx.PaymentProviderInstance.Create().SetProviderKey(payment.TypeBEpusdt).SetName("USDT (托管)").SetConfig(stored).SetSupportedTypes(payment.TypeUSDT).SetPaymentMode("redirect").SetEnabled(true).SetRefundEnabled(false).SetAllowUserRefund(false).Save(ctx)
	} else {
		inst, err = tx.PaymentProviderInstance.UpdateOne(inst).SetConfig(stored).SetEnabled(true).Save(ctx)
	}
	if err != nil || tx.Commit() != nil {
		return nil, managedUnavailable()
	}
	state, _ = s.managedState(inst, g)
	state.Ready = true
	return state, nil
}
