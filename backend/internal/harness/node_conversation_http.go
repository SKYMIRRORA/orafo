package harness

import (
	"io"
	"net/http"
	"net/url"
	"strconv"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func (s *Service) nodeConversationRoutes(r chi.Router) {
	r.Post("/node-conversations", s.createNodeConversation)
	r.Get("/node-conversations", s.listNodeConversations)
	r.Post("/node-conversations/import-legacy", s.importNodeConversation)
	r.Get("/node-conversations/{threadID}", s.getNodeConversation)
	r.Get("/node-conversations/{threadID}/turns/by-run/{runID}", s.getNodeConversationRun)
	r.Get("/node-conversations/{threadID}/turns/{turnID}", s.getNodeConversationTurn)
	r.Post("/node-conversations/{threadID}/notices", s.createNodeConversationNotice)
	r.Post("/node-conversations/{threadID}/archive-operations", s.archiveNodeConversation)
	r.Get("/node-conversations/{threadID}/archive-operations/{operationID}", s.getNodeConversationArchiveOperation)
	r.Delete("/node-conversations/{threadID}", s.deleteNodeConversation)
	r.Post("/node-conversations/{threadID}/forks", s.forkNodeConversation)
}
func nodeDecode(w http.ResponseWriter, r *http.Request, v any, required []string) error {
	w.Header().Set("Cache-Control", "private, no-store")
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64000))
	if err != nil || r.URL.RawQuery != "" || !utf8.Valid(raw) || domain.StrictFilmJSON(raw, v, required) != nil {
		return nodeError("NODE_CONVERSATION_REQUEST_INVALID", "对话请求须是完整单一对象，不能附带未知字段")
	}
	return nil
}
func nodePageQuery(r *http.Request, list bool) (Scope, string, string, int, error) {
	var scope Scope
	invalid := func() (Scope, string, string, int, error) {
		return scope, "", "", 0, nodeError("NODE_CONVERSATION_PAGE_INVALID", "历史页参数无效，请核对工程、方案、节点与1到100的limit")
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return invalid()
	}
	for k, v := range q {
		if len(v) != 1 || (k != "limit" && k != "cursor" && (!list || (k != "projectId" && k != "branchId" && k != "targetObjectId" && k != "q" && k != "archived"))) {
			return invalid()
		}
	}
	if v, ok := q["archived"]; ok && (v[0] != "true" && v[0] != "false") {
		return invalid()
	}
	if _, err = historySearchQuery(q.Get("q")); err != nil {
		return scope, "", "", 0, err
	}
	n := 50
	if list {
		n = 30
	}
	if v, ok := q["limit"]; ok {
		n, err = strconv.Atoi(v[0])
		if err != nil || n < 1 || n > 100 {
			return invalid()
		}
	}
	cursor := q.Get("cursor")
	if cursor != "" && !personalID(cursor) {
		return scope, "", "", 0, nodeError("NODE_CONVERSATION_CURSOR_INVALID", "历史游标无效，请重新读取")
	}
	target := q.Get("targetObjectId")
	if list {
		scope.ProjectID, scope.BranchID = q.Get("projectId"), q.Get("branchId")
		if !personalID(scope.ProjectID) || !personalID(scope.BranchID) || (target != "" && !personalID(target)) {
			return invalid()
		}
	}
	return scope, target, cursor, n, nil
}
func (s *Service) nodeOwner(r *http.Request) (Scope, error) {
	w, a, e := s.identity(r)
	return Scope{WorkspaceID: w, ActorID: a}, e
}
func (s *Service) nodeAccess(r *http.Request, id string) (Scope, NodeConversation, error) {
	owner, err := s.nodeOwner(r)
	if err != nil {
		return owner, NodeConversation{}, err
	}
	if err = nodeOwnerReadAuthority(r.Context(), s.Repo.Pool, owner); err != nil {
		return owner, NodeConversation{}, err
	}
	c, err := loadNodeConversation(r.Context(), s.Repo.Pool, owner, id, false)
	if err != nil {
		if authErr := nodeOwnerReadAuthority(r.Context(), s.Repo.Pool, owner); authErr != nil {
			return owner, c, authErr
		}
		return owner, c, err
	}
	scope := nodeScope(owner, c)
	if _, _, err = s.access(r, c.ProjectID); err != nil {
		return scope, c, err
	}
	return scope, c, nodeReadAuthority(r.Context(), s.Repo.Pool, scope)
}
func (s *Service) createNodeConversation(w http.ResponseWriter, r *http.Request) {
	var in CreateNodeConversationRequest
	if err := nodeDecode(w, r, &in, []string{"id", "projectId", "branchId", "targetObjectId"}); err != nil {
		writeError(w, err)
		return
	}
	if !personalID(in.ID) || !personalID(in.ProjectID) || !personalID(in.BranchID) || !personalID(in.TargetObjectID) {
		writeError(w, nodeError("NODE_CONVERSATION_REQUEST_INVALID", "请选择真实工程、方案和节点"))
		return
	}
	workspace, actor, err := s.access(r, in.ProjectID)
	if err != nil {
		writeError(w, err)
		return
	}
	c, err := s.Repo.CreateNodeConversation(r.Context(), Scope{WorkspaceID: workspace, ActorID: actor, ProjectID: in.ProjectID, BranchID: in.BranchID, ObjectIDs: []string{in.TargetObjectID}}, in.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 201, nodeConversationResult{Conversation: c})
}
func (s *Service) listNodeConversations(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	scope, target, cursor, limit, err := nodePageQuery(r, true)
	if err != nil {
		writeError(w, err)
		return
	}
	owner, err := s.nodeOwner(r)
	if err != nil {
		writeError(w, err)
		return
	}
	scope.WorkspaceID, scope.ActorID = owner.WorkspaceID, owner.ActorID
	// Return a typed authority failure before a generic project callback can
	// hide revoked membership behind 400; clients must clear private bodies.
	if err = nodeReadAuthority(r.Context(), s.Repo.Pool, scope); err != nil {
		writeError(w, err)
		return
	}
	_, _, err = s.access(r, scope.ProjectID)
	if err != nil {
		writeError(w, err)
		return
	}
	page, err := s.Repo.NodeConversationsArchivePage(r.Context(), scope, target, cursor, limit, r.URL.Query().Get("archived") == "true", r.URL.Query().Get("q"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, page)
}
func (s *Service) getNodeConversation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	_, _, cursor, limit, err := nodePageQuery(r, false)
	if err != nil {
		writeError(w, err)
		return
	}
	scope, c, err := s.nodeAccess(r, chi.URLParam(r, "threadID"))
	if err != nil {
		writeError(w, err)
		return
	}
	if c.Deleted {
		writeError(w, nodeConversationDeletedErr())
		return
	}
	out, err := s.Repo.NodeConversationDetail(r.Context(), scope, c.ID, cursor, limit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, out)
}
func (s *Service) getNodeConversationRun(w http.ResponseWriter, r *http.Request) {
	s.getNodeConversationOriginal(w, r, true)
}
func (s *Service) getNodeConversationTurn(w http.ResponseWriter, r *http.Request) {
	s.getNodeConversationOriginal(w, r, false)
}
func (s *Service) getNodeConversationOriginal(w http.ResponseWriter, r *http.Request, byRun bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.URL.RawQuery != "" {
		writeError(w, nodeError("NODE_CONVERSATION_PAGE_INVALID", "原请求读取不接受查询参数"))
		return
	}
	scope, c, err := s.nodeAccess(r, chi.URLParam(r, "threadID"))
	if err != nil {
		writeError(w, err)
		return
	}
	if c.Deleted {
		writeError(w, nodeConversationDeletedErr())
		return
	}
	id := chi.URLParam(r, "turnID")
	if byRun {
		id = chi.URLParam(r, "runID")
	}
	if !personalID(id) {
		writeError(w, pgx.ErrNoRows)
		return
	}
	t, err := s.Repo.nodeConversationTurn(r.Context(), scope, c.ID, id, byRun)
	if err == nil {
		err = nodeReadAuthority(r.Context(), s.Repo.Pool, scope)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"turn": t})
}
func (s *Service) createNodeConversationNotice(w http.ResponseWriter, r *http.Request) {
	var in NodeConversationNoticeRequest
	if err := nodeDecode(w, r, &in, []string{"id", "baseHead", "instruction", "creativeMode", "notice"}); err != nil {
		writeError(w, err)
		return
	}
	// StrictFilmJSON rejects unknown top-level and nested fields through the
	// typed decoder; callers cannot upload an arbitrary assistant or Run state.
	if !personalID(in.ID) || !nodeText(in.Instruction, 4000) || !nodeMode(in.CreativeMode, in.Task) || len(in.Section) > 120 || !nodeText(in.Notice.Text, 4000) || in.Notice.Issues == nil || len(in.Notice.Issues) > 20 {
		writeError(w, nodeError("NODE_CONVERSATION_REQUEST_INVALID", "本地提示只接受原要求及有限规则回执"))
		return
	}
	if _, ok := nodeDecimal(in.BaseHead); !ok {
		writeError(w, nodeError("NODE_CONVERSATION_REQUEST_INVALID", "baseHead无效"))
		return
	}
	if in.Notice.Kind != "score" && in.Notice.Kind != "general_prerequisite" && in.Notice.Kind != "episode_prerequisite" {
		writeError(w, nodeError("NODE_CONVERSATION_REQUEST_INVALID", "未知本地规则提示"))
		return
	}
	for _, v := range in.Notice.Issues {
		if !nodeText(v, 500) {
			writeError(w, nodeError("NODE_CONVERSATION_REQUEST_INVALID", "规则问题无效"))
			return
		}
	}
	scope, c, err := s.nodeAccess(r, chi.URLParam(r, "threadID"))
	if err != nil {
		writeError(w, err)
		return
	}
	out, err := s.Repo.CreateNodeConversationNotice(r.Context(), scope, c.ID, in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 201, out)
}
func (s *Service) importNodeConversation(w http.ResponseWriter, r *http.Request) {
	var in NodeConversationLegacyRequest
	if err := nodeDecode(w, r, &in, []string{"projectId", "branchId", "targetObjectId", "sourceEntityId", "expectedSourceRevision", "legacyTopicId"}); err != nil {
		writeError(w, err)
		return
	}
	if !personalID(in.ProjectID) || !personalID(in.BranchID) || !personalID(in.TargetObjectID) || !personalID(in.SourceEntityID) || in.ExpectedSourceRevision < 1 || !nodeText(in.LegacyTopicID, 200) {
		writeError(w, nodeError("NODE_CONVERSATION_REQUEST_INVALID", "请选择服务端旧话题及其真实版本"))
		return
	}
	workspace, actor, err := s.access(r, in.ProjectID)
	if err != nil {
		writeError(w, err)
		return
	}
	out, err := s.Repo.ImportNodeConversation(r.Context(), Scope{WorkspaceID: workspace, ActorID: actor, ProjectID: in.ProjectID, BranchID: in.BranchID, ObjectIDs: []string{in.TargetObjectID}}, in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 201, out)
}
