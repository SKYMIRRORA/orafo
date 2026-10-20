// Package knowledge discovers public trend leads. It neither calls a model nor
// declares that a ranked topic is a meme suitable for a screenplay.
package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"orafo/internal/data"
	"orafo/internal/domain"
)

const maxFeedBytes = 2 << 20

type Feed struct{ ID, Title, URL string }

var publicFeeds = []Feed{
	{ID: "douyin-hot", Title: "抖音公开热榜", URL: "https://www.iesdouyin.com/web/api/v2/hotsearch/billboard/word/"},
	{ID: "bilibili-rank", Title: "哔哩哔哩全站排行榜", URL: "https://api.bilibili.com/x/web-interface/ranking/v2?rid=0&type=all"},
}

type Service struct {
	Store  *data.Store
	client *http.Client
}

type feedSnapshot struct {
	Items           []data.KnowledgeMemeInput
	SourceUpdatedAt string
	Freshness       string
}

var errStaleFeed = errors.New("source board timestamp is stale or invalid")

func New(store *data.Store) *Service { return &Service{Store: store, client: publicClient()} }

func publicAddress(ip net.IP) bool {
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return false
	}
	// Carrier NAT, documentation/reserved networks and IPv4-mapped private
	// addresses must not become an alternative route to local services.
	for _, cidr := range []string{"100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32"} {
		_, block, _ := net.ParseCIDR(cidr)
		if block.Contains(ip) {
			return false
		}
	}
	return true
}

func allowedSourceAddress(ip net.IP, allowTunnel bool) bool {
	if publicAddress(ip) {
		return true
	}
	// Some explicitly configured local TUN clients synthesize only this RFC
	// 2544 range. This exception is opt-in and used only after the immutable
	// HTTPS hostname allowlist; certificate verification remains mandatory.
	v4 := ip.To4()
	return allowTunnel && v4 != nil && v4[0] == 198 && (v4[1] == 18 || v4[1] == 19)
}

func publicClient() *http.Client {
	allowTunnel := tunnelDNSOptIn()
	transport := &http.Transport{Proxy: nil, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 6 * time.Second, MaxIdleConns: 4, IdleConnTimeout: 30 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(address)
		if e != nil {
			return nil, e
		}
		if host != "www.iesdouyin.com" && host != "api.bilibili.com" {
			return nil, errors.New("source host is not allowed")
		}
		ips, e := net.DefaultResolver.LookupIPAddr(ctx, host)
		if e != nil {
			return nil, e
		}
		if len(ips) == 0 {
			return nil, errors.New("source DNS is empty")
		}
		for _, ip := range ips {
			if !allowedSourceAddress(ip.IP, allowTunnel) {
				return nil, errors.New("source DNS is not public")
			}
		}
		var last error
		dialer := net.Dialer{Timeout: 4 * time.Second}
		for _, ip := range ips {
			conn, e := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
			if e == nil {
				return conn, nil
			}
			last = e
		}
		return nil, last
	}
	return &http.Client{Transport: transport, Timeout: 8 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
}

func FeedStatuses() []data.MemeFeedStatus {
	out := make([]data.MemeFeedStatus, 0, len(publicFeeds))
	for _, feed := range publicFeeds {
		out = append(out, data.MemeFeedStatus{ID: feed.ID, Title: feed.Title, URL: feed.URL, Enabled: true, IntervalMinutes: data.KnowledgeRefreshMinutes, Freshness: "unavailable"})
	}
	return out
}

func (s *Service) List(ctx context.Context, p data.Principal, q, status, mechanism string) (data.KnowledgeMemes, error) {
	out, e := s.Store.KnowledgeMemes(ctx, p, q, status, mechanism)
	if e != nil {
		return out, e
	}
	if len(out.Sources) == 0 {
		out.Sources = FeedStatuses()
	}
	now := time.Now().UTC()
	for i := range out.Sources {
		feed := &out.Sources[i]
		if feed.Freshness == "current" {
			updated, e := time.Parse(time.RFC3339Nano, feed.SourceUpdatedAt)
			if e != nil || now.Sub(updated) > 24*time.Hour || updated.After(now.Add(5*time.Minute)) {
				feed.Freshness = "stale"
			}
		}
		if feed.Freshness == "observed_only" {
			checked, e := time.Parse(time.RFC3339Nano, feed.LastSuccessAt)
			if e != nil || now.Sub(checked) > 24*time.Hour {
				feed.Freshness = "stale"
			}
		}
	}
	return out, nil
}

func (s *Service) Refresh(ctx context.Context, p data.Principal) (data.KnowledgeMemes, error) {
	previous, e := s.List(ctx, p, "", "", "")
	if e != nil {
		return previous, e
	}
	lease, claimed, e := s.Store.BeginMemeRefresh(ctx, p)
	if e != nil {
		return previous, e
	}
	if !claimed {
		return s.List(ctx, p, "", "", "")
	}
	// The durable claim survives a browser disconnect. Fetches and publication
	// have a strict server deadline; reload never resends a model/provider call.
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 22*time.Second)
	defer cancel()
	statuses := FeedStatuses()
	candidates := []data.KnowledgeMemeInput{}
	for i, feed := range publicFeeds {
		for _, old := range previous.Sources {
			if old.ID == feed.ID {
				statuses[i].LastSuccessAt = old.LastSuccessAt
				statuses[i].SourceUpdatedAt = old.SourceUpdatedAt
			}
		}
		now := time.Now().UTC()
		statuses[i].LastAttemptAt = now.Format(time.RFC3339Nano)
		snapshot, e := s.fetch(work, feed, now)
		if e != nil {
			slog.Warn("knowledge public source unavailable", "source", feed.ID, "error", e)
			statuses[i].LastError = "公开来源暂时无法读取，请稍后检查或手动导入来源"
			if errors.Is(e, errStaleFeed) {
				statuses[i].Freshness = "stale"
				statuses[i].LastError = "来源榜单更新时间缺失或超过24小时，未将缓存内容当作新热榜"
			}
			continue
		}
		statuses[i].SourceUpdatedAt = snapshot.SourceUpdatedAt
		statuses[i].Freshness = snapshot.Freshness
		statuses[i].LastSuccessAt = time.Now().UTC().Format(time.RFC3339Nano)
		statuses[i].ItemCount = len(snapshot.Items)
		candidates = append(candidates, snapshot.Items...)
	}
	if e = s.Store.FinishMemeRefresh(work, p, lease, candidates, statuses); e != nil {
		return previous, e
	}
	return s.List(ctx, p, "", "", "")
}

