package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func textRevisionID(n byte) string {
	return "00000000-0000-4000-8000-0000000000" + string("0123456789abcdef"[n>>4]) + string("0123456789abcdef"[n&15])
}
func textRevisionFixture() (TextRevisionScope, TextRevisionRequestV1, []TextRevisionSource) {
	identity := TextRevisionIdentity{WorkspaceID: textRevisionID(1), ProjectID: textRevisionID(2), BranchID: textRevisionID(3), ActorID: textRevisionID(4)}
	refs := []TextRevisionTarget{{Kind: "entity-content", ResourceID: textRevisionID(10)}, {Kind: "script-block", ResourceID: textRevisionID(11), PartID: textRevisionID(12)}, {Kind: "caption-text", ResourceID: textRevisionID(13)}, {Kind: "design-layer", ResourceID: textRevisionID(14), PartID: "heading:品牌"}}
	scope := TextRevisionScope{TextRevisionIdentity: identity, Targets: refs, SpeechSegments: []SpeechRevisionTarget{}}
	request := TextRevisionRequestV1{ProposalID: textRevisionID(20), BranchID: identity.BranchID, Changes: []TextRevisionEdit{}, SpeechMarks: []SpeechRevisionMark{}}
	sources := []TextRevisionSource{}
	for i, ref := range refs {
		owner := ref.ResourceID
		revision := int64(0)
		if ref.Kind == "script-block" {
			owner = textRevisionID(15)
			revision = 3
		}
		if ref.Kind == "caption-text" {
			owner = ""
		}
		text := " 从 20 增至 30 🌱\n第 " + string(rune('一'+i)) + "句 "
		source := TextRevisionSource{Scope: identity, Target: ref, OwnerEntityID: owner, Revision: 7, ContentRevision: revision, Text: text, Label: "作品标题", Location: "具体文字位置"}
		sources = append(sources, source)
		request.Changes = append(request.Changes, TextRevisionEdit{Target: ref, ExpectedRevision: 7, BeforeSHA256: ScriptHash(text), After: strings.Replace(text, "30", "35", 1)})
	}
	return scope, request, sources
}
func revisionCode(e error) string {
	if e == nil {
		return ""
	}
	if d, ok := e.(*Error); ok {
		return d.Code
	}
	return e.Error()
}
func revisionClone[T any](v T) T {
	b, _ := json.Marshal(v)
	var out T
	_ = json.Unmarshal(b, &out)
	return out
}
func revisionPlan(t *testing.T, scope TextRevisionScope, request TextRevisionRequestV1, sources []TextRevisionSource, speech []TextRevisionSpeechSource) TextRevisionPlanV1 {
	t.Helper()
	p, e := CompileTextRevisionPlanV1(scope, request, sources, speech)
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func revisionCommittedSources(sources []TextRevisionSource, plan TextRevisionPlanV1) []TextRevisionSource {
	out := append([]TextRevisionSource{}, sources...)
	for i := range out {
		for _, c := range plan.Changes {
			if out[i].Target == c.Target {
				out[i].Text = c.After
				out[i].Revision++
				if out[i].Target.Kind == "script-block" {
					out[i].ContentRevision++
				}
			}
		}
	}
	return out
}

func TestTextRevisionFourPreciseTargetsAndStableDigest(t *testing.T) {
	scope, request, sources := textRevisionFixture()
	before := revisionClone(request)
	p := revisionPlan(t, scope, request, sources, nil)
	if len(p.Changes) != 4 || len(p.Diagnostics) != 4 || len(p.SpeechUpdates) != 0 {
		t.Fatal("scope or unlinked facts lost")
	}
	for _, c := range p.Changes {
		if c.After != strings.Replace(c.Before, "30", "35", 1) || c.AfterSHA256 != ScriptHash(c.After) || !strings.HasPrefix(c.After, " ") || !strings.HasSuffix(c.After, " ") {
			t.Fatal("exact Unicode/whitespace diff changed")
		}
	}
	for i, j := 0, len(request.Changes)-1; i < j; i, j = i+1, j-1 {
		request.Changes[i], request.Changes[j] = request.Changes[j], request.Changes[i]
		scope.Targets[i], scope.Targets[j] = scope.Targets[j], scope.Targets[i]
	}
	p2 := revisionPlan(t, scope, request, sources, nil)
	if !reflect.DeepEqual(p, p2) {
		t.Fatal("input ordering changed plan")
	}
	// Compiler must not overwrite caller draft text or selected source facts.
	if before.Changes[0].After != request.Changes[3].After || sources[0].Text == p.Changes[0].After {
		t.Fatal("input was mutated")
	}
	if e := ValidateTextRevisionApplyV1(p, scope, sources, nil); e != nil {
		t.Fatal(e)
	}
}

func TestTextRevisionRejectsMalformedOrExpandedDraftAtomically(t *testing.T) {
	cases := []struct {
		name, code string
		mutate     func(*TextRevisionScope, *TextRevisionRequestV1, []TextRevisionSource)
	}{
		{"cross branch request", "scope_mismatch", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) {
			r.BranchID = textRevisionID(99)
		}},
		{"cross project source", "scope_mismatch", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) {
			x[3].Scope.ProjectID = textRevisionID(99)
		}},
		{"actor spoof", "scope_mismatch", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) {
			x[3].Scope.ActorID = textRevisionID(99)
		}},
		{"wrong before hash", "text_revision_changed", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) {
			r.Changes[3].BeforeSHA256 = ScriptHash("forged")
		}},
		{"one stale target", "text_revision_changed", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) { x[3].Revision++ }},
		{"scope removed", "scope_mismatch", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) {
			s.Targets = s.Targets[:3]
		}},
		{"duplicate target", "invalid_argument", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) {
			r.Changes[3] = r.Changes[0]
		}},
		{"hidden arbitrary path", "invalid_argument", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) {
			r.Changes[3].Target.Kind = "properties.url"
		}},
		{"invalid utf8", "invalid_argument", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) {
			r.Changes[3].After = string([]byte{0xff})
		}},
		{"selected noop", "no_change", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) {
			r.Changes[3].After = x[3].Text
		}},
		{"locked field", "text_revision_blocked", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) {
			x[3].BlockedCode = "constraint_violation"
		}},
		{"structured projection", "text_revision_blocked", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) {
			x[0].BlockedCode = "structured_script_required"
		}},
		{"layer owner spoof", "scope_mismatch", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) {
			x[3].OwnerEntityID = textRevisionID(99)
		}},
		{"script no content revision", "invalid_argument", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) { x[1].ContentRevision = 0 }},
		{"noncanonical uuid", "invalid_argument", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) {
			s.ActorID = "{" + s.ActorID + "}"
		}},
		{"text budget", "invalid_argument", func(s *TextRevisionScope, r *TextRevisionRequestV1, x []TextRevisionSource) {
			r.Changes[3].After = strings.Repeat("中", 200001)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, r, x := textRevisionFixture()
			tc.mutate(&s, &r, x)
			before := revisionClone(x)
			p, e := CompileTextRevisionPlanV1(s, r, x, nil)
			if revisionCode(e) != tc.code || p.Digest != "" || len(p.Changes) != 0 {
				t.Fatalf("wanted atomic %s, got %s with %d changes", tc.code, revisionCode(e), len(p.Changes))
			}
			if !reflect.DeepEqual(before, x) {
				t.Fatal("failed compile modified a source")
			}
		})
	}
}

