package contactdelivery

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/textproto"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testConfiguration() map[string]string {
	return map[string]string{
		"ORAFO_AUTH_OTP_SECRET": strings.Repeat("s", 32),
		"ORAFO_AUTH_SMTP_HOST":  "smtp.test", "ORAFO_AUTH_SMTP_PORT": "465",
		"ORAFO_AUTH_SMTP_USER": "test-user", "ORAFO_AUTH_SMTP_PASSWORD": "test-password",
		"ORAFO_AUTH_SMTP_FROM": "sender@example.com", "ORAFO_AUTH_SMS_URL": "https://relay.example/send",
		"ORAFO_AUTH_SMS_TOKEN": "fixture-relay-token",
	}
}

func serviceFor(values map[string]string) *Service {
	return newService(func(key string) string { return values[key] })
}

func TestConfigurationReadinessAndSecretSnapshot(t *testing.T) {
	empty := serviceFor(map[string]string{})
	for _, method := range []string{"email", "phone", "other"} {
		if ready, _ := empty.Ready(method); ready {
			t.Fatal(method, "ready without configuration")
		}
	}
	if empty.Secret() != nil {
		t.Fatal("invalid key exposed")
	}
	values := testConfiguration()
	values["ORAFO_AUTH_OTP_SECRET"] = "  " + strings.Repeat("k", 32) + "  "
	s := serviceFor(values)
	for _, method := range []string{"email", "phone"} {
		if ready, reason := s.Ready(method); !ready {
			t.Fatal(method, reason)
		}
	}
	values["ORAFO_AUTH_OTP_SECRET"] = "changed"
	values["ORAFO_AUTH_SMTP_HOST"] = "changed"
	secret := s.Secret()
	if string(secret) != strings.Repeat("k", 32) {
		t.Fatal("not a snapshot")
	}
	secret[0] = 'x'
	if s.Secret()[0] != 'k' {
		t.Fatal("returned mutable secret")
	}
	if err := empty.Send(context.Background(), "phone", "+8613800138000", "123456", "login"); !errors.Is(err, ErrNotReady) {
		t.Fatal(err)
	}
	for _, tc := range []struct{ method, address, code, purpose string }{{"phone", "13800138000", "123456", "login"}, {"phone", "+8613800138000", "12345", "login"}, {"phone", "+8613800138000", "123456", "reset"}, {"email", "person@example.com\r\nBcc:other@example.com", "123456", "bind"}} {
		if err := s.Send(context.Background(), tc.method, tc.address, tc.code, tc.purpose); !errors.Is(err, ErrInvalidRequest) {
			t.Fatal(tc, err)
		}
	}
}

