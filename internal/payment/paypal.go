package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cms/pkg/money"

	"github.com/plutov/paypal/v4"
)

const (
	paypalLiveAPI    = paypal.APIBaseLive
	paypalSandboxAPI = paypal.APIBaseSandBox
)

// PayPalGateway implements Gateway using PayPal Orders API v2.
type PayPalGateway struct {
	ClientID     string
	ClientSecret string
	Sandbox      bool
	WebhookID    string
}

// NewPayPalGateway creates a new PayPalGateway instance.
func NewPayPalGateway(clientID, clientSecret string, sandbox bool, webhookID string) *PayPalGateway {
	return &PayPalGateway{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Sandbox:      sandbox,
		WebhookID:    webhookID,
	}
}

// Name returns "paypal".
func (g *PayPalGateway) Name() string { return "paypal" }

// baseURL returns the API base URL based on sandbox mode.
func (g *PayPalGateway) baseURL() string {
	if g.Sandbox {
		return paypalSandboxAPI
	}
	return paypalLiveAPI
}

// newClient creates an authenticated PayPal client.
func (g *PayPalGateway) newClient() (*paypal.Client, error) {
	client, err := paypal.NewClient(g.ClientID, g.ClientSecret, g.baseURL())
	if err != nil {
		return nil, fmt.Errorf("paypal: failed to create client: %w", err)
	}
	// GetAccessToken fetches and caches the OAuth2 token internally.
	_, err = client.GetAccessToken(context.Background())
	if err != nil {
		return nil, fmt.Errorf("paypal: failed to get access token: %w", err)
	}
	return client, nil
}

// CreateCheckoutSession creates a PayPal order and returns the approval URL.
func (g *PayPalGateway) CreateCheckoutSession(params *CheckoutParams) (*CheckoutResult, error) {
	if g.ClientID == "" || g.ClientSecret == "" {
		return nil, fmt.Errorf("paypal: client credentials not configured")
	}

	client, err := g.newClient()
	if err != nil {
		return nil, err
	}

	// PayPal expects amount as a decimal string (e.g. "9.99").
	amountStr := fmt.Sprintf("%.2f", float64(params.Amount)/100.0)

	order, err := client.CreateOrder(
		context.Background(),
		"CAPTURE",
		[]paypal.PurchaseUnitRequest{
			{
				ReferenceID: params.OrderNo,
				Description: params.ProductName,
				CustomID:    params.OrderNo,
				Amount: &paypal.PurchaseUnitAmount{
					Currency: params.Currency,
					Value:    amountStr,
				},
			},
		},
		nil, // payment source
		&paypal.ApplicationContext{
			ReturnURL:          params.SuccessURL,
			CancelURL:          params.CancelURL,
			BrandName:          params.ProductName,
			UserAction:         "PAY_NOW",
			ShippingPreference: "NO_SHIPPING",
		},
	)
	if err != nil {
		return nil, fmt.Errorf("paypal: failed to create order: %w", err)
	}

	// Find the "approve" link for buyer redirect
	var approveURL string
	for _, link := range order.Links {
		if link.Rel == "approve" {
			approveURL = link.Href
			break
		}
	}
	if approveURL == "" {
		return nil, fmt.Errorf("paypal: no approval URL in order response")
	}

	return &CheckoutResult{
		SessionID:   order.ID,
		RedirectURL: approveURL,
		ProviderRef: order.ID,
	}, nil
}

// Refund is not implemented for this gateway yet. Returning an error keeps the
// caller from marking an order refunded without an actual reversal.
func (g *PayPalGateway) Refund(orderRef string, amount int64, currency string) error {
	if orderRef == "" {
		return fmt.Errorf("paypal: missing capture id for refund")
	}
	client, err := g.newClient()
	if err != nil {
		return err
	}
	req := paypal.RefundCaptureRequest{}
	if amount > 0 && currency != "" {
		req.Amount = &paypal.Money{
			Currency: strings.ToUpper(currency),
			Value:    fmt.Sprintf("%.2f", float64(amount)/100.0),
		}
	}
	if _, err := client.RefundCapture(context.Background(), orderRef, req); err != nil {
		return fmt.Errorf("paypal: refund failed: %w", err)
	}
	return nil
}

