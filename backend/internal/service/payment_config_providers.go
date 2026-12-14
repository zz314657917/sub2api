package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/ent/paymentproviderinstance"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/usdtgate"
)

// validateProviderConfig runs the provider's constructor to surface config-level
// errors at save time (e.g. wxpay missing certSerial), instead of only failing
// when an order is created. Returns the structured ApplicationError from the
// constructor so the frontend i18n layer can localize it.
//
// Only validates enabled instances — a disabled instance may be a half-filled
// draft the admin will complete later.
func (s *PaymentConfigService) validateProviderConfig(providerKey string, config map[string]string) error {
	_, err := provider.CreateProvider(providerKey, "_validate_", config)
	return err
}

// --- Provider Instance CRUD ---

func (s *PaymentConfigService) ListProviderInstances(ctx context.Context) ([]*dbent.PaymentProviderInstance, error) {
	return s.entClient.PaymentProviderInstance.Query().Order(paymentproviderinstance.BySortOrder()).All(ctx)
}

// ProviderInstanceResponse is the API response for a provider instance.
type ProviderInstanceResponse struct {
	Managed         bool              `json:"managed,omitempty"`
	ID              int64             `json:"id"`
	ProviderKey     string            `json:"provider_key"`
	Name            string            `json:"name"`
	Config          map[string]string `json:"config"`
	SupportedTypes  []string          `json:"supported_types"`
	Limits          string            `json:"limits"`
	Enabled         bool              `json:"enabled"`
	RefundEnabled   bool              `json:"refund_enabled"`
	AllowUserRefund bool              `json:"allow_user_refund"`
	SortOrder       int               `json:"sort_order"`
	PaymentMode     string            `json:"payment_mode"`
}

// ListProviderInstancesWithConfig returns provider instances with decrypted config.
func (s *PaymentConfigService) ListProviderInstancesWithConfig(ctx context.Context) ([]ProviderInstanceResponse, error) {
	instances, err := s.entClient.PaymentProviderInstance.Query().
		Order(paymentproviderinstance.BySortOrder()).All(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]ProviderInstanceResponse, 0, len(instances))
	for _, inst := range instances {
		resp, err := s.ProviderResponse(inst)
		if err != nil {
			return nil, fmt.Errorf("decrypt config for instance %d: %w", inst.ID, err)
		}
		result = append(result, resp)
	}
	return result, nil
}

// ProviderResponse builds the admin DTO without secrets or ciphertext.
func (s *PaymentConfigService) ProviderResponse(inst *dbent.PaymentProviderInstance) (ProviderInstanceResponse, error) {
	cfg, err := s.decryptAndMaskConfig(inst.ProviderKey, inst.Config)
	managed := isManagedUSDT(inst)
	if managed {
		cfg = map[string]string{}
	}
	return ProviderInstanceResponse{Managed: managed,
		ID: inst.ID, ProviderKey: inst.ProviderKey, Name: inst.Name, Config: cfg,
		SupportedTypes: splitTypes(inst.SupportedTypes), Limits: inst.Limits,
		Enabled: inst.Enabled, RefundEnabled: inst.RefundEnabled, AllowUserRefund: inst.AllowUserRefund,
		SortOrder: inst.SortOrder, PaymentMode: inst.PaymentMode,
	}, err
}

// decryptAndMaskConfig returns the stored config with sensitive fields omitted.
// Admin UIs display masked placeholders for these; the raw values never leave
// the server. Callers that need the full config (e.g. payment runtime) must
// use decryptConfig directly.
func (s *PaymentConfigService) decryptAndMaskConfig(providerKey, encrypted string) (map[string]string, error) {
	cfg, err := s.decryptConfig(encrypted)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, nil
	}
	masked := make(map[string]string, len(cfg))
	for k, v := range cfg {
		if providerKey == payment.TypeBEpusdt && (k == "usdtOnlyConfirmed" || k == "_usdtOnlyConfirmedGateway") {
			continue
		}
		if isSensitiveProviderConfigField(providerKey, k) {
			continue
		}
		masked[k] = v
	}
	return masked, nil
}

