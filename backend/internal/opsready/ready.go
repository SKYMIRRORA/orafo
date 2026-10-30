// Package opsready validates shared process readiness flags for api/worker
// without rewriting every command entrypoint (CMD-01).
package opsready

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

// Report is a snapshot of operator-facing readiness for billing, sandbox and objectstore.
type Report struct {
	BillingPaymentReady bool     `json:"billingPaymentReady"`
	BillingMissing      []string `json:"billingMissing,omitempty"`
	SandboxConfigured   bool     `json:"sandboxConfigured"`
	SandboxMissing      []string `json:"sandboxMissing,omitempty"`
	ObjectStoreReady    bool     `json:"objectStoreReady"`
	ObjectStoreMissing  []string `json:"objectStoreMissing,omitempty"`
	ObjectStoreOptional bool     `json:"objectStoreOptional"`
}

// FromEnv inspects the process environment. Object store remains optional:
// empty ORAFO_S3_ENDPOINT means local/disk-only, not a hard fail.
func FromEnv(getenv func(string) string) Report {
	if getenv == nil {
		getenv = os.Getenv
	}
	r := Report{ObjectStoreOptional: true}
	r.BillingPaymentReady, r.BillingMissing = billing(getenv)
	r.SandboxConfigured, r.SandboxMissing = sandbox(getenv)
	r.ObjectStoreReady, r.ObjectStoreMissing = objectStore(getenv)
	return r
}

func billing(getenv func(string) string) (bool, []string) {
	var missing []string
	raw := strings.TrimSpace(getenv("ORAFO_BILLING_CHECKOUT_URL"))
	secret := getenv("ORAFO_BILLING_WEBHOOK_SECRET")
	if raw == "" {
		missing = append(missing, "ORAFO_BILLING_CHECKOUT_URL")
	} else if u, err := url.Parse(raw); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		missing = append(missing, "ORAFO_BILLING_CHECKOUT_URL(valid_https)")
	}
	if len(secret) < 32 {
		missing = append(missing, "ORAFO_BILLING_WEBHOOK_SECRET(len>=32)")
	}
	return len(missing) == 0, missing
}

func sandbox(getenv func(string) string) (bool, []string) {
	var missing []string
	// Presence of either sandbox or python sandbox pair is enough for "configured";
	// workers still decide which profile they need.
	hasNode := strings.TrimSpace(getenv("ORAFO_SANDBOX_URL")) != "" && strings.TrimSpace(getenv("ORAFO_SANDBOX_TOKEN")) != ""
	hasPython := strings.TrimSpace(getenv("ORAFO_PYTHON_SANDBOX_URL")) != "" && strings.TrimSpace(getenv("ORAFO_PYTHON_SANDBOX_TOKEN")) != ""
	if !hasNode {
		missing = append(missing, "ORAFO_SANDBOX_URL+TOKEN")
	}
	if !hasPython {
		missing = append(missing, "ORAFO_PYTHON_SANDBOX_URL+TOKEN")
	}
	return hasNode || hasPython, missing
}

func objectStore(getenv func(string) string) (bool, []string) {
	endpoint := strings.TrimSpace(getenv("ORAFO_S3_ENDPOINT"))
	if endpoint == "" {
		return false, nil // optional: not configured
	}
	var missing []string
	if strings.TrimSpace(getenv("ORAFO_S3_BUCKET")) == "" {
		missing = append(missing, "ORAFO_S3_BUCKET")
	}
	if strings.TrimSpace(getenv("ORAFO_S3_ACCESS_KEY")) == "" && strings.TrimSpace(getenv("ORAFO_S3_CREDENTIALS_FILE")) == "" {
		missing = append(missing, "ORAFO_S3_ACCESS_KEY|ORAFO_S3_CREDENTIALS_FILE")
	}
	return len(missing) == 0, missing
}

// Summary is a single-line operator message including missing diagnostics.
func (r Report) Summary() string {
	parts := []string{
		fmt.Sprintf("billingPaymentReady=%v", r.BillingPaymentReady),
		fmt.Sprintf("sandboxConfigured=%v", r.SandboxConfigured),
		fmt.Sprintf("objectStoreReady=%v", r.ObjectStoreReady),
		fmt.Sprintf("objectStoreOptional=%v", r.ObjectStoreOptional),
	}
	if len(r.BillingMissing) > 0 {
		parts = append(parts, "billingMissing="+strings.Join(r.BillingMissing, ","))
	}
	if len(r.SandboxMissing) > 0 {
		parts = append(parts, "sandboxMissing="+strings.Join(r.SandboxMissing, ","))
	}
	if len(r.ObjectStoreMissing) > 0 {
		parts = append(parts, "objectStoreMissing="+strings.Join(r.ObjectStoreMissing, ","))
	}
	return strings.Join(parts, " ")
}
