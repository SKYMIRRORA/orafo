package data

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"orafo/internal/domain"
)

func TestPropCanonSourcesPGActualNotesCASAndUnchangedHistoricalSource(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	script := domain.ID()
	if _, err := s.Execute(ctx, p, envelope(p, project, "entity.create", domain.Row{"id": script, "type": "script", "title": "小说原稿"}, []string{script}, nil)); err != nil {
		t.Fatal(err)
	}
	scope := domain.NovelPropScope{ProjectID: project.ID, BranchID: project.BranchID, ScriptID: script}
	source := domain.NovelPropSource{Scope: scope, SourceHash: strings.Repeat("a", 64), ChapterRevision: 1, CanonHash: strings.Repeat("b", 64), CanonEntityID: "chapter-1:e:brass-key", Evidence: []domain.NovelPropEvidence{{Start: 0, End: 2, Quote: "钥匙"}}, BasisRevisions: map[string]int64{}}
	noteIDs := map[string]string{}
	contents := map[string]string{}
	for _, kind := range []string{"source", "canon", "canon-review"} {
		id := domain.ID()
		value := domain.Row{"version": 1, "digest": source.CanonHash, "parts": []any{domain.Row{"key": kind + ":part-0", "digest": strings.Repeat("c", 64)}}}
		if kind == "canon-review" {
			value = domain.Row{"hash": source.CanonHash, "reviewedAt": time.Now().UTC().Format(time.RFC3339Nano)}
		}
		content := string(marshalJSON(domain.Row{"format": "orafo:novel:v1", "scope": scope, "kind": kind, "key": "active", "value": value}))
		if _, err := s.Execute(ctx, p, envelope(p, project, "entity.create", domain.Row{"id": id, "type": "note", "title": "小说记录 " + kind, "content": content, "properties": domain.Row{"tags": []string{"orafo:novel:v1"}}}, []string{id}, nil)); err != nil {
			t.Fatal(err)
		}
		noteIDs[kind], contents[kind], source.BasisRevisions[id] = id, content, 1
	}
	command := func(target string, src domain.NovelPropSource) domain.Command {
		expected := map[string]int64{}
		ids := []string{target}
		for id, rev := range src.BasisRevisions {
			expected[id] = rev
			ids = append(ids, id)
		}
		return envelope(p, project, "entity.create", domain.Row{"id": target, "type": "prop", "title": "原著钥匙", "properties": domain.Row{"novelCanonSources": []domain.NovelPropSource{src}}}, ids, expected)
	}
	prop := domain.ID()
	create := command(prop, source)
	if _, err := s.Execute(ctx, p, create); err != nil {
		t.Fatal("real three-note binding refused", err)
	}
	bogusNote := createEntity(t, s, p, project)
	for _, tc := range []struct {
		name string
		edit func(*domain.Command, *domain.NovelPropSource)
	}{
		{"missing-source-scope", func(c *domain.Command, src *domain.NovelPropSource) { c.Scope.EntityIDs = c.Scope.EntityIDs[:1] }},
		{"missing-basis", func(c *domain.Command, src *domain.NovelPropSource) { src.BasisRevisions = nil }},
		{"basis-not-command-cas", func(c *domain.Command, src *domain.NovelPropSource) { c.ExpectedRevisions[noteIDs["canon"]] = 2 }},
		{"wrong-project-scope", func(c *domain.Command, src *domain.NovelPropSource) { src.Scope.ProjectID = domain.ID() }},
		{"wrong-script-scope", func(c *domain.Command, src *domain.NovelPropSource) { src.Scope.ScriptID = noteIDs["source"] }},
		{"invented-canon-hash", func(c *domain.Command, src *domain.NovelPropSource) { src.CanonHash = strings.Repeat("d", 64) }},
		{"arbitrary-note-is-not-review", func(c *domain.Command, src *domain.NovelPropSource) {
			delete(src.BasisRevisions, noteIDs["canon-review"])
			src.BasisRevisions[bogusNote] = 1
			c.Scope.EntityIDs = append(c.Scope.EntityIDs, bogusNote)
			c.ExpectedRevisions[bogusNote] = 1
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var src domain.NovelPropSource
			_ = json.Unmarshal(marshalJSON(source), &src)
			c := command(domain.ID(), src)
			tc.edit(&c, &src)
			var payload domain.Row
			_ = json.Unmarshal(c.Payload, &payload)
			payload["properties"] = domain.Row{"novelCanonSources": []domain.NovelPropSource{src}}
			c.Payload = marshalJSON(payload)
			before, _ := s.SnapshotBranch(ctx, p, project.ID, project.BranchID)
			if _, err := s.Execute(ctx, p, c); err == nil {
				t.Fatal("forged source admitted")
			}
			after, _ := s.SnapshotBranch(ctx, p, project.ID, project.BranchID)
			if !reflect.DeepEqual(before, after) {
				t.Fatal("rejected source wrote a prop")
			}
		})
	}
	// A later source-note edit makes the old CAS stale but must not block a
	// creator from manually editing the existing prop and retaining its history.
	if _, err := s.Execute(ctx, p, envelope(p, project, "entity.update", domain.Row{"id": noteIDs["source"], "content": contents["source"] + "\n"}, []string{noteIDs["source"]}, map[string]int64{noteIDs["source"]: 1})); err != nil {
		t.Fatal(err)
	}
	manual := envelope(p, project, "entity.update", domain.Row{"id": prop, "content": "作者手工补充：钥匙柄已磨损", "properties": domain.Row{"novelCanonSources": []domain.NovelPropSource{source}}}, []string{prop}, map[string]int64{prop: 1})
	if _, err := s.Execute(ctx, p, manual); err != nil {
		t.Fatal("unchanged historical provenance blocked manual edit", err)
	}
	stale := command(domain.ID(), source)
	if _, err := s.Execute(ctx, p, stale); errorCode(err) != "command_rejected" {
		t.Fatal("stale source CAS created a new prop", err)
	}
	receipt, err := s.CommandReceipt(ctx, p, project.ID, project.BranchID, stale.CommandID)
	if err != nil || receipt.State != "rejected" || receipt.Code != "revision_conflict" {
		t.Fatal("stale original refusal not recoverable", receipt, err)
	}
}
