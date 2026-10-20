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
