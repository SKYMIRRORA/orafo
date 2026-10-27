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

const testID = "f918129a-3164-4704-a4eb-226e69429880"

type resolverFunc func(context.Context, string, string) ([]netip.Addr, error)

func (f resolverFunc) LookupNetIP(c context.Context, n, h string) ([]netip.Addr, error) {
	return f(c, n, h)
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestWebReadURLPolicy(t *testing.T) {
	for _, u := range []string{"http://example.com/", "https://user:pass@example.com/", "https://example.com:444/", "https://example.com/?key=x", "https://example.com/#x", "https://example.com/?", "https://localhost/", "https://[::1]/", "https://example.com/%2Fsecret", "https://dns.google/resolve", "https://example.com/dns-query", "https://example.com/\\x"} {
		t.Run(u, func(t *testing.T) {
			if _, e := CanonicalURL(u); e == nil {
				t.Fatal("unsafe URL admitted")
			}
		})
	}
	if _, e := Validate(Request{testID, []string{"https://example.com/"}}); e != nil {
		t.Fatal(e)
	}
	if _, e := Validate(Request{testID, []string{"https://example.com/", "https://example.com/"}}); e == nil {
		t.Fatal("duplicate")
	}
}
func TestWebReadIPPolicy(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.100.100.200", "0.0.0.0", "198.18.0.1", "224.0.0.1", "::1", "::ffff:127.0.0.1", "::ffff:100.100.100.200", "fd00::1", "fe80::1", "64:ff9b::a00:1", "64:ff9b:1::a9fe:a9fe", "2002:7f00:1::"} {
		if PublicIP(netip.MustParseAddr(s)) {
			t.Fatalf("private admitted: %s", s)
		}
	}
	for _, s := range []string{"93.184.216.34", "1.1.1.1", "2606:4700:4700::1111"} {
		if !PublicIP(netip.MustParseAddr(s)) {
			t.Fatalf("public rejected %s", s)
		}
	}
}

func TestWebReadRechecksReservedDNSAfterAllowedRedirect(t *testing.T) {
	for _, raw := range []string{"100.100.100.200", "::ffff:100.100.100.200", "64:ff9b::a9fe:a9fe", "64:ff9b:1::a9fe:a9fe"} {
		t.Run(raw, func(t *testing.T) {
			requests, lookups, dials := 0, 0, 0
			fetcher := &Fetcher{
				TestFixture: &FixtureTransport{
					URLs: map[string]bool{"https://fixture.invalid/": true},
					RoundTripper: transportFunc(func(*http.Request) (*http.Response, error) {
						requests++
						return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{"https://allowed.invalid/"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
					}),
				},
				Resolver: resolverFunc(func(context.Context, string, string) ([]netip.Addr, error) {
					lookups++
					return []netip.Addr{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr(raw)}, nil
				}),
				Dial: func(context.Context, string, string) (net.Conn, error) {
					dials++
					return nil, io.EOF
				},
			}
			_, err := fetcher.Fetch(context.Background(), "https://fixture.invalid/", map[string]bool{"https://fixture.invalid/": true, "https://allowed.invalid/": true})
			if ErrorCode(err) != "private_destination_denied" || requests != 1 || lookups != 1 || dials != 0 {
				t.Fatalf("redirect's mixed DNS answers were not rejected before dialing: requests=%d lookups=%d dials=%d err=%v", requests, lookups, dials, err)
			}
		})
	}
}
func TestWebReadDNSPinAndMixedAnswers(t *testing.T) {
	var calls atomic.Int32
	var address string
	f := &Fetcher{Resolver: resolverFunc(func(context.Context, string, string) ([]netip.Addr, error) {
		calls.Add(1)
		return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
	}), Dial: func(_ context.Context, _, a string) (net.Conn, error) { address = a; return nil, io.EOF }}
	_, e := f.Fetch(context.Background(), "https://example.com/", map[string]bool{"https://example.com/": true})
	if e == nil || calls.Load() != 1 || address != "93.184.216.34:443" {
		t.Fatalf("pin failed %s %d %v", address, calls.Load(), e)
	}
	f.Resolver = resolverFunc(func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("127.0.0.1")}, nil
	})
	address = ""
	_, e = f.Fetch(context.Background(), "https://example.com/", map[string]bool{"https://example.com/": true})
	if ErrorCode(e) != "private_destination_denied" || address != "" {
		t.Fatal("mixed/rebinding answer dialed")
	}
}
func TestWebReadControlledLocalNegativeFixture(t *testing.T) {
	var count atomic.Int32
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("ambient credentials or upload")
		}
		switch r.URL.Path {
		case "/redirect":
			w.Header().Set("Location", "https://127.0.0.1/")
			w.WriteHeader(302)
		case "/loop":
			w.Header().Set("Location", "/loop")
			w.WriteHeader(302)
		case "/json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{}"))
		case "/huge":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.Copy(w, strings.NewReader(strings.Repeat("a", MaxHTMLBytes+1)))
		default:
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<h1>controlled</h1>"))
		}
	}))
	defer local.Close()
	fixtureURLs := map[string]bool{}
	for _, p := range []string{"/redirect", "/loop", "/json", "/huge", "/ok"} {
		fixtureURLs["https://fixture.invalid"+p] = true
	}
	f := &Fetcher{TestFixture: &FixtureTransport{URLs: fixtureURLs, RoundTripper: transportFunc(func(r *http.Request) (*http.Response, error) {
		copy := r.Clone(r.Context())
		copy.URL.Scheme = "http"
		copy.URL.Host = strings.TrimPrefix(local.URL, "http://")
		return http.DefaultTransport.RoundTrip(copy)
	})}}
	for _, p := range []string{"redirect", "loop", "json", "huge"} {
		t.Run(p, func(t *testing.T) {
			before := count.Load()
			_, e := f.Fetch(context.Background(), "https://fixture.invalid/"+p, fixtureURLs)
			if e == nil {
				t.Fatal("unsafe fixture accepted")
			}
			if p == "redirect" && count.Load() != before+1 {
				t.Fatal("redirect target requested")
			}
		})
	}
	got, e := f.Fetch(context.Background(), "https://fixture.invalid/ok", fixtureURLs)
	if e != nil || !bytes.Contains(got.HTML, []byte("controlled")) {
		t.Fatal(e)
	}
}

