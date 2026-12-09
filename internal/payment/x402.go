package payment

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// X402 Payment Protocol
//
// x402 is a machine-to-machine payment protocol built on HTTP 402 (Payment Required).
// It enables instant micropayments and supports blockchain settlement (Base, Ethereum, etc.).
//
// Flow:
// 1. Client requests a resource → Server returns 402 with payment requirements
// 2. Client creates payment (on-chain or via payment facilitator)
// 3. Client re-requests with X-PAYMENT header containing the payment proof
// 4. Server verifies payment and grants access
//
// For subscription/checkout use, we adapt the flow:
// 1. CreateCheckoutSession → returns a payment request (amount, recipient, chain)
// 2. Frontend handles payment via wallet (MetaMask, Coinbase Wallet, etc.)
// 3. Frontend calls back with tx hash → VerifyWebhook validates on-chain
//
// Reference: https://www.x402.org/

const (
	// x402FacilitatorURL is the default x402 payment facilitator endpoint.
	// In production, this should be configurable.
	x402FacilitatorURL = "https://x402.org/api/v1"
)

// X402Gateway implements the Gateway interface for x402 protocol payments.
type X402Gateway struct {
	// RecipientAddress is the wallet address that receives payments.
	RecipientAddress string
	// Chain is the blockchain network (e.g. "base", "ethereum", "base-sepolia").
	Chain string
	// FacilitatorURL is the x402 facilitator API endpoint (optional, for hosted verification).
	FacilitatorURL string
	// VerifyEndpoint is the endpoint to verify payment proofs (on-chain or via facilitator).
	VerifyEndpoint string

	httpClient *http.Client
}

// X402Config holds configuration for the x402 gateway.
type X402Config struct {
	RecipientAddress string `json:"recipient_address" yaml:"recipient_address"`
	Chain            string `json:"chain" yaml:"chain"`                     // "base", "ethereum", "base-sepolia"
	FacilitatorURL   string `json:"facilitator_url" yaml:"facilitator_url"` // optional
	VerifyEndpoint   string `json:"verify_endpoint" yaml:"verify_endpoint"` // optional
}