// pendingOrderStatuses are order statuses considered "in progress".
var pendingOrderStatuses = []string{
	payment.OrderStatusPending,
	payment.OrderStatusPaid,
	payment.OrderStatusRecharging,
}

// providerSensitiveConfigFields is the authoritative list of config keys that
// are treated as secrets per provider. Must stay in sync with the frontend
// definition at frontend/src/components/payment/providerConfig.ts
// (PROVIDER_CONFIG_FIELDS, fields with sensitive: true).
//
// Key matching is case-insensitive. Non-listed keys (e.g. appId, notifyUrl,
// stripe publishableKey) are returned in plaintext by the admin GET API.
var providerSensitiveConfigFields = map[string]map[string]struct{}{
	payment.TypeEasyPay:   {"pkey": {}},
	payment.TypeAlipay:    {"privatekey": {}, "publickey": {}, "alipaypublickey": {}},
	payment.TypeWxpay:     {"privatekey": {}, "apiv3key": {}, "publickey": {}},
	payment.TypeStripe:    {"secretkey": {}, "webhooksecret": {}},
	payment.TypeAirwallex: {"apikey": {}, "webhooksecret": {}},
	payment.TypeBEpusdt:   {"apitoken": {}}, // BEpusdt only accepts this credential key.
}

// providerPendingOrderProtectedConfigFields lists config keys that cannot be
// changed while the instance has in-progress orders. This includes secrets plus
// all provider identity fields that are snapshotted into orders or used by
// webhook/refund verification.
var providerPendingOrderProtectedConfigFields = map[string]map[string]struct{}{
	payment.TypeEasyPay:   {"pkey": {}, "pid": {}},
	payment.TypeAlipay:    {"privatekey": {}, "publickey": {}, "alipaypublickey": {}, "appid": {}},
	payment.TypeWxpay:     {"privatekey": {}, "apiv3key": {}, "publickey": {}, "appid": {}, "mpappid": {}, "mchid": {}, "publickeyid": {}, "certserial": {}},
	payment.TypeStripe:    {"secretkey": {}, "webhooksecret": {}, "currency": {}},
	payment.TypeAirwallex: {"clientid": {}, "apikey": {}, "webhooksecret": {}, "apibase": {}, "accountid": {}, "currency": {}},
}

func isSensitiveProviderConfigField(providerKey, fieldName string) bool {
	fields, ok := providerSensitiveConfigFields[providerKey]
	if !ok {
		return false
	}
	_, found := fields[strings.ToLower(fieldName)]
	return found
}

func hasPendingOrderProtectedConfigChange(providerKey string, currentConfig, nextConfig map[string]string) bool {
	fields, ok := providerPendingOrderProtectedConfigFields[providerKey]
	if !ok {
		return false
	}
	for fieldName := range fields {
		if providerConfigFieldValue(currentConfig, fieldName) != providerConfigFieldValue(nextConfig, fieldName) {
			return true
		}
	}
	return false
}

func providerConfigFieldValue(config map[string]string, fieldName string) string {
	for key, value := range config {
		if strings.EqualFold(key, fieldName) {
			return value
		}
	}
	return ""
}

func (s *PaymentConfigService) countPendingOrders(ctx context.Context, providerInstanceID int64) (int, error) {
	return s.entClient.PaymentOrder.Query().
		Where(
			paymentorder.ProviderInstanceIDEQ(strconv.FormatInt(providerInstanceID, 10)),
			paymentorder.StatusIn(pendingOrderStatuses...),
		).Count(ctx)
}

func (s *PaymentConfigService) countPendingOrdersByPlan(ctx context.Context, planID int64) (int, error) {
	return s.entClient.PaymentOrder.Query().
		Where(
			paymentorder.PlanIDEQ(planID),
			paymentorder.StatusIn(pendingOrderStatuses...),
		).Count(ctx)
}

