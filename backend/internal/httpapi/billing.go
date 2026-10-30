package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"net/url"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"strconv"
	"strings"
	"time"
)

// billingCheckout returns the configured HTTPS checkout base URL only when both
// ORAFO_BILLING_CHECKOUT_URL and a webhook secret (>=32 chars) are present.
// Missing or unsafe values yield "" — never a fabricated URL (H-01).
func billingCheckout() string {
	raw := os.Getenv("ORAFO_BILLING_CHECKOUT_URL")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" || len(os.Getenv("ORAFO_BILLING_WEBHOOK_SECRET")) < 32 {
		return ""
	}
	return raw
}

// BillingPaymentReady is true only when checkout URL + webhook secret pass billingCheckout.
func BillingPaymentReady() bool { return billingCheckout() != "" }

// billingPaymentDiagnostics lists missing payment prerequisites for readiness/API.
func billingPaymentDiagnostics() (ready bool, missing []string) {
	raw := strings.TrimSpace(os.Getenv("ORAFO_BILLING_CHECKOUT_URL"))
	secret := os.Getenv("ORAFO_BILLING_WEBHOOK_SECRET")
	if raw == "" {
		missing = append(missing, "ORAFO_BILLING_CHECKOUT_URL")
	} else {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
			missing = append(missing, "ORAFO_BILLING_CHECKOUT_URL(valid_https)")
		}
	}
	if len(secret) < 32 {
		missing = append(missing, "ORAFO_BILLING_WEBHOOK_SECRET(len>=32)")
	}
	return len(missing) == 0 && billingCheckout() != "", missing
}
func (s *Server) registerBilling(r chi.Router) {
	r.Post("/billing/payment-webhook", s.billingWebhook)
	r.Group(func(r chi.Router) {
		r.Use(s.authenticate)
		r.Get("/billing/projects/{projectID}/settled", s.projectSettledCredits)
		r.Get("/billing", func(w http.ResponseWriter, r *http.Request) {
			p, _ := Principal(r)
			a, err := s.Store.BillingAccount(r.Context(), p)
			if err != nil {
				fail(w, r, err)
				return
			}
			a["plans"] = data.BillingPlans
			payReady, payMissing := billingPaymentDiagnostics()
			a["paymentReady"] = payReady
			a["paymentMissing"] = payMissing
			a["checkoutBase"] = billingCheckout()
			usage, err := s.Store.CapacityUsage(r.Context(), p.WorkspaceID)
			if err != nil {
				fail(w, r, err)
				return
			}
			a["capacity"] = usage
			a["capacities"] = data.CapacityCatalog()
			a["unsubscribedCapacity"] = data.UnsubscribedCapacity()
			intent, intentRevision, err := s.Store.PlanIntent(r.Context(), p.WorkspaceID)
			if err != nil {
				fail(w, r, err)
				return
			}
			settled, err := s.Store.SettledCredits(r.Context(), p.WorkspaceID)
			if err != nil {
				fail(w, r, err)
				return
			}
			catalog, catalogErr := data.ParseRedeemCatalog(os.Getenv("ORAFO_REDEEM_CODES"))
			a["planIntent"] = intent
			a["planIntentRevision"] = intentRevision
			a["settledCredits"] = settled
			a["redemptionConfigured"] = catalogErr == nil && len(catalog) > 0
			respond(w, 200, a)
		})
		r.Post("/billing/redemptions", s.redeemCode)
		r.Get("/billing/redemptions/{codeDigest}", s.redemptionReceipt)
		r.Put("/billing/plan-intent", s.savePlanIntent)
		r.Delete("/billing/plan-intent", s.clearPlanIntent)
		r.Get("/account/preferences", s.accountPreferences)
		r.Put("/account/preferences", s.saveAccountPreferences)
		r.Get("/billing/orders", func(w http.ResponseWriter, r *http.Request) {
			p, _ := Principal(r)
			out, e := s.Store.BillingOrdersPage(r.Context(), p, data.ReadListQuery{BeforeID: r.URL.Query().Get("before"), Query: r.URL.Query().Get("q"), Status: r.URL.Query().Get("status"), From: r.URL.Query().Get("from"), To: r.URL.Query().Get("to")})
			if e != nil {
				fail(w, r, e)
				return
			}
			w.Header().Set("Cache-Control", "private, no-store")
			respond(w, 200, out)
		})
		r.Get("/billing/change-schedule", func(w http.ResponseWriter, r *http.Request) {
			p, _ := Principal(r)
			out, e := s.Store.BillingChangeSchedule(r.Context(), p)
			if e != nil {
				fail(w, r, e)
				return
			}
			w.Header().Set("Cache-Control", "private, no-store")
			respond(w, 200, domain.Row{"item": out})
		})
		change := func(cancel bool) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				var in data.BillingChangeSchedule
				if !messageDecode(w, r, &in, "revision") {
					return
				}
				p, _ := Principal(r)
				out, e := s.Store.SaveBillingChangeSchedule(r.Context(), p, in, cancel)
				if e != nil {
					fail(w, r, e)
					return
				}
				w.Header().Set("Cache-Control", "private, no-store")
				respond(w, 200, domain.Row{"item": out})
			}
		}
		r.Post("/billing/change-schedule", change(false))
		r.Post("/billing/change-schedule/cancel", change(true))
		r.Post("/billing/orders", func(w http.ResponseWriter, r *http.Request) {
			p, _ := Principal(r)
			var in data.BillingPurchase
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
				fail(w, r, domain.E("invalid_argument", "订单内容无效"))
				return
			}
			raw := billingCheckout()
			if raw == "" {
				_, missing := billingPaymentDiagnostics()
				fail(w, r, domain.E("failed_precondition", "支付结账未就绪：缺少有效的 ORAFO_BILLING_CHECKOUT_URL（https）或 ORAFO_BILLING_WEBHOOK_SECRET（≥32）。缺失："+strings.Join(missing, ",")))
				return
			}
			id, err := s.Store.CreateBillingOrder(r.Context(), p, in)
			if err != nil {
				fail(w, r, err)
				return
			}
			u, _ := url.Parse(raw)
			q := u.Query()
			q.Set("order_id", id)
			u.RawQuery = q.Encode()
			respond(w, 201, domain.Row{"id": id, "checkoutUrl": u.String()})
		})
		r.Post("/billing/quote", s.billingQuote)
		r.Post("/billing/orders/{orderID}/cancel", func(w http.ResponseWriter, r *http.Request) {
			p, _ := Principal(r)
			if err := s.Store.CancelBillingOrder(r.Context(), p, chi.URLParam(r, "orderID")); err != nil {
				fail(w, r, err)
				return
			}
			respond(w, 200, domain.Row{"ok": true})
		})
	})
}

func (s *Server) billingWebhook(w http.ResponseWriter, r *http.Request) {
	secret := os.Getenv("ORAFO_BILLING_WEBHOOK_SECRET")
	stamp := r.Header.Get("X-Billing-Timestamp")
	ts, err := strconv.ParseInt(stamp, 10, 64)
	if len(secret) < 32 || err != nil || ts < time.Now().Unix()-300 || ts > time.Now().Unix()+300 {
		http.Error(w, "invalid signature", 401)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
	if err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(stamp + "."))
	mac.Write(body)
	sig, err := hex.DecodeString(r.Header.Get("X-Billing-Signature"))
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		http.Error(w, "invalid signature", 401)
		return
	}
	var in struct {
		OrderID    string `json:"orderId"`
		PaymentRef string `json:"paymentRef"`
		AmountFen  int64  `json:"amountFen"`
	}
	if json.Unmarshal(body, &in) != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	if err = s.Store.FulfillBillingOrder(r.Context(), in.OrderID, in.PaymentRef, in.AmountFen); err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, domain.Row{"ok": true})
}
