//go:build webread_live

package webread

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWebReadRealPublicChromium(t *testing.T) {
	if os.Getenv("ORAFO_WEBREAD_LIVE_TEST") != "1" {
		t.Skip("requires explicit live Docker public GET acceptance")
	}
	imageID := os.Getenv("ORAFO_WEBREAD_RENDERER_IMAGE")
	renderer := &DockerRenderer{Image: imageID}
	m, e := NewManager(t.TempDir(), &Fetcher{}, renderer)
	if e != nil {
		t.Fatal(e)
	}
	req := Request{testID, []string{"https://example.com/", "https://example.org/"}}
	if _, e = m.Start(context.Background(), req); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	var o Operation
	for {
		o, e = m.Get(ctx, testID)
		if e != nil {
			t.Fatal(e)
		}
		if o.Terminal() {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(250 * time.Millisecond):
		}
	}
	if o.State != "succeeded" {
		t.Fatalf("real public read %s %s", o.State, o.ErrorCode)
	}
	if e = ValidateOperation(req, o, renderer.Digest()); e != nil {
		t.Fatal(e)
	}
	for _, p := range o.Pages {
		if !strings.Contains(strings.ToLower(p.Text), "example") || p.Renderer.JavascriptEnabled || !p.Renderer.TerminationProven {
			t.Fatalf("real DOM/proof missing title=%q text=%q", p.Title, p.Text)
		}
		if path := os.Getenv("ORAFO_WEBREAD_EVIDENCE"); path != "" {
			_ = os.MkdirAll(path, 0700)
			_ = os.WriteFile(filepath.Join(path, Slot(p.Index, "png")+".png"), p.Screenshot, 0600)
			_ = os.WriteFile(filepath.Join(path, Slot(p.Index, "text")+".txt"), []byte(p.Text), 0600)
		}
	}
	b, _ := json.MarshalIndent(o, "", "  ")
	if path := os.Getenv("ORAFO_WEBREAD_EVIDENCE"); path != "" {
		_ = os.WriteFile(filepath.Join(path, "public-operation.json"), b, 0600)
	}
	t.Logf("2 public pages; profile=%s; input and PNG SHA verified; Docker Chromium network none uid1000 readonly cap0", o.ProfileDigest)
	hostile := []byte(`<title>Controlled isolation</title><h1 id="safe">Static DOM</h1><script>document.querySelector('#safe').textContent='SCRIPT EXECUTED';fetch('https://example.com/')</script><img src="https://example.com/private"><iframe src="http://169.254.169.254/latest/meta-data/"></iframe><link rel="stylesheet" href="https://example.com/style.css">`)
	rendered, proof, e := renderer.Render(ctx, "a818129a-3164-4704-a4eb-226e69429880", 0, hostile)
	if e != nil || !strings.Contains(rendered.Text, "Static DOM") || strings.Contains(rendered.Text, "SCRIPT EXECUTED") || proof.JavascriptEnabled || proof.SubresourceRequests < 2 {
		t.Fatalf("hostile actual Chromium blocked=%d err=%v", proof.SubresourceRequests, e)
	}
	t.Logf("actual hostile Chromium subresources blocked=%d; script disabled", proof.SubresourceRequests)
	// Observe a real Chromium process before cancellation, then prove the entire
	// independent container is gone. This is separate from the fake journal test.
	childCtx, childCancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	cancelID := "b818129a-3164-4704-a4eb-226e69429880"
	go func() {
		_, _, e := renderer.Render(childCtx, cancelID, 0, []byte("<h1>actual cancellation</h1>"))
		done <- e
	}()
	seenChrome := false
	for attempt := 0; attempt < 100; attempt++ {
		v, exists, e := renderer.inspect(ctx, containerName(cancelID, 0), cancelID)
		if e != nil {
			childCancel()
			t.Fatal(e)
		}
		if exists && v.State.Running {
			body, status, e := renderer.call(ctx, "GET", "/containers/"+v.ID+"/top", nil, 64<<10)
			if e == nil && status == 200 && bytes.Contains(bytes.ToLower(body), []byte("chrome")) {
				seenChrome = true
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	childCancel()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("actual renderer cancellation deadline")
	}
	proven, e := renderer.Stop(ctx, cancelID)
	if !seenChrome || e != nil || !proven {
		t.Fatalf("actual Chromium cancellation chrome=%v proof=%v err=%v", seenChrome, proven, e)
	}
	if _, exists, e := renderer.inspect(ctx, containerName(cancelID, 0), cancelID); e != nil || exists {
		t.Fatal("cancelled container remains", e)
	}
	t.Log("actual Chromium process observed; cancel terminated the owned container tree and removal proven")
}

func TestWebReadRealMTLSAuthorizationAndCancel(t *testing.T) {
	if os.Getenv("ORAFO_WEBREAD_MTLS_TEST") != "1" {
		t.Skip("requires explicit dedicated mTLS acceptance")
	}
	raw, e := os.ReadFile(os.Getenv("ORAFO_WEBREAD_CLIENT_CONFIG"))
	if e != nil {
		t.Fatal("dedicated client configuration unavailable")
	}
	var config map[string]string
	if json.Unmarshal(raw, &config) != nil {
		t.Fatal("dedicated config invalid")
	}
	client, e := NewHTTPClient(config["ORAFO_WEB_READ_URL"], config["ORAFO_WEB_READ_TOKEN"], config["ORAFO_WEB_READ_CA_FILE"], config["ORAFO_WEB_READ_CERT_FILE"], config["ORAFO_WEB_READ_KEY_FILE"])
	if e != nil {
		t.Fatal(e)
	}
	capabilities := func(c *HTTPClient, token string) (int, error) {
		req, _ := http.NewRequest("GET", c.URL+"/v1/capabilities", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, e := c.HTTP.Do(req)
		if e != nil {
			return 0, e
		}
		defer r.Body.Close()
		_, _ = io.Copy(io.Discard, r.Body)
		return r.StatusCode, nil
	}
	if status, e := capabilities(client, client.Token); e != nil || status != 200 {
		t.Fatalf("real mTLS capabilities=%d error=%v", status, e)
	}
	if status, e := capabilities(client, "deliberately-wrong-token"); e != nil || status != 401 {
		t.Fatalf("wrong token=%d error=%v", status, e)
	}
	noCert := *client
	transport := client.HTTP.Transport.(*http.Transport).Clone()
	transport.TLSClientConfig = transport.TLSClientConfig.Clone()
	transport.TLSClientConfig.Certificates = []tls.Certificate{}
	noCert.HTTP = &http.Client{Transport: transport, Timeout: 5 * time.Second}
	if _, e := capabilities(&noCert, client.Token); e == nil {
		t.Fatal("missing client certificate admitted")
	}
	id := "c818129a-3164-4704-a4eb-226e69429880"
	req := Request{id, []string{"https://example.com/"}}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	o, e := client.Start(ctx, req)
	if e != nil {
		t.Fatal(e)
	}
	if o.ProfileDigest != config["ORAFO_WEB_READ_PROFILE_DIGEST"] {
		t.Fatal("real daemon profile mismatch")
	}
	same, e := client.Start(ctx, req)
	if e != nil || same.OperationID != id {
		t.Fatal("real daemon same-ID replay changed")
	}
	if _, e = client.Start(ctx, Request{id, []string{"https://example.org/"}}); ErrorCode(e) != "idempotency_conflict" {
		t.Fatal("real daemon changed input admitted", e)
	}
	stopped, e := client.Cancel(ctx, id)
	if e != nil || !stopped.Terminal() || !stopped.TerminationProven {
		t.Fatalf("real daemon termination %s proof=%v err=%v", stopped.State, stopped.TerminationProven, e)
	}
	if stopped.State == "cancelled" && (len(stopped.Pages) > 0 || stopped.Sealed) {
		t.Fatal("cancelled data published")
	}
	t.Log("real mTLS/token rejection, exact-ID replay/conflict, and original cancellation proof passed")
}
