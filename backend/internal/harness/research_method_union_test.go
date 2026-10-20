package harness

import (
	"context"
	"encoding/json"
	"errors"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"testing"
)

func researchUnionNarration(t *testing.T, f *promptFixture) NarrationMethodInvocationRequestV1 {
	t.Helper()
	g := f.a.Gateway
	g.Speech = gateway.Channel{Endpoint: g.Text.Endpoint, Model: "qwen3-tts-flash", APIKey: "synthetic-only", AllowHTTP: true}
	g.SpeechProtocol = "dashscope"
	g.ASR = gateway.Channel{Endpoint: g.Text.Endpoint, Model: "asr-1.0", APIKey: "synthetic-only", AllowHTTP: true}
	sk := builtinNarrationCaptionV1()
	sk.ID = "test.research-union-narration"
	s, e := f.a.Repo.SaveSkill(context.Background(), f.p.WorkspaceID, f.project.ID, f.p.UserID, sk, g)
	if e != nil {
		t.Fatal(e)
	}
	m := methodEnabled(t, f, s)
	return NarrationMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.scope.BranchID, SkillRef: methodRef(s), MethodSelection: MethodSelection{InstallID: m.InstallID, ExpectedRevision: m.Revision, DependencyLockID: m.DependencyLockID}, Input: domain.NarrationMethodInputV1{Source: domain.NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &domain.NarrationManuscriptSourceV1{Text: "固定原文，不调用模型。"}}, OutputMode: "dub", OutputTitle: "旁白", Language: "zh"}, Budget: domain.NarrationMethodBudgetV1{MaxTTSOperations: 6, MaxASROperations: 6, MaxASRMilliseconds: 60000, MaxLocalMixes: 3, MaxCommands: 100, MaxDurationSeconds: 600}, MaxConcurrent: 1}
}
func TestResearchUnionPGNarrationDurableParentIdentityBothDirections(t *testing.T) {
	for _, first := range []string{"research", "narration"} {
		for _, state := range []string{"accepted", "rejected"} {
			t.Run(first+"/"+state, func(t *testing.T) {
				f, r := researchAdmissionFixture(t)
				ctx := context.Background()
				r.Input.NoSources = true
				r.Input.Sources = []domain.ResearchMethodSourceRefV1{}
				n := researchUnionNarration(t, f)
				n.InvocationID = r.InvocationID
				rp, e := f.a.Repo.PreviewResearchMethodInvocation(ctx, f.scope, r, f.a.Gateway)
				if e != nil {
					t.Fatal(e)
				}
				np, e := f.a.Repo.PreviewNarrationMethodInvocation(ctx, f.scope, n, f.a.Gateway)
				if e != nil {
					t.Fatal(e)
				}
				rr := CreateResearchMethodInvocationV1{Request: r, ExpectedPlanDigest: rp.PlanDigest}
				nr := CreateNarrationMethodInvocationV1{Request: n, ExpectedPlanDigest: np.PlanDigest}
				if state == "rejected" {
					if first == "research" {
						rr.ExpectedPlanDigest = strings.Repeat("f", 64)
					} else {
						nr.ExpectedPlanDigest = strings.Repeat("f", 64)
					}
				}
				if first == "research" {
					original, e := f.a.Repo.CreateResearchMethodInvocation(ctx, f.scope, rr, f.a.Gateway)
					if e != nil || original.State != state {
						t.Fatal(e, original)
					}
					before := researchAdmissionTableHashes(t, f)
					_, e = f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, nr, f.a.Gateway)
					if e == nil {
						t.Fatal("Research occupied ID admitted Narration")
					}
					after, e := f.a.Repo.ResearchMethodAdmission(ctx, f.scope, r.InvocationID)
					if e != nil || string(marshal(after)) != string(marshal(original)) {
						t.Fatal("original changed", e)
					}
					assertResearchUnionHashes(t, before, researchAdmissionTableHashes(t, f))
				} else {
					original, e := f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, nr, f.a.Gateway)
					if e != nil || original.State != state {
						t.Fatal(e, original)
					}
					before := researchAdmissionTableHashes(t, f)
					_, e = f.a.Repo.CreateResearchMethodInvocation(ctx, f.scope, rr, f.a.Gateway)
					var re *RuntimeError
					if !errors.As(e, &re) || re.Code != "RESEARCH_METHOD_ID_CONFLICT" {
						t.Fatal("Narration occupied ID entered Research", e)
					}
					after, e := f.a.Repo.NarrationMethodAdmission(ctx, f.scope, n.InvocationID)
					if e != nil || string(marshal(after)) != string(marshal(original)) {
						t.Fatal("original changed", e)
					}
					assertResearchUnionHashes(t, before, researchAdmissionTableHashes(t, f))
				}
				var count int
				if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM research_method_admissions)+(SELECT count(*) FROM narration_method_admissions)`).Scan(&count); e != nil || count != 1 {
					t.Fatal(e, count)
				}
				if f.calls.Load() != 0 {
					t.Fatal("provider called")
				}
			})
		}
	}
}
func assertResearchUnionHashes(t *testing.T, a, b map[string]string) {
	t.Helper()
	for k, v := range a {
		if b[k] != v {
			t.Fatal("cross entry changed " + k)
		}
	}
}
func TestResearchUnionStrictExistingDomainCanonicalAndMixedSelections(t *testing.T) {
	research := builtinResearchMethodV2().DomainExecution.Research
	for _, s := range BuiltinSkills() {
		if s.DomainExecution == nil || s.DomainExecution.Research != nil {
			continue
		}
		original := *s.DomainExecution
		raw, e := json.Marshal(original)
		if e != nil {
			t.Fatal(e)
		}
		var row map[string]json.RawMessage
		if e = json.Unmarshal(raw, &row); e != nil {
			t.Fatal(e)
		}
		if _, ok := row["research"]; ok {
			t.Fatal("old method gained optional bytes")
		}
		original.Research = research
		if _, e = json.Marshal(original); e == nil {
			t.Fatal("mixed profile accepted", s.ID)
		}
		v := domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "research-writing", Research: research, Narration: s.DomainExecution.Narration, ReferenceVideo: s.DomainExecution.ReferenceVideo}
		if v.Narration != nil || v.ReferenceVideo != nil {
			if _, e = json.Marshal(v); e == nil {
				t.Fatal("Research mixed profile accepted", s.ID)
			}
		}
	}
}
