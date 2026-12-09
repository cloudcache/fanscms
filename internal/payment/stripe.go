package payment

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	stripe "github.com/stripe/stripe-go/v82"
	portalsession "github.com/stripe/stripe-go/v82/billingportal/session"
	"github.com/stripe/stripe-go/v82/charge"
	"github.com/stripe/stripe-go/v82/checkout/session"
	"github.com/stripe/stripe-go/v82/refund"
	stripsub "github.com/stripe/stripe-go/v82/subscription"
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

	lineItem := &stripe.CheckoutSessionLineItemParams{
		PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
			Currency:   stripe.String(strings.ToLower(params.Currency)),
			UnitAmount: stripe.Int64(params.Amount),
			ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
				Name: stripe.String(params.ProductName),
			},
		},
		Quantity: stripe.Int64(1),
	}
	mode := stripe.CheckoutSessionModePayment
	if strings.EqualFold(params.Mode, "subscription") {
		mode = stripe.CheckoutSessionModeSubscription
		interval := params.Interval
		if interval == "" {
			interval = "month"
		}
		count := params.IntervalCount
		if count < 1 {
			count = 1
		}
		lineItem.PriceData.Recurring = &stripe.CheckoutSessionLineItemPriceDataRecurringParams{
			Interval:      stripe.String(interval),
			IntervalCount: stripe.Int64(count),
		}
	}

	sessionParams := &stripe.CheckoutSessionParams{
		Mode:              stripe.String(string(mode)),
		LineItems:         []*stripe.CheckoutSessionLineItemParams{lineItem},
		SuccessURL:        stripe.String(params.SuccessURL),
		CancelURL:         stripe.String(params.CancelURL),
		ClientReferenceID: stripe.String(params.OrderNo),
	}

	if params.CustomerEmail != "" {
		sessionParams.CustomerEmail = stripe.String(params.CustomerEmail)
	}

	// Add metadata to the session and the underlying PaymentIntent/Subscription so
	// refunds, disputes and invoice webhooks can be matched back to our order_no.
	sessionParams.Metadata = meta
	sessionParams.PaymentIntentData = &stripe.CheckoutSessionPaymentIntentDataParams{Metadata: meta}
	if mode == stripe.CheckoutSessionModeSubscription {
		sessionParams.SubscriptionData = &stripe.CheckoutSessionSubscriptionDataParams{Metadata: meta}
	}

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

// SetSubscriptionCancelAtPeriodEnd toggles cancel-at-period-end on a Stripe Subscription.
func (g *StripeGateway) SetSubscriptionCancelAtPeriodEnd(subscriptionID string, cancel bool) error {
	if g.SecretKey == "" {
		return fmt.Errorf("stripe: secret key not configured")
	}
	if strings.TrimSpace(subscriptionID) == "" {
		return fmt.Errorf("stripe: missing subscription id")
	}
	client := stripsub.Client{B: stripe.GetBackend(stripe.APIBackend), Key: g.SecretKey}
	_, err := client.Update(subscriptionID, &stripe.SubscriptionParams{CancelAtPeriodEnd: stripe.Bool(cancel)})
	if err != nil {
		return fmt.Errorf("stripe: update subscription: %w", err)
	}
	return nil
}

