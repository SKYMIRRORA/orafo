package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"orafo/internal/creativeteam"
	"orafo/internal/domain"
)

func methodLearningTestID(n int) string { return fmt.Sprintf("aaaaaaaa-aaaa-4aaa-8aaa-%012d", n) }
func methodLearningTestEvidence() MethodLearningEvidence {
	return MethodLearningEvidence{SchemaVersion: 1, Scope: "original_author_project", AuthorID: methodLearningTestID(1), ProjectID: methodLearningTestID(2), BranchID: methodLearningTestID(3), Sources: []MethodLearningSourcePin{{EvaluationID: methodLearningTestID(4), TaskID: methodLearningTestID(5), Generation: 1, RunID: methodLearningTestID(6), DefinitionRef: creativeteam.Ref{Kind: creativeteam.DefinitionKind, ID: "episode_writer", Revision: 1, Digest: strings.Repeat("d", 64)}, InputDigest: strings.Repeat("b", 64), SourceDigest: strings.Repeat("c", 64)}}, DeidentifiedConfirmed: true, ReuseRightsConfirmed: true}
}
func TestMethodLearningEvidenceReferenceCanonicalAndClosedSourceContract(t *testing.T) {
	e := methodLearningTestEvidence()
	ref, err := MethodLearningEvidenceReference(methodLearningTestID(7), &e)
	if err != nil || ref.Digest != "c6e6f71a2d32afcf1b0aa85aff2c7a4cd9e9a2bc5a42349695108c8e6e453929" {
		t.Fatal("shared Go/TypeScript digest vector", ref, err)
	}
	if ref, err := MethodLearningEvidenceReference("", nil); err != nil || ref != nil {
		t.Fatal("legacy nil path changed", ref, err)
	}
	if err := CheckMethodLearningUseTx(context.Background(), nil, Scope{}, Skill{}, nil); err != nil {
		t.Fatal("old nil method attempted source authorization or lock", err)
	}
	if err := (&Repository{}).CheckMethodLearningDispatch(context.Background(), Run{}, Attempt{}); err != nil {
		t.Fatal("old nil Run added final dispatch work", err)
	}
	for _, change := range []func(*MethodLearningEvidence){func(e *MethodLearningEvidence) { e.DeidentifiedConfirmed = false }, func(e *MethodLearningEvidence) { e.ReuseRightsConfirmed = false }, func(e *MethodLearningEvidence) { e.Scope = "workspace_public" }, func(e *MethodLearningEvidence) { e.Sources = append(e.Sources, e.Sources[0]) }, func(e *MethodLearningEvidence) { e.Sources[0].ArtifactID = "not-an-id" }, func(e *MethodLearningEvidence) { e.Sources[0].InputDigest = "short" }} {
		bad := methodLearningTestEvidence()
		change(&bad)
		if _, err := MethodLearningEvidenceReference(methodLearningTestID(7), &bad); err == nil {
			t.Fatal("invalid source or missing rights created a publication proof", bad)
		}
	}
}

