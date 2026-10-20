package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/media"
	"time"
)

type PaperExistingProgramRequest struct {
	Plan   domain.PaperExistingPlan `json:"plan"`
	Output domain.Row               `json:"output"`
}
type PaperExistingProgramResponse struct {
	PaperPlanDigest string `json:"paperPlanDigest"`
	RenderVersion   int    `json:"renderVersion"`
	PreviewKind     string `json:"previewKind"`
	Render          any    `json:"render"`
}

func (s *Server) registerPaperExisting(r chi.Router) {
	r.Post("/projects/{projectID}/paper-edits/existing/preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.PaperExistingRequest
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.PreviewPaperExisting(r.Context(), p, chi.URLParam(r, "projectID"), in)
		if a := s.textRevisionFreshReply(r); a != nil {
			fail(w, r, a)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Post("/projects/{projectID}/paper-edits/existing/undo-preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.PaperExistingUndoRequest
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.PreviewPaperExistingUndo(r.Context(), p, chi.URLParam(r, "projectID"), in)
		if a := s.textRevisionFreshReply(r); a != nil {
			fail(w, r, a)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/projects/{projectID}/paper-edits/existing/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.PaperExistingCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "commandID"))
		if a := s.textRevisionFreshReply(r); a != nil {
			fail(w, r, a)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Post("/projects/{projectID}/paper-edits/existing/program-plan", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in PaperExistingProgramRequest
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		if s.Media == nil {
			fail(w, r, domain.E("capability_unavailable", "节目预览服务尚未配置"))
			return
		}
		if len(in.Output) != 3 || in.Output["mode"] != "final" && in.Output["mode"] != "animatic" {
			fail(w, r, domain.E("invalid_argument", "候选输出需要明确 mode、width、height"))
			return
		}
		width, height := domain.Number(in.Output, "width"), domain.Number(in.Output, "height")
		if width != float64(int(width)) || height != float64(int(height)) || width < 1 || height < 1 || width > 4096 || height > 4096 {
			fail(w, r, domain.E("invalid_argument", "候选输出尺寸无效"))
			return
		}
		v, e := s.Media.CompilePaperExistingCandidate(r.Context(), p, chi.URLParam(r, "projectID"), in.Plan, media.Options{Mode: domain.String(in.Output, "mode"), Width: int(width), Height: int(height)})
		if a := s.textRevisionFreshReply(r); a != nil {
			fail(w, r, a)
			return
		}
		if e != nil {
			fail(w, r, renderPlanReadError(e))
			return
		}
		access := []domain.RenderAccess{}
		for _, source := range v.Sources {
			access = append(access, domain.RenderAccess{AssetID: source.AssetID, URL: "/api/v1/assets/" + source.AssetID + "/file"})
		}
		limits := any(media.PlanLimits)
		if plan, ok := v.Plan.(domain.RenderPlanV5); ok {
			limits = domain.RenderPlanLimitsV5{RenderPlanLimits: media.PlanLimits, MaxMotionSamples: plan.ExecutionProfile.MaxMotionSamples, MaxMotionGraphBytes: plan.ExecutionProfile.MaxMotionGraphBytes}
		}
		response := domain.Row{"scope": domain.RenderReadScope{WorkspaceID: p.WorkspaceID, UserID: p.UserID}, "checkedAt": time.Now().UTC().Format(time.RFC3339Nano), "plan": v.Plan, "access": access, "limits": limits}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, PaperExistingProgramResponse{in.Plan.Digest, v.Version, v.Kind, response})
	})
}