func TestUnsafeConfigurationNeverBecomesReady(t *testing.T) {
	for index, tc := range []struct{ key, value, method string }{
		{"ORAFO_AUTH_OTP_SECRET", strings.Repeat("s", 31), "email"}, {"ORAFO_AUTH_OTP_SECRET", strings.Repeat("s", 4097), "phone"},
		{"ORAFO_AUTH_OTP_SECRET", strings.Repeat("s", 32) + "\n", "email"}, {"ORAFO_AUTH_OTP_SECRET", strings.Repeat("s", 32) + "\x00", "phone"},
		{"ORAFO_AUTH_SMTP_HOST", "bad..example", "email"}, {"ORAFO_AUTH_SMTP_HOST", "-bad.example", "email"}, {"ORAFO_AUTH_SMTP_HOST", strings.Repeat("a", 64) + ".example", "email"},
		{"ORAFO_AUTH_SMTP_HOST", "smtp.example:465", "email"}, {"ORAFO_AUTH_SMTP_PORT", "25", "email"}, {"ORAFO_AUTH_SMTP_PORT", "0", "email"}, {"ORAFO_AUTH_SMTP_PORT", "65536", "email"},
		{"ORAFO_AUTH_SMTP_FROM", "Display <sender@example.com>", "email"}, {"ORAFO_AUTH_SMTP_FROM", "sender@example.com\r\nBcc: victim@example.com", "email"},
		{"ORAFO_AUTH_SMTP_USER", "user\r\nAUTH", "email"}, {"ORAFO_AUTH_SMTP_PASSWORD", "password\x00", "email"},
		{"ORAFO_AUTH_SMS_URL", "http://relay.example/send", "phone"}, {"ORAFO_AUTH_SMS_URL", "https://user:password@relay.example/send", "phone"},
		{"ORAFO_AUTH_SMS_URL", "https://relay.example/send?", "phone"}, {"ORAFO_AUTH_SMS_URL", "https://relay.example/send?token=x", "phone"},
		{"ORAFO_AUTH_SMS_URL", "https://relay.example/send#", "phone"}, {"ORAFO_AUTH_SMS_URL", "https://relay.example/send#fragment", "phone"},
		{"ORAFO_AUTH_SMS_URL", "https://relay.example:0/send", "phone"}, {"ORAFO_AUTH_SMS_URL", "https://relay.example:65536/send", "phone"},
		{"ORAFO_AUTH_SMS_URL", "https://relay.example:/send", "phone"}, {"ORAFO_AUTH_SMS_URL", "https://bad..example/send", "phone"},
		{"ORAFO_AUTH_SMS_TOKEN", "bearer token", "phone"}, {"ORAFO_AUTH_SMS_TOKEN", "bearer\tvalue", "phone"}, {"ORAFO_AUTH_SMS_TOKEN", "bearer\r\nInjected: yes", "phone"},
	} {
		t.Run(fmt.Sprintf("%02d-%s", index, tc.key), func(t *testing.T) {
			values := testConfiguration()
			values[tc.key] = tc.value
			s := serviceFor(values)
			if ready, _ := s.Ready(tc.method); ready {
				t.Fatal("unsafe configuration ready")
			}
			if tc.key == "ORAFO_AUTH_OTP_SECRET" && s.Secret() != nil {
				t.Fatal("invalid secret returned")
			}
		})
	}
}

func smsService(t *testing.T, server *httptest.Server) *Service {
	t.Helper()
	values := testConfiguration()
	values["ORAFO_AUTH_SMS_URL"] = server.URL
	s := serviceFor(values)
	s.client = server.Client()
	return s
}

func TestHTTPSRelayContractOneRequestAndNoRedirect(t *testing.T) {
	var count atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		var body struct {
			Recipient, Code, Purpose string
			ExpiresInSeconds         int
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer fixture-relay-token" || r.Header.Get("Content-Type") != "application/json" || r.TLS == nil || r.TLS.Version < tls.VersionTLS12 || body.Recipient != "+8613800138000" || body.Code != "123456" || body.Purpose != "bind" || body.ExpiresInSeconds != 300 {
			t.Error("incorrect relay request")
		}
		io.WriteString(w, `{"accepted":true,"receipt":"opaque"}`)
	}))
	defer server.Close()
	if err := smsService(t, server).Send(context.Background(), "phone", "+8613800138000", "123456", "bind"); err != nil || count.Load() != 1 {
		t.Fatal(err, count.Load())
	}
	var leaked atomic.Int32
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Add(1); w.WriteHeader(200) }))
	defer target.Close()
	redirect := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	s := smsService(t, redirect)
	s.client.CheckRedirect = func(*http.Request, []*http.Request) error { return nil }
	if err := s.Send(context.Background(), "phone", "+8613800138000", "123456", "login"); !errors.Is(err, ErrDeliveryFailed) || leaked.Load() != 0 {
		t.Fatal(err, leaked.Load())
	}
}

func TestRelayAcknowledgmentAndFailureClassification(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"accepted", 200, `{"accepted":true}`, nil}, {"rejected", 200, `{"accepted":false}`, ErrDeliveryFailed},
		{"missing", 200, `{}`, ErrDeliveryUnknown}, {"null", 200, `{"accepted":null}`, ErrDeliveryUnknown},
		{"wrong-type", 200, `{"accepted":"true"}`, ErrDeliveryUnknown}, {"duplicate", 200, `{"accepted":false,"accepted":true}`, ErrDeliveryUnknown},
		{"malformed", 200, `{"accepted":true`, ErrDeliveryUnknown}, {"trailing", 200, `{"accepted":true}{}`, ErrDeliveryUnknown},
		{"oversized", 200, strings.Repeat(" ", 4097) + `{"accepted":true}`, ErrDeliveryUnknown},
		{"server-error", 503, `{"accepted":false}`, ErrDeliveryUnknown}, {"client-error", 403, `{"accepted":false}`, ErrDeliveryFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var count atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count.Add(1)
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer server.Close()
			err := smsService(t, server).Send(context.Background(), "phone", "+8613800138000", "123456", "login")
			if !errors.Is(err, tc.want) || count.Load() != 1 {
				t.Fatal(err, tc.want, count.Load())
			}
		})
	}
}