func (s *Service) fetch(ctx context.Context, feed Feed, now time.Time) (feedSnapshot, error) {
	allowed := false
	for _, known := range publicFeeds {
		if known == feed {
			allowed = true
		}
	}
	if !allowed {
		return feedSnapshot{}, errors.New("source is not allowed")
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, feed.URL, nil)
	if e != nil {
		return feedSnapshot{}, e
	}
	req.Header.Set("User-Agent", "orafo-knowledge/1.0 (public-trend-discovery)")
	req.Header.Set("Accept", "application/json")
	resp, e := s.client.Do(req)
	if e != nil {
		return feedSnapshot{}, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return feedSnapshot{}, errors.New("source returned a non-success status")
	}
	raw, e := io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes+1))
	if e != nil || len(raw) > maxFeedBytes {
		return feedSnapshot{}, errors.New("source response exceeds the byte limit")
	}
	return parseFeed(feed, raw, now)
}

var biliID = regexp.MustCompile(`^BV[A-Za-z0-9]{10}$`)

func parseFeed(feed Feed, raw []byte, now time.Time) (feedSnapshot, error) {
	out := []data.KnowledgeMemeInput{}
	result := feedSnapshot{Freshness: "observed_only"}
	if !utf8.Valid(raw) {
		return result, errors.New("source response is not valid UTF-8")
	}
	add := func(title, link, published string) {
		title = strings.TrimSpace(title)
		if title == "" || len([]rune(title)) > 120 || len(out) >= 20 {
			return
		}
		item := data.KnowledgeMemeInput{ID: domain.ID(), Title: title, Summary: feed.Title + "中的公开榜单线索。尚未核验是否属于热梗，也未判断剧情适配性。", ObservedAt: now.Format(time.RFC3339Nano), ExpiresAt: now.Add(24 * time.Hour).Format(time.RFC3339Nano), Tags: []string{"热榜线索"}, Mechanism: "", Characters: []string{}, Uses: []string{}, Pitfalls: []string{}, Sources: []data.MemeSource{{Title: feed.Title, URL: link, PublishedAt: published, CheckedAt: now.Format(time.RFC3339Nano)}}}
		if data.ValidateKnowledgeMeme(item, now, false) == nil {
			out = append(out, item)
		}
	}
	switch feed.ID {
	case "douyin-hot":
		var body struct {
			StatusCode int    `json:"status_code"`
			ActiveTime string `json:"active_time"`
			WordList   []struct {
				Word string `json:"word"`
			} `json:"word_list"`
		}
		if e := json.Unmarshal(raw, &body); e != nil || body.StatusCode != 0 || len(body.WordList) == 0 {
			return result, errors.New("source schema is unavailable")
		}
		zone := time.FixedZone("Asia/Shanghai", 8*60*60)
		updated, e := time.ParseInLocation("2006-01-02 15:04:05", body.ActiveTime, zone)
		if e != nil || updated.After(now.Add(5*time.Minute)) || now.Sub(updated) > 24*time.Hour {
			return result, errStaleFeed
		}
		result.SourceUpdatedAt = updated.UTC().Format(time.RFC3339Nano)
		result.Freshness = "current"
		// active_time is the whole board's update time, never an item's first
		// publication date. Missing publication evidence remains absent.
		for _, word := range body.WordList {
			add(word.Word, "https://www.douyin.com/search/"+url.PathEscape(word.Word), "")
		}
	case "bilibili-rank":
		var body struct {
			Code int `json:"code"`
			Data struct {
				List []struct {
					BVID      string `json:"bvid"`
					Title     string `json:"title"`
					Published int64  `json:"pubdate"`
				} `json:"list"`
			} `json:"data"`
		}
		if e := json.Unmarshal(raw, &body); e != nil || body.Code != 0 || len(body.Data.List) == 0 {
			return result, errors.New("source schema is unavailable")
		}
		for _, entry := range body.Data.List {
			if !biliID.MatchString(entry.BVID) {
				continue
			}
			published := ""
			if entry.Published > 0 {
				t := time.Unix(entry.Published, 0).UTC()
				if !t.After(now.Add(5 * time.Minute)) {
					published = t.Format(time.RFC3339Nano)
				}
			}
			add(entry.Title, "https://www.bilibili.com/video/"+entry.BVID, published)
		}
	default:
		return result, errors.New("source is not supported")
	}
	if len(out) == 0 {
		return result, errors.New("source contains no valid entries")
	}
	result.Items = out
	return result, nil
}

// Run checks only workspaces whose users explicitly enabled collection. The
// PostgreSQL lease coordinates replicas; no browser tab or paid model is needed.
func (s *Service) Run(ctx context.Context) {
	check := func() {
		work, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		principals, e := s.Store.DueMemeWorkspaces(work)
		if e != nil {
			return
		}
		for _, p := range principals {
			if work.Err() != nil {
				return
			}
			_, _ = s.Refresh(work, p)
		}
	}
	check()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			check()
		}
	}
}
