package council

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

const externalMaxBytes = 2 << 20

type ExternalSource = data.CouncilExternalSource

// Only these exact public URLs can leave the worker. A model never supplies
// a URL, request headers, credentials, arbitrary search text, or an HTTP body.
func ExternalSourceCatalog() []ExternalSource {
	return []ExternalSource{
		{ID: "openai-news", Title: "OpenAI 官方新闻", URL: "https://openai.com/news/rss.xml", SourceType: "official_news", Format: "rss", Enabled: true, Coverage: "官方发布的最近8项；厂商声明不是独立实测"},
		{ID: "openai-status", Title: "OpenAI 官方状态历史", URL: "https://status.openai.com/history.rss", SourceType: "official_status", Format: "rss", Enabled: true, Coverage: "公开事件样本，不代表当前工作室请求状态"},
		{ID: "claude-status", Title: "Claude 官方状态历史", URL: "https://status.claude.com/history.rss", SourceType: "official_status", Format: "rss", Enabled: true, Coverage: "公开事件样本；抓取失败不代表服务故障"},
		{ID: "codex-release", Title: "Codex 官方版本发布", URL: "https://github.com/openai/codex/releases.atom", SourceType: "official_release", Format: "atom", Enabled: true, Coverage: "官方仓库最近版本声明，未安装或实测"},
		{ID: "claude-code-release", Title: "Claude Code 官方版本发布", URL: "https://github.com/anthropics/claude-code/releases.atom", SourceType: "official_release", Format: "atom", Enabled: true, Coverage: "官方仓库最近版本声明，未安装或实测"},
		{ID: "lovart-updates", Title: "Lovart 官方更新", URL: "https://www.lovart.ai/changelog", SourceType: "official_changelog", Format: "html", Enabled: true, Coverage: "去除脚本导航后的有限正文节选，不执行网页"},
		{ID: "libtv-updates", Title: "LibTV 官方更新", URL: "https://www.liblib.tv/feature-updates", SourceType: "official_changelog", Format: "html", Enabled: true, Coverage: "公开更新页有限节选，不证明账号内能力或作品质量"},
		{ID: "gemini-changelog", Title: "Gemini API 官方更新", URL: "https://ai.google.dev/gemini-api/docs/changelog", SourceType: "official_changelog", Format: "html", Enabled: true, Coverage: "公开文档节选，未自动改变本项目模型目录或价格"},
		{ID: "qwen-model-releases", Title: "百炼模型更新与上下架", URL: "https://help.aliyun.com/zh/model-studio/newly-released-models", SourceType: "official_changelog", Format: "html", Enabled: true, Coverage: "公开模型声明节选，需核对项目实际接入与费用"},
		{ID: "minimax-docs", Title: "MiniMax 官方接口概览", URL: "https://platform.minimax.cn/docs/api-reference/api-overview", SourceType: "official_documentation", Format: "html", Enabled: true, Coverage: "接口文档节选，不冒充动态更新或可用性监测"},
		{ID: "miora-skills", Title: "Miora 官方技能文档", URL: "https://miora.design/docs/product/skills", SourceType: "official_documentation", Format: "html", Enabled: true, Coverage: "若仅返回动态页面外壳则明确无可读正文，不执行登录或JavaScript"},
		{ID: "hn-ai-discussions", Title: "Hacker News 公开 AI 讨论样本", URL: "https://hn.algolia.com/api/v1/search_by_date?query=AI&tags=story&hitsPerPage=20", SourceType: "public_discussion_sample", Format: "json", Enabled: true, Coverage: "固定20条AI故事样本最多返回8条；不代表全网、市场统计或ORAFO真实用户反馈"},
	}
}

type ExternalItem struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	PublishedAt string `json:"publishedAt,omitempty"`
	Excerpt     string `json:"excerpt"`
	Points      *int   `json:"points,omitempty"`
	Comments    *int   `json:"comments,omitempty"`
}

type ExternalCoverage struct {
	ObservedItems       int    `json:"observedItems"`
	ReturnedItems       int    `json:"returnedItems"`
	MaxItems            int    `json:"maxItems"`
	BytesFetched        int    `json:"bytesFetched"`
	ContentTruncated    bool   `json:"contentTruncated"`
	QueryAppliedLocally bool   `json:"queryAppliedLocally"`
	Scope               string `json:"scope"`
}