var validProviderKeys = map[string]bool{
	payment.TypeEasyPay: true, payment.TypeAlipay: true, payment.TypeWxpay: true, payment.TypeStripe: true, payment.TypeAirwallex: true, payment.TypeBEpusdt: true,
}

func (s *PaymentConfigService) CreateProviderInstance(ctx context.Context, req CreateProviderInstanceRequest) (*dbent.PaymentProviderInstance, error) {
	if req.ProviderKey == payment.TypeBEpusdt && req.Enabled {
		return s.withManualUSDTLock(ctx, func(sc *PaymentConfigService) (*dbent.PaymentProviderInstance, error) {
			return sc.createProviderInstance(ctx, req)
		})
	}
	return s.createProviderInstance(ctx, req)
}

func (s *PaymentConfigService) createProviderInstance(ctx context.Context, req CreateProviderInstanceRequest) (*dbent.PaymentProviderInstance, error) {
	typesStr := joinTypes(req.SupportedTypes)
	if err := validateProviderRequest(req.ProviderKey, req.Name, typesStr); err != nil {
		return nil, err
	}
	if err := s.validateVisibleMethodEnablementConflicts(ctx, 0, req.ProviderKey, typesStr, req.Enabled); err != nil {
		return nil, err
	}
	if req.ProviderKey == payment.TypeBEpusdt {
		config := cloneProviderConfig(req.Config)
		if config == nil {
			config = map[string]string{}
		}
		confirmed := config["usdtOnlyConfirmed"] == "true"
		delete(config, "usdtOnlyConfirmed")
		// The server-owned binding can never be supplied or overwritten by an admin client.
		delete(config, "_usdtOnlyConfirmedGateway")
		if req.Enabled && !confirmed {
			return nil, infraerrors.BadRequest("USDT_ONLY_CONFIRMATION_REQUIRED", "confirm this dedicated gateway instance only accepts USDT")
		}
		if req.Enabled && confirmed {
			config["_usdtOnlyConfirmedGateway"] = config["gatewayUrl"]
		}
		req.Config = config
	}
	if req.Enabled {
		if err := s.validateProviderConfig(req.ProviderKey, req.Config); err != nil {
			return nil, err
		}
	}
	if req.ProviderKey == payment.TypeBEpusdt {
		if req.RefundEnabled || req.AllowUserRefund {
			return nil, infraerrors.BadRequest("BEPUSDT_MANUAL_REFUND", "BEpusdt refunds are manual")
		}
		req.PaymentMode = "redirect"
	}
	enc, err := s.encodeProviderConfig(req.ProviderKey, req.Config)
	if err != nil {
		return nil, err
	}
	allowUserRefund := req.AllowUserRefund && req.RefundEnabled
	return s.entClient.PaymentProviderInstance.Create().
		SetProviderKey(req.ProviderKey).SetName(req.Name).SetConfig(enc).
		SetSupportedTypes(typesStr).SetEnabled(req.Enabled).SetPaymentMode(req.PaymentMode).
		SetSortOrder(req.SortOrder).SetLimits(req.Limits).SetRefundEnabled(req.RefundEnabled).
		SetAllowUserRefund(allowUserRefund).
		Save(ctx)
}

func validateProviderRequest(providerKey, name, supportedTypes string) error {
	if strings.TrimSpace(name) == "" {
		return infraerrors.BadRequest("VALIDATION_ERROR", "provider name is required")
	}
	if !validProviderKeys[providerKey] {
		return infraerrors.BadRequest("VALIDATION_ERROR", fmt.Sprintf("invalid provider key: %s", providerKey))
	}
	return validateProviderMethodMapping(providerKey, supportedTypes)
}

func validateProviderMethodMapping(providerKey, supportedTypes string) error {
	if providerKey == payment.TypeBEpusdt && supportedTypes != payment.TypeUSDT {
		return infraerrors.BadRequest("INVALID_PAYMENT_METHOD", "BEpusdt must use only the USDT payment method")
	}
	for _, method := range splitTypes(supportedTypes) {
		if strings.EqualFold(method, payment.TypeBEpusdt) || (strings.EqualFold(method, payment.TypeUSDT) && providerKey != payment.TypeBEpusdt) {
			return infraerrors.BadRequest("INVALID_PAYMENT_METHOD", "USDT must use the BEpusdt provider")
		}
	}
	return nil
}

