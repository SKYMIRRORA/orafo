package webread

import (
	"context"
	"crypto/tls"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

var forbiddenPrefixes = func() []netip.Prefix {
	r := []netip.Prefix{}
	for _, s := range []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4", "::/128", "::1/128", "64:ff9b::/96", "100::/64", "2001::/32", "2001:db8::/32", "2002::/16", "fc00::/7", "fe80::/10", "ff00::/8"} {
		r = append(r, netip.MustParsePrefix(s))
	}
	return r
}()

func PublicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.Zone() != "" {
		return false
	}
	for _, p := range forbiddenPrefixes {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

type Resolver interface {
	LookupNetIP(context.Context, string, string) ([]netip.Addr, error)
}
type Fetcher struct {
	Resolver    Resolver
	Dial        func(context.Context, string, string) (net.Conn, error)
	TestFixture *FixtureTransport
}

// FixtureTransport exists only for a dedicated local acceptance server. The
// production constructor never enables it; a fixture pins exact URL + IP.
type FixtureTransport struct {
	URLs         map[string]bool
	RoundTripper http.RoundTripper
}
type Fetched struct {
	HTML      []byte
	URL       string
	FetchedAt time.Time
	Hops      []Hop
}

func (f *Fetcher) Fetch(ctx context.Context, raw string, allowed map[string]bool) (Fetched, error) {
	var out Fetched
	current := raw
	resolver := f.Resolver
	if resolver == nil {
		resolver = PublicTLSResolver{}
	}
	dial := f.Dial
	if dial == nil {
		dial = (&net.Dialer{Timeout: 8 * time.Second}).DialContext
	}
	for hop := 0; hop < 5; hop++ {
		canonical, e := CanonicalURL(current)
		if e != nil || canonical != current || !allowed[current] {
			return out, fail("redirect_policy_denied")
		}
		u, _ := url.Parse(current)
		var transport http.RoundTripper
		ips := []string{}
		if f.TestFixture != nil && f.TestFixture.URLs[current] {
			transport = f.TestFixture.RoundTripper
			ips = []string{"explicit-test-fixture"}
		} else {
			resolved, e := resolver.LookupNetIP(ctx, "ip", u.Hostname())
			if e != nil || len(resolved) == 0 {
				return out, fail("dns_unavailable")
			}
			for _, ip := range resolved {
				if !PublicIP(ip) {
					return out, fail("private_destination_denied")
				}
				ips = append(ips, ip.Unmap().String())
			}
			// The exact checked address is dialed. No second DNS lookup, proxy,
			// keepalive, HTTP/2 alt endpoint, or response-provided endpoint is used.
			pinned := ips[0]
			transport = &http.Transport{Proxy: nil, DisableKeepAlives: true, ForceAttemptHTTP2: false, MaxResponseHeaderBytes: 64 << 10, TLSHandshakeTimeout: 8 * time.Second, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, ServerName: u.Hostname()}, DialContext: func(c context.Context, network, address string) (net.Conn, error) {
				return dial(c, "tcp", net.JoinHostPort(pinned, "443"))
			}}
		}
		client := &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		request, e := http.NewRequestWithContext(ctx, "GET", current, nil)
		if e != nil {
			return out, e
		}
		request.Header.Set("User-Agent", "ORAFO-PublicRead/1.0")
		request.Header.Set("Accept", "text/html")
		request.Header.Set("Accept-Encoding", "identity")
		response, e := client.Do(request)
		if e != nil {
			return out, fail("fetch_unavailable")
		}
		out.Hops = append(out.Hops, Hop{URL: current, IPs: ips, Status: response.StatusCode})
		if response.StatusCode >= 300 && response.StatusCode <= 399 {
			location := response.Header.Get("Location")
			response.Body.Close()
			if location == "" {
				return out, fail("redirect_invalid")
			}
			v, e := u.Parse(location)
			if e != nil {
				return out, fail("redirect_invalid")
			}
			current = v.String()
			continue
		}
		if response.StatusCode != 200 {
			response.Body.Close()
			return out, fail("http_status_rejected")
		}
		kind, _, e := mime.ParseMediaType(response.Header.Get("Content-Type"))
		if e != nil || kind != "text/html" || response.ContentLength > MaxHTMLBytes || strings.TrimSpace(response.Header.Get("Content-Encoding")) != "" {
			response.Body.Close()
			return out, fail("content_type_rejected")
		}
		b, e := io.ReadAll(io.LimitReader(response.Body, MaxHTMLBytes+1))
		response.Body.Close()
		if e != nil || len(b) == 0 || len(b) > MaxHTMLBytes || !utf8.Valid(b) {
			return out, fail("content_limit_rejected")
		}
		out.HTML, out.URL, out.FetchedAt = b, current, time.Now().UTC()
		return out, nil
	}
	return out, fail("redirect_limit_reached")
}