// The source is a real native prepare/admit/Run and a human annotation of its
// explicit failure without provider dispatch. It is a failure example, never a
// fabricated successful model output or a claim of creative quality.
func methodLearningPGSource(t *testing.T, f *promptFixture) MethodLearningEvidence {
	t.Helper()
	ctx := context.Background()
	ref := creativeTeamTestPublish(t, f.s, f.p, creativeTeamTestDefinition("episode_writer", "PRIVATE_LEARNING_SOURCE_PROMPT"), 0, 0)
	_, route, err := f.a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	scope := dramaGuardScope(f.a, f.p.WorkspaceID, f.project.ID, f.project.BranchID, f.p.UserID, f.scope.ObjectIDs[0])
	p, err := f.a.Repo.PrepareDrama(ctx, scope, dramaE2EPrepare(f.scope.ObjectIDs[0], "episode.draft"), route)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, f.a, scope, p, route)
	if _, err = f.a.Repo.Transition(ctx, admitted.RunID, Running, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = f.a.Repo.Transition(ctx, admitted.RunID, Failed, "Explicit source fixture failure; no provider call"); err != nil {
		t.Fatal(err)
	}
	score := 1
	evaluation, err := f.s.RecordCreativeTeamEvaluation(ctx, f.p, creativeteam.EvaluationRequest{CommandID: domain.ID(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TaskID: admitted.TaskID, Generation: admitted.Generation, DefinitionRef: creativeteam.InsightRef{Kind: "definition", ID: ref.ID, Revision: ref.Revision, Digest: ref.Digest}, Score: &score, Verdict: "needs_revision", Comment: "PRIVATE_LEARNING_EVALUATION_COMMENT"})
	if err != nil {
		t.Fatal(err)
	}
	v := evaluation.Evaluation
	return MethodLearningEvidence{SchemaVersion: 1, Scope: "original_author_project", AuthorID: f.p.UserID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Sources: []MethodLearningSourcePin{{EvaluationID: v.CommandID, TaskID: v.TaskID, Generation: v.Generation, RunID: v.RunID, DefinitionRef: ref, InputDigest: v.InputDigest, SourceDigest: v.SourceDigest}}, DeidentifiedConfirmed: true, ReuseRightsConfirmed: true}
}

func TestMethodLearningPGPublishedInstallActualRunRevocationAndOriginalReceipts(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	f.a.Gateway.Text.Model = "MiniMax-M3" // priced name, owned loopback only
	evidence := methodLearningPGSource(t, f)
	c := authorOperationFixture(t, f, BuiltinSkills()[0])
	c.Save.LearningEvidence = &evidence
	saved := applyAuthorOperation(t, f, f.scope, c)
	skill, err := f.a.Repo.Skill(ctx, f.p.WorkspaceID, f.project.ID, c.Save.Skill.ID+"@"+c.Save.Skill.Version)
	if err != nil || skill.LearningEvidenceRef == nil {
		t.Fatal("published method lost opaque source proof", err)
	}
	for _, secret := range []string{evidence.Sources[0].EvaluationID, evidence.Sources[0].TaskID, "PRIVATE_LEARNING_SOURCE_PROMPT", "PRIVATE_LEARNING_EVALUATION_COMMENT", "deidentifiedConfirmed", "reuseRightsConfirmed"} {
		if strings.Contains(string(marshal(skill)), secret) {
			t.Fatal("shared method leaked private learning evidence", secret)
		}
	}
	counts := func() [3]int {
		t.Helper()
		var counts [3]int
		if err := f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_skill_installs),(SELECT count(*) FROM runtime_skill_authoring_operations)`).Scan(&counts[0], &counts[1], &counts[2]); err != nil {
			t.Fatal(err)
		}
		return counts
	}
	beforePreview := counts()
	preview, err := f.a.Repo.MethodInstallPreview(ctx, f.scope, "install.add", domain.ID(), methodRef(skill), f.a.Gateway)
	if err != nil || !preview.Ready || counts() != beforePreview || f.calls.Load() != 0 {
		t.Fatal("learned install preview failed read-lock compatibility or wrote canonical state", preview, err)
	}
	install := methodEnabled(t, f, skill)
	legacy := methodLegacyRun(t, f, skill)
	legacyPreview, err := f.a.Repo.MethodLegacyPreview(ctx, f.scope, legacy.ID, f.a.Gateway)
	if err != nil || legacyPreview.Original == nil || legacyPreview.Original.LearningEvidenceRef == nil {
		t.Fatal("learned legacy preview used an incompatible READ ONLY transaction", legacyPreview, err)
	}
	run := methodHTTPRun(t, f, skill, install)
	if _, err = f.a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	first, err := f.a.executeStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || first.Outcome != "completed" || f.calls.Load() != 1 {
		t.Fatal("published learned method did not traverse original provider gate", first, err, f.calls.Load())
	}
	pending := methodHTTPRun(t, f, skill, install)
	if _, err = f.a.Repo.Transition(ctx, pending.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	pin := evidence.Sources[0]
	meter := &councilRevokingMeter{revoke: func() {
		// PrepareAttempt and the earlier source checks have committed.
		if _, err := f.s.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=jsonb_set(binding,'{knowledgePayloadDeleted}','true') WHERE task_id=$1 AND generation=$2`, pin.TaskID, pin.Generation); err != nil {
			t.Fatal(err)
		}
	}}
	f.a.Meter = meter
	blocked, err := f.a.executeStep(ctx, StepInput{RunID: pending.ID, Step: 1})
	if err != nil || blocked.Outcome != "failed" || !strings.Contains(blocked.Reason, "METHOD_LEARNING_UNAVAILABLE") || f.calls.Load() != 1 || meter.released != 1 || meter.ended != 1 {
		t.Fatal("withdrawn source crossed original last-send gate", blocked, err, f.calls.Load())
	}
	failed, err := f.a.Repo.Attempt(ctx, pending.ID+"-step-0001")
	if err != nil || failed.Status != "failed" || failed.Error == nil || failed.Error.Certainty != "not_dispatched" {
		t.Fatal("final refusal lost original Attempt identity or certainty", failed, err)
	}
	f.a.Meter = nil
	views, err := f.a.Repo.MethodInstalls(ctx, f.scope, f.a.Gateway)
	if err != nil || len(views) != 1 || views[0].Usable || views[0].Selected == nil || len(views[0].Blockers) == 0 {
		t.Fatal("withdrawn source still advertised usable or hid historical method", views, err)
	}
	read, err := f.a.Repo.SkillAuthoringOperationReceipt(ctx, f.scope, saved.Request.OperationID)
	if err != nil || read.CanonicalRequest != saved.CanonicalRequest {
		t.Fatal("withdrawal erased original author receipt", err)
	}
	replayed, err := f.a.executeStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || replayed.Outcome != "completed" || f.calls.Load() != 1 {
		t.Fatal("original completed operation was redispatched after withdrawal", replayed, err, f.calls.Load())
	}
	if get := f.http("GET", "/runs/"+run.ID, nil); get.Code != 200 {
		t.Fatal("historical Run is no longer readable", get.Code, get.Body.String())
	}
	copySource, err := f.a.Repo.SkillAuthoringSource(ctx, f.scope, "project", f.project.ID, skill.ID, skill.Version)
	if err != nil {
		t.Fatal("historical shared definition was hidden by use refusal", err)
	}
	copy := SkillAuthoringOperation{SchemaVersion: 1, OperationID: domain.ID(), WorkspaceID: f.scope.WorkspaceID, ProjectID: f.scope.ProjectID, ActorID: f.scope.ActorID, Kind: "version.copy", Copy: &SkillAuthoringCopy{Source: copySource.Pin, ID: "project.copy-" + domain.ID(), Version: "1.0.0", Status: "published", ExpectedAbsent: true}}
	if _, err = f.a.Repo.PreviewSkillAuthoringOperation(ctx, f.scope, copy, f.a.Gateway); err == nil {
		t.Fatal("copy silently discarded original learning evidence")
	}
	forged := skill
	forged.ID = "project.forged-" + domain.ID()
	if _, err = f.a.Repo.SaveSkill(ctx, f.scope.WorkspaceID, f.scope.ProjectID, f.scope.ActorID, forged, f.a.Gateway); err == nil || !strings.Contains(err.Error(), "SKILL_AUTHOR_INVALID") {
		t.Fatal("legacy save accepted a client-supplied server proof")
	}
}

