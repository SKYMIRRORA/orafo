package novelimport

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func epubBook() map[string]string {
	return map[string]string{
		"META-INF/container.xml": `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container" version="1.0"><rootfiles><rootfile full-path="EPUB/book.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
		"EPUB/book.opf":          `<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="book"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="book">fixture</dc:identifier><dc:title>合成纯文字</dc:title><dc:language>zh</dc:language><meta property="dcterms:modified">2026-10-25T00:00:00Z</meta></metadata><manifest><item id="two" href="a-second.xhtml" media-type="application/xhtml+xml"/><item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/><item id="one" href="正文%20一.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="one"/><itemref idref="two" linear="no"/></spine></package>`,
		"EPUB/a-second.xhtml":    `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>后</title></head><body><section><p>第二章 来信</p><p>她收起信件。</p></section></body></html>`,
		"EPUB/nav.xhtml":         `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>目录</title></head><body><nav epub:type="toc"><h1>导航非正文</h1><ol><li><a href="正文%20一.xhtml">第一章</a></li><li><a href="a-second.xhtml">第二章</a></li></ol></nav></body></html>`,
		"EPUB/正文 一.xhtml":        `<?xml version="1.0" encoding="UTF-8"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>先</title></head><body><h1>第一章 雨🎬</h1><p>保留  <em>原句</em>。<br/>下一行。&#x2028;终</p><p></p></body></html>`,
	}
}
func epubZip(t *testing.T, files map[string]string, extra ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	mime := []byte("application/epub+zip")
	h := &zip.FileHeader{Name: "mimetype", Method: zip.Store, CRC32: crc32.ChecksumIEEE(mime), CompressedSize64: uint64(len(mime)), UncompressedSize64: uint64(len(mime))}
	w, e := z.CreateRaw(h)
	if e != nil {
		t.Fatal(e)
	}
	w.Write(mime)
	keys := make([]string, 0, len(files))
	for name := range files {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	keys = append(keys, extra...)
	for _, name := range keys {
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		h.SetMode(0600)
		w, e := z.CreateHeader(h)
		if e != nil {
			t.Fatal(e)
		}
		w.Write([]byte(files[name]))
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func TestPlainEPUBFullSpineAndUnicodeProvenance(t *testing.T) {
	raw := epubZip(t, epubBook())
	before := digest(raw)
	out, e := ParseEPUB(context.Background(), raw, "雨夜.epub")
	if e != nil {
		t.Fatal(e)
	}
	first := "第一章 雨🎬\n\n保留  原句。\n下一行。\u2028终\n\n"
	want := first + "\n\n第二章 来信\n\n她收起信件。"
	if out.Text != want || digest(raw) != before || out.Origin.BinarySHA256 != before || out.Origin.TextSHA256 != digest([]byte(want)) || out.Origin.OriginalStored || out.Origin.ExtractorVersion != EPUBExtractorVersion {
		t.Fatalf("%q %#v", out.Text, out.Origin)
	}
	o := out.Origin
	if len(o.Spine) != 2 || o.Spine[0].Part != "EPUB/正文 一.xhtml" || !o.Spine[0].Linear || o.Spine[1].Linear || o.Spine[0].End != utf8.RuneCountInString(first) || o.Spine[1].Start != o.Spine[0].End+2 || o.Spine[0].FirstParagraph != 1 || o.Spine[0].LastParagraph != 3 || o.Spine[1].FirstParagraph != 4 || o.Spine[1].LastParagraph != 5 || len(o.ExcludedNavigation) != 1 || o.ExcludedNavigation[0] != "EPUB/nav.xhtml" || strings.Contains(out.Text, "导航非正文") {
		t.Fatal(o)
	}
	previous := -2
	for i, p := range o.Paragraphs {
		if p.Ordinal != i+1 || p.Start != previous+2 || p.End < p.Start {
			t.Fatal(p)
		}
		previous = p.End
	}
	if previous != utf8.RuneCountInString(want) {
		t.Fatal("coverage")
	}
}

func TestEPUBBrowserFixtureBookMatchesSupportedProfile(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("..", "..", "..", "e2e", "novel-epub-book.json"))
	if err != nil {
		t.Fatal(err)
	}
	var parts map[string]string
	if err = json.Unmarshal(text, &parts); err != nil {
		t.Fatal(err)
	}
	raw := epubBrowserZIP(t, text)
	out, err := ParseEPUB(context.Background(), raw, "雨夜.epub")
	if err != nil {
		t.Fatal(err)
	}
	if out.Text != "第一章 雨夜\n\n🎬周宁保留  原句\t与标点。\n\n第二章 来信\n\n她收起信件。" || len(out.Origin.Paragraphs) != 4 || len(out.Origin.Spine) != 2 || out.Origin.Spine[0].Part != "EPUB/正文 一.xhtml" || out.Origin.Spine[1].IDRef != "two" || out.Origin.Spine[1].Linear || out.Origin.Spine[1].FirstParagraph != 3 || out.Origin.Spine[1].LastParagraph != 4 {
		t.Fatal(out)
	}
	t.Logf("Shared browser fixture exact stored-ZIP binarySHA256=%s bytes=%d textSHA256=%s; all spine items accepted by real parser", out.Origin.BinarySHA256, len(raw), out.Origin.TextSHA256)
}

// Byte-for-byte the browser fixture's deterministic ZIP, including UTF-8 flag
// and JSON property order. This verifies its actual wire shape, not just text.
func epubBrowserZIP(t *testing.T, source []byte) []byte {
	t.Helper()
	entries := [][2]string{{"mimetype", "application/epub+zip"}}
	decoder := json.NewDecoder(bytes.NewReader(source))
	if _, err := decoder.Token(); err != nil {
		t.Fatal(err)
	}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			t.Fatal(err)
		}
		var value string
		if err = decoder.Decode(&value); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, [2]string{key.(string), value})
	}
	var local, central bytes.Buffer
	for _, entry := range entries {
		name, content := []byte(entry[0]), []byte(entry[1])
		crc, offset := crc32.ChecksumIEEE(content), local.Len()
		header := make([]byte, 30)
		binary.LittleEndian.PutUint32(header, 0x04034b50)
		binary.LittleEndian.PutUint16(header[4:], 20)
		binary.LittleEndian.PutUint16(header[6:], 0x800)
		binary.LittleEndian.PutUint32(header[14:], crc)
		binary.LittleEndian.PutUint32(header[18:], uint32(len(content)))
		binary.LittleEndian.PutUint32(header[22:], uint32(len(content)))
		binary.LittleEndian.PutUint16(header[26:], uint16(len(name)))
		local.Write(header)
		local.Write(name)
		local.Write(content)
		header = make([]byte, 46)
		binary.LittleEndian.PutUint32(header, 0x02014b50)
		binary.LittleEndian.PutUint16(header[4:], 20)
		binary.LittleEndian.PutUint16(header[6:], 20)
		binary.LittleEndian.PutUint16(header[8:], 0x800)
		binary.LittleEndian.PutUint32(header[16:], crc)
		binary.LittleEndian.PutUint32(header[20:], uint32(len(content)))
		binary.LittleEndian.PutUint32(header[24:], uint32(len(content)))
		binary.LittleEndian.PutUint16(header[28:], uint16(len(name)))
		binary.LittleEndian.PutUint32(header[42:], uint32(offset))
		central.Write(header)
		central.Write(name)
	}
	end := make([]byte, 22)
	binary.LittleEndian.PutUint32(end, 0x06054b50)
	binary.LittleEndian.PutUint16(end[8:], uint16(len(entries)))
	binary.LittleEndian.PutUint16(end[10:], uint16(len(entries)))
	binary.LittleEndian.PutUint32(end[12:], uint32(central.Len()))
	binary.LittleEndian.PutUint32(end[16:], uint32(local.Len()))
	local.Write(central.Bytes())
	local.Write(end)
	return local.Bytes()
}

