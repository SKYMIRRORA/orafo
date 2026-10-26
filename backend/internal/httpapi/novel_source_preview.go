package httpapi

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/novelimport"
)

type novelPreviewScope struct {
	ProjectID string `json:"projectId"`
	BranchID  string `json:"branchId"`
	ScriptID  string `json:"scriptId"`
}
type novelPreviewResponse struct {
	SchemaVersion int                `json:"schemaVersion"`
	Scope         novelPreviewScope  `json:"scope"`
	Text          string             `json:"text"`
	Origin        novelimport.Origin `json:"origin"`
}
type novelEPUBPreviewResponse struct {
	SchemaVersion int                    `json:"schemaVersion"`
	Scope         novelPreviewScope      `json:"scope"`
	Text          string                 `json:"text"`
	Origin        novelimport.EPUBOrigin `json:"origin"`
}

// Bounded in-process admission: at most two inflations and one request per
// actor/workspace every two seconds. Restart resets this non-durable throttle.
// No file bytes, credentials or private content enter the limiter.
type novelPreviewGate struct {
	mu     sync.Mutex
	active int
	next   map[string]time.Time
}

func (g *novelPreviewGate) acquire(key string, now time.Time) (func(), bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.next == nil {
		g.next = map[string]time.Time{}
	}
	for id, until := range g.next {
		if !until.After(now) {
			delete(g.next, id)
		}
	}
	if g.active >= 2 || len(g.next) >= 1024 || g.next[key].After(now) {
		return nil, false
	}
	g.next[key] = now.Add(2 * time.Second)
	g.active++
	return func() { g.mu.Lock(); g.active--; g.mu.Unlock() }, true
}
func (s *Server) registerNovelSourcePreview(r chi.Router) {
	r.Post("/projects/{projectID}/novel-source-preview", s.novelSourcePreview)
}

func novelPreviewCookie(r *http.Request) error {
	ss, ok := Session(r)
	if !ok {
		return domain.E("unauthenticated", "请先登录当前 ORAFO 服务")
	}
	if r.Header.Get("Authorization") != "" || ss.Principal.TokenScope != "" {
		return domain.E("forbidden", "原著文件预览仅支持当前浏览器登录会话")
	}
	c, e := r.Cookie("orafo_session")
	if e != nil || c.Value == "" || c.Value != ss.Token {
		return domain.E("unauthenticated", "请使用当前浏览器登录会话")
	}
	if ss.CSRFToken == "" || subtle.ConstantTimeCompare([]byte(ss.CSRFToken), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
		return domain.E("csrf_failed", "请求缺少有效 CSRF token")
	}
	return nil
}

func (s *Server) novelSourcePreview(w http.ResponseWriter, r *http.Request) {
	s.serveNovelSourcePreview(w, r, s.Store.AuthorizeNovelSourcePreview, s.textRevisionFreshReply)
}

