package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"net/url"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"unicode/utf8"
)

// MCP arguments must be a single object. JSON decoders otherwise accept null,
// trailing objects and repeated keys, all unsafe for durable identity recovery.
func decodeMCPArguments(raw json.RawMessage, dst any) error {
	bad := func() error {
		return domain.E("invalid_argument", "工具参数必须为单一对象，不能含未知或重复字段")
	}
	if !utf8.Valid(raw) || len(raw) == 0 {
		return bad()
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var walk func() error
	walk = func() error {
		t, e := d.Token()
		if e != nil {
			return e
		}
		if delim, ok := t.(json.Delim); ok {
			switch delim {
			case '{':
				seen := map[string]bool{}
				for d.More() {
					key, e := d.Token()
					if e != nil {
						return e
					}
					k, ok := key.(string)
					if !ok || seen[k] {
						return bad()
					}
					seen[k] = true
					if e = walk(); e != nil {
						return e
					}
				}
				_, e = d.Token()
				return e
			case '[':
				for d.More() {
					if e = walk(); e != nil {
						return e
					}
				}
				_, e = d.Token()
				return e
			default:
				return bad()
			}
		}
		return nil
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return bad()
	}
	if e := walk(); e != nil {
		return bad()
	}
	if _, e := d.Token(); e != io.EOF {
		return bad()
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(&struct{}{}) != io.EOF {
		return bad()
	}
	return nil
}

type mcpScope struct {
	ProjectID string `json:"projectId"`
	BranchID  string `json:"branchId"`
}
type mcpReadBuffer struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	overflow bool
}

func (w *mcpReadBuffer) Header() http.Header { return w.header }
func (w *mcpReadBuffer) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}
func (w *mcpReadBuffer) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	if w.body.Len()+len(b) > 2<<20 {
		w.overflow = true
		return 0, io.ErrShortBuffer
	}
	return w.body.Write(b)
}

// Only callers below construct paths, from validated IDs. This is an in-process
// adapter to existing authenticated GET handlers, never a caller-selected proxy.
func (s *Server) mcpReadHTTP(r *http.Request, route string) (domain.Row, error) {
	u, e := url.Parse(route)
	if e != nil || u.IsAbs() || u.Host != "" {
		return nil, domain.E("invalid_argument", "读取路由无效")
	}
	child, e := http.NewRequestWithContext(context.WithValue(r.Context(), chi.RouteCtxKey, (*chi.Context)(nil)), http.MethodGet, route, nil)
	if e != nil {
		return nil, e
	}
	for _, key := range []string{"Authorization", "Cookie", "Origin"} {
		if v := r.Header.Get(key); v != "" {
			child.Header.Set(key, v)
		}
	}
	w := &mcpReadBuffer{header: make(http.Header)}
	s.ServeHTTP(w, child)
	if w.overflow {
		return nil, domain.E("response_too_large", "原记录超过工具单次读取上限，请使用受控 HTTP 入口")
	}
	var body domain.Row
	if json.Unmarshal(w.body.Bytes(), &body) != nil {
		return nil, domain.E("read_unavailable", "原记录暂时无法读取")
	}
	if w.status < 200 || w.status >= 300 {
		code := domain.String(body, "code")
		nested := domain.DecodeRow(body["error"])
		if code == "" {
			code = domain.String(nested, "code")
		}
		switch {
		case w.status == 401:
			return nil, domain.E("unauthenticated", "当前凭据不可用")
		case w.status == 403:
			return nil, domain.E("forbidden", "当前权限不允许读取原记录")
		case w.status == 404 || code == "NOT_FOUND":
			return nil, domain.E("not_found", "暂未找到原记录；请保留原操作身份，不代表在途请求已经失败")
		case code == "render_plan_rejected" || code == "audio_render_rejected":
			return nil, &domain.Error{Code: code, Message: domain.String(body, "message"), Details: body["details"]}
		case code == "EXPERIMENT_RESULT_ROUTE_REQUIRED":
			return nil, domain.E("forbidden", "实验样本须通过原实验入口核验")
		default:
			return nil, domain.E("read_unavailable", "原记录暂时无法读取，请使用原身份稍后核验")
		}
	}
	return body, nil
}

