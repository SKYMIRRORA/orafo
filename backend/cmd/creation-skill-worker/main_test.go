package main

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/workflows"
)

func skillRun() harness.Run {
	id, target := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1", "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa5"
	return harness.Run{ID: id, SessionID: id, Goal: "[[creation-skill:v1]]\n仅形成待审文字候选。", Modality: "text", Mode: "delegate",
		Scope:          harness.Scope{WorkspaceID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2", ActorID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa3", ProjectID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa4", BranchID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa6", ObjectIDs: []string{target}, AllowedTools: []string{"memory.search", "skill.load"}, AllowGeneration: true},
		Budget:         harness.Budget{MaxSteps: 1, MaxImages: 0, MaxAudio: 0, MaxVideos: 0, MaxOutputTokens: 8192, MaxDurationSeconds: 900},
		TargetSnapshot: &harness.TargetSnapshot{SchemaVersion: 1, EntityID: target, Revision: 1}}
}

type recordingActivities struct{ calls []string }

func (a *recordingActivities) Inspect(_ context.Context, id string) (harness.Run, error) {
	a.calls = append(a.calls, "inspect:"+id)
	return harness.Run{ID: id, State: harness.Queued}, nil
}
func (a *recordingActivities) SetState(_ context.Context, in harness.StateChange) (harness.Run, error) {
	a.calls = append(a.calls, "state:"+in.RunID)
	return harness.Run{ID: in.RunID, State: in.State}, nil
}
func (a *recordingActivities) ExecuteStep(_ context.Context, in harness.StepInput) (harness.StepResult, error) {
	a.calls = append(a.calls, "step:"+in.RunID)
	return harness.StepResult{Step: in.Step, Outcome: "completed"}, nil
}

func TestEveryActivityReloadsTheOriginalStrictRun(t *testing.T) {
	stored := skillRun()
	var reads []string
	next := &recordingActivities{}
	a := guardedActivities{load: func(_ context.Context, id string) (harness.Run, error) { reads = append(reads, id); return stored, nil }, next: next}
	ctx := context.Background()
	if _, err := a.Inspect(ctx, stored.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetState(ctx, harness.StateChange{RunID: stored.ID, State: harness.Running}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ExecuteStep(ctx, harness.StepInput{RunID: stored.ID, Step: 1}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reads, []string{stored.ID, stored.ID, stored.ID}) || len(next.calls) != 3 {
		t.Fatalf("every activity must reload before delegation: reads=%v calls=%v", reads, next.calls)
	}
	// A later stored change is not covered by an earlier successful inspection.
	stored.Budget.MaxImages = 1
	if _, err := a.ExecuteStep(ctx, harness.StepInput{RunID: stored.ID, Step: 1}); err == nil || len(next.calls) != 3 {
		t.Fatal("a changed stored protocol reached execution")
	}
}

func TestEveryActivityRejectsForeignOrMalformedRunsBeforeDelegation(t *testing.T) {
	cases := map[string]func(*harness.Run){
		"ordinary old run":  func(r *harness.Run) { r.Goal = "旧任务正文" },
		"media":             func(r *harness.Run) { r.Modality = "image" },
		"missing author":    func(r *harness.Run) { r.Scope.ActorID = "" },
		"missing branch":    func(r *harness.Run) { r.Scope.BranchID = "" },
		"different session": func(r *harness.Run) { r.SessionID = r.Scope.ProjectID },
		"extra target":      func(r *harness.Run) { r.Scope.ObjectIDs = append(r.Scope.ObjectIDs, r.Scope.ProjectID) },
		"extra step":        func(r *harness.Run) { r.Budget.MaxSteps = 2 },
		"media budget":      func(r *harness.Run) { r.Budget.MaxVideos = 1 },
		"canvas binding":    func(r *harness.Run) { r.CanvasAgent = &harness.CanvasAgentBindingV1{} },
		"custom tools":      func(r *harness.Run) { r.Scope.AllowedTools = []string{"context.resource.read"} },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			stored := skillRun()
			mutate(&stored)
			next := &recordingActivities{}
			a := guardedActivities{load: func(context.Context, string) (harness.Run, error) { return stored, nil }, next: next}
			for _, invoke := range []func() error{
				func() error { _, e := a.Inspect(context.Background(), stored.ID); return e },
				func() error {
					_, e := a.SetState(context.Background(), harness.StateChange{RunID: stored.ID, State: harness.Running})
					return e
				},
				func() error {
					_, e := a.ExecuteStep(context.Background(), harness.StepInput{RunID: stored.ID, Step: 1})
					return e
				},
			} {
				err := invoke()
				var application *temporal.ApplicationError
				if !errors.As(err, &application) || !application.NonRetryable() {
					t.Fatalf("expected bounded nonretryable rejection, got %v", err)
				}
			}
			if len(next.calls) != 0 {
				t.Fatalf("foreign run reached a state mutation/provider action: %v", next.calls)
			}
		})
	}
}

