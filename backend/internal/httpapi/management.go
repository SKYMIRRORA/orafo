package httpapi

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) branches(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.Branches(r.Context(), p, chi.URLParam(r, "projectID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"items": v})
}
func (s *Server) branchDiff(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	project := chi.URLParam(r, "projectID")
	target := r.URL.Query().Get("targetBranchId")
	if target == "" {
		snap, e := s.Store.Snapshot(r.Context(), p, project)
		if e != nil {
			fail(w, r, e)
			return
		}
		target = snap.Project.BranchID
	}
	v, e := s.Store.BranchDiff(r.Context(), p, project, chi.URLParam(r, "branchID"), target)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) frozen(table string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		project, id := chi.URLParam(r, "projectID"), chi.URLParam(r, "resourceID")
		if e := s.Store.CheckProject(r.Context(), p, project); e != nil {
			fail(w, r, e)
			return
		}
		var b []byte
		if e := s.Store.Pool.QueryRow(r.Context(), "SELECT to_jsonb(t) FROM "+table+" t WHERE id=$1 AND project_id=$2", id, project).Scan(&b); e != nil {
			fail(w, r, domain.E("not_found", "固定版本不存在或无权访问"))
			return
		}
		m := domain.Row{}
		json.Unmarshal(b, &m)
		out := data.API(m)
		if table == "review_rounds" {
			for _, query := range []struct{ key, table string }{{"reviewers", "reviewer_requirements"}, {"decisions", "review_decisions"}} {
				rr, e := s.Store.Pool.Query(r.Context(), "SELECT to_jsonb(t) FROM "+query.table+" t WHERE round_id=$1", id)
				if e != nil {
					fail(w, r, e)
					return
				}
				items := []domain.Row{}
				for rr.Next() {
					var bb []byte
					if e = rr.Scan(&bb); e != nil {
						rr.Close()
						fail(w, r, e)
						return
					}
					v := domain.Row{}
					json.Unmarshal(bb, &v)
					items = append(items, data.API(v))
				}
				rr.Close()
				out[query.key] = items
			}
		}
		respond(w, 200, out)
	}
}
