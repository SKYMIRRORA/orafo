package harness

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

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
	if err := nodeDecode(w, r, &in, []string{"operationId", "projectId", "branchId", "targetObjectId", "expectedMetadataRevision", "archived"}); err != nil {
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
