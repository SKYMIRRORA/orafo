package data

import (
	"context"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

func directorTestPlanning(t *testing.T) (DramaDirectorScene, DramaDirectorCoverage, DramaDirectorShotPlan) {
	t.Helper()
	var s DramaDirectorScene
	var c DramaDirectorCoverage
	var p DramaDirectorShotPlan
	for _, pair := range []struct {
		raw string
		out any
	}{
		{`{"kind":"scene_design","sceneId":"source-scene","scriptRefId":"script-source","beats":[{"beatId":"b1","actorId":"giver","objective":"交出信封","tactic":"递出","trigger":"对方伸手","reactionActorIds":["receiver"],"visibleEvidence":["信封离手"]}],"layout":{"coordinateBasis":"planning","entities":[{"entityId":"giver","x":0,"y":0,"facing":"东"},{"entityId":"receiver","x":2,"y":0,"facing":"西"}],"axisEndpoints":["giver","receiver"],"cameraRegions":["轴线南侧"],"lightSources":["窗光"]},"events":[{"eventId":"e1","actorId":"giver","targetId":"receiver","preconditions":[],"effect":"信封递到对方手中","afterEventIds":[],"visibilityRequirements":["双手接点可见"]}],"knowledgeReveals":[],"openDecisions":[]}`, &s},
		{`{"kind":"coverage_plan","sceneDesignRefId":"scene-proposal","coverage":[{"beatId":"b1","primaryShotIds":["s1"],"backupShotIds":[],"evidenceRequirement":"递交过程可见","reactionActorId":"receiver"}],"screenDirectionExceptions":[],"uncoveredBeatIds":[],"openDecisions":[]}`, &c},
		{`{"kind":"shot_plan","sceneDesignRefId":"scene-proposal","coverageRefId":"coverage-proposal","shots":[{"shotId":"s1","beatIds":["b1"],"framing":"中景","cameraRegion":"轴线南侧","cameraPath":"固定","eventIds":["e1"],"actorRequirements":["右手递左手接"],"mustBeVisible":["信封与两只手"],"plannedStartStateIds":[],"plannedEndStateIds":[],"dependencyBasis":"planned","audioRoute":"voiceover","capabilityRefId":"director-capabilities","audioInputRefIds":[],"timing":{"rateNumerator":24,"rateDenominator":1,"startFrame":0,"durationFrames":144,"headHandleFrames":0,"tailHandleFrames":0},"hardConstraints":["不可越轴"],"softTargets":[],"forbiddenResults":[],"executionBlockers":["未接媒体生产与观察，尚无真实声音"]}],"impactTargets":[],"openDecisions":[]}`, &p},
	} {
		if err := json.Unmarshal([]byte(pair.raw), pair.out); err != nil {
			t.Fatal(err)
		}
	}
	return s, c, p
}

func TestDramaDirectorPlanningCompilesCompleteOrdinaryShot(t *testing.T) {
	s, c, p := directorTestPlanning(t)
	shots, err := compileDramaDirectorShots(dramaAdoptionTestID("director-artifact"), s, c, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(shots) != 1 || shots[0].DurationSeconds != 6 || !domain.ValidID(shots[0].ProposalID) || !strings.Contains(shots[0].Description, `"cameraPath": "固定"`) || !strings.Contains(shots[0].Description, `"layout"`) || !strings.Contains(shots[0].Description, `"executionBlockers"`) || !strings.Contains(shots[0].Description, `"planningOnly": true`) {
		t.Fatal("compiler discarded original planning semantics", shots)
	}
	again, err := compileDramaDirectorShots(dramaAdoptionTestID("director-artifact"), s, c, p)
	if err != nil || !reflect.DeepEqual(shots, again) {
		t.Fatal("compile identity changed", err)
	}
	other, err := compileDramaDirectorShots(dramaAdoptionTestID("director-other"), s, c, p)
	if err != nil || other[0].ProposalID == shots[0].ProposalID {
		t.Fatal("candidate identity was reused", err)
	}
}

func TestDramaDirectorPlanningRejectsInvalidDependenciesAndFalseMedia(t *testing.T) {
	for name, mutate := range map[string]func(*DramaDirectorScene, *DramaDirectorCoverage, *DramaDirectorShotPlan){
		"duplicate local entity": func(s *DramaDirectorScene, _ *DramaDirectorCoverage, _ *DramaDirectorShotPlan) {
			s.Layout.Entities[1].EntityID = s.Layout.Entities[0].EntityID
		},
		"imaginary actor": func(s *DramaDirectorScene, _ *DramaDirectorCoverage, _ *DramaDirectorShotPlan) {
			s.Beats[0].ActorID = "missing"
		},
		"self cycle": func(s *DramaDirectorScene, _ *DramaDirectorCoverage, _ *DramaDirectorShotPlan) {
			s.Events[0].AfterEventIDs = []string{"e1"}
		},
		"unknown event prerequisite": func(s *DramaDirectorScene, _ *DramaDirectorCoverage, _ *DramaDirectorShotPlan) {
			s.Events[0].AfterEventIDs = []string{"other"}
		},
		"invalid axis": func(s *DramaDirectorScene, _ *DramaDirectorCoverage, _ *DramaDirectorShotPlan) {
			s.Layout.AxisEndpoints[1] = s.Layout.AxisEndpoints[0]
		},
		"nonfinite geometry": func(s *DramaDirectorScene, _ *DramaDirectorCoverage, _ *DramaDirectorShotPlan) {
			s.Layout.Entities[0].X = math.Inf(1)
		},
		"unknown beat": func(_ *DramaDirectorScene, c *DramaDirectorCoverage, _ *DramaDirectorShotPlan) {
			c.Coverage[0].BeatID = "missing"
		},
		"dangling shot": func(_ *DramaDirectorScene, c *DramaDirectorCoverage, _ *DramaDirectorShotPlan) {
			c.Coverage[0].PrimaryShotIDs = []string{"missing"}
		},
		"wrong scene proposal": func(_ *DramaDirectorScene, c *DramaDirectorCoverage, _ *DramaDirectorShotPlan) {
			c.SceneDesignRefID = "different"
		},
		"invented camera region": func(_ *DramaDirectorScene, _ *DramaDirectorCoverage, p *DramaDirectorShotPlan) {
			p.Shots[0].CameraRegion = "unknown"
		},
		"actual observation claim": func(_ *DramaDirectorScene, _ *DramaDirectorCoverage, p *DramaDirectorShotPlan) {
			p.Shots[0].DependencyBasis = "accepted_observation"
		},
		"invented audio input": func(_ *DramaDirectorScene, _ *DramaDirectorCoverage, p *DramaDirectorShotPlan) {
			p.Shots[0].AudioInputRefIDs = []string{"voice"}
		},
		"invented state": func(_ *DramaDirectorScene, _ *DramaDirectorCoverage, p *DramaDirectorShotPlan) {
			p.Shots[0].PlannedStartStateIDs = []string{"state"}
		},
		"missing media blocker": func(_ *DramaDirectorScene, _ *DramaDirectorCoverage, p *DramaDirectorShotPlan) {
			p.Shots[0].ExecutionBlockers = nil
		},
		"wrong capability": func(_ *DramaDirectorScene, _ *DramaDirectorCoverage, p *DramaDirectorShotPlan) {
			p.Shots[0].CapabilityRefID = "media-ready"
		},
		"zero frame rate": func(_ *DramaDirectorScene, _ *DramaDirectorCoverage, p *DramaDirectorShotPlan) {
			p.Shots[0].Timing.RateNumerator = 0
		},
		"overflow duration": func(_ *DramaDirectorScene, _ *DramaDirectorCoverage, p *DramaDirectorShotPlan) {
			p.Shots[0].Timing.DurationFrames = math.MaxInt64
			p.Shots[0].Timing.RateDenominator = math.MaxInt64
		},
		"over six shots": func(_ *DramaDirectorScene, _ *DramaDirectorCoverage, p *DramaDirectorShotPlan) {
			p.Shots = make([]DramaDirectorShot, 7)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, c, p := directorTestPlanning(t)
			mutate(&s, &c, &p)
			if err := ValidateDramaDirectorPlan(s, c, p); err == nil {
				t.Fatal("invalid planning accepted")
			}
		})
	}
}

func TestDramaDirectorAdoptionNeverTruncatesOrIgnoresOpenDecisions(t *testing.T) {
	for name, mutate := range map[string]func(*DramaDirectorScene, *DramaDirectorCoverage, *DramaDirectorShotPlan){
		"scene decision": func(s *DramaDirectorScene, _ *DramaDirectorCoverage, _ *DramaDirectorShotPlan) {
			s.OpenDecisions = []string{"选择递交物"}
		},
		"coverage decision": func(_ *DramaDirectorScene, c *DramaDirectorCoverage, _ *DramaDirectorShotPlan) {
			c.OpenDecisions = []string{"补反应镜"}
		},
		"shot decision": func(_ *DramaDirectorScene, _ *DramaDirectorCoverage, p *DramaDirectorShotPlan) {
			p.OpenDecisions = []string{"确认镜头"}
		},
		"unhandled impact": func(_ *DramaDirectorScene, _ *DramaDirectorCoverage, p *DramaDirectorShotPlan) {
			p.ImpactTargets = []string{"existing-shot"}
		},
		"oversized full meaning": func(s *DramaDirectorScene, _ *DramaDirectorCoverage, _ *DramaDirectorShotPlan) {
			s.Beats[0].Objective = strings.Repeat("细", 10001)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, c, p := directorTestPlanning(t)
			mutate(&s, &c, &p)
			if _, err := compileDramaDirectorShots(dramaAdoptionTestID("artifact"), s, c, p); err == nil {
				t.Fatal("silently discarded or truncated planning")
			}
		})
	}
}

