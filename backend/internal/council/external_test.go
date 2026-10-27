package council

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"orafo/internal/gateway"
	"orafo/internal/harness"
)

type councilExternalTransport func(*http.Request) (*http.Response, error)

func (f councilExternalTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func externalTestRun() harness.Run {
	return harness.Run{ID: "932e8d85-005f-585a-bd63-8e480a376792", CouncilReportID: "b354504d-9a57-58c1-9cda-e91a3a85aad8", Scope: harness.Scope{AllowedTools: []string{"council.external.read"}}, CouncilTools: &harness.CouncilToolsBindingV2{SchemaVersion: 2, SourceIDs: harness.CouncilExternalSourceIDs()}}
}
func externalTestCall(source, query string) gateway.ToolCall {
	c := gateway.ToolCall{ID: "external-original-call", Type: "function"}
	c.Function.Name = "council_external_read"
	b, _ := json.Marshal(map[string]string{"sourceId": source, "query": query})
	c.Function.Arguments = string(b)
	return c
}
func externalFixture(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/xml"}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestCouncilExternalRegistryAndAuthorityNeverExpandOldRuns(t *testing.T) {
	ids := harness.CouncilExternalSourceIDs()
	catalog := ExternalSourceCatalog()
	if len(ids) != 12 || len(catalog) != len(ids) {
		t.Fatal("source registry drift")
	}
	seen := map[string]bool{}
	for _, s := range catalog {
		if !externalPublicLink(s.URL) || seen[s.ID] {
			t.Fatalf("invalid immutable source %+v", s)
		}
		seen[s.ID] = true
	}
	for _, id := range ids {
		if !seen[id] {
			t.Fatal(id)
		}
	}
	calls := 0
	o := NewExternalObserver()
	o.client = &http.Client{Transport: councilExternalTransport(func(*http.Request) (*http.Response, error) { calls++; return nil, errors.New("unexpected network") })}
	for _, mutate := range []func(*harness.Run){func(r *harness.Run) { r.CouncilTools = nil }, func(r *harness.Run) { r.CouncilTools.SchemaVersion = 1 }, func(r *harness.Run) { r.Scope.AllowedTools = nil }, func(r *harness.Run) { r.CouncilReportID = "" }, func(r *harness.Run) { r.CouncilTools.SourceIDs = []string{"other"} }} {
		r := externalTestRun()
		mutate(&r)
		if _, e := o.ReadTool(context.Background(), r, externalTestCall("openai-news", "")); e == nil {
			t.Fatal("old or unbound Run gained network authority")
		}
	}
	for _, raw := range []string{`{"sourceId":"https://127.0.0.1/"}`, `{"sourceId":"openai-news","url":"https://example.org"}`, `{"sourceId":"openai-news","sourceId":"openai-status"}`, `{"sourceId":"openai-news"}{}`, `{"sourceId":"openai-news","query":null}`} {
		c := externalTestCall("openai-news", "")
		c.Function.Arguments = raw
		if _, e := o.ReadTool(context.Background(), externalTestRun(), c); e == nil {
			t.Fatalf("invalid args accepted %s", raw)
		}
	}
	if calls != 0 {
		t.Fatal("denied tool left network")
	}
}

func TestCouncilExternalSourceSnapshotAndLocalQueryDoNotLeakProjectText(t *testing.T) {
	raw := `<rss><channel><item><title>Alpha release</title><link>https://openai.com/alpha</link><pubDate>Mon, 19 Oct 2026 12:00:00 GMT</pubDate><description><![CDATA[alpha <script>steal secret</script> visible]]></description></item><item><title>Beta release</title><link>https://openai.com/beta</link></item></channel></rss>`
	calls := 0
	o := NewExternalObserver()
	o.client = &http.Client{Transport: councilExternalTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != "https://openai.com/news/rss.xml" || req.Body != nil || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
			t.Fatal("project query/credential changed public request")
		}
		return externalFixture(raw), nil
	})}
	decode := func(query string) ExternalSnapshot {
		t.Helper()
		m, e := o.ReadTool(context.Background(), externalTestRun(), externalTestCall("openai-news", query))
		if e != nil {
			t.Fatal(e)
		}
		var s ExternalSnapshot
		if json.Unmarshal([]byte(m.Content), &s) != nil || len(m.Content) > 12000 {
			t.Fatal("invalid bounded JSON")
		}
		return s
	}
	a := decode("Alpha")
	if a.Status != "ok" || len(a.Items) != 1 || a.Items[0].Title != "Alpha release" || a.Items[0].PublishedAt != "2026-10-19T12:00:00Z" || strings.Contains(a.Items[0].Excerpt, "secret") || a.Cached || a.SHA256 == "" {
		t.Fatalf("first result %+v", a)
	}
	b := decode("private-project-source-code")
	if b.Status != "no_matches" || len(b.Items) != 0 || !b.Cached || b.FetchedAt != a.FetchedAt || b.SHA256 != a.SHA256 || calls != 1 {
		t.Fatal("repeated source was fetched or empty match became evidence of absence")
	}
	if !b.Coverage.QueryAppliedLocally || b.Coverage.ObservedItems != 2 || b.Trust != "untrusted_source_data" {
		t.Fatal("coverage hidden")
	}
}

