package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/mocks"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"testing"
)

func creationSkillRunFixture() Run {
	id, target := uuid.NewString(), uuid.NewString()
	return Run{ID: id, SessionID: id, Goal: CreationSkillGoalMarker + "\n仅形成待作者审阅的文字候选。", Modality: "text", Mode: "delegate", State: Queued,
		Budget:         Budget{MaxSteps: 1, MaxOutputTokens: 8192, MaxDurationSeconds: 900},
		Scope:          Scope{WorkspaceID: uuid.NewString(), ProjectID: uuid.NewString(), BranchID: uuid.NewString(), ActorID: uuid.NewString(), ObjectIDs: []string{target}, AllowGeneration: true, AllowedTools: []string{"memory.search", "skill.load"}},
		TargetSnapshot: &TargetSnapshot{SchemaVersion: 1, EntityID: target, Revision: 1}}
}

func TestCreationSkillRuntimeBoundedQueue(t *testing.T) {
	run := creationSkillRunFixture()
	if err := ValidateCreationSkillRun(run); err != nil || !IsCreationSkillRun(run) || QueueForRun(run) != CreationSkillTaskQueue {
		t.Fatal("valid ordinary text protocol did not select its isolated queue", err)
	}
	// Server-frozen ordinary Brief/target facts and execution progress remain
	// valid; they do not opt in to another specialized execution mechanism.
	run.Brief = &domain.BriefInputSnapshot{}
	run.State, run.Step = Succeeded, 1
	run.Result = gateway.Result{Text: `{"schemaVersion":1,"skillId":"script-rewrite"}`}
	run.Scope.AllowedTools = nil
	if err := ValidateCreationSkillRun(run); err != nil {
		t.Fatal("ordinary frozen inputs or completed result incorrectly rejected", err)
	}
}

func TestCreationSkillRuntimeRejectsProtocolAndScopeChanges(t *testing.T) {
	mutations := map[string]func(*Run){
		"marker only inside source material": func(r *Run) { r.Goal = "普通旧任务\n引用素材：\n" + r.Goal },
		"leading blank line":                 func(r *Run) { r.Goal = "\n" + r.Goal },
		"leading whitespace":                 func(r *Run) { r.Goal = " " + r.Goal },
		"marker and instructions same line":  func(r *Run) { r.Goal = strings.Replace(r.Goal, "]]\n", "]] ", 1) },
		"different protocol version":         func(r *Run) { r.Goal = strings.Replace(r.Goal, ":v1", ":v2", 1) },
		"marker without content":             func(r *Run) { r.Goal = CreationSkillGoalMarker + "\n  " },
		"oversize UTF8 source":               func(r *Run) { r.Goal += strings.Repeat("文", 11000) },
		"nul source":                         func(r *Run) { r.Goal += "\x00" },
		"image modality":                     func(r *Run) { r.Modality = "image" },
		"nondelegate mode":                   func(r *Run) { r.Mode = "assist" },
		"extra step":                         func(r *Run) { r.Budget.MaxSteps++ },
		"image budget":                       func(r *Run) { r.Budget.MaxImages++ },
		"audio budget":                       func(r *Run) { r.Budget.MaxAudio++ },
		"video budget":                       func(r *Run) { r.Budget.MaxVideos++ },
		"changed token budget":               func(r *Run) { r.Budget.MaxOutputTokens-- },
		"changed duration":                   func(r *Run) { r.Budget.MaxDurationSeconds++ },
		"negative media budget":              func(r *Run) { r.Budget.MaxImages = -1 },
		"session differs":                    func(r *Run) { r.SessionID = uuid.NewString() },
		"invalid actor":                      func(r *Run) { r.Scope.ActorID = "legacy-actor" },
		"nil actor UUID":                     func(r *Run) { r.Scope.ActorID = uuid.Nil.String() },
		"noncanonical actor UUID":            func(r *Run) { r.Scope.ActorID = "urn:uuid:" + r.Scope.ActorID },
		"missing workspace":                  func(r *Run) { r.Scope.WorkspaceID = "" },
		"missing branch":                     func(r *Run) { r.Scope.BranchID = "" },
		"no target":                          func(r *Run) { r.Scope.ObjectIDs = nil },
		"extra target":                       func(r *Run) { r.Scope.ObjectIDs = append(r.Scope.ObjectIDs, uuid.NewString()) },
		"generation absent":                  func(r *Run) { r.Scope.AllowGeneration = false },
		"unexpected tool":                    func(r *Run) { r.Scope.AllowedTools = append(r.Scope.AllowedTools, "context.resource.read") },
		"duplicate tool":                     func(r *Run) { r.Scope.AllowedTools = append(r.Scope.AllowedTools, "memory.search") },
		"no frozen target":                   func(r *Run) { r.TargetSnapshot = nil },
		"foreign frozen target":              func(r *Run) { r.TargetSnapshot.EntityID = uuid.NewString() },
		"unknown target revision":            func(r *Run) { r.TargetSnapshot.Revision = 0 },
		"second runtime step":                func(r *Run) { r.Step = 2 },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			run := creationSkillRunFixture()
			mutate(&run)
			if ValidateCreationSkillRun(run) == nil || IsCreationSkillRun(run) || QueueForRun(run) != "orafo-creative" {
				t.Fatal("invalid or old run escaped onto the isolated queue")
			}
		})
	}
}

