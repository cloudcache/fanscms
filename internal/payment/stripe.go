package payment

import (
	"encoding/json"
	"fmt"
	"strings"

	stripe "github.com/stripe/stripe-go/v82"
	portalsession "github.com/stripe/stripe-go/v82/billingportal/session"
	"github.com/stripe/stripe-go/v82/charge"
	"github.com/stripe/stripe-go/v82/checkout/session"
	"github.com/stripe/stripe-go/v82/refund"
	"github.com/stripe/stripe-go/v82/webhook"
)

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

	// Add metadata to the session AND the underlying PaymentIntent, so refund and
	// dispute webhooks (which carry the charge/PaymentIntent) can be matched back
	// to our order_no.
	sessionParams.Metadata = meta
	sessionParams.PaymentIntentData = &stripe.CheckoutSessionPaymentIntentDataParams{Metadata: meta}

	// Use an explicit client key to avoid relying on global stripe.Key state.
	client := session.Client{
		B:   stripe.GetBackend(stripe.APIBackend),
		Key: g.SecretKey,
	}
	sess, err := client.New(sessionParams)
	if err != nil {
		return nil, fmt.Errorf("stripe: failed to create checkout session: %w", err)
	}

	return &CheckoutResult{
		SessionID:   sess.ID,
		RedirectURL: sess.URL,
		ProviderRef: sess.ID,
	}, nil
}

// CreateBillingPortalSession opens Stripe's hosted billing portal for a customer.
func (g *StripeGateway) CreateBillingPortalSession(customerID, returnURL string) (string, error) {
	if g.SecretKey == "" {
		return "", fmt.Errorf("stripe: secret key not configured")
	}
	if strings.TrimSpace(customerID) == "" {
		return "", fmt.Errorf("stripe: missing customer id")
	}
	params := &stripe.BillingPortalSessionParams{Customer: stripe.String(customerID)}
	if returnURL != "" {
		params.ReturnURL = stripe.String(returnURL)
	}
	client := portalsession.Client{B: stripe.GetBackend(stripe.APIBackend), Key: g.SecretKey}
	sess, err := client.New(params)
	if err != nil {
		return "", fmt.Errorf("stripe: create billing portal: %w", err)
	}
	return sess.URL, nil
}

// Refund refunds a Checkout Session/PaymentIntent. orderRef may be either a
// Checkout Session id or a PaymentIntent id (newer orders store the latter).
func (g *StripeGateway) Refund(orderRef string, amount int64, currency string) error {
	if g.SecretKey == "" {
		return fmt.Errorf("stripe: secret key not configured")
	}
	if strings.TrimSpace(orderRef) == "" {
		return fmt.Errorf("stripe: missing payment reference")
	}
	client := session.Client{B: stripe.GetBackend(stripe.APIBackend), Key: g.SecretKey}
	paymentIntent := orderRef
	if sess, err := client.Get(orderRef, nil); err == nil && sess.PaymentIntent != nil && sess.PaymentIntent.ID != "" {
		paymentIntent = sess.PaymentIntent.ID
	}
	params := &stripe.RefundParams{PaymentIntent: stripe.String(paymentIntent)}
	if amount > 0 {
		params.Amount = stripe.Int64(amount)
	}
	refundClient := refund.Client{B: stripe.GetBackend(stripe.APIBackend), Key: g.SecretKey}
	if _, err := refundClient.New(params); err != nil {
		return fmt.Errorf("stripe: refund failed: %w", err)
	}
	return nil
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
			if sess.PaymentIntent != nil && sess.PaymentIntent.ID != "" {
				result.TradeNo = sess.PaymentIntent.ID
			}
			result.OrderNo = sess.ClientReferenceID
			if sess.Metadata != nil {
				if orderNo, ok := sess.Metadata["order_no"]; ok {
					result.OrderNo = orderNo
				}
			}
			// AmountTotal is already in the smallest currency unit (cents).
			result.AmountMinor = sess.AmountTotal
			result.Currency = string(sess.Currency)
			if sess.Customer != nil {
				result.CustomerID = sess.Customer.ID
			}
			if sess.PaymentStatus == stripe.CheckoutSessionPaymentStatusPaid {
				result.Status = "paid"
			} else {
				result.Status = "failed"
			}
		}
	}

	// Refund / chargeback: reverse the entitlement. The order is matched by the
	// stored payment reference (PaymentIntent id for new orders).
	if event.Type == "charge.refunded" || event.Type == "charge.dispute.created" {
		result.Status = "refunded"
		if pi, ok := raw["payment_intent"].(string); ok {
			result.TradeNo = pi
		} else if charge, ok := raw["charge"].(map[string]interface{}); ok {
			if pi, ok := charge["payment_intent"].(string); ok {
				result.TradeNo = pi
			}
		}
		// Preferred: order_no copied onto the charge/PaymentIntent metadata.
		if meta, ok := raw["metadata"].(map[string]interface{}); ok {
			if orderNo, ok := meta["order_no"].(string); ok {
				result.OrderNo = orderNo
			}
		}
		if amt, ok := raw["amount_refunded"].(float64); ok {
			result.AmountMinor = int64(amt)
		}
		// Dispute events sometimes only carry the charge id. Resolve it to the
		// PaymentIntent so the order can still be matched and reversed.
		if result.TradeNo == "" && g.SecretKey != "" {
			if chargeID, ok := raw["charge"].(string); ok && chargeID != "" {
				cc := charge.Client{B: stripe.GetBackend(stripe.APIBackend), Key: g.SecretKey}
				if ch, cErr := cc.Get(chargeID, nil); cErr == nil && ch.PaymentIntent != nil {
					result.TradeNo = ch.PaymentIntent.ID
				}
			}
		}
	}

	return result, nil
}