func TestTextRevisionApplyRechecksServerSourcesNotClientDigest(t *testing.T) {
	scope, request, sources := textRevisionFixture()
	p := revisionPlan(t, scope, request, sources, nil)
	forged := revisionClone(p)
	forged.Changes[0].Before = "invented"
	forged.Changes[0].BeforeSHA256 = ScriptHash("invented")
	forged.Digest = ""
	forged.Digest = textRevisionHash(forged)
	if e := ValidateTextRevisionApplyV1(forged, scope, sources, nil); revisionCode(e) != "text_revision_changed" {
		t.Fatalf("self-hashed false before accepted: %v", e)
	}
	forged = revisionClone(p)
	forged.Scope.ActorID = textRevisionID(88)
	forged.Digest = ""
	forged.Digest = textRevisionHash(forged)
	if e := ValidateTextRevisionApplyV1(forged, scope, sources, nil); revisionCode(e) != "scope_mismatch" {
		t.Fatal(e)
	}
	sources[1].ContentRevision++ // same visible string, changed semantic block version
	if e := ValidateTextRevisionApplyV1(p, scope, sources, nil); revisionCode(e) != "text_revision_changed" {
		t.Fatal(e)
	}
}

func TestTextRevisionUndoKeepsUnrelatedEditsAndRejectsOneChangedField(t *testing.T) {
	scope, request, sources := textRevisionFixture()
	p := revisionPlan(t, scope, request, sources, nil)
	now := revisionCommittedSources(sources, p)
	for i := range now {
		now[i].Revision += 5
	} // other block/layer/style fields changed; text untouched
	undo, e := PlanTextRevisionUndoV1(p, scope, now, nil)
	if e != nil {
		t.Fatal(e)
	}
	if len(undo.Changes) != 4 {
		t.Fatal("lost grouped inverse")
	}
	for _, c := range undo.Changes {
		if c.BeforeRevision != 13 || c.After != strings.Replace(c.Before, "35", "30", 1) {
			t.Fatal("undo restores historic container instead of field inverse")
		}
	}
	now[3].Text = "保留人工修改"
	failed, e := PlanTextRevisionUndoV1(p, scope, now, nil)
	if revisionCode(e) != "undo_conflict" || len(failed.Changes) != 0 {
		t.Fatal("partial undo exposed")
	}
	if now[3].Text != "保留人工修改" {
		t.Fatal("conflicting user text overwritten")
	}
}
func TestTextRevisionUndoRejectsBlockABAAndReplacedOwner(t *testing.T) {
	scope, request, sources := textRevisionFixture()
	p := revisionPlan(t, scope, request, sources, nil)
	for _, mode := range []string{"content revision", "owner", "missing"} {
		t.Run(mode, func(t *testing.T) {
			now := revisionCommittedSources(sources, p)
			switch mode {
			case "content revision":
				now[1].ContentRevision += 2
			case "owner":
				now[1].OwnerEntityID = textRevisionID(88)
			case "missing":
				now = now[:3]
			}
			u, e := PlanTextRevisionUndoV1(p, scope, now, nil)
			if e == nil || len(u.Changes) != 0 {
				t.Fatal("unsafe grouped undo accepted")
			}
		})
	}
}