type fakeRenderer struct {
	calls    atomic.Int32
	blocking bool
}

func (f *fakeRenderer) Digest() string {
	return RendererProfileDigest("sha256:" + strings.Repeat("1", 64))
}
func (f *fakeRenderer) Stop(context.Context, string) (bool, error) { return true, nil }
func (f *fakeRenderer) Render(ctx context.Context, _ string, _ int, _ []byte) (Rendered, Receipt, error) {
	f.calls.Add(1)
	if f.blocking {
		<-ctx.Done()
		return Rendered{}, Receipt{}, ctx.Err()
	}
	return Rendered{}, Receipt{}, fail("intentional_test_failure")
}
func localManager(t *testing.T, renderer Renderer) *Manager {
	t.Helper()
	f := &Fetcher{TestFixture: &FixtureTransport{URLs: map[string]bool{"https://fixture.invalid/": true}, RoundTripper: transportFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/html"}}, Body: io.NopCloser(strings.NewReader("<h1>test</h1>"))}, nil
	})}}
	m, e := NewManager(t.TempDir(), f, renderer)
	if e != nil {
		t.Fatal(e)
	}
	return m
}
func TestWebReadJournalCancelIdempotency(t *testing.T) {
	f := &fakeRenderer{blocking: true}
	m := localManager(t, f)
	req := Request{testID, []string{"https://fixture.invalid/"}}
	if _, e := m.Start(context.Background(), req); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 100 && f.calls.Load() == 0; i++ {
		time.Sleep(time.Millisecond)
	}
	if _, e := m.Start(context.Background(), req); e != nil {
		t.Fatal(e)
	}
	if _, e := m.Start(context.Background(), Request{testID, []string{"https://example.com/"}}); ErrorCode(e) != "idempotency_conflict" {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	o, e := m.Cancel(ctx, testID)
	if e != nil || o.State != "cancelled" || !o.TerminationProven || o.Sealed || len(o.Pages) > 0 || f.calls.Load() != 1 {
		t.Fatalf("cancel failed %s %v", o.State, e)
	}
	m2, e := NewManager(m.Root, m.Fetcher, f)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = m2.Start(ctx, req); e != nil || f.calls.Load() != 1 {
		t.Fatal("restart resent")
	}
}
func TestWebReadRestartUnknownNeverResends(t *testing.T) {
	f := &fakeRenderer{}
	m := localManager(t, f)
	req := Request{testID, []string{"https://fixture.invalid/"}}
	hash, _ := Validate(req)
	v := record{Request: req, Operation: Operation{OperationID: testID, RequestHash: hash, State: "running", ProfileDigest: f.Digest()}}
	if e := m.save(v); e != nil {
		t.Fatal(e)
	}
	m2, e := NewManager(m.Root, m.Fetcher, f)
	if e != nil {
		t.Fatal(e)
	}
	o, e := m2.Start(context.Background(), req)
	if e != nil || o.State != "unknown" || f.calls.Load() != 0 {
		t.Fatal("unknown retried")
	}
	o, e = m2.Cancel(context.Background(), testID)
	if e != nil || o.State != "cancelled" || !o.TerminationProven {
		t.Fatal("unknown cleanup failed")
	}
}
func testOperation(t *testing.T) (Request, Operation) {
	t.Helper()
	req := Request{testID, []string{"https://example.com/"}}
	hash, _ := Validate(req)
	var pngBytes bytes.Buffer
	_ = png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 1280, 800)))
	now := time.Now().UTC()
	p := Page{Index: 0, URL: req.URLs[0], FinalURL: req.URLs[0], FetchedAt: now, HTML: []byte("<h1>x</h1>"), Text: "x", Screenshot: pngBytes.Bytes(), Hops: []Hop{{URL: req.URLs[0], IPs: []string{"1.1.1.1"}, Status: 200}}, Renderer: Receipt{Kind: "docker-offline-chromium-v1", ImageDigest: "sha256:" + strings.Repeat("1", 64), ContainerID: strings.Repeat("2", 64), NetworkMode: "none", ReadOnlyRoot: true, CapDropAll: true, User: "1000:1000", TerminationProven: true}}
	p.HTMLSHA256 = Sum(p.HTML)
	p.DOM = "<html><head></head><body><h1>x</h1></body></html>"
	p.DOMSHA256 = Sum([]byte(p.DOM))
	p.TextSHA256 = Sum([]byte(p.Text))
	p.ScreenshotSHA256 = Sum(p.Screenshot)
	o := Operation{SchemaVersion: 1, OperationID: testID, RequestHash: hash, ProfileDigest: RendererProfileDigest(p.Renderer.ImageDigest), State: "succeeded", Sealed: true, TerminationProven: true, Pages: []Page{p}, StartedAt: now.Add(-time.Second), FinishedAt: &now}
	o.Report, _ = json.Marshal(Report{SchemaVersion: 1, Profile: Profile, PolicyVersion: PolicyVersion, RequestHash: hash, URLs: req.URLs, Pages: []PageMetadata{metadata(p)}})
	o.ReportSHA256 = Sum(o.Report)
	return req, o
}
func TestWebReadOutputIndependentValidation(t *testing.T) {
	req, original := testOperation(t)
	if e := ValidateOperation(req, original, original.ProfileDigest); e != nil {
		t.Fatal(e)
	}
	for _, what := range []string{"html", "text", "png", "url", "profile", "termination", "network", "image", "hop"} {
		t.Run(what, func(t *testing.T) {
			o := clone(original)
			switch what {
			case "html":
				o.Pages[0].HTML = []byte("changed")
			case "text":
				o.Pages[0].Text = "changed"
			case "png":
				o.Pages[0].Screenshot = []byte("bad")
			case "url":
				o.Pages[0].FinalURL = "https://evil.com/"
			case "profile":
				o.ProfileDigest = strings.Repeat("f", 64)
			case "termination":
				o.TerminationProven = false
			case "network":
				o.Pages[0].Hops[0].IPs = []string{"127.0.0.1"}
			case "image":
				o.Pages[0].Renderer.ImageDigest = "sha256:" + strings.Repeat("9", 64)
			case "hop":
				o.Pages[0].Hops[0].Status = 302
			}
			if e := ValidateOperation(req, o, original.ProfileDigest); e == nil {
				t.Fatal("tampering accepted")
			}
		})
	}
}
func TestWebReadHTTPStrictAndAuthorization(t *testing.T) {
	m := localManager(t, &fakeRenderer{})
	s := httptest.NewServer(Handler(m, "dedicated-secret"))
	defer s.Close()
	for _, v := range []struct {
		path, token, body string
		status            int
	}{{"/v1/capabilities", "", "", 401}, {"/v1/operations", "dedicated-secret", `{"operationId":"` + testID + `","urls":["https://example.com/"],"upload":"x"}`, 400}, {"/v1/capabilities?x=y", "dedicated-secret", "", 400}} {
		method := "GET"
		if v.body != "" {
			method = "POST"
		}
		req, _ := http.NewRequest(method, s.URL+v.path, strings.NewReader(v.body))
		req.Header.Set("Authorization", "Bearer "+v.token)
		r, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		r.Body.Close()
		if r.StatusCode != v.status {
			t.Fatalf("%s status %d want%d", v.path, r.StatusCode, v.status)
		}
	}
}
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
