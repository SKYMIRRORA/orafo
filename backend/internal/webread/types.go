package webread

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const Profile = "web-read-v1"
const PolicyVersion = "public-get-v1"
const MaxPages = 4
const MaxHTMLBytes = 1 << 20
const MaxTextBytes = 64 << 10
const MaxPNGBytes = 2 << 20
const MaxOperationBytes = 32 << 20

var uuidPattern = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var hostPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$`)

type Request struct {
	OperationID string   `json:"operationId"`
	URLs        []string `json:"urls"`
}
type Error struct {
	Code string `json:"code"`
}

func (e *Error) Error() string { return e.Code }
func fail(code string) error   { return &Error{Code: code} }
func ErrorCode(e error) string {
	var v *Error
	if errors.As(e, &v) {
		return v.Code
	}
	return "transport_unavailable"
}
func Sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func CanonicalURL(raw string) (string, error) {
	if len(raw) < 1 || len(raw) > 2048 || strings.TrimSpace(raw) != raw || strings.ContainsAny(raw, "\r\n\x00\\") {
		return "", fail("url_invalid")
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" || u.Opaque != "" || u.Host == "" || (u.Port() != "" && u.Port() != "443") {
		return "", fail("url_policy_denied")
	}
	host := strings.ToLower(u.Hostname())
	if !hostPattern.MatchString(host) || !strings.Contains(host, ".") || strings.HasSuffix(host, ".") || strings.Contains(host, "..") || len(host) > 253 {
		return "", fail("url_policy_denied")
	}
	u.Host = host
	if host == "dns.google" || host == "cloudflare-dns.com" || host == "dns.quad9.net" || strings.HasPrefix(strings.ToLower(u.Path), "/dns-query") || strings.HasPrefix(strings.ToLower(u.Path), "/resolve") {
		return "", fail("dns_endpoint_denied")
	}
	if u.Path == "" {
		u.Path = "/"
	}
	if u.RawPath != "" {
		return "", fail("url_policy_denied")
	}
	return u.String(), nil
}
func Validate(r Request) (string, error) {
	if !uuidPattern.MatchString(r.OperationID) || len(r.URLs) < 1 || len(r.URLs) > MaxPages {
		return "", fail("request_invalid")
	}
	seen := map[string]bool{}
	for _, raw := range r.URLs {
		u, e := CanonicalURL(raw)
		if e != nil || u != raw || seen[u] {
			return "", fail("url_policy_denied")
		}
		seen[u] = true
	}
	b, _ := json.Marshal(r)
	return Sum(b), nil
}

type Hop struct {
	URL    string   `json:"url"`
	IPs    []string `json:"ips"`
	Status int      `json:"status"`
}
type Page struct {
	DOM              string    `json:"dom"`
	DOMSHA256        string    `json:"domSHA256"`
	Index            int       `json:"index"`
	URL              string    `json:"url"`
	FinalURL         string    `json:"finalUrl"`
	FetchedAt        time.Time `json:"fetchedAt"`
	Title            string    `json:"title"`
	HTML             []byte    `json:"html"`
	HTMLSHA256       string    `json:"htmlSHA256"`
	Text             string    `json:"text"`
	TextSHA256       string    `json:"textSHA256"`
	TextDroppedBytes int       `json:"textDroppedBytes"`
	Screenshot       []byte    `json:"screenshot"`
	ScreenshotSHA256 string    `json:"screenshotSHA256"`
	Hops             []Hop     `json:"hops"`
	Renderer         Receipt   `json:"renderer"`
}
type Receipt struct {
	Kind                string `json:"kind"`
	ImageDigest         string `json:"imageDigest"`
	ContainerID         string `json:"containerId"`
	NetworkMode         string `json:"networkMode"`
	ReadOnlyRoot        bool   `json:"readOnlyRoot"`
	CapDropAll          bool   `json:"capDropAll"`
	User                string `json:"user"`
	JavascriptEnabled   bool   `json:"javascriptEnabled"`
	SubresourceRequests int    `json:"subresourceRequests"`
	ExitCode            int    `json:"exitCode"`
	TerminationProven   bool   `json:"terminationProven"`
}
type Report struct {
	SchemaVersion int            `json:"schemaVersion"`
	Profile       string         `json:"profile"`
	PolicyVersion string         `json:"policyVersion"`
	RequestHash   string         `json:"requestHash"`
	URLs          []string       `json:"urls"`
	Pages         []PageMetadata `json:"pages"`
	Limitations   []string       `json:"limitations"`
}
type PageMetadata struct {
	DOMSHA256        string    `json:"domSHA256"`
	Index            int       `json:"index"`
	URL              string    `json:"url"`
	FinalURL         string    `json:"finalUrl"`
	FetchedAt        time.Time `json:"fetchedAt"`
	Title            string    `json:"title"`
	HTMLSHA256       string    `json:"htmlSHA256"`
	TextSHA256       string    `json:"textSHA256"`
	ScreenshotSHA256 string    `json:"screenshotSHA256"`
	TextDroppedBytes int       `json:"textDroppedBytes"`
	Hops             []Hop     `json:"hops"`
	Renderer         Receipt   `json:"renderer"`
}
type Operation struct {
	SchemaVersion     int        `json:"schemaVersion"`
	OperationID       string     `json:"operationId"`
	RequestHash       string     `json:"requestHash"`
	ProfileDigest     string     `json:"profileDigest"`
	State             string     `json:"state"`
	ErrorCode         string     `json:"errorCode,omitempty"`
	Sealed            bool       `json:"sealed"`
	TerminationProven bool       `json:"terminationProven"`
	Pages             []Page     `json:"pages"`
	Report            []byte     `json:"report,omitempty"`
	ReportSHA256      string     `json:"reportSHA256,omitempty"`
	StartedAt         time.Time  `json:"startedAt"`
	FinishedAt        *time.Time `json:"finishedAt,omitempty"`
}

func (o Operation) Terminal() bool {
	return o.State == "succeeded" || o.State == "failed" || o.State == "cancelled" || o.State == "unknown"
}
func Slot(index int, kind string) string { return fmt.Sprintf("page-%d-%s", index, kind) }

type Client interface {
	Start(context.Context, Request) (Operation, error)
	Get(context.Context, string) (Operation, error)
	Cancel(context.Context, string) (Operation, error)
}
type Rendered struct {
	DOM                 string `json:"dom"`
	Title               string `json:"title"`
	Text                string `json:"text"`
	TextDroppedBytes    int    `json:"textDroppedBytes"`
	PNG                 []byte `json:"png"`
	JavascriptEnabled   bool   `json:"javascriptEnabled"`
	SubresourceRequests int    `json:"subresourceRequests"`
}
type Renderer interface {
	Render(context.Context, string, int, []byte) (Rendered, Receipt, error)
	Stop(context.Context, string) (bool, error)
	Digest() string
}