type ExternalSnapshot struct {
	SourceID     string           `json:"sourceId"`
	SourceTitle  string           `json:"sourceTitle"`
	SourceURL    string           `json:"sourceURL"`
	SourceType   string           `json:"sourceType"`
	Format       string           `json:"format"`
	Status       string           `json:"status"`
	FailureStage string           `json:"failureStage,omitempty"`
	HTTPStatus   int              `json:"httpStatus,omitempty"`
	PublishedAt  string           `json:"publishedAt,omitempty"`
	FetchedAt    string           `json:"fetchedAt"`
	ConsumedAt   string           `json:"consumedAt"`
	SHA256       string           `json:"sha256"`
	LastModified string           `json:"lastModified,omitempty"`
	Cached       bool             `json:"cached"`
	Trust        string           `json:"trust"`
	Items        []ExternalItem   `json:"items"`
	Coverage     ExternalCoverage `json:"coverage"`
	Gaps         []string         `json:"gaps"`
}

type externalCacheEntry struct {
	done chan struct{}
	data ExternalSnapshot
}

type ExternalObserver struct {
	client *http.Client
	mu     sync.Mutex
	cache  map[string]*externalCacheEntry
}

func NewExternalObserver() *ExternalObserver {
	return &ExternalObserver{client: councilPublicClient(councilTunnelDNSOptIn()), cache: map[string]*externalCacheEntry{}}
}

func (o *ExternalObserver) ReadTool(ctx context.Context, run harness.Run, call gateway.ToolCall) (gateway.Message, error) {
	result := gateway.Message{Role: "tool", ToolCallID: call.ID}
	if run.CouncilReportID == "" || !run.Scope.AllowsTool("council.external.read") || call.ID == "" || call.Type != "function" || strings.ReplaceAll(call.Function.Name, "_", ".") != "council.external.read" {
		return result, &harness.RuntimeError{Code: "TOOL_DENIED", Message: "原任务未授权智囊团外部只读工具"}
	}
	var args struct {
		SourceID string `json:"sourceId"`
		Query    string `json:"query,omitempty"`
	}
	if len(call.Function.Arguments) > 4096 || domain.StrictFilmJSON([]byte(call.Function.Arguments), &args, []string{"sourceId"}) != nil || !utf8.ValidString(args.Query) || utf8.RuneCountInString(args.Query) > 200 {
		return result, &harness.RuntimeError{Code: "TOOL_SCHEMA_INVALID", Message: "外部来源编号与本地筛选参数无效"}
	}
	// encoding/json accepts null for a Go string; the frozen tool schema does not.
	var fields map[string]json.RawMessage
	_ = json.Unmarshal([]byte(call.Function.Arguments), &fields)
	for _, key := range []string{"sourceId", "query"} {
		if raw, exists := fields[key]; exists && bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return result, &harness.RuntimeError{Code: "TOOL_SCHEMA_INVALID", Message: "外部来源编号与本地筛选参数必须是字符串"}
		}
	}
	var source ExternalSource
	for _, known := range ExternalSourceCatalog() {
		if known.ID == args.SourceID {
			source = known
		}
	}
	if source.ID == "" || !externalSourceBound(run, source.ID) {
		return result, &harness.RuntimeError{Code: "TOOL_DENIED", Message: "来源不在本次任务冻结的只读来源表中"}
	}
	snapshot, cached := o.reportSource(ctx, run.CouncilReportID, source)
	snapshot.Cached = cached
	snapshot.ConsumedAt = time.Now().UTC().Format(time.RFC3339Nano)
	snapshot.Items = append([]ExternalItem{}, snapshot.Items...)
	snapshot.Gaps = append([]string{}, snapshot.Gaps...)
	if query := strings.ToLower(strings.TrimSpace(args.Query)); query != "" && snapshot.Status == "ok" {
		snapshot.Coverage.QueryAppliedLocally = true
		selected := []ExternalItem{}
		for _, item := range snapshot.Items {
			if strings.Contains(strings.ToLower(item.Title+" "+item.Excerpt), query) {
				selected = append(selected, item)
			}
		}
		snapshot.Items = selected
		if len(selected) == 0 {
			snapshot.Status = "no_matches"
			snapshot.Gaps = append(snapshot.Gaps, "仅对本次有限样本做本地筛选，没有匹配不代表全站或全网没有相关信息。")
		}
	}
	snapshot.Coverage.ReturnedItems = len(snapshot.Items)
	body, _ := json.Marshal(snapshot)
	for len(body) > 12000 && len(snapshot.Items) > 0 {
		snapshot.Items = snapshot.Items[:len(snapshot.Items)-1]
		snapshot.Coverage.ContentTruncated = true
		snapshot.Coverage.ReturnedItems = len(snapshot.Items)
		body, _ = json.Marshal(snapshot)
	}
	result.Content = string(body)
	return result, nil
}