func revisionSpeech(scope TextRevisionScope, caption TextRevisionTarget) TextRevisionSpeechSource {
	return TextRevisionSpeechSource{Scope: scope.TextRevisionIdentity, Target: SpeechRevisionTarget{DocumentID: textRevisionID(30), SegmentID: textRevisionID(31)}, Revision: 4, ContentRevision: 2, Text: "原配音文案不改", SelectedTakeID: textRevisionID(32), SelectedDigest: ScriptHash("fixed voice and text"), LinkedTargets: []TextRevisionTarget{caption}, LinkProofSHA256: ScriptHash("real caption anchor and take provenance")}
}
func TestTextRevisionSpeechRequiresActualLinkAndSelection(t *testing.T) {
	scope, request, sources := textRevisionFixture()
	speech := revisionSpeech(scope, sources[2].Target)
	p := revisionPlan(t, scope, request, sources, []TextRevisionSpeechSource{speech})
	if len(p.SpeechUpdates) != 0 {
		t.Fatal("unselected voice marked")
	}
	found := false
	for _, d := range p.Diagnostics {
		found = found || d.Code == "speech_update_not_selected"
	}
	if !found {
		t.Fatal("missing honest unselected diagnostic")
	}
	scope.SpeechSegments = append(scope.SpeechSegments, speech.Target)
	request.SpeechMarks = append(request.SpeechMarks, SpeechRevisionMark{SpeechRevisionTarget: speech.Target, ExpectedRevision: speech.Revision})
	p = revisionPlan(t, scope, request, sources, []TextRevisionSpeechSource{speech})
	if len(p.SpeechUpdates) != 1 || !p.SpeechUpdates[0].AfterNeedsReview || p.SpeechUpdates[0].BeforeNeedsReview {
		t.Fatal("exact review flag not planned")
	}
	if speech.Text != "原配音文案不改" || speech.NeedsReview {
		t.Fatal("compile mutated voice text/flag")
	}
	speech.LinkedTargets = nil
	bad, e := CompileTextRevisionPlanV1(scope, request, sources, []TextRevisionSpeechSource{speech})
	if revisionCode(e) != "text_revision_speech_link_missing" || len(bad.Changes) != 0 {
		t.Fatal("missing relation silently guessed")
	}
}
func TestTextRevisionSpeechUndoRejectsLaterAdoptionAndPreservesPriorFlag(t *testing.T) {
	scope, request, sources := textRevisionFixture()
	speech := revisionSpeech(scope, sources[2].Target)
	scope.SpeechSegments = []SpeechRevisionTarget{speech.Target}
	request.SpeechMarks = []SpeechRevisionMark{{SpeechRevisionTarget: speech.Target, ExpectedRevision: speech.Revision}}
	p := revisionPlan(t, scope, request, sources, []TextRevisionSpeechSource{speech})
	now := revisionCommittedSources(sources, p)
	current := speech
	current.Revision++
	current.NeedsReview = true
	undo, e := PlanTextRevisionUndoV1(p, scope, now, []TextRevisionSpeechSource{current})
	if e != nil || len(undo.SpeechRestores) != 1 || undo.SpeechRestores[0].AfterNeedsReview {
		t.Fatal("original flag inverse lost")
	}
	current.SelectedTakeID = textRevisionID(66)
	failed, e := PlanTextRevisionUndoV1(p, scope, now, []TextRevisionSpeechSource{current})
	if revisionCode(e) != "undo_conflict" || len(failed.Changes) != 0 {
		t.Fatal("later adoption erased")
	}
	speech.NeedsReview = true
	p = revisionPlan(t, scope, request, sources, []TextRevisionSpeechSource{speech})
	now = revisionCommittedSources(sources, p)
	undo, e = PlanTextRevisionUndoV1(p, scope, now, nil)
	if e != nil || len(undo.SpeechRestores) != 0 {
		t.Fatal("preexisting needs-review must not be cleared")
	}
}
func TestTextRevisionSameResourceRequiresOneConsistentVersion(t *testing.T) {
	scope, request, sources := textRevisionFixture()
	second := sources[3]
	second.Target.PartID = "subtitle"
	second.Revision++
	scope.Targets = append(scope.Targets, second.Target)
	sources = append(sources, second)
	request.Changes = append(request.Changes, TextRevisionEdit{Target: second.Target, ExpectedRevision: second.Revision, BeforeSHA256: ScriptHash(second.Text), After: "新副标题"})
	p, e := CompileTextRevisionPlanV1(scope, request, sources, nil)
	if revisionCode(e) != "invalid_argument" || len(p.Changes) != 0 {
		t.Fatal("mixed revisions on same entity")
	}
}