// NewX402Gateway creates a new x402 payment gateway.
func NewX402Gateway(cfg X402Config) *X402Gateway {
	facilitator := cfg.FacilitatorURL
	if facilitator == "" {
		facilitator = x402FacilitatorURL
	}
	return &X402Gateway{
		RecipientAddress: cfg.RecipientAddress,
		Chain:            cfg.Chain,
		FacilitatorURL:   facilitator,
		VerifyEndpoint:   cfg.VerifyEndpoint,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (g *X402Gateway) Name() string {
	return "x402"
}

// CreateCheckoutSession returns a payment request that the frontend wallet can fulfill.
// Instead of a redirect URL, it returns the payment parameters for wallet interaction.
func (g *X402Gateway) CreateCheckoutSession(params *CheckoutParams) (*CheckoutResult, error) {
	if g.RecipientAddress == "" {
		return nil, fmt.Errorf("x402: recipient address not configured")
	}

	// Build the x402 payment requirement
	// The frontend will use this to construct the payment via a Web3 wallet
	paymentReq := map[string]interface{}{
		"x402Version": 1,
		"accepts": []map[string]interface{}{
			{
				"scheme":            "exact",
				"network":           g.Chain,
				"maxAmountRequired": params.Amount, // in smallest unit (wei for ETH, satoshi for BTC)
				"resource":          params.OrderNo,
				"description":       params.ProductName,
				"payTo":             g.RecipientAddress,
				"extra": map[string]string{
					"order_no": params.OrderNo,
					"currency": params.Currency,
				},
			},
		},
		"metadata": params.Metadata,
	}

	paymentJSON, err := json.Marshal(paymentReq)
	if err != nil {
		return nil, fmt.Errorf("x402: failed to marshal payment request: %w", err)
	}

	return &CheckoutResult{
		SessionID:   params.OrderNo,
		RedirectURL: "", // No redirect — frontend handles via wallet
		ProviderRef: string(paymentJSON),
		// ProviderRef contains the full x402 payment requirement JSON
		// Frontend parses this and presents wallet payment UI
	}, nil
}

// Refund is not implemented for this gateway yet. Returning an error keeps the
// caller from marking an order refunded without an actual reversal.
func (g *X402Gateway) Refund(orderRef string, amount int64, currency string) error {
	return fmt.Errorf("x402gateway: refunds are not supported yet")
}

// VerifyWebhook verifies an x402 payment proof.
// The payload should contain:
//
//	{
//	  "order_no": "...",
//	  "tx_hash": "0x...",
//	  "chain": "base",
//	  "payer_address": "0x...",
//	  "payment_proof": "..." (optional: x402 payment header value)
//	}
func (g *X402Gateway) VerifyWebhook(payload []byte, signature string) (*WebhookEvent, error) {
	var proof struct {
		OrderNo      string `json:"order_no"`
		TxHash       string `json:"tx_hash"`
		Chain        string `json:"chain"`
		PayerAddress string `json:"payer_address"`
		PaymentProof string `json:"payment_proof"` // x402 X-PAYMENT header value
	}

	if err := json.Unmarshal(payload, &proof); err != nil {
		return nil, fmt.Errorf("x402: failed to parse payment proof: %w", err)
	}

	if proof.OrderNo == "" || proof.TxHash == "" {
		return nil, fmt.Errorf("x402: missing order_no or tx_hash in payment proof")
	}

	// Verify the payment on-chain via facilitator or direct RPC. When the verifier
	// reports the settled amount/currency, surface it so the order processor can
	// assert it matches the expected order amount (prevents underpayment).
	verified, amountMinor, currency, err := g.verifyPayment(proof.TxHash, proof.Chain, proof.PaymentProof)
	if err != nil {
		return nil, fmt.Errorf("x402: payment verification failed: %w", err)
	}

	now := time.Now()
	status := "failed"
	eventType := "payment.failed"
	if verified {
		status = "paid"
		eventType = "payment.completed"
	}

	return &WebhookEvent{
		Type:        eventType,
		OrderNo:     proof.OrderNo,
		TradeNo:     proof.TxHash,
		Status:      status,
		AmountMinor: amountMinor,
		Currency:    currency,
		PaidAt:      &now,
		RawData: map[string]interface{}{
			"chain":         proof.Chain,
			"payer_address": proof.PayerAddress,
			"tx_hash":       proof.TxHash,
		},
	}, nil
}

// verifyPayment checks that a transaction is valid and confirmed.
// Returns (valid, amountMinor, currency, err). amountMinor is the settled amount in
// the smallest unit when the verifier reports it (0 otherwise). Uses the x402
// facilitator API if configured, otherwise a custom verify endpoint.
func (g *X402Gateway) verifyPayment(txHash, chain, paymentProof string) (bool, int64, string, error) {
	// If facilitator is configured and we have a payment proof, verify via facilitator
	if g.FacilitatorURL != "" && paymentProof != "" {
		return g.verifyViaFacilitator(paymentProof)
	}

	// If a custom verify endpoint is configured, use it
	if g.VerifyEndpoint != "" {
		return g.verifyViaEndpoint(txHash, chain)
	}

	// Fallback: reject — no verification method is available
	// TODO: Add direct on-chain verification via eth_getTransactionReceipt
	return false, 0, "", fmt.Errorf("x402: no verification method configured (set facilitator_url or custom verify endpoint)")
}

// x402VerifyResponse is the verification response shape. amount_minor / currency are
// optional; when a facilitator reports them, the order processor enforces the amount.
type x402VerifyResponse struct {
	Valid       bool   `json:"valid"`
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

// verifyViaFacilitator verifies the x402 payment proof through the facilitator API.
func (g *X402Gateway) verifyViaFacilitator(paymentProof string) (bool, int64, string, error) {
	reqBody, _ := json.Marshal(map[string]string{
		"payment": paymentProof,
	})

	resp, err := g.httpClient.Post(
		g.FacilitatorURL+"/verify",
		"application/json",
		bytes.NewReader(reqBody),
	)
	if err != nil {
		return false, 0, "", fmt.Errorf("facilitator request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return false, 0, "", fmt.Errorf("facilitator returned %d: %s", resp.StatusCode, string(body))
	}

	var result x402VerifyResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return false, 0, "", fmt.Errorf("failed to parse facilitator response: %w", err)
	}

	return result.Valid, result.AmountMinor, result.Currency, nil
}

// verifyViaEndpoint calls a custom verification endpoint.
func (g *X402Gateway) verifyViaEndpoint(txHash, chain string) (bool, int64, string, error) {
	reqBody, _ := json.Marshal(map[string]string{
		"tx_hash": txHash,
		"chain":   chain,
	})

	resp, err := g.httpClient.Post(
		g.VerifyEndpoint,
		"application/json",
		bytes.NewReader(reqBody),
	)
	if err != nil {
		return false, 0, "", fmt.Errorf("verify endpoint request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return false, 0, "", fmt.Errorf("verify endpoint returned %d: %s", resp.StatusCode, string(body))
	}

	var result x402VerifyResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return false, 0, "", fmt.Errorf("failed to parse verify response: %w", err)
	}

	return result.Valid, result.AmountMinor, result.Currency, nil
}
