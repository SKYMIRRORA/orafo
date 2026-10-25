// Package novelimport extracts bounded, deterministic plain main-story text.
// It never renders Office files, follows relationships, or writes originals.
package novelimport

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path"
	"strings"
	"unicode/utf8"

	"orafo/internal/domain"
)

const (
	MaxFileBytes          = 8 << 20
	MaxTextBytes          = 8 << 20
	MaxScalars            = 1_000_000
	MaxXMLBytes           = 16 << 20
	MaxTotalExpandedBytes = 32 << 20
	MaxEntries            = 256
	MaxParagraphs         = 100_000
	MaxTokens             = 600_000
	MaxDepth              = 64
	ExtractorVersion      = "docx-main-text-v1"
	DocumentPart          = "word/document.xml"
	wordNS                = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
)

type Paragraph struct {
	Ordinal int `json:"ordinal"`
	Start   int `json:"start"`
	End     int `json:"end"`
}
type Origin struct {
	SchemaVersion      int         `json:"schemaVersion"`
	Format             string      `json:"format"`
	OriginalName       string      `json:"originalName"`
	OriginalByteLength int         `json:"originalByteLength"`
	BinarySHA256       string      `json:"binarySHA256"`
	TextSHA256         string      `json:"textSHA256"`
	ExtractorVersion   string      `json:"extractorVersion"`
	Part               string      `json:"part"`
	Paragraphs         []Paragraph `json:"paragraphs"`
	OriginalStored     bool        `json:"originalStored"`
}
type Preview struct {
	Text   string `json:"text"`
	Origin Origin `json:"origin"`
}

func invalid() error {
	return domain.E("invalid_argument", "DOCX 文件损坏或不符合受支持的纯正文结构；旧预览和原文保持不变")
}
func limited() error {
	return domain.E("invalid_argument", "DOCX 超过文件、解压、正文或结构上限；没有截断导入")
}
func unsupported() error {
	return domain.E("invalid_argument", "仅支持 DOCX 主正文纯段落；表格、修订、文本框、脚注、自动字段等请先转换为纯正文")
}
func digest(b []byte) string { d := sha256.Sum256(b); return hex.EncodeToString(d[:]) }

func ValidName(name string) bool {
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 200 || strings.ContainsAny(name, "/\\:\x00") || !strings.EqualFold(path.Ext(name), ".docx") {
		return false
	}
	for _, r := range name {
		if r < 32 || r == 127 {
			return false
		}
	}
	return true
}
func memberName(name string) bool {
	name = strings.TrimSuffix(name, "/")
	if name == "" || !utf8.ValidString(name) || strings.ContainsAny(name, "\\:\x00") || strings.HasPrefix(name, "/") || path.Clean(name) != name {
		return false
	}
	for _, p := range strings.Split(name, "/") {
		if p == "" || p == "." || p == ".." {
			return false
		}
	}
	return true
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	n, e := r.r.Read(p)
	if e == nil {
		e = r.ctx.Err()
	}
	return n, e
}

func Parse(ctx context.Context, raw []byte, name string) (Preview, error) {
	var out Preview
	if e := ctx.Err(); e != nil {
		return out, e
	}
	if !ValidName(name) {
		return out, unsupported()
	}
	if len(raw) > MaxFileBytes {
		return out, limited()
	}
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		return out, invalid()
	}
	if len(z.File) < 3 || len(z.File) > MaxEntries {
		return out, limited()
	}
	seen := map[string]bool{}
	var declared uint64
	for _, f := range z.File {
		fold := strings.ToLower(f.Name)
		if !memberName(f.Name) || seen[fold] || f.Flags&1 != 0 || (f.Method != zip.Store && f.Method != zip.Deflate) || f.Mode()&os.ModeSymlink != 0 || (!f.FileInfo().IsDir() && !f.Mode().IsRegular()) {
			return out, invalid()
		}
		seen[fold] = true
		if strings.Contains(fold, "vbaproject") || strings.HasPrefix(fold, "word/embeddings/") || strings.HasPrefix(fold, "word/activex/") {
			return out, unsupported()
		}
		if f.UncompressedSize64 > MaxXMLBytes || declared > MaxTotalExpandedBytes-f.UncompressedSize64 {
			return out, limited()
		}
		declared += f.UncompressedSize64
	}
	parts := map[string][]byte{}
	var expanded int64
	for _, f := range z.File {
		if e = ctx.Err(); e != nil {
			return out, e
		}
		if f.FileInfo().IsDir() {
			if f.UncompressedSize64 != 0 {
				return out, invalid()
			}
			continue
		}
		limit := int64(MaxXMLBytes)
		if f.Name == "[Content_Types].xml" || f.Name == "_rels/.rels" {
			limit = 1 << 20
		}
		r, err := f.Open()
		if err != nil {
			return out, invalid()
		}
		reader := io.LimitReader(contextReader{ctx, r}, limit+1)
		var n int64
		if f.Name == DocumentPart || f.Name == "[Content_Types].xml" || f.Name == "_rels/.rels" {
			var data []byte
			data, err = io.ReadAll(reader)
			n = int64(len(data))
			parts[f.Name] = data
		} else {
			n, err = io.Copy(io.Discard, reader)
		}
		closeErr := r.Close()
		expanded += n
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if n > limit || expanded > MaxTotalExpandedBytes {
			return out, limited()
		}
		if err != nil || closeErr != nil || uint64(n) != f.UncompressedSize64 {
			return out, invalid()
		}
	}
	if e = packageMetadata(ctx, parts); e != nil {
		return out, e
	}
	text, paragraphs, e := mainText(ctx, parts[DocumentPart])
	if e != nil {
		return out, e
	}
	out.Text = text
	out.Origin = Origin{1, "docx_main_text", name, len(raw), digest(raw), digest([]byte(text)), ExtractorVersion, DocumentPart, paragraphs, false}
	return out, nil
}

