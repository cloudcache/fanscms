package payment

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"gorm.io/gorm"
)

// Registry manages payment gateway instances for both platform and per-creator use.
type Registry struct {
	mu       sync.RWMutex
	platform map[string]Gateway // platform's configured gateways
	db       *gorm.DB           // for loading creator gateway configs from tenant settings
}

// NewRegistry creates a new gateway Registry.
func NewRegistry(db *gorm.DB) *Registry {
	return &Registry{
		platform: make(map[string]Gateway),
		db:       db,
	}
}

// DefaultPlatformGateway resolves the platform's active checkout gateway: the provider
// named by site_configs `payment.provider`, else the first configured of paypal/stripe/x402.
// Returns (channel, gateway, error). Used so all sales route through the platform (the
// merchant of record), keeping creator-earnings credit and webhook verification consistent.
func (r *Registry) DefaultPlatformGateway() (string, Gateway, error) {
	provider := ""
	if r.db != nil {
		r.db.Table("site_configs").
			Select("config_value").
			Where("config_key = ?", "payment.provider").
			Scan(&provider)
	}
	provider = strings.TrimSpace(strings.ToLower(provider))
	if provider != "" {
		gw, err := r.GetPlatformGateway(provider)
		return provider, gw, err
	}
	for _, candidate := range []string{"paypal", "stripe", "x402"} {
		if gw, err := r.GetPlatformGateway(candidate); err == nil {
			return candidate, gw, nil
		}
	}
	return "", nil, fmt.Errorf("payment: no platform gateway configured")
}

// GatewayScope identifies who holds the funds for a sale.
const (
	GatewayScopePlatform = "platform" // platform is merchant of record → credit creator Ling earnings
	GatewayScopeCreator  = "creator"  // creator's own gateway → creator already paid, do NOT credit earnings
)

// ResolveSalesGateway picks the checkout gateway for a creator sale. When allowCustom is
// true (the tenant's plan grants the custom_payment feature) AND the creator has configured
// their own gateway, that gateway is used (scope=creator). Otherwise the platform gateway is
// used (scope=platform). The returned scope MUST be recorded on the order so the webhook can
// (a) credit Ling earnings only for platform-scope sales and (b) verify against the right key.
func (r *Registry) ResolveSalesGateway(tenantID uint64, allowCustom bool) (channel string, gw Gateway, scope string, err error) {
	if allowCustom {
		if cg, e := r.GetCreatorGateway(tenantID, ""); e == nil && cg != nil {
			return cg.Name(), cg, GatewayScopeCreator, nil
		}
	}
	ch, pg, e := r.DefaultPlatformGateway()
	return ch, pg, GatewayScopePlatform, e
}

// SetPlatformGateway registers a platform-level gateway (e.g. from config).
func (r *Registry) SetPlatformGateway(gw Gateway) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.platform[gw.Name()] = gw
}

// GetPlatformGateway returns a platform gateway by name ("stripe", "paypal", or "x402").
// It first tries to load the configuration from the site_configs DB table (admin-managed),
// then falls back to any in-memory gateway registered via SetPlatformGateway (deprecated).
func (r *Registry) GetPlatformGateway(name string) (Gateway, error) {
	// Try DB-backed config first (admin-managed, takes precedence over config.yaml)
	if gw, err := r.loadPlatformGatewayFromDB(name); err == nil {
		return gw, nil
	}

	// Fall back to in-memory gateway (set via SetPlatformGateway, e.g. from config.yaml bootstrap)
	r.mu.RLock()
	defer r.mu.RUnlock()
	gw, ok := r.platform[name]
	if !ok {
		return nil, fmt.Errorf("payment: platform gateway %q not configured", name)
	}
	return gw, nil
}

// loadPlatformGatewayFromDB reads the platform gateway configuration from the
// site_configs table and instantiates the appropriate Gateway implementation.
// Keys used: payment.provider, payment.stripe.*, payment.paypal.*, payment.x402.*
func (r *Registry) loadPlatformGatewayFromDB(provider string) (Gateway, error) {
	if r.db == nil {
		return nil, fmt.Errorf("no db available")
	}

	// Helper: read a single site_config value by key
	getValue := func(key string) string {
		var val string
		r.db.Table("site_configs").
			Select("config_value").
			Where("config_key = ?", key).
			Scan(&val)
		return val
	}

	switch provider {
	case "stripe":
		sk := getValue("payment.stripe.secret_key")
		if sk == "" {
			return nil, fmt.Errorf("payment: stripe secret_key not set in site_configs")
		}
		ws := getValue("payment.stripe.webhook_secret")
		return NewStripeGateway(sk, ws), nil

	case "paypal":
		clientID := getValue("payment.paypal.client_id")
		secret := getValue("payment.paypal.client_secret")
		if clientID == "" || secret == "" {
			return nil, fmt.Errorf("payment: paypal credentials not set in site_configs")
		}
		sandboxStr := getValue("payment.paypal.sandbox")
		sandbox := sandboxStr == "true"
		webhookID := getValue("payment.paypal.webhook_id")
		return NewPayPalGateway(clientID, secret, sandbox, webhookID), nil

	case "x402":
		address := getValue("payment.x402.recipient_address")
		if address == "" {
			return nil, fmt.Errorf("payment: x402 recipient_address not set in site_configs")
		}
		chain := getValue("payment.x402.chain")
		if chain == "" {
			chain = "base"
		}
		facilitator := getValue("payment.x402.facilitator_url")
		return NewX402Gateway(X402Config{
			RecipientAddress: address,
			Chain:            chain,
			FacilitatorURL:   facilitator,
		}), nil

	default:
		return nil, fmt.Errorf("payment: unsupported provider %q", provider)
	}
}

