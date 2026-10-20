package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
)

func (s *Server) registerProjectLifecycle(r chi.Router) {
	r.Get("/project-lifecycle-summaries", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.ProjectLifecycleSummaries(r.Context(), p, strings.Split(r.URL.Query().Get("ids"), ","))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Get("/projects/{projectID}/overview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.ProjectOverview(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("previewBranchId"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Get("/projects/{projectID}/lifecycle/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.ProjectLifecycleCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "commandID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Post("/projects/{projectID}/lifecycle/provide", s.recordProjectProvision)
}

// This writes only an explicit human assertion. It sends no file or message.
// Physical bytes are checked before the transaction, then their exact identity,
// membership, project CAS and current scoped basis are checked inside Execute.
func (s *Server) recordProjectProvision(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var c domain.Command
	if e := decode(w, r, &c); e != nil {
		fail(w, r, e)
		return
	}
	if c.Type != "project.lifecycle.provide" || c.ProjectID != chi.URLParam(r, "projectID") {
		fail(w, r, domain.E("scope_mismatch", "此入口仅记录本项目实际发生的文件提供"))
		return
	}
	var payload domain.Row
	if e := json.Unmarshal(c.Payload, &payload); e != nil {
		fail(w, r, e)
		return
	}
	if result, ok, e := s.Store.DeliveryReplay(r.Context(), p, c); e != nil {
		fail(w, r, e)
		return
	} else if ok {
		respond(w, 200, result)
		return
	}
	fixed, e := s.Store.FixedDelivery(r.Context(), p, c.ProjectID, c.BranchID, domain.String(payload, "deliveryRevisionId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	d := domain.DecodeRow(fixed["delivery"])
	proof, _, e := s.verifyDeliveryFiles(r.Context(), p, deliveryFilesHTTP(d["files"]))
	if e != nil {
		fail(w, r, e)
		return
	}
	result, e := s.Store.ExecuteDelivery(r.Context(), p, c, proof)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, result)
}
