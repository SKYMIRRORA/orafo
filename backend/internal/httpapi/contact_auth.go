package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// Implementations never expose a code or provider credential to the browser.
// Tests inject an in-process recorder; production uses TLS SMTP / HTTPS relay.
type ContactCodeSender interface {
	Secret() []byte
	Ready(method string) (bool, string)
	Send(ctx context.Context, method, address, code, purpose string) error
}

const contactPeerContext contextKey = "orafo.contact-peer"

// Capture the transport peer before chi.RealIP can replace it from untrusted
// forwarding headers. Only an explicitly trusted proxy can supply a client IP.
func (s *Server) preserveContactPeer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer := contactClientIP(r.RemoteAddr, strings.Join(r.Header.Values("X-Forwarded-For"), ","), s.contactTrustedProxies)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), contactPeerContext, peer)))
	})
}

func contactClientIP(remote, forwarded string, trusted []string) string {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	peer := net.ParseIP(host)
	if peer == nil {
		return "unknown"
	}
	isTrusted := func(ip net.IP) bool {
		for _, cidr := range trusted {
			_, block, e := net.ParseCIDR(strings.TrimSpace(cidr))
			if e == nil && block.Contains(ip) {
				return true
			}
		}
		return false
	}
	if !isTrusted(peer) || forwarded == "" || len(forwarded) > 2048 {
		return peer.String()
	}
	parts := strings.Split(forwarded, ",")
	if len(parts) > 32 {
		return peer.String()
	}
	current := peer
	for i := len(parts) - 1; i >= 0 && isTrusted(current); i-- {
		candidate := net.ParseIP(strings.TrimSpace(parts[i]))
		if candidate == nil {
			return peer.String()
		}
		current = candidate
	}
	return current.String()
}

func contactPeer(r *http.Request) string {
	peer, _ := r.Context().Value(contactPeerContext).(string)
	if peer == "" {
		return "unknown"
	}
	return peer
}

func decodeContact(w http.ResponseWriter, r *http.Request, out any) error {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return domain.E("forbidden", "请从本站打开登录或账户设置")
	}
	if r.Header.Get("Content-Type") != "application/json" && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json;") {
		return domain.E("invalid_argument", "请使用 JSON 请求")
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return domain.E("invalid_argument", "登录请求无效或包含未知字段")
	}
	if err := d.Decode(&struct{}{}); err != io.EOF {
		return domain.E("invalid_argument", "请求只能包含一个 JSON 对象")
	}
	return nil
}

func (s *Server) contactReady(method string) (bool, string) {
	if s.ContactDelivery == nil {
		return false, "发送服务尚未配置"
	}
	return s.ContactDelivery.Ready(method)
}

// A wrong password or OTP in an authenticated security form is a rejected
// proof, not an expired browser session. Keep the existing session/UI draft.
func failContactProof(w http.ResponseWriter, r *http.Request, err error) {
	var failure *domain.Error
	if errors.As(err, &failure) && failure.Code == "unauthenticated" {
		err = domain.E("contact_verification_failed", failure.Message)
	}
	fail(w, r, err)
}

func (s *Server) registerPublicContactAuth(r chi.Router) {
	r.Get("/auth/methods", s.contactMethods)
	r.Post("/auth/code/request", s.requestContactLoginCode)
	r.Post("/auth/code/login", s.contactCodeLogin)
}

func (s *Server) registerPrivateContactAuth(r chi.Router) {
	r.Get("/auth/login-settings", s.contactLoginSettings)
	r.Put("/auth/login-settings", s.saveContactLoginSettings)
	r.Get("/auth/contacts", s.contacts)
	r.Post("/auth/contacts/code", s.requestContactBindCode)
	r.Post("/auth/contacts", s.bindContact)
	r.Post("/auth/contacts/{method}/remove", s.removeContact)
}