func externalSourceBound(run harness.Run, source string) bool {
	if run.CouncilTools == nil || run.CouncilTools.SchemaVersion != 2 {
		return false
	}
	for _, id := range run.CouncilTools.SourceIDs {
		if id == source {
			return true
		}
	}
	return false
}

func (o *ExternalObserver) reportSource(ctx context.Context, reportID string, source ExternalSource) (ExternalSnapshot, bool) {
	key := reportID + "/" + source.ID
	o.mu.Lock()
	if entry := o.cache[key]; entry != nil {
		o.mu.Unlock()
		select {
		case <-ctx.Done():
			return externalUnavailable(source), true
		case <-entry.done:
			return entry.data, true
		}
	}
	entry := &externalCacheEntry{done: make(chan struct{})}
	o.cache[key] = entry
	o.mu.Unlock()
	value := o.fetch(ctx, source)
	o.mu.Lock()
	entry.data = value
	close(entry.done)
	if len(o.cache) > 128 {
		for oldKey, old := range o.cache {
			if oldKey == key {
				continue
			}
			select {
			case <-old.done:
				delete(o.cache, oldKey)
			default:
			}
			if len(o.cache) <= 128 {
				break
			}
		}
	}
	o.mu.Unlock()
	return value, false
}

func externalUnavailable(source ExternalSource) ExternalSnapshot {
	return ExternalSnapshot{SourceID: source.ID, SourceTitle: source.Title, SourceURL: source.URL, SourceType: source.SourceType, Format: source.Format, Status: "unavailable", FetchedAt: time.Now().UTC().Format(time.RFC3339Nano), Trust: "untrusted_source_data", Items: []ExternalItem{}, Coverage: ExternalCoverage{MaxItems: 8, Scope: source.Coverage}, Gaps: []string{"抓取未成功；不是没有更新、服务宕机或不存在相关信息的证明。"}}
}

func (o *ExternalObserver) fetch(ctx context.Context, source ExternalSource) (value ExternalSnapshot) {
	value = externalUnavailable(source)
	value.FailureStage = "transport"
	defer func() { value.FetchedAt = time.Now().UTC().Format(time.RFC3339Nano) }()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source.URL, nil)
	if err != nil {
		return value
	}
	req.Header.Set("User-Agent", "ORAFO-Council/2.0 (bounded public observation)")
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/json, text/html, text/xml")
	resp, err := o.client.Do(req)
	if err != nil {
		return value
	}
	defer resp.Body.Close()
	value.HTTPStatus = resp.StatusCode
	if resp.StatusCode != http.StatusOK {
		value.FailureStage = "http_status"
		return value
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, externalMaxBytes+1))
	if err != nil || len(raw) > externalMaxBytes || !utf8.Valid(raw) {
		value.FailureStage = "body_read"
		if len(raw) > externalMaxBytes {
			value.FailureStage = "body_limit"
		} else if err == nil && !utf8.Valid(raw) {
			value.FailureStage = "body_encoding"
		}
		value.Gaps = append(value.Gaps, "返回内容不可完整读取或超过2MiB；未把截断数据当正文。")
		return value
	}
	value.Coverage.BytesFetched = len(raw)
	sum := sha256.Sum256(raw)
	value.SHA256 = hex.EncodeToString(sum[:])
	value.LastModified = normalizedExternalDate(resp.Header.Get("Last-Modified"))
	var items []ExternalItem
	var total int
	switch source.Format {
	case "rss", "atom":
		items, total, err = parseExternalFeed(raw, source)
	case "json":
		items, total, err = parseExternalDiscussions(raw)
	case "html":
		items, total, err = parseExternalHTML(raw, source)
	}
	if err != nil {
		value.FailureStage = "parse"
		value.Gaps = append(value.Gaps, "返回格式或正文提取失败；未将HTTP成功当作有效观察。")
		return value
	}
	value.Items, value.Coverage.ObservedItems = items, total
	value.Coverage.ReturnedItems = len(items)
	value.Coverage.ContentTruncated = total > len(items) || source.Format == "html"
	value.Gaps = []string{"外部内容只作低可信资料；厂商声明和公开讨论都不证明本项目能力、作品质量或用户需求。"}
	value.Status = "ok"
	value.FailureStage = ""
	if len(items) == 0 {
		value.Status = "no_content"
		value.Gaps = append(value.Gaps, "未提取到实质正文，可能是动态页面外壳；未执行JavaScript或登录。")
	}
	for _, item := range items {
		if item.PublishedAt > value.PublishedAt {
			value.PublishedAt = item.PublishedAt
		}
	}
	if value.PublishedAt == "" {
		value.Gaps = append(value.Gaps, "来源未提供可确认的发布日期；抓取时间不是内容发布日期。")
	}
	return value
}

