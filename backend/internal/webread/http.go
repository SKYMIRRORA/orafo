package webread

import (
	"bytes"
	"context"
	"crypto/subtle"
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

func Handler(manager *Manager, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		provided := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
			w.WriteHeader(401)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": Error{Code: "unauthorized"}})
			return
		}
		if r.URL.RawQuery != "" {
			w.WriteHeader(400)
			return
		}
		if r.URL.Path == "/v1/capabilities" && r.Method == "GET" {
			_ = json.NewEncoder(w).Encode(map[string]any{"profile": Profile, "policyVersion": PolicyVersion, "profileDigest": manager.ProfileDigest(), "maxPages": MaxPages, "browserIsolation": "docker-offline-chromium-v1", "javascript": false, "login": false})
			return
		}
		var out Operation
		var e error
		if r.URL.Path == "/v1/operations" && r.Method == "POST" {
			var request Request
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
			dec.DisallowUnknownFields()
			if dec.Decode(&request) != nil || dec.Decode(&struct{}{}) != io.EOF {
				w.WriteHeader(400)
				return
			}
			out, e = manager.Start(r.Context(), request)
		} else if strings.HasPrefix(r.URL.Path, "/v1/operations/") {
			rest := strings.TrimPrefix(r.URL.Path, "/v1/operations/")
			id := strings.TrimSuffix(rest, "/cancel")
			if !uuidPattern.MatchString(id) {
				w.WriteHeader(400)
				return
			}
			if r.Method == "GET" && rest == id {
				out, e = manager.Get(r.Context(), id)
			} else if r.Method == "POST" && rest == id+"/cancel" {
				out, e = manager.Cancel(r.Context(), id)
			} else {
				w.WriteHeader(405)
				return
			}
		} else {
			w.WriteHeader(404)
			return
		}
		if e != nil {
			status := 400
			code := ErrorCode(e)
			if code == "operation_not_found" {
				status = 404
			}
			if code == "idempotency_conflict" {
				status = 409
			}
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": Error{Code: code}})
			return
		}
		_ = json.NewEncoder(w).Encode(out)
	})
}

type HTTPClient struct {
	URL, Token string
	HTTP       *http.Client
}

func NewHTTPClient(base, token, caFile, certFile, keyFile string) (*HTTPClient, error) {
	u, e := url.Parse(base)
	if e != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" || u.Host == "" || token == "" {
		return nil, fail("client_configuration_invalid")
	}
	ca, e := os.ReadFile(caFile)
	if e != nil {
		return nil, e
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, fail("client_ca_invalid")
	}
	cert, e := tls.LoadX509KeyPair(certFile, keyFile)
	if e != nil {
		return nil, e
	}
	return &HTTPClient{URL: strings.TrimSuffix(base, "/"), Token: token, HTTP: &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: pool, Certificates: []tls.Certificate{cert}}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c *HTTPClient) request(ctx context.Context, method, path string, body any) (Operation, error) {
	var out Operation
	var input io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		input = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, c.URL+path, input)
	if e != nil {
		return out, e
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, e := c.HTTP.Do(req)
	if e != nil {
		return out, fail("transport_unavailable")
	}
	defer resp.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(resp.Body, MaxOperationBytes+1))
	if e != nil || len(raw) > MaxOperationBytes {
		return out, fail("response_limit")
	}
	if resp.StatusCode != 200 {
		var value struct {
			Error Error `json:"error"`
		}
		if json.Unmarshal(raw, &value) != nil || value.Error.Code == "" {
			return out, fail("transport_unavailable")
		}
		return out, &value.Error
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&out) != nil || dec.Decode(&struct{}{}) != io.EOF {
		return out, fail("response_invalid")
	}
	return out, nil
}
func (c *HTTPClient) Start(ctx context.Context, r Request) (Operation, error) {
	if _, e := Validate(r); e != nil {
		return Operation{}, e
	}
	return c.request(ctx, "POST", "/v1/operations", r)
}
func (c *HTTPClient) Get(ctx context.Context, id string) (Operation, error) {
	if !uuidPattern.MatchString(id) {
		return Operation{}, fail("request_invalid")
	}
	return c.request(ctx, "GET", "/v1/operations/"+id, nil)
}
func (c *HTTPClient) Cancel(ctx context.Context, id string) (Operation, error) {
	if !uuidPattern.MatchString(id) {
		return Operation{}, fail("request_invalid")
	}
	return c.request(ctx, "POST", "/v1/operations/"+id+"/cancel", nil)
}
