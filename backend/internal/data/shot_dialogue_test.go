package data

import (
	"context"
	"testing"

	"orafo/internal/domain"
)

func TestShotDialogueSpeakerScopeAndPreservation(t *testing.T) {
	s, actor, project := fixture(t)
	ctx := context.Background()
	create := func(proj domain.Project, kind string, properties domain.Row) string {
		t.Helper()
		id := domain.ID()
		if _, e := s.Execute(ctx, actor, envelope(actor, proj, "entity.create", domain.Row{"id": id, "type": kind, "title": kind, "properties": properties}, nil, nil)); e != nil {
			t.Fatal(e)
		}
		return id
	}
	role := create(project, "character", domain.Row{})
	location := create(project, "location", domain.Row{})
	shot := create(project, "shot", domain.Row{"notes": "原句", "dialogueSpeakerId": role, "durationSeconds": 5})
	other, e := s.CreateProject(ctx, actor, "另一项目", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	foreignRole := create(other, "character", domain.Row{})
	for _, speaker := range []string{location, foreignRole, domain.ID()} {
		if _, e := s.Execute(ctx, actor, envelope(actor, project, "entity.update", domain.Row{"id": shot, "content": "不得半写", "properties": domain.Row{"notes": "不得覆盖", "dialogueSpeakerId": speaker}}, []string{shot}, map[string]int64{shot: 1})); e == nil {
			t.Fatalf("invalid/foreign speaker %s accepted", speaker)
		}
	}
	var notes, speaker, content string
	if e := s.Pool.QueryRow(ctx, `SELECT properties->>'notes',properties->>'dialogueSpeakerId',content FROM creative_entities WHERE id=$1`, shot).Scan(&notes, &speaker, &content); e != nil || notes != "原句" || speaker != role || content != "" {
		t.Fatalf("rejected write partly changed shot: %q %q %q %v", notes, speaker, content, e)
	}
	// A speaker identity remains a real use even if no visible canvas relation exists.
	if _, e := s.Execute(ctx, actor, envelope(actor, project, "entity.delete", domain.Row{"id": role}, []string{role}, map[string]int64{role: 1})); errorCode(e) != "resource_in_use" {
		t.Fatalf("referenced dialogue speaker was deleted: %v", e)
	}
	if _, e := s.Execute(ctx, actor, envelope(actor, project, "entity.update", domain.Row{"id": shot, "properties": domain.Row{"notes": "明确旁白", "dialogueSpeakerId": nil, "durationSeconds": 5}}, []string{shot}, map[string]int64{shot: 1})); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Execute(ctx, actor, envelope(actor, project, "entity.delete", domain.Row{"id": role}, []string{role}, map[string]int64{role: 1})); e != nil {
		t.Fatalf("explicitly cleared speaker still prevented deletion: %v", e)
	}
}

func TestShotDialogueSpeakerBranchAndArchiveRemap(t *testing.T) {
	s, actor, project := fixture(t)
	ctx := context.Background()
	role, shot := domain.ID(), domain.ID()
	for _, row := range []domain.Row{{"id": role, "type": "character", "title": "女孩"}, {"id": shot, "type": "shot", "title": "第一镜", "properties": domain.Row{"notes": "我找不到家了。", "dialogueSpeakerId": role}}} {
		if _, e := s.Execute(ctx, actor, envelope(actor, project, "entity.create", row, nil, nil)); e != nil {
			t.Fatal(e)
		}
	}
	fork, _ := forkFixture(t, s, actor, project)
	var forkRole, forkShot string
	for _, entity := range fork.Entities {
		if entity["type"] == "character" {
			forkRole = domain.String(entity, "id")
		}
		if entity["type"] == "shot" {
			forkShot = domain.String(entity, "id")
		}
	}
	for _, entity := range fork.Entities {
		if domain.String(entity, "id") == forkShot && domain.String(domain.DecodeRow(entity["properties"]), "dialogueSpeakerId") != forkRole {
			t.Fatal("fork retained the original branch speaker identity")
		}
	}
	if _, e := s.Execute(ctx, actor, envelope(actor, project, "entity.update", domain.Row{"id": shot, "properties": domain.Row{"notes": "不得跨方案", "dialogueSpeakerId": forkRole}}, []string{shot}, map[string]int64{shot: 1})); errorCode(e) != "scope_mismatch" {
		t.Fatalf("cross-branch speaker accepted: %v", e)
	}
	remapped := domain.DecodeRow(remapArchive(domain.Row{"notes": "不改正文", "dialogueSpeakerId": role}, map[string]string{role: forkRole}))
	if domain.String(remapped, "dialogueSpeakerId") != forkRole || remapped["notes"] != "不改正文" {
		t.Fatalf("archive speaker remap failed: %+v", remapped)
	}
}
