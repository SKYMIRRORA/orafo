package httpapi

import (
	"encoding/json"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"reflect"
	"sort"
	"strings"
	"time"
)

func registerStoryMethodExecutionOpenAPI(paths, schemas domain.Row) {
	values := map[string]any{
		"StoryReferenceSelectionV1":         domain.StoryReferenceSelectionV1{},
		"StoryReferenceImageV1":             domain.StoryReferenceImageV1{},
		"StoryReferenceSetV1":               domain.StoryReferenceSetV1{},
		"ImageReferenceProviderPlanV1":      gateway.ImageReferenceProviderPlanV1{},
		"StoryMethodImportSourceV1":         domain.StoryMethodImportSourceV1{},
		"StoryMethodImportSelectionV1":      domain.StoryMethodImportSelectionV1{},
		"StoryMethodImportRequestV1":        domain.StoryMethodImportRequestV1{},
		"StoryMethodImportCheckV1":          domain.StoryMethodImportCheckV1{},
		"AcceptStoryMethodImportV1":         domain.AcceptStoryMethodImportV1{},
		"StoryMethodImportReceiptV1":        domain.StoryMethodImportReceiptV1{},
		"StoryMethodImportOptionsRequestV1": domain.StoryMethodImportOptionsRequestV1{},
		"StoryMethodImportOptionsV1":        domain.StoryMethodImportOptionsV1{},
		"StoryMethodImportOptionV1":         domain.StoryMethodImportOptionV1{},
		"StoryMethodReopenRequestV1":        domain.StoryMethodReopenRequestV1{},
		"StoryMethodReopenGroupV1":          domain.StoryMethodReopenGroupV1{},
		"StoryMethodReopenPlanV1":           domain.StoryMethodReopenPlanV1{},
		"ExecuteStoryMethodReopenV1":        domain.ExecuteStoryMethodReopenV1{},
		"StoryMethodReopenReceiptV1":        domain.StoryMethodReopenReceiptV1{},
		"StoryMethodSubjectUpdateV1":        domain.StoryMethodSubjectUpdateV1{},
		"StoryMethodSubjectRemoveV1":        domain.StoryMethodSubjectRemoveV1{},
		"StoryMethodSubjectV1":              domain.StoryMethodSubjectV1{},
		"StoryMethodSubjectCreateV1":        domain.StoryMethodSubjectCreateV1{},
		"ScriptSubjectReferenceV1":          domain.ScriptSubjectReferenceV1{},
		"StoryMethodEndingRequestV1":        harness.StoryMethodEndingRequestV1{},
		"StoryMethodEndingReceiptV1":        harness.StoryMethodEndingReceiptV1{},
		"StoryMethodHistoryItemV1":          harness.StoryMethodHistoryItemV1{},
		"StoryMethodHistoryPageV1":          harness.StoryMethodHistoryPageV1{},
		"StoryMethodRecordV1":               harness.StoryMethodRecordV1{},
		"StoryMethodRecordsPageV1":          harness.StoryMethodRecordsPageV1{},
		"AcceptStoryMethodCandidateV1":      harness.AcceptStoryMethodCandidateV1{},
		"AcceptStoryMethodPackageV1":        harness.AcceptStoryMethodPackageV1{},
		"CreateStoryMethodIdeaV1":           harness.CreateStoryMethodIdeaV1{},
		"CreateStoryMethodInvocationV1":     harness.CreateStoryMethodInvocationV1{},
		"CreateStoryMethodMediaV1":          harness.CreateStoryMethodMediaV1{},
		"CreateStoryMethodSoundV1":          harness.CreateStoryMethodSoundV1{},
		"StoryMethodActionIdentityV1":       domain.StoryMethodActionIdentityV1{},
		"StoryMethodAdmissionV1":            harness.StoryMethodAdmissionV1{},
		"StoryMethodAdoptV1":                domain.StoryMethodAdoptV1{},
		"StoryMethodBudgetV1":               domain.StoryMethodBudgetV1{},
		"StoryMethodCandidateCheckV1":       domain.StoryMethodCandidateCheckV1{},
		"StoryMethodCandidateReceiptV1":     harness.StoryMethodCandidateReceiptV1{},
		"StoryMethodCandidateRequestV1":     domain.StoryMethodCandidateRequestV1{},
		"StoryMethodControlReceiptV1":       harness.StoryMethodControlReceiptV1{},
		"StoryMethodControlV1":              harness.StoryMethodControlV1{},
		"StoryMethodCoverageV1":             domain.StoryMethodCoverageV1{},
		"StoryMethodDeliveryProofV1":        domain.StoryMethodDeliveryProofV1{},
		"StoryMethodDeliverySelectionV1":    domain.StoryMethodDeliverySelectionV1{},
		"StoryMethodEditCheckV1":            domain.StoryMethodEditCheckV1{},
		"StoryMethodEditContextV1":          domain.StoryMethodEditContextV1{},
		"StoryMethodEditingV1":              domain.StoryMethodEditingV1{},
		"StoryMethodExecuteStepV1":          domain.StoryMethodExecuteStepV1{},
		"StoryMethodExecutionV1":            domain.StoryMethodExecutionV1{},
		"StoryMethodExpansionV1":            domain.StoryMethodExpansionV1{},
		"StoryMethodFirstFrameV1":           domain.StoryMethodFirstFrameV1{},
		"StoryMethodGroupActionV1":          harness.StoryMethodGroupActionV1{},
		"StoryMethodGroupCheckRequestV1":    StoryMethodGroupCheckRequestV1{},
		"StoryMethodGroupCheckV1":           harness.StoryMethodGroupCheckV1{},
		"StoryMethodGroupProofV1":           harness.StoryMethodGroupProofV1{},
		"StoryMethodGroupReceiptV1":         harness.StoryMethodGroupReceiptV1{},
		"StoryMethodGroupRequestV1":         harness.StoryMethodGroupRequestV1{},
		"StoryMethodGroupSeedV1":            domain.StoryMethodGroupSeedV1{},
		"StoryMethodGroupV1":                harness.StoryMethodGroupV1{},
		"StoryMethodIdeaPreviewV1":          harness.StoryMethodIdeaPreviewV1{},
		"StoryMethodIdeaReceiptV1":          harness.StoryMethodIdeaReceiptV1{},
		"StoryMethodIdeaRequestV1":          harness.StoryMethodIdeaRequestV1{},
		"StoryMethodIdeaSelectionV1":        harness.StoryMethodIdeaSelectionV1{},
		"StoryMethodInputV1":                domain.StoryMethodInputV1{},
		"StoryMethodInvocationRequestV1":    harness.StoryMethodInvocationRequestV1{},
		"StoryMethodInvocationV1":           harness.StoryMethodInvocationV1{},
		"StoryMethodItemSeedV1":             domain.StoryMethodItemSeedV1{},
		"StoryMethodItemV1":                 harness.StoryMethodItemV1{},
		"StoryMethodMediaGenerationV1":      harness.StoryMethodMediaGenerationV1{},
		"StoryMethodMediaPreviewV1":         harness.StoryMethodMediaPreviewV1{},
		"StoryMethodMediaReceiptV1":         harness.StoryMethodMediaReceiptV1{},
		"StoryMethodMediaRequestV1":         harness.StoryMethodMediaRequestV1{},
		"StoryMethodMediaSelectionV1":       harness.StoryMethodMediaSelectionV1{},
		"StoryMethodMediaSourceV1":          domain.StoryMethodMediaSourceV1{},
		"StoryMethodOriginalIdeaV1":         domain.StoryMethodOriginalIdeaV1{},
		"StoryMethodOutlineApplyV1":         domain.StoryMethodOutlineApplyV1{},
		"StoryMethodPackageCheckV1":         harness.StoryMethodPackageCheckV1{},
		"StoryMethodPackageFileCheckV1":     harness.StoryMethodPackageFileCheckV1{},
		"StoryMethodPackageReceiptV1":       harness.StoryMethodPackageReceiptV1{},
		"StoryMethodPackageRequestV1":       harness.StoryMethodPackageRequestV1{},
		"StoryMethodPackageV1":              harness.StoryMethodPackageV1{},
		"StoryMethodPreviewV1":              harness.StoryMethodPreviewV1{},
		"StoryMethodReferenceRetireV1":      domain.StoryMethodReferenceRetireV1{},
		"StoryMethodRequirementV1":          domain.StoryMethodRequirementV1{},
		"StoryMethodReuseReceiptV1":         domain.StoryMethodReuseReceiptV1{},
		"StoryMethodReuseRequestV1":         domain.StoryMethodReuseRequestV1{},
		"StoryMethodRunRefV1":               harness.StoryMethodRunRefV1{},
		"StoryMethodScriptSaveV1":           domain.StoryMethodScriptSaveV1{},
		"StoryMethodShotApplyV1":            domain.StoryMethodShotApplyV1{},
		"StoryMethodShotProposeV1":          domain.StoryMethodShotProposeV1{},
		"StoryMethodSilentEditV1":           domain.StoryMethodSilentEditV1{},
		"StoryMethodSoundPreviewV1":         harness.StoryMethodSoundPreviewV1{},
		"StoryMethodSoundReceiptV1":         harness.StoryMethodSoundReceiptV1{},
		"StoryMethodSoundRequestV1":         harness.StoryMethodSoundRequestV1{},
		"StoryMethodSoundSelectionV1":       harness.StoryMethodSoundSelectionV1{},
		"StoryMethodSoundSourceV1":          domain.StoryMethodSoundSourceV1{},
		"StoryMethodSourceRefV1":            domain.StoryMethodSourceRefV1{},
		"StoryMethodStageDefinitionV1":      domain.StoryMethodStageDefinitionV1{},
		"StoryMethodStageReviewReceiptV1":   domain.StoryMethodStageReviewReceiptV1{},
		"StoryMethodStageReviewV1":          domain.StoryMethodStageReviewV1{},
		"StoryMethodStepPlanV1":             domain.StoryMethodStepPlanV1{},
		"StoryMethodStepReceiptV1":          domain.StoryMethodStepReceiptV1{},
		"StoryMethodStepRequestV1":          domain.StoryMethodStepRequestV1{},
		"StoryMethodStructureCheckV1":       domain.StoryMethodStructureCheckV1{},
		"StoryMethodStructureOperationV1":   domain.StoryMethodStructureOperationV1{},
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
	schemas["StoryMethodPreviewV1"].(domain.Row)["properties"].(domain.Row)["dependencyLock"] = invocationTypeSchema(reflect.TypeOf(harness.MethodDependencyLock{}), map[reflect.Type]bool{})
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

	props("StoryReferenceSelectionV1")["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	props("StoryReferenceSelectionV1")["bindings"] = domain.Row{"type": "array", "items": ref("FilmRevisionRefV1"), "minItems": 0, "maxItems": 3}
	props("StoryReferenceSetV1")["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	props("StoryReferenceSetV1")["images"] = domain.Row{"type": "array", "items": ref("StoryReferenceImageV1"), "minItems": 0, "maxItems": 3}
	props("StoryReferenceSetV1")["digest"] = domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	props("StoryReferenceImageV1")["index"] = domain.Row{"type": "integer", "minimum": 1, "maximum": 3}
	props("StoryReferenceImageV1")["submittedSHA256"] = domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	props("ImageReferenceProviderPlanV1")["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	props("ImageReferenceProviderPlanV1")["adapter"] = constant(gateway.SeedreamReferenceAdapter)
	props("ImageReferenceProviderPlanV1")["model"] = constant(gateway.SeedreamEditModel)
	props("ImageReferenceProviderPlanV1")["maxReferences"] = domain.Row{"type": "integer", "const": 3}
	props("ImageReferenceProviderPlanV1")["outputs"] = domain.Row{"type": "integer", "const": 1}
	props("ImageReferenceProviderPlanV1")["configurationDigest"] = domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	props("StoryMethodMediaSourceV1")["referenceSet"] = ref("StoryReferenceSetV1")
	props("StoryMethodMediaSelectionV1")["referenceProviderPlan"] = ref("ImageReferenceProviderPlanV1")
	var sources []domain.Row
	for _, key := range []string{"original", "saved"} {
		p := copyProps("StoryMethodInputV1")
		for _, k := range []string{"original", "saved"} {
			if key == k {
				p[k] = nn(p[k])
			} else {
				p[k] = domain.Row{"type": "null"}
			}
		}
		p["visual"] = domain.Row{"type": "string", "enum": []string{"still", "video"}}
		p["sound"] = domain.Row{"type": "string", "enum": []string{"silent", "voice"}}
		sources = append(sources, full(p))
	}
	schemas["StoryMethodInputV1"] = domain.Row{"oneOf": sources}
	var ops []domain.Row
	for _, pair := range [][2]string{{"subject-update", "subjectUpdate"}, {"subject-remove", "subjectRemove"}, {"subject-associate", "subject"}, {"script-save", "save"}, {"requirement-upsert", "requirement"}, {"shot-propose", "propose"}, {"shot-apply", "apply"}, {"reference-first-frame", "firstFrame"}, {"reference-direction", "direction"}, {"reference-retire", "retireReference"}, {"take-select", "adopt"}, {"coverage-confirm", "coverage"}, {"edit", "editing"}, {"outline-apply", "outline"}} {
		p := copyProps("StoryMethodStructureOperationV1")
		for k, v := range p {
			if k == "kind" {
				p[k] = constant(pair[0])
			} else if k == pair[1] {
				p[k] = nn(v)
			} else {
				p[k] = domain.Row{"type": "null"}
			}
		}
		for _, optional := range []string{"subject", "subjectUpdate", "subjectRemove"} {
			if pair[1] != optional {
				delete(p, optional)
			}
		}
		ops = append(ops, full(p))
	}
	schemas["StoryMethodStructureOperationV1"] = domain.Row{"oneOf": ops}
	var subjects []domain.Row
	for _, choice := range []string{"create", "existing"} {
		p := copyProps("StoryMethodSubjectV1")
		other := "existing"
		if choice == "existing" {
			other = "create"
		}
		delete(p, other)
		p[choice] = nn(p[choice])
		p["kind"] = domain.Row{"type": "string", "enum": []string{"character", "location", "prop"}}
		subjects = append(subjects, full(p))
	}
	schemas["StoryMethodSubjectV1"] = domain.Row{"oneOf": subjects}
	var media []domain.Row
	for _, kind := range []string{"image", "video"} {
		p := copyProps("StoryMethodMediaGenerationV1")
		delete(p, "referenceSet")
		p["kind"] = constant(kind)
		if kind == "image" {
			p["video"] = domain.Row{"type": "null"}
		} else {
			p["imageBinding"] = nn(p["imageBinding"])
			p["video"] = nn(p["video"])
			p["size"] = constant("")
		}
		media = append(media, full(p))
	}
	seedream := copyProps("StoryMethodMediaGenerationV1")
	seedream["kind"] = constant("image")
	seedream["referenceSet"] = ref("StoryReferenceSelectionV1")
	seedream["imageBinding"] = domain.Row{"type": "null"}
	seedream["video"] = domain.Row{"type": "null"}
	seedream["size"] = domain.Row{"type": "string", "enum": []string{"1024x1024", "1536x1024", "1024x1536"}}
	media = append(media, full(seedream))
	schemas["StoryMethodMediaGenerationV1"] = domain.Row{"oneOf": media}
	var sounds []domain.Row
	for _, kind := range []string{"speech-segment", "speech-assembly"} {
		p := copyProps("StoryMethodSoundRequestV1")
		p["kind"] = constant(kind)
		if kind == "speech-segment" {
			p["segment"] = nn(p["segment"])
		} else {
			p["segment"] = domain.Row{"type": "null"}
			p["expectedAudioDigest"] = constant("")
		}
		sounds = append(sounds, full(p))
	}
	schemas["StoryMethodSoundRequestV1"] = domain.Row{"oneOf": sounds}
	oldControl := copyProps("StoryMethodControlV1")
	delete(oldControl, "candidateTakeId")
	delete(oldControl, "expectedCheckerDigest")
	oldControl["kind"] = domain.Row{"type": "string", "enum": []string{"pause", "resume", "cancel", "redo-item"}}
	qualityControl := copyProps("StoryMethodControlV1")
	qualityControl["kind"] = constant("reject-candidate-redo")
	qualityControl["candidateTakeId"] = UUIDSchema()
	qualityControl["expectedCheckerDigest"] = domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	schemas["StoryMethodControlV1"] = domain.Row{"oneOf": []domain.Row{full(oldControl), full(qualityControl)}}
	props("StoryMethodInvocationV1")["lifecycle"] = domain.Row{"type": "string", "enum": []string{"open", "ending", "ended"}}
	props("StoryMethodHistoryItemV1")["lifecycle"] = domain.Row{"type": "string", "enum": []string{"open", "ending", "ended"}}
	props("StoryMethodRecordV1")["kind"] = domain.Row{"type": "string", "enum": []string{"source", "admission", "idea", "media", "sound", "step", "structure", "candidate", "group", "control", "reuse", "package", "end", "reopen", "import"}}
	for _, r := range []struct {
		name, kind, action string
		states             []string
	}{
		{"StoryMethodReopenReceiptV1", "story-method-action-receipt", "reopen-structure", []string{"applied", "not_found"}},
		{"StoryMethodEndingReceiptV1", "story-method-ending-receipt", "", []string{"accepted", "rejected", "not_found"}},
		{"StoryMethodAdmissionV1", "story-method-admission", "", []string{"accepted", "rejected", "not_found"}},
		{"StoryMethodStepReceiptV1", "story-method-action-receipt", "execute-domain-step", []string{"received", "applied", "rejected", "not_found"}},
		{"StoryMethodStageReviewReceiptV1", "story-method-action-receipt", "accept-stage", []string{"applied", "rejected", "not_found"}},
		{"StoryMethodIdeaReceiptV1", "story-method-action-receipt", "create-idea-run", []string{"applied", "rejected", "not_found"}},
		{"StoryMethodMediaReceiptV1", "story-method-action-receipt", "create-media-run", []string{"applied", "rejected", "not_found"}},
		{"StoryMethodSoundReceiptV1", "story-method-action-receipt", "create-sound-run", []string{"applied", "rejected", "not_found"}},
		{"StoryMethodCandidateReceiptV1", "story-method-action-receipt", "accept-candidate", []string{"applied", "not_found"}},
		{"StoryMethodImportReceiptV1", "story-method-action-receipt", "import-candidate", []string{"applied", "not_found"}},
		{"StoryMethodGroupReceiptV1", "story-method-action-receipt", "group-action", []string{"applied", "not_found"}},
		{"StoryMethodControlReceiptV1", "story-method-action-receipt", "item-control", []string{"applied", "rejected", "not_found"}},
		{"StoryMethodReuseReceiptV1", "story-method-action-receipt", "reuse-sample", []string{"applied", "not_found"}},
		{"StoryMethodPackageReceiptV1", "story-method-action-receipt", "accept-package", []string{"applied", "not_found"}},
	} {
		var choices []domain.Row
		for _, state := range r.states {
			p := copyProps(r.name)
			p["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
			p["kind"] = constant(r.kind)
			p["state"] = constant(state)
			if r.action != "" {
				p["actionType"] = constant(r.action)
			}
			if state == "not_found" {
				for _, k := range []string{"request", "preview", "result", "checker", "check", "original", "recordedAt", "appliedAt"} {
					if p[k] != nil {
						p[k] = domain.Row{"type": "null"}
					}
				}
				p["canonicalRequest"] = constant("")
				p["requestHash"] = constant("")
			} else {
				p["request"] = nn(p["request"])
				p["canonicalRequest"] = domain.Row{"type": "string", "minLength": 1}
				p["requestHash"] = domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
				p["recordedAt"] = nn(p["recordedAt"])
				if state == "rejected" {
					if p["preview"] != nil {
						p["preview"] = domain.Row{"type": "null"}
					}
				}
			}
			if r.name == "StoryMethodControlReceiptV1" {
				if state == "applied" {
					old := domain.Row{}
					for k, v := range p {
						old[k] = v
					}
					delete(old, "rejectedCandidate")
					old["request"] = full(oldControl)
					choices = append(choices, full(old))
					p["request"] = full(qualityControl)
					p["rejectedCandidate"] = nn(p["rejectedCandidate"])
				} else {
					delete(p, "rejectedCandidate")
				}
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
	base := "/projects/{projectID}/story-method/"
	paths[base+"invocations/{invocationID}/endings"] = domain.Row{"post": op("StoryMethodEndingRequestV1", "StoryMethodEndingReceiptV1")}
	for _, r := range [][3]string{{"candidate-import-options", "StoryMethodImportOptionsRequestV1", "StoryMethodImportOptionsV1"}, {"candidate-import-check", "StoryMethodImportRequestV1", "StoryMethodImportCheckV1"}, {"candidate-imports", "AcceptStoryMethodImportV1", "StoryMethodImportReceiptV1"}, {"structure-reopen-preview", "StoryMethodReopenRequestV1", "StoryMethodReopenPlanV1"}, {"structure-reopens", "ExecuteStoryMethodReopenV1", "StoryMethodReopenReceiptV1"}, {"preview", "StoryMethodInvocationRequestV1", "StoryMethodPreviewV1"}, {"invocations", "CreateStoryMethodInvocationV1", "StoryMethodAdmissionV1"}, {"idea-preview", "StoryMethodIdeaRequestV1", "StoryMethodIdeaPreviewV1"}, {"ideas", "CreateStoryMethodIdeaV1", "StoryMethodIdeaReceiptV1"}, {"media-preview", "StoryMethodMediaRequestV1", "StoryMethodMediaPreviewV1"}, {"media", "CreateStoryMethodMediaV1", "StoryMethodMediaReceiptV1"}, {"sound-preview", "StoryMethodSoundRequestV1", "StoryMethodSoundPreviewV1"}, {"sounds", "CreateStoryMethodSoundV1", "StoryMethodSoundReceiptV1"}, {"step-preview", "StoryMethodStepRequestV1", "StoryMethodStepPlanV1"}, {"steps", "StoryMethodExecuteStepV1", "StoryMethodStepReceiptV1"}, {"structure-check", "StoryMethodActionIdentityV1", "StoryMethodStructureCheckV1"}, {"structure-accept", "StoryMethodStageReviewV1", "StoryMethodStageReviewReceiptV1"}, {"candidate-check", "StoryMethodCandidateRequestV1", "StoryMethodCandidateCheckV1"}, {"candidate-accept", "AcceptStoryMethodCandidateV1", "StoryMethodCandidateReceiptV1"}, {"group-check", "StoryMethodGroupCheckRequestV1", "StoryMethodGroupCheckV1"}, {"groups", "StoryMethodGroupRequestV1", "StoryMethodGroupReceiptV1"}, {"controls", "StoryMethodControlV1", "StoryMethodControlReceiptV1"}, {"sample-reuse", "StoryMethodReuseRequestV1", "StoryMethodReuseReceiptV1"}, {"package-check", "StoryMethodPackageRequestV1", "StoryMethodPackageCheckV1"}, {"package-accept", "AcceptStoryMethodPackageV1", "StoryMethodPackageReceiptV1"}} {
		paths[base+r[0]] = domain.Row{"post": op(r[1], r[2])}
	}
	for _, r := range [][2]string{{"invocations/{invocationID}/imports/{messageID}", "StoryMethodImportReceiptV1"}, {"invocations/{invocationID}/structure-reopens/{messageID}", "StoryMethodReopenReceiptV1"}, {"admissions/{invocationID}", "StoryMethodAdmissionV1"}, {"invocations/{invocationID}", "StoryMethodInvocationV1"}, {"invocations/{invocationID}/ideas/{messageID}", "StoryMethodIdeaReceiptV1"}, {"invocations/{invocationID}/media/{messageID}", "StoryMethodMediaReceiptV1"}, {"invocations/{invocationID}/sounds/{messageID}", "StoryMethodSoundReceiptV1"}, {"invocations/{invocationID}/steps/{messageID}", "StoryMethodStepReceiptV1"}, {"invocations/{invocationID}/structure/{messageID}", "StoryMethodStageReviewReceiptV1"}, {"invocations/{invocationID}/candidates/{messageID}", "StoryMethodCandidateReceiptV1"}, {"invocations/{invocationID}/groups/{messageID}", "StoryMethodGroupReceiptV1"}, {"invocations/{invocationID}/controls/{messageID}", "StoryMethodControlReceiptV1"}, {"invocations/{invocationID}/reuse/{messageID}", "StoryMethodReuseReceiptV1"}, {"invocations/{invocationID}/package/{messageID}", "StoryMethodPackageReceiptV1"}} {
		v := op("", r[1])
		v["parameters"] = []domain.Row{{"in": "query", "name": "branchId", "required": true, "schema": UUIDSchema()}}
		paths[base+r[0]] = domain.Row{"get": v}
	}
	for _, r := range [][2]string{{"invocations", "StoryMethodHistoryPageV1"}, {"invocations/{invocationID}/records", "StoryMethodRecordsPageV1"}, {"invocations/{invocationID}/endings/{messageID}", "StoryMethodEndingReceiptV1"}} {
		v := op("", r[1])
		v["parameters"] = []domain.Row{{"in": "query", "name": "branchId", "required": true, "schema": UUIDSchema()}, {"in": "query", "name": "cursor", "schema": domain.Row{"type": "string", "maxLength": 4096}}, {"in": "query", "name": "limit", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 50}}, {"in": "query", "name": "expectedRevision", "schema": domain.Row{"type": "integer", "minimum": 1}}}
		path, ok := paths[base+r[0]].(domain.Row)
		if !ok {
			path = domain.Row{}
		}
		path["get"] = v
		paths[base+r[0]] = path
	}
}
