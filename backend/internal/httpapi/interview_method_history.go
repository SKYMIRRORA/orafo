package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
)

func (s *Server) registerInterviewMethodHistory(r chi.Router) {
	for _, records := range []bool{false, true} {
		route := "/projects/{projectID}/interview-methods/invocations"
		if records {
			route += "/{invocationID}/records"
		}
		r.Get(route, researchGet(s, func(r *http.Request) (any, error) {
			for key := range r.URL.Query() {
				if key != "branchId" && (records || (key != "cursor" && key != "limit")) {
					return nil, domain.E("invalid_argument", "历史读取参数不受支持")
				}
			}
			scope, limit, _, e := storyHistoryHTTPQuery(r)
			if e != nil {
				return nil, e
			}
			if records {
				return s.DomainMethods.Repo.InterviewMethodHistoryRecords(r.Context(), scope, chi.URLParam(r, "invocationID"))
			}
			return s.DomainMethods.Repo.InterviewMethodHistory(r.Context(), scope, r.URL.Query().Get("cursor"), limit)
		}))
	}
}