// creatorPaymentConfig represents the payment_gateway section in a tenant's
// settings JSON. Expected format:
//
//	{
//	  "payment_gateway": {
//	    "provider": "stripe",
//	    "secret_key": "sk_...",
//	    "webhook_secret": "whsec_...",
//	    "client_id": "...",
//	    "client_secret": "...",
//	    "sandbox": true
//	  }
//	}
type creatorPaymentConfig struct {
	Provider      string `json:"provider"` // "stripe", "paypal", or "x402"
	SecretKey     string `json:"secret_key"`
	WebhookSecret string `json:"webhook_secret"`

	PayPalClientID string `json:"client_id"`
	PayPalSecret   string `json:"client_secret"`
	PayPalSandbox  *bool  `json:"sandbox"`

	// Backward-compatible keys (legacy)
	PayPalClientIDAlt string `json:"paypal_client_id"`
	PayPalSecretAlt   string `json:"paypal_client_secret"`
	PayPalSandboxAlt  *bool  `json:"paypal_sandbox"`

	PayPalWebhookID string `json:"paypal_webhook_id"`
	// x402 fields
	X402Address     string `json:"x402_address"`         // wallet address
	X402Chain       string `json:"x402_chain"`           // "base", "ethereum", etc.
	X402Facilitator string `json:"x402_facilitator_url"` // optional
}

// tenantSettingsRow is a minimal struct for querying the tenant's settings column.
type tenantSettingsRow struct {
	Settings *string `gorm:"column:settings"`
}

// tenantSettings is the top-level structure of the tenant settings JSON.
type tenantSettings struct {
	PaymentGateway *creatorPaymentConfig `json:"payment_gateway"`
}

// GetCreatorGateway loads a creator's configured gateway from their tenant settings.
// The provider parameter can be empty to use the tenant's default provider.
func (r *Registry) GetCreatorGateway(tenantID uint64, provider string) (Gateway, error) {
	var row tenantSettingsRow
	err := r.db.Table("tenants").
		Select("settings").
		Where("id = ?", tenantID).
		First(&row).Error
	if err != nil {
		return nil, fmt.Errorf("payment: failed to load tenant %d settings: %w", tenantID, err)
	}

	if row.Settings == nil || *row.Settings == "" {
		return nil, fmt.Errorf("payment: tenant %d has no settings configured", tenantID)
	}

	var settings tenantSettings
	if err := json.Unmarshal([]byte(*row.Settings), &settings); err != nil {
		return nil, fmt.Errorf("payment: failed to parse tenant %d settings: %w", tenantID, err)
	}

	if settings.PaymentGateway == nil {
		return nil, fmt.Errorf("payment: tenant %d has no payment gateway configured", tenantID)
	}

	cfg := settings.PaymentGateway

	// Use the provided provider or fall back to the tenant's configured provider.
	if provider == "" {
		provider = cfg.Provider
	}

	switch provider {
	case "stripe":
		if cfg.SecretKey == "" {
			return nil, fmt.Errorf("payment: tenant %d stripe secret_key not set", tenantID)
		}
		return NewStripeGateway(cfg.SecretKey, cfg.WebhookSecret), nil

	case "paypal":
		clientID := cfg.PayPalClientID
		if clientID == "" {
			clientID = cfg.PayPalClientIDAlt
		}
		secret := cfg.PayPalSecret
		if secret == "" {
			secret = cfg.PayPalSecretAlt
		}
		sandbox := false
		if cfg.PayPalSandbox != nil {
			sandbox = *cfg.PayPalSandbox
		} else if cfg.PayPalSandboxAlt != nil {
			sandbox = *cfg.PayPalSandboxAlt
		}
		if clientID == "" || secret == "" {
			return nil, fmt.Errorf("payment: tenant %d paypal credentials not set", tenantID)
		}
		return NewPayPalGateway(clientID, secret, sandbox, cfg.PayPalWebhookID), nil

	case "x402":
		if cfg.X402Address == "" {
			return nil, fmt.Errorf("payment: tenant %d x402 wallet address not set", tenantID)
		}
		chain := cfg.X402Chain
		if chain == "" {
			chain = "base"
		}
		return NewX402Gateway(X402Config{
			RecipientAddress: cfg.X402Address,
			Chain:            chain,
			FacilitatorURL:   cfg.X402Facilitator,
		}), nil

	default:
		return nil, fmt.Errorf("payment: unsupported provider %q for tenant %d", provider, tenantID)
	}
}
