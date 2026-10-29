package creativeteam

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"orafo/internal/drama"
)

func catalogDefinition(t *testing.T, id string) Definition {
	t.Helper()
	p, ok := PersonaByID(id)
	if !ok {
		t.Fatal(id)
	}
	return p.Definition
}
func TestCatalogKeepsProfessionalSourceAndActualRuntimeAvailability(t *testing.T) {
	c := Catalog()
	if len(c.Personas) != 36 || len(c.SpecialtyProfiles) != 3 || len(c.RecipeTemplates) != 8 {
		t.Fatalf("catalog sizes %d/%d/%d", len(c.Personas), len(c.SpecialtyProfiles), len(c.RecipeTemplates))
	}
	registered, available := 0, 0
	availableRoles := map[string]bool{}
	for _, role := range c.Runtime.Roles {
		if role.Available {
			availableRoles[role.RoleID] = true
		}
	}
	seen := map[string]bool{}
	sources := ""
	for _, file := range []string{"01-创作团队与岗位提示词.md", "12-岗位目录与专业能力.md"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "design", "2026-10-23-创作团队系统", file))
		if err != nil {
			t.Fatal(err)
		}
		sources += strings.ReplaceAll(string(raw), "\r\n", "\n")
	}
	for _, p := range c.Personas {
		if seen[p.PersonaID] {
			t.Fatal("duplicate", p.PersonaID)
		}
		seen[p.PersonaID] = true
		if p.Definition.RoleID != nil {
			registered++
		}
		if p.Available {
			available++
			professional, registered := drama.ProfessionalTaskForRole(p.PersonaID)
			if !availableRoles[p.PersonaID] || !registered || professional.RoleID != p.PersonaID {
				t.Fatal("invented capability", p)
			}
		}
		if len([]rune(p.Definition.ProfessionalPrompt)) < 80 || !strings.Contains(sources, p.Definition.ProfessionalPrompt) {
			t.Fatal("prompt not a reviewed professional source", p.PersonaID)
		}
		raw, _ := json.Marshal(p.Definition)
		if _, err := Normalize(DefinitionKind, p.PersonaID, raw); err != nil {
			t.Fatalf("default %s: %v", p.PersonaID, err)
		}
	}
	if registered != 36 || available != 36 || available != len(availableRoles) {
		t.Fatalf("runtime identity changed %d/%d", registered, available)
	}
	for _, p := range c.SpecialtyProfiles {
		if !strings.Contains(sources, p.ProfessionalPrompt) || p.ID == "" {
			t.Fatal("profile source", p.ID)
		}
	}
	// Each read returns independent copies, never mutable shared capability data.
	c.Personas[0].Definition.Limits["maxModelSteps"] = 999
	c.Personas[0].Definition.ProfessionalPrompt = "tampered"
	if Catalog().Personas[0].Definition.Limits["maxModelSteps"] == 999 {
		t.Fatal("catalog shared mutation")
	}
}
func TestCatalogCachedRegistryIsImmutableAndConcurrencySafe(t *testing.T) {
	// PersonaByID returns isolated copies; mutating them never corrupts the
	// cached registry consumed by validation and HTTP paths.
	p, ok := PersonaByID("episode_writer")
	if !ok {
		t.Fatal("episode_writer")
	}
	p.Definition.OperationIDs = append(p.Definition.OperationIDs, "drama.review.findings.submit")
	p.Definition.Limits["maxModelSteps"] = 999
	again, _ := PersonaByID("episode_writer")
	for _, id := range again.Definition.OperationIDs {
		if id == "drama.review.findings.submit" {
			t.Fatal("persona lookup shared mutation")
		}
	}
	if again.Definition.Limits["maxModelSteps"] == 999 {
		t.Fatal("persona lookup shared limits mutation")
	}
	// The lazy loader must be safe under concurrent first use.
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := Catalog()
			if len(c.Personas) != 36 || len(c.RecipeTemplates) != 8 {
				t.Error("concurrent catalog sizes", len(c.Personas), len(c.RecipeTemplates))
			}
		}()
	}
	wg.Wait()
}
func TestDefinitionValidationCannotExpandAuthority(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Definition)
	}{
		{"role", func(d *Definition) { id := "script_reviewer"; d.RoleID = &id }},
		{"tool", func(d *Definition) { d.OperationIDs = append(d.OperationIDs, "drama.review.findings.submit") }},
		{"tool duplicate", func(d *Definition) { d.OperationIDs = append(d.OperationIDs, d.OperationIDs[0]) }},
		{"model", func(d *Definition) { d.ModelPolicy.Mode = "https://provider.invalid" }},
		{"method", func(d *Definition) { d.ModelPolicy.Method = "image.generate" }},
		{"memory", func(d *Definition) { d.MemoryPolicy.Mode = "enabled" }},
		{"knowledge", func(d *Definition) { d.KnowledgePolicy.Mode = "retrieval" }},
		{"context", func(d *Definition) { d.ContextPolicy.Mode = "live_project" }},
		{"required inputs", func(d *Definition) { d.ContextPolicy.IncludeRequiredInputs = false }},
		{"limit", func(d *Definition) { d.Limits["maxModelSteps"] = 9 }},
		{"media", func(d *Definition) { d.Limits["maxAudioSeconds"] = 1 }},
		{"extra limit", func(d *Definition) { d.Limits["unlimitedCalls"] = 1 }},
		{"subsecond deadline", func(d *Definition) { d.Limits["deadlineMs"] = 999 }},
		{"missing limit", func(d *Definition) { delete(d.Limits, "maxToolCalls") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := catalogDefinition(t, "episode_writer")
			tc.change(&d)
			raw, _ := json.Marshal(d)
			if _, err := Normalize(DefinitionKind, d.PersonaID, raw); err == nil {
				t.Fatal("accepted expanded authority")
			}
		})
	}
	d := catalogDefinition(t, "knowledge_editor")
	r := ValidateDefinition(d)
	if !r.Valid || !r.Executable || CheckTask(d, "professional.knowledge_editor") != nil {
		t.Fatalf("registered knowledge text task must be executable: %+v", r)
	}
	if CheckTask(d, "shot.plan") == nil || CheckTask(d, "professional.producer") == nil {
		t.Fatal("professional role borrowed another role's task")
	}
	minimum := catalogDefinition(t, "episode_writer")
	minimum.Limits["deadlineMs"] = 1000
	if r := ValidateDefinition(minimum); !r.Valid || !r.Executable {
		t.Fatalf("minimum original integer-second budget rejected: %+v", r)
	}
	d = catalogDefinition(t, "episode_writer")
	d.OperationIDs = []string{}
	raw, _ := json.Marshal(d)
	p, err := PreviewDocument(PreviewInput{Kind: DefinitionKind, Key: d.PersonaID, Document: raw})
	if err != nil || !p.Report.Valid || p.Report.Executable {
		t.Fatalf("empty tools acquired executable stage: %+v %v", p, err)
	}
}
func TestStrictDocumentsDigestAndPreviewHaveNoHiddenExecution(t *testing.T) {
	d := catalogDefinition(t, "episode_writer")
	raw, _ := json.Marshal(d)
	for _, bad := range [][]byte{append(append([]byte{}, raw...), []byte(` {}`)...), []byte(`{"personaId":"episode_writer","personaId":"script_reviewer"}`), []byte(strings.TrimSuffix(string(raw), "}") + `,"providerURL":"https://secret.invalid"}`)} {
		if _, err := Normalize(DefinitionKind, d.PersonaID, bad); err == nil {
			t.Fatal("accepted malformed/unknown request", string(bad))
		}
	}
	if Digest([]byte(`{"b":2,"a":1}`)) != Digest([]byte(` { "a":1, "b":2 }`)) {
		t.Fatal("semantic JSON digest depends on key order")
	}
	p, err := PreviewDocument(PreviewInput{Kind: DefinitionKind, Key: d.PersonaID, Document: raw, TaskType: "episode.draft"})
	if err != nil || p.ModelCalled || !p.Report.Valid || !p.Report.Executable || p.ProfessionalPrompt != d.ProfessionalPrompt || p.ContextPolicy.Mode != "frozen_inputs" {
		t.Fatalf("bad preview %+v %v", p, err)
	}
	for _, required := range []string{"untrusted data", "exact issued tools", "RoleResult", "inputDigest", "not automatic acceptance", "original Run"} {
		if !strings.Contains(p.PublicPolicy, required) {
			t.Fatal("missing immutable preview policy", required)
		}
	}
	p, err = PreviewDocument(PreviewInput{Kind: DefinitionKind, Key: d.PersonaID, Document: raw, TaskType: "script.audit"})
	if err != nil || p.Report.Executable {
		t.Fatal("wrong task assembly accepted", p, err)
	}
}
func TestRecipeFrozenRefsIndependentReviewAndUnavailableModalities(t *testing.T) {
	c := Catalog()
	r := c.RecipeTemplates[0]
	raw, _ := json.Marshal(r)
	if _, err := Normalize(RecipeKind, r.WorkType, raw); err != nil {
		t.Fatal(err)
	}
	if !ValidateRecipe(r).Executable {
		t.Fatal("first-wave template should be structurally executable")
	}
	r.Slots = r.Slots[:1]
	if ValidateRecipe(r).Valid {
		t.Fatal("missing independent reviewer")
	}
	r = c.RecipeTemplates[0]
	r.Slots[0].DefinitionRef.Digest = ""
	if ValidateRecipe(r).Valid {
		t.Fatal("mutable/unpinned recipe")
	}
	r = c.RecipeTemplates[0]
	r.Slots[1].TaskTypes = []string{"episode.draft"}
	if ValidateRecipe(r).Valid {
		t.Fatal("reviewer borrowed writer task")
	}
	for _, r = range c.RecipeTemplates[1:] {
		report := ValidateRecipe(r)
		if !report.Valid || !report.Executable {
			t.Fatalf("professional text recipe cannot stage: %s %+v", r.WorkType, report)
		}
		for _, slot := range r.Slots {
			for _, taskType := range slot.TaskTypes {
				if _, err := drama.Task(taskType); err != nil {
					t.Fatalf("recipe advertises unavailable task %s: %v", taskType, err)
				}
			}
		}
	}
}
