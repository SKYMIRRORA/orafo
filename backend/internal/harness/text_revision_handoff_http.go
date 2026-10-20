package harness

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (s *Service) textRevisionHandoffRoutes(router chi.Router) {
	prepare := func(w http.ResponseWriter, r *http.Request) (Run, []byte, bool) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.URL.RawQuery != "" {
			writeTextRevisionError(w, &RuntimeError{"INVALID_JSON", "交接不接受查询参数"})
			return Run{}, nil, false
		}
		run, err := s.Repo.Get(r.Context(), chi.URLParam(r, "runID"))
		if err != nil {
			writeTextRevisionError(w, err)
			return run, nil, false
		}
		if err = s.textRevisionRunAccess(r, run); err != nil {
			writeTextRevisionError(w, err)
			return run, nil, false
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		if err != nil {
			writeTextRevisionError(w, &RuntimeError{"TEXT_REVISION_REQUEST_TOO_LARGE", "完整交接请求超过上限"})
			return run, nil, false
		}
		return run, raw, true
	}
	router.Put("/runs/{runID}/text-revision-proposals/{proposalID}/binding", func(w http.ResponseWriter, r *http.Request) {
		run, raw, ok := prepare(w, r)
		if !ok {
			return
		}
		in, err := decodeTextRevisionBind(raw)
		if err != nil {
			writeTextRevisionError(w, textRevisionDecodeError(err))
			return
		}
		proposal, err := s.Repo.BindTextRevisionProposal(r.Context(), run.ID, chi.URLParam(r, "proposalID"), in)
		if err != nil {
			writeTextRevisionError(w, err)
			return
		}
		s.writeTextRevisionResponse(w, r, run, 200, proposal)
	})
	router.Post("/runs/{runID}/text-revision-proposals/{proposalID}/result", func(w http.ResponseWriter, r *http.Request) {
		run, raw, ok := prepare(w, r)
		if !ok {
			return
		}
		var in TextRevisionResultRequest
		if err := json.Unmarshal(raw, &in); err != nil {
			writeTextRevisionError(w, textRevisionDecodeError(err))
			return
		}
		result, err := s.Repo.RecordTextRevisionResult(r.Context(), run.ID, chi.URLParam(r, "proposalID"), in)
		if err != nil {
			writeTextRevisionError(w, err)
			return
		}
		s.writeTextRevisionResponse(w, r, run, 200, result)
	})
}
