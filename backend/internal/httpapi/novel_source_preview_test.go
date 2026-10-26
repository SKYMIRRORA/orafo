package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/novelimport"
)

const docxProject = "11111111-1111-4111-8111-111111111111"
const docxBranch = "22222222-2222-4222-8222-222222222222"
const docxScript = "33333333-3333-4333-8333-333333333333"

func docxFixture(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, value := range map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":         `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/document.xml":   `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>第一章 雨🎬</w:t></w:r></w:p><w:p><w:r><w:t>没有自动保存。</w:t></w:r></w:p></w:body></w:document>`,
	} {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(value)); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func docxRequest(t *testing.T, raw []byte, extra bool) *http.Request {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	p, _ := w.CreateFormFile("file", "书.docx")
	p.Write(raw)
	if extra {
		w.WriteField("hidden", "rejected")
	}
	w.Close()
	r := httptest.NewRequest("POST", "/projects/"+docxProject+"/novel-source-preview?branchId="+docxBranch+"&scriptId="+docxScript, &b)
	r.Header.Set("Content-Type", w.FormDataContentType())
	r.Header.Set("X-CSRF-Token", "csrf-docx")
	r.AddCookie(&http.Cookie{Name: "orafo_session", Value: "cookie-docx"})
	ss := data.Session{Token: "cookie-docx", CSRFToken: "csrf-docx", Principal: data.Principal{UserID: "44444444-4444-4444-8444-444444444444", WorkspaceID: "55555555-5555-4555-8555-555555555555", Role: "owner"}}
	route := chi.NewRouteContext()
	route.URLParams.Add("projectID", docxProject)
	return r.WithContext(context.WithValue(context.WithValue(r.Context(), sessionKey, ss), chi.RouteCtxKey, route))
}
func docxAllow(context.Context, data.Principal, string, string, string) error { return nil }
func docxFresh(*http.Request) error                                           { return nil }

