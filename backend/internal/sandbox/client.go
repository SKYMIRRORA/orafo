package sandbox

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type HTTPClient struct {
	BaseURL, Token     string
	HTTP               *http.Client
	AllowLoopbackHTTP  bool
	configurationError error
}

func NewHTTPClient(baseURL, token string) *HTTPClient {
	return newHTTPClient(baseURL, token, "ORAFO_SANDBOX_")
}
func NewPythonHTTPClient(baseURL, token string) *HTTPClient {
	return newHTTPClient(baseURL, token, "ORAFO_PYTHON_SANDBOX_")
}
func newHTTPClient(baseURL, token, prefix string) *HTTPClient {
	c := &HTTPClient{BaseURL: strings.TrimRight(baseURL, "/"), Token: token, AllowLoopbackHTTP: os.Getenv("ORAFO_SANDBOX_TEST_PROFILE") == "true", HTTP: &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	ca, cert, key := os.Getenv(prefix+"CA_FILE"), os.Getenv(prefix+"CERT_FILE"), os.Getenv(prefix+"KEY_FILE")
	if ca != "" || cert != "" || key != "" {
		cfg := &tls.Config{MinVersion: tls.VersionTLS13}
		if ca != "" {
			b, e := os.ReadFile(ca)
			if e != nil {
				c.configurationError = e
				return c
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(b) {
				c.configurationError = failure("sandbox_unavailable")
				return c
			}
			cfg.RootCAs = pool
		}
		if cert != "" || key != "" {
			pair, e := tls.LoadX509KeyPair(cert, key)
			if e != nil {
				c.configurationError = e
				return c
			}
			cfg.Certificates = []tls.Certificate{pair}
		}
		c.HTTP.Transport = &http.Transport{TLSClientConfig: cfg}
	}
	return c
}
func (c *HTTPClient) call(ctx context.Context, method, path string, in any) (Operation, error) {
	var out Operation
	if c.configurationError != nil {
		return out, failure("sandbox_unavailable")
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && (!c.AllowLoopbackHTTP || u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "::1"))) {
		return out, failure("sandbox_unavailable")
	}
	var body []byte
	if in != nil {
		body, err = json.Marshal(in)
		if err != nil {
			return out, err
		}
	}
	r, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return out, err
	}
	r.Header.Set("Authorization", "Bearer "+c.Token)
	r.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(r)
	if err != nil {
		return out, failure("operation_unknown")
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 24<<20))
	if err != nil {
		return out, failure("operation_unknown")
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e Error
		if json.Unmarshal(b, &e) != nil || e.Code == "" {
			return out, failure("sandbox_unavailable")
		}
		return out, &e
	}
	if json.Unmarshal(b, &out) != nil || !ValidateID(out.OperationID) {
		return out, failure("operation_unknown")
	}
	return out, nil
}
func (c *HTTPClient) Start(ctx context.Context, r Request) (Operation, error) {
	return c.call(ctx, "POST", "/v1/operations", r)
}
func (c *HTTPClient) Get(ctx context.Context, id string) (Operation, error) {
	if !ValidateID(id) {
		return Operation{}, failure("input_invalid")
	}
	return c.call(ctx, "GET", "/v1/operations/"+id, nil)
}
func (c *HTTPClient) Cancel(ctx context.Context, id string) (Operation, error) {
	if !ValidateID(id) {
		return Operation{}, failure("input_invalid")
	}
	return c.call(ctx, "POST", "/v1/operations/"+id+"/cancel", nil)
}