// The injected functions allow pure httptest to exercise transport/admission;
// production always supplies the persistent current-scope authorizer above.
func (s *Server) serveNovelSourcePreview(w http.ResponseWriter, r *http.Request, authorize func(context.Context, data.Principal, string, string, string) error, fresh func(*http.Request) error) {
	w.Header().Set("Cache-Control", "private, no-store")
	if e := novelPreviewCookie(r); e != nil {
		fail(w, r, e)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	// A context alone cannot interrupt a blocked net/http request-body Read.
	// The native HTTP transport deadline also bounds a slow multipart sender;
	// in-memory ResponseRecorders have no socket deadline to set.
	readControl := http.NewResponseController(w)
	if deadline, ok := ctx.Deadline(); ok {
		if err := readControl.SetReadDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
			fail(w, r, domain.E("dependency_unavailable", "无法建立原著文件上传读取时限"))
			return
		}
		defer readControl.SetReadDeadline(time.Time{})
	}
	p, _ := Principal(r)
	q, e := url.ParseQuery(r.URL.RawQuery)
	scope := novelPreviewScope{chi.URLParam(r, "projectID"), q.Get("branchId"), q.Get("scriptId")}
	if e != nil || len(q) != 2 || len(q["branchId"]) != 1 || len(q["scriptId"]) != 1 || !domain.ValidID(scope.ProjectID) || !domain.ValidID(scope.BranchID) || !domain.ValidID(scope.ScriptID) {
		fail(w, r, domain.E("invalid_argument", "仅接受当前 branchId 与 scriptId 各一次"))
		return
	}
	if e = authorize(ctx, p, scope.ProjectID, scope.BranchID, scope.ScriptID); e != nil {
		fail(w, r, e)
		return
	}
	release, ok := s.novelPreviewGate.acquire(p.WorkspaceID+":"+p.UserID, time.Now())
	if !ok {
		w.Header().Set("Retry-After", "2")
		fail(w, r, domain.E("rate_limited", "原著文件解析繁忙，请稍后再选；旧预览保持不变"))
		return
	}
	defer release()
	const overhead = 64 << 10
	if r.ContentLength > novelimport.MaxFileBytes+overhead {
		fail(w, r, domain.E("file_too_large", "原著文件超过 8 MiB；没有导入或截断"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, novelimport.MaxFileBytes+overhead)
	defer r.Body.Close()
	stopClosing := context.AfterFunc(ctx, func() { r.Body.Close() })
	defer stopClosing()
	mediaType, framing, framingErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if framingErr != nil || mediaType != "multipart/form-data" || framing["boundary"] == "" || len(framing) != 1 {
		fail(w, r, domain.E("invalid_argument", "仅接受 multipart/form-data 与单个 DOCX 或 EPUB file"))
		return
	}
	reader, err := r.MultipartReader()
	if err != nil {
		fail(w, r, domain.E("invalid_argument", "必须上传单个 DOCX 或 EPUB file 分段"))
		return
	}
	part, err := reader.NextPart()
	if err != nil {
		novelPreviewReadError(w, r, err)
		return
	}
	_, params, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
	name := params["filename"]
	if err != nil || part.FormName() != "file" || name == "" || !novelimport.ValidName(name) && !novelimport.ValidEPUBName(name) || len(part.Header) > 2 || part.Header.Get("Content-Transfer-Encoding") != "" {
		part.Close()
		fail(w, r, domain.E("invalid_argument", "仅支持单个 DOCX 主正文或无 CSS 依赖的纯文字 EPUB 文件"))
		return
	}
	raw, err := io.ReadAll(io.LimitReader(novelPreviewContextReader{ctx, part}, novelimport.MaxFileBytes+1))
	part.Close()
	if err != nil {
		novelPreviewReadError(w, r, err)
		return
	}
	if len(raw) > novelimport.MaxFileBytes {
		fail(w, r, domain.E("file_too_large", "原著文件超过 8 MiB；没有导入或截断"))
		return
	}
	if extra, err := reader.NextPart(); err != io.EOF {
		if extra != nil {
			extra.Close()
		}
		if err != nil {
			novelPreviewReadError(w, r, err)
		} else {
			fail(w, r, domain.E("invalid_argument", "只接受一个 file，不接受其他字段或重复文件"))
		}
		return
	}
	var response any
	if novelimport.ValidEPUBName(name) {
		var out novelimport.EPUBPreview
		out, err = novelimport.ParseEPUB(ctx, raw, name)
		response = novelEPUBPreviewResponse{1, scope, out.Text, out.Origin}
	} else {
		var out novelimport.Preview
		out, err = novelimport.Parse(ctx, raw, name)
		response = novelPreviewResponse{1, scope, out.Text, out.Origin}
	}
	if err != nil {
		novelPreviewReadError(w, r, err)
		return
	}
	if err = authorize(ctx, p, scope.ProjectID, scope.BranchID, scope.ScriptID); err == nil {
		err = fresh(r)
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	if ctx.Err() != nil {
		novelPreviewReadError(w, r, ctx.Err())
		return
	}
	respond(w, 200, response)
}

type novelPreviewContextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r novelPreviewContextReader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.r.Read(p)
}
func novelPreviewReadError(w http.ResponseWriter, r *http.Request, e error) {
	var limit *http.MaxBytesError
	if r.Context().Err() != nil {
		e = r.Context().Err()
	}
	if errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) {
		e = domain.E("dependency_unavailable", "原著文件解析已取消或超时；旧预览保持不变")
	} else if errors.As(e, &limit) {
		e = domain.E("file_too_large", "上传超过文件与分段字节上限")
	} else {
		var de *domain.Error
		if !errors.As(e, &de) {
			e = domain.E("invalid_argument", "原著文件或上传分段损坏；旧预览保持不变")
		}
	}
	fail(w, r, e)
}
