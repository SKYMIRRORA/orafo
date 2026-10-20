package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
)

func (s *Server) registerStoryMethodReopen(r chi.Router) {
	storyMethodPOST(s, r, "structure-reopen-preview", func(in domain.StoryMethodReopenRequestV1) string { return in.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in domain.StoryMethodReopenRequestV1) (any, error) {
		return s.Store.PreviewStoryMethodReopen(ctx, p, sc.ProjectID, in)
	})
	storyMethodPOST(s, r, "structure-reopens", func(in domain.ExecuteStoryMethodReopenV1) string { return in.Plan.Request.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in domain.ExecuteStoryMethodReopenV1) (any, error) {
		return s.Store.ExecuteStoryMethodReopen(ctx, p, sc.ProjectID, in)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}/structure-reopens/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		v, e := s.Store.StoryMethodReopenReceipt(s.storyOutlineContext(r.Context()), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID"))
		s.storyMethodHTTPResponse(w, r, v, e)
	})
}