// UpdateProviderInstance updates a provider instance by ID (patch semantics).
// NOTE: This function exceeds 30 lines due to per-field nil-check patch update
// boilerplate and pending-order safety checks.
func (s *PaymentConfigService) UpdateProviderInstance(ctx context.Context, id int64, req UpdateProviderInstanceRequest) (*dbent.PaymentProviderInstance, error) {
	current, err := s.entClient.PaymentProviderInstance.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("load provider instance: %w", err)
	}
	if isManagedUSDT(current) {
		return nil, managedProtected()
	}
	if current.ProviderKey == payment.TypeBEpusdt && req.Enabled != nil && *req.Enabled {
		return s.withManualUSDTLock(ctx, func(sc *PaymentConfigService) (*dbent.PaymentProviderInstance, error) {
			return sc.updateProviderInstance(ctx, id, req, current)
		})
	}
	return s.updateProviderInstance(ctx, id, req, current)
}

func (s *PaymentConfigService) updateProviderInstance(ctx context.Context, id int64, req UpdateProviderInstanceRequest, current *dbent.PaymentProviderInstance) (*dbent.PaymentProviderInstance, error) {
	var err error
	var pendingOrderCount *int
	getPendingOrderCount := func() (int, error) {
		if pendingOrderCount != nil {
			return *pendingOrderCount, nil
		}
		count, err := s.countPendingOrders(ctx, id)
		if err != nil {
			return 0, fmt.Errorf("check pending orders: %w", err)
		}
		pendingOrderCount = &count
		return count, nil
	}
	nextEnabled := current.Enabled
	if req.Enabled != nil {
		nextEnabled = *req.Enabled
	}
	nextSupportedTypes := current.SupportedTypes
	if req.SupportedTypes != nil {
		nextSupportedTypes = joinTypes(req.SupportedTypes)
	}
	if err := validateProviderMethodMapping(current.ProviderKey, nextSupportedTypes); err != nil {
		return nil, err
	}
	beConfirmed := false
	var mergedConfig map[string]string
	var currentConfig map[string]string
	pureDisable := current.ProviderKey == payment.TypeBEpusdt && req.Enabled != nil && !*req.Enabled && req.Config == nil && req.SupportedTypes == nil && req.RefundEnabled == nil && req.AllowUserRefund == nil
	if current.ProviderKey == payment.TypeBEpusdt {
		config := cloneProviderConfig(req.Config)
		beConfirmed = config != nil && config["usdtOnlyConfirmed"] == "true"
		delete(config, "usdtOnlyConfirmed")
		delete(config, "_usdtOnlyConfirmedGateway")
		req.Config = config
		if !pureDisable {
			currentConfig, err = s.decryptConfig(current.Config)
			if err != nil {
				return nil, fmt.Errorf("decrypt existing config: %w", err)
			}
			if currentConfig == nil {
				currentConfig = map[string]string{}
			}
			if req.Config != nil {
				mergedConfig = cloneProviderConfig(currentConfig)
				for key, value := range req.Config {
					if isSensitiveProviderConfigField(current.ProviderKey, key) && (value == "" || strings.Trim(value, "*•") == "") {
						continue
					}
					mergedConfig[key] = value
				}
			}
		}
		if (req.RefundEnabled != nil && *req.RefundEnabled) || (req.AllowUserRefund != nil && *req.AllowUserRefund) {
			return nil, infraerrors.BadRequest("BEPUSDT_MANUAL_REFUND", "BEpusdt refunds are manual")
		}
		mode := "redirect"
		req.PaymentMode = &mode
	}
	if current.ProviderKey == payment.TypeBEpusdt && nextEnabled {
		if currentConfig == nil {
			currentConfig, err = s.decryptConfig(current.Config)
			if err != nil {
				return nil, fmt.Errorf("decrypt existing config: %w", err)
			}
			if currentConfig == nil {
				currentConfig = map[string]string{}
			}
		}
		if mergedConfig == nil && !current.Enabled {
			mergedConfig = cloneProviderConfig(currentConfig)
		}
		targetGateway := currentConfig["gatewayUrl"]
		gatewayChanged := false
		if mergedConfig != nil {
			targetGateway = mergedConfig["gatewayUrl"]
			gatewayChanged = currentConfig["gatewayUrl"] != targetGateway
		}
		needsConfirmation := !current.Enabled || gatewayChanged || currentConfig["_usdtOnlyConfirmedGateway"] != targetGateway
		if needsConfirmation && !beConfirmed {
			return nil, infraerrors.BadRequest("USDT_ONLY_CONFIRMATION_REQUIRED", "confirm this dedicated gateway instance only accepts USDT")
		}
		if beConfirmed {
			if mergedConfig == nil {
				mergedConfig = cloneProviderConfig(currentConfig)
			}
			mergedConfig["_usdtOnlyConfirmedGateway"] = mergedConfig["gatewayUrl"]
		}
	} else if current.ProviderKey == payment.TypeBEpusdt && mergedConfig != nil && currentConfig != nil && currentConfig["gatewayUrl"] != mergedConfig["gatewayUrl"] {
		delete(mergedConfig, "_usdtOnlyConfirmedGateway")
	}
	if err := s.validateVisibleMethodEnablementConflicts(ctx, id, current.ProviderKey, nextSupportedTypes, nextEnabled); err != nil {
		return nil, err
	}
	if current.ProviderKey != payment.TypeBEpusdt && req.Config != nil && mergedConfig == nil {
		if currentConfig == nil {
			currentConfig, err = s.decryptConfig(current.Config)
			if err != nil {
				return nil, fmt.Errorf("decrypt existing config: %w", err)
			}
		}
		mergedConfig, err = s.mergeConfig(ctx, id, req.Config)
		if err != nil {
			return nil, err
		}
	}
	if mergedConfig != nil {
		if hasPendingOrderProtectedConfigChange(current.ProviderKey, currentConfig, mergedConfig) {
			count, err := getPendingOrderCount()
			if err != nil {
				return nil, err
			}
			if count > 0 {
				return nil, infraerrors.Conflict("PENDING_ORDERS", "instance has pending orders").
					WithMetadata(map[string]string{"count": strconv.Itoa(count)})
			}
		}
	}
	if req.Enabled != nil && !*req.Enabled && !pureDisable {
		count, err := getPendingOrderCount()
		if err != nil {
			return nil, err
		}
		if count > 0 {
			return nil, infraerrors.Conflict("PENDING_ORDERS", "instance has pending orders").
				WithMetadata(map[string]string{"count": strconv.Itoa(count)})
		}
	}
	// Validate merged config when the instance will end up enabled.
	// This surfaces provider-level errors (e.g. wxpay missing certSerial) at save time,
	// so admins see them in the dialog instead of only when an order is created.
	finalEnabled := current.Enabled
	if req.Enabled != nil {
		finalEnabled = *req.Enabled
	}
	if finalEnabled {
		configToValidate := mergedConfig
		if configToValidate == nil && current.ProviderKey == payment.TypeBEpusdt {
			configToValidate = currentConfig
		}
		if configToValidate == nil {
			configToValidate, err = s.decryptConfig(current.Config)
			if err != nil {
				return nil, fmt.Errorf("decrypt existing config: %w", err)
			}
		}
		if err := s.validateProviderConfig(current.ProviderKey, configToValidate); err != nil {
			return nil, err
		}
	}
	u := s.entClient.PaymentProviderInstance.UpdateOneID(id)
	if req.Name != nil {
		u.SetName(*req.Name)
	}
	if mergedConfig != nil {
		enc, err := s.encodeProviderConfig(current.ProviderKey, mergedConfig)
		if err != nil {
			return nil, err
		}
		u.SetConfig(enc)
	}
	if req.SupportedTypes != nil {
		// Check pending orders before removing payment types
		count, err := getPendingOrderCount()
		if err != nil {
			return nil, err
		}
		if count > 0 {
			// Load current instance to compare types
			oldTypes := strings.Split(current.SupportedTypes, ",")
			newTypes := req.SupportedTypes
			for _, ot := range oldTypes {
				ot = strings.TrimSpace(ot)
				if ot == "" {
					continue
				}
				found := false
				for _, nt := range newTypes {
					if strings.TrimSpace(nt) == ot {
						found = true
						break
					}
				}
				if !found {
					return nil, infraerrors.Conflict("PENDING_ORDERS", "cannot remove payment types while instance has pending orders").
						WithMetadata(map[string]string{"count": strconv.Itoa(count)})
				}
			}
		}
		u.SetSupportedTypes(joinTypes(req.SupportedTypes))
	}
	if req.Enabled != nil {
		u.SetEnabled(*req.Enabled)
	}
	if req.SortOrder != nil {
		u.SetSortOrder(*req.SortOrder)
	}
	if req.Limits != nil {
		u.SetLimits(*req.Limits)
	}
	if req.RefundEnabled != nil {
		u.SetRefundEnabled(*req.RefundEnabled)
		// Cascade: turning off refund_enabled also disables allow_user_refund
		if !*req.RefundEnabled {
			u.SetAllowUserRefund(false)
		}
	}
	if req.AllowUserRefund != nil {
		// Only allow enabling when refund_enabled is (or will be) true
		if *req.AllowUserRefund {
			refundEnabled := false
			if req.RefundEnabled != nil {
				refundEnabled = *req.RefundEnabled
			} else {
				refundEnabled = current.RefundEnabled
			}
			if refundEnabled {
				u.SetAllowUserRefund(true)
			}
		} else {
			u.SetAllowUserRefund(false)
		}
	}
	if req.PaymentMode != nil {
		u.SetPaymentMode(*req.PaymentMode)
	}
	if current.ProviderKey == payment.TypeBEpusdt {
		u.Where(paymentproviderinstance.ConfigEQ(current.Config), paymentproviderinstance.EnabledEQ(current.Enabled))
	}
	updated, err := u.Save(ctx)
	if err != nil {
		if current.ProviderKey == payment.TypeBEpusdt && dbent.IsNotFound(err) {
			return nil, infraerrors.Conflict("PROVIDER_CONFIG_CHANGED", "provider configuration changed; reload before saving")
		}
		return nil, err
	}
	if current.ProviderKey == payment.TypeBEpusdt && updated == nil {
		return nil, infraerrors.Conflict("PROVIDER_CONFIG_CHANGED", "provider configuration changed; reload before saving")
	}
	return updated, nil
}

