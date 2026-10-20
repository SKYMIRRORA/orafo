package data

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestScriptStableAnchorsCoverageCASAndNoAdoption(t *testing.T) {
	f := newTimelineFixture(t)
	s, p, pr := f.store, f.actor, f.project
	ctx := context.Background()
	before := f.snapshot(t)
	entity, id, block, scene, heading := domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID()
	run := func(kind string, body domain.Row, revs map[string]int64) domain.Result {
		t.Helper()
		r, e := s.Execute(ctx, p, envelope(p, pr, kind, body, []string{entity, f.entity}, revs))
		if e != nil {
			t.Fatalf("%s: %v", kind, e)
		}
		return r
	}
	original := "外景·渡口\r\n\r\n阿岚🙂交钥匙。"
	rich := domain.Row{"type": "doc", "content": []any{domain.Row{"type": "paragraph"}}}
	run("entity.create", domain.Row{"id": entity, "type": "script", "title": "渡口剧本", "content": original, "properties": domain.Row{"richText": rich}}, nil)
	blocks := []domain.ScriptBlock{{ID: heading, Kind: "scene", Text: "外景·渡口", SceneID: scene}, {ID: block, Kind: "action", Text: "阿岚🙂交钥匙。", SceneID: scene}}
	scenes := []domain.ScriptScene{{ID: scene, HeadingBlockID: heading, Number: "01"}}
	cmd := envelope(p, pr, "script.initialize", domain.Row{"id": id, "entityId": entity, "blocks": blocks, "scenes": scenes}, []string{entity}, map[string]int64{entity: 1})
	if _, e := s.Execute(ctx, p, cmd); e != nil {
		t.Fatal(e)
	}
	if r, e := s.Execute(ctx, p, cmd); e != nil || !r.Replayed {
		t.Fatalf("replay: %v", e)
	}
	row, e := one(ctx, s.Pool, "script_documents", id, pr.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	if asRow(row["original_document"])["content"] != original {
		t.Fatal("original lost")
	}
	req, link := domain.ID(), domain.ID()
	run("coverage.requirement.upsert", domain.Row{"id": id, "requirementId": req, "text": "观众看清交接", "blockId": block, "start": 2, "end": 6}, map[string]int64{id: 1})
	// Domain fixture is a video entity; convert only fixture metadata to a shot.
	if _, e = s.Pool.Exec(ctx, `UPDATE creative_entities SET type='shot' WHERE id=$1`, f.entity); e != nil {
		t.Fatal(e)
	}
	run("coverage.link.upsert", domain.Row{"id": id, "linkId": link, "requirementId": req, "targetEntityId": f.entity, "takeId": f.take}, map[string]int64{id: 2})
	snap := f.snapshot(t)
	entityRev := int64(0)
	takeRev := int64(0)
	for _, r := range snap.Entities {
		if r["id"] == f.entity {
			entityRev = int64(domain.Number(r, "revision"))
		}
	}
	for _, r := range snap.Takes {
		if r["id"] == f.take {
			takeRev = int64(domain.Number(r, "revision"))
		}
	}
	run("coverage.confirm", domain.Row{"id": id, "linkId": link, "reason": "已回看原件，交接可见"}, map[string]int64{id: 3, f.entity: entityRev, f.take: takeRev})
	state := func() domain.ScriptCoverageState {
		t.Helper()
		snap = f.snapshot(t)
		d, err := decodeScript(fromAPI(snap.Scripts[0]))
		if err != nil {
			t.Fatal(err)
		}
		return domain.ScriptCoverageStates(d, snap.Entities, snap.Takes, snap.Assets)[0]
	}
	if state().Review != "confirmed" {
		t.Fatalf("not confirmed %+v", state())
	}
	scenes[0].Number = "02A"
	run("script.save", domain.Row{"id": id, "blocks": blocks, "scenes": scenes}, map[string]int64{id: 4, entity: 2})
	if state().Review != "confirmed" {
		t.Fatal("display number broke anchor")
	}
	blocks[1].Text = "阿岚🙂收回钥匙。"
	save := envelope(p, pr, "script.save", domain.Row{"id": id, "blocks": blocks, "scenes": scenes}, []string{entity}, map[string]int64{id: 5, entity: 2})
	if _, e = s.Execute(ctx, p, save); e != nil {
		t.Fatal(e)
	}
	if state().Review != "needs_review" {
		t.Fatal("changed text retained green")
	}
	save.CommandID = domain.ID()
	if _, e = s.Execute(ctx, p, save); errorCode(e) != "revision_conflict" {
		t.Fatalf("stale accepted: %v", e)
	}
	if _, e = s.Execute(ctx, p, envelope(p, pr, "entity.update", domain.Row{"id": entity, "content": "旁路正文"}, []string{entity}, map[string]int64{entity: 3})); errorCode(e) != "structured_script_required" {
		t.Fatalf("legacy overwrite %v", e)
	}
	reader := p
	reader.Role = "reviewer"
	if _, e = s.Execute(ctx, reader, save); errorCode(e) != "forbidden" {
		t.Fatal("readonly wrote")
	}
	if !reflect.DeepEqual(before.Clips, f.snapshot(t).Clips) || !reflect.DeepEqual(before.Takes, f.snapshot(t).Takes) {
		t.Fatal("script changed usages/takes")
	}
	var count int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM script_revisions WHERE script_id=$1`, id).Scan(&count); e != nil || count != 6 {
		t.Fatalf("immutable history %d %v", count, e)
	}
	old, e := s.ScriptRevision(ctx, p, pr.ID, pr.BranchID, id, 2)
	if e != nil {
		t.Fatal(e)
	}
	d, e := decodeScript(fromAPI(old))
	if e != nil || d.Requirements[0].Anchor.Quote != "🙂交钥匙" {
		t.Fatalf("Unicode anchor %v %+v", e, d.Requirements)
	}
	blocks[0].Text = "外景·城门"
	run("script.save", domain.Row{"id": id, "blocks": blocks, "scenes": scenes}, map[string]int64{id: 6, entity: 3})
	current, e := one(ctx, s.Pool, "script_documents", id, pr.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	changed, e := decodeScript(current)
	if e != nil || changed.Blocks[1].ContentRevision != 3 {
		t.Fatalf("scene semantics did not invalidate related action %v %+v", e, changed.Blocks)
	}
	fork, _ := forkFixture(t, s, p, pr)
	fd, e := decodeScript(fromAPI(fork.Scripts[0]))
	if e != nil || !fd.Confirmations[0].NeedsReview {
		t.Fatal("fork promoted historical approval")
	}
	snap = f.snapshot(t)
	prepared := map[string]domain.Row{}
	for _, a := range snap.Assets {
		raw := fromAPI(a)
		raw["storage_key"] = "script-domain-fixture"
		prepared[domain.String(raw, "id")] = raw
	}
	imported, e := s.ImportProject(ctx, p, domain.ID(), Hash("script-confirmation-import"), "历史覆盖导入", snap, prepared, nil)
	if e != nil {
		t.Fatal(e)
	}
	copy, e := s.Snapshot(ctx, p, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	copied, e := decodeScript(fromAPI(copy.Scripts[0]))
	if e != nil || !copied.Confirmations[0].NeedsReview || copied.Links[0].TakeID == f.take || copied.Confirmations[0].AssetID == changed.Confirmations[0].AssetID {
		t.Fatal("import references/evidence were not remapped and invalidated")
	}
}

func TestScriptProposalReplayPortabilityAndDeletedBlockIdentity(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	entity, id := domain.ID(), domain.ID()
	raw := domain.ParseScript("钥匙交接", false)
	run := func(kind string, body domain.Row, revs map[string]int64) domain.Result {
		t.Helper()
		r, e := s.Execute(ctx, p, envelope(p, pr, kind, body, []string{entity}, revs))
		if e != nil {
			t.Fatalf("%s: %v", kind, e)
		}
		return r
	}
	run("entity.create", domain.Row{"id": entity, "type": "script", "title": "镜头提案", "content": "钥匙交接"}, nil)
	run("script.initialize", domain.Row{"id": id, "entityId": entity, "blocks": raw.Blocks, "scenes": raw.Scenes}, map[string]int64{entity: 1})
	req, proposal := domain.ID(), domain.ID()
	run("coverage.requirement.upsert", domain.Row{"id": id, "requirementId": req, "text": "交接清楚", "blockId": raw.Blocks[0].ID, "start": 0, "end": 4}, map[string]int64{id: 1})
	run("script.shots.propose", domain.Row{"id": id, "proposalId": proposal, "requirementId": req, "title": "钥匙交接特写", "description": "人工补镜选择，不作为原文事实", "durationSeconds": 3}, map[string]int64{id: 2})
	cmd := envelope(p, pr, "script.shots.apply", domain.Row{"id": id, "proposalId": proposal, "confirmed": true}, []string{entity}, map[string]int64{id: 3})
	for i := 0; i < 3; i++ {
		r, e := s.Execute(ctx, p, cmd)
		if e != nil || i > 0 && !r.Replayed {
			t.Fatalf("replay %d %v", i, e)
		}
	}
	snap, e := s.Snapshot(ctx, p, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(snap.Entities) != 2 || len(snap.Takes) != 0 || len(snap.Clips) != 0 {
		t.Fatal("proposal side effects")
	}
	d, _ := decodeScript(fromAPI(snap.Scripts[0]))
	if len(d.Links) != 1 || d.Proposals[0].State != "applied" {
		t.Fatal("duplicate links")
	}
	fork, _ := forkFixture(t, s, p, pr)
	if len(fork.Scripts) != 1 {
		t.Fatal("fork lost script")
	}
	if _, e = ValidateArchiveGraph(fork); e != nil {
		t.Fatal(e)
	}
	fd, _ := decodeScript(fromAPI(fork.Scripts[0]))
	if fd.Links[0].TargetEntityID == d.Links[0].TargetEntityID {
		t.Fatal("target not remapped")
	}
	imported, e := s.ImportProject(ctx, p, domain.ID(), Hash("script-archive"), "剧本导入", snap, map[string]domain.Row{}, nil)
	if e != nil {
		t.Fatal(e)
	}
	restored, e := s.Snapshot(ctx, p, imported.Project.ID)
	if e != nil || len(restored.Scripts) != 1 {
		t.Fatalf("import %v", e)
	}
	if _, e = ValidateArchiveGraph(restored); e != nil {
		t.Fatal(e)
	}
	run("script.save", domain.Row{"id": id, "blocks": []domain.ScriptBlock{}, "scenes": raw.Scenes}, map[string]int64{id: 4, entity: 1})
	if _, e = s.Execute(ctx, p, envelope(p, pr, "script.save", domain.Row{"id": id, "blocks": raw.Blocks, "scenes": raw.Scenes}, []string{entity}, map[string]int64{id: 5, entity: 2})); errorCode(e) != "invalid_argument" {
		t.Fatalf("deleted identity reused %v", e)
	}
}

func TestScriptFountainConservativeSourceAndValidation(t *testing.T) {
	raw := "EXT. RIVER - DAWN\r\n\r\n@阿岚\r\n(轻声)\r\n天亮前回来。\r\n\r\n# 原文节\r\n\r\n阿哲\r\n没有明确人物标记的中文。"
	d := domain.ParseScript(raw, true)
	if len(d.Scenes) != 1 || len(d.Blocks) != 6 || d.Blocks[1].Kind != "character" || d.Blocks[2].Kind != "parenthetical" || d.Blocks[3].Kind != "dialogue" || d.Blocks[4].Kind != "raw" || d.Blocks[5].Kind != "raw" {
		t.Fatalf("invented parsing %+v", d.Blocks)
	}
	if e := domain.ValidateScript(d); e != nil {
		t.Fatal(e)
	}
	d.Blocks[3].CueBlockID = domain.ID()
	if domain.ValidateScript(d) == nil {
		t.Fatal("dangling cue accepted")
	}
}
