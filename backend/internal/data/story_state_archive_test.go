package data

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"orafo/internal/domain"
)

func TestStoryStatePortableRemapOnlyCurrentCharacterPreservesEvidenceIdentity(t *testing.T) {
	script, branch, character, fact := domain.ID(), domain.ID(), domain.ID(), domain.ID()
	d := domain.ParseScript("看见补丁。\n\n知道母亲来过。", false)
	b := d.Blocks[0]
	anchor := domain.ScriptAnchor{SourceScriptID: script, SourceBranchID: branch, ScriptRevision: 1, BlockID: b.ID, BlockContentRevision: b.ContentRevision, BlockSHA256: domain.ScriptHash(b.Text), Start: 0, End: len([]rune(b.Text)), OffsetUnit: "unicode_scalar", Quote: b.Text, SHA256: domain.ScriptHash(b.Text)}
	d.StoryState = &domain.StoryState{SchemaVersion: 1, Facts: []domain.StoryFact{{ID: fact, Claim: "母亲来过", Evidence: []domain.ScriptAnchor{anchor}}}, Knowledge: []domain.StoryKnowledge{{ID: domain.ID(), FactID: fact, SubjectKind: "character", SubjectID: character, State: "known", AcquiredAt: anchor, Uses: []domain.ScriptAnchor{}}}, Obligations: []domain.StoryObligation{}}
	ids := map[string]string{character: domain.ID(), script: domain.ID(), branch: domain.ID(), fact: domain.ID(), b.ID: domain.ID()}
	source := asRow(d)
	before, _ := json.Marshal(source)
	for name, remap := range map[string]func(any, map[string]string) any{"archive": remapArchive, "branch": branchRemap} {
		t.Run(name, func(t *testing.T) {
			row := domain.Row{"document": remap(source, ids)}
			if err := unconfirmScriptRow(row); err != nil {
				t.Fatal(err)
			}
			mapped, err := decodeScript(row)
			if err != nil {
				t.Fatal(err)
			}
			expected := *d.StoryState
			expected.Knowledge = append([]domain.StoryKnowledge(nil), d.StoryState.Knowledge...)
			expected.Knowledge[0].SubjectID = ids[character]
			if !reflect.DeepEqual(mapped.StoryState, &expected) {
				t.Fatal("portable story evidence was rewritten or current character was not mapped", mapped.StoryState)
			}
			if mapped.StoryState.Facts[0].ID != fact || mapped.StoryState.Knowledge[0].FactID != fact || mapped.StoryState.Facts[0].Evidence[0] != anchor {
				t.Fatal("local record IDs or original anchor were remapped")
			}
			projection := domain.ProjectStoryState(mapped, ids[script], ids[branch])
			if projection.Facts[0].State != "needs_review" || projection.Knowledge[0].State != "needs_review" {
				t.Fatal("copy renewed source evidence", projection)
			}
		})
	}
	after, _ := json.Marshal(source)
	if string(before) != string(after) {
		t.Fatal("remapper mutated the original document")
	}
}

func TestStoryStatePGBranchCopyRemapsCharacterWithoutRenewingOriginalAnchors(t *testing.T) {
	f := newTimelineFixture(t)
	s, p, pr := f.store, f.actor, f.project
	ctx := context.Background()
	entity, script, character := domain.ID(), domain.ID(), domain.ID()
	execute := func(kind string, payload domain.Row, revisions map[string]int64) {
		t.Helper()
		if _, err := s.Execute(ctx, p, envelope(p, pr, kind, payload, []string{entity, character}, revisions)); err != nil {
			t.Fatal(kind, err)
		}
	}
	execute("entity.create", domain.Row{"id": character, "type": "character", "title": "故事状态人物", "content": "人物", "properties": domain.Row{}}, nil)
	execute("entity.create", domain.Row{"id": entity, "type": "script", "title": "故事状态复制稿", "content": "", "properties": domain.Row{}}, nil)
	d := domain.ParseScript("他看到了补丁。\n\n他知道母亲来过。", false)
	execute("script.initialize", domain.Row{"id": script, "entityId": entity, "blocks": d.Blocks, "scenes": d.Scenes}, map[string]int64{entity: 1})
	current, err := s.StoryState(ctx, p, pr.ID, pr.BranchID, script)
	if err != nil {
		t.Fatal(err)
	}
	b := current.Document.Blocks[1]
	a := domain.ScriptAnchor{SourceScriptID: script, SourceBranchID: pr.BranchID, ScriptRevision: current.Revision, BlockID: b.ID, BlockContentRevision: b.ContentRevision, BlockSHA256: domain.ScriptHash(b.Text), Start: 0, End: len([]rune(b.Text)), OffsetUnit: "unicode_scalar", Quote: b.Text, SHA256: domain.ScriptHash(b.Text)}
	fact := domain.ID()
	state := domain.StoryState{SchemaVersion: 1, Facts: []domain.StoryFact{{ID: fact, Claim: "母亲来过", Evidence: []domain.ScriptAnchor{a}}}, Knowledge: []domain.StoryKnowledge{{ID: domain.ID(), FactID: fact, SubjectKind: "character", SubjectID: character, State: "known", AcquiredAt: a, Uses: []domain.ScriptAnchor{}}}, Obligations: []domain.StoryObligation{}}
	execute("script.story-state.save", domain.Row{"id": script, "state": state}, map[string]int64{script: 1})
	copy, _ := forkFixture(t, s, p, pr)
	copiedCharacter, copiedEntity := "", ""
	for _, e := range copy.Entities {
		if e["title"] == "故事状态人物" {
			copiedCharacter = domain.String(e, "id")
		}
		if e["title"] == "故事状态复制稿" {
			copiedEntity = domain.String(e, "id")
		}
	}
	copiedScript := ""
	for _, r := range copy.Scripts {
		if r["entityId"] == copiedEntity {
			copiedScript = domain.String(r, "id")
		}
	}
	if copiedCharacter == "" || copiedCharacter == character || copiedScript == "" || copiedScript == script {
		t.Fatal("branch did not copy the actual character and script")
	}
	restored, err := s.StoryState(ctx, p, pr.ID, copy.Project.BranchID, copiedScript)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Document.StoryState.Knowledge[0].SubjectID != copiedCharacter || restored.Document.StoryState.Knowledge[0].AcquiredAt != a {
		t.Fatal("branch lost character relation or renewed original anchor", restored.Document.StoryState)
	}
	if restored.Projection.Knowledge[0].State != "needs_review" {
		t.Fatal("branch treated original evidence as current", restored.Projection)
	}
	original, err := s.StoryState(ctx, p, pr.ID, pr.BranchID, script)
	if err != nil || !reflect.DeepEqual(original.Document.StoryState, &state) {
		t.Fatal("branch copy mutated original state", err)
	}
}
