package harness

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/drama"
)

func professionalHandoffUnitBinding(t *testing.T) DramaTaskBinding {
	t.Helper()
	_, b := professionalUnitBinding(t, "script_reviewer")
	payload := professionalPayloadFixtures(t)["episode_writer"]
	raw := json.RawMessage(dramaE2ERoleResult(professionalHandoffProducer, strings.Repeat("a", 64), payload))
	b.Resources = append(b.Resources, DramaFrozenResource{InputRefID: "candidate-source", Kind: "production_artifact", ID: uuid.NewString(), Revision: 1, Digest: dramaHash(raw), Data: raw})
	return b
}

func TestProfessionalHandoffPrepareOnlyRegisteredPair(t *testing.T) {
	in := dramaE2EPrepare(uuid.NewString(), professionalHandoffRecipient)
	in.PlanID, in.ExpectedPlanRevision, in.CandidateArtifactID = uuid.NewString(), 1, uuid.NewString()
	if _, err := validateDramaPrepare(in); err != nil {
		t.Fatal("registered professional handoff rejected", err)
	}
	for _, task := range drama.ProfessionalTasks() {
		if task.TaskType == professionalHandoffRecipient {
			continue
		}
		t.Run(task.TaskType, func(t *testing.T) {
			request := in
			request.TaskType = task.TaskType
			if _, err := validateDramaPrepare(request); err == nil {
				t.Fatal("unregistered recipient accepted candidate")
			}
			request.CandidateArtifactID = ""
			if _, err := validateDramaPrepare(request); err != nil {
				t.Fatal("standalone professional task regressed", err)
			}
		})
	}
	// CandidateReview v1 now supports an explicit complete recheck. Syntax may
	// accept real finding identities; the database still proves their exact
	// original producer/reviewer scope before any new task is admitted.
	recheck := in
	recheck.RecheckFindingIDs = []string{uuid.NewString()}
	if _, err := validateDramaPrepare(recheck); err != nil {
		t.Fatal("explicit professional recheck syntax regressed", err)
	}
	for _, mutate := range []struct {
		name string
		fn   func(*DramaPrepareRequest)
	}{
		{"no_plan", func(r *DramaPrepareRequest) { r.PlanID = "" }},
		{"invalid_artifact", func(r *DramaPrepareRequest) { r.CandidateArtifactID = "fake" }},
		{"invalid_recheck_identity", func(r *DramaPrepareRequest) { r.RecheckFindingIDs = []string{"not-a-finding-id"} }},
		{"rework", func(r *DramaPrepareRequest) { r.ReplaceTaskID, r.ReworkReceiptID = uuid.NewString(), uuid.NewString() }},
	} {
		t.Run(mutate.name, func(t *testing.T) {
			request := in
			mutate.fn(&request)
			if _, err := validateDramaPrepare(request); err == nil {
				t.Fatal("unsupported handoff input accepted")
			}
		})
	}
	// R-1026-02 adds a receipt-scoped complete recheck; actual finding
	// membership remains checked against the original generation in the store.
	in.RecheckFindingIDs = []string{uuid.NewString()}
	if _, err := validateDramaPrepare(in); err != nil {
		t.Fatal("registered complete recheck syntax regressed", err)
	}
}

func TestProfessionalHandoffReadRequiresBothActualSources(t *testing.T) {
	b := professionalHandoffUnitBinding(t)
	read := func(id, call string) json.RawMessage {
		raw, err := dramaProfessionalRead(b, marshal(map[string]any{"inputRefId": id}), call)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	native, candidate := read("professional-source", "read-native"), read("candidate-source", "read-candidate")
	var actual professionalRead
	if err := json.Unmarshal(candidate, &actual); err != nil || actual.SourceDigest != b.Resources[1].Digest || !actual.Coverage.Complete || !dramaJSONEqual(actual.Data, b.Resources[1].Data) {
		t.Fatal("candidate read lost complete typed original", err)
	}
	payload := func(refs, reads []string) json.RawMessage {
		result := professionalPayloadFixtures(t)["script_reviewer"]
		result["findings"] = []any{}
		result["candidateReview"] = map[string]any{"schemaVersion": 1, "reviewerTaskType": professionalReviewerTask, "subjectTaskType": professionalWriterTask, "reviewedRefId": "candidate-source", "resolutions": []any{}}
		result["evidence"] = map[string]any{"sourceRefIds": refs, "readReceiptIds": reads}
		return marshal(result)
	}
	refs := []string{"professional-source", "candidate-source"}
	valid := payload(refs, []string{"read-native", "read-candidate"})
	if err := validateProfessionalEvidence(b, valid, []json.RawMessage{native, candidate}); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name     string
		payload  json.RawMessage
		receipts []json.RawMessage
	}{
		{"signed_but_unread", valid, nil},
		{"only_original_read", valid, []json.RawMessage{native}},
		{"only_candidate_read", valid, []json.RawMessage{candidate}},
		{"omit_candidate_claim", payload([]string{"professional-source"}, []string{"read-native"}), []json.RawMessage{native, candidate}},
		{"repeat_original_instead_of_candidate", payload(refs, []string{"read-native", "read-native"}), []json.RawMessage{native, candidate}},
		{"invented_receipt", payload(refs, []string{"read-native", "offer-accepted"}), []json.RawMessage{native, candidate}},
		{"duplicate_source", payload([]string{"professional-source", "professional-source"}, []string{"read-native", "read-candidate"}), []json.RawMessage{native, candidate}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := validateProfessionalEvidence(b, test.payload, test.receipts); err == nil {
				t.Fatal("unread or forged source evidence accepted")
			}
		})
	}
	var forged professionalRead
	_ = json.Unmarshal(candidate, &forged)
	forged.Data = json.RawMessage(`{"not":"the original report"}`)
	if err := validateProfessionalEvidence(b, valid, []json.RawMessage{native, marshal(forged)}); err == nil {
		t.Fatal("receipt data changed without digest accepted")
	}
	forged = actual
	forged.Coverage.ReadReceiptID = "read-native"
	if err := validateProfessionalEvidence(b, valid, []json.RawMessage{native, marshal(forged)}); err == nil {
		t.Fatal("same read identity claimed for two sources")
	}
}

