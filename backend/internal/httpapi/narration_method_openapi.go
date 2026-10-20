package httpapi

import (
	"encoding/json"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"sort"
	"strings"
	"time"
)

func registerNarrationMethodOpenAPI(paths, schemas domain.Row) {
	values := map[string]any{
		"NarrationHistoryItemV1":                 harness.NarrationHistoryItemV1{},
		"NarrationHistoryPageV1":                 harness.NarrationHistoryPageV1{},
		"NarrationHistoryRecordV1":               harness.NarrationHistoryRecordV1{},
		"NarrationHistoryRecordsV1":              harness.NarrationHistoryRecordsV1{},
		"NarrationAudioRenderPlanV1":             domain.AudioRenderPlanV1{},
		"NarrationAudioRenderBusV1":              domain.RenderAudioV4{},
		"NarrationPronunciationEditV1":           domain.NarrationPronunciationEditV1{},
		"NarrationPronunciationImpactV1":         domain.NarrationPronunciationImpactV1{},
		"NarrationPronunciationDocumentImpactV1": domain.NarrationPronunciationDocumentImpactV1{},
		"NarrationControlV1":                     harness.NarrationControlV1{},
		"NarrationControlReceiptV1":              harness.NarrationControlReceiptV1{},
		"NarrationBudgetUsageV1":                 harness.NarrationBudgetUsageV1{},
		"NarrationGenerationV1":                  harness.NarrationGenerationV1{},
		"NarrationPackageResultV1":               harness.NarrationPackageResultV1{},
		"CreateNarrationMethodInvocationV1":      harness.CreateNarrationMethodInvocationV1{},
		"CreateNarrationSoundV1":                 harness.CreateNarrationSoundV1{},
		"NarrationAcceptedMixV1":                 domain.NarrationAcceptedMixV1{},
		"NarrationAlignedOriginalV1":             harness.NarrationAlignedOriginalV1{},
		"NarrationAlignmentEditV1":               domain.NarrationAlignmentEditV1{},
		"NarrationAlignmentSelectionV1":          domain.NarrationAlignmentSelectionV1{},
		"NarrationAudioAcceptanceV1":             domain.NarrationAudioAcceptanceV1{},
		"NarrationAudioCandidateV1":              domain.NarrationAudioCandidateV1{},
		"NarrationCurrentAlignmentV1":            domain.NarrationCurrentAlignmentV1{},
		"NarrationExecuteStepV1":                 domain.NarrationExecuteStepV1{},
		"NarrationManuscriptPinV1":               domain.NarrationManuscriptPinV1{},
		"NarrationManuscriptSourceV1":            domain.NarrationManuscriptSourceV1{},
		"NarrationMediaSourceV1":                 domain.NarrationMediaSourceV1{},
		"NarrationMethodAdmissionV1":             harness.NarrationMethodAdmissionV1{},
		"NarrationMethodAudioProofV1":            domain.NarrationMethodAudioProofV1{},
		"NarrationMethodBudgetV1":                domain.NarrationMethodBudgetV1{},
		"NarrationMethodExecutionV1":             domain.NarrationMethodExecutionV1{},
		"NarrationMethodInitialPlanV1":           domain.NarrationMethodInitialPlanV1{},
		"NarrationMethodInputV1":                 domain.NarrationMethodInputV1{},
		"NarrationMethodInvocationRequestV1":     harness.NarrationMethodInvocationRequestV1{},
		"NarrationMethodInvocationV1":            harness.NarrationMethodInvocationV1{},
		"NarrationMethodMediaPinV1":              domain.NarrationMethodMediaPinV1{},
		"NarrationMethodPreviewV1":               harness.NarrationMethodPreviewV1{},
		"NarrationMethodScopeV1":                 domain.NarrationMethodScopeV1{},
		"NarrationMethodSourceSnapshotV1":        domain.NarrationMethodSourceSnapshotV1{},
		"NarrationMethodSourceV1":                domain.NarrationMethodSourceV1{},
		"NarrationMethodSpeechImpactV1":          domain.NarrationMethodSpeechImpactV1{},
		"NarrationMethodStageDefinitionV1":       domain.NarrationMethodStageDefinitionV1{},
		"NarrationMethodTranscriptSnapshotV1":    domain.NarrationMethodTranscriptSnapshotV1{},
		"NarrationMethodWorkspaceV1":             harness.NarrationMethodWorkspaceV1{},
		"NarrationMillisecondPaddingV1":          domain.NarrationMillisecondPaddingV1{},
		"NarrationMixAcceptanceV1":               domain.NarrationMixAcceptanceV1{},
		"NarrationMixChoicesV1":                  domain.NarrationMixChoicesV1{},
		"NarrationMixInputV1":                    harness.NarrationMixInputV1{},
		"NarrationMixLayerV1":                    domain.NarrationMixLayerV1{},
		"NarrationMixOutputV1":                   harness.NarrationMixOutputV1{},
		"NarrationMixPlanV1":                     domain.NarrationMixPlanV1{},
		"NarrationPackageSourceProjectV1":        domain.NarrationPackageSourceProjectV1{},
		"NarrationPackageAcceptanceV1":           domain.NarrationPackageAcceptanceV1{},
		"NarrationPackageFileV1":                 domain.NarrationPackageFileV1{},
		"NarrationPackageManifestV1":             domain.NarrationPackageManifestV1{},
		"NarrationPackagePlanV1":                 domain.NarrationPackagePlanV1{},
		"NarrationPackageRequestV1":              domain.NarrationPackageRequestV1{},
		"NarrationPauseEditV1":                   domain.NarrationPauseEditV1{},
		"NarrationPreparedPackageResponseV1":     NarrationPreparedPackageResponseV1{},
		"NarrationReadingConfirmationV1":         domain.NarrationReadingConfirmationV1{},
		"NarrationSentenceAlignmentV1":           domain.NarrationSentenceAlignmentV1{},
		"NarrationSoundPreviewV1":                harness.NarrationSoundPreviewV1{},
		"NarrationSoundReceiptV1":                harness.NarrationSoundReceiptV1{},
		"NarrationSoundRequestV1":                harness.NarrationSoundRequestV1{},
		"NarrationSoundResultV1":                 harness.NarrationSoundResultV1{},
		"NarrationSoundSelectionV1":              harness.NarrationSoundSelectionV1{},
		"NarrationSoundDocumentV1":               domain.NarrationSoundDocumentV1{},
		"NarrationSoundSourceV1":                 harness.NarrationSoundSourceV1{},
		"NarrationSourceFragmentV1":              domain.NarrationSourceFragmentV1{},
		"NarrationSpeechRevisionV1":              domain.NarrationSpeechRevisionV1{},
		"NarrationStepOperationV1":               domain.NarrationStepOperationV1{},
		"NarrationStepPlanV1":                    domain.NarrationStepPlanV1{},
		"NarrationStepReceiptV1":                 domain.NarrationStepReceiptV1{},
		"NarrationStepRequestV1":                 domain.NarrationStepRequestV1{},
		"NarrationSubtitleCueV1":                 domain.NarrationSubtitleCueV1{},
		"NarrationSubtitlePlanV1":                domain.NarrationSubtitlePlanV1{},
		"NarrationSubtitleRequestV1":             domain.NarrationSubtitleRequestV1{},
		"NarrationSubtitleSelectionV1":           domain.NarrationSubtitleSelectionV1{},
		"NarrationSubtitleTrackSelectionV1":      domain.NarrationSubtitleTrackSelectionV1{},
		"NarrationSubtitleTrackV1":               domain.NarrationSubtitleTrackV1{},
		"NarrationTextActionV1":                  harness.NarrationTextActionV1{},
		"NarrationTextDraftV1":                   domain.NarrationTextDraftV1{},
		"NarrationTextReceiptV1":                 harness.NarrationTextReceiptV1{},
		"NarrationTextResultV1":                  harness.NarrationTextResultV1{},
		"NarrationTextSentenceV1":                domain.NarrationTextSentenceV1{},
		"NarrationTextSpeakerV1":                 domain.NarrationTextSpeakerV1{},
		"NarrationTranscriptPinV1":               domain.NarrationTranscriptPinV1{},
	}
	named := map[reflect.Type]string{}
	for name, v := range values {
		named[reflect.TypeOf(v)] = name
	}
	var shape func(reflect.Type, bool, map[reflect.Type]bool) domain.Row
	shape = func(t reflect.Type, root bool, seen map[reflect.Type]bool) domain.Row {
		if t == reflect.TypeOf(json.RawMessage{}) {
			return domain.Row{}
		}
		if t == reflect.TypeOf(time.Time{}) {
			return domain.Row{"type": "string", "format": "date-time"}
		}
		if !root {
			if name, ok := named[t]; ok {
				return ref(name)
			}
			if t.Kind() == reflect.Struct && schemas[t.Name()] != nil {
				return ref(t.Name())
			}
		}
		if seen[t] {
			return domain.Row{"type": "object", "additionalProperties": true}
		}
		seen[t] = true
		defer delete(seen, t)
		switch t.Kind() {
		case reflect.Pointer:
			return nullable(shape(t.Elem(), false, seen))
		case reflect.Slice:
			return nullable(arr(shape(t.Elem(), false, seen)))
		case reflect.Array:
			return domain.Row{"type": "array", "items": shape(t.Elem(), false, seen), "minItems": t.Len(), "maxItems": t.Len()}
		case reflect.Map:
			return nullable(domain.Row{"type": "object", "additionalProperties": shape(t.Elem(), false, seen)})
		case reflect.Interface:
			return domain.Row{}
		case reflect.Struct:
			p := domain.Row{}
			required := []string{}
			for i := 0; i < t.NumField(); i++ {
				f := t.Field(i)
				tag := strings.Split(f.Tag.Get("json"), ",")
				if tag[0] == "" || tag[0] == "-" {
					continue
				}
				p[tag[0]] = shape(f.Type, false, seen)
				if len(tag) == 1 {
					required = append(required, tag[0])
				}
			}
			return obj(p, required...)
		default:
			return briefTypeSchema(t)
		}
	}
	for name, v := range values {
		schemas[name] = shape(reflect.TypeOf(v), true, map[reflect.Type]bool{})
	}
	registerNarrationCommandSchema(schemas)
	constant := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	copyProps := func(name string) domain.Row {
		v := domain.Row{}
		for k, x := range props(name) {
			v[k] = x
		}
		return v
	}
	full := func(p domain.Row) domain.Row {
		keys := []string{}
		for k := range p {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return obj(p, keys...)
	}
	nn := func(v any) domain.Row {
		r := v.(domain.Row)
		if o, ok := r["oneOf"].([]domain.Row); ok {
			for _, v := range o {
				if v["type"] != "null" {
					return v
				}
			}
		}
		return r
	}
	props("NarrationControlV1")["kind"] = domain.Row{"type": "string", "enum": []string{"pause", "resume", "end"}}
	props("NarrationHistoryItemV1")["availability"] = domain.Row{"type": "string", "enum": []string{"available", "paused", "expired", "ended", "complete", "read-only", "install-disabled"}}
	props("NarrationHistoryRecordV1")["kind"] = domain.Row{"type": "string", "enum": []string{"admission", "text", "sound", "step", "control"}}
	props("NarrationHistoryRecordV1")["state"] = domain.Row{"type": "string", "enum": []string{"accepted", "applied", "received", "rejected"}}
	props("NarrationMethodInputV1")["outputMode"] = domain.Row{"type": "string", "enum": []string{"dub", "preserve-audio"}}
	props("NarrationManuscriptSourceV1")["text"] = domain.Row{"type": "string", "minLength": 1, "maxLength": 32000}
	props("NarrationPauseEditV1")["pauseAfterMs"] = domain.Row{"type": "integer", "minimum": 0, "maximum": 5000}
	props("NarrationPackageSourceProjectV1")["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	props("NarrationPackageSourceProjectV1")["path"] = constant("source.orafo.zip")
	props("NarrationPackageSourceProjectV1")["size"] = domain.Row{"type": "integer", "minimum": 1, "maximum": 100 << 20}
	for _, key := range []string{"sha256", "snapshotSHA256", "auditSHA256"} {
		props("NarrationPackageSourceProjectV1")[key] = domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	}
	props("NarrationPackageManifestV1")["sourceProject"] = ref("NarrationPackageSourceProjectV1")

	props("NarrationMethodPreviewV1")["dependencyLock"] = invocationTypeSchema(reflect.TypeOf(harness.MethodDependencyLock{}), map[reflect.Type]bool{})
	var sources []domain.Row
	for _, part := range []string{"manuscript", "media"} {
		p := domain.Row{"kind": constant(part), part: nn(props("NarrationMethodSourceV1")[part])}
		sources = append(sources, full(p))
	}
	schemas["NarrationMethodSourceV1"] = domain.Row{"oneOf": sources}
	var steps []domain.Row
	for _, pair := range [][2]string{{"pronunciation-save", "pronunciation"}, {"pronunciation-withdraw", "pronunciation"}, {"output-create", ""}, {"speech-initialize", ""}, {"source-transcribe", ""}, {"voice-create", "voice"}, {"speech-save", "segments"}, {"reading-confirm", "reading"}, {"speech-adopt", "accept"}, {"pause-edit", "pause"}, {"sentence-transcribe", "alignment"}, {"alignment-correct", "edit"}, {"alignment-resegment", "edit"}, {"alignment-speakers", "edit"}, {"speech-revise", "revise"}, {"mix-adopt", "mix"}, {"package-publish", "package"}} {
		p := domain.Row{"kind": constant(pair[0])}
		if pair[1] != "" {
			p[pair[1]] = nn(props("NarrationStepOperationV1")[pair[1]])
		}
		steps = append(steps, full(p))
	}
	schemas["NarrationStepOperationV1"] = domain.Row{"oneOf": steps}
	var text []domain.Row
	for _, kind := range []string{"source-save", "source-confirm"} {
		p := copyProps("NarrationTextActionV1")
		p["kind"] = constant(kind)
		if kind == "source-save" {
			p["draft"] = nn(p["draft"])
			delete(p, "expectedDraftDigest")
		} else {
			delete(p, "draft")
		}
		text = append(text, full(p))
	}
	schemas["NarrationTextActionV1"] = domain.Row{"oneOf": text}
	schemas["NarrationSoundDocumentV1"] = domain.Row{"oneOf": []domain.Row{
		full(domain.Row{"id": constant(""), "revision": domain.Row{"type": "integer", "const": 0}}),
		full(domain.Row{"id": domain.Row{"type": "string", "format": "uuid"}, "revision": domain.Row{"type": "integer", "minimum": 1}}),
	}}
	// This renderer-local projection deliberately contains only the exact rows
	// built by CompileNarrationMixPlanV1. It is not a saved project snapshot.
	registerNarrationMixProjectionSchema(schemas)
	props("NarrationMixPlanV1")["projection"] = ref("NarrationMixProjectionV1")
	var sound []domain.Row
	for _, kind := range []string{"sentence", "assembly", "mix"} {
		p := copyProps("NarrationSoundRequestV1")
		p["kind"] = constant(kind)
		if kind != "mix" {
			p["document"] = ref("FilmRevisionRefV1")
		}
		if kind == "sentence" {
			p["segment"] = nn(p["segment"])
			delete(p, "mix")
		} else {
			delete(p, "segment")
			p["expectedAudioDigest"] = constant("")
			if kind == "mix" {
				p["mix"] = nn(p["mix"])
			} else {
				delete(p, "mix")
			}
		}
		sound = append(sound, full(p))
	}
	schemas["NarrationSoundRequestV1"] = domain.Row{"oneOf": sound}
	for _, r := range []struct {
		name, kind string
		states     []string
	}{
		{"NarrationControlReceiptV1", "narration-control-receipt", []string{"applied", "rejected", "not_found"}},
		{"NarrationMethodAdmissionV1", "narration-method-admission", []string{"accepted", "rejected", "not_found"}},
		{"NarrationTextReceiptV1", "narration-text-receipt", []string{"applied", "rejected", "not_found"}},
		{"NarrationSoundReceiptV1", "narration-sound-receipt", []string{"applied", "rejected", "not_found"}},
		{"NarrationStepReceiptV1", "narration-step-receipt", []string{"received", "applied", "rejected", "not_found"}},
	} {
		var choices []domain.Row
		for _, state := range r.states {
			p := copyProps(r.name)
			p["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
			p["kind"] = constant(r.kind)
			p["state"] = constant(state)
			if state == "not_found" {
				for _, key := range []string{"request", "preview", "result", "recordedAt", "appliedAt"} {
					if p[key] != nil {
						p[key] = domain.Row{"type": "null"}
					}
				}
				p["canonicalRequest"] = constant("")
				p["requestHash"] = constant("")
			} else {
				p["request"] = nn(p["request"])
				p["canonicalRequest"] = domain.Row{"type": "string", "minLength": 1}
				p["requestHash"] = domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
				p["recordedAt"] = nn(p["recordedAt"])
			}
			choices = append(choices, full(p))
		}
		schemas[r.name] = domain.Row{"oneOf": choices}
	}
	op := func(body, result string) domain.Row {
		v := domain.Row{"responses": domain.Row{"200": domain.Row{"description": "Original checked plan/projection or full semantic receipt. GET never dispatches.", "content": domain.Row{"application/json": domain.Row{"schema": ref(result)}}}, "400": domain.Row{"description": "Invalid input"}, "403": domain.Row{"description": "Current access denied"}, "404": domain.Row{"description": "Outside original scope; not retry permission"}, "409": domain.Row{"description": "Conflict or durable rejection; inspect full semantic receipt", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"oneOf": []domain.Row{ref(result), obj(domain.Row{"code": domain.Row{"type": "string"}, "message": domain.Row{"type": "string"}, "retryable": domain.Row{"type": "boolean"}}, "code", "message", "retryable")}}}}}, "503": domain.Row{"description": "Original record temporarily unavailable; retain original identity"}}}
		if body != "" {
			v["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(body)}}}
		}
		return v
	}

	base := "/projects/{projectID}/narration-method/"
	for _, r := range [][3]string{{"controls", "NarrationControlV1", "NarrationControlReceiptV1"}, {"preview", "NarrationMethodInvocationRequestV1", "NarrationMethodPreviewV1"}, {"invocations", "CreateNarrationMethodInvocationV1", "NarrationMethodAdmissionV1"}, {"text", "NarrationTextActionV1", "NarrationTextReceiptV1"}, {"sound-preview", "NarrationSoundRequestV1", "NarrationSoundPreviewV1"}, {"sounds", "CreateNarrationSoundV1", "NarrationSoundReceiptV1"}, {"step-preview", "NarrationStepRequestV1", "NarrationStepPlanV1"}, {"steps", "NarrationExecuteStepV1", "NarrationStepReceiptV1"}, {"subtitles", "NarrationSubtitleRequestV1", "NarrationSubtitlePlanV1"}, {"package-preview", "NarrationPackageRequestV1", "NarrationPreparedPackageResponseV1"}} {
		paths[base+r[0]] = domain.Row{"post": op(r[1], r[2])}
	}
	for _, r := range [][2]string{{"invocations/{invocationID}/controls/{messageID}", "NarrationControlReceiptV1"}, {"invocations/{invocationID}", "NarrationMethodInvocationV1"}, {"invocations/{invocationID}/admission", "NarrationMethodAdmissionV1"}, {"invocations/{invocationID}/text/{messageID}", "NarrationTextReceiptV1"}, {"invocations/{invocationID}/sounds/{messageID}", "NarrationSoundReceiptV1"}, {"invocations/{invocationID}/steps/{messageID}", "NarrationStepReceiptV1"}} {
		v := op("", r[1])
		v["parameters"] = []domain.Row{{"in": "query", "name": "branchId", "required": true, "schema": UUIDSchema()}}
		paths[base+r[0]] = domain.Row{"get": v}
	}
	for _, entry := range [][2]string{{"invocations", "NarrationHistoryPageV1"}, {"invocations/{invocationID}/records", "NarrationHistoryRecordsV1"}} {
		v := op("", entry[1])
		parameters := []domain.Row{{"in": "query", "name": "branchId", "required": true, "schema": UUIDSchema()}}
		if entry[0] == "invocations" {
			parameters = append(parameters, domain.Row{"in": "query", "name": "cursor", "schema": domain.Row{"type": "string", "maxLength": 4096}}, domain.Row{"in": "query", "name": "limit", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 50}})
		}
		v["parameters"] = parameters
		if paths[base+entry[0]] == nil {
			paths[base+entry[0]] = domain.Row{}
		}
		paths[base+entry[0]].(domain.Row)["get"] = v
	}
}
