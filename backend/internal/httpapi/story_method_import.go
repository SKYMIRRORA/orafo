package httpapi

import (
	"context"
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
)

func (s *Server) storyMethodImportRoutes(r chi.Router) {
	storyMethodPOST(s, r, "candidate-import-options", func(in domain.StoryMethodImportOptionsRequestV1) string { return in.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in domain.StoryMethodImportOptionsRequestV1) (any, error) {
		return s.DomainMethods.StoryMethodImportOptions(ctx, sc, in)
	})
	storyMethodPOST(s, r, "candidate-import-check", func(in domain.StoryMethodImportRequestV1) string { return in.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in domain.StoryMethodImportRequestV1) (any, error) {
		return s.DomainMethods.CheckStoryMethodImport(ctx, sc, in)
	})
	storyMethodPOST(s, r, "candidate-imports", func(in domain.AcceptStoryMethodImportV1) string { return in.Request.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in domain.AcceptStoryMethodImportV1) (any, error) {
		return s.DomainMethods.AcceptStoryMethodImport(ctx, sc, in)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}/imports/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method runtime unavailable"))
			return
		}
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
		v, e := s.DomainMethods.Repo.StoryMethodImportReceipt(s.storyOutlineContext(r.Context()), sc, chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID"))
		s.storyMethodHTTPResponse(w, r, v, e)
	})
}