func TestProfessionalHandoffReadRejectsUntypedOrExpandedPair(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*DramaTaskBinding)
	}{
		{"wrong_recipient", func(b *DramaTaskBinding) { b.TaskType = "professional.colorist"; b.RoleID = "colorist" }},
		{"wrong_source_kind", func(b *DramaTaskBinding) { b.Resources[1].Kind = "candidate_script" }},
		{"wrong_producer", func(b *DramaTaskBinding) {
			var report map[string]any
			_ = json.Unmarshal(b.Resources[1].Data, &report)
			report["taskType"] = "professional.colorist"
			b.Resources[1].Data = marshal(report)
			b.Resources[1].Digest = dramaHash(b.Resources[1].Data)
		}},
		{"raw_report", func(b *DramaTaskBinding) {
			b.Resources[1].Data = marshal(map[string]any{"text": "no typed production contract"})
			b.Resources[1].Digest = dramaHash(b.Resources[1].Data)
		}},
		{"duplicate_candidate", func(b *DramaTaskBinding) { b.Resources = append(b.Resources, b.Resources[1]) }},
		{"changed_digest", func(b *DramaTaskBinding) { b.Resources[1].Digest = strings.Repeat("b", 64) }},
		{"unregistered_source", func(b *DramaTaskBinding) { b.Resources[1].InputRefID = "diagnostic-source" }},
		{"extra_unregistered_source", func(b *DramaTaskBinding) {
			b.Resources = append(b.Resources, DramaFrozenResource{InputRefID: "undeclared-source", Kind: "entity", Data: marshal(map[string]any{"private": "must not be ignored"})})
		}},
		{"diagnostic_ref_collision", func(b *DramaTaskBinding) {
			raw := marshal(map[string]any{"findingId": "diagnostic"})
			b.Resources = append(b.Resources, DramaFrozenResource{InputRefID: "professional-source", Kind: "drama_finding", Data: raw, Digest: dramaHash(json.RawMessage(raw))})
		}},
		{"diagnostic_digest_mismatch", func(b *DramaTaskBinding) {
			b.Resources = append(b.Resources, DramaFrozenResource{InputRefID: "finding-diagnostic", Kind: "drama_finding", Data: marshal(map[string]any{"findingId": "diagnostic"}), Digest: strings.Repeat("b", 64)})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			b := professionalHandoffUnitBinding(t)
			test.mutate(&b)
			if _, err := dramaProfessionalRead(b, marshal(map[string]any{"inputRefId": "candidate-source"}), "read-candidate"); err == nil {
				t.Fatal("invalid professional source accepted")
			}
		})
	}
}

func TestProfessionalHandoffSourceIndexPreservesOriginalReworkReading(t *testing.T) {
	_, binding := professionalUnitBinding(t, "episode_writer")
	binding.TaskID, binding.Generation = uuid.NewString(), 2
	prior := json.RawMessage(dramaE2ERoleResult(professionalWriterTask, strings.Repeat("a", 64), professionalPayloadFixtures(t)["episode_writer"]))
	rework := marshal(DramaReworkReceipt{TargetTaskID: binding.TaskID, TargetTaskType: professionalWriterTask, Generation: 1})
	finding := marshal(map[string]any{"findingId": "original"})
	binding.Resources = append(binding.Resources,
		DramaFrozenResource{InputRefID: "professional-previous", Kind: "professional_previous", ID: uuid.NewString(), Revision: 1, Digest: dramaHash(prior), Data: prior},
		DramaFrozenResource{InputRefID: "rework-plan", Kind: "rework_plan", Data: rework, Digest: dramaHash(json.RawMessage(rework))},
		DramaFrozenResource{InputRefID: "finding-original", Kind: "drama_finding", Data: finding, Digest: dramaHash(json.RawMessage(finding))},
	)
	for _, source := range []string{"professional-source", "professional-previous"} {
		if _, err := dramaProfessionalRead(binding, marshal(map[string]any{"inputRefId": source}), "actual-read-"+source); err != nil {
			t.Fatal("context integration blocked the original receipt-scoped rework source", source, err)
		}
	}
	binding.Resources[2].Data = marshal(DramaReworkReceipt{TargetTaskID: uuid.NewString(), TargetTaskType: professionalWriterTask, Generation: 1})
	binding.Resources[2].Digest = dramaHash(json.RawMessage(binding.Resources[2].Data))
	if _, err := dramaProfessionalRead(binding, marshal(map[string]any{"inputRefId": "professional-previous"}), "forged-rework"); err == nil {
		t.Fatal("an unrelated rework receipt authorized a previous candidate")
	}
}
