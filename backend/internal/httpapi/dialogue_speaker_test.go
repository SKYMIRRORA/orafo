package httpapi

import (
	"context"
	"encoding/json"
	"testing"

	"orafo/internal/domain"
)

func TestDialogueSpeakerHTTPShotUpdateScopeAndNull(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	create := func(target assetSearchHTTPFixture, kind string) string {
		id := domain.ID()
		properties := domain.Row{"notes": ""}
		if kind == "shot" {
			properties["durationSeconds"] = 5
			properties["prompt"] = "暴雨老街"
		}
		graphicHTTPPostCommand(t, target, graphicHTTPCommand(target, "entity.create", domain.Row{"id": id, "type": kind, "title": "明确隔离测试 " + kind, "properties": properties}, map[string]int64{id: 0}, []string{id}, nil))
		return id
	}
	// The other branch starts empty, so its character is genuinely absent from
	// the main branch, rather than a remapped copy of the same base entity.
	branchID := domain.ID()
	graphicHTTPPostCommand(t, f, graphicHTTPCommand(f, "branch.create", domain.Row{"id": branchID, "name": "隔离说话人分支"}, map[string]int64{f.project.BranchID: f.project.BranchHeadRevision}, nil, nil))
	fork := f
	fork.project.BranchID = branchID
	foreignBranchCharacter := create(fork, "character")
	otherProject := request(f.api, "POST", "/api/v1/projects", domain.Row{"name": "隔离说话人另一项目", "kind": "blank"}, f.cookie, f.csrf)
	asRow(t, otherProject, 201)
	other := f
	if e := json.Unmarshal(otherProject.Body.Bytes(), &other.project); e != nil {
		t.Fatal(e)
	}
	foreignProjectCharacter := create(other, "character")
	character, location, shot := create(f, "character"), create(f, "location"), create(f, "shot")
	read := func(id string) domain.Row {
		snapshot, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, f.project.BranchID)
		if e != nil {
			t.Fatal(e)
		}
		for _, entity := range snapshot.Entities {
			if domain.String(entity, "id") == id {
				return entity
			}
		}
		t.Fatal("test entity disappeared", id)
		return nil
	}
	update := func(id string, speaker any) domain.Command {
		row := read(id)
		properties := domain.DecodeRow(row["properties"])
		properties["notes"], properties["dialogueSpeakerId"] = "跟着我。", speaker
		return graphicHTTPCommand(f, "entity.update", domain.Row{"id": id, "properties": properties}, map[string]int64{id: int64(domain.Number(row, "revision"))}, []string{id}, nil)
	}
	graphicHTTPPostCommand(t, f, update(shot, character))
	properties := domain.DecodeRow(read(shot)["properties"])
	if properties["notes"] != "跟着我。" || properties["dialogueSpeakerId"] != character || domain.Number(properties, "durationSeconds") != 5 || properties["prompt"] != "暴雨老街" {
		t.Fatal("speaker update lost shot data", properties)
	}
	for name, speaker := range map[string]any{"location": location, "other-project": foreignProjectCharacter, "other-branch": foreignBranchCharacter, "missing": domain.ID(), "not-uuid": "speaker", "number": 12} {
		t.Run(name, func(t *testing.T) {
			before := domain.RenderDigest(read(shot))
			valid := update(shot, character)
			var validPayload domain.Row
			if e := json.Unmarshal(valid.Payload, &validPayload); e != nil {
				t.Fatal(e)
			}
			validProperties := domain.DecodeRow(validPayload["properties"])
			validProperties["notes"] = "仅供拒绝案例预检的改动 " + name
			validPayload["properties"] = validProperties
			valid.Payload, _ = json.Marshal(validPayload)
			command := httpLeaseCommand(t, f.api, f.cookie, f.csrf, valid)
			payload := domain.DecodeRow(command["payload"])
			changed := domain.DecodeRow(payload["properties"])
			changed["dialogueSpeakerId"] = speaker
			payload["properties"], command["payload"] = changed, payload
			w := request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", command, f.cookie, f.csrf)
			if w.Code < 400 {
				t.Fatal("invalid speaker accepted", name, w.Code, w.Body.String())
			}
			if domain.RenderDigest(read(shot)) != before {
				t.Fatal("rejected speaker changed the shot", name)
			}
		})
	}
	graphicHTTPPostCommand(t, f, update(shot, nil))
	properties = domain.DecodeRow(read(shot)["properties"])
	if speaker, exists := properties["dialogueSpeakerId"]; !exists || speaker != nil || properties["notes"] != "跟着我。" {
		t.Fatal("explicit unassigned speaker failed", properties)
	}
	before := domain.RenderDigest(read(character))
	row := read(character)
	valid := graphicHTTPCommand(f, "entity.update", domain.Row{"id": character, "properties": domain.Row{"notes": "角色描述"}}, map[string]int64{character: int64(domain.Number(row, "revision"))}, []string{character}, nil)
	command := httpLeaseCommand(t, f.api, f.cookie, f.csrf, valid)
	payload := domain.DecodeRow(command["payload"])
	payload["properties"] = domain.Row{"notes": "跟着我。", "dialogueSpeakerId": character}
	command["payload"] = payload
	if w := request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", command, f.cookie, f.csrf); w.Code < 400 {
		t.Fatal("character accepted shot-only dialogueSpeakerId")
	}
	if domain.RenderDigest(read(character)) != before {
		t.Fatal("rejected character property changed data")
	}
}
