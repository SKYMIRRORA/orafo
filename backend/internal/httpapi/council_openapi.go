package httpapi

import "orafo/internal/domain"

func registerCouncilOpenAPI(paths, schemas domain.Row) {
	text := func(n int) domain.Row { return domain.Row{"type": "string", "maxLength": n} }
	revision := domain.Row{"type": "integer", "minimum": 1}
	hour := domain.Row{"type": "integer", "minimum": 0, "maximum": 23}
	config := domain.Row{"enabled": boolSchema(), "aiEnabled": boolSchema(), "dailyHour": hour, "timezone": text(80), "maxModelCalls": domain.Row{"type": "integer", "minimum": 14, "maximum": 64, "description": "版本1和2仍只接受14至24。新产品团队含只读观察，值日档至少21、全员档至少44；开启开发执行后至少27或50，最多64。旧报告冻结预算不变，次数不是积分。"}, "maxOutputTokens": domain.Row{"type": "integer", "minimum": 256, "maximum": 4000}}
	schemas["CouncilConfig"] = obj(mergeRows(config, domain.Row{"revision": revision}), "enabled", "aiEnabled", "dailyHour", "timezone", "maxModelCalls", "maxOutputTokens", "revision")
	schemas["CouncilConfigInput"] = obj(mergeRows(config, domain.Row{"expectedRevision": revision}), "enabled", "aiEnabled", "dailyHour", "timezone", "maxModelCalls", "maxOutputTokens", "expectedRevision")
	schemas["CouncilSignalInput"] = obj(domain.Row{"id": UUIDSchema(), "kind": domain.Row{"type": "string", "enum": []string{"requirement", "improvement", "error", "market", "competitor", "correction"}}, "title": text(120), "body": text(6000), "evidenceType": domain.Row{"type": "string", "enum": []string{"fact", "observation", "inference"}}, "sourceLabel": text(200), "sourceUrl": text(2000), "observedAt": domain.Row{"type": "string", "format": "date-time"}}, "id", "kind", "title", "body", "evidenceType", "sourceLabel", "observedAt")
	schemas["CouncilReportInput"] = obj(domain.Row{"id": UUIDSchema(), "mode": domain.Row{"type": "string", "enum": []string{"rules", "ai"}}}, "id", "mode")
	schemas["CouncilActionInput"] = obj(domain.Row{"status": domain.Row{"type": "string", "enum": []string{"proposed", "accepted", "in_progress", "verified", "rejected", "deferred"}}, "verification": text(4000), "expectedRevision": revision}, "status", "verification", "expectedRevision")
	stamp := domain.Row{"type": "string", "format": "date-time"}
	array := func(name string) domain.Row { return domain.Row{"type": "array", "items": ref(name)} }
	stringsArray := domain.Row{"type": "array", "items": StringSchema()}
	schemas["CouncilSignal"] = obj(mergeRows(domain.DecodeRow(domain.DecodeRow(schemas["CouncilSignalInput"])["properties"]), domain.Row{"createdAt": stamp}), "id", "kind", "title", "body", "evidenceType", "sourceLabel", "observedAt", "createdAt")
	schemas["CouncilAgent"] = obj(domain.Row{"id": StringSchema(), "name": StringSchema(), "perspective": StringSchema(), "challenge": StringSchema(), "may": StringSchema(), "mustNot": StringSchema(), "deliver": StringSchema()}, "id", "name", "perspective", "challenge")
	schemas["CouncilEvidence"] = obj(domain.Row{"id": StringSchema(), "type": domain.Row{"type": "string", "enum": []string{"fact", "observation", "inference"}}, "label": StringSchema(), "detail": StringSchema(), "source": StringSchema(), "observedAt": stamp}, "id", "type", "label", "detail", "source", "observedAt")
	count := domain.Row{"type": "integer", "minimum": 0}
	schemas["CouncilHealth"] = obj(domain.Row{"projects": count, "activeRuns": count, "failedRuns": count, "unknownRuns": count, "observedAt": stamp, "evidence": array("CouncilEvidence"), "gaps": stringsArray}, "projects", "activeRuns", "failedRuns", "unknownRuns", "observedAt", "evidence", "gaps")
	schemas["CouncilFinding"] = obj(domain.Row{"id": StringSchema(), "title": StringSchema(), "detail": StringSchema(), "severity": domain.Row{"type": "string", "enum": []string{"critical", "warning", "info"}}, "evidenceIds": stringsArray}, "id", "title", "detail", "severity", "evidenceIds")
	schemas["CouncilDiscussion"] = obj(domain.Row{"agentId": StringSchema(), "phase": StringSchema(), "text": StringSchema(), "runId": StringSchema(), "state": StringSchema(), "error": StringSchema()}, "agentId", "phase", "text", "runId", "state")
	schemas["CouncilActionEvent"] = obj(domain.Row{"from": StringSchema(), "to": StringSchema(), "verification": StringSchema(), "actorId": UUIDSchema(), "changedAt": stamp}, "from", "to", "verification", "actorId", "changedAt")
	schemas["CouncilExecutionCheck"] = obj(domain.Row{"name": text(120), "exitCode": domain.Row{"type": "integer"}, "output": text(16384)}, "name", "exitCode", "output")
	schemas["CouncilActionExecution"] = obj(domain.Row{"id": UUIDSchema(), "state": domain.Row{"type": "string", "enum": []string{"queued", "running", "succeeded", "failed", "blocked", "unknown"}}, "runId": UUIDSchema(), "schedulerReportId": UUIDSchema(), "step": domain.Row{"type": "integer", "minimum": 0, "maximum": 6}, "runIds": domain.Row{"type": "array", "maxItems": 6, "items": UUIDSchema()}, "planHash": domain.Row{"type": "string", "pattern": "^[0-9a-f]{64}$"}, "diff": text(65536), "worktreeRef": UUIDSchema(), "changedFiles": domain.Row{"type": "array", "maxItems": 100, "uniqueItems": true, "items": text(512)}, "checks": domain.Row{"type": "array", "maxItems": 16, "items": ref("CouncilExecutionCheck")}, "error": text(4000), "updatedAt": stamp}, "id", "state", "changedFiles", "checks", "updatedAt")
	openAPIMap(schemas["CouncilActionExecution"])["description"] = "Owner-private actual execution receipt. Source contents and frozen patch plans are internal and omitted from HTTP responses. Check success is not user acceptance, merge or deployment. Unknown only inspects original identities."
	schemas["CouncilAction"] = obj(domain.Row{"id": UUIDSchema(), "title": StringSchema(), "rationale": StringSchema(), "priority": StringSchema(), "status": domain.DecodeRow(domain.DecodeRow(schemas["CouncilActionInput"])["properties"])["status"], "verification": StringSchema(), "revision": revision, "history": array("CouncilActionEvent"), "execution": ref("CouncilActionExecution"), "executionAttempts": domain.Row{"type": "array", "maxItems": 32, "items": ref("CouncilActionExecution")}}, "id", "title", "rationale", "priority", "status", "verification", "revision")
	schemas["CouncilCarryoverAction"] = obj(domain.Row{"reportId": UUIDSchema(), "day": domain.Row{"type": "string", "format": "date"}, "action": ref("CouncilAction")}, "reportId", "day", "action")
	schemas["CouncilDevelopmentAction"] = obj(domain.Row{"reportId": UUIDSchema(), "actionId": UUIDSchema(), "executionId": UUIDSchema()}, "reportId", "actionId", "executionId")
	schemas["CouncilReport"] = obj(domain.Row{"id": UUIDSchema(), "day": domain.Row{"type": "string", "format": "date"}, "state": StringSchema(), "engine": domain.Row{"type": "string", "enum": []string{"rules", "ai"}}, "createdAt": stamp, "updatedAt": stamp, "summary": StringSchema(), "config": ref("CouncilConfig"), "health": ref("CouncilHealth"), "signals": array("CouncilSignal"), "findings": array("CouncilFinding"), "discussion": array("CouncilDiscussion"), "actions": array("CouncilAction"), "gaps": stringsArray, "dissent": stringsArray, "revision": revision, "projectId": StringSchema(), "branchId": StringSchema(), "development": array("CouncilEvidence"), "developmentCaptured": boolSchema()}, "id", "day", "state", "engine", "createdAt", "updatedAt", "summary", "config", "health", "signals", "findings", "discussion", "actions", "gaps", "revision", "projectId", "branchId", "developmentCaptured")
	schemas["CouncilCapabilities"] = obj(domain.Row{"schedulerSupported": boolSchema(), "aiSupported": boolSchema(), "externalMonitoring": boolSchema(), "automaticFixes": boolSchema(), "pollSeconds": domain.Row{"type": "integer", "const": 30}}, "schedulerSupported", "aiSupported", "externalMonitoring", "automaticFixes", "pollSeconds")
	schemas["CouncilPermissions"] = obj(domain.Row{"role": domain.Row{"type": "string", "const": "owner"}, "tokenScope": domain.Row{"type": "string", "enum": []string{"", "read", "write"}, "description": "Empty for browser sessions; read blocks council writes the same way as councilAccess."}, "canObserve": boolSchema(), "canRun": boolSchema(), "canAct": boolSchema(), "canConfigure": boolSchema()}, "role", "tokenScope", "canObserve", "canRun", "canAct", "canConfigure")
	schemas["CouncilOverview"] = obj(domain.Row{"config": ref("CouncilConfig"), "roster": array("CouncilAgent"), "signals": array("CouncilSignal"), "reports": array("CouncilReport"), "health": ref("CouncilHealth"), "capabilities": ref("CouncilCapabilities"), "permissions": ref("CouncilPermissions")}, "config", "roster", "signals", "reports", "health", "capabilities", "permissions")
	operation := func(summary, input, output string) domain.Row {
		content := func(name string) domain.Row { return domain.Row{"application/json": domain.Row{"schema": ref(name)}} }
		out := domain.Row{"summary": summary, "description": "Requires an authenticated browser session whose user is in the server-managed developer allowlist and is the current workspace owner. Workspace ownership or a developer billing plan alone does not grant access; bearer access keys are denied.", "security": []domain.Row{{"sessionCookie": []string{}}}, "responses": domain.Row{"200": domain.Row{"description": "Workspace-owner-private journal with actual scoped execution receipts. Frozen source and patch plans are omitted; no automatic merge or deployment.", "content": content(output)}, "default": domain.Row{"description": "Structured error", "content": content("Error")}}}
		if input != "" {
			out["requestBody"] = domain.Row{"required": true, "content": content(input)}
		}
		return out
	}
	paths["/council"] = domain.Row{"get": operation("Owner reads saved council profile, roster, signals, private reports, actual execution receipts, live database health and explicit observe/run/act/configure permissions", "", "CouncilOverview")}
	paths["/council/config"] = domain.Row{"patch": operation("Owner explicitly saves scheduling, roster, metered budget and isolated development opt-in with revision CAS; old reports keep original permissions", "CouncilConfigInput", "CouncilConfig")}
	create := operation("Owner records a dated source as fact, observation or inference; URL is not fetched", "CouncilSignalInput", "CouncilSignal")
	response := create["responses"].(domain.Row)
	response["201"] = response["200"]
	delete(response, "200")
	paths["/council/signals"] = domain.Row{"post": create}
	paths["/council/reports"] = domain.Row{"post": operation("Create or recover this day's original rules or AI report; unique per workspace/day/engine", "CouncilReportInput", "CouncilReport")}
	id := domain.Row{"name": "id", "in": "path", "required": true, "schema": UUIDSchema()}
	action := domain.Row{"name": "actionId", "in": "path", "required": true, "schema": UUIDSchema()}
	paths["/council/reports/{id}"] = domain.Row{"parameters": []domain.Row{id}, "get": operation("Owner reads original report and preserved disagreement", "", "CouncilReport")}
	paths["/council/reports/{id}/actions/{actionId}"] = domain.Row{"parameters": []domain.Row{id, action}, "patch": operation("Owner records acceptance, implementation and verified outcome; never applies code or changes projects", "CouncilActionInput", "CouncilReport")}
	schemas["CouncilValidationError"] = obj(domain.Row{"runId": UUIDSchema(), "phase": StringSchema(), "code": domain.Row{"type": "string", "enum": []string{"invalid_synthesis", "owner_review_rejected"}}, "message": StringSchema(), "recordedAt": stamp}, "runId", "phase", "code", "message", "recordedAt")
	notes := domain.Row{"type": "array", "maxItems": 12, "items": domain.Row{"type": "string", "minLength": 1, "maxLength": 800}}
	schemas["CouncilRepairInput"] = obj(domain.Row{"id": UUIDSchema(), "expectedRevision": revision, "reviewNotes": notes, "reviewRunId": UUIDSchema()}, "id", "expectedRevision")
	schemas["CouncilRepairReview"] = obj(domain.Row{"requestId": UUIDSchema(), "targetRunId": UUIDSchema(), "actorId": UUIDSchema(), "reviewedAt": stamp, "reviewNotes": notes, "previousActions": array("CouncilAction")}, "requestId", "targetRunId", "actorId", "reviewedAt", "reviewNotes", "previousActions")
	schemas["CouncilRepairAuthorization"] = obj(domain.Row{"requestId": UUIDSchema(), "actorId": UUIDSchema(), "approvedAt": stamp, "configRevision": revision, "originalMaxModelCalls": count, "maxRepairs": domain.Row{"type": "integer", "minimum": 1, "maximum": 2}, "maxOutputTokens": domain.Row{"type": "integer", "minimum": 256, "maximum": 4000}, "reviewNotes": notes}, "requestId", "actorId", "approvedAt", "configRevision", "originalMaxModelCalls", "maxRepairs", "maxOutputTokens", "reviewNotes")
	schemas["CouncilRepairEligibility"] = obj(domain.Row{"allowed": boolSchema(), "reason": domain.Row{"type": "string", "enum": []string{"ready", "semantic_review_ready", "actions_disposed", "ai_disabled", "budget_required", "original_incomplete", "synthesis_valid", "report_not_failed", "already_running", "repair_limit_reached", "report_expired"}}, "remaining": domain.Row{"type": "integer", "minimum": 0, "maximum": 2}, "requiresBudgetApproval": boolSchema()}, "allowed", "reason", "remaining", "requiresBudgetApproval")
	props := openAPIMap(openAPIMap(schemas["CouncilReport"])["properties"])
	props["validationErrors"] = array("CouncilValidationError")
	props["repairAuthorization"] = ref("CouncilRepairAuthorization")
	props["repairReviews"] = array("CouncilRepairReview")
	props["repairEligibility"] = ref("CouncilRepairEligibility")
	props["carryoverActions"] = domain.Row{"type": "array", "maxItems": 50, "items": ref("CouncilCarryoverAction")}
	props["carryoverCaptured"] = boolSchema()
	props["developmentAction"] = ref("CouncilDevelopmentAction")
	paths["/council/reports/{id}/repair"] = domain.Row{"parameters": []domain.Row{id}, "post": operation("Owner explicitly authorizes at most two separately metered synthesis repairs after all required original roster Runs succeeded and strict synthesis failed. Original Config and member text are immutable; unknown outcomes only read the same repair Run.", "CouncilRepairInput", "CouncilReport")}

	// Creative Admin (创作管理员) P0 — thin AdminTask journal under council access.
	stampAdmin := domain.Row{"type": "string", "format": "date-time"}
	statusEnum := domain.Row{"type": "string", "enum": []string{"running", "needs_you", "done", "blocked"}}
	eventTypeEnum := domain.Row{"type": "string", "enum": []string{"dispatch", "expand_lock", "accept", "reassign", "ask_you", "blocked", "done"}}
	schemas["AdminTaskEvent"] = obj(domain.Row{"id": StringSchema(), "type": eventTypeEnum, "summary": text(2000), "at": stampAdmin}, "id", "type", "summary", "at")
	schemas["AdminBrief"] = obj(domain.Row{"id": StringSchema(), "goal": text(500), "scopePaths": stringsArray, "outOfScope": stringsArray, "successChecks": stringsArray, "avoidAgents": stringsArray, "gitRules": text(2000), "reportTemplate": text(2000), "decisionChannel": text(200), "planLine": text(500)}, "id", "goal", "planLine")
	schemas["AdminTask"] = obj(domain.Row{"id": UUIDSchema(), "goal": text(500), "status": statusEnum, "summary": text(2000), "createdAt": stampAdmin, "updatedAt": stampAdmin, "reason": text(2000), "nextStep": text(2000), "howToTry": text(2000), "decisionOptions": domain.Row{"type": "array", "minItems": 2, "maxItems": 4, "items": text(200)}, "selectedOption": text(200), "briefId": StringSchema(), "projectId": UUIDSchema(), "events": array("AdminTaskEvent"), "brief": ref("AdminBrief")}, "id", "goal", "status", "summary", "createdAt", "updatedAt", "projectId", "events")
	schemas["AdminTaskCreateInput"] = obj(domain.Row{"id": UUIDSchema(), "goal": text(500), "projectId": UUIDSchema()}, "id", "goal", "projectId")
	schemas["AdminTaskContinueInput"] = obj(domain.Row{"option": text(200)}, "option")
	schemas["AdminTaskTransitionInput"] = obj(domain.Row{"status": statusEnum, "summary": text(2000), "reason": text(2000), "nextStep": text(2000), "howToTry": text(2000), "decisionOptions": domain.Row{"type": "array", "minItems": 2, "maxItems": 4, "items": text(200)}, "eventSummary": text(2000)}, "status", "summary")
	schemas["AdminTaskList"] = obj(domain.Row{"tasks": array("AdminTask")}, "tasks")
	adminOp := func(summary, input, output string, created bool) domain.Row {
		content := func(name string) domain.Row { return domain.Row{"application/json": domain.Row{"schema": ref(name)}} }
		code := "200"
		if created {
			code = "201"
		}
		out := domain.Row{"summary": summary, "description": "Requires an authenticated browser session whose user is in the server-managed developer allowlist and is the current workspace owner. Same access boundary as council. Bearer access keys are denied. Does not enable payment, G-04/Decision product, GPU, or harness.", "security": []domain.Row{{"sessionCookie": []string{}}}, "responses": domain.Row{code: domain.Row{"description": "Owner-private AdminTask journal; user-visible copy must stay goal language.", "content": content(output)}, "default": domain.Row{"description": "Structured error", "content": content("Error")}}}
		if input != "" {
			out["requestBody"] = domain.Row{"required": true, "content": content(input)}
		}
		return out
	}
	adminID := domain.Row{"name": "id", "in": "path", "required": true, "schema": UUIDSchema()}
	projectQ := domain.Row{"name": "projectId", "in": "query", "required": true, "schema": UUIDSchema()}
	listGet := adminOp("Owner lists AdminTasks for a project", "", "AdminTaskList", false)
	listGet["parameters"] = []domain.Row{projectQ}
	paths["/council/admin-tasks"] = domain.Row{"get": listGet, "post": adminOp("Owner creates an AdminTask from a one-line goal", "AdminTaskCreateInput", "AdminTask", true)}
	paths["/council/admin-tasks/{id}"] = domain.Row{"parameters": []domain.Row{adminID}, "get": adminOp("Owner reads one AdminTask with action history", "", "AdminTask", false)}
	paths["/council/admin-tasks/{id}/continue"] = domain.Row{"parameters": []domain.Row{adminID}, "post": adminOp("Owner continues a needs_you or blocked AdminTask with a plain-language option", "AdminTaskContinueInput", "AdminTask", false)}
	paths["/council/admin-tasks/{id}/transition"] = domain.Row{"parameters": []domain.Row{adminID}, "post": adminOp("Owner applies a status transition (needs_you / done / blocked) with plain-language fields", "AdminTaskTransitionInput", "AdminTask", false)}
	registerCouncilObservationOpenAPI(schemas)
}

