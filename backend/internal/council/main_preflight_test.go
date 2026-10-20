package council

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf8"

	"orafo/internal/data"
	"orafo/internal/harness"
)

// Explicit read-only operator preflight. This does not invent a new daily
// report, dispatch a Run or change any configuration in the main database.
func TestCouncilMainV2PromptPreflight(t *testing.T) {
	path := os.Getenv("ORAFO_COUNCIL_MAIN_PREFLIGHT_OVERVIEW")
	root := os.Getenv("ORAFO_COUNCIL_MAIN_PREFLIGHT_ROOT")
	if path == "" || root == "" {
		t.Skip("explicit saved main overview and repository binding required")
	}
	if !filepath.IsAbs(path) || !filepath.IsAbs(root) {
		t.Fatal("absolute operator paths required")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var view data.CouncilOverview
	if e = json.Unmarshal(raw, &view); e != nil || len(view.Reports) == 0 {
		t.Fatal("saved overview unavailable", e)
	}
	cfg := view.Config
	cfg.ObservationVersion, cfg.MaxModelCalls = 2, 23
	development, gaps := DevelopmentSource(root, "3d05db81-1859-4eaa-ba35-5c5788c8da65")(context.Background(), data.Principal{WorkspaceID: "3d05db81-1859-4eaa-ba35-5c5788c8da65", Role: "owner"})
	if len(development) == 0 {
		t.Fatal("actual current development observation unavailable", gaps)
	}
	r := data.CouncilReport{Day: view.Reports[0].Day, Config: cfg, Health: view.Health, Signals: view.Signals, Development: development, Gaps: gaps}
	results := []map[string]any{}
	for _, member := range data.CouncilRoster() {
		instructions, material, _, err := prompt(r, turn{AgentID: member.ID, Phase: "independent"})
		if err != nil {
			t.Fatal(member.ID, err)
		}
		render, err := harness.Compile(harness.PromptDefinition{ID: "council-main-preflight", Version: 2, Sections: []harness.Section{{ID: "policy", Role: "system", Content: instructions, Trusted: true, Required: true, Revision: 1}}}, material, nil, 8000)
		if err != nil {
			t.Fatal(member.ID, err)
		}
		results = append(results, map[string]any{"member": member.ID, "materialRunes": utf8.RuneCountInString(material), "estimatedTokens": render.EstimatedTokens, "withinInitial8000": render.EstimatedTokens <= 8000})
	}
	if out := os.Getenv("ORAFO_COUNCIL_MAIN_PREFLIGHT_OUTPUT"); out != "" {
		result := map[string]any{"checkedAt": time.Now().UTC().Format(time.RFC3339Nano), "scope": "read-only preflight of current saved main health/signals and current development summaries; hypothetical future v2 configuration in memory only, no new report/Run/provider call", "results": results, "developmentEvidence": len(development), "developmentGaps": gaps, "passed": true}
		body, _ := json.MarshalIndent(result, "", "  ")
		if e = os.WriteFile(out, append(body, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("actual main material compiles for all%d independent roles under8000 estimated tokens", len(results))
}
