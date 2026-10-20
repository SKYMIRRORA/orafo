package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/captionfonts"
	"orafo/internal/domain"
	"orafo/internal/uploads"
	"strings"
)

func (s *Server) registerBrandKits(r chi.Router) {
	r.Post("/projects/{projectID}/brand-kits/commands", s.brandKitCommand)
	r.Get("/projects/{projectID}/brand-kits", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.BrandKits(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"))
		if e != nil {
			fail(w, r, e)
			return
		}
		v["capabilities"] = domain.Row{"maxLogos": 40, "maxColors": 40, "maxFonts": 20, "maxRules": 100, "maxTextCharacters": 4000, "fonts": captionfonts.List(), "uploadLimits": uploads.Limits(), "compositionMime": "image/png", "workspacePermissions": true}
		respond(w, 200, v)
	})
	r.Get("/projects/{projectID}/brand-kits/impact", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.BrandImpact(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), r.URL.Query().Get("kitId"), r.URL.Query().Get("revisionId"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Get("/projects/{projectID}/brand-kits/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.BrandCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "commandID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
}
func (s *Server) brandKitCommand(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var c domain.Command
	if e := decode(w, r, &c); e != nil {
		fail(w, r, e)
		return
	}
	if c.ProjectID != chi.URLParam(r, "projectID") || !strings.HasPrefix(c.Type, "brandKit.") {
		fail(w, r, domain.E("scope_mismatch", "此入口只接受当前项目品牌命令"))
		return
	}
	if v, ok, e := s.Store.DeliveryReplay(r.Context(), p, c); e != nil {
		fail(w, r, e)
		return
	} else if ok {
		respond(w, 200, v)
		return
	}
	aa, e := s.Store.BrandCommandAssets(r.Context(), p, c)
	if e != nil {
		fail(w, r, e)
		return
	}
	proof := map[string]string{}
	for _, a := range aa {
		actual, e := s.Store.Asset(r.Context(), p, a.AssetID)
		if e != nil {
			fail(w, r, e)
			return
		}
		if actual["project_id"] != a.ProjectID || actual["sha256"] != a.SHA256 {
			fail(w, r, domain.E("source_changed", "原件身份或SHA256已改变"))
			return
		}
		if _, e = s.Assets.Resolve(r.Context(), p, a.AssetID); e != nil {
			fail(w, r, e)
			return
		}
		proof[a.AssetID] = a.SHA256
	}
	v, e := s.Store.ExecuteBrand(r.Context(), p, c, proof)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