func TestDramaDirectorCapabilitiesNeverClaimMedia(t *testing.T) {
	valid := domain.Row{"capabilityRefId": "director-capabilities", "features": []domain.Row{{"featureId": "planning.text", "supported": true, "adapterVerified": true, "productionValidated": false}, {"featureId": "media.production", "supported": false, "adapterVerified": false, "productionValidated": false}, {"featureId": "media.observation", "supported": false, "adapterVerified": false, "productionValidated": false}, {"featureId": "audio.observation", "supported": false, "adapterVerified": false, "productionValidated": false}}}
	if err := ValidateDramaDirectorCapabilities(marshalJSON(valid)); err != nil {
		t.Fatal(err)
	}
	for _, feature := range []string{"media.production", "media.observation", "audio.observation"} {
		t.Run(feature, func(t *testing.T) {
			var changed domain.Row
			_ = json.Unmarshal(marshalJSON(valid), &changed)
			for _, v := range changed["features"].([]any) {
				row := v.(map[string]any)
				if row["featureId"] == feature {
					row["supported"] = true
				}
			}
			if ValidateDramaDirectorCapabilities(marshalJSON(changed)) == nil {
				t.Fatal("false capability accepted")
			}
		})
	}
}

func directorTestReservation(t *testing.T) dramaDirectorReservation {
	s, c, p := directorTestPlanning(t)
	shots, err := compileDramaDirectorShots(dramaAdoptionTestID("dir-artifact"), s, c, p)
	if err != nil {
		t.Fatal(err)
	}
	r := dramaDirectorReservation{PlanID: dramaAdoptionTestID("dir-plan"), ArtifactID: dramaAdoptionTestID("dir-artifact"), WorkspaceID: dramaAdoptionTestID("workspace"), ProjectID: dramaAdoptionTestID("project"), BranchID: dramaAdoptionTestID("branch"), ActorID: dramaAdoptionTestID("author"), RequestHash: Hash("director intent")}
	r.Request = DramaDirectorAdoptionRequest{CommandID: dramaAdoptionTestID("dir-command"), Mode: "initial_only", Confirmed: true, RequirementID: dramaAdoptionTestID("requirement"), ExpectedEntityRevision: 1, ExpectedDocumentRevision: 1, ExpectedDocumentDigest: Hash("document")}
	r.Command = domain.Command{CommandID: r.Request.CommandID, Type: "drama.director.shots.apply", SchemaVersion: 1, WorkspaceID: r.WorkspaceID, ProjectID: r.ProjectID, BranchID: r.BranchID, Actor: domain.Actor{Kind: "user", ID: r.ActorID}, Scope: domain.Scope{EntityIDs: []string{dramaAdoptionTestID("script")}}, ExpectedRevisions: map[string]int64{dramaAdoptionTestID("document"): 1}, Payload: marshalJSON(dramaDirectorPayload{DocumentID: dramaAdoptionTestID("document"), RequirementID: r.Request.RequirementID, ArtifactID: r.ArtifactID, Shots: shots}), CorrelationID: r.PlanID}
	return r
}
func directorTestReservationRow(r dramaDirectorReservation) pgx.Row {
	return dramaAdoptionValues(r.PlanID, r.ArtifactID, r.WorkspaceID, r.ProjectID, r.BranchID, r.ActorID, r.RequestHash, json.RawMessage(marshalJSON(r.Request)), json.RawMessage(marshalJSON(r.Command)), json.RawMessage(nil))
}