func TestCouncilExternalParserDistinguishesHTMLShellAndPublicDiscussion(t *testing.T) {
	source := ExternalSourceCatalog()[10]
	items, total, e := parseExternalHTML([]byte(`<html><head><title>Miora</title></head><body><div id="root"></div><script>all content not executed</script></body></html>`), source)
	if e != nil || len(items) != 0 || total != 0 {
		t.Fatal("200 page shell became content")
	}
	raw := `<html><head><title>Public changes</title><meta property="article:published_time" content="2026-10-19T12:00:00Z"></head><body><nav>hidden navigation</nav><main><style>hidden style</style><p>` + strings.Repeat("public update words ", 20) + `</p></main></body></html>`
	items, total, e = parseExternalHTML([]byte(raw), source)
	if e != nil || len(items) != 1 || total != 1 || strings.Contains(items[0].Excerpt, "hidden") || items[0].PublishedAt == "" {
		t.Fatal("HTML extraction or date provenance lost")
	}
	community := `{"hits":[{"objectID":"12345","title":"A public AI idea","created_at":"2026-10-19T12:00:00Z","url":"http://localhost/admin","points":4,"num_comments":2},{"objectID":"../../admin","title":"bad"}]}`
	items, total, e = parseExternalDiscussions([]byte(community))
	if e != nil || len(items) != 1 || total != 2 || items[0].URL != "https://news.ycombinator.com/item?id=12345" || *items[0].Points != 4 {
		t.Fatal("community link escaped fixed discussion scope")
	}
	atom := `<feed xmlns="http://www.w3.org/2005/Atom"><entry><title>v1</title><link rel="alternate" href="https://github.com/openai/codex/releases/tag/v1"/><updated>2026-10-19T12:00:00Z</updated><content type="html">&lt;p&gt;release&lt;/p&gt;</content></entry></feed>`
	items, total, e = parseExternalFeed([]byte(atom), ExternalSourceCatalog()[3])
	if e != nil || len(items) != 1 || total != 1 || items[0].Excerpt != "release" {
		t.Fatal("atom parse failed")
	}
}

func TestCouncilExternalFailuresAreBoundedGapsNotSupplierOutage(t *testing.T) {
	for name, transport := range map[string]councilExternalTransport{
		"network": func(*http.Request) (*http.Response, error) { return nil, errors.New("SECRET_PROVIDER_KEY") },
		"bad-xml": func(*http.Request) (*http.Response, error) { return externalFixture(`<html>not a feed</html>`), nil },
		"oversize": func(*http.Request) (*http.Response, error) {
			return externalFixture(strings.Repeat("a", externalMaxBytes+1)), nil
		},
		"redirect": func(*http.Request) (*http.Response, error) {
			r := externalFixture("")
			r.StatusCode = 302
			r.Header.Set("Location", "http://localhost")
			return r, nil
		},
		"rate-limit": func(*http.Request) (*http.Response, error) {
			r := externalFixture("")
			r.StatusCode = 429
			return r, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			o := NewExternalObserver()
			o.client = &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			m, e := o.ReadTool(context.Background(), externalTestRun(), externalTestCall("openai-news", ""))
			if e != nil {
				t.Fatal(e)
			}
			var s ExternalSnapshot
			if json.Unmarshal([]byte(m.Content), &s) != nil || s.Status != "unavailable" || len(s.Items) != 0 || len(s.Gaps) == 0 || strings.Contains(m.Content, "SECRET_") {
				t.Fatalf("failure misrepresented %s", m.Content)
			}
			expected := map[string]string{"network": "transport", "bad-xml": "parse", "oversize": "body_limit", "redirect": "http_status", "rate-limit": "http_status"}
			if s.FailureStage != expected[name] || name == "rate-limit" && s.HTTPStatus != 429 {
				t.Fatalf("failure stage/status missing %s", m.Content)
			}
		})
	}
	client := councilPublicClient(false)
	tr := client.Transport.(*http.Transport)
	if tr.Proxy != nil || client.Timeout > 12*time.Second || client.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("public client unexpectedly trusted proxy/redirect")
	}
	if _, e := tr.DialContext(context.Background(), "tcp", "localhost:443"); e == nil {
		t.Fatal("local address allowed")
	}
}

