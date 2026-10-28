package main

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/subtle"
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
	"net/mail"
	"net/textproto"
	"regexp"
	"strings"
	"sync"
	"time"
)

type mailboxMessage struct {
	Sequence int    `json:"sequence"`
	Method   string `json:"method"`
	Address  string `json:"address"`
	Purpose  string `json:"purpose"`
	Code     string `json:"code"`
}
type sinkCounts struct {
	SMTPMessages        int    `json:"smtpMessages"`
	SMSTransactions     int    `json:"smsTransactions"`
	SMTPAuthentications int    `json:"smtpAuthentications"`
	TLSConnections      int    `json:"tlsConnections"`
	MinimumTLSVersion   uint16 `json:"minimumTLSVersion"`
}
type localSinks struct {
	smtpUser, smtpPassword, smsToken, smsURL string
	smtp                                     net.Listener
	sms                                      *http.Server
	mu                                       sync.Mutex
	counts                                   sinkCounts
	mailbox                                  []mailboxMessage
}

func localCertificate() (tls.Certificate, *x509.CertPool, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	root := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "ORAFO ephemeral synthetic verification CA"}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	rootDER, err := x509.CreateCertificate(rand.Reader, root, root, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	rootCert, err := x509.ParseCertificate(rootDER)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "127.0.0.1"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, rootCert, &leafKey.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(leafKey)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	certificate, err := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(rootCert)
	return certificate, pool, nil
}

func startLocalSinks() (*localSinks, error) {
	certificate, roots, err := localCertificate()
	if err != nil {
		return nil, err
	}
	// Go's documented fallback verifier is forced only in this test process by
	// the wrapper. Hostname and chain verification remain enabled in production code.
	x509.SetFallbackRoots(roots)
	s := &localSinks{smtpUser: "synthetic", smtpPassword: randomSecret(), smsToken: randomSecret(), counts: sinkCounts{}, mailbox: []mailboxMessage{}}
	config := &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}
	s.smtp, err = tls.Listen("tcp", "127.0.0.1:465", config)
	if err != nil {
		return nil, err
	}
	smsListener, err := tls.Listen("tcp", "127.0.0.1:0", config)
	if err != nil {
		s.smtp.Close()
		return nil, err
	}
	s.smsURL = "https://" + smsListener.Addr().String() + "/send"
	s.sms = &http.Server{Handler: http.HandlerFunc(s.smsMessage), ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, MaxHeaderBytes: 8 << 10}
	go s.sms.Serve(smsListener)
	go func() {
		for {
			connection, e := s.smtp.Accept()
			if e != nil {
				return
			}
			go s.smtpMessage(connection)
		}
	}()
	return s, nil
}

