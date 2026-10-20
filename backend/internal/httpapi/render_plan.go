package httpapi

import (
	"context"
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/url"
	"orafo/internal/domain"
	"orafo/internal/media"
	"strconv"
	"time"
)

func renderPlanReadError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return domain.E("render_plan_unavailable", "计划读取超过预算，没有返回部分计划")
	}
	return err
}
func (s *Server) registerRenderPlan(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "private, no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Use(s.authenticate)
		r.Get("/projects/{projectID}/render-plan", s.readRenderPlan)
		base := "/projects/{projectID}/render-preview/audio"
		r.Post(base+"/prepare", s.prepareRenderAudio)
		r.Get(base+"/tickets/{ticketID}", s.readRenderAudio)
		r.Delete(base+"/tickets/{ticketID}", s.cancelRenderAudio)
		r.Get(base+"/requests/{requestID}", s.readRenderAudio)
		r.Delete(base+"/requests/{requestID}", s.cancelRenderAudio)
		r.Get(base+"/tickets/{ticketID}/file", s.renderAudioFile)
	})
}
func renderQuery(r *http.Request, plan bool) (url.Values, error) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		return nil, domain.E("invalid_argument", "计划查询编码无效")
	}
	for k, v := range q {
		allowed := k == "branchId"
		if plan {
			allowed = allowed || k == "mode" || k == "width" || k == "height" || k == "projectRevision" || k == "branchHeadRevision" || k == "timelineRevision"
		}
		if len(v) != 1 || !allowed {
			return nil, domain.E("invalid_argument", "计划查询参数未知或重复")
		}
	}
	if !domain.ValidID(q.Get("branchId")) {
		return nil, domain.E("invalid_argument", "计划必须指定准确方案")
	}
	return q, nil
}
func (s *Server) readRenderPlan(w http.ResponseWriter, r *http.Request) {
	q, e := renderQuery(r, true)
	if e != nil {
		fail(w, r, e)
		return
	}
	opt := media.Options{Mode: q.Get("mode"), Width: 1280, Height: 720}
	if opt.Mode == "" {
		opt.Mode = "final"
	}
	for k, dst := range map[string]*int{"width": &opt.Width, "height": &opt.Height} {
		if q.Has(k) {
			*dst, e = strconv.Atoi(q.Get(k))
			if e != nil {
				fail(w, r, domain.E("invalid_argument", "计划尺寸无效"))
				return
			}
		}
	}
	expected := map[string]int64{}
	for _, k := range []string{"projectRevision", "branchHeadRevision", "timelineRevision"} {
		if q.Has(k) {
			n, er := strconv.ParseInt(q.Get(k), 10, 64)
			if er != nil || n < 1 {
				fail(w, r, domain.E("invalid_argument", "计划修订无效"))
				return
			}
			expected[k] = n
		}
	}
	p, _ := Principal(r)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	_, v, e := s.Media.Compile(ctx, p, chi.URLParam(r, "projectID"), q.Get("branchId"), opt)
	if e != nil {
		fail(w, r, renderPlanReadError(e))
		return
	}
	for k, n := range map[string]int64{"projectRevision": v.Scope.ProjectRevision, "branchHeadRevision": v.Scope.BranchHeadRevision, "timelineRevision": v.Scope.TimelineRevision} {
		if want, ok := expected[k]; ok && want != n {
			fail(w, r, domain.E("render_plan_changed", "作品修订已变化，未返回另一份计划"))
			return
		}
	}
	access := []domain.RenderAccess{}
	for _, a := range v.Sources {
		access = append(access, domain.RenderAccess{AssetID: a.AssetID, URL: "/api/v1/assets/" + a.AssetID + "/file"})
	}
	respond(w, 200, domain.RenderPlanResponse{Scope: domain.RenderReadScope{WorkspaceID: p.WorkspaceID, UserID: p.UserID}, CheckedAt: time.Now().UTC().Format(time.RFC3339Nano), Plan: v, Access: access, Limits: media.PlanLimits})
}
func (s *Server) prepareRenderAudio(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		fail(w, r, domain.E("invalid_argument", "准备参数应位于请求正文"))
		return
	}
	var b struct {
		BranchID   string `json:"branchId"`
		PlanDigest string `json:"planDigest"`
		RequestID  string `json:"requestId"`
	}
	if e := decode(w, r, &b); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	v, e := s.Media.Preview.Prepare(ctx, p, chi.URLParam(r, "projectID"), b.BranchID, b.PlanDigest, b.RequestID)
	if e != nil {
		fail(w, r, renderPlanReadError(e))
		return
	}
	status := 200
	if v.Status == "preparing" {
		status = 202
	}
	respond(w, status, v)
}
func renderTicket(r *http.Request) (string, bool, error) {
	id, request := chi.URLParam(r, "ticketID"), false
	if id == "" {
		id, request = chi.URLParam(r, "requestID"), true
	}
	if !domain.ValidID(id) {
		return "", false, domain.E("invalid_argument", "预览身份无效")
	}
	return id, request, nil
}
func (s *Server) readRenderAudio(w http.ResponseWriter, r *http.Request) {
	s.renderAudioStatus(w, r, false)
}
func (s *Server) cancelRenderAudio(w http.ResponseWriter, r *http.Request) {
	s.renderAudioStatus(w, r, true)
}
func (s *Server) renderAudioStatus(w http.ResponseWriter, r *http.Request, cancelInterest bool) {
	q, e := renderQuery(r, false)
	if e != nil {
		fail(w, r, e)
		return
	}
	id, byRequest, e := renderTicket(r)
	if e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	ctx, done := context.WithTimeout(r.Context(), 5*time.Second)
	defer done()
	var v domain.AudioPreviewResponse
	if cancelInterest {
		v, e = s.Media.Preview.Cancel(ctx, p, chi.URLParam(r, "projectID"), q.Get("branchId"), id, byRequest)
	} else {
		v, e = s.Media.Preview.Read(ctx, p, chi.URLParam(r, "projectID"), q.Get("branchId"), id, byRequest)
	}
	if e != nil {
		fail(w, r, renderPlanReadError(e))
		return
	}
	respond(w, 200, v)
}
func (s *Server) renderAudioFile(w http.ResponseWriter, r *http.Request) {
	q, e := renderQuery(r, false)
	if e != nil {
		fail(w, r, e)
		return
	}
	id, _, e := renderTicket(r)
	if e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	f, v, e := s.Media.Preview.File(ctx, p, chi.URLParam(r, "projectID"), q.Get("branchId"), id)
	if e != nil {
		fail(w, r, renderPlanReadError(e))
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "audio/mp4")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("ETag", strconv.Quote(v.Proxy.SHA256))
	// Conditional and Range requests receive the same current checks before serving.
	http.ServeContent(w, r, "program-audio.m4a", time.Time{}, f)
}