func TestNovelDocxPreviewStatelessMultipartAndCurrentAuthorization(t *testing.T) {
	s := &Server{}
	raw := docxFixture(t)
	r := docxRequest(t, raw, false)
	w := httptest.NewRecorder()
	calls := 0
	authorize := func(ctx context.Context, p data.Principal, project, branch, script string) error {
		calls++
		if project != docxProject || branch != docxBranch || script != docxScript {
			t.Fatal("scope changed")
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("missing deadline")
		}
		return nil
	}
	s.serveNovelSourcePreview(w, r, authorize, docxFresh)
	if w.Code != 200 || calls != 2 || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal(w.Code, calls, w.Body.String())
	}
	var out novelPreviewResponse
	if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
		t.Fatal(e)
	}
	if out.SchemaVersion != 1 || out.Text != "第一章 雨🎬\n\n没有自动保存。" || out.Origin.OriginalStored || out.Origin.OriginalByteLength != len(raw) || len(out.Origin.Paragraphs) != 2 {
		t.Fatal(out)
	}
	for _, forbidden := range []string{"base64", "storageKey", "assetId", "runId", "provider", "rawXML"} {
		if strings.Contains(w.Body.String(), forbidden) {
			t.Fatal("unexpected persistence/provider field", forbidden)
		}
	}
}
func TestNovelDocxPreviewCookieCSRFAndStrictEnvelope(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*http.Request)
		extra  bool
		want   int
	}{
		{"anonymous", func(r *http.Request) { r.Header.Del("Cookie") }, false, 401},
		{"bearer", func(r *http.Request) { r.Header.Set("Authorization", "Bearer not-permitted") }, false, 403},
		{"csrf", func(r *http.Request) { r.Header.Set("X-CSRF-Token", "wrong") }, false, 403},
		{"duplicate-query", func(r *http.Request) { r.URL.RawQuery += "&branchId=" + docxBranch }, false, 400},
		{"unknown-query", func(r *http.Request) { r.URL.RawQuery += "&save=true" }, false, 400},
		{"multipart-extra", func(*http.Request) {}, true, 400},
		{"too-large-header", func(r *http.Request) { r.ContentLength = novelimport.MaxFileBytes + (64 << 10) + 1 }, false, 413},
		{"bad-package", func(r *http.Request) {}, false, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := docxFixture(t)
			if tc.name == "bad-package" {
				raw = []byte("not a zip")
			}
			r := docxRequest(t, raw, tc.extra)
			tc.change(r)
			w := httptest.NewRecorder()
			s := &Server{}
			s.serveNovelSourcePreview(w, r, docxAllow, docxFresh)
			if w.Code != tc.want || strings.Contains(w.Body.String(), "没有自动保存") {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
}
func TestNovelDocxPreviewRechecksRevocationCancellationAndThrottle(t *testing.T) {
	t.Run("revoked-before", func(t *testing.T) {
		w := httptest.NewRecorder()
		calls := 0
		(&Server{}).serveNovelSourcePreview(w, docxRequest(t, docxFixture(t), false), func(context.Context, data.Principal, string, string, string) error {
			calls++
			return domain.E("forbidden", "revoked")
		}, docxFresh)
		if w.Code != 403 || calls != 1 {
			t.Fatal(w.Code, calls)
		}
	})
	t.Run("revoked-after", func(t *testing.T) {
		w := httptest.NewRecorder()
		calls := 0
		(&Server{}).serveNovelSourcePreview(w, docxRequest(t, docxFixture(t), false), func(context.Context, data.Principal, string, string, string) error {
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
	t.Run("session-changed", func(t *testing.T) {
		w := httptest.NewRecorder()
		(&Server{}).serveNovelSourcePreview(w, docxRequest(t, docxFixture(t), false), docxAllow, func(*http.Request) error { return domain.E("unauthenticated", "session changed") })
		if w.Code != 401 || strings.Contains(w.Body.String(), "第一章") {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	t.Run("cancelled", func(t *testing.T) {
		r := docxRequest(t, docxFixture(t), false)
		ctx, cancel := context.WithCancel(r.Context())
		cancel()
		w := httptest.NewRecorder()
		(&Server{}).serveNovelSourcePreview(w, r.WithContext(ctx), docxAllow, docxFresh)
		if w.Code != 503 {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	t.Run("actor-rate", func(t *testing.T) {
		s := &Server{}
		for i := 0; i < 2; i++ {
			w := httptest.NewRecorder()
			s.serveNovelSourcePreview(w, docxRequest(t, docxFixture(t), false), docxAllow, docxFresh)
			want := 200
			if i == 1 {
				want = 429
			}
			if w.Code != want {
				t.Fatal(w.Code, w.Body.String())
			}
		}
	})
	t.Run("gate-bound", func(t *testing.T) {
		g := novelPreviewGate{}
		now := time.Now()
		release, ok := g.acquire("a", now)
		if !ok {
			t.Fatal("a denied")
		}
		release2, ok := g.acquire("b", now)
		if !ok {
			t.Fatal("b denied")
		}
		if _, ok = g.acquire("c", now); ok {
			t.Fatal("unbounded inflation")
		}
		release()
		release2()
		if _, ok = g.acquire("a", now); ok {
			t.Fatal("missing rate limit")
		}
		release, ok = g.acquire("a", now.Add(3*time.Second))
		if !ok {
			t.Fatal("expired throttle stuck")
		}
		release()
	})
}

type docxBlockedBody struct {
	closed chan struct{}
	once   sync.Once
}

func (b *docxBlockedBody) Read([]byte) (int, error) { <-b.closed; return 0, io.ErrClosedPipe }
func (b *docxBlockedBody) Close() error             { b.once.Do(func() { close(b.closed) }); return nil }
func TestNovelDocxPreviewCancelsBlockedUploadAndRejectsTransportAliases(t *testing.T) {
	t.Run("blocked-body", func(t *testing.T) {
		r := docxRequest(t, docxFixture(t), false)
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Millisecond)
		defer cancel()
		r = r.WithContext(ctx)
		r.Body = &docxBlockedBody{closed: make(chan struct{})}
		w := httptest.NewRecorder()
		started := time.Now()
		s := &Server{}
		s.serveNovelSourcePreview(w, r, docxAllow, docxFresh)
		if w.Code != 503 || time.Since(started) > time.Second || s.novelPreviewGate.active != 0 {
			t.Fatal(w.Code, w.Body.String(), time.Since(started), s.novelPreviewGate.active)
		}
	})
	t.Run("mixed-content-type", func(t *testing.T) {
		r := docxRequest(t, docxFixture(t), false)
		r.Header.Set("Content-Type", strings.Replace(r.Header.Get("Content-Type"), "multipart/form-data", "multipart/mixed", 1))
		w := httptest.NewRecorder()
		(&Server{}).serveNovelSourcePreview(w, r, docxAllow, docxFresh)
		if w.Code != 400 {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	t.Run("actual-file-bytes", func(t *testing.T) {
		r := docxRequest(t, make([]byte, novelimport.MaxFileBytes+1), false)
		r.ContentLength = -1
		w := httptest.NewRecorder()
		(&Server{}).serveNovelSourcePreview(w, r, docxAllow, docxFresh)
		if w.Code != 413 {
			t.Fatal(w.Code, w.Body.String())
		}
	})
}

func TestNovelDocxPreviewNativeHTTPDeadlineInterruptsSlowBody(t *testing.T) {
	prototype := docxRequest(t, docxFixture(t), false)
	ss, _ := Session(prototype)
	route := chi.RouteContext(prototype.Context())
	s := &Server{}
	native := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Millisecond)
		defer cancel()
		ctx = context.WithValue(ctx, sessionKey, ss)
		ctx = context.WithValue(ctx, chi.RouteCtxKey, route)
		s.serveNovelSourcePreview(w, r.WithContext(ctx), docxAllow, docxFresh)
	}))
	defer native.Close()
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	go func() { writer.Write([]byte("--")) }()
	req, e := http.NewRequest("POST", native.URL+prototype.URL.String(), reader)
	if e != nil {
		t.Fatal(e)
	}
	req.Header = prototype.Header.Clone()
	started := time.Now()
	client := native.Client()
	client.Timeout = time.Second
	res, e := client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 503 || time.Since(started) > time.Second || bytes.Contains(body, []byte("第一章")) {
		t.Fatal(res.StatusCode, string(body), time.Since(started))
	}
}
