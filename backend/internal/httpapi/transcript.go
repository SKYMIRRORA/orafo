package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/transcription"
	"path/filepath"
)

func (s *Server) registerTranscripts(r chi.Router) {
	r.Get("/projects/{projectID}/transcriptions", s.transcriptions)
	r.Post("/projects/{projectID}/transcriptions", s.startTranscription)
	r.Get("/projects/{projectID}/transcriptions/{transcriptID}/history", s.transcriptHistory)
	r.Post("/projects/{projectID}/transcriptions/{transcriptID}/preview-captions", s.previewTranscriptCaptions)
	r.Post("/projects/{projectID}/transcriptions/{transcriptID}/reconcile", s.reconcileTranscript)
}
func (s *Server) transcriptions(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.ListTranscriptions(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), r.URL.Query().Get("entityId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	for _, c := range gateway.FromEnv().Capabilities() {
		if c.ID == "audio.asr" {
			v["capability"] = c
			break
		}
	}
	respond(w, 200, v)
}
func (s *Server) startTranscription(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var c domain.Command
	if e := decode(w, r, &c); e != nil {
		fail(w, r, e)
		return
	}
	if c.Type != "transcript.start" || c.ProjectID != chi.URLParam(r, "projectID") {
		fail(w, r, domain.E("scope_mismatch", "此入口只提交当前项目的转录任务"))
		return
	}
	v, e := s.Store.Execute(r.Context(), p, c)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 202, v)
}
func (s *Server) transcriptHistory(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.TranscriptHistory(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "transcriptID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"items": v})
}
func (s *Server) previewTranscriptCaptions(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var input struct {
		BranchID   string   `json:"branchId"`
		UsageID    string   `json:"usageId"`
		SegmentIDs []string `json:"segmentIds"`
	}
	if e := decode(w, r, &input); e != nil {
		fail(w, r, e)
		return
	}
	v, e := s.Store.PreviewTranscriptCaptions(r.Context(), p, chi.URLParam(r, "projectID"), input.BranchID, chi.URLParam(r, "transcriptID"), input.UsageID, input.SegmentIDs)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) reconcileTranscript(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	a := &transcription.Activities{Store: s.Store, Assets: s.Assets, SpoolRoot: filepath.Join(s.Assets.Root, "transcription-spool")}
	if e := a.Reconcile(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "transcriptID")); e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"reconciled": true, "dispatched": false})
}
