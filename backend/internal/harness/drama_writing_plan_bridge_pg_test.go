package harness

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
	"orafo/internal/gateway"
)

// This is a real PostgreSQL/loopback protocol test. The hand-written supplier
// responses establish provenance and control flow, not professional quality.
func TestDramaWritingPlanBridgePGProfessionalToNativeReviewedCAS(t *testing.T) {
	writingPlanBridgePG(t, false)
}

func TestDramaWritingPlanBridgePGExactRegisteredNumbers(t *testing.T) {
	writingPlanBridgePG(t, true)
}

func writingPlanBridgePG(t *testing.T, numericSourceOnly bool) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	// No developer callback: the bounded writing pair must use ordinary project authority.
	for _, professionalRole := range []string{"episode_writer", "script_reviewer"} {
		definition := creativeTeamTestDefinition(professionalRole, "固定专业与原生文字工具的显式测试配置。")
		task, err := drama.Task("professional." + professionalRole)
		if err != nil {
			t.Fatal(err)
		}
		known := map[string]bool{}
		for _, op := range definition.OperationIDs {
			known[op] = true
		}
		for _, op := range task.OperationIDs {
			if !known[op] {
				definition.OperationIDs = append(definition.OperationIDs, op)
				known[op] = true
			}
		}
		if professionalRole == "episode_writer" && !known["drama.writing_plan.read"] {
			definition.OperationIDs = append(definition.OperationIDs, "drama.writing_plan.read")
		}
		creativeTeamTestPublish(t, store, principal, definition, 0, 0)
	}
	_ = create
	target, document, heading, block, scene, blank := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	execute := func(kind string, payload domain.Row, revisions map[string]int64) {
		t.Helper()
		_, err := store.Execute(ctx, principal, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: kind, WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: principal.UserID}, Scope: domain.Scope{EntityIDs: []string{target}}, ExpectedRevisions: revisions, Payload: marshal(payload)})
		if err != nil {
			t.Fatal(kind, err)
		}
	}
	properties := json.RawMessage(`{}`)
	if numericSourceOnly {
		// Frozen professional metadata preserves exact PostgreSQL JSON, including
		// values that the deliberately restricted drama.Digest cannot encode.
		properties = json.RawMessage(`{"large":9007199254740993,"fraction":0.1234567890123456789}`)
	}
	execute("entity.create", domain.Row{"id": target, "type": "script", "title": "真实专业方案落实原稿", "content": "内景·门边\n周拿起钥匙，摸过刻痕。"}, nil)
	execute("script.initialize", domain.Row{"id": document, "entityId": target, "blocks": []domain.ScriptBlock{{ID: heading, Kind: "scene", Text: "内景·门边", SceneID: scene}, {ID: block, Kind: "action", Text: "周拿起钥匙，摸过刻痕。", SceneID: scene}, {ID: blank, Kind: "raw", Text: ""}}, "scenes": []domain.ScriptScene{{ID: scene, HeadingBlockID: heading, Number: "01A"}}}, map[string]int64{target: 1})
	if numericSourceOnly {
		// Seed registered database metadata exactly, independently of any generic
		// command decoder's number representation; all subsequent source reads
		// and bridge proofs still go through the real production implementation.
		if _, err := store.Pool.Exec(ctx, `UPDATE creative_entities SET properties=$2 WHERE id=$1`, target, properties); err != nil {
			t.Fatal(err)
		}
	}
	var entityRevision, documentRevision int64
	var originalDocument json.RawMessage
	var source string
	if err := store.Pool.QueryRow(ctx, `SELECT e.revision,d.revision,d.document,e.content FROM creative_entities e JOIN script_documents d ON d.entity_id=e.id WHERE e.id=$1`, target).Scan(&entityRevision, &documentRevision, &originalDocument, &source); err != nil {
		t.Fatal(err)
	}
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	var calls atomic.Int32
	dispatches := 0
	var role string
	var refs []string
	var payload map[string]any
	stage := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []gateway.Message `json:"messages"`
		}
		if r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&request) != nil {
			http.Error(w, "bad loopback request", 400)
			return
		}
		var contract struct{ TaskType, RoleID, InputDigest string }
		for _, message := range request.Messages {
			if message.Role == "user" {
				var candidate struct{ TaskType, RoleID, InputDigest string }
				if json.Unmarshal([]byte(message.Content), &candidate) == nil && candidate.TaskType != "" {
					contract = candidate
				}
			}
		}
		expectedTask, expectedRole := "professional."+role, role
		native := role == "episode.revise" || role == "script.recheck"
		if native {
			expectedTask = role
			expectedRole = "episode_writer"
			if role == "script.recheck" {
				expectedRole = "script_reviewer"
			}
		}
		if contract.TaskType != expectedTask || contract.RoleID != expectedRole {
			t.Error("wrong actual professional contract", contract, role)
			http.Error(w, "wrong contract", 400)
			return
		}
		n := calls.Add(1)
		stage++
		if stage <= len(refs) {
			operation := "drama_professional_input_read"
			if native {
				operation = "drama_script_revision_read"
				if strings.HasPrefix(refs[stage-1], "writing-plan") {
					operation = "drama_writing_plan_read"
				}
			}
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("review-read-"+refs[stage-1], operation, map[string]any{"inputRefId": refs[stage-1]})}, "")
			return
		}
		if stage == len(refs)+1 {
			if native {
				var reads []dramaBlockRead
				for _, ref := range refs {
					observed := canvasObservedTool(t, request.Messages, "review-read-"+ref)
					if strings.HasPrefix(ref, "writing-plan") {
						coverage, ok := observed["coverage"].(map[string]any)
						if !ok || coverage["complete"] != true || coverage["readReceiptId"] == "" {
							t.Error("missing actual complete advisory read", ref, observed)
							http.Error(w, "missing bridge read", 400)
							return
						}
					} else {
						var read dramaBlockRead
						if json.Unmarshal(marshal(observed), &read) != nil || read.ScriptRefID != ref || !read.Coverage.Complete || read.Coverage.ReadReceiptID == "" {
							t.Error("missing canonical read", ref, observed)
							http.Error(w, "missing canonical read", 400)
							return
						}
						reads = append(reads, read)
					}
				}
				operation := "drama_script_patch_propose"
				if role == "episode.revise" {
					var action dramaScriptBlock
					for _, b := range reads[0].Blocks {
						if b.BlockID == block {
							action = b
						}
					}
					if action.BlockID == "" || action.SceneID != scene || action.Text != "周拿起钥匙，摸过刻痕。" {
						t.Error("patch did not read actual stable block", action)
						http.Error(w, "wrong block", 400)
						return
					}
					action.Text = "周把钥匙对准门锁，指尖停在相同的刻痕上，抬眼追问来人。"
					payload = map[string]any{"episodeId": "ep-1", "baseRefId": "script-source", "mode": "patch", "blocks": []any{}, "patches": []any{map[string]any{"op": "replace_block", "blockId": block, "expectedContentRevision": int64(1), "newBlocks": []any{action}}}, "sceneIntents": []any{map[string]any{"sceneId": scene, "objective": "用可拍动作落实方案中的钥匙线索", "turningBeatId": "key-trace", "visibleEvidence": []string{"钥匙与门锁的同样刻痕"}}}, "stateChanges": []any{}, "adaptationAdditions": []any{}, "impactTargets": []string{block}, "unresolved": []string{}}
				} else {
					operation = "drama_review_findings_submit"
					var candidate dramaBlockRead
					receiptIDs := []string{}
					for _, read := range reads {
						receiptIDs = append(receiptIDs, read.Coverage.ReadReceiptID)
						if read.ScriptRefID == "candidate-script" {
							candidate = read
						}
					}
					ids := []string{}
					for _, b := range candidate.Blocks {
						ids = append(ids, b.BlockID)
					}
					payload = map[string]any{"reviewedRefId": "candidate-script", "reviewScope": map[string]any{"episodeIds": []string{"ep-1"}, "sceneIds": candidate.SceneIDs, "blockIds": ids}, "coverage": map[string]any{"readReceiptIds": receiptIDs, "omittedTargets": []string{}}, "criteria": []any{map[string]any{"criterion": "filmability", "outcome": "supported", "anchorIds": []string{block}, "explanation": "实际阅读原文与当前补丁，动作明确保留钥匙线索"}}, "findings": []any{}, "resolvedFindingIds": []string{}, "unresolved": []string{}}
				}
				canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("review-submit", operation, map[string]any{"expectedInputDigest": contract.InputDigest, "payload": payload})}, "")
				return
			}
			readIDs := []string{}
			for _, ref := range refs {
				observed := canvasObservedTool(t, request.Messages, "review-read-"+ref)
				var actual professionalRead
				if json.Unmarshal(marshal(observed), &actual) != nil || actual.InputRefID != ref || !actual.Coverage.Complete || actual.Coverage.ReadReceiptID == "" {
					t.Error("missing actual fixed read", ref, observed)
					http.Error(w, "missing read", 400)
					return
				}
				if ref == "professional-previous" && !strings.Contains(string(actual.Data), "周询问钥匙来历") {
					t.Error("rework did not actually read its unchanged original candidate")
					http.Error(w, "wrong previous", 400)
					return
				}
				readIDs = append(readIDs, actual.Coverage.ReadReceiptID)
			}
			payload["evidence"] = map[string]any{"sourceRefIds": refs, "readReceiptIds": readIDs}
			if err := drama.ValidatePayload(contract.TaskType, []byte(dramaE2ERoleResult(contract.TaskType, contract.InputDigest, payload))); err != nil {
				t.Error("invalid handwritten protocol payload", err)
				http.Error(w, "bad payload", 400)
				return
			}
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("review-submit", "drama_professional_"+role+"_submit", map[string]any{"expectedInputDigest": contract.InputDigest, "payload": payload, "replacesProposalId": nil})}, "")
			return
		}
		if stage == len(refs)+2 {
			observed := canvasObservedTool(t, request.Messages, "review-submit")
			if observed["notApplied"] != true || observed["inputDigest"] != contract.InputDigest {
				t.Error("final missed actual submission", observed)
				http.Error(w, "missing submit", 400)
				return
			}
			canvasMockReply(w, n, nil, dramaE2ERoleResult(contract.TaskType, contract.InputDigest, payload))
			return
		}
		t.Error("unexpected supplier call", stage)
		http.Error(w, "unexpected additional call", 500)
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "professional-review-loopback", APIKey: "loopback-only", AllowHTTP: true}, Client: provider.Client()}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	requestFor := func(taskType string, reads int) DramaPrepareRequest {
		request := dramaE2EPrepare(target, taskType)
		request.ExpectedObjectRevision = entityRevision
		request.Budget.MaxSteps, request.Limits = reads+2, dramaE2ELimits(reads+2)
		return request
	}
	svc := NewService(a.Repo.Pool, nil, a.Gateway)
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return principal.WorkspaceID, principal.UserID, nil })
	svc.SetProjectAccess(a.Authorize)
	svc.SetDramaScriptAdopter(func(r *http.Request, p ProductionPlan, artifact string, request data.DramaScriptAdoptionRequest) (domain.Result, error) {
		return store.AdoptDramaCandidate(r.Context(), principal, project.ID, p.ID, artifact, request)
	}, func(r *http.Request, p ProductionPlan, artifact, command string) (domain.Result, error) {
		return store.ReadDramaCandidateAdoption(r.Context(), principal, project.ID, p.ID, artifact, command)
	})
	httpCall := func(method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		svc.Handler().ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(string(marshal(body)))))
		return w
	}
	admit := func(request DramaPrepareRequest) (DramaPrepared, DramaAdmissionReceipt) {
		t.Helper()
		response := httpCall("POST", "/drama-agents/v1/plans/prepare", dramaPrepareHTTP{ProjectID: project.ID, BranchID: project.BranchID, DramaPrepareRequest: request})
		if response.Code != http.StatusOK {
			t.Fatal("ordinary HTTP prepare", response.Code, response.Body.String())
		}
		prepared, err := a.Repo.PrepareDrama(ctx, scope, request, configuration)
		if err != nil {
			t.Fatal(err)
		}
		recovered := httpCall("GET", "/drama-agents/v1/prepares/"+request.CommandID+"?projectId="+project.ID+"&branchId="+project.BranchID, nil)
		if recovered.Code != http.StatusOK || !dramaJSONEqual(response.Body.Bytes(), recovered.Body.Bytes()) {
			t.Fatal("original prepare GET recovery", recovered.Code, recovered.Body.String())
		}
		replay, err := a.Repo.PrepareDrama(ctx, scope, request, configuration)
		if err != nil || !dramaJSONEqual(marshal(prepared), marshal(replay)) {
			t.Fatal("prepare replay changed original identity", err)
		}
		command := DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: request.Budget.MaxSteps, ApproveOutputTokensPerCall: request.Budget.MaxOutputTokens}
		response = httpCall("POST", "/drama-agents/v1/plans", dramaAdmitHTTP{ProjectID: project.ID, BranchID: project.BranchID, DramaAdmitRequest: command})
		if response.Code != http.StatusAccepted {
			t.Fatal("ordinary HTTP admit", response.Code, response.Body.String())
		}
		var admitted DramaAdmissionReceipt
		if err = json.Unmarshal(response.Body.Bytes(), &admitted); err != nil {
			t.Fatal(err)
		}
		recoveredAdmission, err := a.Repo.AdmitDrama(ctx, scope, command, configuration)
		if err != nil || recoveredAdmission != admitted {
			t.Fatal("admission replay changed original ID", recoveredAdmission, admitted, err)
		}
		return prepared, admitted
	}
	run := func(admitted DramaAdmissionReceipt, nextRole string, nextRefs []string, nextPayload map[string]any) ProductionArtifact {
		t.Helper()
		role, refs, payload, stage = nextRole, nextRefs, nextPayload, 0
		before := calls.Load()
		tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: admitted.PlanID})
		if err != nil {
			t.Fatal(err)
		}
		var dispatch ProductionDispatch
		for _, item := range tick.Dispatch {
			if item.RunID == admitted.RunID {
				dispatch = item
			}
		}
		if dispatch.RunID == "" {
			t.Fatal("missing original dispatch", tick)
		}
		dispatches++
		if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, "isolated professional review protocol"); err != nil {
			t.Fatal(err)
		}
		for step := 1; step <= len(refs)+2; step++ {
			out, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step})
			want := "continue"
			if step == len(refs)+2 {
				want = "completed"
			}
			if err != nil || out.Outcome != want {
				t.Fatal("actual professional review step", step, out, err)
			}
			if nextRole == "episode.revise" && step == 2 {
				// At this point the original manuscript and only the writing
				// plan have real receipts; the independent review is unread.
				actualRun, getErr := a.Repo.Get(ctx, admitted.RunID)
				if getErr != nil {
					t.Fatal(getErr)
				}
				binding, getErr := a.Repo.DramaContext(ctx, actualRun)
				if getErr != nil {
					t.Fatal(getErr)
				}
				tx, getErr := a.Repo.Pool.Begin(ctx)
				if getErr != nil {
					t.Fatal(getErr)
				}
				getErr = validateWritingPlanReadsTx(ctx, tx, binding)
				_ = tx.Rollback(ctx)
				if getErr == nil {
					t.Fatal("native submission accepted with only one real advisory read")
				}
			}
			a.Repo = NewRepository(a.Repo.Pool)
			replay, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step})
			if err != nil || replay.Outcome != want || calls.Load()-before != int32(step) {
				t.Fatal("original attempt replay sent again", replay, err, calls.Load()-before)
			}
		}
		if _, err = a.Repo.Transition(ctx, admitted.RunID, Succeeded, "original loopback final completed"); err != nil {
			t.Fatal(err)
		}
		if _, err = a.ProductionFinish(ctx, dispatch); err != nil {
			t.Fatal(err)
		}
		publicPlan := httpCall("GET", "/drama-agents/v1/plans/"+admitted.PlanID, nil)
		if publicPlan.Code != http.StatusOK {
			t.Fatal("ordinary plan recovery lost current workflow", publicPlan.Code, publicPlan.Body.String())
		}
		plan, err := a.Repo.Production(ctx, admitted.PlanID)
		if err != nil {
			t.Fatal(err)
		}
		for _, artifact := range plan.Artifacts {
			if artifact.RunID == admitted.RunID {
				if !artifact.ContractPassed || artifact.Disposition != "delivered" {
					t.Fatal("professional artifact not delivered", artifact)
				}
				return artifact
			}
		}
		t.Fatal("original professional artifact missing")
		return ProductionArtifact{}
	}
	handoff := func(producer, recipient DramaAdmissionReceipt, artifact ProductionArtifact, purpose string) {
		t.Helper()
		plan, err := a.Repo.Production(ctx, recipient.PlanID)
		if err != nil {
			t.Fatal(err)
		}
		task, err := a.Repo.ProductionTask(ctx, recipient.TaskID)
		if err != nil {
			t.Fatal(err)
		}
		command := DramaHandoffCommand{CommandID: uuid.NewString(), Action: "offer", ProducerTaskID: producer.TaskID, ProducerGeneration: producer.Generation, ArtifactID: artifact.ID, RecipientTaskID: recipient.TaskID, RecipientGeneration: recipient.Generation, Purpose: purpose, ExpectedPlanRevision: plan.Revision, ExpectedRecipientRevision: task.Revision, ExpectedInputDigest: recipient.InputDigest}
		for _, action := range []string{"offer", "validate", "accept_for_context"} {
			command.CommandID, command.Action = uuid.NewString(), action
			response := httpCall("POST", "/drama-agents/v1/plans/"+recipient.PlanID+"/handoffs", command)
			if response.Code != http.StatusOK {
				t.Fatal("ordinary handoff HTTP", action, response.Code, response.Body.String())
			}
			var out DramaHandoffReceipt
			if err = json.Unmarshal(response.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			recovered, err := a.Repo.DramaHandoff(ctx, scope, command)
			if err != nil || recovered != out {
				t.Fatal("handoff replay changed original receipt", action, recovered, out, err)
			}
			command.OfferID = out.OfferID
			if out.ArtifactDigest != DramaArtifactDigest(artifact) || out.InputDigest != recipient.InputDigest {
				t.Fatal("handoff changed original artifact/digest", out)
			}
		}
	}
	writerPayload := professionalPayloadFixtures(t)["episode_writer"]
	// This deterministic fixture has no unresolved TEXT issue. The text-only
	// profile still grants no media observation, generation or adoption rights.
	writerPayload["limitations"] = []any{}
	for _, restricted := range []DramaPrepareRequest{requestFor("professional.producer", 1), requestFor(professionalReviewerTask, 1)} {
		denied := httpCall("POST", "/drama-agents/v1/plans/prepare", dramaPrepareHTTP{ProjectID: project.ID, BranchID: project.BranchID, DramaPrepareRequest: restricted})
		if denied.Code != http.StatusForbidden || !strings.Contains(denied.Body.String(), "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED") {
			t.Fatal("ordinary writing exception expanded to another profession or standalone review", denied.Code, denied.Body.String())
		}
	}
	writerPrepared, writer := admit(requestFor(professionalWriterTask, 1))
	if writerPrepared.OrdinaryWritingWorkflow != 1 {
		t.Fatal("ordinary preparation did not derive a versioned restricted workflow")
	}
	// A historical zero is not silently upgraded by the same role name. Check
	// both the last provider gate and historical plan read without dispatching.
	var originalBinding json.RawMessage
	if err = store.Pool.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, writer.TaskID, writer.Generation).Scan(&originalBinding); err != nil {
		t.Fatal(err)
	}
	var historical DramaTaskBinding
	if err = json.Unmarshal(originalBinding, &historical); err != nil {
		t.Fatal(err)
	}
	historical.OrdinaryWritingWorkflow = 0
	if strings.Contains(string(marshal(historical)), "ordinaryWritingWorkflow") {
		t.Fatal("historical fixture must omit the marker, rather than storing zero")
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=$1 WHERE task_id=$2 AND generation=$3`, marshal(historical), writer.TaskID, writer.Generation); err != nil {
		t.Fatal(err)
	}
	originalRun, err := a.Repo.Get(ctx, writer.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.guardProfessionalProvider(ctx, originalRun); err == nil || calls.Load() != 0 {
		t.Fatal("legacy professional binding inherited ordinary provider authority", err)
	}
	oldPlan := httpCall("GET", "/drama-agents/v1/plans/"+writer.PlanID, nil)
	if oldPlan.Code != http.StatusForbidden || !strings.Contains(oldPlan.Body.String(), "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED") {
		t.Fatal("historical professional plan lacked explicit authorization denial", oldPlan.Code, oldPlan.Body.String())
	}
	oldControl := httpCall("POST", "/drama-agents/v1/plans/"+writer.PlanID+"/inputs", dramaControlHTTP{MessageID: uuid.NewString(), Kind: "pause", TaskIDs: []string{writer.TaskID}, ExpectedPlanRevision: 1, ExpectedTaskRevisions: map[string]int64{writer.TaskID: 1}})
	if oldControl.Code != http.StatusForbidden || !strings.Contains(oldControl.Body.String(), "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED") {
		t.Fatal("historical professional control lacked explicit authorization denial", oldControl.Code, oldControl.Body.String())
	}
	oldRun := httpCall("GET", "/runs/"+writer.RunID, nil)
	if oldRun.Code != http.StatusForbidden || !strings.Contains(oldRun.Body.String(), "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED") {
		t.Fatal("historical professional Run lacked explicit authorization denial", oldRun.Code, oldRun.Body.String())
	}
	legacyList := httpCall("GET", "/plans?projectId="+project.ID+"&branchId="+project.BranchID, nil)
	var restrictedList struct {
		Plans                       []ProductionPlan `json:"plans"`
		RestrictedProfessionalPlans int              `json:"restrictedProfessionalPlans"`
	}
	if legacyList.Code != http.StatusOK || json.Unmarshal(legacyList.Body.Bytes(), &restrictedList) != nil || len(restrictedList.Plans) != 0 || restrictedList.RestrictedProfessionalPlans != 1 || strings.Contains(legacyList.Body.String(), writerPrepared.Request.Goal) {
		t.Fatal("generic production list leaked a historical professional plan", legacyList.Code, legacyList.Body.String())
	}
	for _, request := range []struct{ method, suffix string }{{"GET", ""}, {"POST", "/inputs"}} {
		denied := httpCall(request.method, "/plans/"+writer.PlanID+request.suffix, dramaControlHTTP{MessageID: uuid.NewString(), Kind: "pause", TaskIDs: []string{writer.TaskID}, ExpectedPlanRevision: 1, ExpectedTaskRevisions: map[string]int64{writer.TaskID: 1}})
		if denied.Code != http.StatusForbidden || !strings.Contains(denied.Body.String(), "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED") {
			t.Fatal("generic production route bypassed the historical professional gate", request.method, denied.Code, denied.Body.String())
		}
	}
	appendNative := requestFor("episode.revise", 1)
	appendNative.PlanID, appendNative.ExpectedPlanRevision = writer.PlanID, 1
	appendResponse := httpCall("POST", "/drama-agents/v1/plans/prepare", dramaPrepareHTTP{ProjectID: project.ID, BranchID: project.BranchID, DramaPrepareRequest: appendNative})
	if appendResponse.Code != http.StatusForbidden || !strings.Contains(appendResponse.Body.String(), "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED") {
		t.Fatal("native prepare borrowed an old restricted professional plan", appendResponse.Code, appendResponse.Body.String())
	}
	var originalPreparedSnapshot json.RawMessage
	if err = store.Pool.QueryRow(ctx, `SELECT snapshot FROM drama_agent_prepares WHERE command_id=$1`, writerPrepared.CommandID).Scan(&originalPreparedSnapshot); err != nil {
		t.Fatal(err)
	}
	legacyPrepared := writerPrepared
	legacyPrepared.OrdinaryWritingWorkflow = 0
	if _, err = store.Pool.Exec(ctx, `UPDATE drama_agent_prepares SET snapshot=$2 WHERE command_id=$1`, writerPrepared.CommandID, marshal(legacyPrepared)); err != nil {
		t.Fatal(err)
	}
	legacyPrepare := httpCall("GET", "/drama-agents/v1/prepares/"+writerPrepared.CommandID+"?projectId="+project.ID+"&branchId="+project.BranchID, nil)
	if legacyPrepare.Code != http.StatusForbidden || !strings.Contains(legacyPrepare.Body.String(), "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED") {
		t.Fatal("legacy prepare receipt inherited ordinary authority", legacyPrepare.Code, legacyPrepare.Body.String())
	}
	legacyPreparePOST := httpCall("POST", "/drama-agents/v1/plans/prepare", dramaPrepareHTTP{ProjectID: project.ID, BranchID: project.BranchID, DramaPrepareRequest: writerPrepared.Request})
	if legacyPreparePOST.Code != http.StatusForbidden || !strings.Contains(legacyPreparePOST.Body.String(), "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED") {
		t.Fatal("same-ID POST exposed a historical private professional preparation", legacyPreparePOST.Code, legacyPreparePOST.Body.String())
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE drama_agent_prepares SET snapshot=$2 WHERE command_id=$1`, writerPrepared.CommandID, originalPreparedSnapshot); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=$1 WHERE task_id=$2 AND generation=$3`, originalBinding, writer.TaskID, writer.Generation); err != nil {
		t.Fatal(err)
	}
	ordinaryList := httpCall("GET", "/plans?projectId="+project.ID+"&branchId="+project.BranchID, nil)
	if ordinaryList.Code != http.StatusOK || json.Unmarshal(ordinaryList.Body.Bytes(), &restrictedList) != nil || len(restrictedList.Plans) != 1 || restrictedList.RestrictedProfessionalPlans != 0 {
		t.Fatal("ordinary workflow disappeared from generic list", ordinaryList.Code, ordinaryList.Body.String())
	}
	original := run(writer, "episode_writer", []string{"professional-source"}, writerPayload)
	plan, err := a.Repo.Production(ctx, writer.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	reviewRequest := requestFor(professionalReviewerTask, 2)
	reviewRequest.PlanID, reviewRequest.ExpectedPlanRevision, reviewRequest.CandidateArtifactID = plan.ID, plan.Revision, original.ID
	_, reviewer := admit(reviewRequest)
	handoff(writer, reviewer, original, "candidate_for_review")
	reviewPayload := professionalPayloadFixtures(t)["script_reviewer"]
	reviewPayload["candidateReview"] = map[string]any{"schemaVersion": 1, "reviewerTaskType": professionalReviewerTask, "subjectTaskType": professionalWriterTask, "reviewedRefId": "candidate-source", "resolutions": []any{}}
	reviewPayload["limitations"] = []any{}
	paths := []string{"/sceneBeats/0/turn", "/dialogueNotes/0/suggestedLine"}
	issues := []any{}
	for i, path := range paths {
		issues = append(issues, map[string]any{"findingId": []string{"turn-issue", "dialogue-issue"}[i], "code": professionalFindingCode, "path": path, "recheckRule": "实际读取返工后同一字段，并核对与来源一致。", "sourceRefId": "candidate-source", "location": path, "severity": "warning", "issue": "交接动机需要更明确的可见线索", "suggestedRevision": "只调整定位字段，保留其他创作方案"})
	}
	reviewPayload["findings"] = issues
	run(reviewer, "script_reviewer", []string{"professional-source", "candidate-source"}, reviewPayload)
	rows, err := store.Pool.Query(ctx, `SELECT id,finding FROM drama_agent_findings WHERE task_id=$1 ORDER BY local_id`, reviewer.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	ids, findingPaths := []string{}, map[string]string{}
	for rows.Next() {
		var id string
		var raw []byte
		if err = rows.Scan(&id, &raw); err != nil {
			t.Fatal(err)
		}
		var finding dramaStoredFinding
		_ = json.Unmarshal(raw, &finding)
		if finding.OwnerTaskType != professionalWriterTask || len(finding.AnchorIDs) != 1 {
			t.Fatal("wrong professional finding route", finding)
		}
		ids = append(ids, id)
		findingPaths[id] = finding.AnchorIDs[0]
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if len(ids) != 2 {
		t.Fatal("independent findings not persisted", ids)
	}
	plan, err = a.Repo.Production(ctx, writer.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	writerTask, err := a.Repo.ProductionTask(ctx, writer.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	reworkCommand := DramaReworkCommand{CommandID: uuid.NewString(), TargetTaskID: writer.TaskID, Generation: writer.Generation, ExpectedPlanRevision: plan.Revision, ExpectedTaskRevision: writerTask.Revision, InputDigest: writer.InputDigest, FindingIDs: ids, Reason: "仅修改两个明确定位的专业文字字段"}
	reworkHTTP := httpCall("POST", "/drama-agents/v1/plans/"+writer.PlanID+"/reworks/prepare", reworkCommand)
	if reworkHTTP.Code != http.StatusOK {
		t.Fatal("ordinary rework HTTP", reworkHTTP.Code, reworkHTTP.Body.String())
	}
	var rework DramaReworkReceipt
	if err = json.Unmarshal(reworkHTTP.Body.Bytes(), &rework); err != nil || rework.TargetTaskType != professionalWriterTask {
		t.Fatal("professional rework fell back to legacy episode.revise", rework, err)
	}
	reworkReplay, err := a.Repo.PrepareDramaRework(ctx, scope, reworkCommand)
	if err != nil || !dramaJSONEqual(marshal(reworkReplay), marshal(rework)) {
		t.Fatal("rework replay changed original receipt", err)
	}
	reworkRequest := requestFor(professionalWriterTask, 2)
	reworkRequest.PlanID, reworkRequest.ExpectedPlanRevision, reworkRequest.ReplaceTaskID, reworkRequest.ExpectedTaskRevision, reworkRequest.ReworkReceiptID, reworkRequest.CandidateArtifactID = plan.ID, plan.Revision, writer.TaskID, writerTask.Revision, rework.ID, original.ID
	prepared, revised := admit(reworkRequest)
	if revised.TaskID != writer.TaskID || revised.Generation != 2 {
		t.Fatal("professional rework replaced original task identity", revised)
	}
	for _, resource := range prepared.Resources {
		if resource.ID == original.ID && resource.Kind != "professional_previous" {
			t.Fatal("own previous candidate became dependency", resource)
		}
	}
	currentWriter, err := a.Repo.ProductionTask(ctx, writer.TaskID)
	if err != nil || len(currentWriter.Spec.DependsOn) != 0 {
		t.Fatal("self dependency introduced", currentWriter.Spec.DependsOn, err)
	}
	revisedPayload := professionalPayloadFixtures(t)["episode_writer"]
	revisedPayload["limitations"] = []any{}
	revisedPayload["sceneBeats"].([]any)[0].(map[string]any)["turn"] = "周看到钥匙上与门锁相同的刻痕，停手追问来源"
	revisedPayload["dialogueNotes"].([]any)[0].(map[string]any)["suggestedLine"] = "这道刻痕和门锁一样，告诉我是谁交给你的。"
	if !dramaJSONEqual(marshal(writerPayload["episodeObjective"]), marshal(revisedPayload["episodeObjective"])) {
		t.Fatal("unaffected field changed")
	}
	revisedArtifact := run(revised, "episode_writer", []string{"professional-source", "professional-previous"}, revisedPayload)
	// Historical bindings are also part of a private plan's visibility. An old
	// non-pair profession cannot be hidden by the current writer's ordinary bit.
	var mixed DramaTaskBinding
	if err = json.Unmarshal(originalBinding, &mixed); err != nil {
		t.Fatal(err)
	}
	mixed.TaskType, mixed.RoleID = "professional.producer", "producer"
	if _, err = store.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=$1,task_type=$4,role_id=$5 WHERE task_id=$2 AND generation=$3`, marshal(mixed), writer.TaskID, writer.Generation, mixed.TaskType, mixed.RoleID); err != nil {
		t.Fatal(err)
	}
	mixedPlan := httpCall("GET", "/drama-agents/v1/plans/"+writer.PlanID, nil)
	if mixedPlan.Code != http.StatusForbidden || !strings.Contains(mixedPlan.Body.String(), "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED") {
		t.Fatal("mixed professional plan bypassed historical developer restriction", mixedPlan.Code, mixedPlan.Body.String())
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=$1,task_type=$4,role_id=$5 WHERE task_id=$2 AND generation=$3`, originalBinding, writer.TaskID, writer.Generation, professionalWriterTask, "episode_writer"); err != nil {
		t.Fatal(err)
	}
	plan, err = a.Repo.Production(ctx, writer.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	recheckRequest := requestFor(professionalReviewerTask, 2)
	recheckRequest.PlanID, recheckRequest.ExpectedPlanRevision, recheckRequest.CandidateArtifactID, recheckRequest.RecheckFindingIDs = plan.ID, plan.Revision, revisedArtifact.ID, ids
	bad := recheckRequest
	bad.CommandID = uuid.NewString()
	bad.RecheckFindingIDs = ids[:1]
	if _, err = a.Repo.PrepareDrama(ctx, scope, bad, configuration); err == nil {
		t.Fatal("partial original finding set accepted")
	}
	bad = recheckRequest
	bad.CommandID = uuid.NewString()
	bad.CandidateArtifactID = original.ID
	if _, err = a.Repo.PrepareDrama(ctx, scope, bad, configuration); err == nil {
		t.Fatal("stale original generation accepted as current review")
	}
	bad = recheckRequest
	bad.CommandID = uuid.NewString()
	foreign := scope
	foreign.ActorID = uuid.NewString()
	if _, err = a.Repo.PrepareDrama(ctx, foreign, bad, configuration); err == nil {
		t.Fatal("different actor consumed private review")
	}
	_, rechecker := admit(recheckRequest)
	handoff(revised, rechecker, revisedArtifact, "candidate_for_review")
	recheckPayload := professionalPayloadFixtures(t)["script_reviewer"]
	recheckPayload["limitations"], recheckPayload["findings"] = []any{}, []any{}
	resolutions := []any{}
	for _, id := range ids {
		resolutions = append(resolutions, map[string]any{"findingId": id, "path": findingPaths[id], "outcome": "supported", "evidence": "实际读取当前专业分集候选，该定位字段已补清可见线索与对白。"})
	}
	recheckPayload["candidateReview"] = map[string]any{"schemaVersion": 1, "reviewerTaskType": professionalReviewerTask, "subjectTaskType": professionalWriterTask, "reviewedRefId": "candidate-source", "resolutions": resolutions}
	professionalReview := run(rechecker, "script_reviewer", []string{"professional-source", "candidate-source"}, recheckPayload)
	if dir := os.Getenv("ORAFO_WRITING_PLAN_EVIDENCE_DIR"); dir != "" && !numericSourceOnly {
		actualPlan, err := a.Repo.Production(ctx, writer.PlanID)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.MarshalIndent(actualPlan, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "professional-plan-real.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	var closed, findings, attempts int
	var actualSource string
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM drama_agent_finding_reviews),(SELECT count(*) FROM drama_agent_findings),(SELECT count(*) FROM runtime_attempts),(SELECT content FROM creative_entities WHERE id=$1)`, target).Scan(&closed, &findings, &attempts, &actualSource); err != nil {
		t.Fatal(err)
	}
	if closed != 2 || findings != 2 || calls.Load() != 15 || attempts != 15 || actualSource != source {
		t.Fatal("professional loop changed canonical/adoption or duplicated attempts", closed, findings, calls.Load(), attempts, actualSource)
	}
	var originalRaw []byte
	if err = store.Pool.QueryRow(ctx, `SELECT report FROM production_artifacts WHERE id=$1`, original.ID).Scan(&originalRaw); err != nil || !dramaJSONEqual(originalRaw, marshal(original.Report)) {
		t.Fatal("original candidate overwritten", err)
	}
	if numericSourceOnly {
		check := func() (data.DramaWritingPlanPin, error) {
			t.Helper()
			tx, err := store.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			pin, _, _, err := data.LoadDramaWritingPlanTx(ctx, tx, principal, project.ID, project.BranchID, writer.PlanID, target, revisedArtifact.ID, professionalReview.ID)
			return pin, err
		}
		pin, err := check()
		if err != nil || pin.SourceDigest == "" {
			t.Fatal("exact registered large-number source failed positive proof", pin, err)
		}
		var registeredProperties json.RawMessage
		if err = store.Pool.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, target).Scan(&registeredProperties); err != nil {
			t.Fatal(err)
		}
		for name, changed := range map[string]string{"large": `{"large":9007199254740995,"fraction":0.1234567890123456789}`, "fraction": `{"large":9007199254740993,"fraction":0.1234567890123456790}`} {
			t.Run(name, func(t *testing.T) {
				if _, err = store.Pool.Exec(ctx, `UPDATE creative_entities SET properties=$2 WHERE id=$1`, target, changed); err != nil {
					t.Fatal(err)
				}
				if _, err = check(); err == nil {
					t.Fatal("changed exact registered numeric source passed the common bridge/final proof")
				}
				if _, err = store.Pool.Exec(ctx, `UPDATE creative_entities SET properties=$2 WHERE id=$1`, target, registeredProperties); err != nil {
					t.Fatal(err)
				}
				current, err := check()
				if err != nil || !dramaJSONEqual(marshal(current), marshal(pin)) {
					t.Fatal("restored numeric source changed original proof identity", current, pin, err)
				}
			})
		}
		t.Log("15 actual loopback professional attempts; common bridge/final proof preserves exact PG large integers and decimals; changed values rejected without new provider work")
		return
	}
	// Only a separately prepared/admitted native task may implement the audited plan.
	plan, err = a.Repo.Production(ctx, writer.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	bridgeRequest := requestFor("episode.revise", 3)
	bridgeRequest.PlanID, bridgeRequest.ExpectedPlanRevision = plan.ID, plan.Revision
	bridgeRequest.WritingPlanContext = &DramaWritingPlanContext{SchemaVersion: 1, ArtifactID: revisedArtifact.ID, ReviewArtifactID: professionalReview.ID}
	otherTarget := create("另一正文作为固定反例来源，不参与本次方案")
	counts := func() string {
		t.Helper()
		var out string
		if err := store.Pool.QueryRow(ctx, `SELECT json_build_array((SELECT count(*) FROM drama_agent_prepares),(SELECT count(*) FROM drama_agent_commands),(SELECT count(*) FROM runtime_runs))::text`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	beforeInvalid := counts()
	// Fault injection adds a separately persisted finding tied to the current
	// generation's reviewer. A previously clean report cannot hide this row.
	lateFinding := uuid.NewString()
	if _, err = store.Pool.Exec(ctx, `INSERT INTO drama_agent_findings(id,task_id,generation,artifact_id,local_id,finding,finding_digest) SELECT $1,$2,$3,$4,'late-new-finding',finding,finding_digest FROM drama_agent_findings WHERE id=$5`, lateFinding, rechecker.TaskID, rechecker.Generation, professionalReview.ID, ids[0]); err != nil {
		t.Fatal(err)
	}
	unclosedRequest := bridgeRequest
	unclosedRequest.CommandID = uuid.NewString()
	unclosed := httpCall("POST", "/drama-agents/v1/plans/prepare", dramaPrepareHTTP{ProjectID: project.ID, BranchID: project.BranchID, DramaPrepareRequest: unclosedRequest})
	if unclosed.Code == http.StatusOK || counts() != beforeInvalid {
		t.Fatal("old clean report ignored a new original finding", unclosed.Code, unclosed.Body.String())
	}
	if _, err = store.Pool.Exec(ctx, `DELETE FROM drama_agent_findings WHERE id=$1`, lateFinding); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*DramaPrepareRequest){
		"old-generation":        func(in *DramaPrepareRequest) { in.WritingPlanContext.ArtifactID = original.ID },
		"wrong-review":          func(in *DramaPrepareRequest) { in.WritingPlanContext.ReviewArtifactID = original.ID },
		"native-audit-selector": func(in *DramaPrepareRequest) { in.TaskType = "script.audit" },
		"wrong-target":          func(in *DramaPrepareRequest) { in.TargetObjectID = otherTarget },
	} {
		t.Run(name, func(t *testing.T) {
			invalid := bridgeRequest
			pin := *bridgeRequest.WritingPlanContext
			invalid.WritingPlanContext = &pin
			invalid.CommandID = uuid.NewString()
			mutate(&invalid)
			w := httpCall("POST", "/drama-agents/v1/plans/prepare", dramaPrepareHTTP{ProjectID: project.ID, BranchID: project.BranchID, DramaPrepareRequest: invalid})
			if w.Code == http.StatusOK {
				t.Fatal("invalid bridge accepted", name, w.Body.String())
			}
			if counts() != beforeInvalid {
				t.Fatal("invalid bridge wrote a prepare, command or Run", name)
			}
		})
	}
	nativePrepared, nativeWriter := admit(bridgeRequest)
	if nativePrepared.WritingPlan == nil || nativeWriter.TaskID == revised.TaskID {
		t.Fatal("bridge reused professional task or lost server pin")
	}
	// Missing accepted handoffs cannot dispatch the native provider.
	beforeCalls := calls.Load()
	denied, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: nativeWriter.PlanID})
	if err != nil || len(denied.Dispatch) != 0 || calls.Load() != beforeCalls {
		t.Fatal("unaccepted writing-plan context dispatched", denied, err)
	}
	handoff(revised, nativeWriter, revisedArtifact, "reviewed_writing_plan_v1")
	handoff(rechecker, nativeWriter, professionalReview, "reviewed_writing_plan_v1")
	if _, err = store.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=$1 WHERE task_id=$2 AND generation=$3`, marshal(historical), writer.TaskID, writer.Generation); err != nil {
		t.Fatal(err)
	}
	nativeRun, err := a.Repo.Get(ctx, nativeWriter.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.guardProfessionalProvider(ctx, nativeRun); err == nil || calls.Load() != beforeCalls {
		t.Fatal("native last-provider gate borrowed a plan with restricted historical professional context", err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=$1 WHERE task_id=$2 AND generation=$3`, originalBinding, writer.TaskID, writer.Generation); err != nil {
		t.Fatal(err)
	}
	nativeCandidate := run(nativeWriter, "episode.revise", []string{"script-source", "writing-plan", "writing-plan-review"}, nil)
	plan, err = a.Repo.Production(ctx, writer.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	nativeReviewRequest := requestFor("script.recheck", 2)
	nativeReviewRequest.PlanID, nativeReviewRequest.ExpectedPlanRevision, nativeReviewRequest.CandidateArtifactID = plan.ID, plan.Revision, nativeCandidate.ID
	_, nativeReviewer := admit(nativeReviewRequest)
	handoff(nativeWriter, nativeReviewer, nativeCandidate, "candidate_for_review")
	nativeReview := run(nativeReviewer, "script.recheck", []string{"script-source", "candidate-script"}, nil)
	if err = store.Pool.QueryRow(ctx, `SELECT document FROM script_documents WHERE id=$1`, document).Scan(&originalRaw); err != nil || !dramaJSONEqual(originalRaw, originalDocument) {
		t.Fatal("proposal/review mutated original canonical document", err)
	}
	var canonical domain.ScriptDocument
	if err = json.Unmarshal(originalDocument, &canonical); err != nil {
		t.Fatal(err)
	}
	adoptPath := "/drama-agents/v1/plans/" + plan.ID + "/candidates/" + nativeCandidate.ID
	candidateHTTP := httpCall("GET", adoptPath, nil)
	var candidateRead struct {
		Candidate struct {
			BaseDocumentDigest string `json:"baseDocumentDigest"`
		} `json:"candidate"`
	}
	if candidateHTTP.Code != http.StatusOK || json.Unmarshal(candidateHTTP.Body.Bytes(), &candidateRead) != nil || !domain.ValidSHA256(candidateRead.Candidate.BaseDocumentDigest) {
		t.Fatal("original candidate HTTP did not provide its exact canonical baseline", candidateHTTP.Code, candidateHTTP.Body.String())
	}
	assertReviewEligibility := func(want bool) {
		t.Helper()
		effects := func() [7]int64 {
			var result [7]int64
			if err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM commands),(SELECT count(*) FROM drama_script_adoptions),(SELECT count(*) FROM commands WHERE type='script.save'),(SELECT count(*) FROM production_task_runs),(SELECT count(*) FROM runtime_attempts),(SELECT COALESCE(sum(revision),0) FROM script_documents),(SELECT COALESCE(sum(revision),0) FROM creative_entities)`).Scan(&result[0], &result[1], &result[2], &result[3], &result[4], &result[5], &result[6]); err != nil {
				t.Fatal(err)
			}
			return result
		}
		before := effects()
		response := httpCall("GET", adoptPath, nil)
		if after := effects(); before != after {
			t.Fatal("candidate GET created a command, reservation, run, attempt or canonical revision", before, after)
		}
		var result struct {
			Reviews []struct {
				ArtifactID string `json:"artifactId"`
				Eligible   bool   `json:"eligible"`
			} `json:"reviews"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil {
			t.Fatal("candidate eligibility GET failed", response.Code, response.Body.String())
		}
		for _, review := range result.Reviews {
			if review.ArtifactID == nativeReview.ID {
				if review.Eligible != want {
					t.Fatalf("actual candidate GET eligibility=%t, want %t; %s", review.Eligible, want, response.Body.String())
				}
				return
			}
		}
		t.Fatal("candidate GET omitted the actual independent native review")
	}
	assertReviewEligibility(true)
	assertDramaCandidateReviewAuthorityPG(t, a, nativeWriter.PlanID, nativeCandidate.ID, nativeReview.ID)
	readOnly, err := store.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatal(err)
	}
	verifyErr := data.VerifyDramaCandidateReviewTx(ctx, readOnly, principal, project.ID, scope.BranchID, plan.ID, nativeCandidate.ID, nativeReview.ID)
	var readOnlyError *pgconn.PgError
	if !errors.As(verifyErr, &readOnlyError) || readOnlyError.Code != "25006" {
		_ = readOnly.Rollback(ctx)
		t.Fatal("non-mutating eligibility proof must retain adoption row locks and require a read-write transaction", verifyErr)
	}
	if err = readOnly.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	adopt := data.DramaScriptAdoptionRequest{CommandID: uuid.NewString(), ReviewArtifactID: nativeReview.ID, ExpectedEntityRevision: entityRevision, ExpectedDocumentRevision: documentRevision, ExpectedDocumentDigest: candidateRead.Candidate.BaseDocumentDigest}
	// Explicit isolated fault injection: a stored proposal alone is not proof
	// that the independent reviewer actually read the complete candidate.
	changed, err := store.Pool.Exec(ctx, `UPDATE drama_agent_tool_calls SET status='failed',error=jsonb_build_object('code','FIXTURE_READ_UNAVAILABLE') WHERE task_id=$1 AND generation=$2 AND call_id='review-read-candidate-script' AND status='succeeded'`, nativeReviewer.TaskID, nativeReviewer.Generation)
	if err != nil || changed.RowsAffected() != 1 {
		t.Fatal("candidate-read fixture receipt missing", err)
	}
	assertReviewEligibility(false)
	if _, err = store.Pool.Exec(ctx, `UPDATE drama_agent_tool_calls SET status='succeeded',error=NULL WHERE task_id=$1 AND generation=$2 AND call_id='review-read-candidate-script'`, nativeReviewer.TaskID, nativeReviewer.Generation); err != nil {
		t.Fatal(err)
	}
	var nativeReviewReport json.RawMessage
	if err = store.Pool.QueryRow(ctx, `SELECT report FROM production_artifacts WHERE id=$1`, nativeReview.ID).Scan(&nativeReviewReport); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE production_artifacts SET report=jsonb_set(report,'{payload,criteria}','[]'::jsonb) WHERE id=$1`, nativeReview.ID); err != nil {
		t.Fatal(err)
	}
	assertReviewEligibility(false)
	if _, err = store.Pool.Exec(ctx, `UPDATE production_artifacts SET report=$2 WHERE id=$1`, nativeReview.ID, nativeReviewReport); err != nil {
		t.Fatal(err)
	}
	assertReviewEligibility(true)
	lateNativeID := uuid.NewString()
	lateNative := dramaStoredFinding{FindingID: "late-native-filmability", Code: "EPISODE_UNFILMABLE_ACTION", Classification: "semantic", Severity: "required", AnchorIDs: []string{block}, EvidenceIDs: []string{"review-read-candidate-script"}, ExpectedChange: "必须复核新发现的原生问题", OwnerTaskType: "episode.revise", RecheckRule: "沿原任务返工后再核同一动作"}
	if _, err = store.Pool.Exec(ctx, `INSERT INTO drama_agent_findings(id,task_id,generation,artifact_id,local_id,finding,finding_digest) VALUES($1,$2,$3,$4,$5,$6,$7)`, lateNativeID, nativeReviewer.TaskID, nativeReviewer.Generation, nativeReview.ID, lateNative.FindingID, marshal(lateNative), dramaStoreDigest(lateNative)); err != nil {
		t.Fatal(err)
	}
	assertReviewEligibility(false)
	withLateNative := httpCall("POST", adoptPath+"/adopt", adopt)
	if withLateNative.Code != http.StatusConflict || !strings.Contains(withLateNative.Body.String(), "DRAMA_RECHECK_REQUIRED") {
		t.Fatal("native first-pass exception ignored a later persisted native finding", withLateNative.Code, withLateNative.Body.String())
	}
	if _, err = store.Pool.Exec(ctx, `DELETE FROM drama_agent_findings WHERE id=$1`, lateNativeID); err != nil {
		t.Fatal(err)
	}
	// The zero-finding first-pass exception belongs only to the new, fully
	// proven bridge. Removing that authority must preserve the older denial.
	savedNativeBindings := map[string]json.RawMessage{}
	for _, admission := range []DramaAdmissionReceipt{nativeWriter, nativeReviewer} {
		var raw json.RawMessage
		if err = store.Pool.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, admission.TaskID, admission.Generation).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		savedNativeBindings[admission.TaskID] = raw
		var binding DramaTaskBinding
		if err = json.Unmarshal(raw, &binding); err != nil {
			t.Fatal(err)
		}
		binding.WritingPlan = nil
		kept := []DramaFrozenResource{}
		for _, r := range binding.Resources {
			if !writingPlanResource(r) {
				kept = append(kept, r)
			}
		}
		binding.Resources = kept
		if _, err = store.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=$3 WHERE task_id=$1 AND generation=$2`, admission.TaskID, admission.Generation, marshal(binding)); err != nil {
			t.Fatal(err)
		}
	}
	assertReviewEligibility(false)
	withoutBridge := httpCall("POST", adoptPath+"/adopt", adopt)
	if withoutBridge.Code != http.StatusConflict || !strings.Contains(withoutBridge.Body.String(), "DRAMA_RECHECK_REQUIRED") {
		t.Fatal("first-pass bridge exception expanded to an unbridged native task", withoutBridge.Code, withoutBridge.Body.String())
	}
	for _, admission := range []DramaAdmissionReceipt{nativeWriter, nativeReviewer} {
		if _, err = store.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=$3 WHERE task_id=$1 AND generation=$2`, admission.TaskID, admission.Generation, savedNativeBindings[admission.TaskID]); err != nil {
			t.Fatal(err)
		}
	}
	var bridgeRead json.RawMessage
	if err = store.Pool.QueryRow(ctx, `SELECT result FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND call_id='review-read-writing-plan-review'`, nativeWriter.TaskID, nativeWriter.Generation).Scan(&bridgeRead); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE drama_agent_tool_calls SET result=jsonb_set(result,'{coverage,complete}','false'::jsonb) WHERE task_id=$1 AND generation=$2 AND call_id='review-read-writing-plan-review'`, nativeWriter.TaskID, nativeWriter.Generation); err != nil {
		t.Fatal(err)
	}
	assertReviewEligibility(false)
	withoutRead := httpCall("POST", adoptPath+"/adopt", adopt)
	if withoutRead.Code != http.StatusConflict || !strings.Contains(withoutRead.Body.String(), "DRAMA_WRITING_PLAN_READ_REQUIRED") {
		t.Fatal("adopter ignored missing current native advisory read proof", withoutRead.Code, withoutRead.Body.String())
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE drama_agent_tool_calls SET result=$3 WHERE task_id=$1 AND generation=$2 AND call_id='review-read-writing-plan-review'`, nativeWriter.TaskID, nativeWriter.Generation, bridgeRead); err != nil {
		t.Fatal(err)
	}
	assertReviewEligibility(true)
	// Simulate the storage-visible revision of a concurrent edit. Failed CAS
	// must leave no adoption reservation; this isolated fault is then restored.
	if _, err = store.Pool.Exec(ctx, `UPDATE script_documents SET revision=revision+1 WHERE id=$1`, document); err != nil {
		t.Fatal(err)
	}
	staleDocument := httpCall("POST", adoptPath+"/adopt", adopt)
	if staleDocument.Code != http.StatusConflict || !strings.Contains(staleDocument.Body.String(), "REVISION_CONFLICT") {
		t.Fatal("concurrent document revision bypassed canonical CAS", staleDocument.Code, staleDocument.Body.String())
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE script_documents SET revision=$2 WHERE id=$1`, document, documentRevision); err != nil {
		t.Fatal(err)
	}
	adoptResponse := httpCall("POST", adoptPath+"/adopt", adopt)
	if adoptResponse.Code != http.StatusOK {
		t.Fatal("native reviewed HTTP CAS adoption", adoptResponse.Code, adoptResponse.Body.String())
	}
	replay, err := store.AdoptDramaCandidate(ctx, principal, project.ID, plan.ID, nativeCandidate.ID, adopt)
	if err != nil || !replay.Replayed {
		t.Fatal("adoption duplicate did not recover original command", replay, err)
	}
	recovered, err := store.ReadDramaCandidateAdoption(ctx, principal, project.ID, plan.ID, nativeCandidate.ID, adopt.CommandID)
	if err != nil || !recovered.Replayed {
		t.Fatal("lost ACK did not GET original adoption", recovered, err)
	}
	lostACK := httpCall("GET", adoptPath+"/adoptions/"+adopt.CommandID, nil)
	if lostACK.Code != http.StatusOK {
		t.Fatal("lost ACK HTTP recovery failed", lostACK.Code, lostACK.Body.String())
	}
	var finalDocument json.RawMessage
	var finalRevision int64
	if err = store.Pool.QueryRow(ctx, `SELECT document,revision FROM script_documents WHERE id=$1`, document).Scan(&finalDocument, &finalRevision); err != nil {
		t.Fatal(err)
	}
	var final domain.ScriptDocument
	if err = json.Unmarshal(finalDocument, &final); err != nil || finalRevision != documentRevision+1 || len(final.Blocks) != len(canonical.Blocks) || len(final.Scenes) != 1 || final.Scenes[0].Number != "01A" {
		t.Fatal("canonical shape/scene metadata changed", final, finalRevision, err)
	}
	for i, b := range final.Blocks {
		if b.ID != block && !domain.ScriptBlockEqual(b, canonical.Blocks[i]) {
			t.Fatal("untouched full canonical block changed", b, canonical.Blocks[i])
		}
		if b.ID == block && (b.Text != "周把钥匙对准门锁，指尖停在相同的刻痕上，抬眼追问来人。" || b.ContentRevision != 2) {
			t.Fatal("actual patch not adopted", b)
		}
	}
	var saves int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1 AND type='script.save'`, adopt.CommandID).Scan(&saves); err != nil || saves != 1 {
		t.Fatal("adoption did not keep one command receipt", saves, err)
	}
	if calls.Load() != 24 {
		t.Fatal("unexpected loopback calls after original replay", calls.Load())
	}
	var taskCount, generationCount, runCount, attemptCount, artifactCount, adoptionCount int
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM production_tasks),(SELECT count(*) FROM production_task_runs),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM production_artifacts),(SELECT count(*) FROM drama_script_adoptions WHERE result IS NOT NULL)`).Scan(&taskCount, &generationCount, &runCount, &attemptCount, &artifactCount, &adoptionCount); err != nil {
		t.Fatal(err)
	}
	if taskCount != 5 || generationCount != 6 || runCount != 7 || attemptCount != 24 || artifactCount != 6 || adoptionCount != 1 || dispatches != 6 {
		t.Fatal("unexpected durable execution/adoption counts", taskCount, generationCount, runCount, attemptCount, artifactCount, adoptionCount, dispatches)
	}
	t.Logf("ordinary HTTP professional writer → independent findings → original generation2 local rework → complete closure → two explicit advisory handoffs → native real patch → independent native recheck → one CAS save and original-ID replay; tasks=%d generations=%d runtimeRuns=%d(parent1) dispatches=%d attempts=%d artifacts=%d adopted=%d; empty/raw block and scene metadata preserved", taskCount, generationCount, runCount, dispatches, attemptCount, artifactCount, adoptionCount)
}
