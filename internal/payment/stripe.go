package payment

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	stripe "github.com/stripe/stripe-go/v82"
	"github.com/stripe/stripe-go/v82/checkout/session"
	"github.com/stripe/stripe-go/v82/webhook"
)

// stripeMu protects stripe.Key which is a package-global variable.
// Without this lock, concurrent requests from different tenants could
// overwrite each other's secret keys.
var stripeMu sync.Mutex

// StripeGateway implements Gateway using Stripe Checkout Sessions.
type StripeGateway struct {
	SecretKey     string
	WebhookSecret string
}

// NewStripeGateway creates a new StripeGateway instance.
func NewStripeGateway(secretKey, webhookSecret string) *StripeGateway {
	return &StripeGateway{
		SecretKey:     secretKey,
		WebhookSecret: webhookSecret,
	}
}

// Name returns "stripe".
func (g *StripeGateway) Name() string { return "stripe" }

// CreateCheckoutSession creates a real Stripe Checkout Session and returns the redirect URL.
func (g *StripeGateway) CreateCheckoutSession(params *CheckoutParams) (*CheckoutResult, error) {
	if g.SecretKey == "" {
		return nil, fmt.Errorf("stripe: secret key not configured")
	}

	// Build metadata map
	meta := make(map[string]string)
	for k, v := range params.Metadata {
		meta[k] = v
	}
	meta["order_no"] = params.OrderNo

	// Create checkout session params (no global state needed here)
	sessionParams := &stripe.CheckoutSessionParams{
		Mode: stripe.String(string(stripe.CheckoutSessionModePayment)),
		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{
				PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
					Currency:   stripe.String(strings.ToLower(params.Currency)),
					UnitAmount: stripe.Int64(params.Amount),
					ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
						Name: stripe.String(params.ProductName),
					},
				},
				Quantity: stripe.Int64(1),
			},
		},
		SuccessURL:        stripe.String(params.SuccessURL),
		CancelURL:         stripe.String(params.CancelURL),
		ClientReferenceID: stripe.String(params.OrderNo),
	}

	if params.CustomerEmail != "" {
		sessionParams.CustomerEmail = stripe.String(params.CustomerEmail)
	}

	// Add metadata
	sessionParams.Metadata = meta

	// Lock around stripe.Key assignment and API call to prevent
	// concurrent tenants from overwriting each other's secret keys.
	stripeMu.Lock()
	stripe.Key = g.SecretKey
	sess, err := session.New(sessionParams)
	stripeMu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("stripe: failed to create checkout session: %w", err)
	}

	return &CheckoutResult{
		SessionID:   sess.ID,
		RedirectURL: sess.URL,
		ProviderRef: sess.ID,
	}, nil
}

// VerifyWebhook verifies a Stripe webhook signature and parses the event.
func (g *StripeGateway) VerifyWebhook(payload []byte, signature string) (*WebhookEvent, error) {
	if g.WebhookSecret == "" {
		return nil, fmt.Errorf("stripe: webhook secret not configured")
	}

	// Use Stripe SDK to verify signature and construct event
	event, err := webhook.ConstructEvent(payload, signature, g.WebhookSecret)
	if err != nil {
		return nil, fmt.Errorf("stripe: signature verification failed: %w", err)
	}

	result := &WebhookEvent{
		Type: string(event.Type),
	}

	// Parse raw data
	var raw map[string]interface{}
	_ = json.Unmarshal(event.Data.Raw, &raw)
	result.RawData = raw

	// Handle checkout.session.completed
	if event.Type == "checkout.session.completed" {
		var sess stripe.CheckoutSession
		if err := json.Unmarshal(event.Data.Raw, &sess); err == nil {
			result.TradeNo = sess.ID
			result.OrderNo = sess.ClientReferenceID
			if sess.Metadata != nil {
				if orderNo, ok := sess.Metadata["order_no"]; ok {
					result.OrderNo = orderNo
				}
			}
			if sess.PaymentStatus == stripe.CheckoutSessionPaymentStatusPaid {
				result.Status = "paid"
			} else {
				result.Status = "failed"
			}
		}
	}

	return result, nil
}
