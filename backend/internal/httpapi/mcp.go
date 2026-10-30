package httpapi

import (
	"encoding/json"
	"net/http"
	"orafo/internal/domain"
	"strings"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func (s *Server) mcp(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if version := r.Header.Get("MCP-Protocol-Version"); version != "" && version != "2025-11-25" {
		fail(w, r, domain.E("unsupported_protocol", "Supported MCP protocol is 2025-11-25"))
		return
	}
	var req rpcRequest
	if e := decode(w, r, &req); e != nil {
		respond(w, 200, domain.Row{"jsonrpc": "2.0", "id": nil, "error": domain.Row{"code": -32700, "message": "Invalid JSON-RPC request"}})
		return
	}
	if req.JSONRPC != "2.0" {
		respond(w, 200, domain.Row{"jsonrpc": "2.0", "id": req.ID, "error": domain.Row{"code": -32600, "message": "jsonrpc must be 2.0"}})
		return
	}
	reply := func(result any) { respond(w, 200, domain.Row{"jsonrpc": "2.0", "id": req.ID, "result": result}) }
	rpcError := func(code int, message string) {
		respond(w, 200, domain.Row{"jsonrpc": "2.0", "id": req.ID, "error": domain.Row{"code": code, "message": message}})
	}
	if len(req.ID) == 0 {
		if req.Method == "notifications/initialized" || req.Method == "notifications/cancelled" {
			w.WriteHeader(202)
			return
		}
		w.WriteHeader(202)
		return
	}
	switch req.Method {
	case "initialize":
		reply(domain.Row{"protocolVersion": "2025-11-25", "capabilities": domain.Row{"tools": domain.Row{"listChanged": false}}, "serverInfo": domain.Row{"name": "orafo", "version": "0.1.0"}, "instructions": "Call workspace.inspect to obtain your authenticated identity. Select an explicit project ID. All creative writes use project.command with the same frozen scope and revision checks as the studio. Assets remain private."})
	case "ping":
		reply(domain.Row{})
	case "tools/list":
		reply(domain.Row{"tools": MCPTools()})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
			Meta      json.RawMessage `json:"_meta,omitempty"`
		}
		if e := decodeMCPArguments(req.Params, &p); e != nil {
			rpcError(-32602, "Invalid tool arguments")
			return
		}
		result, e := s.callTool(r, p.Name, p.Arguments)
		principal, _ := Principal(r)
		if freshError := s.projectCreationAuthCurrent(r, principal); freshError != nil {
			result = nil
			e = freshError
		}
		if e != nil {
			body := domain.Row{"code": "tool_error", "message": "工具执行失败，请查看服务器诊断日志"}
			if de, ok := e.(*domain.Error); ok {
				body = domain.DecodeRow(de)
			}
			b, _ := json.Marshal(body)
			reply(domain.Row{"isError": true, "content": []domain.Row{{"type": "text", "text": string(b)}}, "structuredContent": body})
			return
		}
		b, _ := json.Marshal(result)
		reply(domain.Row{"content": []domain.Row{{"type": "text", "text": string(b)}}, "structuredContent": result})
	default:
		rpcError(-32601, "Method not found")
	}
}
func MCPTools() []domain.Row {
	object := func(props domain.Row, required ...string) domain.Row {
		return domain.Row{"type": "object", "properties": props, "required": required, "additionalProperties": false}
	}
	base := []domain.Row{{"name": "workspace.inspect", "description": "Read the authenticated user and workspace identity; returns no credentials.", "inputSchema": object(domain.Row{}), "annotations": domain.Row{"readOnlyHint": true}}, {"name": "project.list", "description": "List projects accessible to the current principal.", "inputSchema": object(domain.Row{}), "annotations": domain.Row{"readOnlyHint": true}}, {"name": "project.inspect", "description": "Read a consistent project snapshot with objects, candidates and usages.", "inputSchema": object(domain.Row{"projectId": UUIDSchema(), "branchId": UUIDSchema()}, "projectId"), "annotations": domain.Row{"readOnlyHint": true}}, {"name": "project.create", "description": "Create an explicitly named project with an idempotency key.", "inputSchema": object(domain.Row{"name": StringSchema(), "kind": domain.Row{"type": "string", "enum": []string{"blank", "visual", "narrative", "audio"}}, "description": StringSchema(), "operationId": StringSchema()}, "name", "kind", "operationId"), "annotations": domain.Row{"readOnlyHint": false, "idempotentHint": true}}, {"name": "project.command", "description": "Execute one documented domain command. The authenticated actor, project scope, expected revisions, constraints and idempotency are enforced. Cannot register unverified assets or self-grant permissions.", "inputSchema": CommandSchema(), "annotations": domain.Row{"readOnlyHint": false, "idempotentHint": true}}}
	return append(base, MCPReadTools()...)
}
func (s *Server) callTool(r *http.Request, name string, args json.RawMessage) (any, error) {
	p, _ := Principal(r)
	strict := func(dst any) error { return decodeMCPArguments(args, dst) }
	switch name {
	case "workspace.inspect", "project.list":
		var empty struct{}
		if e := strict(&empty); e != nil {
			return nil, e
		}
		if name == "workspace.inspect" {
			ss, ok := Session(r)
			if !ok {
				return nil, domain.E("authentication_required", "未登录或会话已过期")
			}
			return domain.Row{"user": ss.User, "workspace": ss.Workspace}, nil
		}
		projects, e := s.Store.ListProjects(r.Context(), p)
		return domain.Row{"projects": projects}, e
	case "project.inspect":
		var b struct {
			ProjectID string `json:"projectId"`
			BranchID  string `json:"branchId"`
		}
		if e := strict(&b); e != nil {
			return nil, e
		}
		return s.Store.SnapshotBranch(r.Context(), p, b.ProjectID, b.BranchID)
	case "project.create":
		var b struct {
			Name        string `json:"name"`
			Kind        string `json:"kind"`
			Description string `json:"description"`
			OperationID string `json:"operationId"`
		}
		if e := strict(&b); e != nil {
			return nil, e
		}
		if b.OperationID == "" {
			return nil, domain.E("invalid_argument", "operationId 必填")
		}
		return s.Store.CreateProjectOperation(r.Context(), p, b.Name, b.Kind, b.Description, b.OperationID)
	case "project.command":
		var c domain.Command
		if e := strict(&c); e != nil {
			return nil, e
		}
		if strings.HasPrefix(c.Type, "asset.") {
			return nil, domain.E("forbidden", "请通过经过验证的上传接口登记素材")
		}
		return s.Store.Execute(r.Context(), p, c)
	default:
		return s.callReadTool(r, name, args)
	}
}