func (s *Server) callReadTool(r *http.Request, name string, raw json.RawMessage) (any, error) {
	if name == "asset.references.inspect" {
		return s.mcpAssetReferenceScan(r, raw)
	}
	p, _ := Principal(r)
	if name == "project.creation.inspect" {
		var a struct {
			OperationID string `json:"operationId"`
		}
		if e := decodeMCPArguments(raw, &a); e != nil {
			return nil, e
		}
		if e := data.ValidateProjectCreationOperation(a.OperationID); e != nil {
			return nil, e
		}
		return s.mcpReadHTTP(r, "/api/v1/project-creation-requests/"+url.PathEscape(a.OperationID))
	}
	var a struct {
		mcpScope
		UploadID string `json:"uploadId,omitempty"`
		RunID    string `json:"runId,omitempty"`
		ExportID string `json:"exportId,omitempty"`
		AssetID  string `json:"assetId,omitempty"`
		Kind     string `json:"kind,omitempty"`
	}
	// Decode against each exact tool schema rather than accepting a common superset.
	var id string
	switch name {
	case "upload.inspect":
		var in struct {
			mcpScope
			UploadID string `json:"uploadId"`
		}
		if e := decodeMCPArguments(raw, &in); e != nil {
			return nil, e
		}
		a.mcpScope = in.mcpScope
		id = in.UploadID
	case "run.inspect":
		var in struct {
			mcpScope
			RunID string `json:"runId"`
		}
		if e := decodeMCPArguments(raw, &in); e != nil {
			return nil, e
		}
		a.mcpScope = in.mcpScope
		id = in.RunID
	case "export.inspect":
		var in struct {
			mcpScope
			ExportID string `json:"exportId"`
			Kind     string `json:"kind"`
		}
		if e := decodeMCPArguments(raw, &in); e != nil {
			return nil, e
		}
		a.mcpScope = in.mcpScope
		id = in.ExportID
		a.Kind = in.Kind
		if a.Kind != "video" && a.Kind != "audio" {
			return nil, domain.E("invalid_argument", "kind 必须明确为 video 或 audio")
		}
	case "artifact.inspect":
		var in struct {
			mcpScope
			AssetID string `json:"assetId"`
		}
		if e := decodeMCPArguments(raw, &in); e != nil {
			return nil, e
		}
		a.mcpScope = in.mcpScope
		id = in.AssetID
	default:
		return nil, domain.E("tool_not_found", "Unknown tool")
	}
	if !data.ValidExternalID(id) {
		return nil, domain.E("invalid_argument", "原记录 ID 必须为规范 UUID")
	}
	if e := s.Store.CheckExternalReadScope(r.Context(), p, a.ProjectID, a.BranchID); e != nil {
		return nil, e
	}
	if name == "artifact.inspect" {
		return s.Store.ExternalArtifact(r.Context(), p, a.ProjectID, a.BranchID, id)
	}
	var route string
	switch name {
	case "upload.inspect":
		route = "/api/v1/uploads/" + id
	case "run.inspect":
		route = "/api/v1/runtime/runs/" + id
	case "export.inspect":
		route = "/api/v1/projects/" + a.ProjectID + "/render/" + id
		if a.Kind == "audio" {
			route = "/api/v1/projects/" + a.ProjectID + "/audio-renders/" + id
		}
	}
	var body domain.Row
	var e error
	if name == "upload.inspect" {
		// The existing HTTP GET reconciles interrupted upload commits. A read-only
		// tool uses the same service authorization and query without that write.
		session, err := s.Uploads.Inspect(r.Context(), p, id)
		e = err
		if err == nil {
			raw, err := json.Marshal(session)
			e = err
			if err == nil {
				e = json.Unmarshal(raw, &body)
			}
		}
	} else {
		body, e = s.mcpReadHTTP(r, route)
	}
	if e != nil {
		if de, ok := e.(*domain.Error); ok && (de.Code == "render_plan_rejected" || de.Code == "audio_render_rejected") {
			if !mcpExportRejectionMatches(p, a.mcpScope, id, a.Kind, de) {
				return nil, domain.E("not_found", "原记录不属于指定项目与方案")
			}
			// Rejections release the original request too, so apply the same fresh
			// project/branch authorization as successful receipts before returning.
			if e := s.Store.CheckExternalReadScope(r.Context(), p, a.ProjectID, a.BranchID); e != nil {
				return nil, e
			}
		}
		return nil, e
	}
	project, branch := domain.String(body, "projectId"), domain.String(body, "branchId")
	if name == "run.inspect" {
		scope := domain.DecodeRow(body["scope"])
		project, branch = domain.String(scope, "projectId"), domain.String(scope, "branchId")
		if domain.String(scope, "workspaceId") != p.WorkspaceID {
			return nil, domain.E("not_found", "运行不属于当前工作区")
		}
	}
	// Older video receipts have no projectId; their original handler authorizes
	// and looks up by the path project. Branch remains checked against the receipt.
	if name == "export.inspect" && a.Kind == "video" && project == "" {
		project = a.ProjectID
	}
	if project != a.ProjectID || branch != a.BranchID || domain.String(body, "id") != id {
		return nil, domain.E("not_found", "原记录不属于指定项目与方案")
	}
	if e = s.Store.CheckExternalReadScope(r.Context(), p, a.ProjectID, a.BranchID); e != nil {
		return nil, e
	}
	scope := domain.Row{"workspaceId": p.WorkspaceID, "projectId": a.ProjectID, "branchId": a.BranchID}
	switch name {
	case "upload.inspect":
		return domain.Row{"kind": "upload", "id": id, "scope": scope, "status": body["state"], "session": body, "transport": domain.Row{"statusURL": route, "partURLTemplate": route + "/parts/{part}?sha256={sha256}", "completeURL": route + "/complete", "cancelURL": route + "/cancel", "authorization": "current-session-or-bearer", "binaryTransport": "http"}}, nil
	case "run.inspect":
		result := domain.DecodeRow(body["result"])
		refs := []string{}
		if rr, ok := result["artifactRefs"].([]any); ok {
			for _, v := range rr {
				ref, ok := v.(string)
				kind, value, found := strings.Cut(ref, ":")
				if ok && found && (kind == "take" || kind == "asset") && data.ValidExternalID(value) {
					refs = append(refs, ref)
				}
			}
		}
		prompt := domain.DecodeRow(body["prompt"])
		return domain.Row{"kind": "agent-run", "id": id, "scope": body["scope"], "status": body["state"], "revision": body["revision"], "planRevision": body["planRevision"], "step": body["step"], "reason": body["reason"], "createdAt": body["createdAt"], "updatedAt": body["updatedAt"], "resultRefs": refs, "fixedSources": domain.Row{"prompt": domain.Row{"id": prompt["id"], "version": prompt["version"]}, "method": body["method"], "frozenPrompt": body["frozenPrompt"], "brief": body["brief"]}, "statusURL": route, "eventsURL": route + "/events", "projectPath": "/project/" + a.ProjectID + "?branch=" + a.BranchID}, nil
	default:
		return domain.Row{"kind": a.Kind + "-export", "id": id, "scope": scope, "status": body["status"], "receipt": body, "statusURL": route}, nil
	}
}

