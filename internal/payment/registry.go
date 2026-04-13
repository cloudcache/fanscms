package payment

import (
	"encoding/json"
	"fmt"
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

// SetPlatformGateway registers a platform-level gateway (e.g. from config).
func (r *Registry) SetPlatformGateway(gw Gateway) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.platform[gw.Name()] = gw
}

// GetPlatformGateway returns a platform gateway by name ("stripe" or "paypal").
func (r *Registry) GetPlatformGateway(name string) (Gateway, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	gw, ok := r.platform[name]
	if !ok {
		return nil, fmt.Errorf("payment: platform gateway %q not configured", name)
	}
	return gw, nil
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