func TestDramaDirectorOriginalReservationAndReplayGuards(t *testing.T) {
	r := directorTestReservation(t)
	t.Run("only original command transaction reserves", func(t *testing.T) {
		tx := &dramaAdoptionTestTx{rows: []pgx.Row{dramaAdoptionNoRow(), dramaAdoptionValues(false)}}
		if err := reserveDirectorAdoptionTx(context.Background(), tx, r, r.Command); err != nil {
			t.Fatal(err)
		}
		if len(tx.statements) != 3 || !strings.HasPrefix(tx.statements[2], "INSERT INTO drama_director_adoptions") {
			t.Fatal(tx.statements)
		}
	})
	t.Run("same original identity recovers", func(t *testing.T) {
		tx := &dramaAdoptionTestTx{rows: []pgx.Row{directorTestReservationRow(r)}}
		if err := reserveDirectorAdoptionTx(context.Background(), tx, r, r.Command); err != nil || len(tx.statements) != 1 {
			t.Fatal(err, tx.statements)
		}
	})
	t.Run("different intent rejected", func(t *testing.T) {
		tx := &dramaAdoptionTestTx{rows: []pgx.Row{directorTestReservationRow(r)}}
		changed := r
		changed.RequestHash = Hash("other")
		if err := reserveDirectorAdoptionTx(context.Background(), tx, changed, r.Command); errorCode(err) != "idempotency_conflict" {
			t.Fatal(err)
		}
	})
	t.Run("candidate cannot acquire second command", func(t *testing.T) {
		tx := &dramaAdoptionTestTx{rows: []pgx.Row{dramaAdoptionNoRow(), dramaAdoptionValues(true)}}
		if err := reserveDirectorAdoptionTx(context.Background(), tx, r, r.Command); errorCode(err) != "idempotency_conflict" {
			t.Fatal(err)
		}
	})
	t.Run("explicit human confirmation", func(t *testing.T) {
		in := r.Request
		in.Confirmed = false
		if validateDirectorAdoptionRequest(r.ProjectID, r.PlanID, r.ArtifactID, in) == nil {
			t.Fatal("implicit adoption accepted")
		}
		in = r.Request
		in.Mode = "replace_all"
		if validateDirectorAdoptionRequest(r.ProjectID, r.PlanID, r.ArtifactID, in) == nil {
			t.Fatal("destructive replacement accepted")
		}
	})
	t.Run("normal command replay cannot read reservation", func(t *testing.T) {
		tx := &dramaAdoptionTestTx{rows: []pgx.Row{dramaAdoptionValues(true)}}
		if err := rejectReservedDramaDirectorCommand(context.Background(), tx, r.Command.CommandID); errorCode(err) != "drama_adoption_required" {
			t.Fatal(err)
		}
	})
}

