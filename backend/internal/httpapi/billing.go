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
	"time"
)

func billingCheckout() string {
	raw := os.Getenv("ORAFO_BILLING_CHECKOUT_URL")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(os.Getenv("ORAFO_BILLING_WEBHOOK_SECRET")) < 32 {
		return ""
	}
	return raw
}
func (s *Server) registerBilling(r chi.Router) {
	r.Post("/billing/payment-webhook", s.billingWebhook)
	r.Group(func(r chi.Router) {
		r.Use(s.authenticate)
		r.Get("/billing", func(w http.ResponseWriter, r *http.Request) {
			p, _ := Principal(r)
			a, err := s.Store.BillingAccount(r.Context(), p)
			if err != nil {
				fail(w, r, err)
				return
			}
			a["plans"] = data.BillingPlans
			a["paymentReady"] = billingCheckout() != ""
			a["checkoutBase"] = billingCheckout()
			usage, err := s.Store.CapacityUsage(r.Context(), p.WorkspaceID)
			if err != nil {
				fail(w, r, err)
				return
			}
			a["capacity"] = usage
			a["capacities"] = data.CapacityCatalog()
			a["unsubscribedCapacity"] = data.UnsubscribedCapacity()
			respond(w, 200, a)
		})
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
			id, err := s.Store.CreateBillingOrder(r.Context(), p, in)
			if err != nil {
				fail(w, r, err)
				return
			}
			checkout := ""
			if raw := billingCheckout(); raw != "" {
				u, _ := url.Parse(raw)
				q := u.Query()
				q.Set("order_id", id)
				u.RawQuery = q.Encode()
				checkout = u.String()
			}
			respond(w, 201, domain.Row{"id": id, "checkoutUrl": checkout})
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
