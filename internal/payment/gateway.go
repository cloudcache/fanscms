package payment

import "time"

// Gateway defines the interface for payment providers.
type Gateway interface {
	// CreateCheckoutSession creates a payment session and returns a redirect URL.
	CreateCheckoutSession(params *CheckoutParams) (*CheckoutResult, error)
	// VerifyWebhook verifies and parses an incoming webhook payload.
	VerifyWebhook(payload []byte, signature string) (*WebhookEvent, error)
	// Name returns the gateway name (e.g. "stripe", "paypal").
	Name() string
	// Refund reverses a settled payment. orderRef is the provider reference stored
	// on the order (Stripe Checkout Session or PaymentIntent id). amount is in the
	// smallest currency unit.
	Refund(orderRef string, amount int64, currency string) error
}

// BillingPortalProvider is implemented by gateways that can open a hosted billing
// portal (invoices, payment method update, cancellation).
type BillingPortalProvider interface {
	CreateBillingPortalSession(customerID, returnURL string) (string, error)
}

// SubscriptionManager is implemented by gateways that hold a provider-side
// recurring subscription which can be toggled to cancel at period end.
type SubscriptionManager interface {
	SetSubscriptionCancelAtPeriodEnd(subscriptionID string, cancel bool) error
	CancelSubscription(subscriptionID string) error
}

// CheckoutParams holds the parameters for creating a checkout session.
type CheckoutParams struct {
	OrderNo       string
	Amount        int64  // in smallest currency unit (cents)
	Currency      string // "usd", "cny", etc.
	ProductName   string
	SuccessURL    string
	CancelURL     string
	CustomerEmail string
	Metadata      map[string]string // extra data (source, plan_id, tenant_id, etc.)
	// Mode "subscription" makes gateways that support recurring billing create a
	// provider subscription (Stripe Subscription). Empty/"payment" = one-time.
	Mode          string
	Interval      string // "month" | "year" (for subscription mode)
	IntervalCount int64
}

// CheckoutResult holds the result of a checkout session creation.
type CheckoutResult struct {
	SessionID   string
	RedirectURL string
	ProviderRef string // external reference ID
}

// WebhookEvent represents a parsed webhook event from a payment provider.
type WebhookEvent struct {
	Type    string // "checkout.completed", "payment.failed", etc.
	OrderNo string // from metadata
	TradeNo string // provider's transaction ID
	Status  string // "paid" | "failed"
	// AmountMinor is the amount the provider reports for this event, in the smallest
	// currency unit (cents). 0 means the provider did not report an amount, in which
	// case the server-side amount check is skipped (cannot verify what isn't reported).
	AmountMinor int64
	// Currency is the provider-reported ISO currency code (may be empty).
	Currency string
	// CustomerID is the provider customer id (Stripe Customer) when reported; used
	// to open the billing portal for invoices/card updates.
	CustomerID string
	// Subscription fields for recurring billing events.
	Mode              string     // "payment" | "subscription" (checkout completed)
	SubscriptionID    string     // provider subscription id
	InvoiceID         string     // provider invoice id (invoice.* events)
	BillingReason     string     // e.g. subscription_create | subscription_cycle
	PeriodEnd         *time.Time // current period end / next renewal
	CancelAtPeriodEnd bool
	PaidAt            *time.Time
	RawData           map[string]interface{}
}
