package harness

import (
	"context"
	"net/http"
	"net/http/httptest"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDramaSpecialtyPGMissingSourceExactSelectionCASAndDeveloperRevokeNeverDispatch(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(p)
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); http.Error(w, "must not dispatch", 500) }))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "specialty-boundary-loopback-only", APIKey: "loopback-only", AllowHTTP: true}, Client: provider.Client()}
	_, config, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition("continuity", "Configured generic text remains outside specialty prompt"), 0, 0)
	profile, err := creativeteam.SpecialtyRuntimeProfile("continuity/canon_epistemic")
	if err != nil {
		t.Fatal(err)
	}
	target, revision, canon := specialtyPGCanon(t, a, s, p, project)
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	selected := DramaSpecialtySelection{ProfileRef: profile.Ref, Canon: canon}
	newInput := func() DramaPrepareRequest {
		in := dramaE2EPrepare(target, "canon.knowledge.audit")
		in.ExpectedObjectRevision = revision
		copy := selected
		in.SpecialtySelection = &copy
		return in
	}
	plain := create("Raw prose is not a canonical story-state source")
	in := newInput()
	in.TargetObjectID = plain
	in.ExpectedObjectRevision = 1
	if _, err = a.Repo.PrepareDrama(ctx, scope, in, config); err == nil {
		t.Fatal("ordinary text invented a canonical source")
	}
	choices, err := a.Repo.DramaSpecialtySources(ctx, scope, plain, in.TaskType)
	if err != nil || choices.Available || !strings.Contains(strings.Join(choices.BlockingCodes, ","), "CANON_STORY_STATE_REQUIRED") {
		t.Fatal("missing source was lit as executable", choices, err)
	}
	for _, variant := range []string{"missing-selection", "wrong-profile-hash", "generic-task", "series-combination", "memory-combination", "unknown-fact", "foreign-story-point"} {
		in = newInput()
		switch variant {
		case "missing-selection":
			in.SpecialtySelection = nil
		case "wrong-profile-hash":
			in.SpecialtySelection.ProfileRef.Digest = strings.Repeat("0", 64)
		case "generic-task":
			in.TaskType = "professional.continuity"
		case "series-combination":
			in.StorySeriesSelection = &domain.StorySeriesSelection{ID: domain.ID(), Revision: 1, Digest: strings.Repeat("a", 64)}
		case "memory-combination":
			in.MemoryRetrieval = &MemoryRetrievalPinV1{ID: domain.ID(), Digest: strings.Repeat("a", 64)}
		case "unknown-fact":
			copy := *canon
			copy.FactIDs = []string{domain.ID()}
			in.SpecialtySelection.Canon = &copy
		case "foreign-story-point":
			copy := *canon
			copy.StoryPoint.BlockID = domain.ID()
			in.SpecialtySelection.Canon = &copy
		}
		if _, err = a.Repo.PrepareDrama(ctx, scope, in, config); err == nil {
			t.Fatal("invalid specialty gained a preparation", variant)
		}
	}
	prepared, err := a.Repo.PrepareDrama(ctx, scope, newInput(), config)
	if err != nil {
		t.Fatal(err)
	}
	creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition("continuity", "New explicit role definition"), 1, 1)
	if _, err = a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: domain.ID(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: 3, ApproveOutputTokensPerCall: 1024}, config); err == nil {
		t.Fatal("changed active definition silently replaced prepared specialty configuration")
	}
	fresh, err := a.Repo.PrepareDrama(ctx, scope, newInput(), config)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, fresh, config)
	a.Meter = &councilRevokingMeter{revoke: func() {
		a.DramaDeveloperAuthorize = func(context.Context, string, string, string) error {
			return invocationError("AUTH_REVOKED", "developer revoked during meter wait")
		}
	}}
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, ""); err != nil {
		t.Fatal(err)
	}
	result, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
	if err != nil || result.Outcome != "failed" || calls.Load() != 0 {
		t.Fatal("profile task name bypassed current provider developer gate", result, err, calls.Load())
	}
	attempt, err := a.Repo.Attempt(ctx, admitted.RunID+"-step-0001")
	if err != nil || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" {
		t.Fatal("original no-dispatch attempt certainty changed", attempt, err)
	}
}

func TestDramaSpecialtyPGStoppedDefinitionRecoversOriginalUnknownWithoutNewDispatch(t *testing.T) {
	a, s, p, project, _ := productionFixture(t)
	ctx := context.Background()
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(p)
	target, revision, canon := specialtyPGCanon(t, a, s, p, project)
	ref := creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition("continuity", "Only the fixed specialty prompt is used"), 0, 0)
	profile, err := creativeteam.SpecialtyRuntimeProfile("continuity/canon_epistemic")
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		connection, _, e := w.(http.Hijacker).Hijack()
		if e != nil {
			t.Error(e)
			return
		}
		connection.Close()
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "specialty-original-unknown-only", APIKey: "loopback-only", AllowHTTP: true}, Client: provider.Client()}
	_, config, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	in := dramaE2EPrepare(target, "canon.knowledge.audit")
	in.ExpectedObjectRevision = revision
	in.SpecialtySelection = &DramaSpecialtySelection{ProfileRef: profile.Ref, Canon: canon}
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, config)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, config)
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, ""); err != nil {
		t.Fatal(err)
	}
	result, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
	if err != nil || result.Outcome != "unknown_outcome" || calls.Load() != 1 {
		t.Fatal(result, err, calls.Load())
	}
	before, err := a.Repo.Attempt(ctx, admitted.RunID+"-step-0001")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ActCreativeTeamDocument(ctx, p, creativeteam.DefinitionKind, ref.ID, creativeteam.ActionInput{CommandID: domain.ID(), Action: "disable", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 1}); err != nil {
		t.Fatal(err)
	}
	a.Repo = NewRepository(s.Pool)
	a.DramaDeveloperAuthorize = nil
	result, err = a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
	if err != nil || result.Outcome != "unknown_outcome" || calls.Load() != 1 {
		t.Fatal("stopping the profile changed original unknown or redispatched", result, err, calls.Load())
	}
	after, err := a.Repo.Attempt(ctx, before.OperationID)
	if err != nil || dramaHash(before) != dramaHash(after) {
		t.Fatal("original unknown attempt changed", err)
	}
}
