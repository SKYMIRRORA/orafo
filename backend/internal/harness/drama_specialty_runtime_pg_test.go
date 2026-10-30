package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
	"orafo/internal/gateway"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
)

func specialtyPGCanon(t *testing.T, a *Activities, s *data.Store, p data.Principal, project domain.Project) (string, int64, *DramaSpecialtyCanonSelection) {
	t.Helper()
	ctx := context.Background()
	blocks, scenes := directorSourceTestBlocks()
	target, script, revision := directorSourceTestEntity(t, s, p, project, "script", blocks, scenes)
	c, err := s.StoryState(ctx, p, project.ID, project.BranchID, script)
	if err != nil {
		t.Fatal(err)
	}
	block := c.Document.Blocks[1]
	anchor := domain.ScriptAnchor{SourceScriptID: script, SourceBranchID: project.BranchID, BlockSHA256: domain.ScriptHash(block.Text), BlockID: block.ID, BlockContentRevision: block.ContentRevision, ScriptRevision: c.Revision, Start: 0, End: len([]rune(block.Text)), OffsetUnit: "unicode_scalar", Quote: block.Text, SHA256: domain.ScriptHash(block.Text)}
	state := domain.StoryState{SchemaVersion: 1, Facts: []domain.StoryFact{{ID: domain.ID(), Claim: "SPECIALTY_CANON_ORIGINAL_FACT", Evidence: []domain.ScriptAnchor{anchor}}}, Knowledge: []domain.StoryKnowledge{}, Obligations: []domain.StoryObligation{}}
	command := domain.Command{CommandID: domain.ID(), CorrelationID: domain.ID(), Type: "script.story-state.save", SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{target}}, ExpectedRevisions: map[string]int64{script: c.Revision}, Payload: marshal(domain.Row{"id": script, "state": state})}
	if _, err = s.Execute(ctx, p, command); err != nil {
		t.Fatal(err)
	}
	order := 3
	return target, revision, &DramaSpecialtyCanonSelection{StoryPoint: DramaSpecialtyStoryPoint{BlockID: block.ID, Order: &order}, FactIDs: []string{state.Facts[0].ID}}
}

