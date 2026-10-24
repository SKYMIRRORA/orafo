package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

func creativeTeamTestDefinition(role, prompt string) creativeteam.Definition {
	p, _ := creativeteam.PersonaByID(role)
	d := p.Definition
	d.ProfessionalPrompt = prompt
	d.Limits = creativeteam.HardLimits()
	return d
}

func TestCreativeTeamRuntimePGDisableDuringMeterWaitNeverDispatches(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("她拆开信封。")
	var calls int
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; http.Error(w, "must not dispatch", 500) }))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "MiniMax-M3", APIKey: "loopback-fixture-only", AllowHTTP: true}, Client: provider.Client()}
	_, route, e := a.Gateway.MethodConfiguration("text.generate")
	if e != nil {
		t.Fatal(e)
	}
	ref := creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition("episode_writer", "固定专业版本，只使用原输入。"), 0, 0)
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	prepared, e := a.Repo.PrepareDrama(ctx, scope, dramaE2EPrepare(target, "episode.draft"), route)
	if e != nil {
		t.Fatal(e)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, route)
	meter := &councilRevokingMeter{revoke: func() {
		_, err := s.ActCreativeTeamDocument(ctx, p, creativeteam.DefinitionKind, "episode_writer", creativeteam.ActionInput{CommandID: uuid.NewString(), Action: "disable", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 1})
		if err != nil {
			t.Fatal(err)
		}
	}}
	a.Meter = meter
	if _, e = a.Repo.Transition(ctx, admitted.RunID, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
	if e != nil || result.Outcome != "failed" || calls != 0 || meter.released != 1 || meter.ended != 1 {
		t.Fatalf("result=%+v err=%v provider=%d meter=%+v", result, e, calls, meter)
	}
	attempt, e := a.Repo.Attempt(ctx, admitted.RunID+"-step-0001")
	if e != nil || attempt.Status != "failed" || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" {
		t.Fatalf("attempt=%+v err=%v", attempt, e)
	}
}

func TestCreativeTeamRuntimePGDisabledRoleRecoversOriginalUnknownWithoutNewDispatch(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("原请求保持未知，不再发送。")
	var calls int
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		connection, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		connection.Close()
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "MiniMax-M3", APIKey: "loopback-fixture-only", AllowHTTP: true}, Client: provider.Client()}
	_, route, e := a.Gateway.MethodConfiguration("text.generate")
	if e != nil {
		t.Fatal(e)
	}
	ref := creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition("episode_writer", "保持原身份与可见来源。"), 0, 0)
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	prepared, e := a.Repo.PrepareDrama(ctx, scope, dramaE2EPrepare(target, "episode.draft"), route)
	if e != nil {
		t.Fatal(e)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, route)
	if _, e = a.Repo.Transition(ctx, admitted.RunID, Running, ""); e != nil {
		t.Fatal(e)
	}
	first, e := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
	if e != nil || first.Outcome != "unknown_outcome" || calls != 1 {
		t.Fatalf("first=%+v err=%v calls=%d", first, e, calls)
	}
	before, e := a.Repo.Attempt(ctx, admitted.RunID+"-step-0001")
	if e != nil || before.Status != "unknown_outcome" {
		t.Fatal(before, e)
	}
	_, e = s.ActCreativeTeamDocument(ctx, p, creativeteam.DefinitionKind, "episode_writer", creativeteam.ActionInput{CommandID: uuid.NewString(), Action: "disable", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 1})
	if e != nil {
		t.Fatal(e)
	}
	replay, e := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
	if e != nil || replay.Outcome != "unknown_outcome" || calls != 1 {
		t.Fatal("disabled role prevented original recovery or dispatched again", replay, e, calls)
	}
	after, e := a.Repo.Attempt(ctx, before.OperationID)
	if e != nil || dramaHash(before) != dramaHash(after) {
		t.Fatal("original unknown attempt changed", e)
	}
	var attempts int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, admitted.RunID).Scan(&attempts); e != nil || attempts != 1 {
		t.Fatal(attempts, e)
	}
}
func creativeTeamTestPublish(t *testing.T, s *data.Store, p data.Principal, d creativeteam.Definition, head, activation int64) creativeteam.Ref {
	t.Helper()
	ctx := context.Background()
	saved, e := s.SaveCreativeTeamDocument(ctx, p, creativeteam.SaveInput{CommandID: uuid.NewString(), Kind: creativeteam.DefinitionKind, Key: d.PersonaID, ExpectedRevision: head, Document: marshal(d)})
	if e != nil {
		t.Fatal(e)
	}
	for _, action := range []string{"validate", "stage", "activate"} {
		out, err := s.ActCreativeTeamDocument(ctx, p, creativeteam.DefinitionKind, d.PersonaID, creativeteam.ActionInput{CommandID: uuid.NewString(), Action: action, Revision: saved.Ref.Revision, Digest: saved.Ref.Digest, ExpectedActivationRevision: activation})
		if err != nil {
			t.Fatal(action, err)
		}
		if out.Report != nil && (!out.Report.Valid || !out.Report.Executable) {
			t.Fatalf("%s: %+v", action, out)
		}
	}
	return saved.Ref
}