func TestForeignReceiptAndReadFailureNeverAdvanceARequestedRun(t *testing.T) {
	stored := skillRun()
	for _, load := range []func(context.Context, string) (harness.Run, error){
		func(context.Context, string) (harness.Run, error) { return stored, nil },
		func(context.Context, string) (harness.Run, error) {
			return harness.Run{}, errors.New("fixture read unavailable")
		},
	} {
		next := &recordingActivities{}
		a := guardedActivities{load: load, next: next}
		if _, err := a.Inspect(context.Background(), "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"); err == nil || len(next.calls) != 0 {
			t.Fatal("a foreign receipt or failed read advanced the requested identity")
		}
	}
}

type recordingRegistrar struct{ workflows, activities []string }

func (r *recordingRegistrar) RegisterWorkflowWithOptions(_ interface{}, options workflow.RegisterOptions) {
	r.workflows = append(r.workflows, options.Name)
}
func (r *recordingRegistrar) RegisterActivityWithOptions(_ interface{}, options activity.RegisterOptions) {
	r.activities = append(r.activities, options.Name)
}
func TestRegistersOnlyTheOriginalCreativeWorkflowAndThreeGuardedActivities(t *testing.T) {
	r := &recordingRegistrar{}
	registerCreative(r, guardedActivities{})
	if !reflect.DeepEqual(r.workflows, []string{workflows.WorkflowName}) || !reflect.DeepEqual(r.activities, []string{"RuntimeInspect", "RuntimeSetState", "RuntimeExecuteStep"}) {
		t.Fatalf("unexpected worker registration: %+v", r)
	}
	if harness.CreationSkillTaskQueue == workflows.TaskQueue || harness.CreationSkillTaskQueue == harness.SandboxTaskQueue {
		t.Fatal("creation skills must not poll an existing execution queue")
	}
}

type noProviderTransport struct{ calls int }

func (t *noProviderTransport) RoundTrip(*http.Request) (*http.Response, error) {
	t.calls++
	return nil, errors.New("provider traffic is forbidden in this unit test")
}
func TestStartupRequiresConfiguredPricedTextWithoutAProviderCall(t *testing.T) {
	transport := &noProviderTransport{}
	valid := func() *gateway.Gateway {
		return &gateway.Gateway{Text: gateway.Channel{Endpoint: "https://fixture.invalid/chat/completions", Model: "MiniMax-M3", APIKey: "fixture-not-a-secret"}, Client: &http.Client{Transport: transport}}
	}
	if err := validateGateway(valid()); err != nil {
		t.Fatal(err)
	}
	missing, unpriced, badThinking := valid(), valid(), valid()
	missing.Text.APIKey, unpriced.Text.Model, badThinking.TextThinking = "", "unpriced-fixture-model", "unsupported"
	for _, g := range []*gateway.Gateway{nil, missing, unpriced, badThinking} {
		if err := validateGateway(g); err == nil {
			t.Fatal("unavailable or unpriced configuration was accepted")
		}
	}
	if transport.calls != 0 {
		t.Fatalf("startup contacted a provider %d times", transport.calls)
	}
}

func TestSinkRefusesForeignOperationsAndMediaBeforeAnyStoreAccess(t *testing.T) {
	a := configuredActivities(&data.Store{}, nil, nil, "unused-fixture-root")
	stored := skillRun()
	for _, input := range []struct{ op, mime string }{{"another-operation", "text/markdown"}, {stored.ID + "-step-0001-output-0", "image/png"}} {
		if _, err := a.Sink(context.Background(), stored, input.op, gateway.Artifact{MIME: input.mime}); err == nil {
			t.Fatal("a foreign operation or media output reached the candidate store")
		}
	}
	stored.Goal = "ordinary old run"
	if _, err := a.Sink(context.Background(), stored, stored.ID+"-step-0001-output-0", gateway.Artifact{MIME: "text/markdown"}); err == nil {
		t.Fatal("ordinary run reached creation skill candidate sink")
	}
}
