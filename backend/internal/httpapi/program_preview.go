package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
)

// Program previews are ephemeral reads/computation, not asset imports or render
// jobs. Keep a distinct route and DTO so old audio interests cannot be rebound.
func (s *Server) registerProgramPreview(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "private, no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Use(s.authenticate)
		base := "/projects/{projectID}/render-preview/program"
		r.Post(base+"/prepare", s.prepareProgramPreview)
		r.Get(base+"/tickets/{ticketID}", s.readProgramPreview)
		r.Delete(base+"/tickets/{ticketID}", s.cancelProgramPreview)
		r.Get(base+"/requests/{requestID}", s.readProgramPreview)
		r.Delete(base+"/requests/{requestID}", s.cancelProgramPreview)
		r.Get(base+"/tickets/{ticketID}/file", s.programPreviewFile)
	})
}

type programPreviewRequest struct {
	BranchID   string
	PlanDigest string
	RequestID  string
}

func decodeProgramPreviewRequest(w http.ResponseWriter, r *http.Request) (programPreviewRequest, error) {
	var v programPreviewRequest
	bad := func() (programPreviewRequest, error) {
		return v, domain.E("invalid_argument", "节目预览必须指定唯一的方案、计划摘要和请求身份")
	}
	if r.URL.RawQuery != "" {
		return bad()
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if e != nil || !utf8.Valid(raw) {
		return bad()
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	start, e := d.Token()
	if e != nil || start != json.Delim('{') {
		return bad()
	}
	seen := map[string]bool{}
	for d.More() {
		key, e := d.Token()
		if e != nil {
			return bad()
		}
		name, ok := key.(string)
		if !ok || seen[name] {
			return bad()
		}
		seen[name] = true
		var dst *string
		switch name {
		case "branchId":
			dst = &v.BranchID
		case "planDigest":
			dst = &v.PlanDigest
		case "requestId":
			dst = &v.RequestID
		default:
			return bad()
		}
		value, e := d.Token()
		if e != nil {
			return bad()
		}
		text, ok := value.(string)
		if !ok {
			return bad()
		}
		*dst = text
	}
	end, e := d.Token()
	if e != nil || end != json.Delim('}') {
		return bad()
	}
	if _, e = d.Token(); e != io.EOF {
		return bad()
	}
	if len(seen) != 3 || !domain.ValidID(v.BranchID) || !domain.ValidID(v.RequestID) || len(v.PlanDigest) != 64 {
		return bad()
	}
	for _, c := range v.PlanDigest {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return bad()
		}
	}
	return v, nil
}

func (s *Server) prepareProgramPreview(w http.ResponseWriter, r *http.Request) {
	b, e := decodeProgramPreviewRequest(w, r)
	if e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	v, e := s.Media.Preview.PrepareProgram(ctx, p, chi.URLParam(r, "projectID"), b.BranchID, b.PlanDigest, b.RequestID)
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

func (s *Server) readProgramPreview(w http.ResponseWriter, r *http.Request) {
	s.programPreviewStatus(w, r, false)
}
func (s *Server) cancelProgramPreview(w http.ResponseWriter, r *http.Request) {
	s.programPreviewStatus(w, r, true)
}
func (s *Server) programPreviewStatus(w http.ResponseWriter, r *http.Request, cancelInterest bool) {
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
		v, e = s.Media.Preview.CancelProgram(ctx, p, chi.URLParam(r, "projectID"), q.Get("branchId"), id, byRequest)
	} else {
		v, e = s.Media.Preview.ReadProgram(ctx, p, chi.URLParam(r, "projectID"), q.Get("branchId"), id, byRequest)
	}
	if e != nil {
		fail(w, r, renderPlanReadError(e))
		return
	}
	respond(w, http.StatusOK, v)
}

func (s *Server) programPreviewFile(w http.ResponseWriter, r *http.Request) {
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
	f, v, e := s.Media.Preview.FileProgram(ctx, p, chi.URLParam(r, "projectID"), q.Get("branchId"), id)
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

// ServeContent strips Cache-Control on e.g. malformed/unsatisfiable Range
// errors in Go 1.23+. Keep this private endpoint non-cacheable on every status.
type programPreviewFileWriter struct {
	http.ResponseWriter
	wrote bool
}

func (w *programPreviewFileWriter) WriteHeader(status int) {
	if w.wrote {
		return
	}
	w.wrote = true
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.ResponseWriter.WriteHeader(status)
}

func (w *programPreviewFileWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *programPreviewFileWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
