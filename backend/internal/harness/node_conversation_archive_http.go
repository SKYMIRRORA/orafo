package harness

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
	"orafo/internal/domain"
)

// encoding/json matches struct tags case-insensitively. Close this new ingress
// before decoding the typed request so an extra case alias cannot override an
// action or disappear from the canonical request digest. Existing Run decoders
// keep their original protocol.
func nodeArchiveDecode(w http.ResponseWriter, r *http.Request, out *NodeConversationArchiveRequest) error {
	invalid := func() error {
		return nodeError("NODE_CONVERSATION_REQUEST_INVALID", "归档请求须包含精确的六个字段，不能添加别名、重复字段或空值")
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64000))
	if err != nil || r.URL.RawQuery != "" || !utf8.Valid(raw) {
		return invalid()
	}
	required := []string{"operationId", "projectId", "branchId", "targetObjectId", "expectedMetadataRevision", "archived"}
	fields := make(map[string]bool, len(required))
	for _, key := range required {
		fields[key] = false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return invalid()
	}
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return invalid()
		}
		key, ok := token.(string)
		if !ok {
			return invalid()
		}
		present, allowed := fields[key]
		if !allowed || present {
			return invalid()
		}
		var value json.RawMessage
		if err = d.Decode(&value); err != nil || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return invalid()
		}
		fields[key] = true
	}
	token, err = d.Token()
	if err != nil || token != json.Delim('}') {
		return invalid()
	}
	if _, err = d.Token(); err != io.EOF {
		return invalid()
	}
	for _, present := range fields {
		if !present {
			return invalid()
		}
	}
	if domain.StrictFilmJSON(raw, out, required) != nil {
		return invalid()
	}
	return nil
}

func nodeArchiveCookieOnly(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "private, no-store")
	if strings.TrimSpace(r.Header.Get("Authorization")) != "" {
		writeError(w, nodeError("AUTH_REVOKED", "私有话题收纳只接受当前浏览器登录会话"))
		return false
	}
	return true
}
func (s *Service) archiveNodeConversation(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	if !nodeArchiveCookieOnly(w, r) {
		return
	}
	var in NodeConversationArchiveRequest
	if err := nodeArchiveDecode(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	if !nodeArchiveRequestValid(in) {
		writeError(w, nodeError("NODE_CONVERSATION_REQUEST_INVALID", "请核对原话题、归档动作及元数据版本"))
		return
	}
	workspace, actor, err := s.access(r, in.ProjectID)
	if err != nil {
		writeError(w, err)
		return
	}
	out, err := s.Repo.ArchiveNodeConversation(r.Context(), Scope{WorkspaceID: workspace, ActorID: actor}, chi.URLParam(r, "threadID"), in)
	if err != nil {
		writeError(w, err)
		return
	}
	if out.State == "conflict" {
		writeJSON(w, http.StatusConflict, map[string]any{"error": map[string]any{"code": "NODE_CONVERSATION_METADATA_CONFLICT", "message": "话题收纳状态已在别处更新，原操作已记录；请查询原编号并重新读取列表，未改写当前状态。"}})
		return
	}
	writeJSON(w, http.StatusOK, out)
}
func (s *Service) getNodeConversationArchiveOperation(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	if !nodeArchiveCookieOnly(w, r) {
		return
	}
	if r.URL.RawQuery != "" {
		writeError(w, nodeError("NODE_CONVERSATION_PAGE_INVALID", "原归档操作查询不接受附加参数"))
		return
	}
	scope, _, err := s.nodeAccess(r, chi.URLParam(r, "threadID"))
	if err != nil {
		writeError(w, err)
		return
	}
	out, err := s.Repo.NodeConversationArchiveOperation(r.Context(), scope, chi.URLParam(r, "threadID"), chi.URLParam(r, "operationID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