// GetUserRefundEligibleInstanceIDs returns provider instance IDs that allow user refund.
func (s *PaymentConfigService) GetUserRefundEligibleInstanceIDs(ctx context.Context) ([]string, error) {
	instances, err := s.entClient.PaymentProviderInstance.Query().
		Where(
			paymentproviderinstance.RefundEnabledEQ(true),
			paymentproviderinstance.AllowUserRefundEQ(true),
		).Select(paymentproviderinstance.FieldID).All(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(instances))
	for _, inst := range instances {
		ids = append(ids, strconv.FormatInt(int64(inst.ID), 10))
	}
	return ids, nil
}

func cloneProviderConfig(config map[string]string) map[string]string {
	if config == nil {
		return nil
	}
	cloned := make(map[string]string, len(config))
	for key, value := range config {
		cloned[key] = value
	}
	return cloned
}

func (s *PaymentConfigService) mergeConfig(ctx context.Context, id int64, newConfig map[string]string) (map[string]string, error) {
	inst, err := s.entClient.PaymentProviderInstance.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("load existing provider: %w", err)
	}
	existing, err := s.decryptConfig(inst.Config)
	if err != nil {
		return nil, fmt.Errorf("decrypt existing config for instance %d: %w", id, err)
	}
	if existing == nil {
		existing = map[string]string{}
	}
	for k, v := range newConfig {
		// Preserve existing secrets when the client submits an empty value
		// (admin UI omits the value to indicate "leave unchanged").
		if isSensitiveProviderConfigField(inst.ProviderKey, k) && (v == "" || (inst.ProviderKey == payment.TypeBEpusdt && strings.Trim(v, "*•") == "")) {
			continue
		}
		existing[k] = v
	}
	return existing, nil
}