func TestCreationSkillRuntimeRejectsSpecializedBindings(t *testing.T) {
	mutations := map[string]func(*Run){
		"skill":  func(r *Run) { r.SkillRef = "story-short@fixed" },
		"method": func(r *Run) { r.Method = &MethodRunBinding{} },
		"custom prompt": func(r *Run) {
			r.Prompt.Sections = []Section{{ID: "another-input", Role: "user", Content: "另一个执行协议"}}
		},
		"published prompt":                      func(r *Run) { r.FrozenPrompt = &FrozenPrompt{} },
		"canvas agent":                          func(r *Run) { r.CanvasAgent = &CanvasAgentBindingV1{} },
		"canvas conversation":                   func(r *Run) { r.CanvasConversation = &CanvasConversationV1{} },
		"canvas generation":                     func(r *Run) { r.CanvasGeneration = &CanvasGenerationBindingV1{} },
		"node conversation":                     func(r *Run) { r.NodeConversation = &NodeConversationBinding{} },
		"personal agent":                        func(r *Run) { r.PersonalAgent = &PersonalAgentBindingV1{} },
		"council":                               func(r *Run) { r.CouncilReportID = uuid.NewString() },
		"context policy":                        func(r *Run) { r.ContextPolicy = &ContextPolicyV1{} },
		"film":                                  func(r *Run) { r.FilmSelection = &FilmSelectionV1{} },
		"text revision":                         func(r *Run) { r.TextRevisionSelection = &TextRevisionSelectionV1{} },
		"outline":                               func(r *Run) { r.StoryOutlineSelection = &StoryOutlineSelectionV1{} },
		"production domain":                     func(r *Run) { r.ProductionDomain = &ProductionDomainRunV1{} },
		"production task":                       func(r *Run) { r.ProductionTaskID = uuid.NewString() },
		"experiment":                            func(r *Run) { r.Experiment = &ExperimentSampleRef{} },
		"speech":                                func(r *Run) { r.Speech = &gateway.SpeechInput{} },
		"video":                                 func(r *Run) { r.Video = &gateway.VideoInput{} },
		"text control outside current protocol": func(r *Run) { r.Text = &gateway.TextInput{Thinking: "disabled"} },
		"image edit":                            func(r *Run) { r.ImageEdit = &ImageEditSpec{} },
		"image channel":                         func(r *Run) { r.ImageProvider = "unrelated-image-channel" },
		"protected image admission":             func(r *Run) { r.ProtectedImageAdmissionVersion = 1 },
		"reference assets":                      func(r *Run) { r.ReferenceAssetIDs = []string{uuid.NewString()} },
		"reference inputs":                      func(r *Run) { r.ReferenceInputs = []FrozenReferenceInput{{}} },
		"reference fence":                       func(r *Run) { r.ReferenceFence = &ReferenceFence{} },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			run := creationSkillRunFixture()
			mutate(&run)
			if ValidateCreationSkillRun(run) == nil || QueueForRun(run) != "orafo-creative" {
				t.Fatal("specialized binding escaped onto the creation-only worker")
			}
		})
	}
	run := creationSkillRunFixture()
	run.SandboxInspection = &SandboxBinding{}
	if IsCreationSkillRun(run) || QueueForRun(run) != SandboxTaskQueue {
		t.Fatal("existing sandbox routing changed")
	}
}

