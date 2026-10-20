package httpapi

import (
	"encoding/json"
	"orafo/internal/artboard"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"sort"
	"strings"
	"time"
)

// Dedicated closed schemas preserve Series nullable zero slots without changing
// shared Film, Command or older method contracts.
func registerSeriesAdaptationOpenAPI(paths, schemas domain.Row) {
	values := map[string]any{
		"SeriesHistoryItemV1":             harness.SeriesHistoryItemV1{},
		"SeriesHistoryPageV1":             harness.SeriesHistoryPageV1{},
		"SeriesHistoryRecordV1":           harness.SeriesHistoryRecordV1{},
		"SeriesHistoryRecordsV1":          harness.SeriesHistoryRecordsV1{},
		"SeriesAssemblyAlignmentV1":       domain.SeriesAssemblyAlignmentV1{},
		"SeriesAssemblyRequestV1":         domain.SeriesAssemblyRequestV1{},
		"SeriesAssemblySourceV1":          domain.SeriesAssemblySourceV1{},
		"SeriesAssemblyPlanV1":            domain.SeriesAssemblyPlanV1{},
		"SeriesAssemblyRenderRequestV1":   harness.SeriesAssemblyRenderRequestV1{},
		"SeriesAssemblyRenderPreviewV1":   harness.SeriesAssemblyRenderPreviewV1{},
		"CreateSeriesAssemblyRenderV1":    harness.CreateSeriesAssemblyRenderV1{},
		"SeriesAssemblyRenderReceiptV1":   harness.SeriesAssemblyRenderReceiptV1{},
		"SeriesAssemblyCandidateV1":       harness.SeriesAssemblyCandidateV1{},
		"SeriesAssemblyGenerationV1":      harness.SeriesAssemblyGenerationV1{},
		"SeriesDubbingSelectionV1":        domain.SeriesDubbingSelectionV1{},
		"SeriesVideoRenderRequestV1":      harness.SeriesVideoRenderRequestV1{},
		"SeriesAlignmentEditV1":           domain.SeriesAlignmentEditV1{},
		"SeriesTranscribeSentenceV1":      domain.SeriesTranscribeSentenceV1{},
		"SeriesTranscriptionV1":           harness.SeriesTranscriptionV1{},
		"SeriesSoundRequestV1":            harness.SeriesSoundRequestV1{},
		"SeriesSoundPreviewV1":            harness.SeriesSoundPreviewV1{},
		"CreateSeriesSoundV1":             harness.CreateSeriesSoundV1{},
		"SeriesSoundReceiptV1":            harness.SeriesSoundReceiptV1{},
		"SeriesSoundResultV1":             harness.SeriesSoundResultV1{},
		"SeriesSoundGenerationV1":         harness.SeriesSoundGenerationV1{},
		"SeriesAudioCandidateV1":          domain.SeriesAudioCandidateV1{},
		"SeriesAudioAcceptanceV1":         domain.SeriesAudioAcceptanceV1{},
		"SeriesSpeechOperationV1":         domain.SeriesSpeechOperationV1{},
		"SeriesTranslationRequestV1":      harness.SeriesTranslationRequestV1{},
		"SeriesTranslationPreviewV1":      harness.SeriesTranslationPreviewV1{},
		"CreateSeriesTranslationV1":       harness.CreateSeriesTranslationV1{},
		"SeriesTranslationReceiptV1":      harness.SeriesTranslationReceiptV1{},
		"SeriesTranslationResultV1":       harness.SeriesTranslationResultV1{},
		"SeriesTranslationGenerationV1":   harness.SeriesTranslationGenerationV1{},
		"SeriesTranslationProposalV1":     domain.SeriesTranslationProposalV1{},
		"SeriesTranslationOutputV1":       domain.SeriesTranslationOutputV1{},
		"SeriesTranslationSegmentV1":      domain.SeriesTranslationSegmentV1{},
		"SeriesFontOptionsV1":             harness.SeriesFontOptionsV1{},
		"SeriesMediaTextSelectionV1":      domain.SeriesMediaTextSelectionV1{},
		"SeriesManuscriptV1":              domain.SeriesManuscriptV1{},
		"SeriesManuscriptPinV1":           domain.SeriesManuscriptPinV1{},
		"SeriesTranscriptPinV1":           domain.SeriesTranscriptPinV1{},
		"SeriesTranscriptSnapshotV1":      domain.SeriesTranscriptSnapshotV1{},
		"SeriesMasterChoiceV1":            domain.SeriesMasterChoiceV1{},
		"SeriesMasterChoicesV1":           domain.SeriesMasterChoicesV1{},
		"SeriesPackageRequestV1":          domain.SeriesPackageRequestV1{},
		"SeriesPackagePlanV1":             domain.SeriesPackagePlanV1{},
		"SeriesPackageManifestV1":         domain.SeriesPackageManifestV1{},
		"SeriesPackageVariantV1":          domain.SeriesPackageVariantV1{},
		"SeriesPackageFileV1":             domain.SeriesPackageFileV1{},
		"SeriesPackageAcceptanceV1":       domain.SeriesPackageAcceptanceV1{},
		"PreparedSeriesPackageV1":         harness.PreparedSeriesPackageV1{},
		"SeriesPackageProjectionV1":       harness.SeriesPackageProjectionV1{},
		"CreateSeriesAdaptationV1":        harness.CreateSeriesAdaptationV1{},
		"CreateSeriesBoardRenderV1":       harness.CreateSeriesBoardRenderV1{},
		"CreateSeriesVideoRenderV1":       harness.CreateSeriesVideoRenderV1{},
		"SeriesAdaptationActionReceiptV1": harness.SeriesAdaptationActionReceiptV1{},
		"SeriesAdaptationActionResultV1":  harness.SeriesAdaptationActionResultV1{},
		"SeriesAdaptationActionV1":        harness.SeriesAdaptationActionV1{},
		"SeriesAdaptationAdmissionV1":     harness.SeriesAdaptationAdmissionV1{},
		"SeriesAdaptationBudgetV1":        domain.SeriesAdaptationBudgetV1{},
		"SeriesAdaptationExecutionV1":     domain.SeriesAdaptationExecutionV1{},
		"SeriesAdaptationInitialPlanV1":   domain.SeriesAdaptationInitialPlanV1{},
		"SeriesAdaptationInputV1":         domain.SeriesAdaptationInputV1{},
		"SeriesAdaptationInvocationV1":    harness.SeriesAdaptationInvocationV1{},
		"SeriesAdaptationPreviewV1":       harness.SeriesAdaptationPreviewV1{},
		"SeriesAdaptationRequestV1":       harness.SeriesAdaptationRequestV1{},
		"SeriesAdaptationStageV1":         domain.SeriesAdaptationStageV1{},
		"SeriesAdaptationUsageV1":         harness.SeriesAdaptationUsageV1{},
		"SeriesAdaptationVariantV1":       harness.SeriesAdaptationVariantV1{},
		"SeriesAdaptationWorkspaceV1":     harness.SeriesAdaptationWorkspaceV1{},
		"SeriesAlignmentCheckV1":          domain.SeriesAlignmentCheckV1{},
		"SeriesAlignmentLinkV1":           domain.SeriesAlignmentLinkV1{},
		"SeriesAssetPinV1":                domain.SeriesAssetPinV1{},
		"SeriesAssetProofV1":              domain.SeriesAssetProofV1{},
		"SeriesBoardCandidateV1":          domain.SeriesBoardCandidateV1{},
		"SeriesBoardGenerationV1":         harness.SeriesBoardGenerationV1{},
		"SeriesBoardRenderPreviewV1":      harness.SeriesBoardRenderPreviewV1{},
		"SeriesBoardRenderReceiptV1":      harness.SeriesBoardRenderReceiptV1{},
		"SeriesBoardRenderRequestV1":      harness.SeriesBoardRenderRequestV1{},
		"SeriesCandidateAdoptionV1":       domain.SeriesCandidateAdoptionV1{},
		"SeriesCandidateDecisionV1":       domain.SeriesCandidateDecisionV1{},
		"SeriesCandidateReviewV1":         domain.SeriesCandidateReviewV1{},
		"SeriesCaptionPlacementV1":        domain.SeriesCaptionPlacementV1{},
		"SeriesControlReceiptV1":          harness.SeriesControlReceiptV1{},
		"SeriesControlV1":                 harness.SeriesControlV1{},
		"SeriesDesignDocumentV1":          domain.SeriesDesignDocumentV1{},
		"SeriesDesignLayerV1":             domain.SeriesDesignLayerV1{},
		"SeriesDesignSelectionV1":         domain.SeriesDesignSelectionV1{},
		"SeriesDesignSnapshotV1":          domain.SeriesDesignSnapshotV1{},
		"SeriesExecuteStepV1":             domain.SeriesExecuteStepV1{},
		"SeriesFontProofV1":               domain.SeriesFontProofV1{},
		"SeriesFrozenAssetV1":             domain.SeriesFrozenAssetV1{},
		"SeriesFrozenMasterV1":            domain.SeriesFrozenMasterV1{},
		"SeriesLayerProtectionV1":         domain.SeriesLayerProtectionV1{},
		"SeriesLiteralProtectionV1":       domain.SeriesLiteralProtectionV1{},
		"SeriesMappedTimeV1":              domain.SeriesMappedTimeV1{},
		"SeriesMasterSelectionV1":         domain.SeriesMasterSelectionV1{},
		"SeriesMediaSelectionV1":          domain.SeriesMediaSelectionV1{},
		"SeriesOmittedUnitV1":             domain.SeriesOmittedUnitV1{},
		"SeriesPieceVisualV1":             domain.SeriesPieceVisualV1{},
		"SeriesProgramSelectionV1":        domain.SeriesProgramSelectionV1{},
		"SeriesProgramSnapshotV1":         domain.SeriesProgramSnapshotV1{},
		"SeriesProtectionV1":              domain.SeriesProtectionV1{},
		"SeriesSafeAreaV1":                domain.SeriesSafeAreaV1{},
		"SeriesScopeV1":                   domain.SeriesScopeV1{},
		"SeriesSourceRegionV1":            domain.SeriesSourceRegionV1{},
		"SeriesSpecificationV1":           domain.SeriesSpecificationV1{},
		"SeriesStepPlanV1":                domain.SeriesStepPlanV1{},
		"SeriesStepReceiptV1":             domain.SeriesStepReceiptV1{},
		"SeriesStepRequestV1":             domain.SeriesStepRequestV1{},
		"SeriesTextSourceUnitV1":          domain.SeriesTextSourceUnitV1{},
		"SeriesTextUnitV1":                domain.SeriesTextUnitV1{},
		"SeriesTimePieceV1":               domain.SeriesTimePieceV1{},
		"SeriesTimeRangeV1":               domain.SeriesTimeRangeV1{},
		"SeriesUnitRefV1":                 domain.SeriesUnitRefV1{},
		"SeriesVariantDraftV1":            domain.SeriesVariantDraftV1{},
		"SeriesVariantIdentityV1":         domain.SeriesVariantIdentityV1{},
		"SeriesVariantPlanCheckV1":        domain.SeriesVariantPlanCheckV1{},
		"SeriesVariantSpecV1":             domain.SeriesVariantSpecV1{},
		"SeriesVideoCandidateFactsV1":     domain.SeriesVideoCandidateFactsV1{},
		"SeriesVideoGenerationV1":         harness.SeriesVideoGenerationV1{},
		"SeriesVideoRenderPreviewV1":      harness.SeriesVideoRenderPreviewV1{},
		"SeriesVideoRenderReceiptV1":      harness.SeriesVideoRenderReceiptV1{},
		"SeriesRendererProfileV1":         artboard.Profile{},
	}
	named := map[reflect.Type]string{}
	for name, v := range values {
		named[reflect.TypeOf(v)] = name
	}
	var shape func(reflect.Type, bool, map[reflect.Type]bool) domain.Row
	shape = func(t reflect.Type, root bool, seen map[reflect.Type]bool) domain.Row {
		if t == reflect.TypeOf(harness.MethodDependencyLock{}) {
			return invocationTypeSchema(t, map[reflect.Type]bool{})
		}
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
		}
		if seen[t] {
			panic("recursive Series wire type: " + t.String())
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
				// encoding/json flattens exported anonymous structs such as the
				// original SpeechSegmentSelection in FrozenSpeechSegment.
				if f.Anonymous && tag[0] == "" && f.Type.Kind() == reflect.Struct {
					embedded := shape(f.Type, true, seen)
					for key, value := range embedded["properties"].(domain.Row) {
						p[key] = value
					}
					if fields, ok := embedded["required"].([]string); ok {
						required = append(required, fields...)
					}
					continue
				}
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
	constant := func(v any) domain.Row { return domain.Row{"const": v} }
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
	var sources []domain.Row
	for _, k := range []string{"design", "media", "program"} {
		sources = append(sources, full(domain.Row{"kind": constant(k), k: nn(props("SeriesMasterSelectionV1")[k])}))
	}
	schemas["SeriesMasterSelectionV1"] = domain.Row{"oneOf": sources}
	var mediaTexts []domain.Row
	for _, k := range []string{"manuscript", "transcript"} {
		mediaTexts = append(mediaTexts, full(domain.Row{"kind": constant(k), k: nn(props("SeriesMediaTextSelectionV1")[k])}))
	}
	schemas["SeriesMediaTextSelectionV1"] = domain.Row{"oneOf": mediaTexts}
	var protections []domain.Row
	for _, pair := range [][2]string{{"literal-text", "literal"}, {"source-interval", "interval"}, {"source-region", "region"}, {"editable-layer", "layer"}} {
		p := copyProps("SeriesProtectionV1")
		for _, k := range []string{"literal", "interval", "region", "layer"} {
			if k != pair[1] {
				delete(p, k)
			} else {
				p[k] = nn(p[k])
			}
		}
		p["kind"] = constant(pair[0])
		protections = append(protections, full(p))
	}
	schemas["SeriesProtectionV1"] = domain.Row{"oneOf": protections}
	var actions []domain.Row
	for _, kind := range []string{"source-confirm", "matrix-confirm", "variant-save", "variant-confirm", "candidate-review"} {
		p := copyProps("SeriesAdaptationActionV1")
		keep := map[string]bool{}
		switch kind {
		case "matrix-confirm":
			keep["matrixDigest"] = true
			keep["protections"] = true
		case "variant-save":
			keep["variantKey"] = true
			keep["expectedVariantRevision"] = true
			keep["draft"] = true
		case "variant-confirm":
			keep["variantKey"] = true
			keep["expectedVariantRevision"] = true
			keep["expectedDraftDigest"] = true
		case "candidate-review":
			keep["variantKey"] = true
			keep["expectedVariantRevision"] = true
			keep["candidateReview"] = true
		}
		for _, k := range []string{"matrixDigest", "protections", "variantKey", "expectedVariantRevision", "draft", "expectedDraftDigest", "candidateReview"} {
			if keep[k] {
				p[k] = nn(p[k])
			} else {
				delete(p, k)
			}
		}
		p["kind"] = constant(kind)
		p["confirmed"] = constant(kind != "variant-save")
		actions = append(actions, full(p))
	}
	schemas["SeriesAdaptationActionV1"] = domain.Row{"oneOf": actions}
	var controls []domain.Row
	for _, kind := range []string{"pause", "resume", "end", "recover-local"} {
		p := copyProps("SeriesControlV1")
		p["kind"] = constant(kind)
		if kind != "recover-local" {
			delete(p, "runId")
		}
		controls = append(controls, full(p))
	}
	schemas["SeriesControlV1"] = domain.Row{"oneOf": controls}
	var steps []domain.Row
	var speech []domain.Row
	for _, kind := range []string{"output-create", "initialize", "voice-create", "save", "adopt", "transcribe", "alignment-correct"} {
		p := copyProps("SeriesSpeechOperationV1")
		p["kind"] = constant(kind)
		if kind == "voice-create" {
			p["voice"] = nn(p["voice"])
		} else {
			delete(p, "voice")
		}
		if kind == "save" {
			p["segments"] = nn(p["segments"])
		} else {
			delete(p, "segments")
		}
		if kind == "adopt" {
			p["accept"] = ref("SeriesAudioAcceptanceV1")
		} else {
			delete(p, "accept")
		}
		if kind == "transcribe" {
			p["transcribe"] = ref("SeriesTranscribeSentenceV1")
		} else {
			delete(p, "transcribe")
		}
		if kind == "alignment-correct" {
			p["alignment"] = ref("SeriesAlignmentEditV1")
		} else {
			delete(p, "alignment")
		}
		speech = append(speech, full(p))
	}
	schemas["SeriesSpeechOperationV1"] = domain.Row{"oneOf": speech}
	for _, kind := range []string{"output-create", "candidate-adopt", "package-publish", "speech"} {
		p := copyProps("SeriesStepRequestV1")
		p["kind"] = constant(kind)
		if kind == "speech" {
			p["speech"] = ref("SeriesSpeechOperationV1")
		} else {
			delete(p, "speech")
		}
		if kind != "candidate-adopt" {
			delete(p, "candidate")
		} else {
			p["candidate"] = nn(p["candidate"])
		}
		if kind == "package-publish" {
			p["package"] = nn(p["package"])
			p["variantKey"] = constant("")
			p["expectedVariantRevision"] = constant(0)
		} else {
			delete(p, "package")
		}
		steps = append(steps, full(p))
	}
	schemas["SeriesStepRequestV1"] = domain.Row{"oneOf": steps}
	for _, r := range []struct {
		name, kind string
		states     []string
	}{
		{"SeriesTranslationReceiptV1", "series-translation-receipt", []string{"applied", "rejected", "not_found"}},
		{"SeriesSoundReceiptV1", "series-sound-receipt", []string{"applied", "rejected", "not_found"}},
		{"SeriesAdaptationAdmissionV1", "series-adaptation-admission", []string{"accepted", "rejected", "not_found"}},
		{"SeriesAdaptationActionReceiptV1", "series-adaptation-action", []string{"applied", "rejected", "not_found"}},
		{"SeriesControlReceiptV1", "series-control-receipt", []string{"applied", "rejected", "not_found"}},
		{"SeriesBoardRenderReceiptV1", "series-board-render-receipt", []string{"applied", "rejected", "not_found"}},
		{"SeriesVideoRenderReceiptV1", "series-video-render-receipt", []string{"applied", "rejected", "not_found"}},
		{"SeriesAssemblyRenderReceiptV1", "series-assembly-render-receipt", []string{"applied", "rejected", "not_found"}},
		{"SeriesStepReceiptV1", "series-step-receipt", []string{"received", "applied", "rejected", "not_found"}},
	} {
		var states []domain.Row
		for _, state := range r.states {
			p := copyProps(r.name)
			p["schemaVersion"] = constant(1)
			p["kind"] = constant(r.kind)
			p["state"] = constant(state)
			if state == "not_found" {
				for _, k := range []string{"request", "preview", "result", "recordedAt", "appliedAt"} {
					if p[k] != nil {
						p[k] = domain.Row{"type": "null"}
					}
				}
				p["canonicalRequest"] = constant("")
				p["requestHash"] = constant("")
			} else {
				p["request"] = nn(p["request"])
				p["recordedAt"] = nn(p["recordedAt"])
				p["canonicalRequest"] = domain.Row{"type": "string", "minLength": 1}
				p["requestHash"] = domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
			}
			states = append(states, full(p))
		}
		schemas[r.name] = domain.Row{"oneOf": states}
	}
	props("SeriesAdaptationInputV1")["variants"] = domain.Row{"type": "array", "items": ref("SeriesVariantSpecV1"), "minItems": 1, "maxItems": 24}
	props("SeriesAdaptationPreviewV1")["dependencyLock"] = invocationTypeSchema(reflect.TypeOf(harness.MethodDependencyLock{}), map[reflect.Type]bool{})
	const prefix = "/projects/{projectID}/series-adaptations"
	op := func(body, result string) domain.Row {
		v := domain.Row{"responses": domain.Row{"200": domain.Row{"description": "Original full typed plan, projection or semantic receipt; GET never dispatches.", "content": domain.Row{"application/json": domain.Row{"schema": ref(result)}}}, "400": domain.Row{"description": "Invalid input"}, "403": domain.Row{"description": "Current access denied"}, "404": domain.Row{"description": "Outside original scope; never retry permission"}, "409": domain.Row{"description": "Full durable rejection or conflict; preserve original identity"}, "503": domain.Row{"description": "Unavailable, preserve original identity"}}}
		if body != "" {
			v["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(body)}}}
		}
		return v
	}
	for _, r := range [][3]string{
		{"/{invocationID}/translation-preview", "SeriesTranslationRequestV1", "SeriesTranslationPreviewV1"}, {"/{invocationID}/translations", "CreateSeriesTranslationV1", "SeriesTranslationReceiptV1"},
		{"/{invocationID}/sound-preview", "SeriesSoundRequestV1", "SeriesSoundPreviewV1"}, {"/{invocationID}/sounds", "CreateSeriesSoundV1", "SeriesSoundReceiptV1"},
		{"/preview", "SeriesAdaptationRequestV1", "SeriesAdaptationPreviewV1"}, {"", "CreateSeriesAdaptationV1", "SeriesAdaptationAdmissionV1"},
		{"/{invocationID}/actions", "SeriesAdaptationActionV1", "SeriesAdaptationActionReceiptV1"}, {"/{invocationID}/controls", "SeriesControlV1", "SeriesControlReceiptV1"},
		{"/{invocationID}/step-preview", "SeriesStepRequestV1", "SeriesStepPlanV1"}, {"/{invocationID}/steps", "SeriesExecuteStepV1", "SeriesStepReceiptV1"},
		{"/{invocationID}/package-preview", "SeriesPackageRequestV1", "PreparedSeriesPackageV1"},
		{"/{invocationID}/board-preview", "SeriesBoardRenderRequestV1", "SeriesBoardRenderPreviewV1"}, {"/{invocationID}/boards", "CreateSeriesBoardRenderV1", "SeriesBoardRenderReceiptV1"},
		{"/{invocationID}/video-preview", "SeriesVideoRenderRequestV1", "SeriesVideoRenderPreviewV1"}, {"/{invocationID}/videos", "CreateSeriesVideoRenderV1", "SeriesVideoRenderReceiptV1"},
		{"/{invocationID}/assembly-preview", "SeriesAssemblyRenderRequestV1", "SeriesAssemblyRenderPreviewV1"}, {"/{invocationID}/assemblies", "CreateSeriesAssemblyRenderV1", "SeriesAssemblyRenderReceiptV1"},
	} {
		paths[prefix+r[0]] = domain.Row{"post": op(r[1], r[2])}
	}
	paths[prefix+"/sources"] = domain.Row{"get": op("", "SeriesMasterChoicesV1")}
	paths[prefix+"/fonts"] = domain.Row{"get": op("", "SeriesFontOptionsV1")}
	paths[prefix+"/history"] = domain.Row{"get": op("", "SeriesHistoryPageV1")}
	paths[prefix+"/{invocationID}/records"] = domain.Row{"get": op("", "SeriesHistoryRecordsV1")}
	paths[prefix+"/{invocationID}/translations/{operationID}"] = domain.Row{"get": op("", "SeriesTranslationReceiptV1")}
	paths[prefix+"/{invocationID}/sounds/{operationID}"] = domain.Row{"get": op("", "SeriesSoundReceiptV1")}
	paths[prefix+"/{invocationID}/assemblies/{operationID}"] = domain.Row{"get": op("", "SeriesAssemblyRenderReceiptV1")}
	for _, r := range [][2]string{{"", "SeriesAdaptationInvocationV1"}, {"/admission", "SeriesAdaptationAdmissionV1"}, {"/actions/{operationID}", "SeriesAdaptationActionReceiptV1"}, {"/controls/{operationID}", "SeriesControlReceiptV1"}, {"/steps/{operationID}", "SeriesStepReceiptV1"}, {"/boards/{operationID}", "SeriesBoardRenderReceiptV1"}, {"/videos/{operationID}", "SeriesVideoRenderReceiptV1"}} {
		paths[prefix+"/{invocationID}"+r[0]] = domain.Row{"get": op("", r[1])}
	}
}
