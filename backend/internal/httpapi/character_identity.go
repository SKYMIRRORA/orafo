package httpapi

import (
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) registerCharacterIdentities(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.authenticate)
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Get("/character-identities", s.listCharacterIdentities)
		r.Post("/character-identities", s.saveCharacterIdentity)
		r.Get("/character-identities/saves/{requestID}", s.readCharacterIdentitySave)
		r.Get("/character-identities/bindings/{requestID}", s.readCharacterIdentityBindingReceipt)
		r.Get("/character-identities/{identityID}", s.readCharacterIdentity)
		r.Post("/character-identities/{identityID}/bindings", s.bindCharacterIdentity)
		r.Get("/projects/{projectID}/character-identities/{entityID}", s.readCharacterIdentityBinding)
	})
}
func (s *Server) listCharacterIdentities(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	out, e := s.Store.CharacterIdentities(r.Context(), p)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"items": out, "limit": 200})
}
func (s *Server) readCharacterIdentity(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	out, e := s.Store.CharacterIdentity(r.Context(), p, chi.URLParam(r, "identityID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, out)
}
func (s *Server) readCharacterIdentitySave(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	out, e := s.Store.CharacterIdentitySaveReceipt(r.Context(), p, chi.URLParam(r, "requestID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, out)
}
func (s *Server) verifyCharacterIdentityImage(r *http.Request, p data.Principal, source domain.CharacterIdentitySource) error {
	if s.Assets == nil {
		return domain.E("storage_unavailable", "人物原图存储当前不可用")
	}
	path, e := s.Assets.Resolve(r.Context(), p, source.AssetID)
	if e != nil {
		return e
	}
	f, e := os.Open(path)
	if e != nil {
		return domain.E("character_identity_source_unavailable", "人物原图无法读取")
	}
	defer f.Close()
	cfg, format, e := image.DecodeConfig(f)
	if e != nil || "image/"+format != source.MIME || cfg.Width != source.Width || cfg.Height != source.Height {
		return domain.E("character_identity_source_unavailable", "人物原图实际格式或尺寸与固定登记不符")
	}
	return nil
}
func identityMissing(e error) bool {
	var de *domain.Error
	return errors.As(e, &de) && de.Code == "not_found"
}
func (s *Server) saveCharacterIdentity(w http.ResponseWriter, r *http.Request) {
	var in domain.CharacterIdentitySave
	if e := decode(w, r, &in); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	if _, e := s.Store.CharacterIdentitySaveReceipt(r.Context(), p, in.RequestID); e == nil {
		out, e := s.Store.SaveCharacterIdentity(r.Context(), p, in, domain.CharacterIdentitySource{})
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, out)
		return
	} else if !identityMissing(e) {
		fail(w, r, e)
		return
	}
	source, e := s.Store.CharacterIdentitySource(r.Context(), p, in)
	if e != nil {
		fail(w, r, e)
		return
	}
	if e = s.verifyCharacterIdentityImage(r, p, source); e != nil {
		fail(w, r, e)
		return
	}
	if e = s.textRevisionFreshReply(r); e != nil {
		fail(w, r, e)
		return
	}
	out, e := s.Store.SaveCharacterIdentity(r.Context(), p, in, source)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, out)
}
func (s *Server) readCharacterIdentityBindingReceipt(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	out, e := s.Store.CharacterIdentityBindingReceipt(r.Context(), p, chi.URLParam(r, "requestID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, out)
}
func (s *Server) readCharacterIdentityBinding(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	out, e := s.Store.CharacterIdentityBinding(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "entityID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, out)
}
func (s *Server) bindCharacterIdentity(w http.ResponseWriter, r *http.Request) {
	var in domain.CharacterIdentityBind
	if e := decode(w, r, &in); e != nil {
		fail(w, r, e)
		return
	}
	if e := in.Validate(); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	identity := chi.URLParam(r, "identityID")
	if _, e := s.Store.CharacterIdentityBindingReceipt(r.Context(), p, in.RequestID); e == nil {
		out, e := s.Store.BindCharacterIdentity(r.Context(), p, identity, in, domain.CharacterIdentitySource{}, "", 0)
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, out)
		return
	} else if !identityMissing(e) {
		fail(w, r, e)
		return
	}
	reuseRequestID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:character-identity-reuse:"+p.WorkspaceID+":"+p.UserID+":"+in.RequestID)).String()
	_, reuseErr := s.Store.AssetReuseReceipt(r.Context(), p, reuseRequestID)
	noWrite := identityMissing(reuseErr)
	reject := func(e error) {
		var de *domain.Error
		if noWrite && errors.As(e, &de) {
			copy := *de
			copy.Details = domain.Row{"characterIdentity": domain.Row{"state": "not_submitted", "requestId": in.RequestID}}
			fail(w, r, &copy)
		} else {
			fail(w, r, e)
		}
	}
	if e := s.Store.PreflightCharacterIdentityBind(r.Context(), p, in); e != nil {
		reject(e)
		return
	}
	version, e := s.Store.CharacterIdentityVersion(r.Context(), p, identity, in.VersionID)
	if e != nil {
		reject(e)
		return
	}
	if e = s.Store.CheckCharacterIdentityVersion(r.Context(), p, version); e != nil {
		reject(e)
		return
	}
	if e = s.verifyCharacterIdentityImage(r, p, version.Source); e != nil {
		reject(e)
		return
	}
	if e = s.textRevisionFreshReply(r); e != nil {
		reject(e)
		return
	}
	reference := version.Source
	reuseRequest := ""
	var registered int64
	if version.Source.ProjectID != in.ProjectID {
		// Reuse is a separate original durable receipt; if its response is lost this
		// derived identity recovers it instead of importing another copy.
		reuseRequest = reuseRequestID
		pin, e := s.Store.AssetReuseSource(r.Context(), p, version.Source.AssetID)
		if e != nil {
			fail(w, r, e)
			return
		}
		reused, e := s.Store.ReuseAsset(r.Context(), p, pin, data.AssetReuseInput{RequestID: reuseRequest, TargetProjectID: in.ProjectID, TargetBranchID: in.BranchID})
		if e != nil {
			fail(w, r, e)
			return
		}
		reference.ProjectID, reference.BranchID, reference.EntityID, reference.TakeID, reference.AssetID = in.ProjectID, in.BranchID, reused.EntityID, reused.TakeID, reused.AssetID
		registered = reused.RegisteredBytes
	} else if version.Source.BranchID != in.BranchID {
		fail(w, r, domain.E("character_identity_target_invalid", "同工程需选择原图所在分支；跨分支原件复用尚未开放"))
		return
	}
	out, e := s.Store.BindCharacterIdentity(r.Context(), p, identity, in, reference, reuseRequest, registered)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, out)
}
