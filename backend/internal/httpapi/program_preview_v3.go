package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"strconv"
	"time"
)

func (s *Server) registerProgramPreviewV3(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "private, no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Use(s.authenticate)
		r.Get("/projects/{projectID}/render-plan/v3", s.readRenderPlanV3)
		r.Get("/projects/{projectID}/clips/{usageID}/visual/commands/{commandID}", s.clipVisualCommandReceipt)
		r.Get("/projects/{projectID}/clips/{usageID}/rate/commands/{commandID}", s.clipRateCommandReceipt)
		base := "/projects/{projectID}/render-preview/program-v3"
		r.Post(base+"/prepare", s.prepareProgramPreviewV3)
		r.Get(base+"/tickets/{ticketID}", s.readProgramPreviewV3)
		r.Delete(base+"/tickets/{ticketID}", s.cancelProgramPreviewV3)
		r.Get(base+"/requests/{requestID}", s.readProgramPreviewV3)
		r.Delete(base+"/requests/{requestID}", s.cancelProgramPreviewV3)
		r.Get(base+"/tickets/{ticketID}/file", s.programPreviewFileV3)
	})
}

func (s *Server) prepareProgramPreviewV3(w http.ResponseWriter, r *http.Request) {
	b, e := decodeProgramPreviewRequest(w, r)
	if e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	v, e := s.Media.Preview.PrepareProgramV3(ctx, p, chi.URLParam(r, "projectID"), b.BranchID, b.PlanDigest, b.RequestID)
	if e != nil {
		fail(w, r, renderPlanReadError(e))
		return
	}
	status := http.StatusOK
	if v.Status == "preparing" {
		status = http.StatusAccepted
	}
	respond(w, status, v)
}

func (s *Server) readProgramPreviewV3(w http.ResponseWriter, r *http.Request) {
	s.programPreviewStatusV3(w, r, false)
}
func (s *Server) cancelProgramPreviewV3(w http.ResponseWriter, r *http.Request) {
	s.programPreviewStatusV3(w, r, true)
}
func (s *Server) programPreviewStatusV3(w http.ResponseWriter, r *http.Request, cancelInterest bool) {
	q, e := renderQuery(r, false)
	if e != nil {
		fail(w, r, e)
		return
	}
	id, byRequest, e := renderTicket(r)
	if e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	ctx, done := context.WithTimeout(r.Context(), 5*time.Second)
	defer done()
	var v domain.ProgramPreviewResponse
	if cancelInterest {
		v, e = s.Media.Preview.CancelProgramV3(ctx, p, chi.URLParam(r, "projectID"), q.Get("branchId"), id, byRequest)
	} else {
		v, e = s.Media.Preview.ReadProgramV3(ctx, p, chi.URLParam(r, "projectID"), q.Get("branchId"), id, byRequest)
	}
	if e != nil {
		fail(w, r, renderPlanReadError(e))
		return
	}
	respond(w, http.StatusOK, v)
}

func (s *Server) programPreviewFileV3(w http.ResponseWriter, r *http.Request) {
	q, e := renderQuery(r, false)
	if e != nil {
		fail(w, r, e)
		return
	}
	id, _, e := renderTicket(r)
	if e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	f, v, e := s.Media.Preview.FileProgramV3(ctx, p, chi.URLParam(r, "projectID"), q.Get("branchId"), id)
	if e != nil {
		fail(w, r, renderPlanReadError(e))
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("ETag", strconv.Quote(v.Proxy.SHA256))
	// Permission, exact plan, expiry and file integrity are checked even for
	// conditional/Range reads before ServeContent can answer 304 or 206.
	http.ServeContent(&programPreviewFileWriter{ResponseWriter: w}, r, "program-preview.mp4", time.Time{}, f)
}
