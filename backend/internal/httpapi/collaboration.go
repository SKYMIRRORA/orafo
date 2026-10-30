package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
)

func (s *Server) registerCollaboration(r chi.Router) {
	r.Get("/projects/{projectID}/collaboration", s.collaborationSnapshot)
	r.Get("/projects/{projectID}/collaboration/events", s.collaborationEvents)
	r.Get("/projects/{projectID}/collaboration/audit", s.collaborationAudit)
	r.Put("/projects/{projectID}/presence/{clientID}", s.presenceHeartbeat)
	r.Delete("/projects/{projectID}/presence/{clientID}", s.presenceLeave)
	r.Get("/projects/{projectID}/edit-leases/{resourceKind}/{resourceID}", s.readEditLease)
	r.Post("/projects/{projectID}/edit-leases/{resourceKind}/{resourceID}", s.editLeaseAction)
	r.Post("/projects/{projectID}/commands/lease-requirements", s.requiredLeases)
}
func (s *Server) collaborationSnapshot(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.Collaboration(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) presenceHeartbeat(w http.ResponseWriter, r *http.Request) {
	var body domain.PresenceHeartbeat
	if e := decode(w, r, &body); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	v, e := s.Store.HeartbeatPresence(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "clientID"), body)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) presenceLeave(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ClientToken string `json:"clientToken"`
	}
	if e := decode(w, r, &body); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	if e := s.Store.LeavePresence(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "clientID"), body.ClientToken); e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"left": true})
}
func (s *Server) readEditLease(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.EditLease(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "resourceKind"), chi.URLParam(r, "resourceID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) editLeaseAction(w http.ResponseWriter, r *http.Request) {
	var body domain.LeaseAction
	if e := decode(w, r, &body); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	v, e := s.Store.ApplyLeaseAction(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "resourceKind"), chi.URLParam(r, "resourceID"), body)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) requiredLeases(w http.ResponseWriter, r *http.Request) {
	var c domain.Command
	if e := decode(w, r, &c); e != nil {
		fail(w, r, e)
		return
	}
	if c.ProjectID != chi.URLParam(r, "projectID") {
		fail(w, r, domain.E("scope_mismatch", "URL 项目与命令项目不一致"))
		return
	}
	if strings.HasPrefix(c.Type, "asset.") {
		fail(w, r, domain.E("forbidden", "素材登记仅接受经过文件验证的上传入口"))
		return
	}
	p, _ := Principal(r)
	v, e := s.Store.RequiredEditLeases(s.storyOutlineContext(s.projectRecipeContext(s.clipAudioFadesContext(s.clipAudioDetachContext(r.Context(), c)))), p, c)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) collaborationAudit(w http.ResponseWriter, r *http.Request) {
	cursor := int64(0)
	if raw := r.URL.Query().Get("after"); raw != "" {
		n, e := strconv.ParseInt(raw, 10, 64)
		if e != nil || n < 0 {
			fail(w, r, domain.E("invalid_argument", "审计游标无效"))
			return
		}
		cursor = n
	}
	p, _ := Principal(r)
	items, e := s.Store.LeaseAudit(r.Context(), p, chi.URLParam(r, "projectID"), cursor)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"items": items})
}
func (s *Server) collaborationEvents(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	project, branch := chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId")
	initial, e := s.Store.Collaboration(r.Context(), p, project, branch)
	if e != nil {
		fail(w, r, e)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, r, domain.E("internal_error", "SSE不受支持"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	emit := func(kind string, data any) bool {
		b, _ := json.Marshal(data)
		_, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, b)
		flusher.Flush()
		return err == nil
	}
	if !emit("snapshot", initial) {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
		ss, ok := Session(r)
		if !ok {
			emit("access-revoked", domain.Row{"code": "authentication_required", "message": "登录已过期"})
			return
		}
		fresh, err := s.Store.Authenticate(r.Context(), ss.Token, strings.HasPrefix(r.Header.Get("Authorization"), "Bearer "))
		if err != nil {
			kind, payload := collaborationStreamError(err)
			emit(kind, payload)
			return
		}
		if fresh.Principal.WorkspaceID != p.WorkspaceID {
			emit("access-revoked", domain.Row{"code": "scope_mismatch", "message": "工作室身份已变化"})
			return
		}
		v, err := s.Store.Collaboration(r.Context(), fresh.Principal, project, branch)
		if err != nil {
			kind, payload := collaborationStreamError(err)
			emit(kind, payload)
			return
		}
		if !emit("snapshot", v) {
			return
		}
	}
}

func collaborationStreamError(err error) (string, domain.Row) {
	var e *domain.Error
	if errors.As(err, &e) && (e.Code == "unauthenticated" || e.Code == "forbidden" || e.Code == "not_found") {
		return "access-revoked", domain.Row{"code": e.Code, "message": "会话或成员访问权限已撤销"}
	}
	return "unavailable", domain.Row{"code": "collaboration_unavailable", "message": "协作连接暂时不可用，请保留草稿并恢复连接"}
}