// Explicit metadata fixtures for the formal-record adapter. They establish no
// physical playback, render quality or external-format roundtrip. The Store
// formal freeze pipeline is separately exercised by specialty_sources_pg_test.
func specialtyPGDeliveryRecords(t *testing.T, s *data.Store, p data.Principal, project domain.Project) (string, string) {
	t.Helper()
	ctx := context.Background()
	asset, requirement, draft, round, delivery := domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID()
	sha := data.Hash("actual-fixed-record-fixture")
	_, err := s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height) VALUES($1,$2,$3,'fixed-specialty.png','image/png',24,$4,'specialty-owned-fixture',1,1)`, asset, p.WorkspaceID, project.ID, sha)
	if err != nil {
		t.Fatal(err)
	}
	var brief string
	var briefRevision int64
	if err = s.Pool.QueryRow(ctx, `SELECT id::text,revision FROM briefs WHERE project_id=$1 AND branch_id=$2`, project.ID, project.BranchID).Scan(&brief, &briefRevision); err != nil {
		t.Fatal(err)
	}
	spec := domain.BriefDocument{SchemaVersion: 1, OriginalStatement: "Recorded technical source", Goal: "A fixed cover", AspectRatio: "1:1", Facts: []domain.BriefFact{}, Constraints: []domain.GoalConstraint{}, Questions: []domain.OpenQuestion{}, Deliverables: []domain.DeliverableRequirement{{ID: requirement, Title: "Fixed cover", Format: "png", Required: true, Quantity: 1, ApproverID: p.UserID, AssetIDs: []string{asset}}}}
	if _, err = s.Pool.Exec(ctx, `INSERT INTO delivery_drafts(id,workspace_id,project_id,branch_id,brief_id,brief_revision,brief_document,bindings) VALUES($1,$2,$3,$4,$5,$6,$7,'[]')`, draft, p.WorkspaceID, project.ID, project.BranchID, brief, briefRevision, marshal(spec)); err != nil {
		t.Fatal(err)
	}
	// A recorded formal target is not an approval or a snapshot of today's project.
	if _, err = s.Pool.Exec(ctx, `INSERT INTO review_rounds(id,workspace_id,project_id,branch_id,title,reviewed_revision,snapshot,created_by,purpose) VALUES($1,$2,$3,$4,'Formal recorded source',1,$5,$6,'project')`, round, p.WorkspaceID, project.ID, project.BranchID, marshal(domain.Row{"deliveryTarget": domain.Row{"id": delivery}}), p.UserID); err != nil {
		t.Fatal(err)
	}
	dependency := domain.DeliveryUseDependency{RequirementID: requirement, FileKind: "cover", Kind: "file", AssetID: asset, SHA256: sha, Size: 24, OriginalDistribution: true}
	dependency.Key = "du-" + data.Hash(string(marshal(dependency)))
	graph := domain.Row{"dependencies": []domain.DeliveryUseDependency{dependency}, "coverage": domain.Row{"complete": true, "limit": 5000, "dependencyCount": 1, "assetCount": 1, "notes": []any{}}}
	files := []domain.DeliveryFile{{RequirementID: requirement, Title: "Fixed cover", Kind: "cover", Path: "cover.png", AssetID: asset, SHA256: sha, Size: 24, MIMEType: "image/png", Width: 1, Height: 1, Language: "none", LanguageSource: "author", ApproverID: p.UserID, Quality: "recorded"}}
	if _, err = s.Pool.Exec(ctx, `INSERT INTO delivery_revisions(id,workspace_id,project_id,branch_id,ordinal,draft_id,draft_revision,brief_id,brief_revision,project_revision,brief_document,files,round_id,created_by,use_dependencies,use_context) VALUES($1,$2,$3,$4,1,$5,1,$6,$7,1,$8,$9,$10,$11,$12,'{"purpose":"internal_review","commercial":"no"}')`, delivery, p.WorkspaceID, project.ID, project.BranchID, draft, brief, briefRevision, marshal(spec), marshal(files), round, p.UserID, marshal(graph)); err != nil {
		t.Fatal(err)
	}
	original, audit, err := s.ArchiveSnapshot(ctx, p, project.ID, project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	proof := map[string]domain.Row{asset: {"name": "fixed-specialty.png", "mime_type": "image/png", "size": 24, "sha256": sha, "storage_key": "specialty-owned-import-fixture", "width": 1, "height": 1}}
	imported, err := s.ImportProject(ctx, p, domain.ID(), data.Hash("owned-complete-project-import-fixture"), "Specialty actual import receipt", original, proof, marshal(audit))
	if err != nil {
		t.Fatal(err)
	}
	return delivery, imported.Project.ID
}

func specialtyPGPayload(t *testing.T, task string, read dramaSpecialtyRead) map[string]any {
	t.Helper()
	out := map[string]any{"summary": "Original recorded source reviewed within this task", "limitations": []string{"Physical observation, audience understanding, causal quality and publication were not verified"}, "evidence": map[string]any{"sourceRefIds": []string{"specialty-source"}, "readReceiptIds": []string{read.Coverage.ReadReceiptID}}}
	switch task {
	case "canon.knowledge.audit", "canon.change_impact":
		var v dramaSpecialtyCanonEvidence
		if json.Unmarshal([]byte(read.DataJSON), &v) != nil {
			t.Fatal("missing canonical source")
		}
		out["storyPoint"] = v.StoryPoint
		out["findings"] = []any{}
		if task == "canon.change_impact" {
			out["affectedRecordIds"] = v.SelectedFactIDs
			out["changesProposedOnly"] = true
		}
	case "delivery.spec.compile", "delivery.reopen.review":
		var v data.SpecialtyDeliveryEvidence
		if json.Unmarshal([]byte(read.DataJSON), &v) != nil {
			t.Fatal("missing formal source")
		}
		out["deliveryRevisionId"] = v.DeliveryRevisionID
		out["sourceCoverageComplete"] = v.SourceCoverage.Complete
		out["approvalState"] = v.Review.ApprovalState
		if task == "delivery.spec.compile" {
			entries := []any{}
			for _, f := range v.Files {
				entries = append(entries, map[string]any{"requirementId": f.RequirementID, "kind": f.Kind, "assetId": f.AssetID, "sha256": f.SHA256, "size": f.Size})
			}
			out["manifestEntries"] = entries
			out["physicalFilesChecked"] = false
		} else {
			if v.Reopen == nil {
				t.Fatal("missing original real import")
			}
			out["reopenedProjectId"], out["importRecordId"], out["archiveSHA256"] = v.Reopen.ProjectID, v.Reopen.ImportRecordID, v.Reopen.ArchiveSHA256
			out["reopenConclusion"] = "needs_review"
			out["physicalPlaybackChecked"], out["externalRoundtripChecked"] = false, false
		}
	case "evaluation.case.design", "evaluation.version.compare":
		var v struct {
			Evaluations []data.SpecialtyEvaluationEvidence `json:"evaluations"`
		}
		if json.Unmarshal([]byte(read.DataJSON), &v) != nil || len(v.Evaluations) == 0 {
			t.Fatal("missing real evaluation")
		}
		if task == "evaluation.case.design" {
			ids := []string{}
			for _, e := range v.Evaluations {
				ids = append(ids, e.EvaluationID)
			}
			out["evaluationIds"] = ids
			out["cases"] = []any{map[string]any{"caseId": "original_negative", "sourceEvaluationId": ids[0], "category": "negative", "inputDescription": "Use this explicitly selected original result", "expectedChecks": []string{"Retain original source and score receipts"}, "noModelScore": true}}
			out["approvedForPublication"] = false
		} else {
			out["leftEvaluationId"], out["rightEvaluationId"] = v.Evaluations[0].EvaluationID, v.Evaluations[1].EvaluationID
			ratings := []any{}
			for _, e := range v.Evaluations {
				ratings = append(ratings, map[string]any{"evaluationId": e.EvaluationID, "score": e.Score})
			}
			out["ratings"] = ratings
			out["sameObservedInputs"], out["causalConclusionAllowed"] = true, false
		}
	}
	return out
}

func TestDramaSpecialtyPGSixActualReadSubmitFinalOriginalArtifactsAndRealEvaluationPair(t *testing.T) {
	a, s, p, project, _ := productionFixture(t)
	ctx := context.Background()
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(p)
	target, revision, canon := specialtyPGCanon(t, a, s, p, project)
	delivery, reopened := specialtyPGDeliveryRecords(t, s, p, project)
	for _, role := range []string{"continuity", "edit_delivery", "final_qc"} {
		creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition(role, "GENERIC_ROLE_PROMPT_MUST_NOT_ENTER_SPECIALTY"), 0, 0)
	}
	var calls atomic.Int32
	var taskType string
	var profile creativeteam.SpecialtyBinding
	var stage int
	var payload map[string]any
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []gateway.Message `json:"messages"`
			Tools    []struct {
				Function struct{ Name string } `json:"function"`
			} `json:"tools"`
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil || r.URL.Path != "/v1/chat/completions" {
			t.Error("unexpected local wire")
			http.Error(w, "bad", 400)
			return
		}
		var contract struct {
			TaskType            string                           `json:"taskType"`
			InputDigest         string                           `json:"inputDigest"`
			SpecialtyProfileRef creativeteam.SpecialtyProfileRef `json:"specialtyProfileRef"`
		}
		found := false
		for _, message := range request.Messages {
			if message.Role == "system" && strings.Contains(message.Content, "GENERIC_ROLE_PROMPT_MUST_NOT_ENTER_SPECIALTY") {
				t.Error("generic role prompt mixed into independent specialty")
			}
			if message.Role == "system" && strings.Contains(message.Content, profile.Profile.ProfessionalPrompt) {
				found = true
			}
			if message.Role == "user" {
				var value = contract
				if json.Unmarshal([]byte(message.Content), &value) == nil && value.TaskType != "" {
					contract = value
				}
			}
		}
		definition, _ := drama.SpecialtyTask(taskType)
		names := []string{}
		for _, tool := range request.Tools {
			names = append(names, tool.Function.Name)
		}
		sort.Strings(names)
		wanted := []string{strings.ReplaceAll(drama.SpecialtyReadOperation, ".", "_"), strings.ReplaceAll(definition.SubmitOperation, ".", "_")}
		sort.Strings(wanted)
		if !found || contract.TaskType != taskType || contract.SpecialtyProfileRef != profile.Ref || !domain.ValidSHA256(contract.InputDigest) || strings.Join(names, ",") != strings.Join(wanted, ",") {
			t.Error("actual specialty prompt/ref/tool contract changed", contract, names)
			http.Error(w, "wrong contract", 400)
			return
		}
		n := calls.Add(1)
		switch stage {
		case 0:
			stage++
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("specialty_actual_source", strings.ReplaceAll(drama.SpecialtyReadOperation, ".", "_"), map[string]any{"inputRefId": "specialty-source"})}, "")
		case 1:
			stage++
			var read dramaSpecialtyRead
			if json.Unmarshal(marshal(canvasObservedTool(t, request.Messages, "specialty_actual_source")), &read) != nil || !read.Coverage.Complete || read.Coverage.ReadReceiptID != "specialty_actual_source" || read.DataJSON == "" {
				t.Error("specialty submit lacked actual complete source")
				http.Error(w, "missing read", 400)
				return
			}
			payload = specialtyPGPayload(t, taskType, read)
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("specialty_actual_submit", strings.ReplaceAll(definition.SubmitOperation, ".", "_"), map[string]any{"expectedInputDigest": contract.InputDigest, "payload": payload, "replacesProposalId": nil})}, "")
		case 2:
			stage++
			canvasObservedTool(t, request.Messages, "specialty_actual_submit")
			canvasMockReply(w, n, nil, dramaE2ERoleResult(taskType, contract.InputDigest, payload))
		default:
			t.Error("unexpected repeated model dispatch")
			http.Error(w, "extra", 500)
		}
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "specialty-loopback-only", APIKey: "loopback-only", AllowHTTP: true}, Client: provider.Client()}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	run := func(selection DramaSpecialtySelection, task string) (DramaPrepared, DramaAdmissionReceipt, ProductionPlan) {
		t.Helper()
		taskType, stage = task, 0
		profile, err = creativeteam.SpecialtyRuntimeProfile(selection.ProfileRef.ID)
		if err != nil {
			t.Fatal(err)
		}
		before := calls.Load()
		in := dramaE2EPrepare(target, task)
		in.ExpectedObjectRevision = revision
		in.Goal = "Read and propose only from these original recorded sources"
		in.SpecialtySelection = &selection
		policy, e := a.Repo.DramaSpecialtyPreparePolicy(ctx, scope, target, task, &selection)
		if e != nil || policy.SpecialtyProfileRef == nil || *policy.SpecialtyProfileRef != selection.ProfileRef {
			t.Fatal(policy, e)
		}
		in.ExpectedPolicyDigest = policy.PolicyDigest
		prepared, e := a.Repo.PrepareDrama(ctx, scope, in, configuration)
		if e != nil || prepared.Specialty == nil {
			t.Fatal("prepare did not freeze independent profile", e)
		}
		admitted := dramaE2EAdmit(t, a, scope, prepared, configuration)
		tick, e := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: admitted.PlanID})
		if e != nil || len(tick.Dispatch) != 1 {
			t.Fatal(tick, e)
		}
		if _, e = a.Repo.Transition(ctx, admitted.RunID, Running, ""); e != nil {
			t.Fatal(e)
		}
		for step := 1; step <= 3; step++ {
			result, e := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step})
			want := "continue"
			if step == 3 {
				want = "completed"
			}
			if e != nil || result.Outcome != want {
				t.Fatal(task, step, result, e)
			}
			a.Repo = NewRepository(s.Pool)
			replay, e := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step})
			if e != nil || replay.Outcome != want || calls.Load() != before+int32(step) {
				t.Fatal("original specialty step replay replaced or redispatched", replay, e, calls.Load())
			}
		}
		if _, e = a.Repo.Transition(ctx, admitted.RunID, Succeeded, ""); e != nil {
			t.Fatal(e)
		}
		if _, e = a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
			t.Fatal(e)
		}
		plan, e := a.Repo.Production(ctx, admitted.PlanID)
		if e != nil || len(plan.Artifacts) != 1 || !plan.Artifacts[0].ContractPassed || plan.Tasks[0].State != "delivered" {
			t.Fatal(plan, e)
		}
		trace, e := s.CreativeTeamTrace(ctx, p, creativeteam.TraceQuery{ProjectID: project.ID, BranchID: project.BranchID}, admitted.TaskID, admitted.Generation)
		if e != nil || trace.Trace.SpecialtyProfileRef == nil || *trace.Trace.SpecialtyProfileRef != selection.ProfileRef || trace.Trace.Counts.Reads != 1 {
			t.Fatal("actual specialty trace lost fixed profile or read", trace, e)
		}
		return prepared, admitted, plan
	}
	canonProfile, _ := creativeteam.SpecialtyRuntimeProfile("continuity/canon_epistemic")
	canonSelection := DramaSpecialtySelection{ProfileRef: canonProfile.Ref, Canon: canon}
	first, firstAdmission, firstPlan := run(canonSelection, "canon.knowledge.audit")
	creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition("continuity", "GENERIC_ROLE_PROMPT_MUST_NOT_ENTER_SPECIALTY second definition"), 1, 1)
	second, secondAdmission, secondPlan := run(canonSelection, "canon.knowledge.audit")
	evaluations := []string{}
	for index, value := range []struct {
		Prepared  DramaPrepared
		Admission DramaAdmissionReceipt
		Plan      ProductionPlan
	}{{first, firstAdmission, firstPlan}, {second, secondAdmission, secondPlan}} {
		score := index + 2
		ref := value.Prepared.CreativeTeam.DefinitionRef
		receipt, e := s.RecordCreativeTeamEvaluation(ctx, p, creativeteam.EvaluationRequest{CommandID: domain.ID(), ProjectID: project.ID, BranchID: project.BranchID, TaskID: value.Admission.TaskID, Generation: value.Admission.Generation, DefinitionRef: creativeteam.InsightRef{Kind: "definition", ID: ref.ID, Revision: ref.Revision, Digest: ref.Digest}, ArtifactID: value.Plan.Artifacts[0].ID, Score: &score, Verdict: "needs_revision", Comment: "Author-selected deidentified original fixture"})
		if e != nil {
			t.Fatal(e)
		}
		evaluations = append(evaluations, receipt.CommandID)
	}
	impact := *canon
	impact.ProposedChange = "Hypothetically reveal this existing fact later"
	run(DramaSpecialtySelection{ProfileRef: canonProfile.Ref, Canon: &impact}, "canon.change_impact")
	deliveryProfile, _ := creativeteam.SpecialtyRuntimeProfile("edit_delivery/delivery_technical")
	run(DramaSpecialtySelection{ProfileRef: deliveryProfile.Ref, Delivery: &DramaSpecialtyDeliverySelection{DeliveryRevisionID: delivery}}, "delivery.spec.compile")
	run(DramaSpecialtySelection{ProfileRef: deliveryProfile.Ref, Delivery: &DramaSpecialtyDeliverySelection{DeliveryRevisionID: delivery, ReopenedProjectID: reopened}}, "delivery.reopen.review")
	evaluationProfile, _ := creativeteam.SpecialtyRuntimeProfile("final_qc/capability_evaluation")
	for _, task := range []string{"evaluation.case.design", "evaluation.version.compare"} {
		run(DramaSpecialtySelection{ProfileRef: evaluationProfile.Ref, Evaluation: &DramaSpecialtyEvaluationSelection{EvaluationIDs: evaluations, DeidentifiedConfirmed: true}}, task)
	}
	if calls.Load() != 21 {
		t.Fatal("six independent tasks plus one real comparison-side repeat must make exactly21 local model attempts", calls.Load())
	}
}
