package harness

import (
	"fmt"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
)

func (s *Service) experimentScope(r *http.Request, project string) (Scope, error) {
	ws, actor, e := s.access(r, project)
	return Scope{WorkspaceID: ws, ProjectID: project, ActorID: actor}, e
}
func experimentSummary(exp PromptExperiment) map[string]any {
	counts := map[State]int{}
	for _, sample := range exp.Samples {
		counts[sample.State]++
	}
	// There is no A/B mapping, result identifier or child Run in this projection.
	return map[string]any{"id": exp.ID, "planId": exp.PlanID, "revision": exp.Revision, "stopped": exp.Stopped, "question": exp.Question, "rubric": exp.Rubric, "baselineRevision": exp.BaselineRevision, "candidateRevision": exp.CandidateRevision, "requestLimit": exp.RequestLimit, "outputTokenLimit": exp.OutputTokenLimit, "costStatus": exp.CostStatus, "counts": counts, "createdAt": exp.CreatedAt}
}
func (s *Service) experimentRoutes(router chi.Router) {
	router.Post("/experiments/transfers", func(w http.ResponseWriter, r *http.Request) {
		var in ExperimentTransfer
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		scope, e := s.experimentScope(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		if _, _, e = s.access(r, in.TargetProjectID); e != nil {
			writeError(w, e)
			return
		}
		out, e := s.AcceptExperimentTransfer(r.Context(), scope, in)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 202, out)
	})
	router.Get("/experiments", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.experimentScope(r, r.URL.Query().Get("projectId"))
		if e != nil {
			writeError(w, e)
			return
		}
		experiments, e := s.Repo.Experiments(r.Context(), scope)
		if e != nil {
			writeError(w, e)
			return
		}
		out := []any{}
		for _, exp := range experiments {
			out = append(out, experimentSummary(exp))
		}
		writeJSON(w, 200, map[string]any{"experiments": out})
	})
	router.Post("/experiments/plans", func(w http.ResponseWriter, r *http.Request) {
		var in ExperimentPrepare
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		scope, e := s.experimentScope(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.PrepareExperiment(r.Context(), scope, in)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Get("/experiments/plans/{planID}", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.experimentScope(r, r.URL.Query().Get("projectId"))
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.ExperimentPlan(r.Context(), scope.WorkspaceID, scope.ProjectID, chi.URLParam(r, "planID"))
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Post("/experiments/accept", func(w http.ResponseWriter, r *http.Request) {
		var in ExperimentAccept
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		scope, e := s.experimentScope(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.AcceptExperiment(r.Context(), scope, in)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 202, out)
	})
	router.Get("/experiments/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.experimentScope(r, r.URL.Query().Get("projectId"))
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.ExperimentReceipt(r.Context(), scope, chi.URLParam(r, "commandID"))
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Get("/experiments/{experimentID}", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.experimentScope(r, r.URL.Query().Get("projectId"))
		if e != nil {
			writeError(w, e)
			return
		}
		exp, e := s.Repo.Experiment(r.Context(), scope, chi.URLParam(r, "experimentID"))
		if e != nil {
			writeError(w, e)
			return
		}
		plan, e := s.Repo.ExperimentPlan(r.Context(), scope.WorkspaceID, scope.ProjectID, exp.PlanID)
		if e != nil {
			writeError(w, e)
			return
		}
		reviews, e := s.Repo.experimentReviewIDs(r.Context(), scope, exp.ID)
		if e != nil {
			writeError(w, e)
			return
		}
		out := experimentSummary(exp)
		out["inputs"] = plan.Request.Cases
		out["repetitions"] = plan.Request.Repetitions
		out["reviews"] = reviews
		writeJSON(w, 200, out)
	})
	router.Post("/experiments/stop", func(w http.ResponseWriter, r *http.Request) {
		var in ExperimentStop
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		scope, e := s.experimentScope(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.StopExperiment(r.Context(), scope, in)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 202, out)
	})
	router.Post("/experiments/reviews/commands", func(w http.ResponseWriter, r *http.Request) {
		var in ExperimentReviewCommand
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		scope, e := s.experimentScope(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.ExecuteExperimentReview(r.Context(), scope, in)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Get("/experiments/{experimentID}/reviews/{reviewID}", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.experimentScope(r, r.URL.Query().Get("projectId"))
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.ExperimentReview(r.Context(), scope, chi.URLParam(r, "experimentID"), chi.URLParam(r, "reviewID"))
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Get("/experiments/{experimentID}/reviews/{reviewID}/outputs/{label}/file", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.experimentScope(r, r.URL.Query().Get("projectId"))
		if e != nil {
			writeError(w, e)
			return
		}
		label := chi.URLParam(r, "label")
		if label != "A" && label != "B" {
			writeError(w, &RuntimeError{"EXPERIMENT_RESULT_REQUIRED", "选择本会话的一份实际结果"})
			return
		}
		expID, reviewID := chi.URLParam(r, "experimentID"), chi.URLParam(r, "reviewID")
		view, e := s.Repo.ExperimentReview(r.Context(), scope, expID, reviewID)
		if e != nil {
			writeError(w, e)
			return
		}
		var content string
		for _, out := range view.Outputs {
			if out.Label == label {
				content = out.Text
			}
		}
		if content == "" {
			writeError(w, &RuntimeError{"EXPERIMENT_RESULT_UNAVAILABLE", "此样本尚无可下载文字结果"})
			return
		}
		_, e = s.Repo.Pool.Exec(r.Context(), `INSERT INTO runtime_prompt_experiment_audit(experiment_id,actor_id,kind,payload) VALUES($1,$2,'result.download',$3)`, expID, scope.ActorID, marshal(map[string]any{"reviewId": reviewID, "label": label, "blind": view.Blind}))
		if e != nil {
			writeError(w, e)
			return
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="experiment-result-%s.md"`, label))
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Length", strconv.Itoa(len([]byte(content))))
		w.WriteHeader(200)
		_, _ = w.Write([]byte(content))
	})
}