func (s *Server) contactMethods(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	settings, err := s.Store.LoginMethods(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	email, _ := s.contactReady("email")
	phone, _ := s.contactReady("phone")
	respond(w, 200, domain.Row{"password": true, "email": settings.EmailEnabled && email, "phone": settings.PhoneEnabled && phone})
}

func contactBrowserPrincipal(w http.ResponseWriter, r *http.Request, admin bool) (data.Principal, bool) {
	ss, ok := Session(r)
	if !ok || ss.Principal.TokenScope != "" || (admin && !ss.Developer) {
		fail(w, r, domain.E("forbidden", "请使用具有相应权限的浏览器账户"))
		return data.Principal{}, false
	}
	return ss.Principal, true
}

func (s *Server) contactSettingsView(settings data.LoginMethodSettings) domain.Row {
	email, emailReason := s.contactReady("email")
	phone, phoneReason := s.contactReady("phone")
	return domain.Row{"revision": settings.Revision, "emailEnabled": settings.EmailEnabled, "phoneEnabled": settings.PhoneEnabled, "updatedAt": settings.UpdatedAt, "emailReady": email, "phoneReady": phone, "emailReason": emailReason, "phoneReason": phoneReason}
}

func (s *Server) contactLoginSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if _, ok := contactBrowserPrincipal(w, r, true); !ok {
		return
	}
	settings, err := s.Store.LoginMethods(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, s.contactSettingsView(settings))
}

func (s *Server) saveContactLoginSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	p, ok := contactBrowserPrincipal(w, r, true)
	if !ok {
		return
	}
	var input struct {
		ExpectedRevision *int64 `json:"expectedRevision"`
		EmailEnabled     *bool  `json:"emailEnabled"`
		PhoneEnabled     *bool  `json:"phoneEnabled"`
	}
	if err := decodeContact(w, r, &input); err != nil {
		fail(w, r, err)
		return
	}
	if input.ExpectedRevision == nil || *input.ExpectedRevision < 1 || input.EmailEnabled == nil || input.PhoneEnabled == nil {
		fail(w, r, domain.E("invalid_argument", "请完整提交当前版本和两项登录设置"))
		return
	}
	current, err := s.Store.LoginMethods(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	if current.Revision != *input.ExpectedRevision {
		fail(w, r, domain.E("conflict", "登录设置已在其他地方更新，请重新读取"))
		return
	}
	for method, newlyEnabled := range map[string]bool{"email": *input.EmailEnabled && !current.EmailEnabled, "phone": *input.PhoneEnabled && !current.PhoneEnabled} {
		if ready, _ := s.contactReady(method); newlyEnabled && !ready {
			fail(w, r, domain.E("dependency_unavailable", "请先配置所选登录方式的发送服务和验证码密钥"))
			return
		}
	}
	settings, err := s.Store.SaveLoginMethods(r.Context(), p, *input.ExpectedRevision, *input.EmailEnabled, *input.PhoneEnabled)
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, s.contactSettingsView(settings))
}

func (s *Server) requestContactLoginCode(w http.ResponseWriter, r *http.Request) {
	s.requestContactCode(w, r, data.Principal{}, "login")
}

func (s *Server) requestContactBindCode(w http.ResponseWriter, r *http.Request) {
	p, ok := contactBrowserPrincipal(w, r, false)
	if ok {
		s.requestContactCode(w, r, p, "bind")
	}
}

func (s *Server) requestContactCode(w http.ResponseWriter, r *http.Request, p data.Principal, purpose string) {
	w.Header().Set("Cache-Control", "private, no-store")
	var input struct {
		Method   string  `json:"method"`
		Address  string  `json:"address"`
		Password *string `json:"password,omitempty"`
	}
	if err := decodeContact(w, r, &input); err != nil {
		fail(w, r, err)
		return
	}
	if purpose == "login" && input.Password != nil {
		fail(w, r, domain.E("invalid_argument", "验证码登录不接收账户密码"))
		return
	}
	if input.Method != "email" && input.Method != "phone" {
		fail(w, r, domain.E("invalid_argument", "请选择邮箱或手机号"))
		return
	}
	if ready, _ := s.contactReady(input.Method); !ready {
		fail(w, r, domain.E("dependency_unavailable", "此登录方式暂不可用，请使用账户密码"))
		return
	}
	password := ""
	if input.Password != nil {
		password = *input.Password
	}
	delivery, err := s.Store.PrepareContactCode(r.Context(), p, purpose, input.Method, input.Address, password, contactPeer(r), s.ContactDelivery.Secret())
	if err != nil {
		if purpose == "bind" {
			failContactProof(w, r, err)
		} else {
			fail(w, r, err)
		}
		return
	}
	// The same message is sent to valid unbound addresses, too. Neither the
	// response nor network timing discloses whether an account owns this address.
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	err = s.ContactDelivery.Send(ctx, input.Method, delivery.Address, delivery.Code, purpose)
	cancel()
	// A disconnected browser must not leave delivery state open. This bounded
	// bookkeeping cannot retry sending or make a previously consumed code valid.
	finish, done := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
	marked := s.Store.MarkContactCodeDelivery(finish, delivery.ChallengeID, err == nil)
	done()
	if err != nil {
		// Provider responses may contain credentials or OTPs: never pass them to
		// fail/logging. An ambiguous provider result is terminal for this challenge.
		fail(w, r, domain.E("dependency_unavailable", "验证码发送结果未确认，请等待一分钟后重新获取；系统不会自动重发"))
		return
	}
	if marked != nil {
		if purpose == "bind" {
			failContactProof(w, r, marked)
		} else {
			fail(w, r, marked)
		}
		return
	}
	respond(w, 200, delivery)
}