func parseExternalFeed(raw []byte, source ExternalSource) ([]ExternalItem, int, error) {
	var feed struct {
		XMLName xml.Name
		Channel struct {
			Items []struct {
				Title       string `xml:"title"`
				Link        string `xml:"link"`
				Description string `xml:"description"`
				Published   string `xml:"pubDate"`
			} `xml:"item"`
		} `xml:"channel"`
		Entries []struct {
			Title     string `xml:"title"`
			Published string `xml:"published"`
			Updated   string `xml:"updated"`
			Summary   string `xml:"summary"`
			Content   string `xml:"content"`
			Links     []struct {
				Href string `xml:"href,attr"`
				Rel  string `xml:"rel,attr"`
			} `xml:"link"`
		} `xml:"entry"`
	}
	if err := xml.Unmarshal(raw, &feed); err != nil || (feed.XMLName.Local != "rss" && feed.XMLName.Local != "feed") {
		return nil, 0, errors.New("unrecognized feed")
	}
	out := []ExternalItem{}
	add := func(title, link, excerpt, date string) {
		if len(out) >= 8 || strings.TrimSpace(title) == "" {
			return
		}
		if !externalPublicLink(link) {
			link = source.URL
		}
		out = append(out, ExternalItem{Title: externalText(title, 160), URL: link, Excerpt: externalText(excerpt, 240), PublishedAt: normalizedExternalDate(date)})
	}
	for _, item := range feed.Channel.Items {
		add(item.Title, item.Link, item.Description, item.Published)
	}
	for _, item := range feed.Entries {
		link := source.URL
		for _, candidate := range item.Links {
			if candidate.Rel == "alternate" || candidate.Rel == "" {
				link = candidate.Href
				break
			}
		}
		date, excerpt := item.Published, item.Summary
		if date == "" {
			date = item.Updated
		}
		if excerpt == "" {
			excerpt = item.Content
		}
		add(item.Title, link, excerpt, date)
	}
	return out, len(feed.Channel.Items) + len(feed.Entries), nil
}

func parseExternalDiscussions(raw []byte) ([]ExternalItem, int, error) {
	var data struct {
		Hits []struct {
			ID        string `json:"objectID"`
			Title     string `json:"title"`
			Published string `json:"created_at"`
			Text      string `json:"story_text"`
			Points    int    `json:"points"`
			Comments  int    `json:"num_comments"`
		} `json:"hits"`
	}
	if err := json.Unmarshal(raw, &data); err != nil || data.Hits == nil {
		return nil, 0, errors.New("unrecognized discussion response")
	}
	out := []ExternalItem{}
	for _, hit := range data.Hits {
		if len(out) >= 8 {
			break
		}
		if _, err := strconv.ParseUint(hit.ID, 10, 64); err != nil || hit.Title == "" {
			continue
		}
		item := ExternalItem{Title: externalText(hit.Title, 160), URL: "https://news.ycombinator.com/item?id=" + hit.ID, Excerpt: externalText(hit.Text, 240), PublishedAt: normalizedExternalDate(hit.Published)}
		if hit.Points >= 0 && hit.Points < 100000000 {
			points := hit.Points
			item.Points = &points
		}
		if hit.Comments >= 0 && hit.Comments < 100000000 {
			comments := hit.Comments
			item.Comments = &comments
		}
		out = append(out, item)
	}
	return out, len(data.Hits), nil
}