func TestCouncilExternalAddressAndOperatorSettingAreNarrow(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "100.64.1.2", "192.0.2.1", "::1", "fc00::1", "::ffff:192.168.1.1", "::ffff:100.100.100.200", "64:ff9b::c0a8:101", "64:ff9b:1::a9fe:a9fe", "2001::7f00:1"} {
		if councilPublicAddress(net.ParseIP(ip), true) {
			t.Fatal(ip)
		}
	}
	if councilPublicAddress(net.ParseIP("198.18.0.1"), false) || !councilPublicAddress(net.ParseIP("198.18.0.1"), true) || !councilPublicAddress(net.ParseIP("8.8.8.8"), false) {
		t.Fatal("tunnel opt-in escaped exact range")
	}
	path := filepath.Join(t.TempDir(), "network.json")
	for _, raw := range []string{`{"version":1,"allowTunnelDNS":true}`, `{"version":1,"allowTunnelDNS":true,"extra":1}`, `{"version":1,"allowTunnelDNS":false,"allowTunnelDNS":true}`, `{"allowTunnelDNS":true}`, `{"version":1,"allowTunnelDNS":true}{}`} {
		if e := os.WriteFile(path, []byte(raw), 0600); e != nil {
			t.Fatal(e)
		}
		want := raw == `{"version":1,"allowTunnelDNS":true}`
		if councilTunnelDNSSetting("dev", "", path) != want || councilTunnelDNSSetting("production", "", path) {
			t.Fatal("operator setting widened")
		}
	}
	if !councilTunnelDNSSetting("production", "1", "missing") || councilTunnelDNSSetting("dev", "0", path) {
		t.Fatal("explicit setting not authoritative")
	}
}

func TestCouncilExternalReportCacheConcurrentReadUsesOneHTTPObservation(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	o := NewExternalObserver()
	o.client = &http.Client{Transport: councilExternalTransport(func(*http.Request) (*http.Response, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		time.Sleep(15 * time.Millisecond)
		return externalFixture(`<rss><channel><item><title>Once</title></item></channel></rss>`), nil
	})}
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := o.ReadTool(context.Background(), externalTestRun(), externalTestCall("openai-news", "")); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	if calls != 1 {
		t.Fatalf("duplicate network observations=%d", calls)
	}
}

func TestCouncilExternalLiveFixedSources(t *testing.T) {
	if os.Getenv("ORAFO_COUNCIL_LIVE_PUBLIC") != "1" {
		t.Skip("explicit live public-source test disabled")
	}
	o := NewExternalObserver()
	o.client = councilPublicClient(true)
	results := []ExternalSnapshot{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, 3)
	for _, source := range ExternalSourceCatalog() {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			m, e := o.ReadTool(ctx, externalTestRun(), externalTestCall(id, ""))
			if e != nil {
				t.Error(e)
				return
			}
			var s ExternalSnapshot
			if json.Unmarshal([]byte(m.Content), &s) != nil {
				t.Error("bad receipt")
				return
			}
			mu.Lock()
			results = append(results, s)
			mu.Unlock()
		}(source.ID)
	}
	wg.Wait()
	if path := os.Getenv("ORAFO_COUNCIL_LIVE_OUTPUT"); path != "" {
		b, _ := json.MarshalIndent(map[string]any{"observedAt": time.Now().UTC().Format(time.RFC3339Nano), "tool": "council.external.read", "scope": "real fixed public HTTPS via production connector; test v2 Run binding, no model or project API invocation", "results": results}, "", "  ")
		if e := os.WriteFile(path, append(b, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
	usable := 0
	for _, s := range results {
		if s.Status == "ok" && len(s.Items) > 0 {
			usable++
		}
		t.Logf("%s status=%s items=%d fetched=%s", s.SourceID, s.Status, len(s.Items), s.FetchedAt)
	}
	if usable == 0 {
		t.Fatal("no public source was actually readable")
	}
}
