// Package contactdelivery sends one authentication code through operator-owned
// TLS SMTP or an HTTPS SMS relay. It never retries, logs or returns provider text.
package contactdelivery

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var ErrDeliveryFailed = errors.New("验证码发送未被确认受理")
var ErrDeliveryUnknown = errors.New("验证码发送结果未知")
var ErrNotReady = errors.New("验证码发送服务尚未配置完成")
var ErrInvalidRequest = errors.New("验证码发送请求无效")

// NotReadyError carries the operator-facing misconfiguration reason (contactdelivery observability).
type NotReadyError struct {
	Method string
	Reason string
}

func (e *NotReadyError) Error() string {
	if e == nil {
		return ErrNotReady.Error()
	}
	if e.Reason == "" {
		return ErrNotReady.Error()
	}
	return ErrNotReady.Error() + ": " + e.Reason
}

func (e *NotReadyError) Is(target error) bool {
	return target == ErrNotReady
}

func (e *NotReadyError) Unwrap() error { return ErrNotReady }

type Service struct {
	secret                                               []byte
	smtpHost, smtpPort, smtpUser, smtpPassword, smtpFrom string
	smsURL, smsToken                                     string
	client                                               *http.Client
	dial                                                 func(context.Context, string, string) (net.Conn, error)
	tlsConfig                                            *tls.Config
}

func NewFromEnv() *Service {
	return newService(os.Getenv)
}

// Configuration is snapshotted once. Request handling never reads a changing
// process environment or exposes the raw secret in a status response.
func newService(env func(string) string) *Service {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	rawSecret := env("ORAFO_AUTH_OTP_SECRET")
	secret := strings.TrimSpace(rawSecret)
	if !validSecret([]byte(secret)) || len(rawSecret) > 4096 || strings.ContainsAny(rawSecret, "\r\n\x00") {
		secret = ""
	}
	return &Service{
		secret:   []byte(secret),
		smtpHost: strings.TrimSpace(env("ORAFO_AUTH_SMTP_HOST")), smtpPort: strings.TrimSpace(env("ORAFO_AUTH_SMTP_PORT")),
		smtpUser: env("ORAFO_AUTH_SMTP_USER"), smtpPassword: env("ORAFO_AUTH_SMTP_PASSWORD"), smtpFrom: strings.TrimSpace(env("ORAFO_AUTH_SMTP_FROM")),
		smsURL: strings.TrimSpace(env("ORAFO_AUTH_SMS_URL")), smsToken: env("ORAFO_AUTH_SMS_TOKEN"),
		client: &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		dial:   (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
	}
}

func (s *Service) Secret() []byte {
	if s == nil || !validSecret(s.secret) {
		return nil
	}
	return bytes.Clone(s.secret)
}

var hostnameLabel = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
var digits = regexp.MustCompile(`^[0-9]{6}$`)
var phone = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

func validSecret(secret []byte) bool {
	if len(secret) < 32 || len(secret) > 4096 || !bytes.Equal(secret, bytes.TrimSpace(secret)) {
		return false
	}
	for _, b := range secret {
		if b < 32 || b == 127 {
			return false
		}
	}
	return true
}

func validHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if !hostnameLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func printableCredential(value string) bool {
	if len(value) < 1 || len(value) > 4096 {
		return false
	}
	for _, b := range []byte(value) {
		if b < 33 || b > 126 {
			return false
		}
	}
	return true
}

func validRelayURL(value string) bool {
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || !validHost(u.Hostname()) || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" || strings.Contains(value, "#") || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if port := u.Port(); port != "" {
		p, e := strconv.Atoi(port)
		if e != nil || p < 1 || p > 65535 {
			return false
		}
	}
	return true
}

func (s *Service) Ready(method string) (bool, string) {
	if s == nil || !validSecret(s.secret) {
		return false, "尚未配置至少32字节的独立验证码密钥"
	}
	switch method {
	case "email":
		if !validHost(s.smtpHost) || (s.smtpPort != "465" && s.smtpPort != "587") {
			return false, "请配置SMTP主机及465或587加密端口"
		}
		from, err := mail.ParseAddress(s.smtpFrom)
		if err != nil || from.Address != s.smtpFrom || strings.ContainsAny(s.smtpFrom, "\r\n\x00") || !printableCredential(s.smtpUser) || s.smtpPassword == "" || len(s.smtpPassword) > 4096 || strings.ContainsAny(s.smtpPassword, "\r\n\x00") {
			return false, "请配置发信地址及SMTP授权账号和密码"
		}
		return true, "发送服务已配置"
	case "phone":
		if !validRelayURL(s.smsURL) || !printableCredential(s.smsToken) {
			return false, "请配置HTTPS短信发送服务及访问凭据"
		}
		return true, "发送服务已配置"
	default:
		return false, "不支持此验证码渠道"
	}
}

