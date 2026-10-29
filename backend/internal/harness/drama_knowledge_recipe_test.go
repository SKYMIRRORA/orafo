package harness

import (
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/drama"
	"strings"
	"testing"
)

func TestDramaKnowledgeRecipeHashSeparatesOriginalDirectSelectionAndKeepsLegacy(t *testing.T) {
	entries := []data.KnowledgeReference{}
	legacy := dramaHash(struct {
		ScopeDigest, TaskType, GoalDigest string
		Entries                           []data.KnowledgeReference
	}{"scope", "professional.head_writer", "goal", entries})
	if got := dramaKnowledgeRecipeRequestHash("scope", "professional.head_writer", "goal", entries, nil); got != legacy {
		t.Fatal("omitted selection changed original hash")
	}
	selected := creativeteam.RuntimeSelection{RecipeRef: creativeteam.Ref{Kind: creativeteam.RecipeKind, ID: "novel", Revision: 1, Digest: strings.Repeat("a", 64)}, SlotID: "first"}
	v := dramaKnowledgeRecord{ScopeDigest: "scope", TaskType: "professional.head_writer", GoalDigest: "goal", Entries: entries}
	v.RequestHash = dramaKnowledgeRecipeRequestHash(v.ScopeDigest, v.TaskType, v.GoalDigest, entries, &selected)
	team := &creativeteam.RuntimeBinding{RecipeRef: &selected.RecipeRef, SlotID: selected.SlotID}
	if err := checkDramaKnowledgeRecipe(v, v.TaskType, team); err != nil {
		t.Fatal(err)
	}
	for _, other := range []*creativeteam.RuntimeBinding{nil, {RecipeRef: &selected.RecipeRef, SlotID: "second"}} {
		if err := checkDramaKnowledgeRecipe(v, v.TaskType, other); err == nil {
			t.Fatal("preview silently changed original direct recipe slot")
		}
	}
	selected.RecipeRef.Revision++
	if err := checkDramaKnowledgeRecipe(v, v.TaskType, team); err == nil {
		t.Fatal("preview accepted a replacement recipe revision")
	}
}

func TestRecipePolicyDigestIncludesExactSlotEvenWhenDefinitionAndMemberMatch(t *testing.T) {
	d := creativeTeamTestDefinition("head_writer", "Fixed definition")
	definitionRef := creativeteam.Ref{Kind: creativeteam.DefinitionKind, ID: "head_writer", Revision: 1, Digest: creativeteam.Digest(marshal(d))}
	recipeRef := creativeteam.Ref{Kind: creativeteam.RecipeKind, ID: "novel", Revision: 1, Digest: strings.Repeat("b", 64)}
	team := creativeteam.RuntimeBinding{DefinitionRef: &definitionRef, Definition: &d, RecipeRef: &recipeRef, SlotID: "first", MemberName: "Same member"}
	task, err := drama.Task("professional.head_writer")
	if err != nil {
		t.Fatal(err)
	}
	first, err := assembleDramaPreparePolicy(Scope{}, "source", task, team)
	if err != nil {
		t.Fatal(err)
	}
	team.SlotID = "second"
	second, err := assembleDramaPreparePolicy(Scope{}, "source", task, team)
	if err != nil || first.PolicyDigest == second.PolicyDigest || first.SlotID != "first" || second.SlotID != "second" {
		t.Fatal("policy reused another selected slot", first, second, err)
	}
}
