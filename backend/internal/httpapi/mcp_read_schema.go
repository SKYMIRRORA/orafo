package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
)

func artifactRefSchema() domain.Row {
	s := briefTypeSchema(reflect.TypeOf(domain.ArtifactRef{}))
	p := s["properties"].(domain.Row)
	p["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	p["kind"] = domain.Row{"type": "string", "const": "asset"}
	for _, k := range []string{"projectId", "branchId", "assetId"} {
		p[k] = UUIDSchema()
	}
	refProps := p["references"].(domain.Row)["items"].(domain.Row)["properties"].(domain.Row)
	refProps["kind"] = domain.Row{"type": "string", "enum": []string{"take", "clip", "export"}}
	refProps["basis"] = domain.Row{"type": "string", "enum": []string{"current", "fixed-export"}}
	access := p["access"].(domain.Row)["properties"].(domain.Row)
	access["public"] = domain.Row{"type": "boolean", "const": false}
	access["expiresAt"] = domain.Row{"type": "null"}
	access["authorization"] = domain.Row{"type": "string", "const": "current-session-or-bearer"}
	access["method"] = domain.Row{"type": "string", "const": "GET"}
	return s
}

func MCPReadTools() []domain.Row {
	id, str := UUIDSchema(), StringSchema()
	anyObject := domain.Row{"type": "object", "additionalProperties": true}
	scope := obj(domain.Row{"workspaceId": id, "projectId": id, "branchId": id}, "workspaceId", "projectId", "branchId")
	input := func(key string) domain.Row {
		return obj(domain.Row{"projectId": id, "branchId": id, key: id}, "projectId", "branchId", key)
	}
	tool := func(name, description string, in, out domain.Row) domain.Row {
		return domain.Row{"name": name, "description": description, "inputSchema": in, "outputSchema": out, "annotations": domain.Row{"readOnlyHint": true, "idempotentHint": true, "destructiveHint": false, "openWorldHint": false}}
	}
	exportIn := input("exportId")
	exportIn["properties"].(domain.Row)["kind"] = domain.Row{"type": "string", "enum": []string{"video", "audio"}}
	exportIn["required"] = []string{"projectId", "branchId", "exportId", "kind"}
	uploadOut := obj(domain.Row{"kind": domain.Row{"type": "string", "const": "upload"}, "id": id, "scope": scope, "status": str, "session": anyObject, "transport": obj(domain.Row{"statusURL": str, "partURLTemplate": str, "completeURL": str, "cancelURL": str, "authorization": str, "binaryTransport": domain.Row{"type": "string", "const": "http"}}, "statusURL", "partURLTemplate", "completeURL", "cancelURL", "authorization", "binaryTransport")}, "kind", "id", "scope", "status", "session", "transport")
	runOut := obj(domain.Row{"kind": domain.Row{"type": "string", "const": "agent-run"}, "id": id, "scope": anyObject, "status": str, "revision": intSchema(), "planRevision": intSchema(), "step": intSchema(), "reason": domain.Row{"type": []string{"string", "null"}}, "createdAt": str, "updatedAt": str, "resultRefs": arr(str), "fixedSources": anyObject, "statusURL": str, "eventsURL": str, "projectPath": str}, "kind", "id", "scope", "status", "revision", "planRevision", "step", "reason", "createdAt", "updatedAt", "resultRefs", "fixedSources", "statusURL", "eventsURL", "projectPath")
	exportOut := obj(domain.Row{"kind": domain.Row{"type": "string", "enum": []string{"video-export", "audio-export"}}, "id": id, "scope": scope, "status": str, "receipt": anyObject, "statusURL": str}, "kind", "id", "scope", "status", "receipt", "statusURL")
	return []domain.Row{
		assetReferenceScanMCPTool(),
		tool("project.creation.inspect", "Read the original current actor's project creation receipt. Never creates or retries. A missing record does not prove an in-flight request failed.", obj(domain.Row{"operationId": domain.Row{"type": "string", "minLength": 1, "maxLength": 128, "pattern": "^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$"}}, "operationId"), briefTypeSchema(reflect.TypeOf(data.ProjectCreationReceipt{}))),
		tool("upload.inspect", "Read one original upload and its verified chunk progress in an explicit project/branch. Binary upload, completion and cancellation use the returned authenticated HTTP routes.", input("uploadId"), uploadOut),
		tool("run.inspect", "Read an existing Agent Run, fixed source versions and original artifact IDs. Does not execute, resume, resend, or create a Run. Media exports use export.inspect.", input("runId"), runOut),
		tool("export.inspect", "Read the original video or audio export receipt and frozen plan identity. Does not create or retry. Explicit kind and branch must match.", exportIn, exportOut),
		tool("artifact.inspect", "Read a private registered ArtifactRef with actual references in the selected branch. The authenticated file route requires current permission; expiresAt:null never means public or perpetual access. No storage URL or credential is returned.", input("assetId"), artifactRefSchema()),
	}
}

func registerMCPReadOpenAPI(paths, schemas domain.Row) {
	schemas["ArtifactRef"] = artifactRefSchema()
	for _, t := range MCPReadTools() {
		name := t["name"].(string)
		schemas["MCP."+name+".Input"] = t["inputSchema"]
		schemas["MCP."+name+".Output"] = t["outputSchema"]
	}
	paths["/mcp"].(domain.Row)["post"].(domain.Row)["x-mcp-read-tools"] = MCPReadTools()
}
