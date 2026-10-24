package harness

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type DramaDirectorCandidateReader func(*http.Request, ProductionPlan, string) (data.DramaDirectorCandidate, error)
type DramaDirectorAdopter func(*http.Request, ProductionPlan, string, data.DramaDirectorAdoptionRequest) (domain.Result, error)
type DramaDirectorAdoptionReader func(*http.Request, ProductionPlan, string, string) (domain.Result, error)

func (s *Service) SetDramaDirectorAdopter(read DramaDirectorCandidateReader, adopt DramaDirectorAdopter, receipt DramaDirectorAdoptionReader) {
	s.dramaDirectorCandidateReader = read
	s.dramaDirectorAdopter = adopt
	s.dramaDirectorAdoptionReader = receipt
}

func (s *Service) dramaDirectorRoutes(r chi.Router) {
	r.Get("/plans/{planID}/shot-candidates/{artifactID}", func(w http.ResponseWriter, r *http.Request) {
		p, _, err := s.dramaHTTPPlan(r)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		if s.dramaDirectorCandidateReader == nil {
			writeDramaError(w, invocationError("DRAMA_CAPABILITY_UNAVAILABLE", "导演候选尚未接入原剧本来源核对"))
			return
		}
		candidate, err := s.dramaDirectorCandidateReader(r, p, chi.URLParam(r, "artifactID"))
		if err != nil {
			writeDramaAdoptionError(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"candidate": candidate})
	})
	r.Post("/plans/{planID}/shot-candidates/{artifactID}/adopt", func(w http.ResponseWriter, r *http.Request) {
		p, _, err := s.dramaHTTPPlan(r)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		if s.dramaDirectorAdopter == nil {
			writeDramaError(w, invocationError("DRAMA_CAPABILITY_UNAVAILABLE", "导演采用尚未接入原命令事务"))
			return
		}
		var in data.DramaDirectorAdoptionRequest
		if err = decodeDramaHTTP(w, r, &in); err != nil {
			writeDramaError(w, err)
			return
		}
		result, err := s.dramaDirectorAdopter(r, p, chi.URLParam(r, "artifactID"), in)
		if err != nil {
			writeDramaAdoptionError(w, err)
			return
		}
		_, _, deleted, readErr := dramaMemoryArtifactMetadata(r.Context(), s.Repo.Pool, p.ID, chi.URLParam(r, "artifactID"))
		if readErr != nil {
			writeDramaError(w, readErr)
			return
		}
		writeJSON(w, 200, dramaMemoryResultProjection(result, deleted))
	})
	r.Get("/plans/{planID}/shot-candidates/{artifactID}/adoptions/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _, err := s.dramaHTTPPlan(r)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		if s.dramaDirectorAdoptionReader == nil {
			writeDramaError(w, invocationError("DRAMA_CAPABILITY_UNAVAILABLE", "原导演采用回执暂不可读"))
			return
		}
		result, err := s.dramaDirectorAdoptionReader(r, p, chi.URLParam(r, "artifactID"), chi.URLParam(r, "commandID"))
		if err != nil {
			writeDramaAdoptionError(w, err)
			return
		}
		_, _, deleted, readErr := dramaMemoryArtifactMetadata(r.Context(), s.Repo.Pool, p.ID, chi.URLParam(r, "artifactID"))
		if readErr != nil {
			writeDramaError(w, readErr)
			return
		}
		writeJSON(w, 200, dramaMemoryResultProjection(result, deleted))
	})
}
