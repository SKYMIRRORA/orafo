package data

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"orafo/internal/creativeteam"
)

func TestCreativeTeamInsightCursorRejectsOtherActorScopeAndQuery(t *testing.T) {
	p := Principal{WorkspaceID: "workspace", UserID: "author"}
	q := creativeteam.TraceQuery{ProjectID: "project", BranchID: "branch"}
	scope := creativeTeamInsightScopeHash(p, q, "traces")
	cursor := creativeTeamInsightEncodeCursor(creativeTeamInsightCursor{Scope: scope, At: time.Now().UTC(), ID: "original-task", Generation: 2})
	if c, err := creativeTeamInsightDecodeCursor(cursor, scope); err != nil || c.Generation != 2 {
		t.Fatal(c, err)
	}
	for _, other := range []string{creativeTeamInsightScopeHash(Principal{WorkspaceID: "workspace", UserID: "other"}, q, "traces"), creativeTeamInsightScopeHash(p, creativeteam.TraceQuery{ProjectID: "project", BranchID: "other"}, "traces"), creativeTeamInsightScopeHash(p, q, "evaluations")} {
		if _, err := creativeTeamInsightDecodeCursor(cursor, other); err == nil {
			t.Fatal("cursor crossed actor, branch or endpoint")
		}
	}
	for _, bad := range []string{"not-base64", strings.Repeat("a", 2049), creativeTeamInsightEncodeCursor(creativeTeamInsightCursor{Scope: scope, ID: "task"})} {
		if _, err := creativeTeamInsightDecodeCursor(bad, scope); err == nil {
			t.Fatal("invalid cursor accepted")
		}
	}
}

func TestCreativeTeamEvaluationRequiresActualVersionAndExplicitZero(t *testing.T) {
	score := 0
	ref := creativeteam.InsightRef{Kind: "definition", ID: "episode_writer", Revision: 2, Digest: strings.Repeat("a", 64)}
	in := creativeteam.EvaluationRequest{CommandID: dramaAdoptionTestID("eval-command"), ProjectID: dramaAdoptionTestID("eval-project"), BranchID: dramaAdoptionTestID("eval-branch"), TaskID: dramaAdoptionTestID("eval-task"), Generation: 2, DefinitionRef: ref, Score: &score, Verdict: "needs_revision", Comment: "台词未落实动作"}
	if err := creativeTeamEvaluationValidate(in); err != nil {
		t.Fatal("zero score is explicit", err)
	}
	trace := creativeteam.TraceSummary{TaskID: in.TaskID, Generation: 2, DefinitionRef: &ref}
	if err := creativeTeamEvaluationBind(in, trace); err != nil {
		t.Fatal(err)
	}
	wrong := in
	wrong.DefinitionRef.Revision = 3
	if err := creativeTeamEvaluationBind(wrong, trace); err == nil {
		t.Fatal("different version credited")
	}
	trace.DefinitionRef = nil
	if err := creativeTeamEvaluationBind(in, trace); err == nil {
		t.Fatal("legacy task credited to new config")
	}
	for _, change := range []func(*creativeteam.EvaluationRequest){func(r *creativeteam.EvaluationRequest) { r.Score = nil }, func(r *creativeteam.EvaluationRequest) { s := 6; r.Score = &s }, func(r *creativeteam.EvaluationRequest) { r.Generation = 0 }, func(r *creativeteam.EvaluationRequest) { r.Verdict = "adopt" }, func(r *creativeteam.EvaluationRequest) { r.Comment = " " }, func(r *creativeteam.EvaluationRequest) { r.DefinitionRef.Digest = "fake" }} {
		copy := in
		change(&copy)
		if err := creativeTeamEvaluationValidate(copy); err == nil {
			t.Fatal("missing or invalid evaluation intent accepted")
		}
	}
}

func TestCreativeTeamComparisonIsSemanticAndObservationIsNotQuality(t *testing.T) {
	l := json.RawMessage(`{"limits":{"a":1,"b":2},"professionalPrompt":"原版","memoryPolicy":{"mode":"disabled"}}`)
	r := json.RawMessage(`{"memoryPolicy":{"mode":"disabled"},"professionalPrompt":"修订版","limits":{"b":2,"a":1}}`)
	d, err := creativeTeamConfigurationDifferences(l, r)
	if err != nil || len(d) != 1 || d[0].Field != "professionalPrompt" {
		t.Fatal(d, err)
	}
	var side creativeteam.ComparisonSide
	side.SourceDigests = []string{}
	v := creativeteam.TraceSummary{State: "succeeded", SourceDigest: strings.Repeat("b", 64), Usage: creativeteam.TraceUsage{InputTokens: 101, OutputTokens: 12, UnknownAttempts: 1, HeldCredits: 30, HeldOperations: 1}}
	creativeTeamAddObservation(&side, v)
	creativeTeamAddObservation(&side, v)
	creativeTeamComparisonUsage(&side)
	if side.ObservedGenerations != 2 || side.Succeeded != 2 || side.Evaluations != 0 || side.ScoreTotal != 0 || side.Usage.HeldCredits != 60 || side.Usage.CostStatus != "pending" || len(side.SourceDigests) != 1 {
		t.Fatal("execution success became human quality or cost lost", side)
	}
	if !reflect.DeepEqual(l, json.RawMessage(`{"limits":{"a":1,"b":2},"professionalPrompt":"原版","memoryPolicy":{"mode":"disabled"}}`)) {
		t.Fatal("comparison mutated input")
	}
}