func TestRelayCertificateCancellationAndDeadline(t *testing.T) {
	var count atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}))
	defer server.Close()
	defer server.CloseClientConnections()
	values := testConfiguration()
	values["ORAFO_AUTH_SMS_URL"] = server.URL
	if err := serviceFor(values).Send(context.Background(), "phone", "+8613800138000", "123456", "login"); !errors.Is(err, ErrDeliveryUnknown) || count.Load() != 0 {
		t.Fatal("untrusted certificate sent a body", err, count.Load())
	}
	s := smsService(t, server)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.Send(cancelled, "phone", "+8613800138000", "123456", "login"); !errors.Is(err, ErrDeliveryFailed) || count.Load() != 0 {
		t.Fatal("cancelled request sent", err, count.Load())
	}
	ctx, done := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer done()
	if err := s.Send(ctx, "phone", "+8613800138000", "123456", "login"); !errors.Is(err, ErrDeliveryUnknown) || count.Load() != 1 {
		t.Fatal(err, count.Load())
	}
}

type smtpFixture struct {
	address     string
	config      *tls.Config
	mu          sync.Mutex
	commands    []string
	messages    []string
	plainAuth   bool
	tlsVersions []uint16
	done        chan struct{}
}

func smtpCertificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Local fixture CA"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	rootDER, err := x509.CreateCertificate(rand.Reader, root, root, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	rootCert, err := x509.ParseCertificate(rootDER)
	if err != nil {
		t.Fatal(err)
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "smtp.test"}, DNSNames: []string{"smtp.test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, rootCert, &leafKey.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(leafKey)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(rootCert)
	return certificate, pool
}

func startSMTPFixture(t *testing.T, mode, behavior string) *smtpFixture {
	t.Helper()
	cert, roots := smtpCertificate(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &smtpFixture{address: listener.Addr().String(), config: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, done: make(chan struct{})}
	var accepted net.Conn
	var connectionMu sync.Mutex
	t.Cleanup(func() {
		listener.Close()
		connectionMu.Lock()
		if accepted != nil {
			accepted.Close()
		}
		connectionMu.Unlock()
		select {
		case <-f.done:
		case <-time.After(2 * time.Second):
			t.Error("SMTP fixture did not stop")
		}
	})
	go func() {
		defer close(f.done)
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		connectionMu.Lock()
		accepted = connection
		connectionMu.Unlock()
		defer connection.Close()
		connection.SetDeadline(time.Now().Add(3 * time.Second))
		if behavior == "stall-greeting" {
			io.Copy(io.Discard, connection)
			return
		}
		secure := false
		upgrade := func() bool {
			tlsConnection := tls.Server(connection, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
			if err := tlsConnection.Handshake(); err != nil {
				return false
			}
			connection = tlsConnection
			secure = true
			f.mu.Lock()
			f.tlsVersions = append(f.tlsVersions, tlsConnection.ConnectionState().Version)
			f.mu.Unlock()
			return true
		}
		if mode == "implicit" && !upgrade() {
			return
		}
		fmt.Fprint(connection, "220 smtp.test ESMTP fixture\r\n")
		reader := bufio.NewReader(connection)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimSpace(line)
			f.mu.Lock()
			f.commands = append(f.commands, line)
			f.mu.Unlock()
			switch {
			case strings.HasPrefix(line, "EHLO ") || strings.HasPrefix(line, "HELO "):
				if !secure && behavior != "missing-starttls" {
					fmt.Fprint(connection, "250-smtp.test\r\n250-STARTTLS\r\n250 AUTH PLAIN\r\n")
				} else {
					fmt.Fprint(connection, "250-smtp.test\r\n250 AUTH PLAIN\r\n")
				}
			case line == "STARTTLS":
				fmt.Fprint(connection, "220 ready for TLS\r\n")
				if !upgrade() {
					return
				}
				reader = bufio.NewReader(connection)
			case strings.HasPrefix(line, "AUTH PLAIN "):
				f.mu.Lock()
				if !secure {
					f.plainAuth = true
				}
				f.mu.Unlock()
				decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "AUTH PLAIN "))
				if err != nil || string(decoded) != "\x00test-user\x00test-password" {
					fmt.Fprint(connection, "535 invalid fixture auth\r\n")
				} else {
					fmt.Fprint(connection, "235 authenticated\r\n")
				}
			case strings.HasPrefix(line, "MAIL FROM:"), strings.HasPrefix(line, "RCPT TO:"):
				fmt.Fprint(connection, "250 accepted\r\n")
			case line == "DATA":
				fmt.Fprint(connection, "354 continue\r\n")
				body, err := textproto.NewReader(reader).ReadDotBytes()
				if err != nil {
					return
				}
				f.mu.Lock()
				f.messages = append(f.messages, string(body))
				f.mu.Unlock()
				if behavior == "lost-data-ack" {
					return
				}
				if behavior == "rejected-data" {
					fmt.Fprint(connection, "550 message rejected\r\n")
					return
				}
				fmt.Fprint(connection, "250 queued fixture\r\n")
				if behavior == "failed-quit" {
					return
				}
			case line == "QUIT":
				fmt.Fprint(connection, "221 bye\r\n")
				return
			default:
				fmt.Fprint(connection, "500 unsupported\r\n")
			}
		}
	}()
	return f
}

