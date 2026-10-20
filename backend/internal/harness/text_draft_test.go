package harness

import "testing"

func TestKeepTextDraft(t *testing.T) {
	if keepTextDraft(Run{Modality: "text", Goal: "[[xiaopai-assistant:v1]]\n只返回JSON", Scope: Scope{ObjectIDs: []string{"script"}}}) {
		t.Fatal("local assistant JSON plan must not become an artifact")
	}
	poster := Run{Modality: "text", Goal: "[[poster-plan:4]]\n只返回 JSON"}
	if keepTextDraft(poster) {
		t.Fatal("a poster plan must not keep a text draft")
	}
	plain := Run{Modality: "text", Goal: "写一段说明"}
	if !keepTextDraft(plain) {
		t.Fatal("a text run without the marker still keeps a draft")
	}
	targeted := Run{Modality: "text", Goal: poster.Goal, Scope: Scope{ObjectIDs: []string{"card"}}}
	if !keepTextDraft(targeted) {
		t.Fatal("a run with an object id still keeps a draft")
	}
	film := Run{Modality: "text", Goal: "[[film-plan:video:4]]\n只返回 JSON"}
	if keepTextDraft(film) {
		t.Fatal("a film plan must not keep a text draft")
	}
	filmTargeted := Run{Modality: "text", Goal: film.Goal, Scope: Scope{ObjectIDs: []string{"card"}}}
	if !keepTextDraft(filmTargeted) {
		t.Fatal("a film plan with an object id still keeps a draft")
	}
}
