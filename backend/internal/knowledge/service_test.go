package knowledge

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestKnowledgeDouyinBoardTimeIsNotItemPublication(t *testing.T) {
	now := time.Date(2026, 10, 18, 14, 2, 2, 0, time.UTC)
	result, e := parseFeed(publicFeeds[0], []byte(`{"status_code":0,"active_time":"2026-10-18 22:02:01","word_list":[{"word":"验收夹具"}]}`), now)
	if e != nil || len(result.Items) != 1 || result.SourceUpdatedAt != "2026-10-18T14:02:01Z" || result.Freshness != "current" {
		t.Fatal(result, e)
	}
	if result.Items[0].Sources[0].PublishedAt != "" || result.Items[0].ObservedAt != now.Format(time.RFC3339Nano) || result.Items[0].Mechanism != "" || len(result.Items[0].Uses) != 0 {
		t.Fatal("discovery fabricated publication or creative verification", result)
	}
	for _, stamp := range []string{"2026-10-16 22:02:01", "2026-10-19 22:02:01", "", "garbage"} {
		_, e = parseFeed(publicFeeds[0], []byte(`{"status_code":0,"active_time":"`+stamp+`","word_list":[{"word":"cache"}]}`), now)
		if !errors.Is(e, errStaleFeed) {
			t.Fatalf("stale/missing/future board accepted: %q %v", stamp, e)
		}
	}
}

func TestKnowledgeBilibiliPublicationDoesNotProveBoardFreshness(t *testing.T) {
	now := time.Date(2026, 10, 18, 14, 2, 2, 0, time.UTC)
	result, e := parseFeed(publicFeeds[1], []byte(`{"code":0,"data":{"list":[{"bvid":"BV1234567890","title":"旧视频重新上榜","pubdate":1700000000},{"bvid":"../escape","title":"bad"}]}}`), now)
	if e != nil || len(result.Items) != 1 || result.Freshness != "observed_only" || result.SourceUpdatedAt != "" {
		t.Fatal(result, e)
	}
	if result.Items[0].Sources[0].PublishedAt != "2023-11-14T22:13:20Z" || !strings.Contains(result.Items[0].Sources[0].URL, "/BV1234567890") {
		t.Fatal(result)
	}
}

func TestKnowledgeFeedRejectsMalformedAndInvalidEntries(t *testing.T) {
	now := time.Date(2026, 10, 18, 14, 2, 2, 0, time.UTC)
	result, e := parseFeed(publicFeeds[0], []byte(`{"status_code":0,"active_time":"2026-10-18 22:02:01","word_list":[{"word":"bad\u0000title"},{"word":"有效夹具"}]}`), now)
	if e != nil || len(result.Items) != 1 || result.Items[0].Title != "有效夹具" {
		t.Fatal(result, e)
	}
	for _, raw := range []string{`{}`, `{"status_code":0,"word_list":[]}`, `{"code":0}`, "{\"word\":\"\xff\"}"} {
		if _, e := parseFeed(publicFeeds[0], []byte(raw), now); e == nil {
			t.Fatal("bad external input accepted", raw)
		}
	}
}

type knowledgeRoundTrip func(*http.Request) (*http.Response, error)

func (f knowledgeRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestKnowledgeFetchBoundsAndSourceAllowlist(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{{"redirect", 302, ""}, {"oversized", 200, strings.Repeat("x", maxFeedBytes+1)}, {"bad JSON", 200, "<html>"}} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			s := &Service{client: &http.Client{Transport: knowledgeRoundTrip(func(r *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}, nil
			})}}
			if _, e := s.fetch(context.Background(), publicFeeds[0], time.Now()); e == nil || calls != 1 {
				t.Fatal("source bound did not reject", e, calls)
			}
			if _, e := s.fetch(context.Background(), Feed{ID: "injected", URL: "http://127.0.0.1/private"}, time.Now()); e == nil || calls != 1 {
				t.Fatal("arbitrary source was requested", e, calls)
			}
		})
	}
}

func TestKnowledgePublicClientHasNoProxyAndBlocksLocalTargets(t *testing.T) {
	t.Setenv("ORAFO_KNOWLEDGE_ALLOW_TUNNEL_DNS", "")
	client := publicClient()
	transport := client.Transport.(*http.Transport)
	if transport.Proxy != nil || client.Timeout > 10*time.Second || client.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("network limits changed")
	}
	if _, e := transport.DialContext(context.Background(), "tcp", "localhost:80"); e == nil {
		t.Fatal("unlisted host dialed")
	}
	for _, ip := range []string{"127.0.0.1", "::1", "10.1.2.3", "192.168.1.1", "100.64.1.1", "169.254.169.254", "192.0.2.2", "2001:db8::1", "::ffff:127.0.0.1", "::ffff:100.100.100.200", "64:ff9b::a9fe:a9fe", "64:ff9b:1::a9fe:a9fe", "2002:7f00:1::", "2001::7f00:1"} {
		if publicAddress(net.ParseIP(ip)) {
			t.Fatal("private/reserved address accepted", ip)
		}
	}
	if !publicAddress(net.ParseIP("8.8.8.8")) {
		t.Fatal("public address refused")
	}
}

func TestKnowledgeFakeIPExceptionIsExplicitAndNarrow(t *testing.T) {
	for _, ip := range []string{"198.18.0.1", "198.19.255.254"} {
		parsed := net.ParseIP(ip)
		if allowedSourceAddress(parsed, false) || !allowedSourceAddress(parsed, true) {
			t.Fatal("fake-IP exception must be explicit", ip)
		}
	}
	for _, ip := range []string{"127.0.0.1", "192.168.1.1", "10.0.0.1", "169.254.169.254", "198.20.0.1", "2001:db8::1", "64:ff9b::a9fe:a9fe", "64:ff9b:1::a9fe:a9fe", "::ffff:100.100.100.200"} {
		parsed := net.ParseIP(ip)
		if ip != "198.20.0.1" && allowedSourceAddress(parsed, true) {
			t.Fatal("tunnel opt-in admitted unrelated private IP", ip)
		}
	}
	t.Setenv("ORAFO_KNOWLEDGE_ALLOW_TUNNEL_DNS", "1")
	client := publicClient()
	transport := client.Transport.(*http.Transport)
	if _, e := transport.DialContext(context.Background(), "tcp", "untrusted.example:443"); e == nil {
		t.Fatal("tunnel opt-in widened hostname allowlist")
	}
	if transport.TLSClientConfig != nil && transport.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("tunnel opt-in disabled certificate validation")
	}
}
