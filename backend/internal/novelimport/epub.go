package novelimport

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"hash/crc32"
	"io"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"orafo/internal/domain"
)

const (
	EPUBExtractorVersion = "epub-spine-text-v1"
	MaxEPUBSpine         = 128
	epubContainerNS      = "urn:oasis:names:tc:opendocument:xmlns:container"
	epubOPFNS            = "http://www.idpf.org/2007/opf"
	epubXHTMLNS          = "http://www.w3.org/1999/xhtml"
	epubOPSNS            = "http://www.idpf.org/2007/ops"
	epubDCNS             = "http://purl.org/dc/elements/1.1/"
	xmlNS                = "http://www.w3.org/XML/1998/namespace"
)

type EPUBSpineOrigin struct {
	Ordinal        int    `json:"ordinal"`
	IDRef          string `json:"idref"`
	Part           string `json:"part"`
	Linear         bool   `json:"linear"`
	Start          int    `json:"start"`
	End            int    `json:"end"`
	FirstParagraph int    `json:"firstParagraph"`
	LastParagraph  int    `json:"lastParagraph"`
}

// DOCX's original ten-field Origin remains unchanged. This independent closed
// profile adds the complete ordered spine and the explicitly excluded nav part.
type EPUBOrigin struct {
	SchemaVersion      int               `json:"schemaVersion"`
	Format             string            `json:"format"`
	OriginalName       string            `json:"originalName"`
	OriginalByteLength int               `json:"originalByteLength"`
	BinarySHA256       string            `json:"binarySHA256"`
	TextSHA256         string            `json:"textSHA256"`
	ExtractorVersion   string            `json:"extractorVersion"`
	Part               string            `json:"part"`
	Paragraphs         []Paragraph       `json:"paragraphs"`
	Spine              []EPUBSpineOrigin `json:"spine"`
	ExcludedNavigation []string          `json:"excludedNavigation"`
	OriginalStored     bool              `json:"originalStored"`
}
type EPUBPreview struct {
	Text   string     `json:"text"`
	Origin EPUBOrigin `json:"origin"`
}