func (s *localSinks) Close() {
	s.smtp.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	s.sms.Shutdown(ctx)
}
func (s *localSinks) Counts() sinkCounts { s.mu.Lock(); defer s.mu.Unlock(); return s.counts }
func (s *localSinks) recordTLS(version uint16) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts.TLSConnections++
	if s.counts.MinimumTLSVersion == 0 || version < s.counts.MinimumTLSVersion {
		s.counts.MinimumTLSVersion = version
	}
}
func (s *localSinks) add(method, address, code, purpose string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mailbox = append(s.mailbox, mailboxMessage{Sequence: len(s.mailbox) + 1, Method: method, Address: address, Code: code, Purpose: purpose})
	if method == "email" {
		s.counts.SMTPMessages++
	} else {
		s.counts.SMSTransactions++
	}
}
func (s *localSinks) Read(method, address, purpose string, after int) (mailboxMessage, bool) {
	canonical, err := canonicalMailboxAddress(method, address)
	if err != nil {
		return mailboxMessage{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.mailbox) - 1; i >= 0; i-- {
		m := s.mailbox[i]
		if m.Sequence > after && m.Method == method && m.Address == canonical && m.Purpose == purpose {
			return m, true
		}
	}
	return mailboxMessage{}, false
}
func canonicalMailboxAddress(method, address string) (string, error) {
	if method == "email" && strings.HasSuffix(strings.ToLower(address), "@example.invalid") {
		return strings.ToLower(address), nil
	}
	if method == "phone" {
		if len(address) == 11 && strings.HasPrefix(address, "1") {
			address = "+86" + address
		}
		if regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`).MatchString(address) {
			return address, nil
		}
	}
	return "", errors.New("not-synthetic-recipient")
}

func (s *localSinks) smsMessage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "POST" || r.URL.Path != "/send" || r.TLS == nil || r.TLS.Version < tls.VersionTLS12 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.smsToken)) != 1 {
		w.WriteHeader(403)
		return
	}
	var input struct {
		Recipient        string `json:"recipient"`
		Code             string `json:"code"`
		Purpose          string `json:"purpose"`
		ExpiresInSeconds int    `json:"expiresInSeconds"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || !regexp.MustCompile(`^[0-9]{6}$`).MatchString(input.Code) || (input.Purpose != "login" && input.Purpose != "bind") || input.ExpiresInSeconds != 300 {
		w.WriteHeader(400)
		return
	}
	address, err := canonicalMailboxAddress("phone", input.Recipient)
	if err != nil {
		w.WriteHeader(400)
		return
	}
	s.recordTLS(r.TLS.Version)
	s.add("phone", address, input.Code, input.Purpose)
	io.WriteString(w, `{"accepted":true}`)
}

func (s *localSinks) smtpMessage(connection net.Conn) {
	defer connection.Close()
	connection.SetDeadline(time.Now().Add(6 * time.Second))
	secure, ok := connection.(*tls.Conn)
	if !ok || secure.Handshake() != nil {
		return
	}
	s.recordTLS(secure.ConnectionState().Version)
	fmt.Fprint(connection, "220 localhost synthetic SMTP\r\n")
	reader := bufio.NewReader(io.LimitReader(connection, 64<<10))
	authenticated := false
	recipient := ""
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "EHLO "), strings.HasPrefix(line, "HELO "):
			fmt.Fprint(connection, "250-localhost\r\n250 AUTH PLAIN\r\n")
		case strings.HasPrefix(line, "AUTH PLAIN "):
			decoded, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "AUTH PLAIN "))
			if e != nil || subtle.ConstantTimeCompare(decoded, []byte("\x00"+s.smtpUser+"\x00"+s.smtpPassword)) != 1 {
				fmt.Fprint(connection, "535 authentication refused\r\n")
				return
			}
			authenticated = true
			s.mu.Lock()
			s.counts.SMTPAuthentications++
			s.mu.Unlock()
			fmt.Fprint(connection, "235 authenticated\r\n")
		case strings.HasPrefix(line, "MAIL FROM:"):
			if !authenticated {
				fmt.Fprint(connection, "530 authentication required\r\n")
				return
			}
			fmt.Fprint(connection, "250 accepted\r\n")
		case strings.HasPrefix(line, "RCPT TO:"):
			address := strings.Trim(strings.TrimPrefix(line, "RCPT TO:"), "<>")
			if _, err = canonicalMailboxAddress("email", address); err != nil || !authenticated {
				fmt.Fprint(connection, "550 synthetic recipient required\r\n")
				return
			}
			recipient = strings.ToLower(address)
			fmt.Fprint(connection, "250 accepted\r\n")
		case line == "DATA":
			if !authenticated || recipient == "" {
				fmt.Fprint(connection, "530 incomplete envelope\r\n")
				return
			}
			fmt.Fprint(connection, "354 continue\r\n")
			body, e := textproto.NewReader(reader).ReadDotBytes()
			if e != nil {
				return
			}
			message, e := mail.ReadMessage(strings.NewReader(string(body)))
			if e != nil {
				fmt.Fprint(connection, "550 malformed synthetic message\r\n")
				return
			}
			if message.Header.Get("Content-Transfer-Encoding") != "quoted-printable" {
				fmt.Fprint(connection, "550 expected native MIME encoding\r\n")
				return
			}
			text, e := io.ReadAll(io.LimitReader(quotedprintable.NewReader(message.Body), 8193))
			if e != nil || len(text) > 8192 {
				return
			}
			match := regexp.MustCompile(`验证码：([0-9]{6})`).FindSubmatch(text)
			if len(match) != 2 {
				fmt.Fprint(connection, "550 missing authentication code\r\n")
				return
			}
			purpose := "login"
			if strings.Contains(string(text), "绑定登录方式") {
				purpose = "bind"
			}
			s.add("email", recipient, string(match[1]), purpose)
			fmt.Fprint(connection, "250 queued synthetic message\r\n")
		case line == "QUIT":
			fmt.Fprint(connection, "221 bye\r\n")
			return
		default:
			fmt.Fprint(connection, "500 unsupported\r\n")
		}
	}
}
