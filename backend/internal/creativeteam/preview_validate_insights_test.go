package creativeteam

import (
	"encoding/json"
	"testing"

	"orafo/internal/drama"
)

func TestPreviewDocumentStructuralOnly(t *testing.T) {
	p, ok := PersonaByID("episode_writer")
	if !ok {
		t.Fatal("episode_writer")
	}
	raw, err := json.Marshal(p.Definition)
	if err != nil {
		t.Fatal(err)
	}
	out, err := PreviewDocument(PreviewInput{Kind: DefinitionKind, Key: "episode_writer", Document: raw})
	if err != nil {
		t.Fatal(err)
	}
	if out.ModelCalled {
		t.Fatal("preview must never call a model")
	}
	if out.Evidence != "structural_and_synthetic_assembly_only" {
		t.Fatalf("evidence=%q", out.Evidence)
	}
	if out.Digest == "" || !out.Report.Valid {
		t.Fatalf("expected valid structural preview digest=%q valid=%v", out.Digest, out.Report.Valid)
	}
	if _, err := PreviewDocument(PreviewInput{Kind: "nope", Key: "x", Document: raw}); err == nil {
		t.Fatal("invalid kind must fail")
	}
}

func TestValidateDefinitionRejectsUnknownPersona(t *testing.T) {
	r := ValidateDefinition(Definition{
		PersonaID:          "not_a_persona",
		DisplayName:        "x",
		Purpose:            "y",
		ProfessionalPrompt: "enough text for a prompt that is long enough to pass cleanText length checks once persona is known",
	})
	if r.Valid {
		t.Fatal("unknown persona must be structural invalid")
	}
	found := false
	for _, issue := range r.Issues {
		if issue.Code == "unknown_persona" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected unknown_persona, got %#v", r.Issues)
	}
}

func TestValidateRecipeRejectsEmptySlots(t *testing.T) {
	r := ValidateRecipe(Recipe{WorkType: "short_drama", DisplayName: "Demo", Description: "demo recipe", Slots: nil})
	if r.Valid {
		t.Fatal("empty recipe slots must be structural invalid")
	}
}

func TestEvaluationRequestValidateContract(t *testing.T) {
	score := 3
	ok := EvaluationRequest{
		CommandID: "c", ProjectID: "p", BranchID: "b", TaskID: "t", Generation: 1, Score: &score,
		Verdict: "pass", Comment: "依据充分",
		DefinitionRef: InsightRef{Kind: "definition", ID: "episode_writer", Revision: 1, Digest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
	}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := ok
	bad.Score = nil
	if err := bad.Validate(); err == nil {
		t.Fatal("missing score must fail")
	}
	if !InsightDigestValid(ok.DefinitionRef.Digest) {
		t.Fatal("digest helper")
	}
	if InsightDigestValid("short") {
		t.Fatal("short digest must fail")
	}
}

func TestMediaCapabilityGateNeverAutoRuns(t *testing.T) {
	// CT-01 hard gate: catalog defaults must not silently enable media ops.
	for _, id := range []string{"episode_writer", "script_reviewer", "storyboard_artist"} {
		p, ok := PersonaByID(id)
		if !ok {
			t.Fatal(id)
		}
		for _, op := range p.Definition.OperationIDs {
			if drama.IsAgentMediaOperation(op) {
				t.Fatalf("%s default must not include media op %s without user_confirmed_media path", id, op)
			}
		}
		if p.Definition.MediaLimits != nil {
			t.Fatalf("%s default must not ship mediaLimits", id)
		}
	}
}