// The two durable admission contracts deliberately store identity at different
// levels: V5 has top-level ID/actor/workspace, audio includes them in request.
// Decode the actual DTOs instead of guessing a shared request shape. The reused
// HTTP handlers remain responsible for validating the persisted proof itself.
func mcpExportRejectionMatches(p data.Principal, scope mcpScope, id, kind string, de *domain.Error) bool {
	details := domain.DecodeRow(de.Details)
	switch {
	case kind == "video" && de.Code == "render_plan_rejected":
		raw, e := json.Marshal(details["renderAdmission"])
		var v data.RenderAdmissionRejectionV5
		return e == nil && json.Unmarshal(raw, &v) == nil && v.Kind == data.RenderKindV5 && v.SchemaVersion == 5 && v.State == "rejected" && v.ID == id && v.ActorID == p.UserID && v.WorkspaceID == p.WorkspaceID && v.ProjectID == scope.ProjectID && v.Request.BranchID == scope.BranchID
	case kind == "audio" && de.Code == "audio_render_rejected":
		raw, e := json.Marshal(details["audioAdmission"])
		var v data.AudioDeliveryAdmissionRejection
		return e == nil && json.Unmarshal(raw, &v) == nil && v.Kind == domain.AudioRenderKindV1 && v.SchemaVersion == 1 && v.State == "rejected" && v.Request.ID == id && v.Request.ActorID == p.UserID && v.Request.WorkspaceID == p.WorkspaceID && v.ProjectID == scope.ProjectID && v.Request.BranchID == scope.BranchID
	default:
		return false
	}
}