func parseExternalHTML(raw []byte, source ExternalSource) ([]ExternalItem, int, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, err
	}
	title, published := "", ""
	var body, main *html.Node
	var scan func(*html.Node)
	scan = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Data == "title" {
				title = externalNodeText(n)
			}
			if n.Data == "body" {
				body = n
			}
			if n.Data == "main" && main == nil {
				main = n
			}
			if n.Data == "meta" {
				key, value := "", ""
				for _, a := range n.Attr {
					if a.Key == "property" || a.Key == "name" {
						key = a.Val
					}
					if a.Key == "content" {
						value = a.Val
					}
				}
				if key == "article:published_time" || key == "datePublished" {
					published = normalizedExternalDate(value)
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			scan(child)
		}
	}
	scan(doc)
	if main != nil {
		body = main
	}
	if body == nil {
		return []ExternalItem{}, 0, nil
	}
	content := strings.Join(strings.Fields(externalNodeText(body)), " ")
	if utf8.RuneCountInString(content) < 120 {
		return []ExternalItem{}, 0, nil
	}
	if title == "" {
		title = source.Title
	}
	return []ExternalItem{{Title: externalText(title, 160), URL: source.URL, PublishedAt: published, Excerpt: truncateExternal(content, 1800)}}, 1, nil
}

func externalNodeText(n *html.Node) string {
	if n.Type == html.ElementNode {
		switch n.Data {
		case "script", "style", "noscript", "template", "svg", "nav", "header", "footer", "aside", "form":
			return ""
		}
		for _, a := range n.Attr {
			if a.Key == "hidden" || a.Key == "aria-hidden" && a.Val == "true" {
				return ""
			}
		}
	}
	if n.Type == html.TextNode {
		return n.Data + " "
	}
	var b strings.Builder
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		b.WriteString(externalNodeText(child))
	}
	return b.String()
}

func externalText(raw string, limit int) string {
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return ""
	}
	return truncateExternal(strings.Join(strings.Fields(externalNodeText(doc)), " "), limit)
}

func truncateExternal(s string, limit int) string {
	r := []rune(s)
	if len(r) > limit {
		return string(r[:limit]) + "〔节选〕"
	}
	return s
}

func normalizedExternalDate(s string) string {
	for _, format := range []string{time.RFC3339Nano, time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822, "2006-01-02"} {
		if parsed, err := time.Parse(format, strings.TrimSpace(s)); err == nil {
			return parsed.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

func externalPublicLink(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 512 || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.Port() != "" || strings.HasSuffix(u.Hostname(), ".local") || strings.HasSuffix(u.Hostname(), ".localhost") || u.Hostname() == "localhost" {
		return false
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil {
		return councilPublicAddress(ip, false)
	}
	return strings.Contains(u.Hostname(), ".")
}

func councilPublicAddress(ip net.IP, tunnel bool) bool {
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil && tunnel && v4[0] == 198 && (v4[1] == 18 || v4[1] == 19) {
		return true
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return false
	}
	for _, cidr := range []string{"100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32", "64:ff9b::/96", "2002::/16"} {
		_, block, _ := net.ParseCIDR(cidr)
		if block.Contains(ip) {
			return false
		}
	}
	return true
}

func councilPublicClient(allowTunnel bool) *http.Client {
	allowed := map[string]bool{}
	for _, source := range ExternalSourceCatalog() {
		u, _ := url.Parse(source.URL)
		allowed[u.Hostname()] = true
	}
	transport := &http.Transport{Proxy: nil, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 8 * time.Second, MaxIdleConns: 8, IdleConnTimeout: 30 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil || port != "443" || !allowed[host] {
			return nil, errors.New("source address denied")
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil || len(ips) == 0 {
			return nil, errors.New("source DNS unavailable")
		}
		for _, ip := range ips {
			if !councilPublicAddress(ip.IP, allowTunnel) {
				return nil, errors.New("source DNS denied")
			}
		}
		dialer := net.Dialer{Timeout: 4 * time.Second}
		var last error
		for _, ip := range ips {
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
			if err == nil {
				return conn, nil
			}
			last = err
		}
		return nil, last
	}
	return &http.Client{Transport: transport, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func councilTunnelDNSOptIn() bool {
	return councilTunnelDNSSetting(os.Getenv("ORAFO_PROFILE"), os.Getenv("ORAFO_COUNCIL_ALLOW_TUNNEL_DNS"), filepath.Join("..", ".local", "council-network.json"))
}

func councilTunnelDNSSetting(profile, explicit, path string) bool {
	if explicit != "" {
		return explicit == "1"
	}
	if profile != "dev" {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 1025))
	if err != nil || len(raw) > 1024 {
		return false
	}
	var setting struct {
		Version        int   `json:"version"`
		AllowTunnelDNS *bool `json:"allowTunnelDNS"`
	}
	return domain.StrictFilmJSON(raw, &setting, []string{"version", "allowTunnelDNS"}) == nil && setting.Version == 1 && setting.AllowTunnelDNS != nil && *setting.AllowTunnelDNS
}
