package gateway

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestChannelTransportChecksTLSWithoutProviderHTTPRequest(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); t.Error("transport check sent HTTP") }))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	c := Channel{Endpoint: server.URL + "/generate?secret=never-echo", Model: "fixture", APIKey: "never-send-this"}
	result := checkChannelTransport(context.Background(), "text", c, &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12})
	if result.Status != "reachable" || requests.Load() != 0 || result.Verification != "transport_only_no_provider_request" {
		t.Fatal(result, requests.Load())
	}
	if strings.Contains(result.Message, "secret") || strings.Contains(result.Message, c.APIKey) {
		t.Fatal("secret leak")
	}
	result = checkChannelTransport(context.Background(), "text", c, nil)
	if result.Status != "tls_failed" {
		t.Fatal("untrusted certificate accepted", result)
	}
}

func TestChannelTransportRejectsUnknownAndUnconfigured(t *testing.T) {
	g := &Gateway{}
	if _, err := g.CheckChannelTransport(context.Background(), "user-controlled-host"); err == nil {
		t.Fatal("unknown channel accepted")
	}
	result, err := g.CheckChannelTransport(context.Background(), "text")
	if err != nil || result.Status != "not_configured" {
		t.Fatal(result, err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	result = checkChannelTransport(canceled, "text", Channel{Endpoint: "https://127.0.0.1:1/generate", Model: "fixture", APIKey: "private"}, nil)
	if result.Status != "unreachable" {
		t.Fatal(result)
	}
}