// Token decoding rejects DTDs, custom entities, other processing instructions,
// excessive XML depth and token counts. No decoder ever resolves a resource.
func tokens(ctx context.Context, raw []byte, visit func(xml.Token, int) error) error {
	if len(raw) == 0 || !utf8.Valid(raw) {
		return invalid()
	}
	d := xml.NewDecoder(bytes.NewReader(raw))
	d.Strict = true
	depth, count := 0, 0
	for {
		if e := ctx.Err(); e != nil {
			return e
		}
		t, e := d.Token()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(e, io.EOF) {
			if depth != 0 {
				return invalid()
			}
			return nil
		}
		if e != nil {
			return invalid()
		}
		count++
		if count > MaxTokens {
			return limited()
		}
		switch v := t.(type) {
		case xml.StartElement:
			depth++
			if depth > MaxDepth {
				return limited()
			}
			seen := map[xml.Name]bool{}
			for _, a := range v.Attr {
				if seen[a.Name] {
					return invalid()
				}
				seen[a.Name] = true
			}
		case xml.Directive:
			return invalid()
		case xml.ProcInst:
			if v.Target != "xml" || depth != 0 {
				return invalid()
			}
		}
		if e = visit(t, depth); e != nil {
			return e
		}
		if _, ok := t.(xml.EndElement); ok {
			depth--
		}
	}
}
func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name && a.Name.Space == "" {
			return a.Value
		}
	}
	return ""
}
func packageMetadata(ctx context.Context, p map[string][]byte) error {
	if len(p[DocumentPart]) == 0 {
		return invalid()
	}
	foundType, foundRel := false, false
	typeRoots, relRoots := 0, 0
	if e := tokens(ctx, p["[Content_Types].xml"], func(t xml.Token, depth int) error {
		if s, ok := t.(xml.StartElement); ok {
			if s.Name.Space != "http://schemas.openxmlformats.org/package/2006/content-types" {
				return invalid()
			}
			if depth == 1 {
				typeRoots++
				if s.Name.Local != "Types" || typeRoots != 1 {
					return invalid()
				}
			} else if depth != 2 || (s.Name.Local != "Override" && s.Name.Local != "Default") {
				return invalid()
			}
			ct := attr(s, "ContentType")
			if strings.Contains(strings.ToLower(ct), "macro") || strings.Contains(strings.ToLower(ct), "vba") {
				return unsupported()
			}
			if s.Name.Local == "Override" && attr(s, "PartName") == "/"+DocumentPart {
				if foundType || ct != "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml" {
					return unsupported()
				}
				foundType = true
			}
		}
		if s, ok := t.(xml.CharData); ok && strings.TrimSpace(string(s)) != "" {
			return invalid()
		}
		return nil
	}); e != nil {
		return e
	}
	if e := tokens(ctx, p["_rels/.rels"], func(t xml.Token, depth int) error {
		if s, ok := t.(xml.StartElement); ok {
			if s.Name.Space != "http://schemas.openxmlformats.org/package/2006/relationships" {
				return invalid()
			}
			if depth == 1 {
				relRoots++
				if s.Name.Local != "Relationships" || relRoots != 1 {
					return invalid()
				}
			} else if depth != 2 || s.Name.Local != "Relationship" {
				return invalid()
			}
			if s.Name.Local == "Relationship" && attr(s, "Type") == "http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" {
				target := attr(s, "Target")
				if foundRel || attr(s, "TargetMode") != "" && attr(s, "TargetMode") != "Internal" || (target != DocumentPart && target != "/"+DocumentPart) {
					return unsupported()
				}
				foundRel = true
			}
		}
		if s, ok := t.(xml.CharData); ok && strings.TrimSpace(string(s)) != "" {
			return invalid()
		}
		return nil
	}); e != nil {
		return e
	}
	if !foundType || !foundRel {
		return invalid()
	}
	return nil
}