func TestTextRevisionTwoLayersShareOneVersionAndUndoOnlyTheirText(t *testing.T) {
	scope, request, sources := textRevisionFixture()
	source := sources[3]
	second := source
	second.Target.PartID = "subtitle"
	second.Text = "第二层旧文"
	scope.Targets = []TextRevisionTarget{source.Target, second.Target}
	sources = []TextRevisionSource{source, second}
	request.Changes = []TextRevisionEdit{{Target: source.Target, ExpectedRevision: 7, BeforeSHA256: ScriptHash(source.Text), After: "第一层新文"}, {Target: second.Target, ExpectedRevision: 7, BeforeSHA256: ScriptHash(second.Text), After: "第二层新文"}}
	plan := revisionPlan(t, scope, request, sources, nil)
	now := revisionCommittedSources(sources, plan)
	now[0].Revision = 10
	now[1].Revision = 10
	undo, e := PlanTextRevisionUndoV1(plan, scope, now, nil)
	if e != nil || len(undo.Changes) != 2 {
		t.Fatal(e)
	}
	for _, c := range undo.Changes {
		if c.BeforeRevision != 10 || c.Target.Kind != "design-layer" {
			t.Fatal("undo didn't preserve current container base")
		}
	}
	now[1].Revision = 9
	if _, e = PlanTextRevisionUndoV1(plan, scope, now, nil); revisionCode(e) != "invalid_argument" {
		t.Fatal("mixed consistent-read versions accepted", e)
	}
}
func TestTextRevisionSpeechSegmentsCannotMixDocumentVersions(t *testing.T) {
	scope, request, sources := textRevisionFixture()
	one := revisionSpeech(scope, sources[2].Target)
	two := one
	two.Target.SegmentID = textRevisionID(33)
	two.Revision++
	scope.SpeechSegments = []SpeechRevisionTarget{one.Target, two.Target}
	request.SpeechMarks = []SpeechRevisionMark{{SpeechRevisionTarget: one.Target, ExpectedRevision: one.Revision}, {SpeechRevisionTarget: two.Target, ExpectedRevision: two.Revision}}
	plan, e := CompileTextRevisionPlanV1(scope, request, sources, []TextRevisionSpeechSource{one, two})
	if revisionCode(e) != "invalid_argument" || len(plan.Changes) != 0 {
		t.Fatal("mixed speech snapshot accepted", e)
	}
}