// Persistence/adoption fixtures use actual original commands and PG records.
// They do not claim a model generated this text; the HTTP browser fixture tests
// real Runtime admission and loopback supplier consumption independently.
type directorPGFixture struct {
	s                                                               *Store
	p                                                               Principal
	project                                                         domain.Project
	plan, task, run, artifact, entity, document, requirement, scene string
	request                                                         DramaDirectorAdoptionRequest
}

func newDirectorPGFixture(t *testing.T, priorShots ...bool) directorPGFixture {
	t.Helper()
	s, p, pr := fixture(t)
	ctx := context.Background()
	f := directorPGFixture{s: s, p: p, project: pr, plan: domain.ID(), task: domain.ID(), run: domain.ID(), artifact: domain.ID(), entity: domain.ID(), document: domain.ID(), requirement: domain.ID(), scene: domain.ID()}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	command := func(kind string, body domain.Row, revs map[string]int64) {
		t.Helper()
		if _, err := s.Execute(ctx, p, envelope(p, pr, kind, body, []string{f.entity}, revs)); err != nil {
			t.Fatal(kind, err)
		}
	}
	command("entity.create", domain.Row{"id": f.entity, "type": "script", "title": "递交信封", "content": "内景·旧书房\n\n她把信封递给来客。"}, nil)
	heading, action := domain.ID(), domain.ID()
	command("script.initialize", domain.Row{"id": f.document, "entityId": f.entity, "blocks": []domain.ScriptBlock{{ID: heading, Kind: "scene", Text: "内景·旧书房", SceneID: f.scene}, {ID: action, Kind: "action", Text: "她把信封递给来客。", SceneID: f.scene}}, "scenes": []domain.ScriptScene{{ID: f.scene, HeadingBlockID: heading, Number: "01"}}}, map[string]int64{f.entity: 1})
	command("coverage.requirement.upsert", domain.Row{"id": f.document, "requirementId": f.requirement, "text": "观众看清信封的交接", "blockId": action, "start": 0, "end": utf8.RuneCountInString("她把信封递给来客。")}, map[string]int64{f.document: 1})
	if len(priorShots) > 0 && priorShots[0] {
		proposal := domain.ID()
		command("script.shots.propose", domain.Row{"id": f.document, "proposalId": proposal, "requirementId": f.requirement, "title": "已有镜头", "description": "原镜头保持", "durationSeconds": 3}, map[string]int64{f.document: 2})
		command("script.shots.apply", domain.Row{"id": f.document, "proposalId": proposal, "confirmed": true}, map[string]int64{f.document: 3})
	}
	var raw json.RawMessage
	var docRev, entityRev int64
	if err := s.Pool.QueryRow(ctx, `SELECT d.document,d.revision,e.revision FROM script_documents d JOIN creative_entities e ON e.id=d.entity_id WHERE d.id=$1`, f.document).Scan(&raw, &docRev, &entityRev); err != nil {
		t.Fatal(err)
	}
	var doc domain.ScriptDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	view := dramaAdoptionRead{ScriptRefID: "script-source", ScriptRevision: docRev, DocumentDigest: dramaAdoptionDocumentDigest(raw), Blocks: []dramaAdoptionBlock{}}
	for _, b := range doc.Blocks {
		view.Blocks = append(view.Blocks, dramaAdoptionBlock{BlockID: b.ID, Kind: b.Kind, SceneID: b.SceneID, Text: b.Text})
		view.Coverage.CoveredIDs = append(view.Coverage.CoveredIDs, b.ID)
	}
	view.Coverage.ReadReceiptID = "read-source"
	view.Coverage.Complete = true
	view.Coverage.OmittedIDs = []string{}
	capability := marshalJSON(domain.Row{"capabilityRefId": "director-capabilities", "features": []domain.Row{{"featureId": "planning.text", "supported": true, "adapterVerified": true, "productionValidated": false, "limits": []string{}, "unverified": []string{}}, {"featureId": "media.production", "supported": false, "adapterVerified": false, "productionValidated": false, "limits": []string{}, "unverified": []string{"尚无真实媒体"}}, {"featureId": "media.observation", "supported": false, "adapterVerified": false, "productionValidated": false, "limits": []string{}, "unverified": []string{"尚无真实观察"}}, {"featureId": "audio.observation", "supported": false, "adapterVerified": false, "productionValidated": false, "limits": []string{}, "unverified": []string{"尚无真实听音"}}}})
	binding := dramaAdoptionBinding{TaskID: f.task, Generation: 1, RoleID: "director", TaskType: "shot.plan", InputDigest: Hash("original director fixed input"), Resources: []dramaAdoptionResource{{InputRefID: "script-source", Kind: "script", ID: f.document, Revision: docRev, Data: marshalJSON(view)}, {InputRefID: "director-capabilities", Kind: "capabilities", ID: "director-text-planning-v1", Revision: 1, Data: capability}}}
	for i := range binding.Resources {
		binding.Resources[i].Digest = dramaAdoptionDigest(binding.Resources[i].Data)
	}
	scene, coverage, plan := directorTestPlanning(t)
	scene.SceneID = f.scene
	plan.Shots = append(plan.Shots, plan.Shots[0])
	plan.Shots[1].ShotID = "s2"
	coverage.Coverage[0].PrimaryShotIDs = []string{"s1", "s2"}
	report := marshalJSON(domain.Row{"schemaVersion": 1, "taskType": "shot.plan", "inputDigest": binding.InputDigest, "payload": plan, "unresolved": []string{}})
	if err := drama.ValidatePayload("shot.plan", report); err != nil {
		t.Fatal("fixture must obey real admitted result contract", err)
	}
	coordinator := domain.ID()
	for _, run := range []string{coordinator, f.run} {
		exec(`INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data,result) VALUES($1,$2,$3,$4,$5,'succeeded','{}',$6)`, run, p.WorkspaceID, pr.ID, p.UserID, domain.ID(), marshalJSON(domain.Row{"text": string(report)}))
	}
	exec(`INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,$7)`, f.plan, coordinator, p.WorkspaceID, pr.ID, pr.BranchID, p.UserID, marshalJSON(domain.Row{"domainProfile": domain.Row{"kind": "drama-agents-v1", "invocationId": f.plan}}))
	spec, frozen := marshalJSON(domain.Row{"targetObjectId": f.entity}), marshalJSON(domain.Row{"objectRevision": entityRev})
	exec(`INSERT INTO production_tasks(id,plan_id,local_id,run_id,state,spec,frozen) VALUES($1,$2,'director',$3,'succeeded',$4,$5)`, f.task, f.plan, f.run, spec, frozen)
	exec(`INSERT INTO production_task_runs(task_id,generation,run_id,plan_revision,spec,frozen) VALUES($1,1,$2,1,$3,$4)`, f.task, f.run, spec, frozen)
	exec(`INSERT INTO drama_agent_task_bindings(task_id,generation,role_id,task_type,input_digest,binding) VALUES($1,1,'director','shot.plan',$2,$3)`, f.task, binding.InputDigest, marshalJSON(binding))
	op := "director-fixture-" + domain.ID()
	exec(`INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'succeeded','{}','{}','{}')`, op, f.run)
	for _, read := range []struct {
		id, operation string
		body          json.RawMessage
	}{{"source-read", "drama.script.revision.read", marshalJSON(view)}, {"cap-read", "drama.capabilities.read", capability}} {
		exec(`INSERT INTO drama_agent_tool_calls(task_id,generation,call_id,operation_id,model_attempt_operation_id,args_digest,input_digest,request,status,result,completed_at) VALUES($1,1,$2,$3,$4,$5,$5,'{}','succeeded',$6,now())`, f.task, read.id, read.operation, op, binding.InputDigest, read.body)
	}
	for _, proposal := range []struct {
		id, operation string
		body          json.RawMessage
	}{{plan.SceneDesignRefID, "drama.scene.design.propose", marshalJSON(scene)}, {plan.CoverageRefID, "drama.scene.coverage.propose", marshalJSON(coverage)}, {"actual-shots-proposal", "drama.shots.plan.propose", marshalJSON(plan)}, {"actual-final-result", "drama.role.result", report}} {
		exec(`INSERT INTO drama_agent_proposals(id,task_id,generation,call_id,operation_id,input_digest,payload,payload_digest) VALUES($1,$2,1,$1,$3,$4,$5,$6)`, proposal.id, f.task, proposal.operation, binding.InputDigest, proposal.body, dramaAdoptionDigest(proposal.body))
	}
	exec(`INSERT INTO production_artifacts(id,task_id,generation,run_id,kind,report,contract_passed,source_revision) VALUES($1,$2,1,$3,'drama.role.result',$4,true,1)`, f.artifact, f.task, f.run, report)
	f.request = DramaDirectorAdoptionRequest{CommandID: domain.ID(), Mode: "initial_only", Confirmed: true, RequirementID: f.requirement, ExpectedEntityRevision: entityRev, ExpectedDocumentRevision: docRev, ExpectedDocumentDigest: view.DocumentDigest}
	return f
}
func (f directorPGFixture) state(t *testing.T) string {
	t.Helper()
	var v string
	if err := f.s.Pool.QueryRow(context.Background(), `SELECT jsonb_build_array((SELECT document FROM script_documents WHERE id=$1),(SELECT revision FROM script_documents WHERE id=$1),(SELECT jsonb_agg(to_jsonb(e) ORDER BY id) FROM creative_entities e),(SELECT count(*) FROM drama_director_adoptions),(SELECT count(*) FROM commands),(SELECT jsonb_agg(to_jsonb(r) ORDER BY id) FROM runtime_runs r),(SELECT jsonb_agg(to_jsonb(a) ORDER BY operation_id) FROM runtime_attempts a),(SELECT count(*) FROM billing_holds))::text`, f.document).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestDramaDirectorAdoptionPGAtomicOriginalShotsReplayAndHistory(t *testing.T) {
	f := newDirectorPGFixture(t)
	ctx := context.Background()
	candidate, err := f.s.ReadDramaDirectorCandidate(ctx, f.p, f.project.ID, f.plan, f.artifact)
	if err != nil || !candidate.Adoptable || len(candidate.Shots) != 2 || len(candidate.RequirementChoices) != 1 {
		t.Fatal("candidate", candidate.Adoptable, len(candidate.Shots), len(candidate.RequirementChoices), candidate.Blockers, err)
	}
	var wg sync.WaitGroup
	results := make(chan domain.Result, 3)
	errs := make(chan error, 3)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := f.s.AdoptDramaDirectorCandidate(ctx, f.p, f.project.ID, f.plan, f.artifact, f.request)
			results <- v
			errs <- e
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var event int64
	for v := range results {
		if event == 0 {
			event = v.EventID
		}
		if v.CommandID != f.request.CommandID || v.EventID != event {
			t.Fatal("command identity changed", v)
		}
	}
	var raw json.RawMessage
	if err = f.s.Pool.QueryRow(ctx, `SELECT document FROM script_documents WHERE id=$1`, f.document).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var doc domain.ScriptDocument
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Proposals) != 2 || len(doc.Links) != 2 || len(doc.Blocks) != 2 || len(doc.Requirements) != 1 {
		t.Fatal("canonical script metadata lost", doc)
	}
	for _, proposal := range doc.Proposals {
		if proposal.State != "applied" || proposal.AppliedCommandID != f.request.CommandID {
			t.Fatal("ordinary proposal not applied", proposal)
		}
		var kind, content string
		if err = f.s.Pool.QueryRow(ctx, `SELECT type,content FROM creative_entities WHERE id=$1`, proposal.TargetEntityID).Scan(&kind, &content); err != nil || kind != "shot" || content != proposal.Description {
			t.Fatal("actual ordinary shot not consumed", err)
		}
	}
	var count int
	if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1 AND type='drama.director.shots.apply'`, f.request.CommandID).Scan(&count); err != nil || count != 1 {
		t.Fatal("did not use one original command", count, err)
	}
	before := f.state(t)
	recovered, err := f.s.ReadDramaDirectorAdoption(ctx, f.p, f.project.ID, f.plan, f.artifact, f.request.CommandID)
	if err != nil || !recovered.Replayed || recovered.EventID != event || f.state(t) != before {
		t.Fatal("read recovery changed execution", recovered, err)
	}
	changed := f.request
	changed.RequirementID = domain.ID()
	if _, err = f.s.AdoptDramaDirectorCandidate(ctx, f.p, f.project.ID, f.plan, f.artifact, changed); errorCode(err) != "idempotency_conflict" {
		t.Fatal("different adoption intent accepted", err)
	}
	// A later ordinary source edit cannot erase the original adoption history.
	if _, err = f.s.Pool.Exec(ctx, `UPDATE script_documents SET revision=revision+1 WHERE id=$1`, f.document); err != nil {
		t.Fatal(err)
	}
	history, err := f.s.ReadDramaDirectorCandidate(ctx, f.p, f.project.ID, f.plan, f.artifact)
	if err != nil || history.Adoption == nil || history.Adoption.CommandID != f.request.CommandID || history.Adoptable || history.TaskID != f.task || history.Generation != 1 || history.RunID != f.run || history.SourceEntityID != f.entity || history.ExpectedDocumentDigest != f.request.ExpectedDocumentDigest || len(history.Payload.Shots) != 2 {
		t.Fatal("historical adoption lost immutable origin", history.TaskID, history.Generation, history.RunID, history.SourceEntityID, err)
	}
	reserved := envelope(f.p, f.project, "entity.create", domain.Row{"id": domain.ID(), "type": "note", "title": "不可借用原ID"}, nil, nil)
	reserved.CommandID = f.request.CommandID
	if _, err = f.s.Execute(ctx, f.p, reserved); errorCode(err) != "drama_adoption_required" {
		t.Fatal("ordinary endpoint borrowed director identity", err)
	}
}

func TestDramaDirectorAdoptionPGRejectsStaleUnknownAndRollsBackAllShots(t *testing.T) {
	for _, scenario := range []string{"source revision changed", "original unknown", "irrelevant edit lease", "second shot insert failure", "fixed cap tampered", "source read incomplete"} {
		t.Run(scenario, func(t *testing.T) {
			f := newDirectorPGFixture(t)
			ctx := context.Background()
			mutate := func(q string, args ...any) {
				t.Helper()
				tag, e := f.s.Pool.Exec(ctx, q, args...)
				if e != nil || tag.RowsAffected() != 1 {
					t.Fatal("fixture mutation did not occur", tag, e)
				}
			}
			expectedCode := ""
			switch scenario {
			case "source revision changed":
				mutate(`UPDATE script_documents SET revision=revision+1 WHERE id=$1`, f.document)
				expectedCode = "drama_source_changed"
			case "original unknown":
				mutate(`UPDATE runtime_attempts SET status='unknown_outcome' WHERE run_id=$1`, f.run)
				expectedCode = "drama_original_unknown"
			case "irrelevant edit lease":
				f.request.EditLeases = []domain.EditLeaseProof{{ResourceKind: "timeline", ResourceID: domain.ID(), ClientID: domain.ID(), Generation: 1, Token: strings.Repeat("a", 64)}}
				expectedCode = "scope_mismatch"
			case "second shot insert failure":
				if _, err := f.s.Pool.Exec(ctx, `CREATE FUNCTION reject_second_director_shot() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.type='shot' AND (SELECT count(*) FROM creative_entities WHERE type='shot') >= 1 THEN RAISE EXCEPTION 'isolated second shot failure'; END IF; RETURN NEW; END $$; CREATE TRIGGER reject_director_second BEFORE INSERT ON creative_entities FOR EACH ROW EXECUTE FUNCTION reject_second_director_shot()`); err != nil {
					t.Fatal(err)
				}
			case "fixed cap tampered":
				mutate(`UPDATE drama_agent_task_bindings SET binding=jsonb_set(binding,'{resources,1,digest}',to_jsonb(repeat('0',64))) WHERE task_id=$1`, f.task)
				expectedCode = "drama_director_invalid"
			case "source read incomplete":
				mutate(`DELETE FROM drama_agent_tool_calls WHERE task_id=$1 AND operation_id='drama.script.revision.read'`, f.task)
				expectedCode = "drama_read_required"
			}
			before := f.state(t)
			_, err := f.s.AdoptDramaDirectorCandidate(ctx, f.p, f.project.ID, f.plan, f.artifact, f.request)
			if err == nil || expectedCode != "" && errorCode(err) != expectedCode || scenario == "second shot insert failure" && !strings.Contains(err.Error(), "isolated second shot failure") {
				t.Fatal("did not reach intended rejection/second actual insert", expectedCode, err)
			}
			if f.state(t) != before {
				t.Fatal("failed multi-shot adoption changed original source/entities/commands/run/fees")
			}
		})
	}
}

func TestDramaDirectorAdoptionPGInitialOnlyAndFinalTransactionFence(t *testing.T) {
	t.Run("original prepared with existing shots is never replaced", func(t *testing.T) {
		f := newDirectorPGFixture(t, true)
		ctx := context.Background()
		before := f.state(t)
		c, err := f.s.ReadDramaDirectorCandidate(ctx, f.p, f.project.ID, f.plan, f.artifact)
		if err != nil || c.Adoptable || len(c.Blockers) == 0 {
			t.Fatal("existing canonical shots not protected", err)
		}
		_, err = f.s.AdoptDramaDirectorCandidate(ctx, f.p, f.project.ID, f.plan, f.artifact, f.request)
		if errorCode(err) != "drama_director_invalid" || f.state(t) != before {
			t.Fatal("initial_only modified original shots", err)
		}
	})
	for _, change := range []string{"source changes after compile", "ordinary command wins ID after compile"} {
		t.Run(change, func(t *testing.T) {
			f := newDirectorPGFixture(t)
			ctx := context.Background()
			tx, err := f.s.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			branch, err := dramaAdoptionOwnerTx(ctx, tx, f.p, f.project.ID, f.plan, true)
			if err != nil {
				tx.Rollback(ctx)
				t.Fatal(err)
			}
			command, err := compileDirectorAdoptionTx(ctx, tx, f.p, f.project.ID, f.plan, f.artifact, branch, f.request)
			if err != nil {
				tx.Rollback(ctx)
				t.Fatal(err)
			}
			if err = tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			r := dramaDirectorReservation{PlanID: f.plan, ArtifactID: f.artifact, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: branch, ActorID: f.p.UserID, RequestHash: Hash("compiled original intent"), Request: f.request, Command: command}
			want := "drama_source_changed"
			if change == "source changes after compile" {
				if _, err = f.s.Pool.Exec(ctx, `UPDATE script_documents SET revision=revision+1 WHERE id=$1`, f.document); err != nil {
					t.Fatal(err)
				}
			} else {
				c := envelope(f.p, f.project, "entity.create", domain.Row{"id": domain.ID(), "type": "note", "title": "先到的合法命令"}, nil, nil)
				c.CommandID = f.request.CommandID
				if _, err = f.s.Execute(ctx, f.p, c); err != nil {
					t.Fatal(err)
				}
				want = "idempotency_conflict"
			}
			before := f.state(t)
			if _, err = f.s.execute(ctx, f.p, command, &dramaDirectorBridge{reservation: r}); errorCode(err) != want || before != f.state(t) {
				t.Fatal("final transaction accepted stale compiled source or foreign command", want, err)
			}
		})
	}
}