func epubInvalid() error {
	return domain.E("invalid_argument", "EPUB 的 ZIP、索引、UTF-8 或 XML 结构无法核对；整本未导入，旧预览保持不变")
}
func epubUnsupported() error {
	return domain.E("invalid_argument", "仅支持无 CSS 依赖的 EPUB 3 纯正文；加密/DRM、脚本、媒体、表格、自动列表、隐藏或复杂结构请先转为纯文本，整本未导入")
}
func epubLimit() error {
	return domain.E("invalid_argument", "EPUB 超过文件、解压、spine、正文或结构上限；整本未导入，没有截断")
}
func ValidEPUBName(name string) bool {
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 200 || !strings.EqualFold(path.Ext(name), ".epub") || strings.ContainsAny(name, "/\\:\x00") {
		return false
	}
	for _, r := range name {
		if r < 32 || r == 127 {
			return false
		}
	}
	return true
}
func epubPart(name string) bool {
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 512 || path.Clean(name) != name || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\:%?#\x00") {
		return false
	}
	for _, r := range name {
		if r < 32 || r == 127 {
			return false
		}
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// URL.Parse decodes Path once. A remaining percent sign is rejected, never
// decoded again. No authority, absolute path, query or manifest fragment.
func epubHref(base, raw string, fragment bool) (string, error) {
	fold := strings.ToLower(raw)
	if strings.ContainsAny(raw, "\\\x00") || strings.Contains(fold, "%2f") || strings.Contains(fold, "%5c") || strings.Contains(fold, "%2e") || (!fragment && strings.ContainsAny(raw, "?#")) {
		return "", epubInvalid()
	}
	u, e := url.Parse(raw)
	if e != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || strings.HasPrefix(u.Path, "/") || strings.ContainsAny(u.Path, "\\:%?#\x00") {
		return "", epubInvalid()
	}
	result := base
	if u.Path != "" {
		result = path.Join(path.Dir(base), u.Path)
	}
	if !epubPart(result) {
		return "", epubInvalid()
	}
	return result, nil
}

func epubID(value string) bool {
	if value == "" || utf8.RuneCountInString(value) > 200 {
		return false
	}
	for index, point := range value {
		if index == 0 {
			if point != '_' && !unicode.IsLetter(point) {
				return false
			}
		} else if point != '_' && point != '.' && point != '-' && !unicode.IsLetter(point) && !unicode.IsNumber(point) && !unicode.IsMark(point) {
			return false
		}
	}
	return true
}

func epubPackageIDs(root *epubNode) error {
	seen := map[string]bool{}
	var visit func(*epubNode) error
	visit = func(node *epubNode) error {
		for _, attribute := range node.attrs {
			if attribute.Name.Space == "" && attribute.Name.Local == "id" {
				id := strings.ToLower(attribute.Value)
				if !epubID(attribute.Value) || seen[id] {
					return epubInvalid()
				}
				seen[id] = true
			}
		}
		for _, child := range node.nodes() {
			if err := visit(child); err != nil {
				return err
			}
		}
		return nil
	}
	return visit(root)
}

func epubZIP(ctx context.Context, raw []byte) (map[string][]byte, error) {
	if len(raw) > MaxFileBytes {
		return nil, epubLimit()
	}
	// OCF requires the first physical member, Store, no extra field or descriptor,
	// and exactly these ASCII bytes. Do not trust central-directory ordering alone.
	if len(raw) < 58 || binary.LittleEndian.Uint32(raw[:4]) != 0x04034b50 || binary.LittleEndian.Uint16(raw[6:8])&^uint16(0x800) != 0 || binary.LittleEndian.Uint16(raw[8:10]) != zip.Store || binary.LittleEndian.Uint32(raw[18:22]) != 20 || binary.LittleEndian.Uint32(raw[22:26]) != 20 || binary.LittleEndian.Uint16(raw[26:28]) != 8 || binary.LittleEndian.Uint16(raw[28:30]) != 0 || string(raw[30:38]) != "mimetype" || string(raw[38:58]) != "application/epub+zip" || binary.LittleEndian.Uint32(raw[14:18]) != crc32.ChecksumIEEE(raw[38:58]) {
		return nil, epubInvalid()
	}
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		return nil, epubInvalid()
	}
	if len(z.File) < 5 || len(z.File) > MaxEntries {
		return nil, epubLimit()
	}
	seen := map[string]bool{}
	parts := map[string][]byte{}
	var total uint64
	for _, f := range z.File {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		name := strings.TrimSuffix(f.Name, "/")
		fold := strings.ToLower(name)
		if !epubPart(name) || seen[fold] || f.Flags&1 != 0 || f.Method != zip.Store && f.Method != zip.Deflate || f.Mode()&os.ModeSymlink != 0 || !f.FileInfo().IsDir() && !f.Mode().IsRegular() {
			return nil, epubInvalid()
		}
		seen[fold] = true
		if f.UncompressedSize64 > MaxXMLBytes || total > MaxTotalExpandedBytes-f.UncompressedSize64 {
			return nil, epubLimit()
		}
		total += f.UncompressedSize64
		if f.FileInfo().IsDir() {
			if f.UncompressedSize64 != 0 {
				return nil, epubInvalid()
			}
			continue
		}
		if strings.HasPrefix(fold, "meta-inf/") && name != "META-INF/container.xml" {
			return nil, epubUnsupported()
		}
		r, e := f.Open()
		if e != nil {
			return nil, epubInvalid()
		}
		b, readErr := io.ReadAll(io.LimitReader(contextReader{ctx, r}, MaxXMLBytes+1))
		closeErr := r.Close()
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		if len(b) > MaxXMLBytes {
			return nil, epubLimit()
		}
		if readErr != nil || closeErr != nil || uint64(len(b)) != f.UncompressedSize64 {
			return nil, epubInvalid()
		}
		parts[name] = b
	}
	if string(parts["mimetype"]) != "application/epub+zip" || len(parts["META-INF/container.xml"]) > 1<<20 {
		return nil, epubInvalid()
	}
	return parts, nil
}