// CancelSubscription cancels a Stripe Subscription immediately.
func (g *StripeGateway) CancelSubscription(subscriptionID string) error {
	if g.SecretKey == "" {
		return fmt.Errorf("stripe: secret key not configured")
	}
	if strings.TrimSpace(subscriptionID) == "" {
		return fmt.Errorf("stripe: missing subscription id")
	}
	client := stripsub.Client{B: stripe.GetBackend(stripe.APIBackend), Key: g.SecretKey}
	if _, err := client.Cancel(subscriptionID, &stripe.SubscriptionCancelParams{}); err != nil {
		return fmt.Errorf("stripe: cancel subscription: %w", err)
	}
	return nil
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
			result.Mode = string(sess.Mode)
			if sess.Subscription != nil && sess.Subscription.ID != "" {
				result.SubscriptionID = sess.Subscription.ID
			}
			if sess.Mode == stripe.CheckoutSessionModeSubscription {
				// Recurring subscriptions are activated by the invoice.paid webhook.
				result.Status = ""
			} else if sess.PaymentStatus == stripe.CheckoutSessionPaymentStatusPaid {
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

	switch event.Type {
	case "invoice.paid", "invoice.payment_failed":
		parseInvoiceEvent(string(event.Type), raw, result)
	case "customer.subscription.updated", "customer.subscription.deleted":
		parseSubscriptionEvent(string(event.Type), raw, result)
	}

	return result, nil
}

func parseInvoiceEvent(eventType string, raw map[string]interface{}, r *WebhookEvent) {
	if raw == nil {
		return
	}
	if eventType == "invoice.paid" {
		r.Status = "paid"
	} else {
		r.Status = "failed"
	}
	if v, ok := raw["id"].(string); ok {
		r.InvoiceID = v
	}
	if v, ok := raw["subscription"].(string); ok {
		r.SubscriptionID = v
	}
	if v, ok := raw["customer"].(string); ok {
		r.CustomerID = v
	}
	if v, ok := raw["charge"].(string); ok && v != "" {
		r.TradeNo = v
	} else if v, ok := raw["payment_intent"].(string); ok && v != "" {
		r.TradeNo = v
	}
	if v, ok := raw["billing_reason"].(string); ok {
		r.BillingReason = v
	}
	if v, ok := raw["currency"].(string); ok {
		r.Currency = v
	}
	if v, ok := raw["amount_paid"].(float64); ok {
		r.AmountMinor = int64(v)
	}
	if v, ok := raw["subscription_details"].(map[string]interface{}); ok {
		if s, ok := v["subscription"].(string); ok && r.SubscriptionID == "" {
			r.SubscriptionID = s
		}
		if meta, ok := v["metadata"].(map[string]interface{}); ok {
			if o, ok := meta["order_no"].(string); ok {
				r.OrderNo = o
			}
		}
	}
	if meta, ok := raw["metadata"].(map[string]interface{}); ok && r.OrderNo == "" {
		if o, ok := meta["order_no"].(string); ok {
			r.OrderNo = o
		}
	}
	if v, ok := raw["period_end"].(float64); ok {
		t := time.Unix(int64(v), 0).UTC()
		r.PeriodEnd = &t
	}
	if lines, ok := raw["lines"].(map[string]interface{}); ok && r.PeriodEnd == nil {
		if data, ok := lines["data"].([]interface{}); ok && len(data) > 0 {
			if line, ok := data[0].(map[string]interface{}); ok {
				if period, ok := line["period"].(map[string]interface{}); ok {
					if end, ok := period["end"].(float64); ok {
						t := time.Unix(int64(end), 0).UTC()
						r.PeriodEnd = &t
					}
				}
			}
		}
	}
}

func parseSubscriptionEvent(eventType string, raw map[string]interface{}, r *WebhookEvent) {
	if raw == nil {
		return
	}
	if v, ok := raw["id"].(string); ok {
		r.SubscriptionID = v
	}
	if v, ok := raw["customer"].(string); ok {
		r.CustomerID = v
	}
	if v, ok := raw["cancel_at_period_end"].(bool); ok {
		r.CancelAtPeriodEnd = v
	}
	if v, ok := raw["current_period_end"].(float64); ok {
		t := time.Unix(int64(v), 0).UTC()
		r.PeriodEnd = &t
	}
	if meta, ok := raw["metadata"].(map[string]interface{}); ok {
		if o, ok := meta["order_no"].(string); ok {
			r.OrderNo = o
		}
	}
	if eventType == "customer.subscription.deleted" {
		r.Status = "deleted"
	} else {
		r.Status = "updated"
	}
}
