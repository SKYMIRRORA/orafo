package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) projectCreationAuthCurrent(r *http.Request, p data.Principal) error {
	ss, ok := Session(r)
	if !ok {
		return domain.E("authentication_required", "未登录或会话已过期")
	}
	fresh, e := s.Store.Authenticate(r.Context(), ss.Token, strings.HasPrefix(r.Header.Get("Authorization"), "Bearer "))
	if e != nil {
		return e
	}
	if fresh.Principal.UserID != p.UserID || fresh.Principal.WorkspaceID != p.WorkspaceID {
		return domain.E("unauthenticated", "登录账户已变化，请重新核验原创建操作")
	}
	return nil
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	if r.URL.RawQuery != "" {
		fail(w, r, domain.E("invalid_argument", "创建项目不接受查询参数"))
		return
	}
	var body struct {
		data.ProjectCreationRequest
		ActorID     *string `json:"actorId"`
		WorkspaceID *string `json:"workspaceId"`
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 128*1024))
	if e != nil || !utf8.Valid(raw) {
		fail(w, r, domain.E("invalid_argument", "项目创建请求须为不超过 128 KiB 的 UTF-8 JSON"))
		return
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e = d.Decode(&body); e != nil || d.Decode(&struct{}{}) != io.EOF {
		fail(w, r, domain.E("invalid_argument", "JSON 请求无效或包含未知字段"))
		return
	}
	var fields map[string]json.RawMessage
	if e = json.Unmarshal(raw, &fields); e != nil || fields == nil {
		fail(w, r, domain.E("invalid_argument", "创建请求必须为 JSON 对象"))
		return
	}
	for _, key := range []string{"name", "kind", "description"} {
		if value, exists := fields[key]; exists && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			fail(w, r, domain.E("invalid_argument", "项目名称、类型和说明必须为字符串"))
			return
		}
	}
	_, hasActor := fields["actorId"]
	_, hasWorkspace := fields["workspaceId"]
	if hasActor || hasWorkspace {
		if body.ActorID == nil || body.WorkspaceID == nil {
			fail(w, r, domain.E("invalid_argument", "创建请求须同时指定 actorId 与 workspaceId"))
			return
		}
		if *body.ActorID != p.UserID || *body.WorkspaceID != p.WorkspaceID {
			fail(w, r, domain.E("scope_mismatch", "创建账户或工作区已变化，请核验原操作"))
			return
		}
	}
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) > 1 {
		fail(w, r, domain.E("invalid_argument", "只能提供一个创建操作标识"))
		return
	}
	op := r.Header.Get("Idempotency-Key")
	if len(keys) == 0 {
		op = domain.ID()
	}
	v, e := s.Store.CreateProjectOperation(r.Context(), p, body.Name, body.Kind, body.Description, op)
	if e != nil {
		fail(w, r, e)
		return
	}
	if e = s.projectCreationAuthCurrent(r, p); e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, http.StatusCreated, v)
}

func (s *Server) projectCreationReceipt(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		fail(w, r, domain.E("invalid_argument", "创建回执不接受查询参数"))
		return
	}
	p, _ := Principal(r)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	v, e := s.Store.ProjectCreationReceipt(ctx, p, chi.URLParam(r, "operationID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	if e = s.projectCreationAuthCurrent(r, p); e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, http.StatusOK, v)
}
