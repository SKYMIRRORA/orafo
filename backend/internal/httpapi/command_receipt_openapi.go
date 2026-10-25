package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"reflect"
)

func registerCompleteReceiptsOpenAPI(paths, schemas domain.Row) {
	registerProductCreateReceiptOpenAPI(paths, schemas)
	operation := func(summary string, _ any, result domain.Row) domain.Row {
		return domain.Row{"summary": summary, "responses": domain.Row{"200": domain.Row{"description": "Complete original receipt", "content": domain.Row{"application/json": domain.Row{"schema": result}}}, "409": domain.Row{"description": "Original identity collision"}, "503": domain.Row{"description": "Temporary or incomplete receipt; preserve original identity"}}}
	}
	constant := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	version := domain.Row{"type": "integer", "const": 1}
	digest := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	date := domain.Row{"type": "string", "format": "date-time"}
	null := domain.Row{"type": "null"}
	request := briefTypeSchema(reflect.TypeOf(harness.ProtectedImageRunRequest{}))
	rp := request["properties"].(domain.Row)
	rp["admissionVersion"] = version
	rp["modality"] = constant("image")
	rp["mode"] = constant("delegate")
	rp["imageEdit"] = obj(domain.Row{"sourceAssetId": UUIDSchema(), "sourceTakeId": UUIDSchema(), "maskAssetId": UUIDSchema()}, "sourceAssetId", "sourceTakeId", "maskAssetId")
	budget := rp["budget"].(domain.Row)["properties"].(domain.Row)
	for _, key := range []string{"maxSteps", "maxImages"} {
		budget[key] = domain.Row{"type": "integer", "const": 1}
	}
	for _, key := range []string{"maxAudio", "maxVideos"} {
		budget[key] = domain.Row{"type": "integer", "const": 0}
	}
	schemas["ProtectedImageRunRequest"] = request
	schemas["ProtectedImageSpec"] = obj(domain.Row{"sourceAssetId": UUIDSchema(), "sourceTakeId": UUIDSchema(), "maskAssetId": UUIDSchema(), "maskMeaning": constant(gateway.MaskMeaning), "sourceSha256": digest, "maskSha256": digest, "width": intSchema(), "height": intSchema(), "sourceTakeRevision": intSchema()}, "sourceAssetId", "sourceTakeId", "maskAssetId", "maskMeaning", "sourceSha256", "maskSha256", "width", "height", "sourceTakeRevision")
	schemas["ImageEditProviderPlanV1"] = obj(domain.Row{"schemaVersion": version, "adapter": constant(gateway.SeedreamEditAdapter), "model": constant(gateway.SeedreamEditModel), "configurationDigest": digest, "preservation": constant("local-mask-composite-v1")}, "schemaVersion", "adapter", "model", "configurationDigest", "preservation")
	schemas["ProtectedImageSpec"].(domain.Row)["properties"].(domain.Row)["providerPlan"] = ref("ImageEditProviderPlanV1")
	// Use the actual wire enum, not a descriptive label.
	schemas["ProtectedImageSpec"].(domain.Row)["properties"].(domain.Row)["maskMeaning"] = constant(gateway.MaskMeaning)
	admissions := []domain.Row{}
	commands := []domain.Row{}
	for _, state := range []string{"accepted", "rejected", "not_found", "legacy_unverifiable"} {
		suffix := map[string]string{"accepted": "Accepted", "rejected": "Rejected", "not_found": "NotFound", "legacy_unverifiable": "LegacyUnverifiable"}[state]
		p := domain.Row{"kind": constant("harness-run-admission"), "schemaVersion": version, "profile": constant("protected-image-edit"), "state": constant(state), "scope": ref("HarnessStoryOutlineIdentity"), "runId": UUIDSchema(), "request": ref("ProtectedImageRunRequest"), "canonicalRequest": StringSchema(), "requestHash": digest, "frozenImageEdit": ref("ProtectedImageSpec"), "imageEditInputDigest": digest, "code": StringSchema(), "message": StringSchema(), "recordedAt": date}
		if state == "accepted" {
			p["code"] = constant("RUN_ACCEPTED")
		}
		if state != "accepted" {
			p["frozenImageEdit"] = null
			p["imageEditInputDigest"] = constant("")
		}
		if state == "rejected" {
			p["code"] = domain.Row{"type": "string", "enum": []string{"IMAGE_EDIT_SOURCE_CHANGED", "IMAGE_EDIT_INVALID"}}
		}
		if state == "not_found" || state == "legacy_unverifiable" {
			p["request"] = null
			p["canonicalRequest"] = constant("")
			p["requestHash"] = constant("")
			p["recordedAt"] = null
			p["code"] = constant(map[string]string{"not_found": "RUN_ADMISSION_NOT_FOUND", "legacy_unverifiable": "RUN_LEGACY_UNVERIFIABLE"}[state])
		}
		name := "RunAdmission" + suffix
		schemas[name] = obj(p, "kind", "schemaVersion", "profile", "state", "scope", "runId", "request", "canonicalRequest", "requestHash", "frozenImageEdit", "imageEditInputDigest", "code", "message", "recordedAt")
		admissions = append(admissions, ref(name))
		cp := domain.Row{"kind": constant("command-receipt"), "schemaVersion": version, "state": constant(state), "identity": ref("FilmCommandIdentityV1"), "request": ref("Command"), "canonicalRequest": StringSchema(), "requestHash": digest, "result": ref("CommandResult"), "recordedAt": date, "undoneBy": nullable(UUIDSchema()), "code": StringSchema(), "message": StringSchema(), "retryable": domain.Row{"type": "boolean", "const": false}}
		if state == "accepted" {
			cp["code"] = constant("COMMAND_ACCEPTED")
		}
		if state != "accepted" {
			cp["result"] = null
			cp["undoneBy"] = null
		}
		if state == "rejected" {
			cp["code"] = domain.Row{"type": "string", "enum": []string{"revision_conflict", "undo_conflict", "not_undoable", "not_found", "invalid_argument", "no_change", "scope_mismatch", "constraint_violation"}}
		}
		if state == "not_found" || state == "legacy_unverifiable" {
			cp["request"] = null
			cp["canonicalRequest"] = constant("")
			cp["requestHash"] = constant("")
			cp["recordedAt"] = null
			cp["code"] = constant(map[string]string{"not_found": "COMMAND_NOT_FOUND", "legacy_unverifiable": "COMMAND_LEGACY_UNVERIFIABLE"}[state])
		}
		name = "CommandReceipt" + suffix
		schemas[name] = obj(cp, "kind", "schemaVersion", "state", "identity", "request", "canonicalRequest", "requestHash", "result", "recordedAt", "undoneBy", "code", "message", "retryable")
		commands = append(commands, ref(name))
	}
	schemas["RunAdmission"] = domain.Row{"oneOf": admissions}
	schemas["CommandReceiptV1"] = domain.Row{"oneOf": commands}
	base := schemas["HarnessFilmRun"].(domain.Row)
	run := obj(domain.Row{}, "id", "sessionId", "scope", "goal", "modality", "mode", "state", "revision", "planRevision", "budget", "step", "result", "prompt", "createdAt", "updatedAt", "imageEdit", "protectedImageAdmissionVersion")
	runp := run["properties"].(domain.Row)
	for k, v := range base["properties"].(domain.Row) {
		if k != "filmSelection" {
			runp[k] = v
		}
	}
	runp["imageEdit"] = ref("ProtectedImageSpec")
	runp["protectedImageAdmissionVersion"] = version
	runp["createdAt"] = date
	runp["updatedAt"] = date
	runp["modality"] = constant("image")
	runp["mode"] = constant("delegate")
	schemas["ProtectedImageRun"] = run
	schemas["ProtectedImageRunCreated"] = obj(domain.Row{"run": ref("ProtectedImageRun"), "admission": ref("RunAdmissionAccepted")}, "run", "admission")
	schemas["RunAdmissionCreateRejected"] = obj(domain.Row{"error": obj(domain.Row{"code": constant("RUN_CREATE_REJECTED"), "message": StringSchema(), "admission": ref("RunAdmissionRejected")}, "code", "message", "admission")}, "error")
	paths["/runtime/projects/{projectID}/branches/{branchID}/run-admissions/{runID}"] = domain.Row{"get": operation("Read original scoped protected image admission; not_found is a committed read snapshot, never automatic retry", nil, ref("RunAdmission"))}
	paths["/projects/{projectID}/commands/{commandID}/receipt"] = domain.Row{"get": operation("Read a supported complete original command receipt, including take.reuse, novel.episode.link, novel.episode.prop.reuse and server-verified native prop create/update. Timeline families timeline.edit, clip.upsert, clip.replaceTake, clip.audio.fades.set, caption.upsert, caption.delete, track.update and their command.undo require the original actor and current project visibility, including same-actor read tokens. The complete canonical request, event and historical result are verified after later editing or projection deletion. not_found and legacy_unverifiable never prove failure or permit automatic resubmission. GET does not execute or guess success from the current snapshot", nil, ref("CommandReceiptV1"))}
	paths["/projects/{projectID}/commands/{commandID}/receipt"].(domain.Row)["get"].(domain.Row)["parameters"] = []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
	// Preserve legacy generic request/result and every existing response status.
	create := paths["/runtime/runs"].(domain.Row)["post"].(domain.Row)
	create["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"] = domain.Row{"oneOf": []domain.Row{ref("RuntimeCreateRun"), ref("ProtectedImageRunRequest")}}
	create["responses"].(domain.Row)["202"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"] = domain.Row{"oneOf": []domain.Row{ref("RuntimeRun"), ref("ProtectedImageRunCreated")}}
	create["responses"].(domain.Row)["503"] = domain.Row{"description": "Temporary or unknown admission; preserve original identity"}
}
