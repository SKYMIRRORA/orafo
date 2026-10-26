package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"hash/crc32"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

// A synthetic no-CSS EPUB 3, deliberately ordered by spine, not ZIP/name order.
func epubHTTPFixture(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	mime := []byte("application/epub+zip")
	w, e := z.CreateRaw(&zip.FileHeader{Name: "mimetype", Method: zip.Store, CRC32: crc32.ChecksumIEEE(mime), CompressedSize64: uint64(len(mime)), UncompressedSize64: uint64(len(mime))})
	if e != nil {
		t.Fatal(e)
	}
	w.Write(mime)
	for _, p := range [][2]string{
		{"META-INF/container.xml", `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container" version="1.0"><rootfiles><rootfile full-path="EPUB/book.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`},
		{"EPUB/book.opf", `<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="book"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="book">fixture</dc:identifier><dc:title>合成纯文字</dc:title><dc:language>zh</dc:language><meta property="dcterms:modified">2026-10-25T00:00:00Z</meta></metadata><manifest><item id="two" href="二.xhtml" media-type="application/xhtml+xml"/><item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/><item id="one" href="一.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="one"/><itemref idref="two" linear="no"/></spine></package>`},
		{"EPUB/二.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>后</title></head><body><p>第二章 来信</p><p>她收起信件。</p></body></html>`},
		{"EPUB/nav.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>目录</title></head><body><nav epub:type="toc"><ol><li><a href="一.xhtml">第一章</a></li><li><a href="二.xhtml">第二章</a></li></ol></nav></body></html>`},
		{"EPUB/一.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>先</title></head><body><h1>第一章 雨🎬</h1><p>保留  原文。</p></body></html>`},
	} {
		w, e := z.Create(p[0])
		if e != nil {
			t.Fatal(e)
		}
		w.Write([]byte(p[1]))
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func epubHTTPRequest(t *testing.T, raw []byte) *http.Request {
	t.Helper()
	r := docxRequest(t, nil, false)
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	p, e := w.CreateFormFile("file", "雨夜.epub")
	if e != nil {
		t.Fatal(e)
	}
	p.Write(raw)
	w.Close()
	r.Body = ioBody(&b)
	r.ContentLength = int64(b.Len())
	r.Header.Set("Content-Type", w.FormDataContentType())
	return r
}

type epubReadCloser struct{ *bytes.Buffer }

func (epubReadCloser) Close() error         { return nil }
func ioBody(b *bytes.Buffer) epubReadCloser { return epubReadCloser{b} }

func TestNovelEPUBPreviewStatelessSpineOrder(t *testing.T) {
	raw := epubHTTPFixture(t)
	r := epubHTTPRequest(t, raw)
	w := httptest.NewRecorder()
	(&Server{}).serveNovelSourcePreview(w, r, docxAllow, docxFresh)
	if w.Code != 200 {
		t.Fatalf("EPUB preview rejected: status=%d body=%s", w.Code, w.Body.String())
	}
	var out struct {
		Text   string `json:"text"`
		Origin struct {
			Format         string `json:"format"`
			OriginalStored bool   `json:"originalStored"`
			Spine          []struct {
				Part   string `json:"part"`
				Linear bool   `json:"linear"`
			} `json:"spine"`
		} `json:"origin"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
		t.Fatal(e)
	}
	if out.Text != "第一章 雨🎬\n\n保留  原文。\n\n第二章 来信\n\n她收起信件。" || out.Origin.Format != "epub_spine_text" || out.Origin.OriginalStored || len(out.Origin.Spine) != 2 || out.Origin.Spine[0].Part != "EPUB/一.xhtml" || out.Origin.Spine[1].Linear {
		t.Fatal(out)
	}
}

func TestNovelEPUBPreviewCookieScopeAndCancellation(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*http.Request)
		want   int
	}{
		{"anonymous", func(r *http.Request) { r.Header.Del("Cookie") }, 401},
		{"bearer", func(r *http.Request) { r.Header.Set("Authorization", "Bearer not-permitted") }, 403},
		{"csrf", func(r *http.Request) { r.Header.Set("X-CSRF-Token", "wrong") }, 403},
		{"duplicate-query", func(r *http.Request) { r.URL.RawQuery += "&scriptId=" + docxScript }, 400},
		{"unknown-query", func(r *http.Request) { r.URL.RawQuery += "&save=true" }, 400},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := epubHTTPRequest(t, epubHTTPFixture(t))
			test.change(r)
			w := httptest.NewRecorder()
			(&Server{}).serveNovelSourcePreview(w, r, docxAllow, docxFresh)
			if w.Code != test.want || strings.Contains(w.Body.String(), "第一章") {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
	t.Run("revoked-after-parse", func(t *testing.T) {
		calls := 0
		w := httptest.NewRecorder()
		(&Server{}).serveNovelSourcePreview(w, epubHTTPRequest(t, epubHTTPFixture(t)), func(context.Context, data.Principal, string, string, string) error {
			calls++
			if calls == 2 {
				return domain.E("forbidden", "revoked")
			}
			return nil
		}, docxFresh)
		if w.Code != 403 || calls != 2 || strings.Contains(w.Body.String(), "第一章") {
			t.Fatal(w.Code, calls, w.Body.String())
		}
	})
	t.Run("original-cookie-no-longer-fresh", func(t *testing.T) {
		w := httptest.NewRecorder()
		(&Server{}).serveNovelSourcePreview(w, epubHTTPRequest(t, epubHTTPFixture(t)), docxAllow, func(*http.Request) error { return domain.E("unauthenticated", "expired") })
		if w.Code != 401 || strings.Contains(w.Body.String(), "第一章") {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	t.Run("cancel-during-read", func(t *testing.T) {
		r := epubHTTPRequest(t, epubHTTPFixture(t))
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		r = r.WithContext(ctx)
		r.Body = io.NopCloser(&novelDocxHookReader{r: r.Body, hook: cancel})
		w := httptest.NewRecorder()
		(&Server{}).serveNovelSourcePreview(w, r, docxAllow, docxFresh)
		if w.Code != 503 || strings.Contains(w.Body.String(), "第一章") {
			t.Fatal(w.Code, w.Body.String())
		}
	})
}

func TestNovelEPUBOpenAPIKeepsClosedIndependentProfiles(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerNovelSourcePreviewOpenAPI(paths, schemas)
	for name, want := range map[string]int{"NovelDocxImportOriginV1": 10, "NovelEpubImportOriginV1": 12, "NovelEpubSpineOriginV1": 8} {
		s := schemas[name].(domain.Row)
		properties := s["properties"].(domain.Row)
		if len(properties) != want || s["additionalProperties"] != false {
			t.Fatal(name, s)
		}
	}
	origin := schemas["NovelSourcePreviewV1"].(domain.Row)["properties"].(domain.Row)["origin"].(domain.Row)["oneOf"].([]domain.Row)
	if len(origin) != 2 || origin[0]["$ref"] != "#/components/schemas/NovelDocxImportOriginV1" || origin[1]["$ref"] != "#/components/schemas/NovelEpubImportOriginV1" {
		t.Fatal(origin)
	}
	docx := schemas["NovelDocxImportOriginV1"].(domain.Row)["properties"].(domain.Row)
	if docx["part"].(domain.Row)["const"] != "word/document.xml" || docx["extractorVersion"].(domain.Row)["const"] != "docx-main-text-v1" {
		t.Fatal(docx)
	}
	operation := paths["/projects/{projectID}/novel-source-preview"].(domain.Row)["post"].(domain.Row)
	security := operation["security"].([]domain.Row)
	if len(security) != 1 || security[0]["sessionCookie"] == nil {
		t.Fatal(security)
	}
	if !strings.Contains(operation["description"].(string), "including linear=no") || !strings.Contains(operation["description"].(string), "no partial preview") {
		t.Fatal("missing exact coverage boundary")
	}
}
