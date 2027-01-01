package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestPaymentActionRequiresExplicitWriteScope(t *testing.T) {
	cases := []struct {
		name   string
		scopes []string
		want   bool
	}{
		{"read-only key", []string{"payments.read", "audit.read"}, false},
		{"payment key", []string{"payments.read", "payments.write"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := allowPaymentAction(tc.scopes); got != tc.want {
				t.Fatalf("allowPaymentAction(%v) = %t, want %t", tc.scopes, got, tc.want)
			}
		})
	}
}

func TestWebhookSignature(t *testing.T) {
	h := hmac.New(sha256.New, []byte("audit-webhook-secret"))
	h.Write([]byte("topup.succeeded"))
	if !verifyWebhook("audit-webhook-secret", hex.EncodeToString(h.Sum(nil)), []byte("topup.succeeded")) {
		t.Fatal("expected the signed event to pass verification")
	}
	if verifyWebhook("audit-webhook-secret", "bad", []byte("topup.succeeded")) {
		t.Fatal("expected an invalid signature to be rejected")
	}
}
