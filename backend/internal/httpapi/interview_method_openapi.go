package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
)

func registerInterviewMethodOpenAPI(paths, schemas domain.Row) {
	b := researchSchemaBuilder{schemas: schemas}
	for name, v := range map[string]any{
		"InterviewHistoryItemV1": harness.InterviewHistoryItemV1{}, "InterviewHistoryPageV1": harness.InterviewHistoryPageV1{}, "InterviewHistoryRecordV1": harness.InterviewHistoryRecordV1{}, "InterviewHistoryRecordsV1": harness.InterviewHistoryRecordsV1{},
		"InterviewPackageRequestV1": data.InterviewPackageRequestV1{}, "InterviewPackageAudioSelectionV1": data.InterviewPackageAudioSelectionV1{}, "InterviewPackageFileV1": data.InterviewPackageFileV1{}, "InterviewPackageSequenceV1": data.InterviewPackageSequenceV1{}, "InterviewPackageManifestV1": data.InterviewPackageManifestV1{}, "InterviewPackagePlanV1": data.InterviewPackagePlanV1{}, "InterviewPackageReceiptV1": data.InterviewPackageReceiptV1{}, "InterviewPackagePublishHTTPV1": InterviewPackagePublishHTTPV1{},
		"InterviewCoverRequestV1": harness.InterviewCoverRequestV1{}, "InterviewCoverPlanV1": harness.InterviewCoverPlanV1{}, "InterviewCoverReceiptV1": harness.InterviewCoverReceiptV1{}, "InterviewCoverCandidateV1": harness.InterviewCoverCandidateV1{}, "InterviewCoverReviewPreviewRequestV1": harness.InterviewCoverReviewPreviewRequestV1{}, "InterviewCoverReviewPlanV1": harness.InterviewCoverReviewPlanV1{}, "InterviewCoverReviewRequestV1": harness.InterviewCoverReviewRequestV1{}, "InterviewCoverReviewReceiptV1": harness.InterviewCoverReviewReceiptV1{},
		"InterviewAudioReviewPreviewRequestV1": data.InterviewAudioReviewPreviewRequestV1{}, "InterviewAudioReviewCheckV1": data.InterviewAudioReviewCheckV1{}, "InterviewAudioReviewPlanV1": data.InterviewAudioReviewPlanV1{}, "InterviewAudioReviewRequestV1": data.InterviewAudioReviewRequestV1{}, "InterviewAudioReviewReceiptV1": data.InterviewAudioReviewReceiptV1{},
		"InterviewMethodSequenceV1": data.InterviewMethodSequenceV1{}, "InterviewMethodAudioPreviewRequestV1": data.InterviewMethodAudioPreviewRequestV1{}, "InterviewMethodAudioPlanV1": data.InterviewMethodAudioPlanV1{}, "InterviewMethodAudioReceiptV1": data.InterviewMethodAudioReceiptV1{},
		"InterviewMethodExecutionV1": domain.InterviewMethodExecutionV1{}, "InterviewMethodSourceSelectionV1": domain.InterviewMethodSourceSelectionV1{}, "InterviewMethodSourceV1": domain.InterviewMethodSourceV1{}, "InterviewContextGuardV1": domain.InterviewContextGuardV1{}, "InterviewMethodInputV1": domain.InterviewMethodInputV1{}, "InterviewChapterV1": domain.InterviewChapterV1{}, "InterviewDecisionV1": domain.InterviewDecisionV1{}, "InterviewExcerptV1": domain.InterviewExcerptV1{}, "InterviewCoverV1": domain.InterviewCoverV1{}, "InterviewMethodProposalV1": domain.InterviewMethodProposalV1{}, "InterviewReviewCheckV1": domain.InterviewReviewCheckV1{}, "InterviewMethodActionV1": domain.InterviewMethodActionV1{}, "InterviewProgramRequestV1": domain.InterviewProgramRequestV1{}, "InterviewPayloadV1": domain.InterviewPayloadV1{}, "InterviewCheckLinkV1": domain.InterviewCheckLinkV1{}, "InterviewPlanV1": domain.InterviewPlanV1{},
		"InterviewSourcePreviewRequestV1": data.InterviewSourcePreviewRequestV1{}, "InterviewSourceIssueV1": data.InterviewSourceIssueV1{}, "InterviewSourcePreviewV1": data.InterviewSourcePreviewV1{}, "InterviewMethodRecordV1": data.InterviewMethodRecordV1{}, "InterviewMethodScopeV1": data.InterviewMethodScopeV1{}, "InterviewMethodReceiptV1": data.InterviewMethodReceiptV1{}, "InterviewMethodAdoptionPlanV1": data.InterviewMethodAdoptionPlanV1{},
		"InterviewMethodInvocationRequestV1": harness.InterviewMethodInvocationRequestV1{}, "CreateInterviewMethodInvocationV1": harness.CreateInterviewMethodInvocationV1{}, "InterviewMethodSelectionV1": harness.InterviewMethodSelectionV1{}, "InterviewMethodPreviewV1": harness.InterviewMethodPreviewV1{}, "InterviewMethodAdmissionV1": harness.InterviewMethodAdmissionV1{}, "InterviewMethodCandidateV1": harness.InterviewMethodCandidateV1{}, "InterviewMethodAdoptHTTPV1": InterviewMethodAdoptHTTPV1{},
	} {
		schemas[name] = b.structure(reflect.TypeOf(v))
	}
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	constant := func(v any) domain.Row { return domain.Row{"const": v} }
	integer := func(min, max int64) domain.Row { return domain.Row{"type": "integer", "minimum": min, "maximum": max} }
	text := func(max int) domain.Row { return domain.Row{"type": "string", "minLength": 1, "maxLength": max} }
	array := func(item domain.Row, min, max int) domain.Row {
		return domain.Row{"type": "array", "items": item, "minItems": min, "maxItems": max}
	}
	sha := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	for _, n := range []string{"InterviewPackageRequestV1", "InterviewPackagePlanV1", "InterviewPackageManifestV1", "InterviewPackageReceiptV1"} {
		props(n)["schemaVersion"] = constant(1)
	}
	for _, key := range []string{"invocationId", "branchId", "operationId", "coverReviewId"} {
		props("InterviewPackageRequestV1")[key] = UUIDSchema()
	}
	props("InterviewPackageRequestV1")["expectedRevision"] = integer(1, 9007199254740991)
	props("InterviewPackageRequestV1")["name"] = text(120)
	props("InterviewPackageRequestV1")["audioReviews"] = array(ref("InterviewPackageAudioSelectionV1"), 1, 4)
	props("InterviewPackageAudioSelectionV1")["sequenceKey"] = domain.Row{"enum": []string{"program", "e1", "e2", "e3"}}
	props("InterviewPackageAudioSelectionV1")["reviewOperationId"] = UUIDSchema()
	props("InterviewPackagePlanV1")["kind"] = constant("interview-fixed-package-preview")
	props("InterviewPackageManifestV1")["kind"] = constant("interview-program-fixed-package")
	props("InterviewPackageReceiptV1")["kind"] = constant("interview-fixed-package-receipt")
	props("InterviewPackageReceiptV1")["state"] = domain.Row{"enum": []string{"applied", "rejected", "not_found"}}
	// This is a server-verified upload primitive, never a public Command option.
	packageCommand := b.structure(reflect.TypeOf(domain.Command{}))
	packageProps := packageCommand["properties"].(domain.Row)
	packageProps["schemaVersion"], packageProps["type"] = constant(1), constant("asset.import")
	packageProps["actor"] = obj(domain.Row{"kind": constant("user"), "id": UUIDSchema()}, "kind", "id")
	for _, key := range []string{"commandId", "workspaceId", "projectId", "branchId"} {
		packageProps[key] = UUIDSchema()
	}
	asset := obj(domain.Row{"id": UUIDSchema(), "name": StringSchema(), "mime_type": constant("application/zip"), "sha256": sha, "size": integer(1, 9007199254740991), "storage_key": StringSchema(), "width": constant(0), "height": constant(0), "duration_ms": constant(0), "metadata": obj(domain.Row{"format": constant("zip")}, "format")}, "id", "name", "mime_type", "sha256", "size", "storage_key", "width", "height", "duration_ms", "metadata")
	provenance := obj(domain.Row{"kind": constant("interview-program-fixed-package"), "invocationId": UUIDSchema(), "manifestSHA256": sha}, "kind", "invocationId", "manifestSHA256")
	take := obj(domain.Row{"id": UUIDSchema(), "entity_id": UUIDSchema(), "asset_id": UUIDSchema(), "label": StringSchema(), "selected": constant(false), "provenance": provenance}, "id", "entity_id", "asset_id", "label", "selected", "provenance")
	packageProps["payload"] = obj(domain.Row{"asset": asset, "take": take}, "asset", "take")
	schemas["InterviewPackageCommandV1"] = packageCommand
	props("InterviewPackagePlanV1")["command"] = ref("InterviewPackageCommandV1")
	// The dedicated adoption bridge owns this primitive. Describe its full
	// envelope without adding it to the generic public Command union.
	command := b.structure(reflect.TypeOf(domain.Command{}))
	cp := command["properties"].(domain.Row)
	cp["schemaVersion"], cp["type"] = constant(1), constant(domain.InterviewProgramCommandV1)
	cp["payload"] = ref("InterviewPayloadV1")
	cp["actor"] = obj(domain.Row{"kind": constant("user"), "id": UUIDSchema()}, "kind", "id")
	for _, key := range []string{"commandId", "workspaceId", "projectId", "branchId"} {
		cp[key] = UUIDSchema()
	}
	schemas["InterviewProgramCommandV1"] = command
	// The original read-only receipt endpoint returns this private primitive,
	// although it is deliberately absent from public command submission.
	original := schemas["CommandReceiptAccepted"].(domain.Row)
	originalProps := domain.Row{}
	for key, value := range original["properties"].(domain.Row) {
		originalProps[key] = value
	}
	originalProps["request"] = ref("InterviewProgramCommandV1")
	schemas["InterviewOriginalCommandReceiptV1"] = obj(originalProps, original["required"].([]string)...)
	union := schemas["CommandReceiptV1"].(domain.Row)
	union["oneOf"] = append(union["oneOf"].([]domain.Row), ref("InterviewOriginalCommandReceiptV1"))
	props("InterviewPlanV1")["command"] = ref("InterviewProgramCommandV1")
	props("InterviewMethodReceiptV1")["command"] = ref("InterviewProgramCommandV1")
	for _, n := range []string{"InterviewCoverRequestV1", "InterviewCoverPlanV1", "InterviewCoverReceiptV1", "InterviewCoverReviewPreviewRequestV1", "InterviewCoverReviewPlanV1", "InterviewCoverReviewReceiptV1"} {
		props(n)["schemaVersion"] = constant(1)
		for _, key := range []string{"invocationId", "operationId", "branchId", "programBranchId", "designId", "coverOperationId"} {
			if _, ok := props(n)[key]; ok {
				props(n)[key] = UUIDSchema()
			}
		}
	}
	props("InterviewCoverPlanV1")["kind"] = constant("interview-cover-preview")
	props("InterviewCoverReceiptV1")["kind"] = constant("interview-cover-admission")
	props("InterviewCoverReceiptV1")["state"] = domain.Row{"enum": []string{"accepted", "not_found"}}
	props("InterviewCoverReceiptV1")["jobState"] = domain.Row{"enum": []string{"", "queued", "running", "unknown", "delivered", "cancelled"}}
	props("InterviewCoverReviewPlanV1")["kind"] = constant("interview-cover-review-preview")
	props("InterviewCoverReviewReceiptV1")["kind"] = constant("interview-cover-review-receipt")
	props("InterviewCoverReviewReceiptV1")["state"] = domain.Row{"enum": []string{"applied", "rejected", "not_found"}}
	props("InterviewCoverReviewRequestV1")["viewedActualImage"] = constant(true)
	props("InterviewCoverReviewRequestV1")["acknowledgedCheckIds"] = domain.Row{"type": "array", "items": domain.Row{"enum": []string{"copy-complete", "legibility", "appearance"}}, "minItems": 3, "maxItems": 3, "uniqueItems": true}
	layer := obj(domain.Row{"id": UUIDSchema(), "type": constant("text"), "x": numberSchema(), "y": numberSchema(), "width": numberSchema(), "height": numberSchema(), "opacity": constant(1), "rotation": constant(0), "text": StringSchema(), "fontId": StringSchema(), "fontSize": numberSchema(), "fontWeight": intSchema(), "letterSpacing": numberSchema(), "lineHeight": numberSchema(), "color": StringSchema()}, "id", "type", "x", "y", "width", "height", "opacity", "rotation", "text", "fontId", "fontSize", "fontWeight", "letterSpacing", "lineHeight", "color")
	empty := domain.Row{"type": "array", "maxItems": 0, "items": domain.Row{}}
	schemas["InterviewCanvasRequestV1"] = obj(domain.Row{"schemaVersion": constant(1), "renderId": UUIDSchema(), "profileDigest": sha, "board": obj(domain.Row{"width": constant(1080), "height": constant(1080), "background": StringSchema(), "elements": array(layer, 3, 3)}, "width", "height", "background", "elements"), "images": empty, "protectedImages": empty, "fonts": array(obj(domain.Row{"fontId": StringSchema(), "sha256": sha}, "fontId", "sha256"), 1, 2)}, "schemaVersion", "renderId", "profileDigest", "board", "images", "fonts", "protectedImages")
	props("InterviewCoverPlanV1")["render"] = ref("InterviewCanvasRequestV1")
	for _, n := range []string{"InterviewMethodSequenceV1", "InterviewMethodAudioPreviewRequestV1", "InterviewMethodAudioPlanV1", "InterviewMethodAudioReceiptV1"} {
		props(n)["schemaVersion"] = constant(1)
		for _, key := range []string{"branchId", "timelineId", "invocationId", "operationId", "originalCommandId", "originalAdoptionMessageId"} {
			if _, ok := props(n)[key]; ok {
				props(n)[key] = UUIDSchema()
			}
		}
	}
	props("InterviewMethodSequenceV1")["kind"] = constant("interview-original-sequence")
	props("InterviewMethodSequenceV1")["paper"] = ref("PaperEditPlan")
	props("InterviewMethodSequenceV1")["key"] = domain.Row{"type": "string", "enum": []string{"program", "e1", "e2", "e3"}}
	props("InterviewMethodAudioPreviewRequestV1")["sequenceKey"] = props("InterviewMethodSequenceV1")["key"]
	props("InterviewMethodAudioPlanV1")["kind"] = constant("interview-original-audio-plan")
	props("InterviewMethodAudioPlanV1")["render"] = ref("AudioRenderPlanV1")
	props("InterviewMethodAudioPlanV1")["originalRequest"] = ref("AudioDeliveryRequest")
	props("InterviewMethodAudioPreviewRequestV1")["targets"] = ref("AudioDeliveryTargets")
	props("InterviewMethodAudioReceiptV1")["kind"] = constant("interview-audio-admission")
	props("InterviewMethodAudioReceiptV1")["audio"] = ref("AudioDeliveryReceipt")
	props("InterviewMethodAudioReceiptV1")["state"] = domain.Row{"type": "string", "enum": []string{"accepted", "rejected", "not_found"}}
	for _, n := range []string{"InterviewAudioReviewPreviewRequestV1", "InterviewAudioReviewPlanV1", "InterviewAudioReviewReceiptV1"} {
		props(n)["schemaVersion"] = constant(1)
		for _, key := range []string{"branchId", "invocationId", "operationId", "audioOperationId", "sequenceBranchId", "audioJobId", "assetId"} {
			if _, ok := props(n)[key]; ok {
				props(n)[key] = UUIDSchema()
			}
		}
	}
	props("InterviewAudioReviewPlanV1")["kind"] = constant("interview-audio-review-preview")
	props("InterviewAudioReviewCheckV1")["kind"] = domain.Row{"type": "string", "enum": []string{"full-audio", "context", "source-cut"}}
	props("InterviewAudioReviewPlanV1")["sequenceKey"] = props("InterviewMethodSequenceV1")["key"]
	for _, key := range []string{"sha256", "sourceDigest", "sourceMapDigest", "reportDigest", "audioPlanDigest", "checksDigest", "digest"} {
		props("InterviewAudioReviewPlanV1")[key] = sha
	}
	props("InterviewAudioReviewReceiptV1")["kind"] = constant("interview-audio-review-receipt")
	props("InterviewAudioReviewReceiptV1")["state"] = domain.Row{"type": "string", "enum": []string{"applied", "rejected", "not_found"}}
	props("InterviewAudioReviewRequestV1")["heardEntireAudio"] = constant(true)
	props("InterviewAudioReviewRequestV1")["acknowledgedCheckIds"] = array(StringSchema(), 2, 122)
	for _, n := range []string{"InterviewMethodExecutionV1", "InterviewMethodProposalV1", "InterviewProgramRequestV1", "InterviewPlanV1", "InterviewSourcePreviewRequestV1", "InterviewSourcePreviewV1", "InterviewMethodInvocationRequestV1", "InterviewMethodSelectionV1", "InterviewMethodPreviewV1", "InterviewMethodAdmissionV1", "InterviewMethodCandidateV1", "InterviewMethodRecordV1", "InterviewMethodReceiptV1", "InterviewMethodAdoptionPlanV1"} {
		props(n)["schemaVersion"] = constant(1)
	}
	props("InterviewMethodExecutionV1")["adapter"] = constant(domain.InterviewMethodProfileV1)
	props("InterviewMethodExecutionV1")["packageSHA256"] = sha
	for _, n := range []string{"InterviewMethodSourceSelectionV1", "InterviewSourcePreviewRequestV1", "InterviewMethodScopeV1", "InterviewMethodInvocationRequestV1"} {
		for _, k := range []string{"transcriptId", "branchId", "workspaceId", "projectId", "actorId", "invocationId"} {
			if _, ok := props(n)[k]; ok {
				props(n)[k] = UUIDSchema()
			}
		}
	}
	sel := props("InterviewMethodSourceSelectionV1")
	sel["revision"] = domain.Row{"type": "integer", "minimum": 1}
	sel["documentSHA256"], sel["mediaSHA256"] = sha, sha
	source := props("InterviewMethodSourceV1")
	source["media"], source["document"], source["originalDocument"] = ref("TranscriptSource"), ref("TranscriptDocument"), ref("TranscriptDocument")
	source["digest"] = sha
	input := props("InterviewMethodInputV1")
	input["goal"], input["audience"] = text(2000), text(500)
	input["requiredKeepIds"] = array(UUIDSchema(), 0, 120)
	input["contextGuards"] = array(ref("InterviewContextGuardV1"), 0, 120)
	input["maxProgramDurationTick"] = integer(1000, 3600000)
	input["maxOutputTokens"] = integer(2048, 32768)
	input["maxDurationSeconds"] = integer(60, 86400)
	guard := props("InterviewContextGuardV1")
	guard["segmentId"] = UUIDSchema()
	guard["requiredSegmentIds"] = array(UUIDSchema(), 1, 12)
	guard["reason"] = text(500)
	chapter := props("InterviewChapterV1")
	chapter["key"] = domain.Row{"type": "string", "pattern": "^c([1-9]|1[0-2])$"}
	chapter["title"], chapter["synopsis"], chapter["segmentIds"] = text(120), text(1000), array(UUIDSchema(), 1, 120)
	decision := props("InterviewDecisionV1")
	decision["segmentId"] = UUIDSchema()
	decision["action"] = domain.Row{"type": "string", "enum": []string{"keep", "remove"}}
	decision["reason"] = text(1000)
	excerpt := props("InterviewExcerptV1")
	excerpt["key"] = domain.Row{"type": "string", "enum": []string{"e1", "e2", "e3"}}
	excerpt["title"], excerpt["chapterKeys"], excerpt["contextNote"] = text(120), array(StringSchema(), 1, 3), text(1000)
	cover := props("InterviewCoverV1")
	cover["title"], cover["subtitle"] = text(120), text(200)
	proposal := props("InterviewMethodProposalV1")
	proposal["title"], proposal["chapters"], proposal["decisions"], proposal["excerpts"] = text(120), array(ref("InterviewChapterV1"), 1, 12), array(ref("InterviewDecisionV1"), 1, 120), array(ref("InterviewExcerptV1"), 0, 3)
	props("InterviewPlanV1")["paper"] = ref("PaperEditPlan")
	schemas["InterviewSequencePlanV1"] = b.structure(reflect.TypeOf(domain.InterviewSequencePlanV1{}))
	props("InterviewSequencePlanV1")["key"] = domain.Row{"type": "string", "enum": []string{"program", "e1", "e2", "e3"}}
	props("InterviewSequencePlanV1")["branchId"] = UUIDSchema()
	props("InterviewSequencePlanV1")["timelineId"] = UUIDSchema()
	props("InterviewSequencePlanV1")["paper"] = ref("PaperEditPlan")
	props("InterviewPlanV1")["excerpts"] = array(ref("InterviewSequencePlanV1"), 0, 3)
	lock := characterTypeSchema(reflect.TypeOf(harness.MethodDependencyLock{}))
	skill := lock["properties"].(domain.Row)["skill"].(domain.Row)
	skillProps := skill["properties"].(domain.Row)
	delete(skillProps, "execution")
	skillProps["domainExecution"] = obj(domain.Row{"schemaVersion": constant(1), "kind": constant("interview-program"), "interview": ref("InterviewMethodExecutionV1")}, "schemaVersion", "kind", "interview")
	skill["required"] = append(skill["required"].([]string), "domainExecution")
	schemas["InterviewMethodDependencyLockV1"] = lock
	props("InterviewMethodSelectionV1")["dependencyLock"] = ref("InterviewMethodDependencyLockV1")
	props("InterviewMethodRecordV1")["candidate"] = nullable(ref("InterviewMethodCandidateV1"))
	props("InterviewMethodReceiptV1")["state"] = domain.Row{"type": "string", "enum": []string{"applied", "rejected", "not_found"}}
	props("InterviewMethodAdmissionV1")["state"] = domain.Row{"type": "string", "enum": []string{"accepted", "rejected", "not_found"}}
	for n, k := range map[string]string{"InterviewSourcePreviewV1": "interview-source-preview", "InterviewMethodPreviewV1": "interview-program-preview", "InterviewMethodAdmissionV1": "interview-program-admission", "InterviewMethodRecordV1": "interview-program-state", "InterviewMethodReceiptV1": "interview-program-receipt", "InterviewMethodAdoptionPlanV1": "interview-program-adoption-preview", "InterviewPlanV1": "interview-independent-program-plan"} {
		props(n)["kind"] = constant(k)
	}
	variants := []domain.Row{}
	for _, kind := range []string{"save", "review", "adopt", "pause", "resume", "cancel"} {
		p := domain.Row{"schemaVersion": constant(1), "invocationId": UUIDSchema(), "branchId": UUIDSchema(), "messageId": UUIDSchema(), "kind": constant(kind), "expectedRevision": domain.Row{"type": "integer", "minimum": 1}, "draftRevision": domain.Row{"type": "integer", "minimum": 0}, "draftDigest": StringSchema()}
		req := []string{"schemaVersion", "invocationId", "branchId", "messageId", "kind", "expectedRevision", "draftRevision", "draftDigest"}
		if kind == "save" {
			p["origin"] = domain.Row{"type": "string", "enum": []string{"model-candidate", "manual-after-failed"}}
			p["draft"] = ref("InterviewMethodProposalV1")
			req = append(req, "origin", "draft")
		}
		if kind == "review" || kind == "adopt" {
			p["draftRevision"], p["draftDigest"] = domain.Row{"type": "integer", "minimum": 1}, sha
		}
		if kind == "review" {
			p["checksDigest"], p["acknowledgedCheckIds"] = sha, array(StringSchema(), 1, 16000)
			req = append(req, "checksDigest", "acknowledgedCheckIds")
		}
		variants = append(variants, obj(p, req...))
	}
	schemas["InterviewMethodActionV1"] = domain.Row{"oneOf": variants}
	post := func(path, in, out, summary string) {
		paths[path] = domain.Row{"post": domain.Row{"summary": summary, "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(in)}}}, "responses": domain.Row{"200": domain.Row{"description": "Original typed preview or durable receipt; inspect state", "content": domain.Row{"application/json": domain.Row{"schema": ref(out)}}}, "403": domain.Row{"description": "Current project or original actor authority denied"}, "409": domain.Row{"description": "Original source, draft, checks, method or graph changed"}}}}
	}
	get := func(path, out string) {
		paths[path] = domain.Row{"get": domain.Row{"summary": "Read original recording, author draft and command receipt under current scope", "parameters": []domain.Row{{"in": "query", "name": "branchId", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Original record; not_found never proves non-submission", "content": domain.Row{"application/json": domain.Row{"schema": ref(out)}}}, "403": domain.Row{"description": "Current authority denied"}}}}
	}
	const base = "/projects/{projectID}/interview-methods"
	const inv = base + "/invocations/{invocationID}"
	post(base+"/source-preview", "InterviewSourcePreviewRequestV1", "InterviewSourcePreviewV1", "Read original transcript SHA and verify actual recording bytes/audio range; no write or provider")
	post(base+"/preview", "InterviewMethodInvocationRequestV1", "InterviewMethodPreviewV1", "Preview one original chapter proposal with finite budget")
	post(base+"/invocations", "CreateInterviewMethodInvocationV1", "InterviewMethodAdmissionV1", "Admit original Production and Creative Run/Attempt")
	get(inv+"/admission", "InterviewMethodAdmissionV1")
	get(inv, "InterviewMethodRecordV1")
	get(inv+"/receipts/{messageID}", "InterviewMethodReceiptV1")
	post(inv+"/actions", "InterviewMethodActionV1", "InterviewMethodReceiptV1", "CAS-save author chapters, review every original context check, or control original production")
	post(inv+"/adoption-preview", "InterviewMethodActionV1", "InterviewMethodAdoptionPlanV1", "Trial original interval paper edit in a new independent program branch; rollback all writes")
	post(inv+"/adopt", "InterviewMethodAdoptHTTPV1", "InterviewMethodReceiptV1", "Atomically adopt original editable rough cut; sound processing and delivery remain pending")
	post(inv+"/audio-preview", "InterviewMethodAudioPreviewRequestV1", "InterviewMethodAudioPlanV1", "Compile original retained recording intervals for the adopted independent program or selected excerpt")
	post(inv+"/audio", "InterviewMethodAudioPlanV1", "InterviewMethodAudioReceiptV1", "Atomically bind the exact method audio operation to the original audio worker job; independent audition remains pending")
	get(inv+"/audio/{operationID}", "InterviewMethodAudioReceiptV1")
	post(inv+"/audio-review-preview", "InterviewAudioReviewPreviewRequestV1", "InterviewAudioReviewPlanV1", "Verify actual completed WAV bytes and current original recording cuts for independent audition")
	post(inv+"/audio-reviews", "InterviewAudioReviewRequestV1", "InterviewAudioReviewReceiptV1", "Record independent author acknowledgement bound to complete original WAV and every source interval")
	get(inv+"/audio-reviews/{operationID}", "InterviewAudioReviewReceiptV1")
	post(inv+"/cover-preview", "InterviewCoverRequestV1", "InterviewCoverPlanV1", "Compile the current original saved design with the fixed local Canvas and fonts")
	post(inv+"/covers", "InterviewCoverPlanV1", "InterviewCoverReceiptV1", "Atomically admit original local Production task for real PNG; independent author review remains pending")
	get(inv+"/covers/{operationID}", "InterviewCoverReceiptV1")
	post(inv+"/cover-review-preview", "InterviewCoverReviewPreviewRequestV1", "InterviewCoverReviewPlanV1", "Verify complete actual PNG and current saved cover design")
	post(inv+"/cover-reviews", "InterviewCoverReviewRequestV1", "InterviewCoverReviewReceiptV1", "Record independent explicit visual checks bound to original complete PNG")
	get(inv+"/cover-reviews/{operationID}", "InterviewCoverReviewReceiptV1")
	post(inv+"/package-preview", "InterviewPackageRequestV1", "InterviewPackagePlanV1", "Build actual programme/excerpt WAV, captions, PNG and original editable source ZIPs with full hash manifest")
	post(inv+"/packages", "InterviewPackagePublishHTTPV1", "InterviewPackageReceiptV1", "Recheck exact source and independent reviews; commit original asset.import, fixed package receipt and parent completion in one transaction")
	get(inv+"/packages/{operationID}", "InterviewPackageReceiptV1")
	get(inv+"/records", "InterviewHistoryRecordsV1")
	historyPath := base + "/invocations"
	creation := paths[historyPath].(domain.Row)["post"]
	get(historyPath, "InterviewHistoryPageV1")
	paths[historyPath].(domain.Row)["post"] = creation
	historyGet := paths[historyPath].(domain.Row)["get"].(domain.Row)
	historyGet["parameters"] = append(historyGet["parameters"].([]domain.Row), domain.Row{"in": "query", "name": "limit", "schema": integer(1, 50)}, domain.Row{"in": "query", "name": "cursor", "schema": StringSchema()})
	props("InterviewHistoryPageV1")["schemaVersion"] = constant(1)
	props("InterviewHistoryRecordsV1")["schemaVersion"] = constant(1)
	props("InterviewHistoryRecordsV1")["recordsDigest"] = sha
	props("InterviewHistoryRecordV1")["requestHash"] = sha
	props("InterviewHistoryRecordV1")["kind"] = domain.Row{"enum": []string{"admission", "action", "adopt", "audio", "audio-review", "cover", "cover-review", "package"}}
}