func (f *smtpFixture) service(mode string) *Service {
	values := testConfiguration()
	if mode == "starttls" {
		values["ORAFO_AUTH_SMTP_PORT"] = "587"
	}
	s := serviceFor(values)
	s.tlsConfig = f.config
	s.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != net.JoinHostPort(s.smtpHost, s.smtpPort) {
			return nil, errors.New("unexpected SMTP dial")
		}
		return (&net.Dialer{}).DialContext(ctx, network, f.address)
	}
	return s
}

func TestSMTPTLSAndSTARTTLSSendExactlyOneMessage(t *testing.T) {
	for _, mode := range []string{"implicit", "starttls"} {
		t.Run(mode, func(t *testing.T) {
			f := startSMTPFixture(t, mode, "")
			s := f.service(mode)
			if err := s.Send(context.Background(), "email", "recipient@example.com", "123456", "bind"); err != nil {
				t.Fatal(err)
			}
			<-f.done
			f.mu.Lock()
			defer f.mu.Unlock()
			if len(f.messages) != 1 || f.plainAuth || len(f.tlsVersions) != 1 || f.tlsVersions[0] < tls.VersionTLS12 {
				t.Fatal("missing verified TLS or duplicate send")
			}
			body := smtpMessageBody(t, f.messages[0])
			if !strings.Contains(body, "ORAFO 绑定登录方式验证码：123456") || !strings.Contains(f.messages[0], "To: recipient@example.com") || strings.Contains(body, "本次登录或绑定") {
				t.Fatal("incorrect purpose or recipient")
			}
		})
	}
}

func TestSMTPRefusesMissingUpgradeAndWrongHost(t *testing.T) {
	t.Run("missing-starttls", func(t *testing.T) {
		f := startSMTPFixture(t, "starttls", "missing-starttls")
		if err := f.service("starttls").Send(context.Background(), "email", "recipient@example.com", "123456", "login"); !errors.Is(err, ErrDeliveryFailed) {
			t.Fatal(err)
		}
		<-f.done
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, line := range f.commands {
			if strings.HasPrefix(line, "AUTH") || strings.HasPrefix(line, "MAIL") || line == "DATA" {
				t.Fatal("credentials/body sent before TLS")
			}
		}
	})
	t.Run("wrong-host", func(t *testing.T) {
		f := startSMTPFixture(t, "implicit", "")
		s := f.service("implicit")
		s.smtpHost = "wrong.test"
		s.tlsConfig.InsecureSkipVerify = true
		if err := s.Send(context.Background(), "email", "recipient@example.com", "123456", "login"); !errors.Is(err, ErrDeliveryFailed) {
			t.Fatal(err)
		}
		<-f.done
		f.mu.Lock()
		defer f.mu.Unlock()
		if len(f.commands) != 0 || len(f.messages) != 0 {
			t.Fatal("hostname mismatch transmitted SMTP contents")
		}
	})
}