// VerifyWebhook verifies a PayPal webhook notification and parses the event.
// PayPal webhook signature verification requires calling PayPal's API.
// For simplicity, we parse the event data and rely on HTTPS + webhook ID verification.
func (g *PayPalGateway) VerifyWebhook(payload []byte, signature string) (*WebhookEvent, error) {
	if g.ClientID == "" || g.ClientSecret == "" {
		return nil, fmt.Errorf("paypal: client credentials not configured")
	}
	if g.WebhookID == "" {
		return nil, fmt.Errorf("paypal: webhook ID not configured")
	}

	// Legacy signature-only verification is not supported; use VerifyWebhookRequest.
	return nil, fmt.Errorf("paypal: webhook verification requires full HTTP request")
}

// extractPayPalAmount pulls {value, currency_code} from a PayPal amount object
// (value is a major-unit decimal string like "19.99") into the WebhookEvent.
func extractPayPalAmount(raw interface{}, event *WebhookEvent) {
	amt, ok := raw.(map[string]interface{})
	if !ok {
		return
	}
	if v, ok := amt["value"].(string); ok {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			event.AmountMinor = money.ToMinor(f)
		}
	}
	if cc, ok := amt["currency_code"].(string); ok {
		event.Currency = cc
	}
}

// VerifyWebhookRequest verifies a PayPal webhook signature using the incoming HTTP request.
func (g *PayPalGateway) VerifyWebhookRequest(req *http.Request, payload []byte) (*WebhookEvent, error) {
	if g.ClientID == "" || g.ClientSecret == "" {
		return nil, fmt.Errorf("paypal: client credentials not configured")
	}
	if g.WebhookID == "" {
		return nil, fmt.Errorf("paypal: webhook ID not configured")
	}

	client, err := g.newClient()
	if err != nil {
		return nil, err
	}

	// Clone request and restore body for verification.
	verifyReq := req.Clone(req.Context())
	verifyReq.Body = io.NopCloser(bytes.NewReader(payload))
	verifyReq.ContentLength = int64(len(payload))

	verifyResp, err := client.VerifyWebhookSignature(context.Background(), verifyReq, g.WebhookID)
	if err != nil {
		return nil, fmt.Errorf("paypal: signature verification failed: %w", err)
	}
	if verifyResp.VerificationStatus != "SUCCESS" {
		return nil, fmt.Errorf("paypal: signature verification failed: %s", verifyResp.VerificationStatus)
	}

	// Parse the event payload.
	var raw map[string]interface{}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil, fmt.Errorf("paypal: failed to parse event JSON: %w", err)
	}

	event := &WebhookEvent{
		RawData: raw,
	}

	// Extract event type (e.g. "CHECKOUT.ORDER.APPROVED", "PAYMENT.CAPTURE.COMPLETED").
	if t, ok := raw["event_type"].(string); ok {
		event.Type = t
	}

	// Extract resource data.
	if resource, ok := raw["resource"].(map[string]interface{}); ok {
		if id, ok := resource["id"].(string); ok {
			event.TradeNo = id
		}

		// Extract order_no from purchase_units custom_id, plus the charged amount.
		if units, ok := resource["purchase_units"].([]interface{}); ok && len(units) > 0 {
			if unit, ok := units[0].(map[string]interface{}); ok {
				if customID, ok := unit["custom_id"].(string); ok {
					event.OrderNo = customID
				}
				extractPayPalAmount(unit["amount"], event)
			}
		}
		// CAPTURE events carry the amount directly on the resource.
		if event.AmountMinor == 0 {
			extractPayPalAmount(resource["amount"], event)
		}

	}

	// Map by EVENT TYPE, not resource status. Approval only authorizes funds; access must
	// not be granted until the capture actually completes (P-2).
	switch event.Type {
	case "PAYMENT.CAPTURE.COMPLETED":
		event.Status = "paid"
	case "CHECKOUT.ORDER.APPROVED":
		// Capture the authorized funds now (intent=CAPTURE requires an explicit capture).
		// The resulting PAYMENT.CAPTURE.COMPLETED webhook marks the order paid. Do NOT
		// grant access on approval alone.
		if event.TradeNo != "" {
			if client, cErr := g.newClient(); cErr == nil {
				_, _ = client.CaptureOrder(context.Background(), event.TradeNo, paypal.CaptureOrderRequest{})
			}
		}
		event.Status = "" // informational — leave the order pending
	case "PAYMENT.CAPTURE.DENIED", "PAYMENT.CAPTURE.DECLINED", "CHECKOUT.ORDER.VOIDED":
		event.Status = "failed"
	default:
		event.Status = "" // ignore other events
	}

	// Parse create_time for PaidAt.
	if createTime, ok := raw["create_time"].(string); ok {
		if t, err := time.Parse(time.RFC3339, createTime); err == nil {
			event.PaidAt = &t
		}
	}

	return event, nil
}
