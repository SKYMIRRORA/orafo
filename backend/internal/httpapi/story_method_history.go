package httpapi

import (
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"strconv"
)

func (s *Server) registerStoryMethodHistory(r chi.Router) {
	r.Get("/projects/{projectID}/story-method/invocations", func(w http.ResponseWriter, r *http.Request) {
		sc, limit, revision, e := storyHistoryHTTPQuery(r)
		_ = revision
		if e != nil {
			storyMethodHTTPError(w, r, e)
			return
		}
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method unavailable"))
			return
		}
		v, e := s.DomainMethods.Repo.StoryMethodHistory(s.storyOutlineContext(r.Context()), sc, r.URL.Query().Get("cursor"), limit)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}/records", func(w http.ResponseWriter, r *http.Request) {
		sc, limit, revision, e := storyHistoryHTTPQuery(r)
		if e != nil {
			storyMethodHTTPError(w, r, e)
			return
		}
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method unavailable"))
			return
		}
		v, e := s.DomainMethods.Repo.StoryMethodRecords(s.storyOutlineContext(r.Context()), sc, chi.URLParam(r, "invocationID"), r.URL.Query().Get("cursor"), revision, limit)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
	r.Post("/projects/{projectID}/story-method/invocations/{invocationID}/endings", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method unavailable"))
			return
		}
		var in harness.StoryMethodEndingRequestV1
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: in.BranchID}
		v, e := s.DomainMethods.Repo.EndStoryMethod(s.storyOutlineContext(r.Context()), sc, chi.URLParam(r, "invocationID"), in)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}/endings/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		sc, _, _, e := storyHistoryHTTPQuery(r)
		if e != nil {
			storyMethodHTTPError(w, r, e)
			return
		}
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method unavailable"))
			return
		}
		v, e := s.DomainMethods.Repo.StoryMethodEndingReceipt(s.storyOutlineContext(r.Context()), sc, chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID"))
		s.storyMethodHTTPResponse(w, r, v, e)
	})
}
func storyHistoryHTTPQuery(r *http.Request) (harness.Scope, int, int64, error) {
	p, _ := Principal(r)
	q := r.URL.Query()
	sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
	bad := func() (harness.Scope, int, int64, error) {
		return sc, 0, 0, domain.E("invalid_argument", "历史读取参数不完整或不受支持")
	}
	for k, v := range q {
		if len(v) != 1 || (k != "branchId" && k != "cursor" && k != "limit" && k != "expectedRevision") {
			return bad()
		}
	}
	if !domain.ValidProjectRecipeID(sc.BranchID) || len(q.Get("cursor")) > 4096 {
		return bad()
	}
	limit := 20
	revision := int64(0)
	var e error
	if q.Has("limit") {
		limit, e = strconv.Atoi(q.Get("limit"))
		if e != nil || limit < 1 || limit > 50 {
			return bad()
		}
	}
	if q.Has("expectedRevision") {
		revision, e = strconv.ParseInt(q.Get("expectedRevision"), 10, 64)
		if e != nil || revision < 1 {
			return bad()
		}
	}
	return sc, limit, revision, nil
}