func (s *Server) contactCodeLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var input struct {
		ChallengeID string `json:"challengeId"`
		Code        string `json:"code"`
	}
	if err := decodeContact(w, r, &input); err != nil {
		fail(w, r, err)
		return
	}
	if s.ContactDelivery == nil || len(s.ContactDelivery.Secret()) < 32 {
		fail(w, r, domain.E("dependency_unavailable", "验证码登录暂不可用，请使用账户密码"))
		return
	}
	method, err := s.Store.ContactCodeMethod(r.Context(), input.ChallengeID)
	if err != nil {
		fail(w, r, err)
		return
	}
	if ready, _ := s.contactReady(method); !ready {
		fail(w, r, domain.E("dependency_unavailable", "此登录方式暂不可用，请使用账户密码"))
		return
	}
	ss, err := s.Store.LoginWithContactCode(r.Context(), input.ChallengeID, input.Code, contactPeer(r), s.ContactDelivery.Secret())
	if err != nil {
		fail(w, r, err)
		return
	}
	ss = s.projectSession(ss, false)
	s.setCookie(w, r, ss.Token)
	respond(w, 200, ss)
}

func (s *Server) contacts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	p, ok := contactBrowserPrincipal(w, r, false)
	if !ok {
		return
	}
	items, err := s.Store.Contacts(r.Context(), p)
	if err != nil {
		fail(w, r, err)
		return
	}
	if items == nil {
		items = []data.Contact{}
	}
	respond(w, 200, domain.Row{"items": items})
}

func (s *Server) bindContact(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	p, ok := contactBrowserPrincipal(w, r, false)
	if !ok {
		return
	}
	var input struct {
		ChallengeID string `json:"challengeId"`
		Code        string `json:"code"`
	}
	if err := decodeContact(w, r, &input); err != nil {
		fail(w, r, err)
		return
	}
	if s.ContactDelivery == nil {
		fail(w, r, domain.E("dependency_unavailable", "验证码服务未配置"))
		return
	}
	method, err := s.Store.ContactCodeMethod(r.Context(), input.ChallengeID)
	if err != nil {
		failContactProof(w, r, err)
		return
	}
	if ready, _ := s.contactReady(method); !ready {
		fail(w, r, domain.E("dependency_unavailable", "此登录方式暂不可用"))
		return
	}
	contact, err := s.Store.BindContactCode(r.Context(), p, input.ChallengeID, input.Code, contactPeer(r), s.ContactDelivery.Secret())
	if err != nil {
		failContactProof(w, r, err)
		return
	}
	respond(w, 200, contact)
}

func (s *Server) removeContact(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	p, ok := contactBrowserPrincipal(w, r, false)
	if !ok {
		return
	}
	var input struct {
		Password string `json:"password"`
	}
	if err := decodeContact(w, r, &input); err != nil {
		fail(w, r, err)
		return
	}
	if err := s.Store.DeleteContact(r.Context(), p, chi.URLParam(r, "method"), input.Password); err != nil {
		failContactProof(w, r, err)
		return
	}
	respond(w, 200, domain.Row{"removed": true})
}
