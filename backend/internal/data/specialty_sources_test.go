package data

import (
	"orafo/internal/domain"
	"testing"
)

func TestSpecialtyDeliveryScopeNotesNeverFabricateCoverage(t *testing.T) {
	files := []domain.DeliveryFile{{RequirementID: "cover", Kind: "cover"}, {RequirementID: "notes", Kind: "notes", Text: "Original author text"}}
	graph := deliveryUseGraph{Dependencies: []domain.DeliveryUseDependency{{RequirementID: "cover", FileKind: "cover"}}, Coverage: domain.DeliveryUseCoverage{Complete: false, Notes: []domain.DeliveryUseCoverageNote{{RequirementID: "cover", Code: "flattened_composition_unverified"}, {RequirementID: "notes", Code: "human_text"}}}}
	if err := specialtyDeliveryCoverage(files, graph); err != nil {
		t.Fatal(err)
	}
	if graph.Coverage.Complete || len(graph.Coverage.Notes) != 2 {
		t.Fatal("changed original partial source coverage")
	}
	for _, variant := range []string{"unknown-note", "blocking-note", "unexplained-incomplete", "missing-media-mapping", "missing-author-text", "wrong-note-kind", "false-green"} {
		v := graph
		v.Dependencies = append([]domain.DeliveryUseDependency{}, graph.Dependencies...)
		v.Coverage.Notes = append([]domain.DeliveryUseCoverageNote{}, graph.Coverage.Notes...)
		ff := append([]domain.DeliveryFile{}, files...)
		switch variant {
		case "unknown-note":
			v.Coverage.Notes[0].Code = "future_note"
		case "blocking-note":
			v.Coverage.Notes[0].Blocking = true
		case "unexplained-incomplete":
			v.Coverage.Notes = nil
		case "missing-media-mapping":
			v.Dependencies = nil
		case "missing-author-text":
			ff[1].Text = ""
		case "wrong-note-kind":
			v.Coverage.Notes[0].Code = "font_scope"
		case "false-green":
			v.Coverage.Complete = true
		}
		if specialtyDeliveryCoverage(ff, v) == nil {
			t.Fatal("unsupported coverage became real source", variant)
		}
	}
}