type epubChild struct {
	node *epubNode
	text string
}
type epubNode struct {
	name     xml.Name
	attrs    []xml.Attr
	children []epubChild
}

func (n *epubNode) attr(name string) string {
	for _, a := range n.attrs {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
func (n *epubNode) nsAttr(space, name string) string {
	for _, a := range n.attrs {
		if a.Name.Space == space && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
func (n *epubNode) nodes() []*epubNode {
	var out []*epubNode
	for _, c := range n.children {
		if c.node != nil {
			out = append(out, c.node)
		}
	}
	return out
}
func (n *epubNode) textOnly() (string, error) {
	var b strings.Builder
	for _, c := range n.children {
		if c.node != nil {
			return "", epubUnsupported()
		}
		b.WriteString(c.text)
	}
	return b.String(), nil
}
func (n *epubNode) structural() error {
	for _, c := range n.children {
		if c.node == nil && strings.TrimSpace(c.text) != "" {
			return epubInvalid()
		}
	}
	return nil
}
func epubAttrs(n *epubNode, names string) error {
	allowed := strings.Fields(names)
	for _, a := range n.attrs {
		if a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns" {
			continue
		}
		key := a.Name.Local
		if a.Name.Space == xmlNS {
			key = "xml:" + key
		} else if a.Name.Space == epubOPSNS {
			key = "epub:" + key
		} else if a.Name.Space != "" {
			return epubUnsupported()
		}
		found := false
		for _, name := range allowed {
			if key == name {
				found = true
				break
			}
		}
		if !found {
			return epubUnsupported()
		}
	}
	return nil
}
func epubXML(ctx context.Context, raw []byte, budget *int) (*epubNode, error) {
	if len(raw) == 0 || !utf8.Valid(raw) {
		return nil, epubInvalid()
	}
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	d := xml.NewDecoder(bytes.NewReader(raw))
	d.Strict = true
	var root *epubNode
	var stack []*epubNode
	declaration := false
	for {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		t, e := d.Token()
		if errors.Is(e, io.EOF) {
			break
		}
		if e != nil {
			return nil, epubInvalid()
		}
		*budget++
		if *budget > MaxTokens {
			return nil, epubLimit()
		}
		switch t := t.(type) {
		case xml.StartElement:
			if len(stack) >= MaxDepth {
				return nil, epubLimit()
			}
			n := &epubNode{name: t.Name, attrs: t.Attr}
			seen := map[xml.Name]bool{}
			for _, a := range t.Attr {
				if seen[a.Name] {
					return nil, epubInvalid()
				}
				seen[a.Name] = true
			}
			if len(stack) == 0 {
				if root != nil {
					return nil, epubInvalid()
				}
				root = n
			} else {
				p := stack[len(stack)-1]
				p.children = append(p.children, epubChild{node: n})
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, epubInvalid()
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) == 0 {
				if strings.TrimSpace(string(t)) != "" {
					return nil, epubInvalid()
				}
			} else {
				p := stack[len(stack)-1]
				p.children = append(p.children, epubChild{text: string(t)})
			}
		case xml.Directive:
			return nil, epubUnsupported()
		case xml.ProcInst:
			if t.Target != "xml" || declaration || root != nil {
				return nil, epubUnsupported()
			}
			declaration = true
		}
	}
	if root == nil || len(stack) != 0 {
		return nil, epubInvalid()
	}
	return root, nil
}

type epubItem struct {
	id, part string
	nav      bool
}
type epubSpine struct {
	item   epubItem
	linear bool
}

func epubPackage(ctx context.Context, parts map[string][]byte, budget *int) (string, []epubSpine, string, error) {
	c, e := epubXML(ctx, parts["META-INF/container.xml"], budget)
	if e != nil {
		return "", nil, "", e
	}
	if c.name != (xml.Name{Space: epubContainerNS, Local: "container"}) || c.attr("version") != "1.0" || epubAttrs(c, "version") != nil || c.structural() != nil || len(c.nodes()) != 1 {
		return "", nil, "", epubInvalid()
	}
	files := c.nodes()[0]
	if files.name != (xml.Name{Space: epubContainerNS, Local: "rootfiles"}) || files.structural() != nil || epubAttrs(files, "") != nil || len(files.nodes()) != 1 {
		return "", nil, "", epubUnsupported()
	}
	f := files.nodes()[0]
	part := f.attr("full-path")
	if f.name != (xml.Name{Space: epubContainerNS, Local: "rootfile"}) || f.attr("media-type") != "application/oebps-package+xml" || epubAttrs(f, "full-path media-type") != nil || !epubPart(part) || len(f.nodes()) != 0 || f.structural() != nil {
		return "", nil, "", epubInvalid()
	}
	if len(parts[part]) > 1<<20 {
		return "", nil, "", epubLimit()
	}
	p, e := epubXML(ctx, parts[part], budget)
	if e != nil {
		return "", nil, "", e
	}
	if p.name != (xml.Name{Space: epubOPFNS, Local: "package"}) || p.attr("version") != "3.0" || p.attr("unique-identifier") == "" || epubAttrs(p, "version unique-identifier id prefix xml:lang dir") != nil || p.structural() != nil || len(p.nodes()) != 3 {
		return "", nil, "", epubUnsupported()
	}
	sections := p.nodes()
	if !epubID(p.attr("unique-identifier")) {
		return "", nil, "", epubInvalid()
	}
	if e = epubPackageIDs(p); e != nil {
		return "", nil, "", e
	}
	for i, name := range []string{"metadata", "manifest", "spine"} {
		if sections[i].name != (xml.Name{Space: epubOPFNS, Local: name}) || sections[i].structural() != nil {
			return "", nil, "", epubInvalid()
		}
	}
	if e = epubMetadata(sections[0], p.attr("unique-identifier")); e != nil {
		return "", nil, "", e
	}
	if epubAttrs(sections[1], "id") != nil || epubAttrs(sections[2], "id page-progression-direction") != nil {
		return "", nil, "", epubUnsupported()
	}
	if direction := sections[2].attr("page-progression-direction"); direction != "" && direction != "ltr" && direction != "rtl" && direction != "default" {
		return "", nil, "", epubInvalid()
	}
	items := map[string]epubItem{}
	seenIDs := map[string]bool{}
	seenParts := map[string]bool{strings.ToLower(part): true, "mimetype": true, "meta-inf/container.xml": true}
	nav := ""
	for _, n := range sections[1].nodes() {
		if n.name != (xml.Name{Space: epubOPFNS, Local: "item"}) || epubAttrs(n, "id href media-type properties") != nil || len(n.nodes()) != 0 || n.structural() != nil {
			return "", nil, "", epubUnsupported()
		}
		id := n.attr("id")
		itemPart, e := epubHref(part, n.attr("href"), false)
		fold := strings.ToLower(itemPart)
		if e != nil || !epubID(id) || seenIDs[strings.ToLower(id)] || seenParts[fold] || len(parts[itemPart]) == 0 {
			return "", nil, "", epubInvalid()
		}
		seenIDs[strings.ToLower(id)] = true
		seenParts[fold] = true
		if n.attr("media-type") != "application/xhtml+xml" {
			return "", nil, "", epubUnsupported()
		}
		props := n.attr("properties")
		if props != "" && props != "nav" {
			return "", nil, "", epubUnsupported()
		}
		isNav := props == "nav"
		if isNav {
			if nav != "" {
				return "", nil, "", epubUnsupported()
			}
			nav = itemPart
		}
		items[id] = epubItem{id, itemPart, isNav}
	}
	if nav == "" {
		return "", nil, "", epubInvalid()
	}
	var spine []epubSpine
	used := map[string]bool{}
	linear := false
	for _, n := range sections[2].nodes() {
		if n.name != (xml.Name{Space: epubOPFNS, Local: "itemref"}) || epubAttrs(n, "idref linear id") != nil || len(n.nodes()) != 0 || n.structural() != nil {
			return "", nil, "", epubUnsupported()
		}
		item, ok := items[n.attr("idref")]
		if !ok || used[item.id] || item.nav {
			return "", nil, "", epubUnsupported()
		}
		used[item.id] = true
		l := n.attr("linear")
		if l != "" && l != "yes" && l != "no" {
			return "", nil, "", epubInvalid()
		}
		linear = linear || l != "no"
		spine = append(spine, epubSpine{item, l != "no"})
	}
	if len(spine) == 0 || len(spine) > MaxEPUBSpine || !linear {
		return "", nil, "", epubLimit()
	}
	for _, item := range items {
		if !item.nav && !used[item.id] {
			return "", nil, "", epubUnsupported()
		}
	}
	for name := range parts {
		if !seenParts[strings.ToLower(name)] {
			return "", nil, "", epubUnsupported()
		}
	}
	return part, spine, nav, nil
}
func epubMetadata(n *epubNode, identifier string) error {
	if epubAttrs(n, "id") != nil {
		return epubUnsupported()
	}
	id, title, language, modified := false, false, false, false
	for _, c := range n.nodes() {
		text, e := c.textOnly()
		if e != nil {
			return e
		}
		text = strings.TrimSpace(text)
		if c.name.Space == epubDCNS {
			if epubAttrs(c, "id xml:lang dir") != nil {
				return epubUnsupported()
			}
			switch c.name.Local {
			case "identifier":
				if c.attr("id") == identifier && text != "" {
					if id {
						return epubInvalid()
					}
					id = true
				}
			case "title":
				title = title || text != ""
			case "language":
				language = language || text != ""
			case "creator", "contributor", "publisher", "description", "subject", "date", "type", "format", "source", "relation", "coverage", "rights":
			default:
				return epubUnsupported()
			}
		} else if c.name == (xml.Name{Space: epubOPFNS, Local: "meta"}) {
			if epubAttrs(c, "id property refines scheme xml:lang dir") != nil {
				return epubUnsupported()
			}
			property := c.attr("property")
			if property == "" {
				return epubUnsupported()
			}
			if property == "dcterms:modified" {
				if _, e := time.Parse(time.RFC3339, text); e != nil || modified {
					return epubInvalid()
				}
				modified = true
			}
			if strings.HasPrefix(property, "rendition:") && (property != "rendition:layout" || text != "reflowable") {
				return epubUnsupported()
			}
		} else {
			return epubUnsupported()
		}
	}
	if !id || !title || !language || !modified {
		return epubInvalid()
	}
	return nil
}

func epubHTML(root *epubNode) (*epubNode, error) {
	if root.name != (xml.Name{Space: epubXHTMLNS, Local: "html"}) || epubAttrs(root, "id lang xml:lang dir") != nil || root.structural() != nil || len(root.nodes()) != 2 {
		return nil, epubUnsupported()
	}
	head, body := root.nodes()[0], root.nodes()[1]
	if head.name != (xml.Name{Space: epubXHTMLNS, Local: "head"}) || body.name != (xml.Name{Space: epubXHTMLNS, Local: "body"}) || head.structural() != nil || epubAttrs(head, "id") != nil {
		return nil, epubUnsupported()
	}
	titles := 0
	for _, c := range head.nodes() {
		if c.name == (xml.Name{Space: epubXHTMLNS, Local: "title"}) {
			if _, e := c.textOnly(); e != nil || epubAttrs(c, "id lang xml:lang dir") != nil {
				return nil, epubUnsupported()
			}
			titles++
		} else if c.name == (xml.Name{Space: epubXHTMLNS, Local: "meta"}) {
			if epubAttrs(c, "charset name content") != nil || len(c.nodes()) != 0 || c.structural() != nil {
				return nil, epubUnsupported()
			}
			if c.attr("charset") != "" && !strings.EqualFold(c.attr("charset"), "utf-8") {
				return nil, epubUnsupported()
			}
		} else {
			return nil, epubUnsupported()
		}
	}
	if titles != 1 {
		return nil, epubInvalid()
	}
	return body, nil
}
func epubBodyAttrs(n *epubNode, base string, parts map[string][]byte) error {
	allowed := "id class title lang xml:lang dir xml:space epub:type"
	if n.name.Local == "a" {
		allowed += " href"
	}
	if e := epubAttrs(n, allowed); e != nil {
		return e
	}
	if space := n.nsAttr(xmlNS, "space"); space != "" && space != "preserve" && space != "default" {
		return epubUnsupported()
	}
	if n.name.Local == "a" && n.attr("href") != "" {
		p, e := epubHref(base, n.attr("href"), true)
		if e != nil || len(parts[p]) == 0 {
			return epubUnsupported()
		}
	}
	return nil
}
func epubParagraphs(body *epubNode, base string, parts map[string][]byte) ([]string, error) {
	var paragraphs []string
	ids := map[string]bool{}
	check := func(n *epubNode) error {
		if n.name.Space != epubXHTMLNS {
			return epubUnsupported()
		}
		if e := epubBodyAttrs(n, base, parts); e != nil {
			return e
		}
		if id := n.attr("id"); id != "" {
			if ids[id] {
				return epubInvalid()
			}
			ids[id] = true
		}
		return nil
	}
	var inline func(*epubNode, *strings.Builder) error
	inline = func(n *epubNode, b *strings.Builder) error {
		if e := check(n); e != nil {
			return e
		}
		switch n.name.Local {
		case "br":
			if len(n.children) != 0 {
				return epubUnsupported()
			}
			b.WriteByte('\n')
			return nil
		case "span", "em", "strong", "b", "i", "u", "s", "sub", "sup", "small", "mark", "code", "abbr", "cite", "dfn", "time", "a":
		default:
			return epubUnsupported()
		}
		for _, c := range n.children {
			if c.node != nil {
				if e := inline(c.node, b); e != nil {
					return e
				}
			} else {
				b.WriteString(c.text)
			}
		}
		return nil
	}
	var blocks func(*epubNode) error
	blocks = func(n *epubNode) error {
		if e := check(n); e != nil {
			return e
		}
		switch n.name.Local {
		case "p", "pre", "h1", "h2", "h3", "h4", "h5", "h6":
			var b strings.Builder
			for _, c := range n.children {
				if c.node != nil {
					if e := inline(c.node, &b); e != nil {
						return e
					}
				} else {
					b.WriteString(c.text)
				}
			}
			paragraphs = append(paragraphs, b.String())
			if len(paragraphs) > MaxParagraphs {
				return epubLimit()
			}
		case "body", "main", "section", "article", "div", "aside", "header", "footer", "blockquote":
			for _, c := range n.children {
				if c.node != nil {
					if e := blocks(c.node); e != nil {
						return e
					}
				} else if strings.TrimSpace(c.text) != "" {
					return epubUnsupported()
				}
			}
		default:
			return epubUnsupported()
		}
		return nil
	}
	if e := blocks(body); e != nil {
		return nil, e
	}
	if len(paragraphs) == 0 {
		return nil, epubUnsupported()
	}
	return paragraphs, nil
}
func epubNavigation(body *epubNode, base string, parts map[string][]byte, spine []epubSpine) error {
	if body.structural() != nil || epubBodyAttrs(body, base, parts) != nil {
		return epubUnsupported()
	}
	toc := 0
	allowedParts := map[string]bool{}
	for _, s := range spine {
		allowedParts[s.item.part] = true
	}
	var visit func(*epubNode) error
	visit = func(n *epubNode) error {
		if n.name.Space != epubXHTMLNS || epubBodyAttrs(n, base, parts) != nil {
			return epubUnsupported()
		}
		switch n.name.Local {
		case "nav", "ol", "ul", "li", "a", "span", "h1", "h2", "h3", "h4", "h5", "h6":
		default:
			return epubUnsupported()
		}
		if n.name.Local == "a" {
			p, e := epubHref(base, n.attr("href"), true)
			if n.attr("href") == "" || e != nil || !allowedParts[p] {
				return epubUnsupported()
			}
		}
		for _, c := range n.nodes() {
			if e := visit(c); e != nil {
				return e
			}
		}
		return nil
	}
	for _, n := range body.nodes() {
		if n.name.Local != "nav" {
			return epubUnsupported()
		}
		kind := n.nsAttr(epubOPSNS, "type")
		if kind == "toc" {
			toc++
		} else if kind != "page-list" && kind != "landmarks" {
			return epubUnsupported()
		}
		if e := visit(n); e != nil {
			return e
		}
	}
	if toc != 1 {
		return epubInvalid()
	}
	return nil
}

func ParseEPUB(ctx context.Context, raw []byte, name string) (EPUBPreview, error) {
	var out EPUBPreview
	if e := ctx.Err(); e != nil {
		return out, e
	}
	if !ValidEPUBName(name) {
		return out, epubUnsupported()
	}
	parts, e := epubZIP(ctx, raw)
	if e != nil {
		return out, e
	}
	budget := 0
	part, spine, nav, e := epubPackage(ctx, parts, &budget)
	if e != nil {
		return out, e
	}
	if len(parts[nav]) > 1<<20 {
		return out, epubLimit()
	}
	navRoot, e := epubXML(ctx, parts[nav], &budget)
	if e != nil {
		return out, e
	}
	navBody, e := epubHTML(navRoot)
	if e != nil {
		return out, e
	}
	if e = epubNavigation(navBody, nav, parts, spine); e != nil {
		return out, e
	}
	origin := EPUBOrigin{SchemaVersion: 1, Format: "epub_spine_text", OriginalName: name, OriginalByteLength: len(raw), BinarySHA256: digest(raw), ExtractorVersion: EPUBExtractorVersion, Part: part, ExcludedNavigation: []string{nav}}
	var text strings.Builder
	scalar := 0
	for _, s := range spine {
		if e = ctx.Err(); e != nil {
			return EPUBPreview{}, e
		}
		root, e := epubXML(ctx, parts[s.item.part], &budget)
		if e != nil {
			return EPUBPreview{}, e
		}
		body, e := epubHTML(root)
		if e != nil {
			return EPUBPreview{}, e
		}
		paragraphs, e := epubParagraphs(body, s.item.part, parts)
		if e != nil {
			return EPUBPreview{}, e
		}
		first := len(origin.Paragraphs) + 1
		start := scalar
		if first > 1 {
			start += 2
		}
		for _, p := range paragraphs {
			if len(origin.Paragraphs) > 0 {
				text.WriteString("\n\n")
				scalar += 2
			}
			begin := scalar
			text.WriteString(p)
			scalar += utf8.RuneCountInString(p)
			if len(origin.Paragraphs) >= MaxParagraphs || scalar > MaxScalars || text.Len() > MaxTextBytes {
				return EPUBPreview{}, epubLimit()
			}
			origin.Paragraphs = append(origin.Paragraphs, Paragraph{len(origin.Paragraphs) + 1, begin, scalar})
		}
		origin.Spine = append(origin.Spine, EPUBSpineOrigin{len(origin.Spine) + 1, s.item.id, s.item.part, s.linear, start, scalar, first, len(origin.Paragraphs)})
	}
	if strings.TrimSpace(text.String()) == "" {
		return out, epubUnsupported()
	}
	if e = ctx.Err(); e != nil {
		return out, e
	}
	origin.TextSHA256 = digest([]byte(text.String()))
	return EPUBPreview{text.String(), origin}, nil
}
