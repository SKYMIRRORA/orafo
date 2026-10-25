package novelimport

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const testTypes = `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`
const testRels = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`

func document(body string) string {
	return `<w:document xmlns:w="` + wordNS + `"><w:body>` + body + `</w:body></w:document>`
}
func book(t *testing.T, doc string, extra ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	files := []string{"[Content_Types].xml", testTypes, "_rels/.rels", testRels, DocumentPart, doc}
	files = append(files, extra...)
	for i := 0; i < len(files); i += 2 {
		w, e := z.Create(files[i])
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(files[i+1])); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}

func bookMetadata(t *testing.T, doc, types, rels string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, value := range map[string]string{"[Content_Types].xml": types, "_rels/.rels": rels, DocumentPart: doc} {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		w.Write([]byte(value))
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func TestPlainDocxTextAndOrigin(t *testing.T) {
	raw := book(t, document(`<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>第一章 雨夜</w:t></w:r></w:p><w:p><w:r><w:t xml:space="preserve">  中&amp;文🎬 </w:t><w:tab/><w:t>尾</w:t><w:br/><w:t>下一行</w:t></w:r></w:p><w:p/>`))
	out, e := Parse(context.Background(), raw, "雨夜.docx")
	if e != nil {
		t.Fatal(e)
	}
	want := "第一章 雨夜\n\n  中&文🎬 \t尾\n下一行\n\n"
	if out.Text != want {
		t.Fatalf("text changed: %q", out.Text)
	}
	if out.Origin.BinarySHA256 != digest(raw) || out.Origin.TextSHA256 != digest([]byte(want)) || out.Origin.OriginalByteLength != len(raw) || out.Origin.OriginalStored || out.Origin.Format != "docx_main_text" {
		t.Fatal(out.Origin)
	}
	points := []rune(want)
	for i, p := range out.Origin.Paragraphs {
		if p.Ordinal != i+1 || p.Start < 0 || p.End < p.Start || p.End > len(points) {
			t.Fatal(p)
		}
	}
	if out.Origin.Paragraphs[1].Start != 8 || out.Origin.Paragraphs[2].Start != len(points) {
		t.Fatal(out.Origin.Paragraphs)
	}
	b, _ := json.Marshal(out)
	if bytes.Contains(b, []byte("storageKey")) || bytes.Contains(b, []byte("base64")) {
		t.Fatal("unexpected binary persistence contract")
	}
}
func TestDocxRejectsUnsupportedVisibleStructures(t *testing.T) {
	for _, tag := range []string{"tbl", "drawing", "pict", "object", "txbxContent", "altChunk", "footnoteReference", "endnoteReference", "ins", "del", "moveFrom", "fldSimple", "fldChar", "instrText", "numPr", "sdt", "sym", "rPrChange", "headerReference"} {
		t.Run(tag, func(t *testing.T) {
			raw := book(t, document(`<w:p><w:r><w:t>原文</w:t><w:`+tag+`/></w:r></w:p>`))
			out, e := Parse(context.Background(), raw, "book.docx")
			if e == nil || out.Text != "" {
				t.Fatal("partial text was accepted", tag, out, e)
			}
		})
	}
}
func TestDocxRejectsUnsafeZIPAndXML(t *testing.T) {
	doc := document(`<w:p><w:r><w:t>正文</w:t></w:r></w:p>`)
	for _, tc := range []struct {
		name string
		raw  []byte
		file string
	}{
		{"notzip", []byte("plain text"), "x.docx"}, {"wrongformat", book(t, doc), "x.docm"}, {"path", book(t, doc, "../escape", "x"), "x.docx"}, {"absolute", book(t, doc, "/escape", "x"), "x.docx"}, {"duplicate", book(t, doc, DocumentPart, doc), "x.docx"}, {"casealias", book(t, doc, "WORD/DOCUMENT.XML", doc), "x.docx"}, {"macro", book(t, doc, "word/vbaProject.bin", "x"), "x.docx"}, {"embedding", book(t, doc, "word/embeddings/a.bin", "x"), "x.docx"},
		{"doctype", book(t, `<!DOCTYPE x [<!ENTITY secret "SECRET">]>`+doc), "x.docx"}, {"entity", book(t, document(`<w:p><w:r><w:t>&unknown;</w:t></w:r></w:p>`)), "x.docx"}, {"invalidutf8", book(t, document("\xff")), "x.docx"}, {"empty", book(t, document(`<w:p/>`)), "x.docx"}, {"unknownvisible", book(t, document(`<w:p><w:unknown>lost text</w:unknown></w:p>`)), "x.docx"}, {"foreign", book(t, document(`<w:p><x:t xmlns:x="foreign">lost</x:t></w:p>`)), "x.docx"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, e := Parse(context.Background(), tc.raw, tc.file)
			if e == nil || v.Text != "" {
				t.Fatal("unsafe package accepted", e)
			}
		})
	}
}
func TestDocxLimitsCancellationAndUnchangedInput(t *testing.T) {
	raw := book(t, document(`<w:p><w:r><w:t>`+strings.Repeat("a", MaxScalars+1)+`</w:t></w:r></w:p>`))
	before := digest(raw)
	if _, e := Parse(context.Background(), raw, "x.docx"); e == nil {
		t.Fatal("scalar bound missing")
	}
	if digest(raw) != before {
		t.Fatal("input modified")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := Parse(ctx, raw, "x.docx"); e != context.Canceled {
		t.Fatal(e)
	}
	if _, e := Parse(context.Background(), make([]byte, MaxFileBytes+1), "x.docx"); e == nil {
		t.Fatal("input byte bound missing")
	}
	if !ValidName("中文.DOCX") || ValidName("../x.docx") || ValidName("x.pdf") {
		t.Fatal("filename policy")
	}
}

func TestDocxPackageIdentityAndResourceBounds(t *testing.T) {
	doc := document(`<w:p><w:r><w:t>正文</w:t></w:r></w:p>`)
	mutateCentral := func(offset int, value uint32) []byte {
		raw := book(t, doc)
		i := bytes.Index(raw, []byte{'P', 'K', 1, 2})
		if i < 0 {
			t.Fatal("missing directory")
		}
		binary.LittleEndian.PutUint32(raw[i+offset:], value)
		return raw
	}
	extras := []string{}
	for i := 0; i < 254; i++ {
		extras = append(extras, "docProps/"+strings.Repeat("a", i+1), "")
	}
	cases := map[string][]byte{
		"two-bodies":               book(t, strings.Replace(doc, "</w:document>", `<w:body><w:p><w:r><w:t>后文</w:t></w:r></w:p></w:body></w:document>`, 1)),
		"duplicate-attribute":      book(t, strings.Replace(doc, "<w:t>", `<w:t xml:space="preserve" xml:space="preserve">`, 1)),
		"metadata-namespace-spoof": bookMetadata(t, doc, strings.Replace(testTypes, "<Override ", `<x:Override xmlns:x="evil" `, 1), testRels),
		"too-many-members":         book(t, doc, extras...),
		"member-expanded-size":     mutateCentral(24, MaxXMLBytes+1),
		"total-expanded-size":      book(t, doc, "one", strings.Repeat("a", 12<<20), "two", strings.Repeat("b", 12<<20), "three", strings.Repeat("c", 12<<20)),
		"xml-depth":                book(t, document(`<w:p><w:pPr>`+strings.Repeat(`<w:x>`, 65)+strings.Repeat(`</w:x>`, 65)+`</w:pPr><w:r><w:t>文</w:t></w:r></w:p>`)),
		"paragraph-count":          book(t, document(strings.Repeat(`<w:p/>`, MaxParagraphs+1))),
		"xml-token-count":          book(t, document(`<w:p>`+strings.Repeat(`<w:bookmarkStart/>`, MaxTokens/2)+`<w:r><w:t>文</w:t></w:r></w:p>`)),
	}
	// Mutations of real central-directory flags/method and compressed bytes do
	// not rely on a mock inflater or trusting the package's declared size.
	encrypted := book(t, doc)
	i := bytes.Index(encrypted, []byte{'P', 'K', 1, 2})
	encrypted[i+8] |= 1
	cases["encrypted"] = encrypted
	method := book(t, doc)
	i = bytes.Index(method, []byte{'P', 'K', 1, 2})
	binary.LittleEndian.PutUint16(method[i+10:], 99)
	cases["unknown-method"] = method
	crc := book(t, doc)
	i = bytes.Index(crc, []byte{'P', 'K', 1, 2})
	crc[i+16] ^= 1
	cases["crc-mismatch"] = crc
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			out, e := Parse(context.Background(), raw, "book.docx")
			if e == nil || out.Text != "" || len(out.Origin.Paragraphs) != 0 {
				t.Fatal("unsafe package produced partial text", e)
			}
		})
	}
}

func TestDocxMetadataAndSymlinkBoundaries(t *testing.T) {
	doc := document(`<w:p><w:r><w:t>正文</w:t></w:r></w:p>`)
	for name, raw := range map[string][]byte{
		"external-main":                bookMetadata(t, doc, testTypes, strings.Replace(testRels, `Target="word/document.xml"`, `Target="https://example.invalid/remote.xml" TargetMode="External"`, 1)),
		"macro-content-type":           bookMetadata(t, doc, strings.Replace(testTypes, "wordprocessingml.document.main+xml", "wordprocessingml.document.macroEnabled.main+xml", 1), testRels),
		"relationship-namespace-spoof": bookMetadata(t, doc, testTypes, strings.Replace(testRels, "<Relationship ", `<x:Relationship xmlns:x="foreign" `, 1)),
		"qualified-type-attribute":     bookMetadata(t, doc, strings.Replace(testTypes, `ContentType=`, `xmlns:x="foreign" x:ContentType=`, 1), testRels),
		"two-type-roots":               bookMetadata(t, doc, testTypes+testTypes, testRels),
		"missing-main-type":            bookMetadata(t, doc, strings.Replace(testTypes, "/word/document.xml", "/word/other.xml", 1), testRels),
	} {
		t.Run(name, func(t *testing.T) {
			if out, e := Parse(context.Background(), raw, "x.docx"); e == nil || out.Text != "" {
				t.Fatal("untrusted metadata accepted", e)
			}
		})
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	h := &zip.FileHeader{Name: "word/document.xml", Method: zip.Store}
	h.SetMode(os.ModeSymlink | 0777)
	w, e := z.CreateHeader(h)
	if e != nil {
		t.Fatal(e)
	}
	w.Write([]byte("outside"))
	for name, value := range map[string]string{"[Content_Types].xml": testTypes, "_rels/.rels": testRels} {
		w, _ := z.Create(name)
		w.Write([]byte(value))
	}
	z.Close()
	if _, e = Parse(context.Background(), b.Bytes(), "x.docx"); e == nil {
		t.Fatal("symlink accepted")
	}
}