func TestMethodLearningPGSourceCASRightsPrivateScopeAndBusyLockOrder(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	evidence := methodLearningPGSource(t, f)
	c := authorOperationFixture(t, f, BuiltinSkills()[0])
	c.Save.LearningEvidence = &evidence
	for _, mutation := range []func(*MethodLearningEvidence){func(e *MethodLearningEvidence) { e.AuthorID = domain.ID() }, func(e *MethodLearningEvidence) { e.ProjectID = domain.ID() }, func(e *MethodLearningEvidence) { e.BranchID = domain.ID() }, func(e *MethodLearningEvidence) { e.Sources[0].InputDigest = strings.Repeat("e", 64) }, func(e *MethodLearningEvidence) { e.Sources[0].RunID = domain.ID() }, func(e *MethodLearningEvidence) { e.Sources[0].Generation++ }, func(e *MethodLearningEvidence) { e.Sources[0].ArtifactID = domain.ID() }, func(e *MethodLearningEvidence) { e.DeidentifiedConfirmed = false }, func(e *MethodLearningEvidence) { e.ReuseRightsConfirmed = false }} {
		var bad SkillAuthoringOperation
		if err := json.Unmarshal(marshal(c), &bad); err != nil {
			t.Fatal(err)
		}
		bad.OperationID = domain.ID()
		mutation(bad.Save.LearningEvidence)
		if _, err := f.a.Repo.PreviewSkillAuthoringOperation(ctx, f.scope, bad, f.a.Gateway); err == nil {
			t.Fatal("wrong source, widened artifact scope or absent rights accepted", bad.Save.LearningEvidence)
		}
	}
	saved := applyAuthorOperation(t, f, f.scope, c)
	skill, err := f.a.Repo.Skill(ctx, f.scope.WorkspaceID, f.scope.ProjectID, c.Save.Skill.ID+"@"+c.Save.Skill.Version)
	if err != nil {
		t.Fatal(err)
	}
	for _, sourceLock := range []string{"knowledge", "memory"} {
		t.Run(sourceLock+" lock cannot deadlock a caller holding project", func(t *testing.T) {
			bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			a, err := f.s.Pool.Begin(bounded)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Rollback(ctx)
			if sourceLock == "knowledge" {
				_, err = a.Exec(bounded, `SELECT pg_advisory_xact_lock(hashtextextended($1,87711))`, f.scope.WorkspaceID)
			} else {
				_, err = a.Exec(bounded, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "memory-scope:"+f.scope.WorkspaceID+":"+f.scope.ProjectID)
			}
			if err != nil {
				t.Fatal(err)
			}
			b, err := f.s.Pool.Begin(bounded)
			if err != nil {
				t.Fatal(err)
			}
			defer b.Rollback(ctx)
			if _, err = b.Exec(bounded, `SELECT id FROM projects WHERE id=$1 FOR UPDATE`, f.scope.ProjectID); err != nil {
				t.Fatal(err)
			}
			began := time.Now()
			if err = CheckMethodLearningUseTx(bounded, b, f.scope, skill, skill.LearningEvidenceRef); err == nil || time.Since(began) > time.Second {
				t.Fatal("method use waited for reverse-order source lock", err, time.Since(began))
			}
			if err = CheckMethodLearningUseTx(bounded, b, f.scope, Skill{}, nil); err != nil {
				t.Fatal("old nil method acquired source locks or lost its transaction", err)
			}
			if sourceLock == "memory" {
				var released bool
				if err = a.QueryRow(bounded, `SELECT pg_try_advisory_xact_lock(hashtextextended($1,87711))`, f.scope.WorkspaceID).Scan(&released); err != nil || !released {
					t.Fatal("failed source check leaked its partial workspace lock until caller rollback", released, err)
				}
			}
			if err = b.Rollback(bounded); err != nil {
				t.Fatal(err)
			}
			if _, err = a.Exec(bounded, `SELECT id FROM projects WHERE id=$1 FOR UPDATE`, f.scope.ProjectID); err != nil {
				t.Fatal("original source transaction could not continue to project", err)
			}
		})
	}
	if err = f.s.GrantTier(ctx, f.p.WorkspaceID, "yuhua"); err != nil {
		t.Fatal(err)
	}
	invitation, err := f.s.CreateInvitation(ctx, f.p, "editor", 24)
	if err != nil {
		t.Fatal(err)
	}
	bob, err := f.s.AcceptInvitation(ctx, domain.String(invitation, "token"), "learning-bob-"+domain.ID()[:8], "learning-member-test-only")
	if err != nil {
		t.Fatal(err)
	}
	wrong := f.scope
	wrong.ActorID = bob.Principal.UserID
	for _, role := range []string{"editor", "owner"} {
		if _, err = f.s.Pool.Exec(ctx, `UPDATE memberships SET role=$3 WHERE workspace_id=$1 AND user_id=$2`, f.scope.WorkspaceID, wrong.ActorID, role); err != nil {
			t.Fatal(err)
		}
		if _, err = f.a.Repo.SkillAuthoringOperationReceipt(ctx, wrong, saved.Request.OperationID); err == nil {
			t.Fatal("another current member read private learning evidence by original op ID", role)
		}
		page, err := f.a.Repo.SkillAuthoringOperationPage(ctx, wrong, "")
		if err != nil || len(page.Items) != 0 {
			t.Fatal("project owner impersonated original author in learning operation history", role, err)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("source validation, publication or busy refusal dispatched a provider", f.calls.Load())
	}
}
