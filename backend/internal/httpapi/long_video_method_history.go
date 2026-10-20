package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
)

func (s *Server) registerLongVideoMethodHistory(r chi.Router) {
	for _, kind := range []string{"list", "records", "summary"} {
		route := "/projects/{projectID}/long-video-methods/invocations"
		if kind != "list" {
			route += "/{invocationID}/" + kind
		}
		r.Get(route, researchGet(s, func(r *http.Request) (any, error) {
			for key := range r.URL.Query() {
				if key != "branchId" && (kind != "list" || (key != "cursor" && key != "limit")) {
					return nil, domain.E("invalid_argument", "历史读取参数不受支持")
				}
			}
			scope, limit, _, e := storyHistoryHTTPQuery(r)
			if e != nil {
				return nil, e
			}
			switch kind {
			case "records":
				return s.DomainMethods.Repo.LongVideoMethodHistoryRecords(r.Context(), scope, chi.URLParam(r, "invocationID"))
			case "summary":
				return s.DomainMethods.Repo.LongVideoMethodHistorySummary(r.Context(), scope, chi.URLParam(r, "invocationID"))
			default:
				return s.DomainMethods.Repo.LongVideoMethodHistory(r.Context(), scope, r.URL.Query().Get("cursor"), limit)
			}
		}))
	}
}
