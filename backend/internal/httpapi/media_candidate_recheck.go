package httpapi

import (
	"net/http"
	"reflect"
	"strconv"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) registerMediaCandidateRechecks(r chi.Router) {
	r.Get("/projects/{projectID}/media-candidate-reviews/recheck-source", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := storySeriesQuery(r, "branchId", "reviewId", "reviewRevision", "reviewDigest", "takeId")
		if e != nil {
			fail(w, r, e)
			return
		}
		revision, e := strconv.ParseInt(q.Get("reviewRevision"), 10, 64)
		if e != nil || revision < 1 || revision > 9007199254740991 || strconv.FormatInt(revision, 10) != q.Get("reviewRevision") {
			fail(w, r, domain.E("media_review_invalid", "原问题版本须为明确正整数"))
			return
		}
		out, e := s.Store.MediaCandidateRecheckSource(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), domain.MediaCandidateReviewUsePin{ID: q.Get("reviewId"), Revision: revision, Digest: q.Get("reviewDigest")}, q.Get("takeId"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
}
func registerMediaCandidateRechecksOpenAPI(paths, schemas domain.Row) {
	for name, v := range map[string]any{"MediaCandidateRecheck": domain.MediaCandidateRecheck{}, "MediaCandidateRecheckAssessment": domain.MediaCandidateRecheckAssessment{}, "MediaCandidateRecheckSource": data.MediaCandidateRecheckSource{}} {
		schemas[name] = briefTypeSchema(reflect.TypeOf(v))
	}
	parameters := []domain.Row{{"name": "projectID", "in": "path", "required": true, "schema": UUIDSchema()}}
	for _, key := range []string{"branchId", "reviewId", "takeId"} {
		parameters = append(parameters, domain.Row{"name": key, "in": "query", "required": true, "schema": UUIDSchema()})
	}
	parameters = append(parameters, domain.Row{"name": "reviewRevision", "in": "query", "required": true, "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 9007199254740991}}, domain.Row{"name": "reviewDigest", "in": "query", "required": true, "schema": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}})
	paths["/projects/{projectID}/media-candidate-reviews/recheck-source"] = domain.Row{"get": domain.Row{"summary": "Read exact original human issues and one explicit repair candidate; no AI observation or adoption", "parameters": parameters, "responses": domain.Row{"200": domain.Row{"description": "Actual-byte original and candidate source identity; independent means distinct actors, never proof of human perception or professional quality", "content": domain.Row{"application/json": domain.Row{"schema": ref("MediaCandidateRecheckSource")}}}}}}
}
