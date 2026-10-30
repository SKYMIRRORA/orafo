package opsready

import (
	"strings"
	"testing"
)

func TestFromEnvBillingSandboxObjectStore(t *testing.T) {
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	r := FromEnv(get)
	if r.BillingPaymentReady || r.SandboxConfigured || r.ObjectStoreReady {
		t.Fatalf("empty env should be unreadied: %+v", r)
	}
	if len(r.BillingMissing) == 0 {
		t.Fatal("expected billing missing diagnostics")
	}
	sum := r.Summary()
	if !strings.Contains(sum, "billingMissing=") || !strings.Contains(sum, "sandboxMissing=") {
		t.Fatalf("summary should list missing diagnostics: %q", sum)
	}
	env["ORAFO_BILLING_CHECKOUT_URL"] = "https://checkout.example/pay"
	env["ORAFO_BILLING_WEBHOOK_SECRET"] = "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
	env["ORAFO_SANDBOX_URL"] = "https://127.0.0.1:9"
	env["ORAFO_SANDBOX_TOKEN"] = "tok"
	env["ORAFO_S3_ENDPOINT"] = "https://s3.example"
	env["ORAFO_S3_BUCKET"] = "orafo"
	env["ORAFO_S3_ACCESS_KEY"] = "ak"
	r = FromEnv(get)
	if !r.BillingPaymentReady || !r.SandboxConfigured || !r.ObjectStoreReady {
		t.Fatalf("expected ready: %+v", r)
	}
	if r.Summary() == "" || strings.Contains(r.Summary(), "billingMissing=") {
		t.Fatalf("ready summary unexpected: %q", r.Summary())
	}
}

func TestObjectStorePartialConfigSurfacesMissing(t *testing.T) {
	env := map[string]string{"ORAFO_S3_ENDPOINT": "https://s3.example"}
	r := FromEnv(func(k string) string { return env[k] })
	if r.ObjectStoreReady || len(r.ObjectStoreMissing) == 0 {
		t.Fatalf("partial S3 config should report missing: %+v", r)
	}
	if !strings.Contains(r.Summary(), "objectStoreMissing=") {
		t.Fatalf("summary missing objectStoreMissing: %q", r.Summary())
	}
}
