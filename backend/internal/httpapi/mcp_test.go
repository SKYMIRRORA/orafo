package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"testing"
)

func TestMCPTokenScopeAndDomainCommandParity(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(context.Background(), "MCP 制作人", "mcp-test-password")
	if e != nil {
		t.Fatal(e)
	}
	p := ss.Principal
	project, e := store.CreateProject(context.Background(), p, "MCP 工程", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	if e = store.GrantTier(context.Background(), p.WorkspaceID, "yuhua"); e != nil {
		t.Fatal(e)
	}
	readToken, e := store.IssueToken(context.Background(), p, "只读", "read")
	if e != nil {
		t.Fatal(e)
	}
	writeToken, e := store.IssueToken(context.Background(), p, "命令", "write")
	if e != nil {
		t.Fatal(e)
	}
	call := func(token string, method string, params any) domain.Row {
		body, _ := json.Marshal(domain.Row{"jsonrpc": "2.0", "id": 7, "method": method, "params": params})
		req := httptest.NewRequest("POST", "/api/v1/mcp", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		res := asRow(t, w, 200)
		return domain.DecodeRow(res["result"])
	}
	initialized := call(domain.String(readToken, "token"), "initialize", domain.Row{"protocolVersion": "2025-11-25"})
	if initialized["protocolVersion"] != "2025-11-25" {
		t.Fatal(initialized)
	}
	listed := call(domain.String(readToken, "token"), "tools/list", domain.Row{})
	if len(listed["tools"].([]any)) != 11 {
		t.Fatal("tool catalog incomplete")
	}
	cmd := domain.Row{"commandId": domain.ID(), "type": "entity.create", "schemaVersion": 1, "workspaceId": p.WorkspaceID, "projectId": project.ID, "branchId": project.BranchID, "actor": domain.Row{"kind": "user", "id": p.UserID}, "scope": domain.Row{"entityIds": []string{}}, "expectedRevisions": domain.Row{}, "payload": domain.Row{"type": "note", "title": "来自真实 MCP 命令"}, "correlationId": domain.ID()}
	blocked := call(domain.String(readToken, "token"), "tools/call", domain.Row{"name": "project.command", "arguments": cmd})
	if blocked["isError"] != true {
		t.Fatal("read token gained write permission")
	}
	applied := call(domain.String(writeToken, "token"), "tools/call", domain.Row{"name": "project.command", "arguments": cmd})
	if applied["isError"] == true {
		t.Fatal(applied)
	}
	again := call(domain.String(writeToken, "token"), "tools/call", domain.Row{"name": "project.command", "arguments": cmd})
	if domain.DecodeRow(again["structuredContent"])["replayed"] != true {
		t.Fatal("MCP retry did not use domain idempotency")
	}
	snap, e := store.Snapshot(context.Background(), p, project.ID)
	if e != nil || len(snap.Entities) != 1 {
		t.Fatalf("MCP writes diverged: %v %+v", e, snap.Entities)
	}
	cmd["commandId"] = domain.ID()
	cmd["actor"] = domain.Row{"kind": "user", "id": domain.ID()}
	spoof := call(domain.String(writeToken, "token"), "tools/call", domain.Row{"name": "project.command", "arguments": cmd})
	if domain.DecodeRow(spoof["structuredContent"])["code"] != "actor_mismatch" {
		t.Fatal("MCP spoofed actor")
	}
}
func TestOpenAPIGenerationDeterministicAndCurrent(t *testing.T) {
	a, _ := json.MarshalIndent(OpenAPI(), "", "  ")
	b, _ := json.MarshalIndent(OpenAPI(), "", "  ")
	if !bytes.Equal(a, b) {
		t.Fatal("OpenAPI generation is nondeterministic")
	}
	onDisk, e := os.ReadFile(filepath.Join("..", "..", "openapi.json"))
	if e != nil {
		t.Fatal(e)
	}
	if !openAPIContractTextEqual(onDisk, a) {
		t.Fatal("OpenAPI drift: go run ./cmd/contracts")
	}
	for _, name := range []string{"entity.create", "entity.update", "board.move", "take.select", "take.clear", "clip.upsert", "review.openRound", "review.decide", "project.archive", "command.undo"} {
		if _, ok := CommandPayloadSchemas()[name]; !ok {
			t.Fatalf("command missing schema: %s", name)
		}
	}
}

// Only the checked-out text fixture may contain Git's CRLF conversion. Keep
// generated output, field ordering and every other content difference strict.
func openAPIContractTextEqual(onDisk, generated []byte) bool {
	fixture := bytes.ReplaceAll(onDisk, []byte("\r\n"), []byte("\n"))
	return bytes.Equal(bytes.TrimSpace(fixture), bytes.TrimSpace(generated))
}

func TestOpenAPIContractTextComparisonPreservesDriftChecks(t *testing.T) {
	generated := []byte("{\n  \"a\": 1,\n  \"b\": 2\n}")
	for _, fixture := range [][]byte{append(bytes.Clone(generated), '\n'), bytes.ReplaceAll(generated, []byte("\n"), []byte("\r\n"))} {
		if !openAPIContractTextEqual(fixture, generated) {
			t.Fatal("Git checkout line endings caused contract drift")
		}
	}
	for name, fixture := range map[string][]byte{
		"value":      []byte("{\n  \"a\": 3,\n  \"b\": 2\n}"),
		"order":      []byte("{\n  \"b\": 2,\n  \"a\": 1\n}"),
		"formatting": []byte("{\n \"a\": 1,\n  \"b\": 2\n}"),
		"lone CR":    bytes.ReplaceAll(generated, []byte("\n"), []byte("\r")),
	} {
		t.Run(name, func(t *testing.T) {
			if openAPIContractTextEqual(fixture, generated) {
				t.Fatal("non-checkout change bypassed contract drift detection")
			}
		})
	}
}