// decryptConfig parses a stored provider config.
// New records are plaintext JSON; legacy records are AES-256-GCM ciphertext
// ("iv:authTag:ciphertext"). Values that cannot be parsed as either — including
// legacy ciphertext with no/invalid TOTP_ENCRYPTION_KEY — are treated as empty,
// letting the admin re-enter the config via the UI to complete the migration.
//
// TODO(deprecated-legacy-ciphertext): The AES fallback branch is a transitional
// shim for pre-plaintext records. Remove it (and the encryptionKey field) after
// a few releases once all live deployments have re-saved their provider configs.
func (s *PaymentConfigService) decryptConfig(stored string) (map[string]string, error) {
	if stored == "" {
		return nil, nil
	}
	var cfg map[string]string
	if err := json.Unmarshal([]byte(stored), &cfg); err == nil {
		return cfg, nil
	}
	// Deprecated: legacy AES-256-GCM ciphertext fallback — scheduled for removal.
	if len(s.encryptionKey) == payment.AES256KeySize {
		//nolint:staticcheck // SA1019: intentional legacy fallback, scheduled for removal
		if plaintext, err := payment.Decrypt(strings.TrimPrefix(stored, usdtgate.ConfigPrefix), s.encryptionKey); err == nil {
			if err := json.Unmarshal([]byte(plaintext), &cfg); err == nil {
				return cfg, nil
			}
		}
	}
	slog.Warn("payment provider config unreadable, treating as empty for re-entry",
		"stored_len", len(stored))
	return nil, nil
}

