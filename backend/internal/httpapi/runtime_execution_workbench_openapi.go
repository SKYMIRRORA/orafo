package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
)

func registerExecutionWorkbenchOpenAPI(paths, schemas domain.Row) {
	b := runtimeCoreTypes{schemas}
	for name, value := range map[string]any{
		"ExecutionWorkspace": harness.ExecutionWorkspace{}, "ExecutionCheckpoint": harness.ExecutionCheckpoint{},
		"ExecutionWorkspaceCreate": harness.CreateExecutionWorkspaceRequest{}, "ExecutionWorkspaceLease": harness.ExecutionWorkspaceLeaseRequest{},
		"ExecutionCheckpointSave": harness.SaveExecutionCheckpointRequest{}, "ExecutionCheckpointRestore": harness.RestoreExecutionCheckpointRequest{},
		"ExecutionWebRequest": harness.WebReadRequestV1{}, "ExecutionWebDetail": harness.WebReadDetailV1{},
		"ExecutionCollaborationRequest": harness.CollaborationRequest{}, "ExecutionCollaborationPrepared": harness.CollaborationPrepared{},
		"ExecutionCollaborationAdmission": harness.CollaborationAdmission{}, "ExecutionCollaborationDetail": harness.CollaborationDetail{},
		"ExecutionCollaborationPlan": harness.ProductionPlan{}, "ExecutionCollaborationControl": harness.ProductionInput{},
		"ExecutionCollaborationInputReceipt": harness.ProductionInput{},
	} {
		schemas[name] = b.object(reflect.TypeOf(value), false)
	}
	for name, required := range map[string][]string{
		"ExecutionWorkspaceCreate":        {"id", "projectId", "branchId", "name"},
		"ExecutionWorkspaceLease":         {"id", "ownerId", "expectedRevision", "expectedEpoch"},
		"ExecutionCheckpointSave":         {"id", "runId", "expectedRevision", "leaseEpoch"},
		"ExecutionCheckpointRestore":      {"id", "checkpointId", "expectedRevision", "leaseEpoch", "ownerId"},
		"ExecutionWebRequest":             {"id", "sessionId", "projectId", "branchId", "urls"},
		"ExecutionCollaborationRequest":   {"commandId", "projectId", "branchId", "targetObjectId", "expectedObjectRevision", "goal", "urls", "python", "limits"},
		"ExecutionCollaborationAdmission": {"commandId", "prepareCommandId", "expectedInputDigest", "expectedQuoteDigest", "approveMaxCredits"},
	} {
		schemas[name].(domain.Row)["required"] = required
	}
	control := schemas["ExecutionCollaborationControl"].(domain.Row)
	for _, name := range []string{"planId", "actorId", "receipt", "result", "receivedAt", "appliedAt", "changes", "returns"} {
		delete(control["properties"].(domain.Row), name)
	}
	control["required"] = []string{"messageId", "kind", "taskIds", "expectedPlanRevision", "expectedTaskRevisions"}
	control["properties"].(domain.Row)["kind"] = domain.Row{"type": "string", "enum": []string{"pause", "resume", "cancel", "rework", "finish"}}
	web := schemas["ExecutionWebRequest"].(domain.Row)["properties"].(domain.Row)
	web["urls"] = domain.Row{"type": "array", "minItems": 1, "maxItems": 4, "uniqueItems": true, "items": domain.Row{"type": "string", "format": "uri", "pattern": "^https://", "description": "Exact canonical public URL; no credentials, query, fragment or custom port. Every DNS result and every explicit redirect target is checked and pinned."}}
	content := func(schema domain.Row) domain.Row {
		return domain.Row{"application/json": domain.Row{"schema": schema}}
	}
	set := func(path, verb, summary, status string, result domain.Row, request string, params ...string) {
		op := domain.Row{"summary": summary, "description": "Current authenticated author, workspace, project and exact branch are checked. Cookie writes require CSRF. Immutable original IDs and request digests survive lost responses. Unknown external operations only reconcile the original ID. Source revocation, changed profile, stale lease epoch or task generation reject new effects. Resources and collaboration artifacts remain private candidates and never adopt a Take.", "responses": domain.Row{status: domain.Row{"description": "Original durable receipt; admission is not completion", "content": content(result)}}}
		for _, code := range []string{"400", "401", "403", "404", "409", "410", "503"} {
			op["responses"].(domain.Row)[code] = domain.Row{"description": "Rejected or original outcome requires reconciliation; preserve original identity", "content": content(ref("RuntimeSandboxError"))}
		}
		if request != "" {
			op["requestBody"] = domain.Row{"required": true, "content": content(ref(request))}
		}
		if len(params) > 0 {
			p := []domain.Row{}
			for _, name := range params {
				schema := UUIDSchema()
				if name == "slot" {
					schema = StringSchema()
				}
				p = append(p, domain.Row{"name": name, "in": "path", "required": true, "schema": schema})
			}
			op["parameters"] = p
		}
		item, ok := paths[path].(domain.Row)
		if !ok {
			item = domain.Row{}
			paths[path] = item
		}
		item[verb] = op
	}
	ws := obj(domain.Row{"workspace": ref("ExecutionWorkspace")}, "workspace")
	cp := obj(domain.Row{"checkpoint": ref("ExecutionCheckpoint")}, "checkpoint")
	set("/runtime/sandbox/workspaces/", "post", "Create an author-private seven-day execution workspace", "201", ws, "ExecutionWorkspaceCreate")
	set("/runtime/sandbox/workspaces/", "get", "List current author's project execution workspaces", "200", obj(domain.Row{"workspaces": arr(ref("ExecutionWorkspace"))}, "workspaces"), "")
	set("/runtime/sandbox/workspaces/{workspaceID}", "get", "Read exact execution workspace revision and lease epoch", "200", ws, "", "workspaceID")
	set("/runtime/sandbox/workspaces/{workspaceID}/leases", "post", "Acquire one writer lease with original owner Run and CAS", "200", ws, "ExecutionWorkspaceLease", "workspaceID")
	set("/runtime/sandbox/workspaces/{workspaceID}/checkpoints", "get", "List immutable source-fenced checkpoints", "200", obj(domain.Row{"checkpoints": arr(ref("ExecutionCheckpoint"))}, "checkpoints"), "", "workspaceID")
	set("/runtime/sandbox/workspaces/{workspaceID}/checkpoints", "post", "Explicitly save verified sealed Python outputs under current writer epoch", "201", cp, "ExecutionCheckpointSave", "workspaceID")
	set("/runtime/sandbox/workspaces/{workspaceID}/checkpoints/{checkpointID}", "get", "Read immutable checkpoint manifest and validate source pins", "200", cp, "", "workspaceID", "checkpointID")
	set("/runtime/sandbox/workspaces/{workspaceID}/restore", "post", "Restore a checkpoint base without replaying any previous command", "200", ws, "ExecutionCheckpointRestore", "workspaceID")
	set("/runtime/sandbox/workspaces/{workspaceID}/commands/{commandID}", "get", "Read original lease/save/restore command receipt after uncertain transport", "200", obj(domain.Row{"command": ref("RuntimeCoreJSONValue")}, "command"), "", "workspaceID", "commandID")
	set("/runtime/sandbox/workspaces/{workspaceID}/checkpoints/{checkpointID}/files/{slot}", "get", "Read actual immutable checkpoint bytes under source and author fences", "200", StringSchema(), "", "workspaceID", "checkpointID", "slot")
	set("/runtime/sandbox/web-reads", "post", "Read one to four approved public HTTPS pages in an isolated Chromium", "202", obj(domain.Row{"run": ref("RuntimeRunRead"), "webRead": ref("ExecutionWebDetail")}, "run", "webRead"), "ExecutionWebRequest")
	set("/runtime/runs/{runID}/web-read", "get", "Read original web Run, observed pages and verified resource receipts", "200", obj(domain.Row{"webRead": ref("ExecutionWebDetail"), "resources": arr(ref("RuntimeCoreJSONValue"))}, "webRead", "resources"), "", "runID")
	set("/runtime/runs/{runID}/web-read/resources/{slot}", "get", "Read original HTML, Chromium DOM, text, PNG or report bytes", "200", StringSchema(), "", "runID", "slot")
	set("/runtime/collaborations/prepare", "post", "Freeze researcher, analyst and reviewer input, source, code, budget and catalog quote", "200", ref("ExecutionCollaborationPrepared"), "ExecutionCollaborationRequest")
	set("/runtime/collaborations/preparations/{prepareID}", "get", "Recover exact author's frozen preparation without starting a plan", "200", ref("ExecutionCollaborationPrepared"), "", "prepareID")
	set("/runtime/collaborations/admit", "post", "Admit the approved exact input digest and catalog monetary ceiling", "202", ref("ExecutionCollaborationPlan"), "ExecutionCollaborationAdmission")
	set("/runtime/collaborations/admissions/{commandID}", "get", "Recover the original admission command's plan without re-dispatch", "200", ref("ExecutionCollaborationPlan"), "", "commandID")
	set("/runtime/collaborations/plans", "get", "List current author's scoped collaboration plans", "200", obj(domain.Row{"plans": arr(ref("ExecutionCollaborationPlan"))}, "plans"), "")
	set("/runtime/collaborations/plans/{planID}", "get", "Read actual tasks, generations, candidates, dependency contexts, receipts and aggregate budget", "200", ref("ExecutionCollaborationDetail"), "", "planID")
	set("/runtime/collaborations/plans/{planID}/inputs", "post", "Pause, resume, cancel with child stop proof, rework selected descendants, or finish preserving candidates", "202", ref("ExecutionCollaborationPlan"), "ExecutionCollaborationControl", "planID")
	set("/runtime/collaborations/plans/{planID}/inputs/{messageID}", "get", "Recover the exact original collaboration control receipt", "200", obj(domain.Row{"input": ref("ExecutionCollaborationInputReceipt")}, "input"), "", "planID", "messageID")
	for _, path := range []string{"/runtime/sandbox/workspaces/", "/runtime/collaborations/plans"} {
		op := paths[path].(domain.Row)["get"].(domain.Row)
		op["parameters"] = []domain.Row{{"name": "projectId", "in": "query", "required": true, "schema": UUIDSchema()}, {"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
	}
	for _, path := range []string{"/runtime/sandbox/workspaces/{workspaceID}/checkpoints/{checkpointID}/files/{slot}", "/runtime/runs/{runID}/web-read/resources/{slot}"} {
		op := paths[path].(domain.Row)["get"].(domain.Row)
		op["responses"].(domain.Row)["200"] = domain.Row{"description": "Verified private no-store bytes, nosniff, attachment and sandbox CSP", "content": domain.Row{"application/json": domain.Row{"schema": ref("RuntimeCoreJSONValue")}, "text/plain": domain.Row{"schema": StringSchema()}, "text/html": domain.Row{"schema": StringSchema()}, "image/png": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}}
	}
}