func (s *Service) Send(ctx context.Context, method, address, code, purpose string) error {
	if ctx == nil {
		return ErrInvalidRequest
	}
	if deliveryContextEnded(ctx) {
		return ErrDeliveryFailed
	}
	if ready, reason := s.Ready(method); !ready {
		return &NotReadyError{Method: method, Reason: reason}
	}
	if !digits.MatchString(code) || (purpose != "login" && purpose != "bind") {
		return ErrInvalidRequest
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if deliveryContextEnded(ctx) {
		return ErrDeliveryFailed
	}
	if method == "phone" {
		if !phone.MatchString(address) {
			return ErrInvalidRequest
		}
		return s.sendSMS(ctx, address, code, purpose)
	}
	to, err := mail.ParseAddress(address)
	if err != nil || to.Address != address || strings.ContainsAny(address, "\r\n\x00") {
		return ErrInvalidRequest
	}
	return s.sendEmail(ctx, address, code, purpose)
}

func deliveryContextEnded(ctx context.Context) bool {
	if ctx.Err() != nil {
		return true
	}
	// A socket deadline can expire before the context cancellation callback runs.
	// Refuse dispatch by the actual deadline even during that scheduling interval.
	deadline, ok := ctx.Deadline()
	return ok && !time.Now().Before(deadline)
}

func (s *Service) sendSMS(ctx context.Context, address, code, purpose string) error {
	body, _ := json.Marshal(struct {
		Recipient        string `json:"recipient"`
		Code             string `json:"code"`
		Purpose          string `json:"purpose"`
		ExpiresInSeconds int    `json:"expiresInSeconds"`
	}{address, code, purpose, 300})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.smsURL, bytes.NewReader(body))
	if err != nil {
		return ErrDeliveryFailed
	}
	req.Header.Set("Authorization", "Bearer "+s.smsToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	// Preserve an injected transport for TLS tests, but never its redirect or
	// timeout policy. A relay redirect must not forward credentials or OTPs.
	client := *s.client
	client.Timeout = 10 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(req)
	if err != nil {
		return ErrDeliveryUnknown
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		if response.StatusCode >= 500 {
			return ErrDeliveryUnknown
		}
		return ErrDeliveryFailed
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4097))
	if err != nil || len(raw) > 4096 {
		return ErrDeliveryUnknown
	}
	accepted, valid := acceptedRelayResponse(raw)
	if !valid {
		return ErrDeliveryUnknown
	}
	if !accepted {
		return ErrDeliveryFailed
	}
	return nil
}

func acceptedRelayResponse(raw []byte) (accepted, valid bool) {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return false, false
	}
	seen := false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return false, false
		}
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return false, false
		}
		if key == "accepted" {
			if seen {
				return false, false
			}
			seen = true
			switch string(bytes.TrimSpace(value)) {
			case "true":
				accepted = true
			case "false":
				accepted = false
			default:
				return false, false
			}
		}
	}
	if token, err = d.Token(); err != nil || token != json.Delim('}') {
		return false, false
	}
	if err = d.Decode(&struct{}{}); err != io.EOF {
		return false, false
	}
	return accepted, seen
}

func (s *Service) sendEmail(ctx context.Context, address, code, purpose string) error {
	connection, err := s.dial(ctx, "tcp", net.JoinHostPort(s.smtpHost, s.smtpPort))
	if err != nil {
		return ErrDeliveryFailed
	}
	rawConnection := connection
	defer rawConnection.Close()
	deadline, _ := ctx.Deadline()
	if connection.SetDeadline(deadline) != nil {
		return ErrDeliveryFailed
	}
	// Closing the connection also interrupts smtp.Client operations on cancel.
	stop := context.AfterFunc(ctx, func() { _ = rawConnection.Close() })
	defer stop()
	config := &tls.Config{ServerName: s.smtpHost, MinVersion: tls.VersionTLS12}
	if s.tlsConfig != nil {
		config = s.tlsConfig.Clone()
		config.ServerName = s.smtpHost
		config.MinVersion = tls.VersionTLS12
	}
	config.InsecureSkipVerify = false
	if s.smtpPort == "465" {
		secure := tls.Client(connection, config)
		if secure.HandshakeContext(ctx) != nil {
			return ErrDeliveryFailed
		}
		connection = secure
	}
	client, err := smtp.NewClient(connection, s.smtpHost)
	if err != nil {
		return ErrDeliveryFailed
	}
	defer client.Close()
	if s.smtpPort == "587" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return ErrDeliveryFailed
		}
		if client.StartTLS(config) != nil {
			return ErrDeliveryFailed
		}
	}
	if client.Auth(smtp.PlainAuth("", s.smtpUser, s.smtpPassword, s.smtpHost)) != nil {
		return ErrDeliveryFailed
	}
	if client.Mail(s.smtpFrom) != nil || client.Rcpt(address) != nil {
		return ErrDeliveryFailed
	}
	writer, err := client.Data()
	if err != nil {
		return ErrDeliveryFailed
	}
	action := "登录"
	if purpose == "bind" {
		action = "绑定登录方式"
	}
	text := "ORAFO " + action + "验证码：" + code + "\r\n五分钟内有效，仅用于本次" + action + "。请勿向他人提供验证码。\r\n如非本人操作，请忽略此消息。\r\n"
	// Do not require the relay to advertise 8BITMIME merely to send Chinese.
	var encoded bytes.Buffer
	mimeWriter := quotedprintable.NewWriter(&encoded)
	if _, err = io.WriteString(mimeWriter, text); err != nil {
		return ErrDeliveryFailed
	}
	if err = mimeWriter.Close(); err != nil {
		return ErrDeliveryFailed
	}
	message := "From: " + s.smtpFrom + "\r\nTo: " + address + "\r\nSubject: ORAFO verification code\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n" + encoded.String()
	if _, err = io.WriteString(writer, message); err != nil {
		return ErrDeliveryUnknown
	}
	if err = writer.Close(); err != nil {
		var rejection *textproto.Error
		if errors.As(err, &rejection) && rejection.Code >= 400 && rejection.Code <= 599 {
			return ErrDeliveryFailed
		}
		return ErrDeliveryUnknown
	}
	// DATA acceptance is final even if QUIT's response disappears. Do not
	// convert an accepted mail into a retryable failure and send another copy.
	_ = client.Quit()
	return nil
}
