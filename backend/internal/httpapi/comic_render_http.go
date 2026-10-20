package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"orafo/internal/comicrender"
	"orafo/internal/domain"
)

type comicRuntime struct {
	renderer comicrender.Renderer
	digest   string
	busy     chan struct{}
}

// Both fields are deployment configuration, never accepted from request JSON.
// Empty config preserves legacy behavior and honestly reports unavailable.
func (s *Server) ConfigureComicRenderer(ctx context.Context, directory, digest string) error {
	if directory == "" && digest == "" {
		return nil
	}
	if !filepath.IsAbs(directory) || !domain.ValidSHA256(digest) {
		return domain.E("dependency_unavailable", "漫画渲染器需要固定目录与profile摘要")
	}
	r := comicrender.Renderer{NodePath: "/usr/local/bin/node", Directory: directory}
	p, e := r.Profile(ctx)
	if e != nil {
		return e
	}
	if p.Digest != digest {
		return domain.E("dependency_unavailable", "漫画渲染器与部署固定摘要不符")
	}
	s.ComicRenderer = &comicRuntime{renderer: r, digest: digest, busy: make(chan struct{}, 1)}
	return nil
}
func (s *Server) comicProfile(ctx context.Context) (comicrender.Profile, error) {
	if s.ComicRenderer == nil {
		return comicrender.Profile{}, domain.E("dependency_unavailable", "本环境尚未配置固定漫画渲染器")
	}
	p, e := s.ComicRenderer.renderer.Profile(ctx)
	if e != nil {
		return p, domain.E("dependency_unavailable", "固定漫画渲染依赖暂不可核验")
	}
	if p.Digest != s.ComicRenderer.digest {
		return p, domain.E("dependency_unavailable", "固定漫画渲染依赖已变化")
	}
	return p, nil
}
func comicRenderFailure(w http.ResponseWriter, r *http.Request, e error) {
	var d *domain.Error
	if !errors.As(e, &d) {
		if errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) {
			e = domain.E("comic_render_cancelled", "本次下载合成已中止，未登记作品或外部调用")
		} else {
			e = domain.E("dependency_unavailable", "漫画原件或合成结果暂不可核验，请保留原参数")
		}
		errors.As(e, &d)
	}
	status := 0
	switch d.Code {
	case "comic_source_changed":
		status = 409
	case "comic_source_limit", "comic_package_limit", "comic_render_budget_exceeded":
		status = 413
	case "comic_render_cancelled":
		status = 408
	case "comic_font_unavailable", "comic_render_failed", "comic_source_unsupported":
		status = 422
	}
	if status == 0 {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, status, d)
}
func (s *Server) registerComicRender(r chi.Router) {
	r.Post("/projects/{projectID}/comic/render-source", s.comicRenderSource)
	r.Post("/projects/{projectID}/comic/render-package", s.comicRenderPackage)
}
func (s *Server) comicRenderSource(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var in domain.ComicRenderSourceRequestV1
	if e := decode(w, r, &in); e != nil {
		fail(w, r, e)
		return
	}
	if e := in.Validate(); e != nil {
		fail(w, r, e)
		return
	}
	m, e := s.Store.ResolveComicRenderMaterial(r.Context(), p, chi.URLParam(r, "projectID"), in.BranchID, in.PageID)
	if e != nil {
		comicRenderFailure(w, r, e)
		return
	}
	availability := domain.ComicRenderAvailabilityV1{Ready: false, Code: "COMIC_RENDERER_UNAVAILABLE", FontFamilies: []string{}}
	if profile, e := s.comicProfile(r.Context()); e == nil {
		availability = domain.ComicRenderAvailabilityV1{Ready: true, Code: "COMIC_RENDERER_READY", ProfileDigest: profile.Digest, RendererVersion: profile.RendererVersion, FontFamilies: []string{"sans-serif", "serif", "Noto Sans CJK SC", "Noto Serif CJK SC"}}
	}
	if e = s.textRevisionFreshReply(r); e != nil {
		fail(w, r, e)
		return
	}
	if e = s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, 200, domain.ComicRenderSourceReplyV1{SchemaVersion: 1, Kind: "comic-render-source-reply", Source: m.Source, SnapshotSHA256: m.Summary.SnapshotSHA256, Budget: domain.ComicRenderBudgetV1{MaxWallSeconds: 90, MaxTotalPixels: 128000000, MaxInputBytes: 100 << 20, MaxOutputBytes: 100 << 20, MaxPackageBytes: 256 << 20, ProviderOperations: 0}, Renderer: availability})
}
func (s *Server) comicRenderPackage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	p, _ := Principal(r)
	var in domain.ComicRenderPackageRequestV1
	if e := decode(w, r, &in); e != nil {
		fail(w, r, e)
		return
	}
	if e := in.Validate(); e != nil {
		fail(w, r, e)
		return
	}
	// Current project authority is checked before reporting environment details.
	if e := s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); e != nil {
		fail(w, r, e)
		return
	}
	if s.ComicRenderer == nil {
		fail(w, r, domain.E("dependency_unavailable", "本环境尚未配置固定漫画渲染器"))
		return
	}
	select {
	case s.ComicRenderer.busy <- struct{}{}:
		defer func() { <-s.ComicRenderer.busy }()
	default:
		fail(w, r, domain.E("rate_limited", "已有漫画页面正在合成，请保留原参数稍后下载"))
		return
	}
	profile, e := s.comicProfile(r.Context())
	if e != nil {
		comicRenderFailure(w, r, e)
		return
	}
	if profile.Digest != in.ProfileDigest {
		comicRenderFailure(w, r, domain.E("comic_source_changed", "原渲染profile已变化，请重新核对"))
		return
	}
	pack, e := s.PrepareComicPackage(r.Context(), p, ComicPackageRequest{RenderID: in.RenderID, ProjectID: chi.URLParam(r, "projectID"), BranchID: in.BranchID, PageID: in.PageID, SourceDigest: in.SourceDigest, SnapshotSHA256: in.SnapshotSHA256, Profile: profile}, s.ComicRenderer.renderer)
	if e != nil {
		comicRenderFailure(w, r, e)
		return
	}
	defer os.Remove(pack.File.Name())
	defer pack.File.Close()
	if e = s.textRevisionFreshReply(r); e != nil {
		fail(w, r, e)
		return
	}
	if e = s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="comic-page.orafo-package.zip"`)
	w.Header().Set("Content-Length", strconv.FormatInt(pack.Bytes, 10))
	w.Header().Set("X-ORAFO-Package-SHA256", pack.SHA256)
	w.Header().Set("X-ORAFO-Source-Digest", in.SourceDigest)
	w.Header().Set("X-ORAFO-Render-Id", in.RenderID)
	w.WriteHeader(http.StatusOK)
	io.Copy(w, pack.File)
}