var forbidden = map[string]bool{"tbl": true, "drawing": true, "pict": true, "object": true, "txbxContent": true, "altChunk": true, "footnoteReference": true, "endnoteReference": true, "commentReference": true, "commentRangeStart": true, "commentRangeEnd": true, "ins": true, "del": true, "moveFrom": true, "moveTo": true, "fldSimple": true, "fldChar": true, "instrText": true, "delText": true, "numPr": true, "sdt": true, "sym": true, "headerReference": true, "footerReference": true}

func mainText(ctx context.Context, raw []byte) (string, []Paragraph, error) {
	var b strings.Builder
	paras := []Paragraph{}
	stack := []xml.Name{}
	scalars, propertyDepth, textDepth, pDepth, bodyDepth, roots, bodies := 0, 0, 0, 0, 0, 0, 0
	appendText := func(s string) error {
		if !utf8.ValidString(s) {
			return invalid()
		}
		n := utf8.RuneCountInString(s)
		if b.Len()+len(s) > MaxTextBytes || scalars+n > MaxScalars {
			return limited()
		}
		b.WriteString(s)
		scalars += n
		return nil
	}
	e := tokens(ctx, raw, func(t xml.Token, depth int) error {
		switch v := t.(type) {
		case xml.StartElement:
			local := v.Name.Local
			if forbidden[local] || strings.HasSuffix(local, "Change") {
				return unsupported()
			}
			if textDepth > 0 {
				return unsupported()
			}
			parent := ""
			if len(stack) > 0 {
				parent = stack[len(stack)-1].Local
			}
			stack = append(stack, v.Name)
			if depth == 1 {
				roots++
				if roots != 1 || local != "document" || v.Name.Space != wordNS {
					return invalid()
				}
				return nil
			}
			if propertyDepth > 0 {
				return nil
			}
			if v.Name.Space != wordNS {
				return unsupported()
			}
			if local == "body" {
				bodies++
				if parent != "document" || bodyDepth != 0 || bodies != 1 {
					return invalid()
				}
				bodyDepth = depth
				return nil
			}
			if bodyDepth == 0 {
				return unsupported()
			}
			if local == "pPr" || local == "rPr" || local == "sectPr" {
				if local == "pPr" && parent != "p" || local == "rPr" && parent != "r" || local == "sectPr" && parent != "body" {
					return unsupported()
				}
				propertyDepth = depth
				return nil
			}
			if local == "p" {
				if parent != "body" || pDepth != 0 {
					return unsupported()
				}
				if len(paras) >= MaxParagraphs {
					return limited()
				}
				if len(paras) > 0 {
					if e := appendText("\n\n"); e != nil {
						return e
					}
				}
				paras = append(paras, Paragraph{len(paras) + 1, scalars, scalars})
				pDepth = depth
				return nil
			}
			if pDepth == 0 {
				return unsupported()
			}
			switch local {
			case "r":
				if parent != "p" && parent != "hyperlink" {
					return unsupported()
				}
			case "hyperlink":
				if parent != "p" {
					return unsupported()
				}
			case "t":
				if parent != "r" {
					return unsupported()
				}
				textDepth = depth
			case "tab", "br", "cr", "softHyphen", "noBreakHyphen":
				if parent != "r" {
					return unsupported()
				}
				value := map[string]string{"tab": "\t", "br": "\n", "cr": "\n", "softHyphen": "\u00ad", "noBreakHyphen": "\u2011"}[local]
				return appendText(value)
			case "bookmarkStart", "bookmarkEnd", "proofErr", "lastRenderedPageBreak":
			default:
				return unsupported()
			}
		case xml.CharData:
			if textDepth > 0 {
				return appendText(string(v))
			}
			if strings.TrimSpace(string(v)) != "" {
				return unsupported()
			}
		case xml.EndElement:
			if depth == textDepth {
				textDepth = 0
			}
			if depth == propertyDepth {
				propertyDepth = 0
			}
			if depth == pDepth {
				paras[len(paras)-1].End = scalars
				pDepth = 0
			}
			if depth == bodyDepth {
				bodyDepth = 0
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
		return nil
	})
	if e != nil {
		return "", nil, e
	}
	if roots != 1 || bodies != 1 || len(paras) == 0 || strings.TrimSpace(b.String()) == "" {
		return "", nil, invalid()
	}
	return b.String(), paras, nil
}
