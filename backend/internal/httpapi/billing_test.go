package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBillingWebhookRejectsUnsigned(t *testing.T) {
	t.Setenv("ORAFO_BILLING_WEBHOOK_SECRET", strings.Repeat("x", 32))
	s := &Server{}
	r := httptest.NewRequest("POST", "/api/v1/billing/payment-webhook", strings.NewReader(`{"orderId":"fake"}`))
	w := httptest.NewRecorder()
	s.billingWebhook(w, r)
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
}

func TestBillingCheckoutRequiresHTTPSAndSignedFulfillment(t *testing.T) {
	t.Setenv("ORAFO_BILLING_WEBHOOK_SECRET", strings.Repeat("x", 32))
	for _, raw := range []string{"", "http://checkout.example/pay", "javascript:alert(1)", "https://user:secret@checkout.example/pay", "https://checkout.example/pay#private"} {
		t.Setenv("ORAFO_BILLING_CHECKOUT_URL", raw)
		if billingCheckout() != "" {
			t.Fatalf("unsafe checkout admitted: %q", raw)
		}
	}
	t.Setenv("ORAFO_BILLING_CHECKOUT_URL", "https://checkout.example/pay?source=orafo")
	if billingCheckout() == "" {
		t.Fatal("configured checkout rejected")
	}
	t.Setenv("ORAFO_BILLING_WEBHOOK_SECRET", "")
	if billingCheckout() != "" {
		t.Fatal("checkout without trusted fulfillment accepted")
	}
}
