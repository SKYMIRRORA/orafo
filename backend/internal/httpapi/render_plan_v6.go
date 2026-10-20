package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/media"
	"strconv"
	"time"
)

func (s *Server) readRenderPlanV6(w http.ResponseWriter, r *http.Request) {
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
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	_, v, e := s.Media.CompileV6(ctx, p, chi.URLParam(r, "projectID"), q.Get("branchId"), opt)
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
	respond(w, 200, domain.RenderPlanResponseV6{Scope: domain.RenderReadScope{WorkspaceID: p.WorkspaceID, UserID: p.UserID}, CheckedAt: time.Now().UTC().Format(time.RFC3339Nano), Plan: v, Access: access, Limits: domain.RenderPlanLimitsV6{RenderPlanLimitsV5: domain.RenderPlanLimitsV5{RenderPlanLimits: media.PlanLimits, MaxMotionSamples: v.ExecutionProfile.MaxMotionSamples, MaxMotionGraphBytes: v.ExecutionProfile.MaxMotionGraphBytes}, MaxGraphics: 32}})
}