func TestSMTPDataAcceptanceAndAmbiguousAcknowledgment(t *testing.T) {
	for _, tc := range []struct {
		behavior string
		want     error
	}{{"failed-quit", nil}, {"lost-data-ack", ErrDeliveryUnknown}, {"rejected-data", ErrDeliveryFailed}} {
		t.Run(tc.behavior, func(t *testing.T) {
			f := startSMTPFixture(t, "implicit", tc.behavior)
			if err := f.service("implicit").Send(context.Background(), "email", "recipient@example.com", "123456", "login"); !errors.Is(err, tc.want) {
				t.Fatal(err, tc.want)
			}
			<-f.done
			f.mu.Lock()
			defer f.mu.Unlock()
			if len(f.messages) != 1 || !strings.Contains(smtpMessageBody(t, f.messages[0]), "ORAFO 登录验证码：123456") {
				t.Fatal("delivery retried or purpose missing")
			}
		})
	}
}

func smtpMessageBody(t *testing.T, raw string) string {
	t.Helper()
	for _, r := range raw {
		if r > 127 {
			t.Fatal("SMTP message requires unsupported8BITMIME")
		}
	}
	message, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if message.Header.Get("Content-Transfer-Encoding") != "quoted-printable" {
		t.Fatal("missing MIME encoding")
	}
	body, err := io.ReadAll(quotedprintable.NewReader(message.Body))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestSMTPContextCancellationInterruptsConnection(t *testing.T) {
	f := startSMTPFixture(t, "starttls", "stall-greeting")
	s := f.service("starttls")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := s.Send(ctx, "email", "recipient@example.com", "123456", "login"); !errors.Is(err, ErrDeliveryFailed) {
		t.Fatal(err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("SMTP ignored cancellation")
	}
	<-f.done
	var calls atomic.Int32
	s.dial = func(context.Context, string, string) (net.Conn, error) {
		calls.Add(1)
		return nil, errors.New("must not dial")
	}
	if err := s.Send(ctx, "email", "recipient@example.com", "123456", "login"); !errors.Is(err, ErrDeliveryFailed) || calls.Load() != 0 {
		t.Fatal("cancelled context dialed again", err)
	}
}

// The socket deadline can fire before the context timer callback is scheduled.
// Model that observable interval without relying on scheduler timing or sleeps.
type delayedCancellationContext struct {
	context.Context
	deadline time.Time
}

func (c delayedCancellationContext) Deadline() (time.Time, bool) { return c.deadline, true }

type deliveryRoundTripperFunc func(*http.Request) (*http.Response, error)

func (f deliveryRoundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestExpiredDeadlineRejectsBeforeDeliveryTransport(t *testing.T) {
	for _, method := range []string{"email", "phone"} {
		t.Run(method, func(t *testing.T) {
			s := serviceFor(testConfiguration())
			var calls atomic.Int32
			s.dial = func(context.Context, string, string) (net.Conn, error) {
				calls.Add(1)
				return nil, errors.New("transport must not start")
			}
			s.client = &http.Client{Transport: deliveryRoundTripperFunc(func(*http.Request) (*http.Response, error) {
				calls.Add(1)
				return nil, errors.New("transport must not start")
			})}
			ctx := delayedCancellationContext{Context: context.Background(), deadline: time.Now().Add(-time.Second)}
			if ctx.Err() != nil {
				t.Fatal("fixture must retain the delayed-cancellation interval")
			}
			address := "recipient@example.com"
			if method == "phone" {
				address = "+8613800138000"
			}
			if err := s.Send(ctx, method, address, "123456", "login"); !errors.Is(err, ErrDeliveryFailed) || calls.Load() != 0 {
				t.Fatalf("expired deadline reached transport: err=%v calls=%d", err, calls.Load())
			}
		})
	}
}