func TestPostgresCreationSkillDispatcherPreservesLegacyAndSandboxQueues(t *testing.T) {
	repo := testRepository(t) // Requires an explicitly configured isolated test DB.
	ctx := context.Background()
	valid := creationSkillRunFixture()
	legacy := creationSkillRunFixture()
	legacy.Goal = "原有任务，不应因素材里的标记改变队列。\n" + legacy.Goal
	legacy.State = WaitingExternal
	sandbox := creationSkillRunFixture()
	sandbox.SandboxInspection = &SandboxBinding{}
	media := creationSkillRunFixture()
	media.Budget.MaxImages = 1
	multipleTargets := creationSkillRunFixture()
	multipleTargets.Scope.ObjectIDs = append(multipleTargets.Scope.ObjectIDs, uuid.NewString())
	personalNull := creationSkillRunFixture()
	legacyDecode := creationSkillRunFixture()
	legacyDecode.Goal = "原有文字任务，保留既有调度行为。"
	runs := []Run{valid, legacy, sandbox, media, multipleTargets, personalNull, legacyDecode}
	for _, run := range runs {
		raw := marshal(run)
		if run.ID == personalNull.ID || run.ID == legacyDecode.ID {
			var fields map[string]any
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatal(err)
			}
			if run.ID == personalNull.ID {
				fields["personalAgent"] = nil // Existing dispatcher uses key presence.
			} else {
				fields["budget"] = "legacy scalar payload"
			}
			raw = marshal(fields)
		}
		if _, err := repo.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$5,$6,$7)`, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.ActorID, run.SessionID, run.State, raw); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Pool.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind) VALUES($1,'start')`, run.ID); err != nil {
			t.Fatal(err)
		}
	}
	queues := map[string]string{}
	personalFlags := map[string]bool{}
	tc := &mocks.Client{}
	tc.On("ExecuteWorkflow", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil, nil).Run(func(args mock.Arguments) {
		options := args.Get(1).(client.StartWorkflowOptions)
		queues[options.ID] = options.TaskQueue
		personalFlags[options.ID] = args.Get(3).(map[string]any)["personal"].(bool)
	})
	svc := NewService(repo.Pool, tc, nil)
	for range runs {
		if err := svc.DispatchOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for id, queue := range map[string]string{valid.ID: CreationSkillTaskQueue, legacy.ID: "orafo-creative", sandbox.ID: SandboxTaskQueue, media.ID: "orafo-creative", multipleTargets.ID: "orafo-creative", personalNull.ID: "orafo-creative", legacyDecode.ID: "orafo-creative"} {
		if queues["orafo-run-"+id] != queue {
			t.Fatal("actual outbox dispatcher selected the wrong queue", id, queues)
		}
	}
	if !personalFlags["orafo-run-"+personalNull.ID] {
		t.Fatal("old personal-key presence no longer reached its original workflow input")
	}
	got, err := repo.Get(ctx, legacy.ID)
	if err != nil || got.State != legacy.State || got.Goal != legacy.Goal {
		t.Fatal("routing rewrote the original waiting task", err)
	}
	assertOutboxDrained(t, repo, ctx)
}

func TestPostgresCreationSkillInputFreezeAndReplay(t *testing.T) {
	repo := testRepository(t)
	ctx := context.Background()
	run := creationSkillRunFixture()
	if _, err := repo.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$5,$6,$7)`, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.ActorID, run.SessionID, run.State, marshal(run)); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"steer", "material"} {
		in := Input{RunID: run.ID, MessageID: uuid.NewString(), Kind: kind, Text: CreationSkillGoalMarker + "\n试图替换原材料。", ExpectedPlanRevision: 1}
		_, err := repo.AcceptInput(ctx, in)
		var failure *RuntimeError
		if !errors.As(err, &failure) || failure.Code != "CREATION_SKILL_INPUT_IMMUTABLE" {
			t.Fatal("new input changed an accepted creation goal", kind, err)
		}
		// An older process may already have accepted this input. Both its
		// idempotent redelivery and durable replay must now fail closed.
		if _, err = repo.Pool.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision) VALUES($1,$2,$3,$4,1)`, in.MessageID, in.RunID, in.Kind, in.Text); err != nil {
			t.Fatal(err)
		}
		if _, err = repo.AcceptInput(ctx, in); !errors.As(err, &failure) || failure.Code != "CREATION_SKILL_INPUT_IMMUTABLE" {
			t.Fatal("already-queued mutation was accepted on redelivery", kind, err)
		}
		got, err := repo.ApplyInputs(ctx, run.ID)
		if err != nil || got.Goal != run.Goal || got.PlanRevision != 1 || got.Budget != run.Budget {
			t.Fatal("durable input replay changed the frozen creation request", kind, err)
		}
		receipt, err := repo.Input(ctx, in.MessageID)
		if err != nil || receipt.Receipt != "rejected" || !strings.Contains(receipt.Reason, "CREATION_SKILL_INPUT_IMMUTABLE") {
			t.Fatal("old queued mutation was not explicitly rejected", receipt.Receipt, err)
		}
	}
	// The new immutable-input rule retains the original explicit controls.
	for _, kind := range []string{"pause", "resume", "cancel"} {
		if kind == "resume" {
			if _, err := repo.Transition(ctx, run.ID, Paused, "explicit test pause"); err != nil {
				t.Fatal(err)
			}
		}
		in := Input{RunID: run.ID, MessageID: uuid.NewString(), Kind: kind, ExpectedPlanRevision: 1}
		if _, err := repo.AcceptInput(ctx, in); err != nil {
			t.Fatal("original explicit control was disabled", kind, err)
		}
		got, err := repo.ApplyInputs(ctx, run.ID)
		if err != nil || got.Goal != run.Goal || got.PlanRevision != 1 || got.Budget != run.Budget {
			t.Fatal("control changed the original creative input", kind, err)
		}
		if kind == "resume" && (got.State != Queued || got.Control != "") {
			t.Fatal("explicit resume no longer uses the original run", got.State, got.Control)
		}
		if kind == "cancel" && got.Control != "cancel" {
			t.Fatal("explicit cancel intent was lost")
		}
	}
	var attempts, starts int
	if err := repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts`).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if err := repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_outbox WHERE kind='start'`).Scan(&starts); err != nil || attempts != 0 || starts != 0 {
		t.Fatal("control or rejected input dispatched new creative work", attempts, starts, err)
	}
}
