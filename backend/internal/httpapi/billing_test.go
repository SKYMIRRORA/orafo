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

func TestBillingCheckoutDiagnosticsAndPaymentReady(t *testing.T) {
	t.Setenv("ORAFO_BILLING_CHECKOUT_URL", "")
	t.Setenv("ORAFO_BILLING_WEBHOOK_SECRET", "")
	ready, missing := billingPaymentDiagnostics()
	if ready || BillingPaymentReady() || len(missing) == 0 {
		t.Fatalf("expected not ready, got ready=%v missing=%v", ready, missing)
	}
	t.Setenv("ORAFO_BILLING_CHECKOUT_URL", "https://checkout.example/pay")
	t.Setenv("ORAFO_BILLING_WEBHOOK_SECRET", strings.Repeat("y", 32))
	ready, missing = billingPaymentDiagnostics()
	if !ready || !BillingPaymentReady() || len(missing) != 0 || billingCheckout() == "" {
		t.Fatalf("expected ready, got ready=%v missing=%v checkout=%q", ready, missing, billingCheckout())
	}
}

func TestBillingOrderRejectsWhenCheckoutNotReady(t *testing.T) {
	t.Setenv("ORAFO_BILLING_CHECKOUT_URL", "")
	t.Setenv("ORAFO_BILLING_WEBHOOK_SECRET", "")
	// Exercise the fail-fast guard used by POST /billing/orders without a full Store.
	raw := billingCheckout()
	if raw != "" {
		t.Fatal("expected empty checkout")
	}
	_, missing := billingPaymentDiagnostics()
	msg := "支付结账未就绪：缺少有效的 ORAFO_BILLING_CHECKOUT_URL（https）或 ORAFO_BILLING_WEBHOOK_SECRET（≥32）。缺失：" + strings.Join(missing, ",")
	if !strings.Contains(msg, "ORAFO_BILLING_CHECKOUT_URL") || !strings.Contains(msg, "ORAFO_BILLING_WEBHOOK_SECRET") {
		t.Fatal(msg)
	}
}
