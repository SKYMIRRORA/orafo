package httpapi

import (
	"bytes"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"strings"
)

func (s *Server) registerTextRevisions(r chi.Router) {
	r.Post("/projects/{projectID}/text-revisions/preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.TextRevisionRequestV1
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.PreviewTextRevision(r.Context(), p, chi.URLParam(r, "projectID"), in)
		if authErr := s.textRevisionFreshReply(r); authErr != nil {
			fail(w, r, authErr)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Post("/projects/{projectID}/text-revisions/undo-preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in struct {
			BranchID  string `json:"branchId"`
			CommandID string `json:"commandId"`
		}
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.PreviewTextRevisionUndo(r.Context(), p, chi.URLParam(r, "projectID"), in.BranchID, in.CommandID)
		if authErr := s.textRevisionFreshReply(r); authErr != nil {
			fail(w, r, authErr)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/projects/{projectID}/text-revisions/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		out, e := s.Store.TextRevisionCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "commandID"))
		if authErr := s.textRevisionFreshReply(r); authErr != nil {
			fail(w, r, authErr)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
}

func decodeTextAwareCommand(w http.ResponseWriter, r *http.Request, c *domain.Command) error {
	var raw json.RawMessage
	if e := decode(w, r, &raw); e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(c); e != nil {
		return domain.E("invalid_argument", "命令 JSON 格式或字段无效")
	}
	if c.Type == "content.revision.apply" || c.Type == "content.revision.undo" || c.Type == domain.ProjectRecipeCommand || c.Type == domain.PaperExistingApply || c.Type == domain.PaperExistingUndo || c.Type == domain.StoryOutlineApply || c.Type == domain.StoryOutlineUndo {
		v, e := domain.DecodeTextRevisionCommand(raw)
		if e != nil {
			return e
		}
		*c = v
	}
	return nil
}

// Reuse the existing authentication entry point immediately before returning a
// content-bearing preview or original receipt. A membership alone does not prove
// an old cookie/token still belongs to this selected workspace.
func (s *Server) textRevisionFreshReply(r *http.Request) error {
	p, _ := Principal(r)
	session, ok := Session(r)
	if !ok {
		return domain.E("authentication_required", "未登录或会话已过期")
	}
	fresh, e := s.Store.Authenticate(r.Context(), session.Token, strings.HasPrefix(r.Header.Get("Authorization"), "Bearer "))
	if e != nil {
		return e
	}
	q := fresh.Principal
	if q.UserID != p.UserID || q.WorkspaceID != p.WorkspaceID {
		return domain.E("unauthenticated", "文字修订账户或工作区已变化")
	}
	if q.Role != p.Role || q.TokenScope != p.TokenScope {
		return domain.E("forbidden", "文字修订权限已变化")
	}
	return nil
}