func TestCreativeTeamCompilerConsumesOnlyFrozenProfessionalVersion(t *testing.T) {
	run, b := dramaRuntimeFixture()
	original, err := compileDramaAgentPrompt(run, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	b.CreativeTeam = &creativeteam.RuntimeBinding{Legacy: true}
	legacy, err := compileDramaAgentPrompt(run, b, nil)
	if err != nil || original.Hash != legacy.Hash {
		t.Fatalf("legacy render changed %v", err)
	}
	d := creativeTeamTestDefinition("script_reviewer", "专业固定版本一：检查可见行动和停顿。")
	b.Limits = map[string]int{}
	for key, value := range d.Limits {
		b.Limits[key] = int(value)
	}
	ref := creativeteam.Ref{Kind: creativeteam.DefinitionKind, ID: d.PersonaID, Revision: 7, Digest: creativeteam.Digest(marshal(d))}
	b.CreativeTeam = &creativeteam.RuntimeBinding{DefinitionRef: &ref, Definition: &d, MemberName: d.DisplayName}
	render, err := compileDramaAgentPrompt(run, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(render.Messages[0].Content, d.ProfessionalPrompt) || !strings.Contains(render.Messages[0].Content, creativeteam.PublicPolicy) || render.Version != 7 {
		t.Fatal("fixed professional/policy/version missing")
	}
	d.ProfessionalPrompt = "摘要不匹配的替换"
	if _, err = compileDramaAgentPrompt(run, b, nil); err == nil {
		t.Fatal("tampered frozen definition accepted")
	}
	d.ProfessionalPrompt = "专业固定版本一：检查可见行动和停顿。"
	b.Limits["maxToolCalls"] = 65
	if _, err = compileDramaAgentPrompt(run, b, nil); err == nil {
		t.Fatal("configuration cap expanded")
	}
	b.Limits["maxToolCalls"] = 64
	d.OperationIDs = []string{"drama.script.revision.read"}
	ref.Digest = creativeteam.Digest(marshal(d))
	if _, err = compileDramaAgentPrompt(run, b, nil); err == nil {
		t.Fatal("required task operation removed without failure")
	}
}

func TestCreativeTeamRuntimePGFreezeAdmissionDisableAndOriginalReceipt(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("她放下信，手指停在封口处。")
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	prepare := func() DramaPrepared {
		t.Helper()
		prepared, e := a.Repo.PrepareDrama(ctx, scope, dramaE2EPrepare(target, "episode.draft"), dramaGuardConfiguration)
		if e != nil {
			t.Fatal(e)
		}
		return prepared
	}
	baseline := prepare()
	if baseline.CreativeTeam == nil || !baseline.CreativeTeam.Legacy {
		t.Fatal("new legacy preparation not explicitly frozen")
	}
	v1 := creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition("episode_writer", "专业版本一，所有推断必须可见。"), 0, 0)
	approve := func(prepared DramaPrepared, id string) (DramaAdmissionReceipt, error) {
		return a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: id, PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: prepared.Request.Budget.MaxSteps, ApproveOutputTokensPerCall: prepared.Request.Budget.MaxOutputTokens}, dramaGuardConfiguration)
	}
	if _, e := approve(baseline, uuid.NewString()); e == nil {
		t.Fatal("legacy prepare silently switched to newly activated config")
	}
	first := prepare()
	if first.CreativeTeam.DefinitionRef == nil || *first.CreativeTeam.DefinitionRef != v1 {
		t.Fatal("prepare did not freeze active v1")
	}
	command := uuid.NewString()
	admitted, e := approve(first, command)
	if e != nil {
		t.Fatal(e)
	}
	stale := prepare()
	v2 := creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition("episode_writer", "专业版本二，强调对白节奏。"), 1, 1)
	if _, e = approve(stale, uuid.NewString()); e == nil {
		t.Fatal("stale config prepare admitted under new active pointer")
	}
	second := prepare()
	if second.CreativeTeam.DefinitionRef == nil || *second.CreativeTeam.DefinitionRef != v2 || second.InputDigest == first.InputDigest || second.DefinitionSourceDigest != first.DefinitionSourceDigest {
		t.Fatal("version/source identities conflated")
	}
	run, e := a.Repo.Get(ctx, admitted.RunID)
	if e != nil {
		t.Fatal(e)
	}
	binding, e := a.Repo.DramaContext(ctx, run)
	if e != nil {
		t.Fatal(e)
	}
	if *binding.CreativeTeam.DefinitionRef != v1 || binding.MemberID == "" {
		t.Fatal("existing admitted task was rewritten")
	}
	render, e := compileDramaAgentPrompt(run, binding, nil)
	if e != nil || !strings.Contains(render.Messages[0].Content, "专业版本一") || strings.Contains(render.Messages[0].Content, "专业版本二") {
		t.Fatal("old task did not preserve exact v1", e)
	}
	var manifest map[string]any
	if json.Unmarshal(binding.Manifest, &manifest) != nil || manifest["agentDefinitionRef"] == nil || manifest["memberId"] != binding.MemberID {
		t.Fatal("manifest missing fixed version/member")
	}
	_, e = s.ActCreativeTeamDocument(ctx, p, creativeteam.DefinitionKind, "episode_writer", creativeteam.ActionInput{CommandID: uuid.NewString(), Action: "disable", Revision: v2.Revision, Digest: v2.Digest, ExpectedActivationRevision: 2})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.DramaContext(ctx, run); e == nil {
		t.Fatal("explicit disable did not stop future model/tool steps")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = a.Repo.checkDramaSourcesTx(ctx, tx, run, binding); e == nil {
		t.Fatal("last source/send gate ignored disable")
	}
	tx.Rollback(ctx)
	if replay, e := approve(first, command); e != nil || replay != admitted {
		t.Fatal("original admitted receipt blocked or replaced after disable", e)
	}
	if _, e = a.Repo.PrepareDrama(ctx, scope, dramaE2EPrepare(target, "episode.draft"), dramaGuardConfiguration); e == nil {
		t.Fatal("new task bypassed disabled definition")
	}
	var count int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM drama_agent_task_bindings`).Scan(&count); e != nil || count != 1 {
		t.Fatal("maintenance/stale preparations dispatched tasks", count, e)
	}
}
