package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

type ModelManagementView struct {
	Desk            gateway.ModelDesk       `json:"desk"`
	MissingMetadata []gateway.ModelMetadata `json:"missingMetadata"`
}

func (s *Server) modelMetadataGateway(r *http.Request) (*gateway.Gateway, error) {
	rows, err := s.Store.ModelMetadata(r.Context())
	if err != nil {
		return nil, domain.E("dependency_unavailable", "模型资料暂时无法读取，请稍后回读")
	}
	return s.Gateway.WithModelMetadata(rows), nil
}

func modelMetadataPrincipal(w http.ResponseWriter, r *http.Request) (data.Principal, bool) {
	w.Header().Set("Cache-Control", "no-store")
	ss, ok := Session(r)
	if !ok || !ss.Developer || ss.Principal.TokenScope != "" || !domain.ValidID(ss.Principal.UserID) || !domain.ValidID(ss.Principal.WorkspaceID) {
		fail(w, r, domain.E("forbidden", "模型管理仅向当前登录的开发者开放"))
		return data.Principal{}, false
	}
	return ss.Principal, true
}

func (s *Server) registerModelMetadata(r chi.Router) {
	r.Get("/developer/models", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := modelMetadataPrincipal(w, r); !ok {
			return
		}
		if _, err := creativeTeamQuery(r); err != nil {
			fail(w, r, err)
			return
		}
		g, err := s.modelMetadataGateway(r)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, ModelManagementView{Desk: g.ModelDesk(), MissingMetadata: g.MissingModelMetadata()})
	})
	r.Post("/developer/models", func(w http.ResponseWriter, r *http.Request) {
		p, ok := modelMetadataPrincipal(w, r)
		if !ok {
			return
		}
		var in data.SaveModelMetadataInput
		if err := decodeCreativeTeam(w, r, &in); err != nil {
			fail(w, r, err)
			return
		}
		g, err := s.modelMetadataGateway(r)
		if err != nil {
			fail(w, r, err)
			return
		}
		// Status-only requests preserve every other currently persisted field. CAS
		// rejects a changed row before saving; the original command remains stable.
		candidate := in.Metadata
		if in.StatusOnly {
			for _, row := range g.ModelDesk().Models {
				if row.ID == in.Metadata.ID && !row.Missing {
					status := in.Metadata.Status
					candidate = gateway.ModelMetadata{ID: row.ID, Revision: in.ExpectedRevision, Modality: row.Modality, Name: row.Name, Summary: row.Summary, Tags: row.Tags, Vendor: row.Vendor, Status: status}
					if row.SyncOfficial == 0 && len(row.Endpoints) == 1 && len(row.Patterns) == 1 && row.Vendor == "custom" {
						candidate.Endpoint = row.Endpoints[0]
						candidate.Upstream = row.Patterns[0]
					}
					break
				}
			}
		}
		if err = g.ValidateModelMetadata(candidate); err != nil {
			fail(w, r, domain.E("invalid_argument", err.Error()))
			return
		}
		out, err := s.Store.SaveModelMetadata(r.Context(), p, in, candidate)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	})
	r.Get("/developer/models/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, ok := modelMetadataPrincipal(w, r)
		if !ok {
			return
		}
		if _, err := creativeTeamQuery(r); err != nil {
			fail(w, r, err)
			return
		}
		out, err := s.Store.ModelMetadataCommand(r.Context(), p, chi.URLParam(r, "commandID"))
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	})
	s.registerChannelKeys(r)
}