func TestEPUBUnicodeAliasProtocolMatchesSimpleLower(t *testing.T) {
	for _, pair := range [][2]string{{"ΟΣ", "οσ"}, {"İ", "i"}} {
		if strings.ToLower(pair[0]) != pair[1] {
			t.Fatal("unexpected Unicode table", pair)
		}
		parts := epubBook()
		first, second := "EPUB/"+pair[0]+".xhtml", "EPUB/"+pair[1]+".xhtml"
		parts[first] = parts["EPUB/正文 一.xhtml"]
		parts[second] = parts["EPUB/a-second.xhtml"]
		delete(parts, "EPUB/正文 一.xhtml")
		delete(parts, "EPUB/a-second.xhtml")
		for _, part := range []string{"EPUB/book.opf", "EPUB/nav.xhtml"} {
			parts[part] = strings.ReplaceAll(strings.ReplaceAll(parts[part], "正文%20一.xhtml", pair[0]+".xhtml"), "a-second.xhtml", pair[1]+".xhtml")
		}
		if _, err := ParseEPUB(context.Background(), epubZip(t, parts), "alias.epub"); err == nil {
			t.Fatal("ambiguous simple-case alias", pair)
		}
	}
}
func TestEPUBRejectsWholeBookWithoutPartialPreview(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(map[string]string)
	}{
		{"missing-container", func(p map[string]string) { delete(p, "META-INF/container.xml") }},
		{"wrong-container-namespace", func(p map[string]string) {
			p["META-INF/container.xml"] = strings.ReplaceAll(p["META-INF/container.xml"], epubContainerNS, "wrong")
		}},
		{"multiple-rootfiles", func(p map[string]string) {
			p["META-INF/container.xml"] = strings.Replace(p["META-INF/container.xml"], "</rootfiles>", `<rootfile full-path="other.opf" media-type="application/oebps-package+xml"/></rootfiles>`, 1)
		}},
		{"missing-part", func(p map[string]string) { delete(p, "EPUB/a-second.xhtml") }},
		{"zip-escape", func(p map[string]string) { p["../escape"] = "bad" }},
		{"zip-case-alias", func(p map[string]string) { p["epub/BOOK.opf"] = p["EPUB/book.opf"] }},
		{"encrypted-drm", func(p map[string]string) { p["META-INF/encryption.xml"] = "<Encryption/>" }},
		{"rights", func(p map[string]string) { p["META-INF/rights.xml"] = "<rights/>" }},
		{"opf-version", func(p map[string]string) {
			p["EPUB/book.opf"] = strings.Replace(p["EPUB/book.opf"], `version="3.0"`, `version="2.0"`, 1)
		}},
		{"manifest-duplicate-id", func(p map[string]string) {
			p["EPUB/book.opf"] = strings.Replace(p["EPUB/book.opf"], `id="two"`, `id="one"`, 1)
		}},
		{"manifest-path-alias", func(p map[string]string) {
			p["EPUB/book.opf"] = strings.Replace(p["EPUB/book.opf"], `href="a-second.xhtml"`, `href="正文%20一.xhtml"`, 1)
		}},
		{"missing-spine-ref", func(p map[string]string) {
			p["EPUB/book.opf"] = strings.Replace(p["EPUB/book.opf"], `idref="two"`, `idref="absent"`, 1)
		}},
		{"duplicate-spine-ref", func(p map[string]string) {
			p["EPUB/book.opf"] = strings.Replace(p["EPUB/book.opf"], `idref="two"`, `idref="one"`, 1)
		}},
		{"all-nonlinear", func(p map[string]string) {
			p["EPUB/book.opf"] = strings.Replace(p["EPUB/book.opf"], `idref="one"/`, `idref="one" linear="no"/`, 1)
		}},
		{"unspined-body", func(p map[string]string) {
			p["EPUB/book.opf"] = strings.Replace(p["EPUB/book.opf"], `<itemref idref="two" linear="no"/>`, "", 1)
		}},
		{"nav-in-spine", func(p map[string]string) {
			p["EPUB/book.opf"] = strings.Replace(p["EPUB/book.opf"], "</spine>", `<itemref idref="nav"/></spine>`, 1)
		}},
		{"remote-resource", func(p map[string]string) {
			p["EPUB/book.opf"] = strings.Replace(p["EPUB/book.opf"], `href="a-second.xhtml"`, `href="https://example.invalid/book.xhtml"`, 1)
		}},
		{"fallback", func(p map[string]string) {
			p["EPUB/book.opf"] = strings.Replace(p["EPUB/book.opf"], `id="two"`, `id="two" fallback="one"`, 1)
		}},
		{"css-manifest", func(p map[string]string) {
			p["EPUB/book.opf"] = strings.Replace(p["EPUB/book.opf"], "</manifest>", `<item id="style" href="style.css" media-type="text/css"/></manifest>`, 1)
			p["EPUB/style.css"] = "p{display:none}"
		}},
		{"unknown-extra-file", func(p map[string]string) { p["EPUB/unlisted.xhtml"] = "<html/>" }},
		{"DTD", func(p map[string]string) {
			p["EPUB/a-second.xhtml"] = `<!DOCTYPE html [<!ENTITY text "dropped">]>` + p["EPUB/a-second.xhtml"]
		}},
		{"script", func(p map[string]string) {
			p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "</head>", "<script>alert(1)</script></head>", 1)
		}},
		{"css-link", func(p map[string]string) {
			p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "</head>", `<link rel="stylesheet" href="a.css"/></head>`, 1)
		}},
		{"style-hidden", func(p map[string]string) {
			p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "<p>", `<p style="display:none">`, 1)
		}},
		{"hidden-attribute", func(p map[string]string) {
			p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "<p>", `<p hidden="hidden">`, 1)
		}},
		{"handler", func(p map[string]string) {
			p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "<p>", `<p onclick="run()">`, 1)
		}},
		{"image", func(p map[string]string) {
			p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "</body>", `<img src="x.png" alt="不能冒充正文"/></body>`, 1)
		}},
		{"table", func(p map[string]string) {
			p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "</body>", "<table><tr><td>不可遗漏</td></tr></table></body>", 1)
		}},
		{"auto-list", func(p map[string]string) {
			p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "</body>", "<ol><li>不可漏自动序号</li></ol></body>", 1)
		}},
		{"unwrapped-body-text", func(p map[string]string) {
			p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "</body>", "原句不可忽略</body>", 1)
		}},
		{"foreign-namespace", func(p map[string]string) {
			p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], epubXHTMLNS, "foreign", 1)
		}},
		{"malformed-xml", func(p map[string]string) {
			p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "</section>", "</div>", 1)
		}},
		{"two-xml-roots", func(p map[string]string) { p["EPUB/a-second.xhtml"] += "<another/>" }},
		{"duplicate-attribute", func(p map[string]string) {
			p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "<p>", `<p id="a" id="b">`, 1)
		}},
		{"invalid-utf8", func(p map[string]string) { p["EPUB/a-second.xhtml"] += string([]byte{0xff}) }},
		{"empty-content", func(p map[string]string) {
			p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "<section><p>第二章 来信</p><p>她收起信件。</p></section>", "", 1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parts := epubBook()
			tc.change(parts)
			out, e := ParseEPUB(context.Background(), epubZip(t, parts), "bad.epub")
			if e == nil || out.Text != "" || out.Origin.BinarySHA256 != "" {
				t.Fatalf("partial or success: %v %#v", e, out)
			}
		})
	}
}
func TestEPUBRejectsAmbiguousPackageURIs(t *testing.T) {
	for _, value := range []string{"/EPUB/a-second.xhtml", "//example.invalid/x", "../../outside.xhtml", "a-second.xhtml#part", "a-second.xhtml?query", "%2561-second.xhtml", "%2fa-second.xhtml", "a%3asecond.xhtml", "%ff.xhtml", "a-second.xhtml#", "a-second.xhtml?", "file:///book.xhtml", "data:text/plain,hello", "..\\escape.xhtml"} {
		t.Run(value, func(t *testing.T) {
			p := epubBook()
			p["EPUB/book.opf"] = strings.Replace(p["EPUB/book.opf"], `href="a-second.xhtml"`, `href="`+value+`"`, 1)
			if out, e := ParseEPUB(context.Background(), epubZip(t, p), "bad.epub"); e == nil || out.Text != "" {
				t.Fatal(e, out)
			}
		})
	}
}
func TestEPUBPhysicalZIPCRCAndIdentity(t *testing.T) {
	raw := epubZip(t, epubBook())
	for _, tc := range []struct {
		name string
		at   int
	}{{"method", 8}, {"extra-field", 28}, {"descriptor", 6}, {"mime-case", 38}, {"mime-header-crc", 14}, {"magic", 0}} {
		t.Run(tc.name, func(t *testing.T) {
			bad := bytes.Clone(raw)
			bad[tc.at] ^= 1
			if _, e := ParseEPUB(context.Background(), bad, "bad.epub"); e == nil {
				t.Fatal("accepted invalid physical header")
			}
		})
	}
	t.Run("duplicate", func(t *testing.T) {
		if _, e := ParseEPUB(context.Background(), epubZip(t, epubBook(), "EPUB/a-second.xhtml"), "bad.epub"); e == nil {
			t.Fatal("duplicate")
		}
	})
	t.Run("body-crc", func(t *testing.T) {
		bad := bytes.Clone(raw)
		at := bytes.Index(bad, []byte("她收起信件。"))
		if at < 0 {
			t.Fatal("fixture")
		}
		bad[at] ^= 1
		if _, e := ParseEPUB(context.Background(), bad, "bad.epub"); e == nil {
			t.Fatal("CRC")
		}
	})
	t.Run("symlink", func(t *testing.T) {
		bad := bytes.Clone(raw)
		name := []byte("EPUB/a-second.xhtml")
		at := bytes.LastIndex(bad, name) - 46
		if at < 0 || binary.LittleEndian.Uint32(bad[at:at+4]) != 0x02014b50 {
			t.Fatal("central fixture")
		}
		binary.LittleEndian.PutUint16(bad[at+4:at+6], 3<<8|20)
		binary.LittleEndian.PutUint32(bad[at+38:at+42], 0120777<<16)
		if _, e := ParseEPUB(context.Background(), bad, "bad.epub"); e == nil {
			t.Fatal("symlink")
		}
	})
	for _, name := range []string{"../book.epub", "book.docx", "bad\x00.epub", "x:.epub"} {
		if _, e := ParseEPUB(context.Background(), raw, name); e == nil {
			t.Fatal(name)
		}
	}
}
func TestEPUBResourceLimitsAndCancellation(t *testing.T) {
	t.Run("entries", func(t *testing.T) {
		p := epubBook()
		for i := 0; i < MaxEntries; i++ {
			p["extra"+strings.Repeat("a", i)+".txt"] = ""
		}
		if _, e := ParseEPUB(context.Background(), epubZip(t, p), "entries.epub"); e == nil {
			t.Fatal("entry limit")
		}
	})
	t.Run("paragraphs", func(t *testing.T) {
		p := epubBook()
		p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "<section><p>第二章 来信</p><p>她收起信件。</p></section>", strings.Repeat("<p></p>", MaxParagraphs+1), 1)
		if _, e := ParseEPUB(context.Background(), epubZip(t, p), "paragraphs.epub"); e == nil {
			t.Fatal("paragraph limit")
		}
	})
	t.Run("file", func(t *testing.T) {
		if _, e := ParseEPUB(context.Background(), make([]byte, MaxFileBytes+1), "big.epub"); e == nil {
			t.Fatal("limit")
		}
	})
	t.Run("scalar", func(t *testing.T) {
		p := epubBook()
		p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "她收起信件。", strings.Repeat("x", MaxScalars+1), 1)
		if _, e := ParseEPUB(context.Background(), epubZip(t, p), "big.epub"); e == nil {
			t.Fatal("scalar")
		}
	})
	t.Run("depth", func(t *testing.T) {
		p := epubBook()
		p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "她收起信件。", strings.Repeat("<span>", MaxDepth)+"x"+strings.Repeat("</span>", MaxDepth), 1)
		if _, e := ParseEPUB(context.Background(), epubZip(t, p), "deep.epub"); e == nil {
			t.Fatal("depth")
		}
	})
	t.Run("tokens", func(t *testing.T) {
		p := epubBook()
		p["EPUB/a-second.xhtml"] = strings.Replace(p["EPUB/a-second.xhtml"], "她收起信件。", strings.Repeat("<span>x</span>", MaxTokens/3+1), 1)
		if _, e := ParseEPUB(context.Background(), epubZip(t, p), "tokens.epub"); e == nil {
			t.Fatal("tokens")
		}
	})
	t.Run("cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, e := ParseEPUB(ctx, epubZip(t, epubBook()), "cancel.epub"); !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	})
	t.Run("deadline", func(t *testing.T) {
		ctx, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
		defer cancel()
		if _, e := ParseEPUB(ctx, epubZip(t, epubBook()), "deadline.epub"); !errors.Is(e, context.DeadlineExceeded) {
			t.Fatal(e)
		}
	})
}