func (s *PaymentConfigService) DeleteProviderInstance(ctx context.Context, id int64) error {
	current, err := s.entClient.PaymentProviderInstance.Get(ctx, id)
	if err != nil {
		return err
	}
	if isManagedUSDT(current) {
		return managedProtected()
	}
	count, err := s.countPendingOrders(ctx, id)
	if err != nil {
		return fmt.Errorf("check pending orders: %w", err)
	}
	if count > 0 {
		return infraerrors.Conflict("PENDING_ORDERS",
			fmt.Sprintf("this instance has %d in-progress orders and cannot be deleted — wait for orders to complete or disable the instance first", count))
	}
	return s.entClient.PaymentProviderInstance.DeleteOneID(id).Exec(ctx)
}

func (s *PaymentConfigService) encodeProviderConfig(providerKey string, cfg map[string]string) (string, error) {
	if providerKey != payment.TypeBEpusdt {
		return s.encryptConfig(cfg)
	}
	if len(s.encryptionKey) != payment.AES256KeySize {
		return "", bepusdtEncryptionKeyError()
	}
	for key := range cfg {
		switch key {
		case provider.BEpusdtTokenKey, "gatewayUrl", "notifyUrl", "_usdtOnlyConfirmedGateway":
		default:
			return "", infraerrors.BadRequest("BEPUSDT_INVALID_CONFIG", "unsupported BEpusdt configuration field")
		}
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return payment.Encrypt(string(data), s.encryptionKey)
}

// encryptConfig serialises a provider config for storage.
// New records are written as plaintext JSON; the historical AES-GCM wrapping
// has been dropped but decryptConfig still accepts old ciphertext during migration.
func (s *PaymentConfigService) encryptConfig(cfg map[string]string) (string, error) {
	data, err := json.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("marshal config: %w", err)
	}
	return string(data), nil
}
