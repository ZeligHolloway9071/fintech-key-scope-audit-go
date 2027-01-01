package main

import (
	"fmt"
	"net/http"
	"os"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() (err error) {
	client, err := NewClient()
	if err != nil {
		return err
	}
	audit, err := client.Audit()
	if err != nil {
		return err
	}
	fmt.Printf("keys=%d hard_cap_usd=%.2f period=%s\n", len(audit.Keys), audit.Budget.HardCapUSD, audit.Budget.Period)
	for _, key := range audit.Keys {
		fmt.Printf("key=%s name=%s payment_action=%t scopes=%v\n", key.ID, key.Name, allowPaymentAction(key.Scopes), key.Scopes)
	}

	// A temporary key is used for the rotation demonstration. Store the clear key once; it cannot be retrieved again.
	var created struct {
		ID  string `json:"id"`
		Key string `json:"key"`
	}
	if err := client.Do(http.MethodPost, "/account/keys/create", map[string]any{"name": "rotation-check", "scopes": []string{"payments.write"}, "idempotency_key": "rotation-check-2026-10-24"}, &created); err != nil {
		return err
	}
	defer func() {
		if cleanupErr := client.Do(http.MethodDelete, "/account/keys/revoke/"+created.ID, nil, nil); err == nil && cleanupErr != nil {
			err = fmt.Errorf("revoke temporary key: %w", cleanupErr)
		}
	}()
	fmt.Println("temporary key created; store the clear key now, it cannot be retrieved a second time")
	if err := client.Do(http.MethodPost, "/account/keys/rotate/"+created.ID, map[string]any{"grace_hours": 24, "idempotency_key": "rotate-rotation-check-2026-10-24"}, nil); err != nil {
		return err
	}

	var webhook struct {
		WebhookID string `json:"webhook_id"`
	}
	if err := client.Do(http.MethodPost, "/account/webhooks/register", map[string]any{"url": "https://example.invalid/fintech-events", "events": []string{"topup.succeeded", "topup.failed"}, "secret": "audit-webhook-secret"}, &webhook); err != nil {
		return err
	}
	if webhook.WebhookID == "" {
		return fmt.Errorf("webhook registration returned no webhook_id")
	}
	defer func() {
		if cleanupErr := client.Do(http.MethodDelete, "/account/webhooks/delete/"+webhook.WebhookID, nil, nil); err == nil && cleanupErr != nil {
			err = fmt.Errorf("delete temporary webhook: %w", cleanupErr)
		}
	}()
	var deliveries any
	if err := client.Do(http.MethodGet, "/account/webhooks/deliveries/"+webhook.WebhookID, nil, &deliveries); err != nil {
		return err
	}
	if !verifyWebhook("audit-webhook-secret", os.Getenv("WEBHOOK_SIGNATURE"), []byte(os.Getenv("WEBHOOK_PAYLOAD"))) {
		fmt.Println("webhook signature check: rejected")
	} else {
		fmt.Println("webhook signature check: accepted")
	}
	var document any
	markdown := fmt.Sprintf("# Fintech key access review\n\nGenerated from the account audit on %s.", time.Now().UTC().Format("2006-01-02"))
	if err := client.Do(http.MethodPost, "/pdf/generate", map[string]any{"markdown": markdown, "page_size": "A4", "orientation": "portrait", "store": false}, &document); err != nil {
		return err
	}
	fmt.Println("dated access review document requested")
	return nil
}
